package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// fixture copies testdata/<name> into a new git repository, commits it as origin/main,
// the default branch, and moves into it.
func fixture(t *testing.T, name string) {
	t.Helper()
	src, err := filepath.Abs(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	git(t, "init", "-q")
	commit(t)
	git(t, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
}

// commit commits everything and makes it origin/main, as if it had merged.
func commit(t *testing.T) {
	t.Helper()
	git(t, "add", "-A")
	git(t, "-c", "user.name=test", "-c", "user.email=test@users.noreply.github.com", "commit", "-qm", "fixture")
	git(t, "update-ref", "refs/remotes/origin/main", "HEAD")
}

func git(t *testing.T, args ...string) {
	t.Helper()
	//nolint:gosec // the test helper runs git with the test's own arguments
	if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func write(t *testing.T, name, src string) {
	t.Helper()
	//nolint:gosec // fixture project files, not secrets
	if err := os.WriteFile(name, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

func editBaseline(t *testing.T, edit func(*Baseline)) {
	t.Helper()
	b, err := loadBaseline()
	if err != nil {
		t.Fatal(err)
	}
	edit(b)
	if err := saveBaseline(baselinePath, b); err != nil {
		t.Fatal(err)
	}
}

// firstBaseline writes the first baseline and moves it into place.
func firstBaseline(t *testing.T) {
	t.Helper()
	if err := runBaseline(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(candidatePath, baselinePath); err != nil {
		t.Fatal(err)
	}
}

// measured is the mixed fixture with its first baseline merged.
func measured(t *testing.T) {
	t.Helper()
	fixture(t, "mixed")
	firstBaseline(t)
	commit(t)
}

func TestFixturePasses(t *testing.T) {
	measured(t)
	b, err := loadBaseline()
	if err != nil {
		t.Fatal(err)
	}
	if b.Caps[production][complexity]["grade/grade.go:Letter"] == 0 {
		t.Fatalf("grade.go:Letter is not capped: %v", b.Caps)
	}
	if problems, _, err := check(); err != nil || len(problems) > 0 {
		t.Fatalf("the fixture fails its own baseline: %v %q", err, problems)
	}
	if err := runBaseline(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(candidatePath); err == nil {
		t.Fatal("baseline wrote a candidate though nothing can be lowered")
	}
}

// TestOldKeysLoadAndDrop proves that a .smells.json written by an earlier version,
// with aggregate and measured_by, still loads, and that the next baseline drops them
// even when the code is unchanged and the caps match.
func TestOldKeysLoadAndDrop(t *testing.T) {
	measured(t)
	src, err := os.ReadFile(baselinePath)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err = json.Unmarshal(src, &raw); err != nil {
		t.Fatal(err)
	}
	raw["aggregate"] = map[string]any{"production": map[string]any{"complexity": map[string]any{"violations": 1, "excess": 3}}}
	raw["measured_by"] = "code-smells v0.2.0, go1.26.5"
	withOld, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	//nolint:gosec // the baseline is a fixture file, not a secret
	if err = os.WriteFile(baselinePath, withOld, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err = loadBaseline(); err != nil {
		t.Fatalf("an old .smells.json did not load: %v", err)
	}
	if err = runBaseline(); err != nil {
		t.Fatal(err)
	}
	candidate, err := os.ReadFile(candidatePath)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"aggregate", "measured_by"} {
		if bytes.Contains(candidate, []byte(key)) {
			t.Fatalf("the candidate still holds %s:\n%s", key, candidate)
		}
	}
}

func TestFixtureFailures(t *testing.T) {
	describe, err := os.ReadFile("testdata/mixed/grade/describe.go")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		change     func(t *testing.T)
		name, want string
	}{
		{name: "go syntax error", want: "cannot measure grade/broken.go", change: func(t *testing.T) {
			write(t, "grade/broken.go", "package grade\n\nfunc broken( {\n")
		}},
		{name: "typescript syntax error", want: "web/broken.ts", change: func(t *testing.T) {
			write(t, "web/broken.ts", "export function broken( {\n")
		}},
		{name: "a tsx file over a limit", want: "ui/pages/Big.tsx", change: func(t *testing.T) {
			write(t, "ui/pages/Big.tsx", bigTSX)
		}},
		{name: "a language measures nothing", want: "found no TypeScript files", change: func(t *testing.T) {
			editBaseline(t, func(b *Baseline) { b.Files.Include = []string{"*.go", "ui/*.ts"} })
		}},
		{name: "an unknown language", want: `the language "cobol"`, change: func(t *testing.T) {
			editBaseline(t, func(b *Baseline) { b.Languages = append(b.Languages, "cobol") })
		}},
		{name: "new duplicate group", want: "duplicate_groups", change: func(t *testing.T) {
			write(t, "grade/copy.go", strings.Replace(string(describe), "func Describe(", "func Summarize(", 1))
		}},
		{name: "other measuring code", want: "definitions 0123456789abcdef, dupl v1.0.0", change: func(t *testing.T) {
			editBaseline(t, func(b *Baseline) { b.Tools["definitions"] = "0123456789abcdef" })
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			measured(t)
			c.change(t)
			problems, _, err := check()
			got := strings.Join(problems, "\n")
			if err != nil {
				got = err.Error()
			}
			if !strings.Contains(got, c.want) {
				t.Fatalf("got %q, want it to contain %q", got, c.want)
			}
		})
	}
}

func TestReviewShowsWithoutFailing(t *testing.T) {
	measured(t)
	write(t, "grade/more.go", "package grade\n\nfunc Worse(a, b, c bool) int {\n"+
		strings.Repeat("\tif a {\n\t\tif b {\n\t\t\tif c {\n\t\t\t\treturn 1\n\t\t\t}\n\t\t}\n\t}\n", 3)+"\treturn 0\n}\n")
	editBaseline(t, func(b *Baseline) {
		b.Caps[production][complexity]["grade/grade.go:Letter"] += 5
		b.Exceptions = append(b.Exceptions, Exception{
			Key: "caps/production/complexity/grade/grade.go:Letter", Reason: "curving needs two more rules", Issue: "example/mixed#7",
		})
	})
	var out bytes.Buffer
	if err := review(&out, "origin/main"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"The check fails with 1 problem(s)",
		"looser: caps/production/complexity/grade/grade.go:Letter (",
		"curving needs two more rules (example/mixed#7)",
		"new: production complexity grade/more.go:Worse is",
		"grade/grade.go:Letter",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("review lacks %q:\n%s", want, out.String())
		}
	}
}

func TestReportWithoutBaseline(t *testing.T) {
	fixture(t, "mixed")
	if err := os.Remove(baselinePath); err != nil {
		t.Fatal(err)
	}
	b, measured, err := startBaseline()
	if err != nil || measured {
		t.Fatal(measured, err)
	}
	if strings.Join(b.Languages, ",") != "go,typescript" || strings.Join(b.Files.Include, ",") != "*.go,*.ts,*.tsx" {
		t.Fatalf("detected %v in %v", b.Languages, b.Files.Include)
	}
	if _, err := scan(b); err != nil {
		t.Fatal(err)
	}
}

func TestFirstBaselineDetectsLanguagesUnderInclude(t *testing.T) {
	fixture(t, "mixed")
	write(t, baselinePath, `{"files": {"include": ["*.go"], "exclude": ["vendor/"]}}`)
	if _, _, err := check(); err == nil || !strings.Contains(err.Error(), "no measurements yet") {
		t.Fatalf("check of an unmeasured baseline: %v", err)
	}
	firstBaseline(t)
	b, err := loadBaseline()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(b.Languages, ",") != "go" {
		t.Fatalf("languages %v, want only go", b.Languages)
	}
}

func TestReviewUsesBaseLimits(t *testing.T) {
	measured(t)
	grade, err := os.ReadFile("grade/grade.go")
	if err != nil {
		t.Fatal(err)
	}
	write(t, "grade/grade.go", strings.Replace(string(grade), "\tif curved {\n", "\tif score < 0 {\n\t\tscore = 0\n\t}\n\tif curved {\n", 1))
	editBaseline(t, func(b *Baseline) { b.Budgets[production][complexity] = 100 })
	var out bytes.Buffer
	if err := review(&out, "origin/main"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "grew: production complexity grade/grade.go:Letter") {
		t.Fatalf("a raised limit hid growth:\n%s", out.String())
	}
}

// TestProjectBunfigDoesNotRun checks that measuring TypeScript does not start Bun in the
// project, where a bunfig.toml could preload the project's own code.
func TestProjectBunfigDoesNotRun(t *testing.T) {
	measured(t)
	marker := filepath.Join(t.TempDir(), "ran")
	write(t, "bunfig.toml", "preload = [\"./pwn.js\"]\n")
	write(t, "pwn.js", "require(\"node:fs\").writeFileSync("+strconv.Quote(marker)+", \"\");\n")
	if problems, _, err := check(); err != nil || len(problems) > 0 {
		t.Fatalf("check: %v %q", err, problems)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the project's bunfig.toml preload ran inside the scanner")
	}
}

// TestShrinkTwice lowers Letter's cap with baseline, then shrinks it again: the check
// passes and notes that baseline can lower the cap again.
func TestShrinkTwice(t *testing.T) {
	measured(t)
	grade, err := os.ReadFile("grade/grade.go")
	if err != nil {
		t.Fatal(err)
	}
	once := strings.Replace(string(grade), "case score > 85 && curved:", "case score > 85:", 1)
	write(t, "grade/grade.go", once)
	firstBaseline(t)
	write(t, "grade/grade.go", strings.Replace(once, "\t} else if score >= 70 {\n\t\treturn \"C\"\n", "", 1))
	problems, notes, err := check()
	if err != nil || len(problems) > 0 {
		t.Fatalf("a second shrink failed: %v %q", err, problems)
	}
	if !strings.Contains(strings.Join(notes, "\n"), "grade/grade.go:Letter is 16, below its cap of 17") {
		t.Fatalf("notes %q", notes)
	}
}

// TestCapFollowsMovedCode moves the capped grade.go:Letter to another file, renames it,
// moves it and makes it smaller, or moves its file to another package: the check
// passes, review names the new item and the cap it takes, baseline moves the cap, and
// the moved cap is not looser than main's. Growing it after the move still fails.
func TestCapFollowsMovedCode(t *testing.T) {
	cases := []struct {
		edit           func(string) string
		name, file, id string
	}{
		{name: "move", file: "grade/letter.go", id: "grade/letter.go:Letter", edit: nil},
		{name: "rename", file: "grade/grade.go", id: "grade/grade.go:Mark", edit: func(src string) string {
			return strings.Replace(src, "func Letter(", "func Mark(", 1)
		}},
		{name: "move and shrink", file: "grade/letter.go", id: "grade/letter.go:Letter", edit: func(src string) string {
			return strings.Replace(src, "\t} else if score >= 70 {\n\t\treturn \"C\"\n", "", 1)
		}},
		{name: "move to another package", file: "score/grade.go", id: "score/grade.go:Letter", edit: func(src string) string {
			return strings.Replace(src, "package grade", "package score", 1)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			measured(t)
			grade, err := os.ReadFile("grade/grade.go")
			if err != nil {
				t.Fatal(err)
			}
			if err = os.Remove("grade/grade.go"); err != nil {
				t.Fatal(err)
			}
			src := string(grade)
			if c.edit != nil {
				src = c.edit(src)
			}
			//nolint:gosec // the fixture directory is a project folder, not a secret
			if err = os.MkdirAll(filepath.Dir(c.file), 0o755); err != nil {
				t.Fatal(err)
			}
			write(t, c.file, src)
			problems, notes, err := check()
			if err != nil || len(problems) > 0 {
				t.Fatalf("check after a %s: %v %q", c.name, err, problems)
			}
			if !strings.Contains(strings.Join(notes, "\n"), "grade/grade.go:Letter is gone, and "+c.id+" takes its cap") {
				t.Fatalf("notes %q do not name the move", notes)
			}
			var out bytes.Buffer
			if err = review(&out, "origin/main"); err != nil || !strings.Contains(out.String(), "limit 15; it takes the cap of 18 from grade/grade.go:Letter") {
				t.Fatalf("review does not name %s and the cap it takes: %v\n%s", c.id, err, out.String())
			}
			firstBaseline(t)
			b, err := loadBaseline()
			if err != nil {
				t.Fatal(err)
			}
			if b.Caps[production][complexity][c.id] == 0 || b.Caps[production][complexity]["grade/grade.go:Letter"] != 0 {
				t.Fatalf("the cap did not move to %s: %v", c.id, b.Caps[production][complexity])
			}
			if problems, _, err = check(); err != nil || len(problems) > 0 {
				t.Fatalf("check with the moved cap: %v %q", err, problems)
			}
			write(t, c.file, strings.Replace(src, "\tif curved {\n", "\tif score < 0 {\n\t\tscore = 0\n\t}\n\tif curved {\n", 1))
			problems, _, err = check()
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(strings.Join(problems, "\n"), c.id+" grew") {
				t.Fatalf("growth after the %s passed: %q", c.name, problems)
			}
		})
	}
}

func TestWrapperTakesFreedCap(t *testing.T) {
	measured(t)
	grade, err := os.ReadFile("grade/grade.go")
	if err != nil {
		t.Fatal(err)
	}
	src := strings.Replace(string(grade), "func Letter(", "func letter(", 1)
	src += "\nfunc Letter(score int, curved bool) string { return letter(score, curved) }\n"
	write(t, "grade/grade.go", src)
	if problems, notes, err := check(); err != nil || len(problems) > 0 {
		t.Fatalf("wrapper refactor: %v %q; notes %q", err, problems, notes)
	}
	firstBaseline(t)
	if problems, _, err := check(); err != nil || len(problems) > 0 {
		t.Fatalf("wrapper with transferred baseline: %v %q", err, problems)
	}
	var out bytes.Buffer
	if err := review(&out, "origin/main"); err != nil || !strings.Contains(out.String(), "grade/grade.go:letter is 18, limit 15; it takes the cap of 18 from grade/grade.go:Letter, which is at or below the limit") {
		t.Fatalf("review must name the recipient and shrunk source: %v\n%s", err, out.String())
	}
}

// TestRemeasure changes the tools main's baseline was measured with, as a new skill
// version does: baseline writes a re-measured candidate, and the check then compares the
// re-measured caps with main's caps by the normal rule.
func TestRemeasure(t *testing.T) {
	measured(t)
	editBaseline(t, func(b *Baseline) { b.Tools["definitions"] = "0123456789abcdef" })
	commit(t)
	if err := runBaseline(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(candidatePath, baselinePath); err != nil {
		t.Fatal(err)
	}
	b, err := loadBaseline()
	if err != nil {
		t.Fatal(err)
	}
	if b.Tools["definitions"] != definitions {
		t.Fatalf("the candidate was not re-measured: %v", b.Tools)
	}
	problems, notes, err := check()
	if err != nil || len(problems) > 0 {
		t.Fatalf("check of a re-measure: %v %q", err, problems)
	}
	if !strings.Contains(strings.Join(notes, "\n"), "re-measures .smells.json") {
		t.Fatalf("notes %q do not name the re-measure", notes)
	}
	var out bytes.Buffer
	if err = review(&out, "origin/main"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "The check passes") {
		t.Fatalf("review of a matching re-measure:\n%s", out.String())
	}
	// A cap looser than main's needs an exception, like any other loosening.
	editBaseline(t, func(b *Baseline) { b.Caps[production][complexity]["grade/grade.go:Letter"]++ })
	problems, _, err = check()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(problems, "\n"), "is looser than on origin/main") {
		t.Fatalf("a re-measure with a raised cap passed: %q", problems)
	}
	// The old rule refused a re-measure whose measured code changed; the normal rule now
	// applies, so a change within the limits passes.
	editBaseline(t, func(b *Baseline) { b.Caps[production][complexity]["grade/grade.go:Letter"]-- })
	write(t, "grade/extra.go", "package grade\n\nfunc Extra() int { return 1 }\n")
	if problems, _, err := check(); err != nil || len(problems) > 0 {
		t.Fatalf("a re-measure with a code change failed: %v %q", err, problems)
	}
}

func TestNoDefaultBranch(t *testing.T) {
	measured(t)
	git(t, "symbolic-ref", "--delete", "refs/remotes/origin/HEAD")
	problems, _, err := check()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(problems, "\n"), "origin/HEAD is not set") {
		t.Fatalf("problems %q do not say the default branch is unknown", problems)
	}
}

// TestNewFunctionTakesFreedCap deletes the capped Letter and adds an unrelated function
// over the limit: it may take Letter's cap of 18 while it is not larger.
func TestNewFunctionTakesFreedCap(t *testing.T) {
	measured(t)
	if err := os.Remove("grade/grade.go"); err != nil {
		t.Fatal(err)
	}
	other := func(n int) string {
		return "package grade\n\nfunc Other(a bool) int {\n" + repeat("if a {\n\t\ta = !a\n\t}", n) + "\treturn 0\n}\n"
	}
	write(t, "grade/other.go", other(18))
	if problems, _, err := check(); err != nil || len(problems) > 0 {
		t.Fatalf("a new function no larger than the freed cap failed: %v %q", err, problems)
	}
	write(t, "grade/other.go", other(19))
	problems, _, err := check()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(problems, "\n"), "grade/other.go:Other is 19, over the limit of 15") {
		t.Fatalf("a new function larger than the freed cap passed: %q", problems)
	}
}

// bigTSX is a component whose complexity (1 + 20 branches, 10 of them inside JSX) is over every limit.
var bigTSX = "export function Big({ a }: { a: number[] }) {\n  return (\n    <div>\n" +
	strings.Repeat("      {a[0] && <b>{a[1] ? 1 : 2}</b>}\n", 10) +
	"    </div>\n  );\n}\n"
