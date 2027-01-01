// Package review stores, tracks, formats, and persists review comments.
package review

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"path"
	"slices"
	"strings"

	zdiff "znkr.io/diff"
	"znkr.io/diff/textdiff"

	"github.com/rednafi/rexdiff/internal/termtext"
)

// Side identifies one version of a file.
type Side int

// The two sides of a file.
const (
	SideOld Side = iota
	SideNew
)

// Comment is a review note on a line range of one side of a file.
// [Comment.Follow] moves it when the file changes.
type Comment struct {
	ID   int // [Comments.Add] sets it
	Path string
	// WrittenPath is the name of the file when the user wrote the comment.
	WrittenPath string
	Side        Side
	// Start and End are 1-based and inclusive.
	Start, End int
	Text       string
	Anchor     Anchor
	Stale      bool // the code of the comment changed

	// written is where the user wrote the comment, and last is where it is
	// now. Their file is "" for a comment from an earlier run.
	written, last place
	followed      string // the last file that Follow got
	code          []string
	snippet       []string // empty means use code
	noAnchor      bool
}

// Anchor says where the user wrote a comment.
type Anchor struct {
	// InDiff is false for a comment in the file view.
	InDiff bool
	// Rev names the compared commits. "" means the working tree. Only a view
	// of Rev shows the comment.
	Rev string
}

// NewComment returns an empty comment on 1-based inclusive lines start..end
// of file on side. If start <= 0 or end < start, Start and End are 0.
func NewComment(path string, side Side, start, end int, file string) Comment {
	c := Comment{Path: path, WrittenPath: path, Side: side}
	if start <= 0 || end < start {
		return c
	}
	c.Start, c.End = start, end
	c.written = place{file, start, end}
	c.last = c.written
	lines := splitLines(file)
	c.code = slices.Clone(lines[min(start-1, len(lines)):min(end, len(lines))])
	return c
}

// SetSnippet sets the diff lines shown above the comment in [Comments.Review].
func (c *Comment) SetSnippet(lines []string) {
	c.snippet = slices.Clone(lines)
}

// Location returns a quoted path and line range, such as "a.go:3-4". It
// appends " (removed)" on the old side.
func (c *Comment) Location() string {
	loc := fmt.Sprintf("%s:%d", termtext.Quote(c.Path), c.Start)
	if c.End != c.Start {
		loc += fmt.Sprintf("-%d", c.End)
	}
	if c.Side == SideOld {
		loc += " (removed)"
	}
	return loc
}

// Follow moves c to its code in file, which is the side of the file that c is
// on, as it is now. If the code changed, c goes to the lines in its place and
// is stale.
func (c *Comment) Follow(file string) {
	switch {
	case len(c.code) == 0: // as in older files
		return
	case file == "": // no line to go to
		c.Stale, c.followed = true, ""
		return
	case file == c.followed:
		return
	}
	lines := splitLines(file)
	// The place in the first file is right again when a change is undone. The
	// last place is better when the agent edits the code step by step.
	to := c.written.in(file)
	if !to.holds(lines, c.code) {
		to = c.last.in(file)
	}
	// The code can be in another place, for example with its whole function.
	// Code that is in a file twice does not tell which one is meant.
	if !to.holds(lines, c.code) && (c.written.file == "" || onlyPlace(c.written.file, c.code) != place{}) {
		to = cmp.Or(onlyPlace(file, c.code), to)
	}
	c.Start, c.End, c.Stale = to.start, to.end, !to.holds(lines, c.code)
	c.last, c.followed = to, file
	if c.written.file == "" && !c.Stale {
		c.written = to
	}
}

// place has the lines start to end of a file.
type place struct {
	file       string
	start, end int
}

// in returns p in a later version of its file.
func (p place) in(file string) place {
	switch moved := movedLines(p.file, file); {
	case p.file == "":
		last := len(splitLines(file))
		p.start, p.end = min(p.start, last), min(p.end, last)
	case moved != nil:
		p.start, p.end = moved[p.start], moved[p.end]
	}
	p.file = file
	return p
}

