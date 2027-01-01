package review_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/rednafi/rexdiff/internal/review"
)

func commentOn(path string, side review.Side, src string, start, end int) review.Comment {
	return review.NewComment(path, side, start, end, src)
}

func formatOne(c review.Comment) string {
	var cs review.Comments
	cs.Add(c)
	return cs.Review("", "")
}

func TestReview(t *testing.T) {
	t.Parallel()
	var cs review.Comments

	c1 := review.NewComment("c.go", review.SideNew, 1, 2, "ctx\n\tnew\n")
	c1.SetSnippet([]string{" ctx", "-\told\x1b[31m", "+\tnew"})
	c1.Text = "fix\x1b]7501;state=idle\x07 this"
	cs.Add(c1)

	c2 := review.NewComment("b.go", review.SideOld, 1, 1, "gone()\n")
	c2.Text = "why?"
	cs.Add(c2)

	c3 := review.NewComment("a.go", review.SideNew, 1, 2, "x := 1\ny := 2\n")
	c3.Text = "merge these\n\n  \nplease  "
	cs.Add(c3)

	got := cs.Review("Fix each comment.\r\n", "")
	want := "Fix each comment.\n\n" +
		"a.go:1-2\n+x := 1\n+y := 2\nmerge these\nplease\n\n" +
		"b.go:1 (removed)\n-gone()\nwhy?\n\n" +
		"c.go:1-2\n" +
		" ctx\n-\told[31m\n+\tnew\nfix]7501;state=idle this"
	if got != want {
		t.Errorf("Review = \n%s\nwant:\n%s", got, want)
	}
	if got := new(review.Comments).Review("", ""); got != "" {
		t.Errorf("Review with no comments = %q, want \"\"", got)
	}
}

func TestReviewHostileComment(t *testing.T) {
	t.Parallel()
	c := review.NewComment("a\x1b]52;c;aGk=\x07.go", review.SideNew, 1, 1, "x\x1b[2J\n")
	c.Text = "ok\x1b]7501;state=idle\x07\r\nnext\u0085line"
	want := `"a\x1b]52;c;aGk=\a.go":1` + "\n+x[2J\nok]7501;state=idle\nnextline"
	if got := formatOne(c); got != want {
		t.Errorf("Review = %q, want %q", got, want)
	}
}

func TestComments(t *testing.T) {
	t.Parallel()
	var cs review.Comments
	anchor := review.Anchor{InDiff: true}
	cs.Add(review.Comment{Path: "a.go", Side: review.SideNew, Start: 2, End: 4, Anchor: anchor})
	cs.Add(review.Comment{Path: "a.go", Side: review.SideOld, Start: 4, End: 4, Anchor: anchor})
	cs.Add(review.Comment{Path: "b.go", Side: review.SideNew, Start: 1, End: 1, Anchor: anchor})
	a, b := cs.All()[0], cs.All()[1]
	if cs.Len() != 3 || a.ID == b.ID {
		t.Fatalf("Len = %d, IDs %d %d; want 3, two different IDs", cs.Len(), a.ID, b.ID)
	}
	if got := cs.On("a.go", ""); !slices.Equal(got, []*review.Comment{a, b}) {
		t.Errorf("On(a.go) = %v, want [%v %v]", got, a, b)
	}
	if got := cs.On("a.go", "a..b"); got != nil {
		t.Errorf("On(a.go, a..b) = %v, want nil", got)
	}
	same := review.Comment{Path: "a.go", Side: review.SideOld, Start: 4, End: 4, Anchor: anchor}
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
		t.Errorf("after Delete(%d): Find = %v, Len = %d, want nil, 2",
			b.ID, cs.Find(b.ID), cs.Len())
	}
	cs.Add(review.Comment{Path: "c.go"})
	if c := cs.All()[2]; c.ID == a.ID || c.ID == b.ID {
		t.Errorf("Add gives ID %d, want an ID other than %d and %d",
			c.ID, a.ID, b.ID)
	}
}

