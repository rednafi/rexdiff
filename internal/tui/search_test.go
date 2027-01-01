package tui

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// TestFileListError checks that the Files tab and the search show the error of git,
// and not that there are no files, until git works again.
func TestFileListError(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"2", "/"} {
		simScene(t, func(t *testing.T, s *sim) {
			t.Helper()
			got := playScene(t, s, "git dies\nrestart\nkey "+key+"\nsettle 30")
			if !strings.Contains(got, "file list failed: ") || strings.Contains(got, "no files") {
				t.Errorf("%s: want the error of git. The screen shows:\n%s", key, got)
			}
			got = playScene(t, s, "git ok\nsettle 90")
			if strings.Contains(got, "failed") || !strings.Contains(got, "README.md") {
				t.Errorf("%s: want the files. The screen shows:\n%s", key, got)
			}
		})
	}
}

// TestCodeSearchError checks that an error of the code search does not hide the files.
func TestCodeSearchError(t *testing.T) {
	t.Parallel()
	simScene(t, func(t *testing.T, s *sim) {
		t.Helper()
		got := playScene(t, s, "git fails grep\nkey / tab\npaste \"long\"\nsettle")
		if !strings.Contains(got, "injected") {
			t.Errorf("want the error of git. The screen shows:\n%s", got)
		}
		got = playScene(t, s, "key tab")
		if strings.Contains(got, "injected") || !strings.Contains(got, "preview · long.txt") {
			t.Errorf("want the files. The screen shows:\n%s", got)
		}
	})
}

// TestPreviewKeepsScroll makes the pane narrower with a scrolled preview.
func TestPreviewKeepsScroll(t *testing.T) {
	t.Parallel()
	simScene(t, func(t *testing.T, s *sim) {
		t.Helper()
		firstLine := func() string {
			_, preview, _ := strings.Cut(s.screen(), "preview · long.txt")
			return regexp.MustCompile(`line \d+`).FindString(preview)
		}
		playScene(t, s, "key /\npaste \"long\"\nsettle\nkey pgdown*2")
		want := firstLine()
		if playScene(t, s, "resize 80x20"); firstLine() != want || want == "line 1" {
			t.Errorf("a new width scrolls the preview from %q to %q", want, firstLine())
		}
	})
}

// TestPreviewColors selects a file in the search. Update must make the preview, and not
// leave it to View, because only Update can wait for its colors.
func TestPreviewColors(t *testing.T) {
	t.Parallel()
	for name, choose := range map[string]func(*ui){
		"paste":     func(u *ui) { u.paste("b.go") },
		"wheel":     func(u *ui) { u.wheel(u.at("a.go"), tea.MouseWheelDown, 1) },
		"click":     func(u *ui) { u.press(u.at("b.go")) },
		"scrollbar": func(u *ui) { at := u.at("┃"); u.press(at); at.Y += 3; u.move(at) },
	} {
		u := newUI(t, 100, 24)
		u.listFiles("a.go", "b.go", "c1", "c2", "c3", "c4", "c5", "c6", "c7", "c8", "c9")
		u.keys("/")
		u.m.overlay.search.preview = nil
		if choose(u); u.m.overlay.search.preview == nil {
			t.Errorf("%s: no preview waits for its colors", name)
		}
	}
}

