package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", full, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", full, err)
	}
}

func writePassingRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()

	writeFile(t, root, "go.mod", "module example.com/demo\n\ngo 1.27\n")
	writeFile(t, root, "root.go", `package demo

type Widget struct {
	Label string
}

func NewWidget() *Widget { return &Widget{} }

func (w *Widget) Paint() {}
`)
	writeFile(t, root, "slider/slider.go", `package slider

type Handle struct{}
`)
	writeFile(t, root, "ui/button.go", `package ui

type ButtonOptions struct{}
`)
	writeFile(t, root, "internal/helper/helper.go", `package helper

func secret() {}
`)
	writeFile(t, root, "docs/guide/README.md", `# Guide

- [Intro](intro.md)
- [Slider](slider.md)
`)
	writeFile(t, root, "docs/guide/intro.md", `# Intro

`+"```go"+`
w := NewWidget()
w.Paint()
`+"```"+`

`+"```go"+`
func counterMain() {
	println("ok")
}
`+"```"+`
`)
	writeFile(t, root, "docs/guide/slider.md", `# Slider

`+"```go"+`
var h slider.Handle
_ = h
`+"```"+`
`)
	writeFile(t, root, "docs/guide/snippets/intro/intro.go", `package intro

func example() {
	w := NewWidget()
	w.Paint()
}
`)
	writeFile(t, root, "docs/guide/snippets/slider/slider.go", `package slider

func example() {
	var h slider.Handle
	_ = h
}
`)
	writeFile(t, root, "examples/counter/main.go", `package main

func counterMain() {
	println("ok")
}
`)
	hello := `package main

func main() {
	println("hello")
}
`
	writeFile(t, root, "examples/hello_world/main.go", hello)
	writeFile(t, root, "docs/api-contracts.md", `# Contracts

`+"`Widget`"+`, `+"`NewWidget`"+`, `+"`(*Widget).Paint`"+`, `+"`Widget.Label`"+`, `+"`A11y`"+`.
`)
	writeFile(t, root, "skills/gpui-go/SKILL.md", `# Skill

Covers `+"`demo`"+` and `+"`slider`"+`.

## Canonical skeleton

`+"```go\n"+hello+"```"+`
`)
	writeFile(t, root, "skills/gpui-go/references/extra.md", `# Extra

Also documents `+"`example.com/demo/ui`"+`.
`)
	return root
}

func TestRunPassingFixture(t *testing.T) {
	root := writePassingRepo(t)
	var stdout, stderr bytes.Buffer
	code := run([]string{"-root", root}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr:\n%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "doccheck: ok") {
		t.Fatalf("expected ok message, got %q", stdout.String())
	}
}

func TestCheckGuides(t *testing.T) {
	root := writePassingRepo(t)
	writeFile(t, root, "docs/guide/unindexed.md", "# Unindexed\n")
	writeFile(t, root, "docs/guide/README.md", "# Guide\n\n- [Intro](intro.md)\n- [Slider](slider.md)\n- [Broken](missing.md)\n")

	diags, err := checkGuides(root)
	if err != nil {
		t.Fatalf("checkGuides error: %v", err)
	}
	if len(diags) != 2 {
		t.Fatalf("expected 2 diagnostics, got %d: %v", len(diags), diags)
	}
	joined := diags[0].String() + "\n" + diags[1].String()
	if !strings.Contains(joined, "docs/guide/unindexed.md") {
		t.Fatalf("expected missing guide diagnostic, got:\n%s", joined)
	}
	if !strings.Contains(joined, "docs/guide/README.md:5: [guides]") {
		t.Fatalf("expected broken link diagnostic with line 5, got:\n%s", joined)
	}
}