// holds reports whether code is at p, in the lines of its file.
func (p place) holds(lines, code []string) bool {
	return p.end-p.start+1 == len(code) && p.end <= len(lines) && slices.Equal(lines[p.start-1:p.end], code)
}

// onlyPlace returns the zero place if code is not in file, or there twice.
func onlyPlace(file string, code []string) place {
	lines := splitLines(file)
	var only place
	for start := 1; start+len(code)-1 <= len(lines); start++ {
		p := place{file, start, start + len(code) - 1}
		if !p.holds(lines, code) {
			continue
		}
		if only != (place{}) {
			return place{}
		}
		only = p
	}
	return only
}

// fastDiffLines matches internal/render.fastDiffLines so Comment.Follow and
// render.MovedLines agree on every file size.
const fastDiffLines = 10_000

func movedLines(oldText, newText string) []int {
	if oldText == newText {
		return nil
	}
	opts := []textdiff.Option{textdiff.IndentHeuristic()}
	if strings.Count(oldText, "\n")+strings.Count(newText, "\n") > fastDiffLines {
		opts = append(opts, zdiff.Fast())
	}
	moved := []int{0}
	newNum := 1
	deleted, added := 0, 0
	replace := func() {
		for k := range deleted {
			moved = append(moved, newNum+min(k, max(added-1, 0)))
		}
		newNum += added
		deleted, added = 0, 0
	}
	for _, e := range textdiff.Edits(newText, oldText, opts...) {
		switch e.Op {
		case zdiff.Delete:
			added++
		case zdiff.Insert:
			deleted++
		case zdiff.Match:
			replace()
			moved = append(moved, newNum)
			newNum++
		}
	}
	replace()
	for i := range moved {
		moved[i] = min(moved[i], newNum-1)
	}
	return moved
}

func splitLines(s string) []string {
	lines := slices.Collect(strings.Lines(s))
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(strings.TrimSuffix(l, "\n"), "\r")
	}
	return lines
}

// Comments is a set of review comments. The zero value is ready to use.
type Comments struct {
	last  int
	items []*Comment
}

// Len returns the number of comments.
func (cs *Comments) Len() int { return len(cs.items) }

// Add adds c and gives it a new ID.
func (cs *Comments) Add(c Comment) {
	cs.last++
	c.ID = cs.last
	cs.items = append(cs.items, &c)
}

// Delete removes the comment with the given ID, if there is one.
func (cs *Comments) Delete(id int) {
	cs.items = slices.DeleteFunc(cs.items, func(c *Comment) bool { return c.ID == id })
}

// All returns the comments sorted by path and start line.
func (cs *Comments) All() []*Comment {
	return slices.SortedStableFunc(slices.Values(cs.items), func(a, b *Comment) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), cmp.Compare(a.Start, b.Start))
	})
}

// SetRev sets the Rev of comments read from a file without anchors.
func (cs *Comments) SetRev(rev string) {
	for _, c := range cs.items {
		if c.noAnchor {
			c.Anchor.Rev, c.noAnchor = rev, false
		}
	}
}

// Find returns the comment with the given ID, or nil.
func (cs *Comments) Find(id int) *Comment {
	if i := slices.IndexFunc(cs.items, func(c *Comment) bool { return c.ID == id }); i >= 0 {
		return cs.items[i]
	}
	return nil
}

// On returns the comments on the file at path that belong to rev, in the
// order of Add.
func (cs *Comments) On(path, rev string) []*Comment {
	var on []*Comment
	for _, c := range cs.items {
		if c.Path == path && c.Anchor.Rev == rev {
			on = append(on, c)
		}
	}
	return on
}

// Has reports whether cs has a comment with the place and the text of c.
func (cs *Comments) Has(c *Comment) bool {
	return slices.ContainsFunc(cs.items, func(o *Comment) bool {
		return o.Path == c.Path && o.Side == c.Side && o.Start == c.Start && o.End == c.End &&
			o.Text == c.Text && o.Anchor == c.Anchor
	})
}

