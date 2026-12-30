package tui

import (
	"fmt"
	"testing"
)

func BenchmarkBuildTree(b *testing.B) {
	es := make([]treeEntry, 3000)
	for i := range es {
		es[i] = treeEntry{Path: fmt.Sprintf("src/mod%02d/part%d/f%04d.go", i%60, i%5, i), Changed: i%300 == 0}
	}
	for b.Loop() {
		buildTree(es, nil, true)
	}
}
