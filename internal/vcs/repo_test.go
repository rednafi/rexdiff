package vcs_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
	"unicode/utf8"

	"github.com/rednafi/rexdiff/internal/proc"
	"github.com/rednafi/rexdiff/internal/testgit"
	"github.com/rednafi/rexdiff/internal/vcs"
)

// testRepo has "init" on main and "b" on feat, which is checked out. It
// also has an edit, an untracked file and ignored files.
var testRepo = testgit.NewFixture(func(tb testing.TB, dir string) {
	tb.Helper()
	testgit.InitRepo(tb, dir)
	run := func(args ...string) {
		tb.Helper()
		testgit.Git(tb, dir, args...)
	}
	testgit.WriteFile(tb, dir, "a.txt", "one\n")
	run("add", ".")
	run("commit", "-qm", "init")
	run("checkout", "-qb", "feat")
	testgit.WriteFile(tb, dir, "b.txt", "bee\n")
	run("add", ".")
	run("commit", "-qm", "b")
	testgit.WriteFile(tb, dir, "a.txt", "one\ntwo\n")
	testgit.WriteFile(tb, dir, "new.txt", "untracked\n")
	testgit.WriteFile(tb, dir, ".gitignore", "ignored.txt\nbuild/\n")
	testgit.WriteFile(tb, dir, "ignored.txt", "x\n")
	testgit.WriteFile(tb, dir, "build/out", "x\n")
})

func openTestRepo(t *testing.T) (*vcs.Repo, string) {
	t.Helper()
	return openTestRepoEnv(t, testgit.ToolEnv(t))
}

func openTestRepoEnv(t *testing.T, env []string) (*vcs.Repo, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "a repo ") // the trailing space must survive
	testRepo.Copy(t, dir)

	return openEnv(t, filepath.Join(dir, "build"), env), dir
}

func open(t *testing.T, dir string) *vcs.Repo {
	t.Helper()
	return openEnv(t, dir, testgit.ToolEnv(t))
}