// Review returns the comments as text for a coding agent. The text has no
// control characters.
//
// A comment looks like this:
//
//	a.go:3-4
//	 x := 1
//	+y := 2
//	Merge these lines.
//
// The path of each file starts with dir, unless dir is "". " (stale)" follows
// the location of a stale comment.
func (cs *Comments) Review(prefix, dir string) string {
	var parts []string
	if p := strings.TrimRight(termtext.Plain(prefix), " \n\t"); p != "" {
		parts = append(parts, p)
	}
	for _, c := range cs.All() {
		named := *c
		named.Path = path.Join(dir, c.Path)
		parts = append(parts, formatComment(&named))
	}
	return strings.Join(parts, "\n\n")
}

func formatComment(c *Comment) string {
	var b strings.Builder
	b.WriteString(termtext.Plain(c.Location()))
	if c.Stale {
		b.WriteString(" (stale)")
	}
	if len(c.snippet) > 0 {
		for _, l := range c.snippet {
			b.WriteByte('\n')
			b.WriteString(termtext.Plain(l))
		}
	} else {
		mark := "+"
		if c.Side == SideOld {
			mark = "-"
		}
		for _, l := range c.code {
			b.WriteByte('\n')
			b.WriteString(mark)
			b.WriteString(termtext.Plain(l))
		}
	}
	var text []string
	for l := range strings.SplitSeq(termtext.Plain(c.Text), "\n") {
		if strings.TrimSpace(l) != "" {
			text = append(text, strings.TrimRight(l, " \t"))
		}
	}
	b.WriteByte('\n')
	b.WriteString(strings.Join(text, "\n"))
	return b.String()
}

type savedComment struct {
	ID   int    `json:"id"`
	Path string `json:"path"`
	// WrittenPath is "" in older files.
	WrittenPath string `json:"written_path,omitempty"`
	Side        Side   `json:"side"`
	Start       int    `json:"start"`
	End         int    `json:"end"`
	Text        string `json:"text"`
	// InDiff is nil in older files. Such a comment is on a diff.
	InDiff  *bool    `json:"in_diff"`
	Rev     string   `json:"rev"`
	Code    []string `json:"code"`
	Snippet []string `json:"snippet"`
}

type savedComments struct {
	Last  int            `json:"last"`
	Items []savedComment `json:"items"`
}

// MarshalJSON replaces invalid UTF-8 with U+FFFD.
func (cs *Comments) MarshalJSON() ([]byte, error) {
	saved := savedComments{Last: cs.last}
	for _, c := range cs.items {
		saved.Items = append(saved.Items, savedComment{
			ID: c.ID, Path: c.Path, WrittenPath: c.WrittenPath, Side: c.Side, Start: c.Start, End: c.End,
			Text: c.Text, InDiff: &c.Anchor.InDiff, Rev: c.Anchor.Rev,
			Code: c.code, Snippet: c.snippet,
		})
	}
	return json.Marshal(saved, jsontext.AllowInvalidUTF8(true))
}

// UnmarshalJSON decodes comments encoded by [Comments.MarshalJSON].
func (cs *Comments) UnmarshalJSON(b []byte) error {
	var saved savedComments
	if err := json.Unmarshal(b, &saved); err != nil {
		return err
	}
	*cs = Comments{last: saved.Last}
	for _, c := range saved.Items {
		if c.Start < 1 || c.End < c.Start { // as in NewComment
			c.Start, c.End, c.Code = 0, 0, nil
		}
		inDiff := c.InDiff == nil || *c.InDiff
		cs.items = append(cs.items, &Comment{
			ID: c.ID, Path: c.Path, WrittenPath: c.WrittenPath, Side: c.Side, Start: c.Start, End: c.End,
			Text: c.Text, Anchor: Anchor{InDiff: inDiff, Rev: c.Rev},
			written: place{start: c.Start, end: c.End}, last: place{start: c.Start, end: c.End},
			code: c.Code, snippet: c.Snippet, noAnchor: c.InDiff == nil,
		})
	}
	return nil
}
