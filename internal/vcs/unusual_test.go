package vcs_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rednafi/rexdiff/internal/testgit"
	"github.com/rednafi/rexdiff/internal/vcs"
)

func initRepo(t *testing.T, args ...string) string {
	t.Helper()
	dir := t.TempDir()
	testgit.Git(t, dir, append([]string{"init", "-q", "-b", "main"}, args...)...)
	return dir
}

func statuses(t *testing.T, r *vcs.Repo) []string {
	t.Helper()
	tree, skipped, err := r.Snapshot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if skipped != "" {
		t.Logf("skipped: %s", skipped)
	}
	var out []string
	for _, f := range changes(t, r, head(t, r), tree) {
		out = append(out, f.Path)
	}
	return out
}

// TestSparseCheckout changes files outside the sparse checkout. The diff must have
// what git status lists, which for git 2.34 is only the new file. The files that are not on disk are no deletions, and
// nobody can open them.
func TestSparseCheckout(t *testing.T) {
	t.Parallel()
	dir := initRepo(t)
	for _, p := range []string{"in/a.txt", "in/deleted.txt", "out/b.txt", "gone/c.txt"} {
		testgit.WriteFile(t, dir, p, "1\n")
	}
	commitAll(t, dir)
	testgit.Git(t, dir, "sparse-checkout", "set", "--cone", "in")
	r := open(t, dir)
	testgit.WriteFile(t, dir, "out/b.txt", "changed\n")
	testgit.WriteFile(t, dir, "out/new.txt", "new\n")
	if err := os.Remove(filepath.Join(dir, "in/deleted.txt")); err != nil {
		t.Fatal(err)
	}
	var want []string
	for l := range strings.Lines(testgit.Git(t, dir, "status", "--porcelain", "-uall")) {
		want = append(want, strings.TrimSpace(l[len("XY "):]))
	}
	slices.Sort(want)
	if got := statuses(t, r); !slices.Equal(got, want) || !slices.Contains(got, "out/new.txt") {
		t.Errorf("the diff has %q, and git status has %q", got, want)
	}
	testgit.WriteFile(t, dir, ".gitignore", "new.txt\n")
	if got := statuses(t, r); slices.Contains(got, "out/new.txt") {
		t.Errorf("the diff has %q, but git ignores out/new.txt now", got)
	}
	es, err := r.Files(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		if _, err := os.Lstat(filepath.Join(dir, e.Path)); err != nil {
			t.Errorf("Files has %s, which is not on disk", e.Path)
		}
	}
	if !slices.ContainsFunc(es, func(e vcs.Entry) bool { return e.Path == "in/a.txt" }) {
		t.Errorf("Files = %+v, want in/a.txt in it", es)
	}
}

// TestSHA256 has a repository with the other kind of object IDs.
func TestSHA256(t *testing.T) {
	t.Parallel()
	dir := initRepo(t, "--object-format=sha256")
	testgit.WriteFile(t, dir, "a.txt", "1\n")
	r := open(t, dir)
	if got := statuses(t, r); !slices.Equal(got, []string{"a.txt"}) {
		t.Errorf("before the first commit, the diff has %q", got)
	}
	commitAll(t, dir)
	tree, err := r.ParentTree(t.Context(), "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if got := changes(t, r, tree, head(t, r)); len(got) != 1 || got[0].Path != "a.txt" {
		t.Errorf("the first commit has the changes %+v", got)
	}
}

// TestGitConfigDoesNotStopIt has settings that make git refuse what rexdiff asks.
func TestGitConfigDoesNotStopIt(t *testing.T) {
	t.Parallel()
	dir := initRepo(t)
	testgit.WriteFile(t, dir, "a.txt", "needle\n")
	testgit.WriteFile(t, dir, "ignored.txt", "1\n")
	commitAll(t, dir)
	testgit.WriteFile(t, dir, ".gitignore", "ignored.txt\n")
	commitAll(t, dir)
	for _, kv := range [][2]string{{"submodule.recurse", "true"}, {"core.autocrlf", "input"}, {"core.safecrlf", "true"}} {
		testgit.Git(t, dir, "config", kv[0], kv[1])
	}
	r := open(t, dir)
	testgit.WriteFile(t, dir, "win.txt", "one\r\n")
	if err := os.Remove(filepath.Join(dir, "ignored.txt")); err != nil {
		t.Fatal(err)
	}
	want := []string{"ignored.txt", "win.txt"}
	if got := statuses(t, r); !slices.Equal(got, want) {
		t.Errorf("the diff has %q, want %q", got, want)
	}
	testgit.WriteFile(t, dir, "ignored.txt", "back\r\n") // git add does not add it again
	if got := statuses(t, r); !slices.Equal(got, want) {
		t.Errorf("after ignored.txt came back, the diff has %q, want %q", got, want)
	}
	ms, _, err := r.Grep(t.Context(), "needle", 10, time.Minute)
	if err != nil || len(ms) != 1 {
		t.Errorf("Grep = %+v, %v, want one match", ms, err)
	}
}