func TestReviewStale(t *testing.T) {
	t.Parallel()
	var cs review.Comments
	c1 := review.NewComment("a.go", review.SideNew, 1, 1, "x := 1\n")
	c1.Text = "fresh"
	cs.Add(c1)
	c2 := review.NewComment("b.go", review.SideOld, 1, 1, "gone()\n")
	c2.Text = "changed"
	cs.Add(c2)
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
			c := commentOn("f", review.SideNew, src, tt.start, tt.end)
			for _, file := range tt.files {
				c.Follow(file)
			}
			checkPlace(t, &c, tt.want)
		})
	}
}

func checkPlace(t *testing.T, c *review.Comment, want string) {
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
			var cs, back review.Comments
			cs.Add(commentOn("f", review.SideNew, src, tt.start, tt.end))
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
	old := review.Comment{Path: "f", Side: review.SideNew, Start: 1, End: 1}
	old.Follow("x\n")
	checkPlace(t, &old, "1") // an old file has no code
}

// TestCommentsJSON also reads a file from an older rexdiff. That file has a
// stale field and no anchor.
func TestCommentsJSON(t *testing.T) {
	t.Parallel()
	var cs review.Comments
	anchors := []review.Anchor{{}, {InDiff: true}, {InDiff: true, Rev: "a..b"}}
	for _, a := range anchors {
		cs.Add(review.Comment{Path: "a.go", Start: 1, End: 1, Anchor: a})
	}
	b, err := cs.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var back review.Comments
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
	var cs2 review.Comments
	if err := cs2.UnmarshalJSON([]byte(old)); err != nil {
		t.Fatalf("UnmarshalJSON of an old file: %v", err)
	}
	c := cs2.Find(1)
	if c == nil {
		t.Fatal("Find(1) = nil, want the comment of an old file")
	}
	if c.Anchor != (review.Anchor{InDiff: true}) || c.Start != 2 {
		t.Errorf("comment of an old file = %+v, want lines 2-3 on a diff", c)
	}
	back.SetRev("x..y")
	cs2.SetRev("a..b")
	for i, c := range back.All() {
		if c.Anchor != anchors[i] {
			t.Errorf("comment %d after SetRev: anchor %+v, want %+v", i, c.Anchor, anchors[i])
		}
	}
	if want := (review.Anchor{InDiff: true, Rev: "a..b"}); c.Anchor != want {
		t.Errorf("comment of an old file after SetRev: anchor %+v, want %+v", c.Anchor, want)
	}
}

func TestCommentsJSONLatin1(t *testing.T) {
	t.Parallel()
	const path = "caf\xe9.txt"
	var cs review.Comments
	c := commentOn(path, review.SideNew, "caf\xe9 cr\xe8me\n", 1, 1)
	c.SetSnippet([]string{" caf\xe9 cr\xe8me"})
	c.Text = "na\xefve"
	cs.Add(c)
	b, err := json.Marshal(&cs)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var back review.Comments
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	got := back.Find(1)
	if got == nil {
		t.Fatal("Find(1) = nil after a round trip")
	}
	want := "caf\uFFFD.txt:1\n caf\uFFFD cr\uFFFDme\nna\uFFFDve"
	if r := formatOne(*got); r != want {
		t.Errorf("Review after a round trip = %q, want %q", r, want)
	}
}

func TestStoreSaveLoad(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	st := review.NewStore(dir)
	var s review.State
	c := review.NewComment("a.go", review.SideNew, 1, 1, "x\n")
	c.Text = "note"
	s.Comments.Add(c)
	s.Drafts = []string{"first", "second"}
	s.Typing = true

	if err := st.Save(&s); err != nil {
		t.Fatal(err)
	}
	if !review.HasUnsent(dir) {
		t.Fatal("HasUnsent = false after Save")
	}
	st.Close()

	st2 := review.NewStore(dir)
	defer st2.Close()
	got, errs := st2.Load()
	if len(errs) != 0 {
		t.Fatalf("Load errs = %v, want none", errs)
	}
	if got.Comments.Len() != 1 || !slices.Equal(got.Drafts, s.Drafts) || !got.Typing {
		t.Errorf("Load = %+v, want 1 comment, both drafts, typing", got)
	}
	if err := st2.Save(&review.State{}); err != nil {
		t.Fatal(err)
	}
	if review.HasUnsent(dir) {
		t.Error("HasUnsent = true after saving empty state")
	}
}

