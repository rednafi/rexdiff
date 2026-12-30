package tui

import (
	"maps"
	"slices"
	"strings"
)

// treeEntry is a path in the file list.
type treeEntry struct {
	Path    string
	Changed bool
	Ignored bool
	// Dir is true for a directory that git lists as one path: an ignored one
	// or a nested repository.
	Dir bool
}

// treeRow is a directory or file shown in the file list.
type treeRow struct {
	Depth int
	// Name can join a chain of single-child directories, for example "a/b".
	Name     string
	Dir      string // "" for a file
	File     int    // entry index, or -1 for a directory
	Expanded bool
	Changed  bool
	Ignored  bool
}

type treeNode struct {
	dirs    map[string]*treeNode
	files   map[string]int
	ignored bool
	changed bool
	// listed marks a treeEntry with Dir set. Its row always stays, so that the
	// user can collapse it.
	listed bool
}

func newTreeNode() *treeNode {
	return &treeNode{dirs: map[string]*treeNode{}, files: map[string]int{}}
}

// buildTree returns the rows for es. toggled holds the directories whose state
// is the opposite of expandAll.
func buildTree(es []treeEntry, toggled map[string]bool, expandAll bool) []treeRow {
	root := newTreeNode()
	for i, e := range es {
		insertTreeEntry(root, e, i)
	}
	b := treeBuilder{toggled: toggled, expandAll: expandAll, entries: es}
	b.flatten(root, "", 0)
	return b.rows
}

type treeBuilder struct {
	rows      []treeRow
	toggled   map[string]bool
	expandAll bool
	entries   []treeEntry
}

func insertTreeEntry(root *treeNode, e treeEntry, i int) {
	isSlash := func(r rune) bool { return r == '/' }
	if e.Dir {
		cur := root
		for p := range strings.FieldsFuncSeq(e.Path, isSlash) {
			cur = cur.child(p)
		}
		cur.ignored, cur.listed = e.Ignored, true
		return
	}
	parts := strings.FieldsFunc(e.Path, isSlash)
	if len(parts) == 0 {
		return
	}
	cur := root
	for _, p := range parts[:len(parts)-1] {
		cur = cur.child(p)
		cur.changed = cur.changed || e.Changed
	}
	cur.files[parts[len(parts)-1]] = i
}

func (n *treeNode) child(name string) *treeNode {
	c := n.dirs[name]
	if c == nil {
		c = newTreeNode()
		n.dirs[name] = c
	}
	return c
}

func (b *treeBuilder) flatten(dir *treeNode, prefix string, depth int) {
	for _, name := range slices.Sorted(maps.Keys(dir.dirs)) {
		display, path, n := compressTree(name, joinTreePath(prefix, name), dir.dirs[name])
		if fname, i, ok := loneTreeFile(n); ok {
			b.rows = append(b.rows, b.fileRow(depth, display+"/"+fname, i))
			continue
		}
		expanded := b.expandAll != b.toggled[path]
		b.rows = append(b.rows, treeRow{
			Depth:    depth,
			Name:     display,
			Dir:      path,
			File:     -1,
			Expanded: expanded,
			Changed:  n.changed,
			Ignored:  n.ignored,
		})
		if expanded {
			b.flatten(n, path, depth+1)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(dir.files)) {
		b.rows = append(b.rows, b.fileRow(depth, name, dir.files[name]))
	}
}

func compressTree(name, path string, n *treeNode) (string, string, *treeNode) {
	for !n.listed && len(n.files) == 0 && len(n.dirs) == 1 {
		for c, sub := range n.dirs {
			name, path, n = name+"/"+c, path+"/"+c, sub
		}
	}
	return name, path, n
}

func loneTreeFile(n *treeNode) (name string, i int, ok bool) {
	if !n.listed && len(n.dirs) == 0 && len(n.files) == 1 {
		for name, i = range n.files {
			return name, i, true
		}
	}
	return "", 0, false
}

func (b *treeBuilder) fileRow(depth int, name string, i int) treeRow {
	return treeRow{Depth: depth, Name: name, File: i, Ignored: b.entries[i].Ignored}
}

func joinTreePath(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "/" + name
}