// TestConflictGitCannotAdd has a conflict in a submodule that is not checked out.
// The rest of the changes must show.
func TestConflictGitCannotAdd(t *testing.T) {
	t.Parallel()
	src, dir := initRepo(t), initRepo(t)
	testgit.WriteFile(t, src, "x", "1\n")
	commitAll(t, src)
	testgit.Git(t, dir, "-c", "protocol.file.allow=always", "submodule", "add", "-q", src, "sub")
	commitAll(t, dir)
	sub := filepath.Join(dir, "sub")
	testgit.Git(t, dir, "branch", "side")
	for _, branch := range []string{"main", "side"} { // each has its own commit in sub
		testgit.Git(t, dir, "switch", "-q", branch)
		testgit.Git(t, dir, "submodule", "update", "-q")
		testgit.WriteFile(t, sub, branch, branch)
		commitAll(t, sub)
		commitAll(t, dir)
	}
	testgit.Git(t, dir, "switch", "-q", "main")
	testgit.Git(t, dir, "submodule", "deinit", "-q", "-f", "sub")
	// The merge fails, which testgit.Git does not accept.
	testgit.Git(t, dir, "-c", "alias.try=!git merge -q side >/dev/null 2>&1 || true", "try")
	r := open(t, dir)
	testgit.WriteFile(t, dir, "other.txt", "new\n")
	tree, skipped, err := r.Snapshot(t.Context())
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if got := changes(t, r, head(t, r), tree); !slices.ContainsFunc(got, func(f vcs.File) bool { return f.Path == "other.txt" }) {
		t.Errorf("the diff has %+v, want other.txt", got)
	}
	if !strings.Contains(skipped, "sub") {
		t.Errorf("skipped = %q, want the name of the submodule", skipped)
	}
	if got, err := r.Conflicts(t.Context()); err != nil || !slices.Equal(got, []string{"sub"}) {
		t.Errorf("after the snapshot, the index of the user has the conflicts %q, %v", got, err)
	}
}

// TestShallowClone has a commit whose parent is not in the clone. It must not look
// like the first commit, which adds each file.
func TestShallowClone(t *testing.T) {
	t.Parallel()
	src := initRepo(t)
	testgit.WriteFile(t, src, "keep.txt", "1\n")
	commitAll(t, src)
	testgit.Git(t, src, "branch", "old")
	testgit.WriteFile(t, src, "a.txt", "1\n")
	commitAll(t, src)
	dir := filepath.Join(t.TempDir(), "clone")
	testgit.Git(t, src, "clone", "-q", "--depth=1", "--no-single-branch", "file://"+src, dir)
	r := open(t, dir)
	if tree, err := r.ParentTree(t.Context(), "HEAD"); err == nil || !strings.Contains(err.Error(), "git fetch --unshallow") {
		t.Errorf("ParentTree = %s, %v, want an error that says what to do", tree, err)
	}
	_, err := r.MergeBaseCommit(t.Context(), "origin/old")
	if err == nil || !strings.Contains(err.Error(), "git fetch --unshallow") || strings.Contains(err.Error(), "exit status") {
		t.Errorf("MergeBaseCommit: %v, want an error that says what to do", err)
	}
}

// TestOpenNoDirectory opens what is not a directory. The error must not blame git.
func TestOpenNoDirectory(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "file")
	testgit.WriteFile(t, filepath.Dir(file), "file", "x")
	_, err := vcs.Open(t.Context(), testgit.ToolEnv(t), file)
	if err == nil || !strings.Contains(err.Error(), file) || strings.Contains(err.Error(), "git ") {
		t.Errorf("Open: %v, want an error about the file", err)
	}
}
