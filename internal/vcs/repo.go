// Package vcs reads the changes in a git repository and finds the pull
// request for its current branch.
package vcs

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rednafi/rexdiff/internal/proc"
)

const (
	maxFileSize = 2_000_000 // bytes
	maxLines    = 50_000
)

// Limits for a whole diff, so a large change cannot fill the memory.
const (
	maxDiffBytes    = 128 << 20 // old and new text together
	maxChangedFiles = 20_000
)

var (
	// ErrNoWorkTree means that a directory is not in a git working tree.
	ErrNoWorkTree = errors.New("no working tree")
	// ErrBinary means that a file is binary.
	ErrBinary = errors.New("binary file")
	// ErrTooBig means that a file has too many bytes or lines.
	ErrTooBig = errors.New("file too large")
	// ErrLost means that git no longer has a version of a file.
	ErrLost = errors.New("git lost a version of the file")
	// ErrDiffTooBig means that the changes together are too large, so that
	// there is no room for this file. It wraps ErrTooBig.
	ErrDiffTooBig = fmt.Errorf("changes too large: %w", ErrTooBig)
	errNoCommits  = errors.New("no commits yet")
	errClosed     = errors.New("the repository is closed")
)

// Repo is a git repository.
type Repo struct {
	root     string
	index    string
	stateDir string
	env      []string

	// snapLock guards the private index and the fields below. It is a
	// channel, so a waiting caller can stop when its ctx ends.
	snapLock chan struct{}
	snapDir  string // "" before the first snapshot
	snapSeed string // size and mtime of the real index at the last copy
	closed   bool

	// blobs caches the objects that the last Diff read, by object ID.
	blobMu sync.Mutex
	blobs  map[string]blob

	maxDiffBytes int // tests lower it
}

// Open returns the repository whose working tree contains dir, or an error
// that wraps [ErrNoWorkTree] if there is none.
func Open(ctx context.Context, env []string, dir string) (*Repo, error) {
	// git receives the root directory in PWD, which must be absolute.
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", dir, err)
	}
	// A failed start of git in dir would blame git. The dot needs a directory
	// that can be entered.
	if _, err := os.Stat(abs + "/."); err != nil {
		return nil, fmt.Errorf("open: %w", err)
	}
	r := &Repo{
		root: abs, env: env, snapLock: make(chan struct{}, 1),
		maxDiffBytes: maxDiffBytes,
	}
	// A path can contain a newline or end with a space. So use one git
	// command per path and remove only the final newline.
	//
	// git exits 128 for each failure, also for a broken repository. Only the
	// text differs, and LC_ALL=C keeps it in English.
	root, err := r.run(ctx, []string{"LC_ALL=C"}, "rev-parse", "--show-toplevel")
	if err != nil {
		outside := strings.Contains(err.Error(), "not a git repository (or any")
		bare := strings.Contains(err.Error(), "must be run in a work tree")
		if outside || bare {
			return nil, fmt.Errorf("%w: %w", ErrNoWorkTree, err)
		}
		return nil, err
	}
	// Resolve symbolic links once, so Contains and Owns compare real paths.
	r.root = evalSymlinks(strings.TrimSuffix(root, "\n"))
	// If .git goes away, git must fail and not find a repository above.
	r.env = slices.Concat(env, []string{"GIT_CEILING_DIRECTORIES=" + filepath.Dir(r.root)})
	if r.index, err = r.privatePath(ctx, "index"); err != nil {
		return nil, err
	}
	if r.stateDir, err = r.privatePath(ctx, "rexdiff"); err != nil {
		return nil, err
	}
	return r, nil
}

// FindRepos returns the top directories of the working trees below dir, at
// most depth levels down, as paths relative to dir. It does not look into a
// repository, a hidden directory or a symbolic link.
func FindRepos(ctx context.Context, dir string, depth int) ([]string, error) {
	root := evalSymlinks(dir) // WalkDir does not follow a link
	var repos []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case ctx.Err() != nil:
			return context.Cause(ctx)
		case path == root:
			return err
		case !d.IsDir():
			return nil
		case err != nil:
			return filepath.SkipDir // path cannot be read
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		// In a linked worktree, .git is a file.
		if _, err := os.Lstat(filepath.Join(path, ".git")); err == nil {
			repos = append(repos, rel)
			return filepath.SkipDir
		}
		isHidden := strings.HasPrefix(d.Name(), ".")
		if isHidden || strings.Count(rel, string(filepath.Separator))+1 == depth {
			return filepath.SkipDir
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("find repos in %s: %w", dir, err)
	}
	return repos, nil
}

