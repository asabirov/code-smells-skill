package main

import (
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
	"path"
	"strconv"
	"strings"

	"github.com/mibk/dupl/job"
	"github.com/mibk/dupl/syntax"
	"github.com/uudashr/gocognit"
)

// scanGo measures every Go file and adds production packages to the import graph.
// A file that does not parse fails the scan rather than being skipped, and so does a
// scan that finds no files or no functions, since it would pass by measuring nothing.
func scanGo(s *Scan, r *Rules, paths []string, graph map[string]map[string]bool) error {
	if len(paths) == 0 {
		return fmt.Errorf("found no Go files to measure, but %s lists go; check files.include and files.exclude", baselinePath)
	}
	module, moduleDir, err := modulePath(paths)
	if err != nil {
		return err
	}
	sources := map[string][]byte{}
	functions := 0
	for _, p := range paths {
		//nolint:gosec // p is a tracked repository file listed by git ls-files, the scanner's input
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		sources[p] = src
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, p, src, 0)
		if err != nil {
			return fmt.Errorf("cannot measure %s: %w", p, err)
		}
		scope := r.scope(p)
		s.set(scope, fileLines, p, physicalLines(src))
		functions += goFunctions(s, scope, p, codeLines(src), fset, f)
		if scope == production {
			goImports(graph, p, f, module, moduleDir)
		}
	}
	if functions == 0 {
		return fmt.Errorf("found no Go functions in %d files", len(paths))
	}
	goDuplicates(s, r, paths, sources)
	return nil
}

// goFunctions measures each function with a body and returns how many there were. Its
// lines are those that hold code, which code marks.
func goFunctions(s *Scan, scope, p string, code map[int]bool, fset *token.FileSet, f *ast.File) int {
	seen, n := map[string]int{}, 0
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		n++
		id := uniqueID(seen, p+":"+goName(fn))
		lines := 0
		for l := fset.Position(fn.Pos()).Line; l <= fset.Position(fn.End()).Line; l++ {
			if code[l] {
				lines++
			}
		}
		s.set(scope, functionLines, id, lines)
		s.set(scope, complexity, id, gocognit.Complexity(fn))
	}
	return n
}

// codeLines marks each line of src that holds a token other than a comment, so comment
// and blank lines do not count. A multi-line string marks every line it spans.
func codeLines(src []byte) map[int]bool {
	var sc scanner.Scanner
	file := token.NewFileSet().AddFile("", -1, len(src))
	sc.Init(file, src, nil, 0)
	code := map[int]bool{}
	for {
		pos, tok, lit := sc.Scan()
		if tok == token.EOF {
			return code
		}
		if tok == token.SEMICOLON && lit == "\n" {
			continue
		}
		first := file.Line(pos)
		for l := first; l <= first+strings.Count(lit, "\n"); l++ {
			code[l] = true
		}
	}
}

// goName is Name for a function and Type.Name for a method, whatever the receiver's
// pointer or type parameters.
func goName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return fn.Name.Name
	}
	t := fn.Recv.List[0].Type
	for {
		switch x := t.(type) {
		case *ast.StarExpr:
			t = x.X
		case *ast.IndexExpr:
			t = x.X
		case *ast.IndexListExpr:
			t = x.X
		case *ast.Ident:
			return x.Name + "." + fn.Name.Name
		default:
			return fn.Name.Name
		}
	}
}

func goImports(graph map[string]map[string]bool, p string, f *ast.File, module, moduleDir string) {
	dir := path.Dir(p)
	if graph[dir] == nil {
		graph[dir] = map[string]bool{}
	}
	for _, imp := range f.Imports {
		target, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		if local, ok := strings.CutPrefix(target, module+"/"); ok {
			graph[dir][path.Join(moduleDir, local)] = true
		}
	}
}

// modulePath names the Go module that owns the measured files and its directory: the
// directory that holds its go.mod, relative to the repository root. Most repositories
// keep go.mod at the root; one whose module sits below the root, such as this skill's
// scanner/go.mod, keeps it next to its files. A scan spans one module, so every file
// must agree.
func modulePath(paths []string) (module string, dir string, err error) {
	if m, readErr := readModule("go.mod"); readErr == nil {
		return m, "", nil
	}
	for _, p := range paths {
		m, d, readErr := goModFor(p)
		if readErr != nil {
			return "", "", readErr
		}
		if module != "" && m != module {
			return "", "", fmt.Errorf("the measured Go files span more than one module: %s and %s", module, m)
		}
		module, dir = m, d
	}
	return module, dir, nil
}

// goModFor walks up from p's directory to find the go.mod that owns p, and returns its
// module path and its directory relative to the repository root.
func goModFor(p string) (module string, dir string, err error) {
	dir = path.Dir(p)
	for {
		name := path.Join(dir, "go.mod")
		if m, readErr := readModule(name); readErr == nil {
			return m, dir, nil
		}
		parent := path.Dir(dir)
		if parent == dir {
			return "", "", fmt.Errorf("found no go.mod for %s", p)
		}
		dir = parent
	}
}

// readModule returns the module path that a go.mod declares.
func readModule(name string) (string, error) {
	//nolint:gosec // name is the root go.mod or one next to a measured file, never user input
	src, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(src), "\n") {
		if m, ok := strings.CutPrefix(line, "module "); ok {
			return strings.TrimSpace(m), nil
		}
	}
	return "", fmt.Errorf("%s does not name a module", name)
}

// goDuplicates finds dupl's syntax clones of at least dupTokens tokens across all Go
// files, grouped the way the dupl command groups them. It records each group by its
// members and dupl's hash of the clone's syntax, and counts the lines each file has
// inside a clone.
func goDuplicates(s *Scan, r *Rules, paths []string, sources map[string][]byte) {
	files := make(chan string)
	go func() {
		for _, p := range paths {
			files <- p
		}
		close(files)
	}()
	tree, data, done := job.BuildTree(job.Parse(files))
	<-done
	tree.Update(&syntax.Node{Type: -1})
	groups := map[string][][]*syntax.Node{}
	for m := range tree.FindDuplOver(dupTokens) {
		match := syntax.FindSyntaxUnits(*data, m, dupTokens)
		groups[match.Hash] = append(groups[match.Hash], match.Frags...)
	}
	covered := map[string]map[int]bool{}
	for hash, frags := range groups {
		n := distinctFragments(frags)
		if n < 2 {
			continue
		}
		var members []string
		for _, frag := range frags {
			cover(covered, sources, frag)
			members = append(members, frag[0].Filename)
		}
		setGroup(s, r, members, hex.EncodeToString([]byte(hash)), n)
	}
	for file, lines := range covered {
		s.set(r.scope(file), duplicateLines, file, len(lines))
	}
}

// cover marks the lines a clone fragment spans in its file.
func cover(covered map[string]map[int]bool, sources map[string][]byte, frag []*syntax.Node) {
	file := frag[0].Filename
	first := lineAt(sources[file], frag[0].Pos)
	last := lineAt(sources[file], frag[len(frag)-1].End-1)
	if covered[file] == nil {
		covered[file] = map[int]bool{}
	}
	for l := first; l <= last; l++ {
		covered[file][l] = true
	}
}

func distinctFragments(frags [][]*syntax.Node) int {
	seen := map[string]bool{}
	for _, f := range frags {
		seen[fmt.Sprintf("%s:%d", f[0].Filename, f[0].Pos)] = true
	}
	return len(seen)
}

func lineAt(src []byte, offset int) int {
	return strings.Count(string(src[:offset]), "\n") + 1
}