func openEnv(t *testing.T, dir string, env []string) *vcs.Repo {
	t.Helper()
	r, err := vcs.Open(t.Context(), env, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r
}

// gitLink lets a test remove git from the PATH of an open repository.
func gitLink(t *testing.T) (env []string, link string) {
	t.Helper()
	bin := t.TempDir()
	testgit.LinkGit(t, bin)
	return append(testgit.Env(), "PATH="+bin), filepath.Join(bin, "git")
}

func removeGit(t *testing.T, link string) {
	t.Helper()
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
}

func snapshot(t *testing.T, r *vcs.Repo) string {
	t.Helper()
	tree, _, err := r.Snapshot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func head(t *testing.T, r *vcs.Repo) string {
	t.Helper()
	tree, err := r.Tree(t.Context(), "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func parent(t *testing.T, r *vcs.Repo, rev string) string {
	t.Helper()
	tree, err := r.ParentTree(t.Context(), rev)
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func changes(t *testing.T, r *vcs.Repo, oldTree, newTree string) []vcs.File {
	t.Helper()
	fs, err := r.Diff(t.Context(), oldTree, newTree)
	if err != nil {
		t.Fatal(err)
	}
	return fs
}

func names(fs []vcs.File) string {
	var n []string
	for _, f := range fs {
		n = append(n, string(f.Status)+f.Path)
	}
	return strings.Join(n, " ")
}

func uncommitted(t *testing.T, r *vcs.Repo) string {
	t.Helper()
	return names(changes(t, r, head(t, r), snapshot(t, r)))
}

func paths(es []vcs.Entry) []string {
	var out []string
	for _, e := range es {
		if e.Ignored {
			out = append(out, "!"+e.Path)
		} else {
			out = append(out, e.Path)
		}
	}
	return out
}

func TestScopes(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	ctx := t.Context()

	now := snapshot(t, r)
	unc := changes(t, r, head(t, r), now)
	if got := names(unc); got != "A.gitignore Ma.txt Anew.txt" {
		t.Fatalf("Diff(HEAD, snapshot) = %s, want A.gitignore Ma.txt Anew.txt", got)
	}
	if unc[1].OldText != "one\n" || unc[1].NewText != "one\ntwo\n" {
		t.Errorf("Diff(HEAD, snapshot) for a.txt: Old %q, New %q, want %q, %q",
			unc[1].OldText, unc[1].NewText, "one\n", "one\ntwo\n")
	}

	mb, err := r.MergeBaseTree(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	if got := names(changes(t, r, mb, now)); got != "A.gitignore Ma.txt Ab.txt Anew.txt" {
		t.Errorf("Diff(merge base, snapshot) = %s, want A.gitignore Ma.txt Ab.txt Anew.txt", got)
	}
	_, err = r.MergeBaseTree(ctx, "nosuchbranch")
	if _, ok := errors.AsType[*exec.ExitError](err); !ok {
		t.Errorf("MergeBaseTree(nosuchbranch) = %v, want the error of git", err)
	}

	testgit.WriteFile(t, dir, "new.txt", "untracked\nmore\n")
	tf := changes(t, r, now, snapshot(t, r))
	if got := names(tf); got != "Mnew.txt" || tf[0].NewText != "untracked\nmore\n" {
		t.Errorf("Diff(turn start, snapshot) = %s, want Mnew.txt with the new line", got)
	}

	// SnapshotTree must not change the real index.
	st := testgit.Git(t, dir, "status", "--porcelain")
	if !strings.Contains(st, "?? new.txt") {
		t.Errorf("git status after Snapshot = %q, want ?? new.txt", st)
	}

	cs, err := r.Commits(ctx, "")
	if err != nil || len(cs) != 2 || cs[0].Subject != "b" || cs[1].Subject != "init" {
		t.Fatalf("Commits = %+v, %v, want b and init", cs, err)
	}
	tree, err := r.Tree(ctx, cs[0].SHA)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(changes(t, r, parent(t, r, cs[0].SHA), tree)); got != "Ab.txt" {
		t.Errorf("Diff(parent of b, b) = %s, want Ab.txt", got)
	}
	const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
	if got := parent(t, r, cs[1].SHA); got != emptyTree {
		t.Errorf("parent of the root commit = %s, want the empty tree", got)
	}
}

func TestMissingCommit(t *testing.T) {
	t.Parallel()
	// Returning the empty tree would be wrong, because then every file
	// would appear as added.
	r, dir := openTestRepo(t)
	ctx := t.Context()
	cs, err := r.Commits(ctx, "")
	if err != nil || len(cs) != 2 {
		t.Fatalf("Commits = %+v, %v, want two commits", cs, err)
	}
	remove := func(sha string) {
		t.Helper()
		obj := filepath.Join(dir, ".git", "objects", sha[:2], sha[2:])
		if err := os.Remove(obj); err != nil {
			t.Fatal(err)
		}
	}
	remove(cs[1].SHA)
	if id, err := r.ParentTree(ctx, "HEAD"); err == nil {
		t.Errorf("ParentTree(HEAD) = %s with no parent commit, want an error", id)
	}
	if id, err := r.ParentTree(ctx, "nope"); err == nil {
		t.Errorf("ParentTree(nope) = %s, want an error", id)
	}
	remove(cs[0].SHA)
	if id, err := r.Tree(ctx, "HEAD"); err == nil {
		t.Errorf("Tree(HEAD) = %s with no HEAD commit, want an error", id)
	}
}

// An empty old version would show each line of the file as new.
func TestDiffLostVersion(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	id := strings.TrimSpace(testgit.Git(t, dir, "rev-parse", "HEAD:a.txt"))
	if err := os.Remove(filepath.Join(dir, ".git", "objects", id[:2], id[2:])); err != nil {
		t.Fatal(err)
	}
	got := changes(t, r, head(t, r), snapshot(t, r))
	if names(got) != "A.gitignore Ma.txt Anew.txt" || !errors.Is(got[1].Err, vcs.ErrLost) || got[1].NewText != "" {
		t.Errorf("Diff = %+v, want a.txt with ErrLost", got)
	}
}

// A second Diff must not return stale cached content.
func TestDiffManyFiles(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	const n = 600
	name := func(i int) string { return fmt.Sprintf("many/f%03d.txt", i) }
	for i := range n {
		testgit.WriteFile(t, dir, name(i), fmt.Sprintf("old %d\n", i))
	}
	testgit.Git(t, dir, "add", ".")
	testgit.Git(t, dir, "commit", "-qm", "many")
	for i := range n {
		testgit.WriteFile(t, dir, name(i), fmt.Sprintf("new %d\n", i))
	}
	check := func(edited string) {
		t.Helper()
		got := map[string]vcs.File{}
		for _, f := range changes(t, r, head(t, r), snapshot(t, r)) {
			got[f.Path] = f
		}
		for i := range n {
			want := fmt.Sprintf("new %d\n", i)
			if i == 7 && edited != "" {
				want = edited
			}
			if f := got[name(i)]; f.OldText != fmt.Sprintf("old %d\n", i) || f.NewText != want {
				t.Fatalf("%s: Old %q, New %q, want %q", name(i), f.OldText, f.NewText, want)
			}
		}
	}
	check("")
	testgit.WriteFile(t, dir, name(7), "edited\n")
	check("edited\n")
}

// The limits apply to each version of a file separately.
func TestDiffSkipsBinaryAndBigFiles(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	full := strings.Repeat("x", 1_999_999) + "\n" // exactly at the byte limit
	lines := strings.Repeat("x\n", 50_000)        // exactly at the line limit
	limit := strings.Repeat("y\n", 50_000)
	testgit.WriteFile(t, dir, "bytes", full)
	testgit.WriteFile(t, dir, "lines", lines)
	testgit.WriteFile(t, dir, "limit", limit)
	testgit.Git(t, dir, "add", ".")
	testgit.Git(t, dir, "commit", "-qm", "base")
	testgit.WriteFile(t, dir, "bytes", "y"+full)
	testgit.WriteFile(t, dir, "lines", "y\n"+lines)
	testgit.WriteFile(t, dir, "limit", "z"+limit[2:])
	err := os.CopyFS(dir, fstest.MapFS{
		"bin": {Data: []byte("a\x00b")},
		// The NUL byte in "late" is past the 8000 bytes that git checks.
		"late": {Data: []byte(strings.Repeat("x", 9000) + "\x00")},
		"big":  {Data: []byte(strings.Repeat("x\n", 50_001))},
		"huge": {Data: []byte(strings.Repeat("x", 2_000_001))},
		// Skipped files must not break the reads after them.
		"small": {Data: []byte("after\n")},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]vcs.File{}
	for _, f := range changes(t, r, head(t, r), snapshot(t, r)) {
		got[f.Path] = f
	}
	for _, p := range []string{"bin", "late"} {
		if f := got[p]; !errors.Is(f.Err, vcs.ErrBinary) || f.NewText != "" {
			t.Errorf("%s: %+v, want Err ErrBinary with no New", p, f)
		}
	}
	for _, p := range []string{"bytes", "lines", "big", "huge"} {
		if f := got[p]; !errors.Is(f.Err, vcs.ErrTooBig) || f.OldText != "" || f.NewText != "" {
			t.Errorf("%s: Err = %v, Old has %d bytes, New has %d bytes, want ErrTooBig, 0, 0",
				p, f.Err, len(f.OldText), len(f.NewText))
		}
	}
	if f := got["limit"]; f.Err != nil || f.NewText != "z"+limit[2:] {
		t.Errorf("limit: Err = %v, New has %d bytes, want nil, %d",
			f.Err, len(f.NewText), len(limit)-1)
	}
	if f := got["small"]; f.NewText != "after\n" {
		t.Errorf("small: New = %q, want %q", f.NewText, "after\n")
	}
	for p, want := range map[string]error{
		"bin":   vcs.ErrBinary,
		"late":  vcs.ErrBinary,
		"big":   vcs.ErrTooBig,
		"huge":  vcs.ErrTooBig,
		"bytes": vcs.ErrTooBig,
		"lines": vcs.ErrTooBig,
		"limit": nil,
	} {
		if _, err := r.ReadFile(p); !errors.Is(err, want) {
			t.Errorf("ReadFile(%s): err = %v, want %v", p, err, want)
		}
	}
}

func TestDiffTotalLimit(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	big := strings.Repeat("x", 999) + "\n"
	for _, p := range []string{"big1", "big2", "big3"} {
		testgit.WriteFile(t, dir, p, big)
	}
	// The other changes take less than 100 bytes, so big3 is the file that
	// passes the limit, and new.txt after it still fits.
	r.SetMaxDiffBytes(2100)
	for range 2 {
		got := map[string]vcs.File{}
		for _, f := range changes(t, r, head(t, r), snapshot(t, r)) {
			got[f.Path] = f
		}
		for _, p := range []string{"big1", "big2"} {
			if f := got[p]; f.Err != nil || f.NewText != big {
				t.Errorf("%s: Err = %v, New has %d bytes, want nil, %d", p, f.Err, len(f.NewText), len(big))
			}
		}
		if f := got["big3"]; !errors.Is(f.Err, vcs.ErrDiffTooBig) || f.NewText != "" {
			t.Errorf("big3: Err = %v, New has %d bytes, want ErrDiffTooBig, 0", f.Err, len(f.NewText))
		}
		if f := got["new.txt"]; f.Err != nil || f.NewText != "untracked\n" {
			t.Errorf("new.txt: Err = %v, New = %q, want nil, %q", f.Err, f.NewText, "untracked\n")
		}
	}
}

// TestDiffTooManyFiles uses paths that start with ':', like git's
// metadata, and renames, which have two paths.
func TestDiffTooManyFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	testgit.InitRepo(t, dir)
	const renamed, added = 5, 20_000
	var b strings.Builder
	b.WriteString("blob\nmark :1\ndata 2\nx\n")
	for i := range renamed {
		text := fmt.Sprintf("file %d\nwith some text\n", i)
		fmt.Fprintf(&b, "blob\nmark :%d\ndata %d\n%s", i+2, len(text), text)
	}
	b.WriteString("commit refs/heads/main\ncommitter a <a@b> 0 +0000\ndata 4\nold\n")
	for i := range renamed {
		fmt.Fprintf(&b, "M 100644 :%d old/%d\n", i+2, i)
	}
	b.WriteString("commit refs/heads/main\ncommitter a <a@b> 1 +0000\ndata 4\nnew\n")
	for i := range renamed {
		fmt.Fprintf(&b, "R old/%d :renamed%d\n", i, i)
	}
	for i := range added {
		fmt.Fprintf(&b, "M 100644 :1 :added%d\n", i)
	}
	cmd := proc.Command(t.Context(), testgit.ToolEnv(t), "git", "fast-import", "--quiet")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(b.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git fast-import: %v: %s", err, out)
	}
	r := open(t, dir)
	oldTree, newTree := parent(t, r, "main"), strings.TrimSpace(testgit.Git(t, dir, "rev-parse", "main^{tree}"))
	_, err := r.Diff(t.Context(), oldTree, newTree)
	if e, ok := errors.AsType[*vcs.TooManyFilesError](err); !ok || e.Count != renamed+added {
		t.Errorf("Diff: err = %v, want a TooManyFilesError with Count = %d", err, renamed+added)
	}
}

func TestFilesInConflict(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	testgit.InitRepo(t, dir)
	run := func(args ...string) {
		t.Helper()
		testgit.Git(t, dir, args...)
	}
	testgit.WriteFile(t, dir, "f.txt", "base\n")
	run("add", ".")
	run("commit", "-qm", "base")
	run("checkout", "-qb", "other")
	testgit.WriteFile(t, dir, "f.txt", "other\n")
	run("commit", "-qam", "other")
	run("checkout", "-q", "main")
	testgit.WriteFile(t, dir, "f.txt", "main\n")
	run("commit", "-qam", "main")
	cmd := proc.Command(t.Context(), testgit.ToolEnv(t), "git", "merge", "other")
	cmd.Dir = dir
	if err := cmd.Run(); err == nil {
		t.Fatal("git merge other: no error, want a conflict")
	}
	r := open(t, dir)
	es, err := r.Files(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := paths(es), []string{"f.txt"}; !slices.Equal(got, want) {
		t.Errorf("Files = %q, want %q", got, want)
	}
}

func TestWorktree(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	ctx := t.Context()

	es, err := r.Files(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := ".gitignore a.txt b.txt !build/ !ignored.txt new.txt"
	if got := strings.Join(paths(es), " "); got != want {
		t.Errorf("Files = %s, want %s", got, want)
	}

	testgit.WriteFile(t, dir, "build/sub/x", "x\n")
	ignored := paths(r.IgnoredDir("build"))
	if want := []string{"!build/out", "!build/sub/"}; !slices.Equal(ignored, want) {
		t.Errorf("IgnoredDir(build) = %q, want %q", ignored, want)
	}
	if es := r.IgnoredDir("no such dir"); len(es) != 0 {
		t.Errorf("IgnoredDir(no such dir) = %v, want none", es)
	}

	// A query with an upper case letter is case-sensitive.
	if ms, _, err := r.Grep(ctx, "TWO", 10, time.Minute); err != nil || len(ms) != 0 {
		t.Errorf("Grep(TWO) = %+v, %v, want none, nil", ms, err)
	}
	// git quotes this name unless it is run with -z.
	testgit.WriteFile(t, dir, "a:é\n.txt", "x: Two\n")
	ms, _, err := r.Grep(ctx, "x: two", 10, time.Minute)
	match := vcs.Match{Path: "a:é\n.txt", Line: 1, Text: "x: Two"}
	if err != nil || len(ms) != 1 || ms[0] != match {
		t.Errorf("Grep(x: two) = %+v, %v, want [%+v], nil", ms, err, match)
	}
	if ms, _, err := r.Grep(ctx, "nothing has this", 10, time.Minute); err != nil || len(ms) != 0 {
		t.Errorf("Grep with no match = %+v, %v, want none, nil", ms, err)
	}

	if s, err := r.ReadFile("a.txt"); err != nil || s != "one\ntwo\n" {
		t.Errorf("ReadFile(a.txt) = %q, %v, want %q, nil",
			s, err, "one\ntwo\n")
	}
	tests := []struct {
		path string
		want bool
	}{
		{filepath.Join(dir, "build"), true},
		{filepath.Dir(dir), false},
		{dir + "x", false}, // a sibling whose name starts with the root's name
	}
	for _, tt := range tests {
		if got := r.Contains(tt.path); got != tt.want {
			t.Errorf("Contains(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestPathFrom(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	parent, name := filepath.Dir(dir), filepath.Base(dir)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(parent, link); err != nil {
		t.Fatal(err)
	}
	docs := filepath.Join(parent, "docs")
	if err := os.Mkdir(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	tests := []struct{ dir, want string }{
		{parent, name},
		{link, name},
		{dir, "."},
		{filepath.Join(dir, "build"), ".."},
		{docs, filepath.Join("..", name)},
		{"", ""},
	}
	for _, tt := range tests {
		if got := r.PathFrom(tt.dir); got != tt.want {
			t.Errorf("PathFrom(%q) = %q, want %q", tt.dir, got, tt.want)
		}
	}
}

func TestOwns(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	nested := filepath.Join(dir, "build", "nested")
	testgit.InitRepo(t, nested)
	tests := []struct {
		dir  string
		want bool
	}{
		{dir, true},
		{filepath.Join(dir, "build"), true},
		{nested, false},
		{"build", false},
		{"", false},
		{filepath.Dir(dir), false},
		{filepath.Join(dir, "gone"), false},
	}
	for _, tt := range tests {
		if got, err := r.Owns(t.Context(), tt.dir); got != tt.want || err != nil {
			t.Errorf("Owns(%q) = %v, %v, want %v, nil", tt.dir, got, err, tt.want)
		}
	}
}

// TestOwnsWithoutGit checks that a path outside the root needs no git.
func TestOwnsWithoutGit(t *testing.T) {
	t.Parallel()
	env, link := gitLink(t)
	r, dir := openTestRepoEnv(t, env)
	removeGit(t, link)
	if _, err := r.Owns(t.Context(), dir); err == nil {
		t.Error("Owns without git gives no error")
	}
	if got, err := r.Owns(t.Context(), filepath.Dir(dir)); got || err != nil {
		t.Errorf("Owns(outside) without git = %v, %v, want false, nil", got, err)
	}
}

func TestRefs(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	ctx := t.Context()
	if bs, err := r.Branches(ctx); err != nil || strings.Join(bs, " ") != "feat main" {
		t.Errorf("Branches = %v, %v, want [feat main], nil", bs, err)
	}
	if b, err := r.DefaultBase(ctx); err != nil || b != "main" {
		t.Errorf("DefaultBase = %q, %v, want main", b, err)
	}
	// origin/main hides main. origin/HEAD and other remotes are not listed.
	// The branch old has the oldest commit, so it comes last.
	for _, remote := range []string{"origin", "up"} {
		testgit.Git(t, dir, "update-ref", "refs/remotes/"+remote+"/main", "main")
		testgit.Git(t, dir, "symbolic-ref", "refs/remotes/"+remote+"/HEAD",
			"refs/remotes/"+remote+"/main")
	}
	obj := t.TempDir()
	const who = "A <a@example.com> 946684800 +0000\n"
	testgit.WriteFile(t, obj, "old", "tree "+testgit.Git(t, dir, "rev-parse", "main^{tree}")+
		"author "+who+"committer "+who+"\nold\n")
	old := testgit.Git(t, dir, "hash-object", "-t", "commit", "-w", filepath.Join(obj, "old"))
	testgit.Git(t, dir, "update-ref", "refs/heads/old", strings.TrimSpace(old))
	want := "feat origin/main old"
	if bs, err := r.Branches(ctx); err != nil || strings.Join(bs, " ") != want {
		t.Errorf("Branches with remotes = %v, %v, want %s", bs, err, want)
	}
	if _, err := r.ResolveRev(ctx, "nosuchref"); err == nil {
		t.Error("ResolveRev(nosuchref): no error, want an error")
	}
	if !r.InHistory(ctx, "main") || !r.InHistory(ctx, "HEAD") || r.InHistory(ctx, "old") {
		t.Error("InHistory: want main and HEAD, and not old")
	}
	testgit.Git(t, dir, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/gone")
	if b, err := r.DefaultBase(ctx); err != nil || b != "main" {
		t.Errorf("DefaultBase with a dangling origin/HEAD = %q, %v, want main", b, err)
	}

	stopped, cancel := proc.WithCancel(ctx, "test")
	cancel(nil)
	if b, err := r.DefaultBase(stopped); err == nil {
		t.Errorf("DefaultBase when git fails = %q, want an error", b)
	}

	empty := t.TempDir()
	testgit.InitRepo(t, empty)
	if b, err := open(t, empty).DefaultBase(ctx); err != nil || b != "HEAD" {
		t.Errorf("DefaultBase with no commit = %q, %v, want HEAD, nil", b, err)
	}
	if b, err := open(t, empty).Branch(ctx); err != nil || b != "main" {
		t.Errorf("Branch with no commit = %q, %v, want main, nil", b, err)
	}
}

func TestEditor(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	if got := r.GitEditor(t.Context()); got != "" {
		t.Errorf("Editor with no core.editor = %q, want \"\"", got)
	}
	testgit.Git(t, dir, "config", "core.editor", "vim -f")
	if got := r.GitEditor(t.Context()); got != "vim -f" {
		t.Errorf("Editor = %q, want \"vim -f\"", got)
	}
}

func TestDiffRenameAndSubmodule(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	testgit.InitRepo(t, dir)
	testgit.WriteFile(t, dir, "old.txt", "one\ntwo\nthree\n")
	const (
		a = "1111111111111111111111111111111111111111"
		b = "2222222222222222222222222222222222222222"
	)
	testgit.Git(t, dir, "add", ".")
	testgit.Git(t, dir, "update-index", "--add", "--cacheinfo", "160000,"+a+",sub")
	testgit.Git(t, dir, "commit", "-qm", "one")
	testgit.Git(t, dir, "mv", "old.txt", "new.txt")
	testgit.Git(t, dir, "update-index", "--cacheinfo", "160000,"+b+",sub")
	testgit.Git(t, dir, "commit", "-qm", "two")

	ctx := t.Context()
	r := open(t, dir)
	oldTree, newTree := parent(t, r, "HEAD"), head(t, r)
	got, err := r.Diff(ctx, oldTree, newTree)
	if err != nil {
		t.Fatal(err)
	}
	want := []vcs.File{
		{
			Path:    "new.txt",
			OldPath: "old.txt",
			Status:  vcs.StatusRenamed,
			OldText: "one\ntwo\nthree\n",
			NewText: "one\ntwo\nthree\n",
		},
		{
			Path:    "sub",
			Status:  vcs.StatusModified,
			OldText: "Subproject commit " + a + "\n",
			NewText: "Subproject commit " + b + "\n",
		},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Diff = \n%+v\nwant:\n%+v", got, want)
	}
}

func TestDiffTypeChange(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	testgit.InitRepo(t, dir)
	const path, target = "config", "shared.conf"
	testgit.WriteFile(t, dir, target, "timeout = 10\n")
	link := filepath.Join(dir, path)
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	testgit.Git(t, dir, "add", ".")
	testgit.Git(t, dir, "commit", "-qm", "add config link")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	testgit.WriteFile(t, dir, path, target)

	r := open(t, dir)
	got, err := r.Diff(t.Context(), head(t, r), snapshot(t, r))
	if err != nil {
		t.Fatal(err)
	}
	want := []vcs.File{{
		Path: path, Status: vcs.StatusModified,
		OldText: target, NewText: target,
		OldMode: "120000", NewMode: "100644",
	}}
	if !slices.Equal(got, want) {
		t.Errorf("Diff = %+v, want %+v", got, want)
	}
}

func TestOpenOutsideARepo(t *testing.T) {
	t.Parallel()
	// git translates its errors, if it has the language.
	env := append(testgit.ToolEnv(t), "LC_ALL=de_DE.UTF-8", "LANGUAGE=de")
	bare, broken := t.TempDir(), t.TempDir()
	testgit.Git(t, bare, "init", "-q", "--bare")
	testgit.WriteFile(t, broken, ".git", "gitdir: gone\n")
	for _, dir := range []string{t.TempDir(), bare} {
		if _, err := vcs.Open(t.Context(), env, dir); !errors.Is(err, vcs.ErrNoWorkTree) {
			t.Errorf("Open outside a working tree = %v, want ErrNoWorkTree", err)
		}
	}
	if _, err := vcs.Open(t.Context(), env, broken); err == nil || errors.Is(err, vcs.ErrNoWorkTree) {
		t.Errorf("Open in a broken repository = %v, want an error other than ErrNoWorkTree", err)
	}
}

func TestFindRepos(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, name := range []string{"a", "a/inner", "b/c/d", "b/c/e/deep", ".github", ".hidden/repo", "locked/repo"} {
		testgit.InitRepo(t, filepath.Join(dir, name))
	}
	testgit.Git(t, filepath.Join(dir, "a"), "commit", "-qm", "one", "--allow-empty")
	testgit.Git(t, filepath.Join(dir, "a"), "worktree", "add", "-q", "../tree")
	locked := filepath.Join(dir, "locked")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}

	got, err := vcs.FindRepos(t.Context(), link, 3)
	if want := []string{".github", "a", "b/c/d", "tree"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("FindRepos = %q, %v, want %q, nil", got, err, want)
	}
}

func TestChangedSubmodules(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	lib := filepath.Join(t.TempDir(), "lib")
	testRepo.Copy(t, lib)
	for _, name := range []string{"clean", "edited", "moved", "new file"} {
		testgit.Git(t, dir, "-c", "protocol.file.allow=always", "submodule", "add", "-q", lib, name)
	}
	// The setting of the parent also applies in its submodules.
	testgit.Git(t, dir, "config", "status.showUntrackedFiles", "no")
	testgit.WriteFile(t, dir, "edited/a.txt", "edited\n")
	testgit.Git(t, filepath.Join(dir, "moved"), "commit", "-qm", "moved", "--allow-empty")
	testgit.WriteFile(t, dir, "new file/new.txt", "new\n")

	got, err := r.ChangedSubmodules(t.Context())
	if want := []string{"edited", "new file"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("ChangedSubmodules = %q, %v, want %q, nil", got, err, want)
	}
}

func TestSubmodulesAndSuperproject(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	ctx := t.Context()
	if sp, err := r.Superproject(ctx); err != nil || sp != "" {
		t.Fatalf("Superproject(root) = %q, %v, want \"\", nil", sp, err)
	}
	lib := filepath.Join(t.TempDir(), "lib")
	testRepo.Copy(t, lib)
	for _, name := range []string{"checked", "deinit"} {
		testgit.Git(t, dir, "-c", "protocol.file.allow=always", "submodule", "add", "-q", lib, name)
	}
	testgit.Git(t, dir, "commit", "-qm", "subs")
	testgit.Git(t, dir, "submodule", "deinit", "-q", "-f", "deinit")

	subs, err := r.Submodules(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, s := range subs {
		got[s.Path] = s.CheckedOut
	}
	if !got["checked"] || got["deinit"] {
		t.Errorf("Submodules CheckedOut = %v, want checked=true, deinit=false", got)
	}

	subRepo := open(t, filepath.Join(dir, "checked"))
	if sp, err := subRepo.Superproject(ctx); err != nil || sp != r.Root() {
		t.Errorf("Superproject(sub) = %q, %v, want %q, nil", sp, err, r.Root())
	}
}

func TestSubmodulesEmptyGitmodules(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	ctx := t.Context()

	testgit.WriteFile(t, dir, ".gitmodules", "")
	if subs, err := r.Submodules(ctx); err != nil || len(subs) != 0 {
		t.Errorf("Submodules(empty .gitmodules) = %+v, %v, want nil, nil", subs, err)
	}

	testgit.WriteFile(t, dir, ".gitmodules", "# no submodule paths\n[core]\n\tfoo = bar\n")
	if subs, err := r.Submodules(ctx); err != nil || len(subs) != 0 {
		t.Errorf("Submodules(no path keys) = %+v, %v, want nil, nil", subs, err)
	}
}

func TestNewRepo(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, root string }{
		{"plain root", "repo"},
		{"newline in root", "a\nb"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := filepath.Join(t.TempDir(), tt.root)
			testgit.InitRepo(t, dir)
			testgit.WriteFile(t, dir, "a.txt", "one\n")
			r, err := vcs.Open(t.Context(), testgit.ToolEnv(t), dir)
			if err != nil {
				t.Fatal(err)
			}
			if want, _ := filepath.EvalSymlinks(dir); r.Root() != want {
				t.Errorf("Root = %q, want %q", r.Root(), want)
			}
			if got := uncommitted(t, r); got != "Aa.txt" {
				t.Errorf("Diff(HEAD, Snapshot) = %s, want Aa.txt", got)
			}
		})
	}
}

// Only a missing index counts as empty. An unreadable index is an error.
func TestSnapshotBadIndex(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	idx := filepath.Join(dir, ".git", "index")
	if err := os.Remove(idx); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("index", idx); err != nil { // a link to itself
		t.Fatal(err)
	}
	if tree, _, err := r.Snapshot(t.Context()); err == nil {
		t.Errorf("Snapshot with a bad index = %s, want an error", tree)
	}
}

// The private index of a snapshot can break. The next snapshot must work.
func TestSnapshotRecovers(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	r, dir := openTestRepoEnv(t, append(testgit.ToolEnv(t), "TMPDIR="+tmp))
	// git add reads a file again if it is as new as the index.
	then := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, name := range []string{".gitignore", "a.txt", "new.txt"} {
		if err := os.Chtimes(filepath.Join(dir, name), then, then); err != nil {
			t.Fatal(err)
		}
	}
	want := uncommitted(t, r)
	recovers := func(after string) {
		t.Helper()
		if tree, _, err := r.Snapshot(t.Context()); err == nil {
			t.Fatalf("Snapshot after %s = %s, want an error, or the test checks nothing", after, tree)
		}
		if got := uncommitted(t, r); got != want {
			t.Errorf("the second Diff(HEAD, Snapshot) after %s = %s, want %s", after, got, want)
		}
	}

	testgit.Git(t, dir, "gc", "-q", "--prune=now")
	recovers("git gc")

	indexes, err := filepath.Glob(filepath.Join(tmp, "*", "index"))
	if err != nil || len(indexes) != 1 {
		t.Fatalf("private indexes = %q, %v, want one", indexes, err)
	}
	testgit.WriteFile(t, filepath.Dir(indexes[0]), "index.lock", "")
	recovers("the kill of a git with the lock")
}

// git cannot add a file that it cannot read. The snapshot has the others.
func TestSnapshotSkips(t *testing.T) {
	t.Parallel()
	if os.Getuid() == 0 {
		t.Skip("root can read each file")
	}
	r, dir := openTestRepo(t)
	if err := os.Chmod(filepath.Join(dir, "a.txt"), 0); err != nil {
		t.Fatal(err)
	}
	testgit.WriteFile(t, dir, "last.txt", "x\n")
	tree, skipped, err := r.Snapshot(t.Context())
	if want := `open("a.txt"): Permission denied`; err != nil || skipped != want {
		t.Errorf("Snapshot = %q, %v, want %q, nil", skipped, err, want)
	}
	if got := names(changes(t, r, head(t, r), tree)); got != "A.gitignore Alast.txt Anew.txt" {
		t.Errorf("Diff(HEAD, Snapshot) = %s, want A.gitignore Alast.txt Anew.txt", got)
	}
}

// An open repository that loses its .git must not become the one above it.
func TestGitDirGone(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	outer := filepath.Dir(dir)
	testgit.InitRepo(t, outer)
	if err := os.Rename(filepath.Join(dir, ".git"), filepath.Join(outer, "away")); err != nil {
		t.Fatal(err)
	}
	if tree, err := r.Tree(t.Context(), "HEAD"); err == nil {
		t.Errorf("Tree(HEAD) = %s with no .git, want an error", tree)
	}
	if tree, _, err := r.Snapshot(t.Context()); err == nil {
		t.Errorf("Snapshot = %s with no .git, want an error", tree)
	}
}

func TestSnapshotRacyEdit(t *testing.T) {
	t.Parallel()
	// git detects "racily clean" files by comparing with the index's
	// modification time, so the copy of the index must keep that time.
	r, dir := openTestRepo(t)
	testgit.Git(t, dir, "config", "core.trustctime", "false")
	testgit.Git(t, dir, "add", "-A")
	testgit.Git(t, dir, "commit", "-qm", "all")
	then := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	touch := func(name string) {
		t.Helper()
		if err := os.Chtimes(filepath.Join(dir, name), then, then); err != nil {
			t.Fatal(err)
		}
	}
	testgit.WriteFile(t, dir, "b.txt", "bee\n")
	touch("b.txt")
	testgit.Git(t, dir, "update-index", "--really-refresh")
	touch(".git/index")
	testgit.WriteFile(t, dir, "b.txt", "BEE\n") // same size; touch then restores the time
	touch("b.txt")

	if got := uncommitted(t, r); got != "Mb.txt" {
		t.Errorf("Diff(HEAD, Snapshot) = %s, want Mb.txt", got)
	}
}

// The private index still has the old text of new.txt. git rm refuses to
// drop such a file without -f, and each snapshot then fails.
func TestSnapshotEditedThenIgnored(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	if got := uncommitted(t, r); !strings.Contains(got, "Anew.txt") {
		t.Fatalf("Diff(HEAD, Snapshot) = %s, want Anew.txt in it", got)
	}
	testgit.WriteFile(t, dir, "new.txt", "edited\n")
	testgit.WriteFile(t, dir, ".gitignore", "ignored.txt\nbuild/\nnew.txt\n")
	if got := uncommitted(t, r); strings.Contains(got, "new.txt") {
		t.Errorf("Diff(HEAD, Snapshot) = %s, want no new.txt", got)
	}
}

// git still tracks a staged file that a pattern ignores. After the file is
// deleted, the private index drops it. When it comes back, the snapshot
// must add it again, although git add -A skips ignored files.
func TestSnapshotIgnoredFileComesBack(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	testgit.WriteFile(t, dir, "back.txt", "one\n")
	testgit.Git(t, dir, "add", "back.txt")
	testgit.WriteFile(t, dir, ".gitignore", "*\n")
	if got := uncommitted(t, r); !strings.Contains(got, "Aback.txt") {
		t.Fatalf("Diff(HEAD, Snapshot) = %s, want Aback.txt in it", got)
	}
	if err := os.Remove(filepath.Join(dir, "back.txt")); err != nil {
		t.Fatal(err)
	}
	if got := uncommitted(t, r); strings.Contains(got, "back.txt") {
		t.Fatalf("Diff(HEAD, Snapshot) after the delete = %s, want no back.txt", got)
	}
	testgit.WriteFile(t, dir, "back.txt", "two\n")
	if got := uncommitted(t, r); !strings.Contains(got, "Aback.txt") {
		t.Errorf("Diff(HEAD, Snapshot) after it comes back = %s, want Aback.txt in it", got)
	}
	for range 2 { // the second time, the private index no longer has it
		if err := os.Remove(filepath.Join(dir, "back.txt")); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if got := uncommitted(t, r); strings.Contains(got, "back.txt") {
			t.Errorf("Diff(HEAD, Snapshot) after the second delete = %s, want no back.txt", got)
		}
	}
	// A tracked file that becomes a directory is deleted, and the snapshot
	// still works.
	testgit.WriteFile(t, dir, "back.txt/inner.txt", "x\n")
	if got := uncommitted(t, r); strings.Contains(got, "back.txt") {
		t.Errorf("Diff(HEAD, Snapshot) with back.txt a directory = %s, want no back.txt", got)
	}
}

// A file name is not a pattern. The ignored file *.txt must not take the
// tracked a.txt and b.txt with it.
func TestSnapshotIgnoredGlobName(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	testgit.WriteFile(t, dir, "*.txt", "star\n")
	if got := uncommitted(t, r); !strings.Contains(got, "A*.txt") {
		t.Fatalf("Diff(HEAD, Snapshot) = %s, want A*.txt in it", got)
	}
	testgit.WriteFile(t, dir, ".gitignore", "*.txt\nbuild/\n")
	got := uncommitted(t, r)
	if strings.Contains(got, "Da.txt") || strings.Contains(got, "Db.txt") || strings.Contains(got, "*.txt") {
		t.Errorf("Diff(HEAD, Snapshot) = %s, want a.txt and b.txt kept and *.txt left out", got)
	}
}

func TestCommitsFirstParent(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	ctx := t.Context()
	run := func(args ...string) {
		t.Helper()
		testgit.Git(t, dir, args...)
	}
	run("checkout", "-qb", "side", "main")
	run("commit", "-q", "--allow-empty", "-m", "side")
	run("checkout", "-q", "feat")
	run("merge", "-q", "--no-ff", "-m", "merge side", "side")
	for i := range 60 {
		run("commit", "-q", "--allow-empty", "-m", fmt.Sprint("c", i))
	}
	subjects := func(cs []vcs.Commit) []string {
		var s []string
		for _, c := range cs {
			s = append(s, c.Subject)
		}
		return s
	}

	since, err := r.MergeBaseCommit(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	cs, err := r.Commits(ctx, since)
	if err != nil {
		t.Fatal(err)
	}
	got := subjects(cs)
	if len(got) != 62 || got[0] != "c59" || got[60] != "merge side" || got[61] != "b" {
		t.Errorf("Commits(fork point) = %d commits %q…, want c59 to b, no side", len(got), got[:min(3, len(got))])
	}

	cs, err = r.Commits(ctx, "")
	if err != nil || len(cs) != vcs.LastCommits || cs[0].Subject != "c59" {
		t.Errorf("Commits(\"\") = %d commits, %v, want the last %d", len(cs), err, vcs.LastCommits)
	}

	empty := t.TempDir()
	testgit.InitRepo(t, empty)
	er := open(t, empty)
	if cs, err := er.Commits(ctx, ""); err != nil || len(cs) != 0 {
		t.Errorf("Commits with no commit = %v, %v, want none, no error", cs, err)
	}
}

func TestGrepLongLines(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	long := "hit " + strings.Repeat("é", 1_000_000)
	testgit.WriteFile(t, dir, "long.txt", long+"\n"+long+"\nhit short\n")
	ms, more, err := r.Grep(t.Context(), "hit", 10, time.Minute)
	if err != nil || more || len(ms) != 3 {
		t.Fatalf("Grep = %d matches, more %t, %v, want 3, false, nil", len(ms), more, err)
	}
	for _, m := range ms[:2] {
		if len(m.Text) > 512 || len(m.Text) < 500 || !utf8.ValidString(m.Text) || !strings.HasPrefix(long, m.Text) {
			t.Errorf("line %d: Text has %d bytes, want the start of the line, valid UTF-8, at most 512 bytes", m.Line, len(m.Text))
		}
	}
	if want := (vcs.Match{Path: "long.txt", Line: 3, Text: "hit short"}); ms[2] != want {
		t.Errorf("third match = %+v, want %+v", ms[2], want)
	}
}

func TestGrepLimit(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	ctx := t.Context()
	testgit.WriteFile(t, dir, "many.txt", strings.Repeat("hit\n", 5000))
	tests := []struct {
		limit    int
		wantN    int
		wantMore bool
	}{
		{10, 10, true},
		{4999, 4999, true},
		{5000, 5000, false},
		{6000, 5000, false},
	}
	for _, tt := range tests {
		ms, more, err := r.Grep(ctx, "hit", tt.limit, time.Minute)
		if err != nil || len(ms) != tt.wantN || more != tt.wantMore {
			t.Errorf("Grep(hit, %d) = %d matches, more %t, %v, want %d, %t, nil",
				tt.limit, len(ms), more, err, tt.wantN, tt.wantMore)
		}
	}
	want := vcs.Match{Path: "many.txt", Line: 2, Text: "hit"}
	if ms, _, _ := r.Grep(ctx, "hit", 2, time.Minute); len(ms) != 2 || ms[1] != want {
		t.Errorf("Grep(hit, 2) = %+v, want many.txt:2 second", ms)
	}
}

func TestGrepCanceled(t *testing.T) {
	t.Parallel()
	r, _ := openTestRepo(t)
	ctx, cancel := proc.WithCancel(t.Context(), "test")
	errStop := errors.New("the test stops the search")
	cancel(errStop)
	if _, _, err := r.Grep(ctx, "one", 10, time.Minute); !errors.Is(err, errStop) {
		t.Errorf("Grep with a canceled context = %v, want the cause %v", err, errStop)
	}
}

func TestSnapshotFollowsIndex(t *testing.T) {
	t.Parallel()
	r, dir := openTestRepo(t)
	testgit.WriteFile(t, dir, "build.log", "x\n")
	testgit.WriteFile(t, dir, "keep.env", "k\n")
	if got := uncommitted(t, r); got != "A.gitignore Ma.txt Abuild.log Akeep.env Anew.txt" {
		t.Fatalf("Diff(HEAD, Snapshot) = %s, want A.gitignore Ma.txt Abuild.log Akeep.env Anew.txt", got)
	}
	testgit.WriteFile(t, dir, ".gitignore", "ignored.txt\nbuild/\n*.log\n*.env\n")
	testgit.Git(t, dir, "add", ".gitignore")
	testgit.Git(t, dir, "add", "-f", "keep.env")
	testgit.Git(t, dir, "commit", "-qm", "ignore")
	if got := uncommitted(t, r); got != "Ma.txt Anew.txt" {
		t.Errorf("Diff(HEAD, Snapshot) after the ignore = %s, want Ma.txt Anew.txt", got)
	}
}
