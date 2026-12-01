package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// BenchmarkScan measures the in-process scan of a generated project tree. scan is the
// main hot path: every command (check, report, baseline and review) runs it, and it
// lists the files with git, parses the Go, measures complexity and duplication, and
// builds the import graph. A slowdown here slows every command.
//
// The setup writes a fixed tree of Go packages and inits a git repository for the file
// listing. It fails when the tree has fewer files than expected, so a setup bug cannot
// make the benchmark measure a smaller tree and look faster.
func BenchmarkScan(b *testing.B) {
	const files = 40
	dir := b.TempDir()
	writeBenchTree(b, dir, files)

	orig, err := os.Getwd()
	if err != nil {
		b.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		b.Fatal(err)
	}
	defer func() {
		if err := os.Chdir(orig); err != nil {
			b.Fatal(err)
		}
	}()

	baseline := &Baseline{
		Languages: []string{golang},
		Files:     Rules{Include: []string{"*.go"}},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s, err := scan(baseline)
		if err != nil {
			b.Fatal(err)
		}
		if len(s.Values[production][complexity]) == 0 {
			b.Fatal("the scan measured no functions")
		}
	}
}

// writeBenchTree writes files Go files across five packages, with each non-first
// package importing the first, and inits a git repository so gitFiles can list them.
func writeBenchTree(b *testing.B, dir string, files int) {
	b.Helper()
	//nolint:gosec // the go.mod is a fixture file in a temp dir, not a secret
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module bench\n\ngo 1.26\n"), 0o644); err != nil {
		b.Fatal(err)
	}
	for i := 0; i < files; i++ {
		pkg := fmt.Sprintf("pkg%02d", i%5)
		p := filepath.Join(dir, pkg, fmt.Sprintf("file%03d.go", i))
		//nolint:gosec // the fixture directory is a project folder, not a secret
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			b.Fatal(err)
		}
		//nolint:gosec // fixture source files in a temp dir, not secrets
		if err := os.WriteFile(p, []byte(benchSource(pkg, i)), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	//nolint:gosec // the benchmark inits git in its own temp dir
	if err := exec.Command("git", "-C", dir, "init", "-q").Run(); err != nil {
		b.Fatal(err)
	}
	got, err := countBenchFiles(dir)
	if err != nil {
		b.Fatal(err)
	}
	if got < files {
		b.Fatalf("the benchmark tree has %d go files, want at least %d", got, files)
	}
}

// benchSource is one parseable Go file: a function with a branch, and an import of the
// first package from the others so the scan also builds the import graph.
func benchSource(pkg string, i int) string {
	head := ""
	if i%5 != 0 {
		head = "import \"bench/pkg00\"\n\n"
	}
	return fmt.Sprintf("package %s\n\n%sfunc F%d(x int) int {\n\ty := x + %d\n\tif y > 100 {\n\t\treturn y - %d\n\t}\n\treturn y\n}\n", pkg, head, i, i, i%7)
}

// countBenchFiles counts the .go files under dir.
func countBenchFiles(dir string) (int, error) {
	n := 0
	err := filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		if strings.HasSuffix(p, ".go") {
			n++
		}
		return nil
	})
	return n, err
}
