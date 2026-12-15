package vcs_test

import (
	"path/filepath"
	"testing"

	"github.com/rednafi/rexdiff/internal/testgit"
	"github.com/rednafi/rexdiff/vcs"
)

func TestWorkspace(t *testing.T) {
	t.Parallel()
	top := newWorkspace(t)
	testgit.WriteFile(t, filepath.Join(top, "b"), "f", "changed\n")
	testgit.WriteFile(t, filepath.Join(top, "b"), "new", "new\n")

	r := open(t, filepath.Join(top, "a", "c"))
	got, err := r.Workspace(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	real := func(p string) string { q, _ := filepath.EvalSymlinks(p); return q }
	want := []vcs.Member{
		{Root: real(filepath.Join(top, "b")), Changes: 2},
		{Root: real(top)},
		{Root: real(filepath.Join(top, "a"))},
		{Root: real(filepath.Join(top, "a", "c"))},
	}
	if len(got) != len(want) {
		t.Fatalf("Workspace = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Workspace[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}
