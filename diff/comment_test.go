package diff_test

import (
	"encoding/json/v2"
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rednafi/rexdiff/diff"
	"github.com/rednafi/rexdiff/internal/proc"
	"github.com/rednafi/rexdiff/internal/testgit"
)

func comment(path string, side diff.Side, oldText, newText, text string) diff.Comment {
	rows := diff.Render(path, oldText, newText, diff.Options{}).Rows
	c := diff.NewComment(path, side, rows, oldText, newText)
	c.Text = text
	return c
}

func commentOn(path string, side diff.Side, src string, start, end int) diff.Comment {
	rows := diff.RenderFile(path, src, diff.FileOptions{}).Rows
	return diff.NewComment(path, side, rows[start-1:end], src, src)
}

func review(c diff.Comment) string {
	var cs diff.Comments
	cs.Add(c)
	return cs.Review("", "")
}

func TestReview(t *testing.T) {
	t.Parallel()
	var cs diff.Comments
	cs.Add(comment("c.go", diff.SideNew,
		"ctx\n\told\x1b[31m\n",
		"ctx\n\tnew\n",
		"fix\x1b]7501;state=idle\x07 this",
	))
	cs.Add(comment("b.go", diff.SideOld, "gone()\n", "", "why?"))
	cs.Add(comment("a.go", diff.SideNew,
		"",
		"x := 1\ny := 2\n",
		"merge these\n\n  \nplease  ",
	))

	got := cs.Review("Fix each comment.\r\n", "")
	want := "Fix each comment.\n\n" +
		"a.go:1-2\n+x := 1\n+y := 2\nmerge these\nplease\n\n" +
		"b.go:1 (removed)\n-gone()\nwhy?\n\n" +
		"c.go:1-2\n" +
		" ctx\n-\told[31m\n+\tnew\nfix]7501;state=idle this"
	if got != want {
		t.Errorf("Review = \n%s\nwant:\n%s", got, want)
	}
	if got := new(diff.Comments).Review("", ""); got != "" {
		t.Errorf("Review with no comments = %q, want \"\"", got)
	}
}

func TestReviewContinuedRows(t *testing.T) {
	t.Parallel()
	oldSrc, newSrc := "", strings.Repeat("word ", 20)+"\n"
	d := diff.Render("a.go", oldSrc, newSrc, diff.Options{Width: 30, Wrap: true})
	var cont []diff.Row
	for _, r := range d.Rows {
		if r.Continued {
			cont = append(cont, r)
		}
	}
	c := diff.NewComment("a.go", diff.SideNew, cont, oldSrc, newSrc)
	c.Text = "long"
	// The comment has no diff lines, so Review writes the lines in its range.
	want := "a.go:1\n+" + strings.TrimSuffix(newSrc, "\n") + "\nlong"
	if got := review(c); len(cont) == 0 || got != want {
		t.Errorf("%d continued rows, Review = \n%s\nwant:\n%s",
			len(cont), got, want)
	}
}