func TestFuzzyFiles(t *testing.T) {
	t.Parallel()
	paths := []string{"a.go", "b.go", "c/d.go", "main.go"}
	var many []string
	for i := range 60 {
		many = append(many, fmt.Sprintf("f%02d.txt", i))
	}
	tests := []struct {
		name, q   string
		paths     []string
		recent    []string
		limit     int
		want      []string
		wantTotal int
	}{
		{name: "empty query", paths: paths, limit: 50, want: paths, wantTotal: 4},
		{name: "recent first", paths: paths, recent: []string{"main.go", "b.go"}, limit: 50, want: []string{"main.go", "b.go", "a.go", "c/d.go"}, wantTotal: 4},
		{name: "a gone recent pick", paths: paths, recent: []string{"gone.go", "b.go"}, limit: 50, want: []string{"b.go", "a.go", "c/d.go", "main.go"}, wantTotal: 4},
		{name: "empty query limit", paths: paths, recent: []string{"main.go"}, limit: 2, want: []string{"main.go", "a.go"}, wantTotal: 4},
		{name: "fuzzy", q: "dgo", paths: paths, limit: 50, want: []string{"c/d.go"}, wantTotal: 1},
		{name: "recent does not rank a query", q: "go", paths: paths, recent: []string{"main.go"}, limit: 2, want: []string{"a.go", "b.go"}, wantTotal: 4},
		{name: "no match", q: "zzz", paths: paths, limit: 50, wantTotal: 0},
		{name: "query limit", q: "f", paths: many, limit: maxFileMatches, want: many[:maxFileMatches], wantTotal: 60},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, total := fuzzyFiles(tt.paths, tt.recent, tt.q, tt.limit)
			if !slices.Equal(got, tt.want) || total != tt.wantTotal {
				t.Errorf("fuzzyFiles(%q, %q) = %q, %d, want %q, %d",
					tt.q, tt.recent, got, total, tt.want, tt.wantTotal)
			}
		})
	}
}

func TestSearchMatches(t *testing.T) {
	t.Parallel()
	tests := []struct {
		text, query string
		want        bool
	}{
		{"Foo bar", "foo", true},
		{"foo bar", "Foo", false},
		{"Foo bar", "Foo", true},
		{"FOO", "foo", true},
		{"x := 1", "", false},
		{"", "a", false},
		{"ÉCOLE", "école", false}, // case is ignored only for ASCII letters
		{"école", "école", true},
		{"Éa", "Éa", true},
		{"\tx", "\tx", true},
		{"ab", "abc", false},
	}
	for _, tt := range tests {
		got := searchMatches(tt.text, tt.query)
		if got != tt.want {
			t.Errorf("searchMatches(%q, %q) = %v, want %v",
				tt.text, tt.query, got, tt.want)
		}
	}
}

func TestSearchIndex(t *testing.T) {
	t.Parallel()
	tests := []struct {
		text, query string
		want        int
	}{
		{"Foo bar foo", "foo", 0},
		{"xx FOO", "foo", 3},
		{"foo Foo", "Foo", 4},
		{"éA", "a", 2}, // offsets count bytes
		{"abc", "", -1},
		{"abc", "d", -1},
	}
	for _, tt := range tests {
		if got := searchIndex(tt.text, tt.query); got != tt.want {
			t.Errorf("searchIndex(%q, %q) = %d, want %d", tt.text, tt.query, got, tt.want)
		}
	}
}

func TestSearchAll(t *testing.T) {
	t.Parallel()
	tests := []struct {
		text, query string
		want        []int
	}{
		{"Foo bar foo", "foo", []int{0, 8}},
		{"foo Foo", "Foo", []int{4}},
		{"aaaaa", "aa", []int{0, 2}},
		{"éAa", "a", []int{2, 3}}, // offsets count bytes
		{"abc", "", nil},
		{"abc", "d", nil},
	}
	for _, tt := range tests {
		if got := searchAll(tt.text, tt.query); !slices.Equal(got, tt.want) {
			t.Errorf("searchAll(%q, %q) = %d, want %d", tt.text, tt.query, got, tt.want)
		}
	}
}

// longFind is the slowest input for a naive search.
func longFind() (text, query string) {
	return strings.Repeat("a", 2_000_000), strings.Repeat("a", 1000) + "b"
}

func TestSearchIndexLong(t *testing.T) {
	t.Parallel()
	text, query := longFind()
	if got := searchIndex(text, query); got != -1 {
		t.Errorf("searchIndex = %d, want -1", got)
	}
	if got := searchIndex(text+"A"+query, query); got != len(text)+1 {
		t.Errorf("searchIndex = %d, want %d", got, len(text)+1)
	}
}
