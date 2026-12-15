package vcs_test

import (
	"path/filepath"
	"testing"

	"github.com/rednafi/rexdiff/internal/testgit"
)

// newWorkspace makes top with the submodules a and b, and c inside a.
func newWorkspace(t *testing.T) (top string) {
	t.Helper()
	base := t.TempDir()
	lib := func(name string) string {
		dir := filepath.Join(base, "src", name)
		testgit.InitRepo(t, dir)
		testgit.WriteFile(t, dir, "f", name+"\n")
		commitAll(t, dir)
		return dir
	}
	addSub := func(dir, src, path string) {
		testgit.Git(t, dir, "-c", "protocol.file.allow=always", "submodule", "add", "-q", src, path)
		commitAll(t, dir)
	}
	c := lib("c")
	a := lib("a")
	addSub(a, c, "c")
	b := lib("b")
	top = filepath.Join(base, "top")
	testgit.InitRepo(t, top)
	testgit.WriteFile(t, top, "x", "x\n")
	commitAll(t, top)
	addSub(top, a, "a")
	addSub(top, b, "b")
	testgit.Git(t, top, "-c", "protocol.file.allow=always", "submodule", "update", "-q", "--init", "--recursive")
	return top
}

// An agent in a superproject can change the submodule, but an agent in a
// sibling submodule cannot.
func TestOwnsFromSuperproject(t *testing.T) {
	t.Parallel()
	top := newWorkspace(t)
	r := open(t, filepath.Join(top, "a", "c"))
	tests := []struct {
		dir  string
		want bool
	}{
		{top, true},
		{filepath.Join(top, "a"), true},
		{filepath.Join(top, "a", "c"), true},
		{filepath.Join(top, "b"), false},
		{filepath.Dir(top), false},
	}
	for _, tt := range tests {
		if got, err := r.Owns(t.Context(), tt.dir); got != tt.want || err != nil {
			t.Errorf("Owns(%q) = %v, %v, want %v, nil", tt.dir, got, err, tt.want)
		}
		if got := r.Near(tt.dir); got != (tt.dir != filepath.Dir(top)) {
			t.Errorf("Near(%q) = %v", tt.dir, got)
		}
	}
}