func TestCheckSnippets(t *testing.T) {
	root := writePassingRepo(t)
	writeFile(t, root, "docs/guide/intro.md", `# Intro

`+"```go"+`
w := NewWidget()
w.DivergedMethod()
`+"```"+`
`)

	diags, err := checkSnippets(root)
	if err != nil {
		t.Fatalf("checkSnippets error: %v", err)
	}
	if len(diags) != 1 {
		t.Fatalf("expected 1 diagnostic, got %d: %v", len(diags), diags)
	}
	d := diags[0]
	if d.File != "docs/guide/intro.md" || d.Line != 3 || d.Check != "snippets" {
		t.Fatalf("unexpected diagnostic: %s", d.String())
	}
	if d.Hint == "" {
		t.Fatalf("expected remediation hint in %s", d.String())
	}
}

func TestCheckContracts(t *testing.T) {
	root := writePassingRepo(t)
	writeFile(t, root, "docs/api-contracts.md", `# Contracts

Valid: `+"`Widget`"+`, `+"`(*Widget).Paint`"+`, `+"`FluentBuilder`"+`, `+"`t.Fatal`"+`.
Removed: `+"`RemovedType`"+`, `+"`(*Widget).GoneMethod`"+`.
`)

	diags, err := checkContracts(root)
	if err != nil {
		t.Fatalf("checkContracts error: %v", err)
	}
	if len(diags) != 2 {
		t.Fatalf("expected 2 diagnostics, got %d: %v", len(diags), diags)
	}
	var out strings.Builder
	for _, d := range diags {
		if d.File != "docs/api-contracts.md" || d.Line != 4 || d.Check != "contracts" {
			t.Fatalf("unexpected diagnostic: %s", d.String())
		}
		out.WriteString(d.String())
		out.WriteByte('\n')
	}
	got := out.String()
	if !strings.Contains(got, "RemovedType") || !strings.Contains(got, "GoneMethod") {
		t.Fatalf("missing expected symbols in diagnostics:\n%s", got)
	}
}

func TestCheckSkillsSkeletonDrift(t *testing.T) {
	root := writePassingRepo(t)
	writeFile(t, root, "examples/hello_world/main.go", `package main

func main() {
	println("changed")
}
`)

	diags, err := checkSkills(root)
	if err != nil {
		t.Fatalf("checkSkills error: %v", err)
	}
	if len(diags) != 1 {
		t.Fatalf("expected 1 diagnostic, got %d: %v", len(diags), diags)
	}
	d := diags[0]
	if d.File != "skills/gpui-go/SKILL.md" || d.Check != "skills" || !strings.Contains(d.Message, "canonical skeleton diverges") {
		t.Fatalf("unexpected diagnostic: %s", d.String())
	}
}

func TestCheckSkillsMissingPackageWordBoundary(t *testing.T) {
	root := writePassingRepo(t)
	writeFile(t, root, "skills/gpui-go/references/extra.md", "# Extra\n\nMentions gpui only.\n")

	diags, err := checkSkills(root)
	if err != nil {
		t.Fatalf("checkSkills error: %v", err)
	}
	if len(diags) != 1 {
		t.Fatalf("expected 1 diagnostic for missing ui package, got %d: %v", len(diags), diags)
	}
	if !strings.Contains(diags[0].Message, `"ui"`) {
		t.Fatalf("expected missing ui package diagnostic, got: %s", diags[0].String())
	}
}

func TestRunCheckSelectionAndExitCodes(t *testing.T) {
	root := writePassingRepo(t)
	writeFile(t, root, "docs/guide/extra.md", "# Extra\n")

	var stdout, stderr bytes.Buffer
	code := run([]string{"-root", root, "-checks", "contracts,skills"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit 0 when skipping guides, got %d; stderr:\n%s", code, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"-root", root, "-checks", "guides"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("expected exit 1 for failing guides check, got %d", code)
	}
	if !strings.Contains(stderr.String(), "[guides]") {
		t.Fatalf("expected [guides] diagnostic, got:\n%s", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"-root", root, "-checks", "bogus"}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("expected exit 2 for unknown check, got %d", code)
	}
}