func TestComments(t *testing.T) {
	t.Parallel()
	var cs diff.Comments
	anchor := diff.Anchor{InDiff: true}
	cs.Add(diff.Comment{Path: "a.go", Side: diff.SideNew, Start: 2, End: 4, Anchor: anchor})
	cs.Add(diff.Comment{Path: "a.go", Side: diff.SideOld, Start: 4, End: 4, Anchor: anchor})
	cs.Add(diff.Comment{Path: "b.go", Side: diff.SideNew, Start: 1, End: 1, Anchor: anchor})
	a, b := cs.All()[0], cs.All()[1]
	if cs.Len() != 3 || a.ID == b.ID {
		t.Fatalf("Len = %d, IDs %d %d; want 3, two different IDs", cs.Len(), a.ID, b.ID)
	}
	if got := cs.On("a.go", ""); !slices.Equal(got, []*diff.Comment{a, b}) {
		t.Errorf("On(a.go) = %v, want [%v %v]", got, a, b)
	}
	if got := cs.On("a.go", "a..b"); got != nil {
		t.Errorf("On(a.go, a..b) = %v, want nil", got)
	}
	same := diff.Comment{Path: "a.go", Side: diff.SideOld, Start: 4, End: 4, Anchor: anchor}
	if !cs.Has(&same) {
		t.Errorf("Has(%+v) = false, want true", same)
	}
	same.Text = "other"
	if cs.Has(&same) {
		t.Errorf("Has(%+v) = true, want false", same)
	}
	if cs.Find(b.ID) != b {
		t.Errorf("Find(%d) = %v, want %v", b.ID, cs.Find(b.ID), b)
	}
	cs.Delete(b.ID)
	if cs.Find(b.ID) != nil || cs.Len() != 2 {
		t.Errorf("after Remove(%d): Find = %v, Len = %d, want nil, 2",
			b.ID, cs.Find(b.ID), cs.Len())
	}
	cs.Add(diff.Comment{Path: "c.go"})
	if c := cs.All()[2]; c.ID == a.ID || c.ID == b.ID {
		t.Errorf("Add gives ID %d, want an ID other than %d and %d",
			c.ID, a.ID, b.ID)
	}
}

func TestNewComment(t *testing.T) {
	t.Parallel()
	oldSrc := "a\nb\nc\nd\n"
	newSrc := "a\nB\nC\nd\n"
	for _, split := range []bool{false, true} {
		rows := diff.Render("x.txt", oldSrc, newSrc, diff.Options{Split: split}).Rows
		lo := slices.IndexFunc(rows, isEqual)
		for _, side := range []diff.Side{diff.SideNew, diff.SideOld} {
			c := diff.NewComment("x.txt", side, rows[lo:], oldSrc, newSrc)
			if c.Path != "x.txt" || c.Side != side || c.Start != 1 || c.End != 4 {
				t.Errorf("split %v, side %d: %+v, want lines 1-4", split, side, c)
			}
			want := "x.txt:1-4"
			if side == diff.SideOld {
				want += " (removed)"
			}
			want += "\n a\n-b\n-c\n+B\n+C\n d\n"
			if got := review(c); got != want {
				t.Errorf("split %v, side %d: Review = \n%s\nwant:\n%s",
					split, side, got, want)
			}
		}
		var ins []diff.Row
		for _, r := range rows {
			if r.Kind == diff.KindAdded || r.Kind == diff.KindChanged {
				ins = append(ins, r)
			}
		}
		got := diff.NewComment("x.txt", diff.SideNew, ins, oldSrc, newSrc)
		if got.Start != 2 || got.End != 3 {
			t.Errorf("split %v, the new lines: %+v, want lines 2-3", split, got)
		}
	}
	rows := diff.Render("x.txt", oldSrc, newSrc, diff.Options{}).Rows
	hunk := rows[:slices.IndexFunc(rows, isEqual)]
	got := diff.NewComment("x.txt", diff.SideNew, hunk, oldSrc, newSrc)
	if len(hunk) == 0 || got.Start != 0 || got.End != 0 {
		t.Errorf("a hunk header %v: %+v, want no lines", hunk, got)
	}
}

func TestSnippetIsTheRealDiff(t *testing.T) {
	t.Parallel()
	oldSrc := "func a() {\n\treturn 1\n}\n"
	newSrc := "func a() {\n\t// two\n\treturn 2\n}\n"
	want := " func a() {\n-\treturn 1\n+\t// two\n+\treturn 2\n }"
	for _, split := range []bool{false, true} {
		d := diff.Render("x.go", oldSrc, newSrc, diff.Options{Split: split})
		got := strings.Join(snippet(d.Rows, oldSrc, newSrc), "\n")
		if got != want {
			t.Errorf("split %v: snippet = \n%s\nwant:\n%s", split, got, want)
		}
	}

	dir := t.TempDir()
	for name, src := range map[string]string{"old": oldSrc, "new": newSrc} {
		testgit.WriteFile(t, dir, name, src)
	}
	// git diff exits with status 1 when the files differ. The user's git
	// diff settings do not apply.
	git := proc.Command(t.Context(), testgit.ToolEnv(t),
		"git", "diff", "--no-index", "-U1",
		filepath.Join(dir, "old"),
		filepath.Join(dir, "new"),
	)
	out, err := git.Output()
	if ee, ok := errors.AsType[*exec.ExitError](err); err != nil && (!ok || ee.ExitCode() != 1) {
		t.Fatalf("git diff --no-index: %v", err)
	}
	_, body, _ := strings.Cut(string(out), "@@\n")
	if strings.TrimSuffix(body, "\n") != want {
		t.Errorf("git diff = \n%s\nwant:\n%s", body, want)
	}
}