// ChangedSubmodules returns the submodules of r that have uncommitted
// changes, as paths relative to the root. A submodule also counts if only
// one inside it has changes.
func (r *Repo) ChangedSubmodules(ctx context.Context) ([]string, error) {
	if _, err := os.Stat(filepath.Join(r.root, ".gitmodules")); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	// git runs status in each submodule too. Those runs get the setting from
	// -c, but not from --untracked-files.
	out, err := r.run(ctx, nil,
		"-c", "status.showUntrackedFiles=normal", "--no-optional-locks",
		"status", "--porcelain=v2", "-z", "--no-renames")
	if err != nil {
		return nil, err
	}
	// A change is "1 <XY> <sub> ... <path>", and a conflict is "u <XY> <sub>
	// ... <path>". The path can have spaces, so count the fields before it.
	pathField := map[string]int{"1": 8, "u": 10}
	var subs []string
	for line := range strings.SplitSeq(out, "\x00") {
		kind, _, _ := strings.Cut(line, " ")
		i, ok := pathField[kind]
		if !ok {
			continue
		}
		fields := strings.SplitN(line, " ", i+1)
		if len(fields) <= i {
			return nil, fmt.Errorf("git status: bad output %q", line)
		}
		// <sub> starts with S for a submodule. M means modified files in it,
		// and U untracked ones.
		if sub := fields[2]; strings.HasPrefix(sub, "S") && strings.ContainsAny(sub, "MU") {
			subs = append(subs, fields[i])
		}
	}
	return subs, nil
}

// Submodule is a submodule in .gitmodules.
type Submodule struct {
	Path       string // from Root
	StateDir   string // see [Repo.StateDir]
	CheckedOut bool   // true if the submodule working tree has a .git entry
}

// Submodules returns the submodules of the repository, but not theirs.
func (r *Repo) Submodules(ctx context.Context) ([]Submodule, error) {
	if _, err := os.Stat(filepath.Join(r.root, ".gitmodules")); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	out, err := r.run(ctx, nil, "config", "-z", "--file", ".gitmodules", "--get-regexp", `^submodule\..*\.path$`)
	if isExitOne(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if out == "" {
		return nil, nil
	}
	dir, err := r.privatePath(ctx, "modules")
	if err != nil {
		return nil, err
	}
	var subs []Submodule
	for line := range strings.SplitSeq(strings.TrimSuffix(out, "\x00"), "\x00") {
		key, p, _ := strings.Cut(line, "\n")
		name := strings.TrimSuffix(strings.TrimPrefix(key, "submodule."), ".path")
		_, statErr := os.Lstat(filepath.Join(r.root, filepath.FromSlash(p), ".git"))
		subs = append(subs, Submodule{
			Path:       p,
			StateDir:   filepath.Join(dir, name, "rexdiff"),
			CheckedOut: statErr == nil,
		})
	}
	return subs, nil
}

// Superproject returns the top directory of the superproject that contains r
// as a submodule, or "" if r is not a submodule.
func (r *Repo) Superproject(ctx context.Context) (string, error) {
	out, err := r.run(ctx, nil, "rev-parse", "--show-superproject-working-tree")
	if err != nil {
		return "", err
	}
	top := strings.TrimSuffix(out, "\n")
	if top == "" {
		return "", nil
	}
	return evalSymlinks(top), nil
}

// privatePath returns the path of a file in the git directory.
func (r *Repo) privatePath(ctx context.Context, name string) (string, error) {
	out, err := r.run(ctx, nil, "rev-parse", "--path-format=absolute", "--git-path", name)
	return strings.TrimSuffix(out, "\n"), err
}

// Close removes the temporary files. It waits for a running Snapshot.
func (r *Repo) Close() error {
	r.snapLock <- struct{}{}
	defer func() { <-r.snapLock }()
	dir := r.snapDir
	r.snapDir, r.closed = "", true
	if dir == "" {
		return nil
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("remove %s: %w", dir, err)
	}
	return nil
}

// StateDir returns the directory in the git directory of this worktree where
// rexdiff can keep its files. It may not exist.
func (r *Repo) StateDir() string { return r.stateDir }

// Root returns the top directory of the working tree.
func (r *Repo) Root() string { return r.root }

func (r *Repo) run(ctx context.Context, env []string, args ...string) (string, error) {
	return r.runInput(ctx, env, nil, args...)
}

func (r *Repo) runInput(ctx context.Context, env []string, in io.Reader, args ...string) (string, error) {
	cmd, stderr := r.command(ctx, env, "git", args...)
	cmd.Stdin = in
	out, err := output(ctx, cmd, stderr)
	if err != nil {
		return out, fmt.Errorf("git %s: %w", gitSubcommand(args), err)
	}
	return out, nil
}

// gitSubcommand returns the git subcommand name from args, skipping leading
// global options such as "-c key=val" or "--no-optional-locks".
func gitSubcommand(args []string) string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-c" || a == "-C" || a == "--git-dir" || a == "--work-tree" {
			i++
			continue
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		return a
	}
	if len(args) > 0 {
		return args[0]
	}
	return ""
}