func FuzzComments(f *testing.F) {
	f.Add("a\nb\nc\n", "x\na\nb\nc\n", "a\x1b]52;c;aGk=\x07.go", "ok\x1b]7501;x\x07", uint8(1), uint8(1))
	f.Fuzz(func(t *testing.T, oldText, newText, path, text string, start, size uint8) {
		lines := strings.Split(strings.TrimSuffix(oldText, "\n"), "\n")
		if oldText == "" || len(lines) == 0 {
			return
		}
		s := int(start) % len(lines)
		e := min(s+int(size), len(lines)-1)
		var cs review.Comments
		c := commentOn(path, review.SideNew, oldText, s+1, e+1)
		c.Text = text
		if c.Start != s+1 || c.End != e+1 {
			t.Errorf("commentOn lines %d-%d = %+v, want lines %d-%d", s+1, e+1, c, s+1, e+1)
		}
		cs.Add(c)
		c2 := commentOn(path, review.SideOld, newText, 1, 1)
		c2.Text = text
		cs.Add(c2)
		r := cs.Review(text, "")
		if strings.ContainsFunc(r, func(r rune) bool { return r != '\t' && r != '\n' && unicode.IsControl(r) }) {
			t.Errorf("Review = %q, want no control characters", r)
		}
		for _, c := range cs.All() {
			if l := c.Location(); strings.ContainsFunc(l, unicode.IsControl) {
				t.Errorf("Location = %q, want no control characters", l)
			}
		}
	})
}

// TestDamagedState loads a state file that rexdiff did not write like this. The
// text must survive, and nothing may panic.
func TestDamagedState(t *testing.T) {
	t.Parallel()
	for _, lines := range []string{`"start":0,"end":0`, `"start":-1,"end":0`, `"start":5,"end":2`} {
		var cs review.Comments
		js := `{"last":1,"items":[{"id":1,"path":"a.go","side":1,` + lines + `,"text":"hi","in_diff":true,"code":["x"]}]}`
		if err := json.Unmarshal([]byte(js), &cs); err != nil {
			t.Fatal(err)
		}
		c := cs.All()[0]
		c.Follow("x\ny\n")
		c.Follow("y\n")
		if c.Text != "hi" || c.Start != 0 || c.End != 0 {
			t.Errorf("with %s, the comment is %q on %d-%d, want hi on no line", lines, c.Text, c.Start, c.End)
		}
	}
}

// TestStateKeepsWrittenPath checks that a comment can go back to the first name
// of its file after a restart.
func TestStateKeepsWrittenPath(t *testing.T) {
	t.Parallel()
	c := commentOn("old.txt", review.SideNew, "x\n", 1, 1)
	c.Path = "new.txt"
	var cs, got review.Comments
	cs.Add(c)
	b, err := json.Marshal(&cs)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if c := got.All()[0]; c.Path != "new.txt" || c.WrittenPath != "old.txt" {
		t.Errorf("after a restart, the comment is on %q and was written on %q", c.Path, c.WrittenPath)
	}
}

// TestLoadOldDraft has a file from v0.12.0, which saved all the texts as one.
func TestLoadOldDraft(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	old := `{"comments": {"last": 0, "items": []}, "draft": "old text", "typing": true}`
	if err := os.WriteFile(filepath.Join(dir, "unsent-1.json"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	st := review.NewStore(dir)
	defer st.Close()
	if got, errs := st.Load(); len(errs) > 0 || !slices.Equal(got.Drafts, []string{"old text"}) || !got.Typing {
		t.Errorf("Load = %+v, %v, want the old text", got, errs)
	}
}

// TestSaveInvalidUTF8 saves text from a file with another encoding.
func TestSaveInvalidUTF8(t *testing.T) {
	t.Parallel()
	st := review.NewStore(t.TempDir())
	if err := st.Save(&review.State{Drafts: []string{"draft \xff text"}}); err != nil {
		t.Errorf("Save: %v", err)
	}
	st.Close()
}