func TestReviewStale(t *testing.T) {
	t.Parallel()
	var cs diff.Comments
	cs.Add(comment("a.go", diff.SideNew, "", "x := 1\n", "fresh"))
	cs.Add(comment("b.go", diff.SideOld, "gone()\n", "", "changed"))
	cs.All()[1].Follow("other()\n")
	got := cs.Review("", "libs/x")
	want := "libs/x/a.go:1\n+x := 1\nfresh\n\n" +
		"libs/x/b.go:1 (removed) (stale)\n-gone()\nchanged"
	if got != want {
		t.Errorf("Review = \n%s\nwant:\n%s", got, want)
	}
}

func TestCommentFollow(t *testing.T) {
	t.Parallel()
	const src = "a\n}\nb\nc\n}\nd\n"
	tests := []struct {
		name       string
		start, end int // of the comment in src
		files      []string
		want       string
	}{
		{"the same file", 3, 4, []string{src}, "3-4"},
		{"other line endings", 3, 4, []string{strings.ReplaceAll(src, "\n", "\r\n")}, "3-4"},
		{"lines above", 3, 4, []string{"x\ny\n" + src}, "5-6"},
		{"no lines above", 3, 4, []string{"b\nc\n}\nd\n"}, "1-2"},
		{"a line that is there twice", 5, 5, []string{"a\n}\nb\nnew\nc\n}\nd\n"}, "6"},
		{"an edit of the code", 3, 4, []string{"x\na\n}\nb\nC\n}\nd\n"}, "4-5 stale"},
		{"a line between", 3, 4, []string{"a\n}\nb\nx\nc\n}\nd\n"}, "3-5 stale"},
		{"the code is gone", 3, 4, []string{"a\n}\n}\nd\n"}, "3 stale"},
		{"one of two lines is gone", 5, 5, []string{"a\n}\nb\nc\nd\n"}, "5 stale"},
		{"an edit, then lines above it", 3, 4, []string{"a\n}\nB\nC\n}\nd\n", "a\n}\nx\ny\nB\nC\n}\nd\n"}, "5-6 stale"},
		{"gone and back", 3, 4, []string{"a\n}\n}\nd\n", "x\n" + src}, "4-5"},
		{"the code moves", 3, 4, []string{"b\nc\na\n}\n}\nd\n"}, "1-2"},
		{"an empty file", 3, 4, []string{""}, "3-4 stale"},
		{"an empty file, then the same file", 3, 4, []string{"", src}, "3-4"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := commentOn("f", diff.SideNew, src, tt.start, tt.end)
			for _, file := range tt.files {
				c.Follow(file)
			}
			checkPlace(t, &c, tt.want)
		})
	}
}

func checkPlace(t *testing.T, c *diff.Comment, want string) {
	t.Helper()
	got := strings.TrimPrefix(c.Location(), "f:")
	if c.Stale {
		got += " stale"
	}
	if got != want {
		t.Errorf("the comment is on %s, want %s", got, want)
	}
}