func (r *Repo) command(ctx context.Context, env []string, name string, args ...string) (*exec.Cmd, *bytes.Buffer) {
	// Set PWD, as exec does when Env is nil. Concat does not modify r.env.
	env = slices.Concat(r.env, []string{"PWD=" + r.root}, env)
	cmd := proc.Command(ctx, env, name, args...)
	cmd.Dir = r.root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	return cmd, &stderr
}

func output(ctx context.Context, cmd *exec.Cmd, stderr *bytes.Buffer) (string, error) {
	out, err := cmd.Output()
	if err != nil {
		return string(out), proc.Error(ctx, cmd.Args[0], err, stderr.Bytes())
	}
	return string(out), nil
}

func isExitOne(err error) bool {
	ee, ok := errors.AsType[*exec.ExitError](err)
	return ok && ee.ExitCode() == 1
}

// ResolveRev returns the object ID of rev, for example "HEAD" or "main^{tree}".
func (r *Repo) ResolveRev(ctx context.Context, rev string) (string, error) {
	out, err := r.run(ctx, nil, "rev-parse", "--verify", "--quiet", rev)
	if isExitOne(err) {
		return "", fmt.Errorf("git: unknown revision %q", rev)
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// Tree returns the tree ID of the commit rev, or the empty tree if rev is
// "HEAD" and the repository has no commits yet.
func (r *Repo) Tree(ctx context.Context, rev string) (string, error) {
	t, err := r.ResolveRev(ctx, rev+"^{tree}")
	if err == nil || rev != "HEAD" {
		return t, err
	}
	// rev-parse exits 1 only if HEAD has no commit yet, not if it is broken.
	_, rerr := r.run(ctx, nil, "rev-parse", "-q", "--verify", "HEAD")
	if isExitOne(rerr) {
		return r.emptyTree(ctx)
	}
	return "", err
}

// emptyTree asks git, because the ID depends on the object format.
func (r *Repo) emptyTree(ctx context.Context) (string, error) {
	out, err := r.run(ctx, nil, "hash-object", "-t", "tree", "--stdin")
	return strings.TrimSpace(out), err
}

// ParentTree returns the tree of the first parent of rev, or the empty tree.
func (r *Repo) ParentTree(ctx context.Context, rev string) (string, error) {
	// Most commits have a parent, so one git run is enough. The slow path
	// tells a root commit from an unknown rev or a missing parent.
	if t, err := r.Tree(ctx, rev+"^"); err == nil {
		return t, nil
	}
	c, err := r.ResolveRev(ctx, rev+"^{commit}")
	if err != nil {
		return "", err
	}
	// Read the commit itself, because git hides the parents that a shallow
	// clone does not have.
	commit, err := r.run(ctx, nil, "cat-file", "commit", c)
	if err != nil {
		return "", err
	}
	if header, _, _ := strings.Cut(commit, "\n\n"); !strings.Contains(header, "\nparent ") {
		return r.emptyTree(ctx)
	}
	return "", fmt.Errorf("git does not have the parent of %s%s", rev, r.shallowHint(ctx))
}

// shallowHint says how to get the commits that a shallow clone does not have.
func (r *Repo) shallowHint(ctx context.Context) string {
	if out, err := r.run(ctx, nil, "rev-parse", "--is-shallow-repository"); err != nil || strings.TrimSpace(out) != "true" {
		return ""
	}
	return ": the clone is shallow, run git fetch --unshallow"
}

// MergeBaseTree returns the tree ID of [Repo.MergeBaseCommit].
func (r *Repo) MergeBaseTree(ctx context.Context, base string) (string, error) {
	c, err := r.MergeBaseCommit(ctx, base)
	if err != nil {
		return "", err
	}
	return r.Tree(ctx, c)
}

// MergeBaseCommit returns the merge base commit of base and HEAD. It fails
// if HEAD has no commit, or none in common with base. Other errors wrap the
// [*exec.ExitError] of git.
func (r *Repo) MergeBaseCommit(ctx context.Context, base string) (string, error) {
	out, err := r.run(ctx, nil, "merge-base", "--end-of-options", base, "HEAD")
	if err != nil {
		if _, rerr := r.run(ctx, nil, "rev-parse", "-q", "--verify", "HEAD"); isExitOne(rerr) {
			return "", errNoCommits
		}
		if isExitOne(err) {
			return "", fmt.Errorf("no merge base with %s%s", base, cmp.Or(r.shallowHint(ctx), ": no commit in common"))
		}
		return "", fmt.Errorf("no merge base with %s: %w", base, err)
	}
	return strings.TrimSpace(out), nil
}

// Conflicts returns the paths that a merge left without a result.
func (r *Repo) Conflicts(ctx context.Context) ([]string, error) {
	return r.conflicts(ctx, nil)
}

func (r *Repo) conflicts(ctx context.Context, env []string) ([]string, error) {
	// Unlike "git diff", diff-files never writes the index.
	out, err := r.run(ctx, env, "diff-files", "--name-only", "--diff-filter=U", "-z")
	if err != nil {
		return nil, err
	}
	return slices.Sorted(maps.Keys(nulSet(out))), nil
}

// Snapshot writes the working tree as a tree object and returns its ID. It
// does not change the real index. If git cannot add some files, the tree has
// their old versions or leaves them out, and skipped says why.
func (r *Repo) Snapshot(ctx context.Context) (tree, skipped string, err error) {
	select {
	case r.snapLock <- struct{}{}:
	case <-ctx.Done():
		return "", "", context.Cause(ctx)
	}
	defer func() { <-r.snapLock }()
	if r.closed {
		return "", "", errClosed
	}
	tree, skipped, err = r.writeSnapshot(ctx)
	if err != nil {
		// The private index can have a lock that a killed git left, or
		// objects that git gc deleted. Each later snapshot would fail too.
		_ = os.RemoveAll(r.snapDir)
		r.snapDir = ""
		return "", "", fmt.Errorf("snapshot: %w", err)
	}
	return tree, skipped, nil
}

const (
	// noSafeCRLF stops git from refusing a file whose line ends it would change.
	// That check protects a commit, and a snapshot is none.
	noSafeCRLF = "core.safecrlf=false"
	// literalPaths stops a name such as *.txt from matching other files.
	literalPaths = "GIT_LITERAL_PATHSPECS=1"
)

// The caller of writeSnapshot must hold snapLock.
func (r *Repo) writeSnapshot(ctx context.Context) (tree, skipped string, err error) {
	env, err := r.privateIndex()
	if err != nil {
		return "", "", err
	}
	if err := r.syncIgnored(ctx, env); err != nil {
		return "", "", err
	}
	cmd, stderr := r.command(ctx, env, "git", "-c", noSafeCRLF, "add", "-A", "--sparse", "--ignore-errors")
	_, err = output(ctx, cmd, stderr)
	if err != nil && !isExitOne(err) {
		return "", "", fmt.Errorf("git add: %w", err)
	}
	if err != nil {
		// git could not add some files, but it added the others.
		skipped = firstError(stderr.String())
		if err := r.resetConflicts(ctx, env); err != nil {
			return "", "", err
		}
	}
	out, err := r.run(ctx, env, "write-tree")
	return strings.TrimSpace(out), skipped, err
}

// resetConflicts gives the files with a conflict their version in HEAD,
// because git cannot write a tree with a conflict.
func (r *Repo) resetConflicts(ctx context.Context, env []string) error {
	paths, err := r.conflicts(ctx, env)
	if err != nil || len(paths) == 0 {
		return err
	}
	_, err = r.runInput(ctx, append(slices.Clone(env), literalPaths), strings.NewReader(strings.Join(paths, "\x00")),
		"reset", "-q", "--pathspec-from-file=-", "--pathspec-file-nul")
	return err
}

// firstError returns the first error in the messages of git, which can have
// warnings before it.
func firstError(stderr string) string {
	for line := range strings.Lines(stderr) {
		if text, ok := strings.CutPrefix(line, "error: "); ok {
			return strings.TrimSpace(text)
		}
	}
	return "git add failed"
}

// privateIndex copies the real index again when it changes. The caller
// must hold snapLock.
func (r *Repo) privateIndex() ([]string, error) {
	seed := ""
	if info, err := os.Stat(r.index); err == nil {
		seed = fmt.Sprint(info.Size(), info.ModTime().UnixNano())
	}
	_, err := os.Stat(r.snapDir)
	if r.snapDir == "" || err != nil || seed != r.snapSeed {
		if r.snapDir != "" {
			_ = os.RemoveAll(r.snapDir)
		}
		dir, err := os.MkdirTemp(proc.Getenv(r.env, "TMPDIR"), "rexdiff-index-*")
		if err != nil {
			return nil, err
		}
		if err := r.copyIndex(filepath.Join(dir, "index")); err != nil {
			_ = os.RemoveAll(dir)
			return nil, err
		}
		r.snapDir, r.snapSeed = dir, seed
	}
	return []string{"GIT_INDEX_FILE=" + filepath.Join(r.snapDir, "index")}, nil
}

// syncIgnored makes the private index track the ignored files that the
// real index tracks, and no others. It is necessary, because "git add -A"
// keeps newly ignored files, and it does not add back an ignored file that
// is tracked, after the file was deleted and came back.
func (r *Repo) syncIgnored(ctx context.Context, env []string) error {
	ignored := []string{"ls-files", "-z", "-c", "-i", "--exclude-standard"}
	private, err := r.run(ctx, env, ignored...)
	if err != nil {
		return err
	}
	tracked, err := r.run(ctx, nil, ignored...) // as with "git add -f"
	if err != nil || private == "" && tracked == "" {
		return err
	}
	inPrivate, keep := nulSet(private), nulSet(tracked)
	var removed, restored strings.Builder
	for p := range inPrivate {
		if !keep[p] {
			removed.WriteString(p)
			removed.WriteByte(0)
		}
	}
	for p := range keep {
		if inPrivate[p] {
			continue
		}
		// update-index fails on a directory, such as a file that became one.
		if info, err := os.Lstat(filepath.Join(r.root, filepath.FromSlash(p))); err != nil || !info.IsDir() {
			restored.WriteString(p)
			restored.WriteByte(0)
		}
	}
	if removed.Len() > 0 {
		// -f drops a file whose staged text is old.
		_, err := r.runInput(ctx, append(slices.Clone(env), literalPaths), strings.NewReader(removed.String()),
			"rm", "--cached", "-f", "-q", "--sparse", "--ignore-unmatch", "--pathspec-from-file=-", "--pathspec-file-nul")
		if err != nil {
			return err
		}
	}
	if restored.Len() > 0 {
		// update-index takes paths, not patterns, and does not read the
		// ignore rules. --remove skips a file that is gone again.
		_, err := r.runInput(ctx, env, strings.NewReader(restored.String()),
			"-c", noSafeCRLF, "update-index", "--add", "--remove", "-z", "--stdin")
		return err
	}
	return nil
}

func nulSet(s string) map[string]bool {
	set := map[string]bool{}
	for p := range strings.SplitSeq(strings.TrimSuffix(s, "\x00"), "\x00") {
		if p != "" {
			set[p] = true
		}
	}
	return set
}

// copyIndex keeps the modification time of the original. Git uses it to
// find files that changed in the same second as the index was written.
func (r *Repo) copyIndex(dst string) error {
	info, err := os.Stat(r.index)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	b, err := os.ReadFile(r.index)
	if err != nil {
		return err
	}
	if err := os.WriteFile(dst, b, 0o600); err != nil {
		return err
	}
	return os.Chtimes(dst, time.Time{}, info.ModTime())
}

// FileStatus is the git status letter of a change, for example 'A'.
type FileStatus byte

// The values of FileStatus that [Repo.Diff] returns.
const (
	StatusAdded    FileStatus = 'A'
	StatusModified FileStatus = 'M'
	StatusDeleted  FileStatus = 'D'
	StatusRenamed  FileStatus = 'R'

	statusTypeChange FileStatus = 'T'
)

// File is a file that differs between two trees. For a submodule, each
// version is the line "Subproject commit <id>".
type File struct {
	Path             string
	OldPath          string // set only for a rename
	Status           FileStatus
	OldText, NewText string
	// OldMode and NewMode are git modes, such as "100644". They are set only
	// if the mode of the file changed.
	OldMode, NewMode string
	// Err is ErrBinary or ErrLost, or wraps ErrTooBig, when the texts are
	// empty.
	Err error
}

const gitlink = "160000"

// TooManyFilesError means that too many files differ.
type TooManyFilesError struct {
	Count int
}

// Error returns the number of changed files.
func (e *TooManyFilesError) Error() string {
	return fmt.Sprintf("%d files changed, too many to show", e.Count)
}

// Diff returns the files that differ between oldTree and newTree, sorted
// by path. If too many files differ, it returns a [*TooManyFilesError].
func (r *Repo) Diff(ctx context.Context, oldTree, newTree string) ([]File, error) {
	out, err := r.run(ctx, nil,
		"diff", "--raw", "-z", "--no-abbrev", "--find-renames",
		"--end-of-options", oldTree, newTree)
	if err != nil {
		return nil, err
	}
	// Each file is ":<old mode> <new mode> <old id> <new id> <status>"
	// followed by its path. A rename is followed by the old and new paths.
	fields := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	var files []File
	var ids []string // old and new object ID of each file, or ""
	var blobs []blob
	for len(fields) >= 2 {
		meta := strings.Fields(strings.TrimPrefix(fields[0], ":"))
		if len(meta) != 5 {
			return nil, fmt.Errorf("git diff: bad output %q", fields[0])
		}
		f := File{Status: FileStatus(meta[4][0]), Path: fields[1]}
		if f.Status == statusTypeChange {
			f.Status = StatusModified
		}
		if (f.Status == StatusModified || f.Status == StatusRenamed) && meta[0] != meta[1] {
			f.OldMode, f.NewMode = meta[0], meta[1]
		}
		fields = fields[2:]
		if f.Status == StatusRenamed && len(fields) > 0 {
			f.OldPath, f.Path, fields = f.Path, fields[0], fields[1:]
		}
		files = append(files, f)
		if len(files) > maxChangedFiles {
			return nil, &TooManyFilesError{Count: len(files) + countRecords(fields)}
		}
		for k := range 2 {
			id, b := diffSide(meta[k], meta[2+k])
			ids = append(ids, id)
			blobs = append(blobs, b)
		}
	}
	if err := r.readLimited(ctx, ids, blobs); err != nil {
		return nil, err
	}
	r.keepCache(ids, blobs)
	for i := range files {
		f := &files[i]
		f.OldText, f.NewText = f.use(blobs[2*i]), f.use(blobs[2*i+1])
		if f.Err == nil && isTooBig(f.OldText, f.NewText) {
			f.Err = ErrTooBig
		}
		if f.Err != nil {
			f.OldText, f.NewText = "", ""
		}
	}
	slices.SortFunc(files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
	return files, nil
}

// diffSide returns "" if there is no object to read.
func diffSide(mode, id string) (string, blob) {
	switch {
	case strings.Trim(id, "0") == "": // this side has no file
		return "", blob{}
	case mode == gitlink:
		return "", blob{data: "Subproject commit " + id + "\n"}
	}
	return id, blob{}
}

// use sets f.Err from b. ErrBinary takes priority over ErrTooBig.
func (f *File) use(b blob) string {
	if f.Err == nil || errors.Is(b.err, ErrBinary) {
		f.Err = cmp.Or(b.err, f.Err)
	}
	return b.data
}

type blob struct {
	data string
	err  error
	read bool // false if the object is missing or was not read
	size int
}

func (b blob) kept() int {
	if b.size > maxFileSize {
		return 0
	}
	return b.size
}

// countRecords does not look for ':', because a path can start with ':'.
func countRecords(fields []string) int {
	n := 0
	for len(fields) > 0 {
		paths := 1
		if meta := strings.Fields(fields[0]); len(meta) == 5 &&
			(meta[4][0] == byte(StatusRenamed) || meta[4][0] == 'C') {
			paths = 2
		}
		fields = fields[min(1+paths, len(fields)):]
		n++
	}
	return n
}

// fromCache returns the IDs still to read, with "" for cached ones.
func (r *Repo) fromCache(ids []string, blobs []blob) (fresh []string) {
	r.blobMu.Lock()
	defer r.blobMu.Unlock()
	fresh = slices.Clone(ids)
	for i, id := range ids {
		if b, ok := r.blobs[id]; ok && id != "" {
			blobs[i], fresh[i] = b, ""
		}
	}
	return fresh
}

func (r *Repo) keepCache(ids []string, blobs []blob) {
	next := make(map[string]blob, len(ids))
	for i, id := range ids {
		if id != "" && blobs[i].read {
			next[id] = blobs[i]
		}
	}
	r.blobMu.Lock()
	r.blobs = next
	r.blobMu.Unlock()
}

// readLimited keeps the text within r.maxDiffBytes. limitTotal chooses
// the files to leave out, so the same files are left out each time.
func (r *Repo) readLimited(ctx context.Context, ids []string, blobs []blob) error {
	fresh := r.fromCache(ids, blobs)
	var left atomic.Int64
	left.Store(int64(r.maxDiffBytes))
	for _, b := range blobs {
		left.Add(-int64(b.kept()))
	}
	err := errNoRoom // the objects from the cache can already be too many
	if left.Load() >= 0 {
		err = r.readBlobs(ctx, fresh, blobs, &left)
	}
	if !errors.Is(err, errNoRoom) {
		return err
	}
	for i := range fresh {
		if blobs[i].read {
			fresh[i] = "" // read before there was no room
		}
	}
	if err := r.limitTotal(ctx, fresh, blobs); err != nil {
		return err
	}
	return r.readBlobs(ctx, fresh, blobs, nil)
}

// In limitTotal, blobs holds the old and new version of each file in turn.
func (r *Repo) limitTotal(ctx context.Context, fresh []string, blobs []blob) error {
	sizes, err := r.sizes(ctx, fresh)
	if err != nil {
		return err
	}
	total := 0
	for i := 0; i+1 < len(blobs); i += 2 {
		size := 0
		for k := i; k < i+2; k++ {
			size += blobs[k].kept()
			if sizes[k] <= maxFileSize {
				size += sizes[k]
			}
		}
		if total+size <= r.maxDiffBytes {
			total += size
			continue
		}
		for k := i; k < i+2; k++ {
			blobs[k], fresh[k] = blob{err: ErrDiffTooBig}, ""
		}
	}
	return nil
}

// sizes returns 0 for an empty ID or a missing object.
func (r *Repo) sizes(ctx context.Context, ids []string) ([]int, error) {
	sizes := make([]int, len(ids))
	var in strings.Builder
	var asked []int
	for i, id := range ids {
		if id != "" {
			in.WriteString(id)
			in.WriteByte('\n')
			asked = append(asked, i)
		}
	}
	if len(asked) == 0 {
		return sizes, nil
	}
	out, err := r.runInput(ctx, nil, strings.NewReader(in.String()), "cat-file", "--batch-check")
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != len(asked) {
		return nil, fmt.Errorf("git cat-file: %d lines for %d objects", len(lines), len(asked))
	}
	for k, l := range lines {
		if f := strings.Fields(l); len(f) == 3 {
			sizes[asked[k]], _ = strconv.Atoi(f[2])
		}
	}
	return sizes, nil
}

var errNoRoom = errors.New("no room left for the objects")

// readBlobs uses several git processes, because decompressing is slow.
func (r *Repo) readBlobs(ctx context.Context, ids []string, blobs []blob, left *atomic.Int64) error {
	var batch []int
	for i, id := range ids {
		if id != "" {
			batch = append(batch, i)
		}
	}
	n := min(runtime.GOMAXPROCS(0), maxCatFiles, len(batch)/minCatFileBatch)
	if n <= 1 {
		return r.catFile(ctx, ids, batch, blobs, left)
	}
	errs := make([]error, n)
	var wg sync.WaitGroup
	for k := range n {
		part := batch[k*len(batch)/n : (k+1)*len(batch)/n]
		wg.Go(func() { errs[k] = r.catFile(ctx, ids, part, blobs, left) })
	}
	wg.Wait()
	// Do not let errNoRoom mask a real error from another worker.
	var noRoom error
	var realErrs []error
	for _, err := range errs {
		if err == nil {
			continue
		}
		if errors.Is(err, errNoRoom) {
			noRoom = err
		} else {
			realErrs = append(realErrs, err)
		}
	}
	if len(realErrs) > 0 {
		return errors.Join(realErrs...)
	}
	return noRoom
}

const (
	minCatFileBatch = 128
	maxCatFiles     = 8
)

func (r *Repo) catFile(ctx context.Context, ids []string, batch []int, blobs []blob, left *atomic.Int64) error {
	if len(batch) == 0 {
		return nil
	}
	var in strings.Builder
	for _, i := range batch {
		in.WriteString(ids[i])
		in.WriteByte('\n')
	}
	cmd, stderr := r.command(ctx, nil, "git", "cat-file", "--batch")
	cmd.Stdin = strings.NewReader(in.String())
	out, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("git cat-file: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("git cat-file: %w", proc.Error(ctx, "git", err, nil))
	}
	err = readBatch(bufio.NewReader(out), batch, blobs, left)
	if err != nil {
		_ = cmd.Process.Kill()
	}
	if werr := cmd.Wait(); err == nil && werr != nil {
		err = proc.Error(ctx, "git", werr, stderr.Bytes())
	}
	// A read that ctx cut short fails as a short read, so report the cause.
	if err = proc.ContextErr(ctx, err); err != nil {
		return fmt.Errorf("git cat-file: %w", err)
	}
	return nil
}

var errShort = errors.New("short output")

// readBatch reads "<oid> <type> <size>\n<content>\n" records. A missing or
// ambiguous object has only one line.
func readBatch(r *bufio.Reader, batch []int, blobs []blob, left *atomic.Int64) error {
	buf := make([]byte, 32<<10)
	for _, i := range batch {
		hdr, err := r.ReadString('\n')
		if err != nil {
			return errShort
		}
		f := strings.Fields(hdr)
		if len(f) != 3 {
			blobs[i].err = ErrLost
			continue
		}
		n, err := strconv.Atoi(f[2])
		if err != nil {
			return fmt.Errorf("bad size %q: %w", f[2], err)
		}
		if f[1] != "blob" || n > maxFileSize {
			if _, err := r.Discard(n + 1); err != nil {
				return errShort
			}
			if f[1] == "blob" {
				blobs[i] = blob{err: ErrTooBig, read: true, size: n}
			}
			continue
		}
		if left != nil && left.Add(-int64(n)) < 0 {
			return errNoRoom
		}
		var b strings.Builder
		b.Grow(n)
		if k, _ := io.CopyBuffer(&b, io.LimitReader(r, int64(n)), buf); k != int64(n) {
			return errShort
		}
		if _, err := r.Discard(1); err != nil { // the newline after the content
			return errShort
		}
		if s := b.String(); isBinary(s) {
			blobs[i].err = ErrBinary
		} else {
			blobs[i].data = s
		}
		blobs[i].read, blobs[i].size = true, n
	}
	return nil
}

func isBinary(s string) bool { return strings.Contains(s, "\x00") }

// isTooBig counts a final line without a newline, as render.Lines does.
func isTooBig(versions ...string) bool {
	for _, s := range versions {
		lines := strings.Count(s, "\n")
		if s != "" && !strings.HasSuffix(s, "\n") {
			lines++
		}
		if len(s) > maxFileSize || lines > maxLines {
			return true
		}
	}
	return false
}

// ReadFile reads the regular file at path, relative to the root. It does
// not follow symbolic links out of the root.
func (r *Repo) ReadFile(path string) (string, error) {
	root, err := os.OpenRoot(r.root)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	defer func() { _ = root.Close() }()
	info, err := root.Stat(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	// A device or a named pipe can block the read forever.
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%q is not a regular file", path)
	}
	if info.Size() > maxFileSize {
		return "", ErrTooBig
	}
	b, err := root.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	switch s := string(b); {
	case isBinary(s):
		return "", ErrBinary
	case isTooBig(s):
		return "", ErrTooBig
	default:
		return s, nil
	}
}

// Contains reports whether dir is the root or below it. It does not run
// git, so it does not see nested repositories.
func (r *Repo) Contains(dir string) bool {
	dir = evalSymlinks(dir)
	return dir == r.root || strings.HasPrefix(dir, r.root+string(filepath.Separator))
}

// PathFrom returns the path of the root relative to dir, or "" if dir is not
// known.
func (r *Repo) PathFrom(dir string) string {
	rel, err := filepath.Rel(evalSymlinks(dir), r.root)
	if err != nil {
		return ""
	}
	return rel
}

// Owns reports whether dir is in the working tree of r and not in a
// nested repository. An error means that the answer is unknown.
func (r *Repo) Owns(ctx context.Context, dir string) (bool, error) {
	if !filepath.IsAbs(dir) || !r.Contains(dir) {
		return false, nil
	}
	cmd, stderr := r.command(ctx, nil, "git", "-C", dir, "rev-parse", "--show-toplevel")
	out, err := output(ctx, cmd, stderr)
	// Only a normal exit means that dir is not in a working tree.
	if ee, ok := errors.AsType[*exec.ExitError](err); ok && ee.Exited() {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("git rev-parse: %w", err)
	}
	top := strings.TrimSuffix(out, "\n")
	return top != "" && evalSymlinks(top) == r.root, nil
}

func evalSymlinks(p string) string {
	if q, err := filepath.EvalSymlinks(p); err == nil {
		return q
	}
	return p
}
