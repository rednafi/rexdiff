package test

import (
	"path/filepath"
	"testing"

	"github.com/rednafi/rexdiff/internal/testgit"
)

// TestRepoPick starts rexdiff in a superproject, picks its submodule, and
// checks that rexdiff restarts on the submodule's changes.
func TestRepoPick(t *testing.T) {
	t.Parallel()
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(tmp, "src")
	testgit.InitRepo(t, src)
	testgit.WriteFile(t, src, "inner.txt", "one\n")
	commitAll(t, src)
	top := filepath.Join(tmp, "top")
	testgit.InitRepo(t, top)
	testgit.WriteFile(t, top, "outer.txt", "one\n")
	commitAll(t, top)
	testgit.Git(t, top, "-c", "protocol.file.allow=always", "submodule", "add", "-q", src, "svc")
	commitAll(t, top)
	testgit.WriteFile(t, top, "outer.txt", "two\n")
	testgit.WriteFile(t, filepath.Join(top, "svc"), "inner.txt", "two\n")

	tm := start(t, top, opts{})
	tm.waitFor("M outer.txt")
	tm.keys("R")
	tm.waitFor("review which repository?", "svc", "current")
	tm.keys("j", "enter")
	tm.waitFor("M inner.txt")
	tm.waitGone("M outer.txt")
}
