package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestGoModuleSubdirectoryCycle builds two packages below the module root that import
// each other, and checks the import graph finds the cycle. Source and target nodes must
// use the same path root: with the module below the repository root a source node is
// sub/a, so its target must be sub/b, not b, or the two edges miss the cycle.
func TestGoModuleSubdirectoryCycle(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for _, d := range []string{filepath.Join("sub", "a"), filepath.Join("sub", "b")} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join("sub", "go.mod"), "module example.com/sub\n\ngo 1.26\n")
	write(t, filepath.Join("sub", "a", "a.go"), "package a\n\nimport \"example.com/sub/b\"\n\nfunc F() { b.G() }\n")
	write(t, filepath.Join("sub", "b", "b.go"), "package b\n\nimport \"example.com/sub/a\"\n\nfunc G() { a.F() }\n")
	s := newScan()
	rules := defaultBaseline().Files
	if err := rules.compile(); err != nil {
		t.Fatal(err)
	}
	graph := map[string]map[string]bool{}
	if err := scanGo(s, &rules, []string{"sub/a/a.go", "sub/b/b.go"}, graph); err != nil {
		t.Fatalf("scanGo with a subdirectory go.mod: %v", err)
	}
	addGraph(s, graph)
	if got := s.Values[production][cycles]; len(got) != 1 {
		t.Fatalf("the import cycle was not detected: %d cycles in %v", len(got), got)
	}
}
