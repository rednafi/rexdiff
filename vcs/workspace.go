package vcs

import (
	"cmp"
	"context"
	"slices"
	"strings"
)

// Member is a repository of the workspace that [Repo.Workspace] lists.
type Member struct {
	Root    string
	Changes int // uncommitted paths, untracked ones too
}

// Workspace returns the outermost superproject of r, or r if it is not a
// submodule, and each checked-out submodule below it. Members with
// changes come first. A submodule counts as a change of its parent only
// if its commit moved, because its own files are listed under it.
//
// shortcut: one git status per member, in turn; run them at once if a
// workspace with many submodules is slow.
func (r *Repo) Workspace(ctx context.Context) ([]Member, error) {
	top := r.root
	if len(r.supers) > 0 {
		top = r.supers[len(r.supers)-1]
	}
	// NUL ends each path, because a path can contain a newline.
	out, err := r.gitIn(ctx, top, "submodule", "foreach", "--quiet", "--recursive", `printf '%s\0' "$(pwd)"`)
	if err != nil {
		return nil, err
	}
	roots := []string{top}
	for p := range strings.SplitSeq(strings.TrimSuffix(out, "\x00"), "\x00") {
		if p != "" {
			roots = append(roots, evalSymlinks(p))
		}
	}
	members := make([]Member, len(roots))
	for i, root := range roots {
		out, err := r.gitIn(ctx, root, "status", "--porcelain", "--ignore-submodules=dirty")
		if err != nil {
			return nil, err
		}
		// Without -z, git quotes a path with a newline, so each line is one
		// path.
		members[i] = Member{Root: root, Changes: strings.Count(out, "\n")}
	}
	slices.SortStableFunc(members, func(a, b Member) int {
		return cmp.Compare(min(b.Changes, 1), min(a.Changes, 1))
	})
	return members, nil
}
