package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// movedCapCase is one way to move the capped grade.go:Letter and still pass.
type movedCapCase struct {
	edit           func(string) string
	name, file, id string
}

// moveCap moves the capped grade.go:Letter the way one case says, and returns the moved
// source, so the growth step can start from it.
func moveCap(t *testing.T, c movedCapCase) string {
	t.Helper()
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
	return src
}

// verifyCapFollows checks that the cap moved to c.id, that review names the move, that
// baseline moves the cap, and that growing the moved code still fails.
func verifyCapFollows(t *testing.T, c movedCapCase, src string) {
	t.Helper()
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
}

// TestCapFollowsMovedCode moves the capped grade.go:Letter to another file, renames it,
// moves it and makes it smaller, or moves its file to another package: the check
// passes, review names the new item and the cap it takes, baseline moves the cap, and
// the moved cap is not looser than main's. Growing it after the move still fails.
func TestCapFollowsMovedCode(t *testing.T) {
	cases := []movedCapCase{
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
			src := moveCap(t, c)
			verifyCapFollows(t, c, src)
		})
	}
}