// TestRestoredCommentFollow has comments from an earlier run, which know only
// their code.
func TestRestoredCommentFollow(t *testing.T) {
	t.Parallel()
	const src = "a\n}\nb\nc\n}\nd\n"
	tests := []struct {
		name       string
		start, end int
		files      []string
		want       string
	}{
		{"the same file", 3, 4, []string{src}, "3-4"},
		{"lines above", 3, 4, []string{"x\n" + src}, "4-5"},
		{"lines above a line that is there twice", 5, 5, []string{"x\n" + src}, "5 stale"},
		{"lines above, then an edit", 3, 4, []string{"x\n" + src, "x\ny\na\n}\nb\nC\n"}, "5-6 stale"},
		{"an edit, then lines above it", 3, 4, []string{"a\n}\nb\nC\n}\n", "x\na\n}\nb\nC\n}\n"}, "4-5 stale"},
		{"an edit, then the old code", 3, 4, []string{"a\n", "x\n" + src}, "4-5"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var cs, back diff.Comments
			cs.Add(commentOn("f", diff.SideNew, src, tt.start, tt.end))
			b, err := cs.MarshalJSON()
			if err != nil {
				t.Fatal(err)
			}
			if err := back.UnmarshalJSON(b); err != nil {
				t.Fatal(err)
			}
			c := back.All()[0]
			for _, file := range tt.files {
				c.Follow(file)
			}
			checkPlace(t, c, tt.want)
		})
	}
	old := diff.Comment{Path: "f", Side: diff.SideNew, Start: 1, End: 1}
	old.Follow("x\n")
	checkPlace(t, &old, "1") // an old file has no code
}

// TestCommentsJSON also reads a file from an older rexdiff. That file has a
// stale field and no anchor.
func TestCommentsJSON(t *testing.T) {
	t.Parallel()
	var cs diff.Comments
	anchors := []diff.Anchor{{}, {InDiff: true}, {InDiff: true, Rev: "a..b"}}
	for _, a := range anchors {
		cs.Add(diff.Comment{Path: "a.go", Start: 1, End: 1, Anchor: a})
	}
	b, err := cs.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var back diff.Comments
	if err := back.UnmarshalJSON(b); err != nil {
		t.Fatal(err)
	}
	for i, c := range back.All() {
		if c.Anchor != anchors[i] {
			t.Errorf("comment %d: anchor %+v, want %+v", i, c.Anchor, anchors[i])
		}
	}

	old := `{"last":1,"items":[{"id":1,"path":"a.go","side":1,"start":2,` +
		`"end":3,"text":"x","stale":true,"code":["a","b"],"snippet":null}]}`
	var cs2 diff.Comments
	if err := cs2.UnmarshalJSON([]byte(old)); err != nil {
		t.Fatalf("UnmarshalJSON of an old file: %v", err)
	}
	c := cs2.Find(1)
	if c == nil {
		t.Fatal("Find(1) = nil, want the comment of an old file")
	}
	if c.Anchor != (diff.Anchor{InDiff: true}) || c.Start != 2 {
		t.Errorf("comment of an old file = %+v, want lines 2-3 on a diff", c)
	}
	back.SetRev("x..y")
	cs2.SetRev("a..b")
	for i, c := range back.All() {
		if c.Anchor != anchors[i] {
			t.Errorf("comment %d after SetRev: anchor %+v, want %+v", i, c.Anchor, anchors[i])
		}
	}
	if want := (diff.Anchor{InDiff: true, Rev: "a..b"}); c.Anchor != want {
		t.Errorf("comment of an old file after SetRev: anchor %+v, want %+v", c.Anchor, want)
	}
}

func TestCommentsJSONLatin1(t *testing.T) {
	t.Parallel()
	const path = "caf\xe9.txt"
	var cs diff.Comments
	c := commentOn(path, diff.SideNew, "caf\xe9 cr\xe8me\n", 1, 1)
	c.Text = "na\xefve"
	cs.Add(c)
	b, err := json.Marshal(&cs)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var back diff.Comments
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	got := back.Find(1)
	if got == nil {
		t.Fatal("Find(1) = nil after a round trip")
	}
	want := "caf\uFFFD.txt:1\n caf\uFFFD cr\uFFFDme\nna\uFFFDve"
	if r := review(*got); r != want {
		t.Errorf("Review after a round trip = %q, want %q", r, want)
	}
}
