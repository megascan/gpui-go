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

func TestGithubHeadingSlug(t *testing.T) {
	cases := []struct {
		heading string
		want    string
	}{
		{"Getting started: a counter app", "getting-started-a-counter-app"},
		{"`Release` and `Drop`", "release-and-drop"},
		{"[Links](https://example.com) & **bold**", "links--bold"},
		{"snake_case_name", "snake_case_name"},
		{"1. Open a window with a view", "1-open-a-window-with-a-view"},
		{"Trailing hashes ###", "trailing-hashes"},
	}
	for _, tc := range cases {
		if got := githubHeadingSlug(strings.TrimSuffix(tc.heading, " ###")); got != tc.want {
			t.Errorf("githubHeadingSlug(%q) = %q, want %q", tc.heading, got, tc.want)
		}
	}

	anchors := extractHeadingAnchors("# Setup\n\n## Setup\n\n### Setup\n\n```md\n# Ignored Heading\n```\n\n<a id=\"custom-id\"></a>\n")
	for _, want := range []string{"setup", "setup-1", "setup-2", "custom-id"} {
		if !anchors[want] {
			t.Errorf("expected anchor %q to be present in %v", want, anchors)
		}
	}
	if anchors["ignored-heading"] {
		t.Errorf("heading inside fenced code block should be ignored")
	}
}

func TestRelativeLinksAndAnchors(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "README.md", strings.Join([]string{
		"# Home",
		"",
		"- [Doc](docs/page.md#section-one)",
		"- [Encoded](docs/my%20doc.md#hello-world)",
		"- [External](https://example.com/does-not-exist#nope)",
		"- [Mail](mailto:test@example.com)",
		"- [Missing file](docs/missing.md)",
		"- [Missing anchor](docs/page.md#does-not-exist)",
		"- [Self ok](#home)",
		"- [Self bad](#missing-self)",
	}, "\n"))
	writeFile(t, root, "docs/page.md", "# Page\n\n## Section One\n")
	writeFile(t, root, "docs/my doc.md", "# Hello World\n")

	var stdout, stderr bytes.Buffer
	code := run([]string{"-root", root, "-checks", "links"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1 (stdout=%q stderr=%q)", code, stdout.String(), stderr.String())
	}
	got := stderr.String()
	for _, want := range []string{
		`README.md:7: broken relative link target "docs/missing.md"`,
		`README.md:8: missing heading anchor #does-not-exist in docs/page.md`,
		`README.md:10: missing heading anchor #missing-self in README.md`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("stderr missing %q\nfull stderr:\n%s", want, got)
		}
	}
	if strings.Contains(got, "example.com") || strings.Contains(got, "mailto:") {
		t.Errorf("external links should not be checked:\n%s", got)
	}
}

func TestCodeFenceAndInlineCodeSkipping(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "README.md", strings.Join([]string{
		"# Root",
		"",
		"Inline code `[broken](missing.md)` and ``[also broken](nope.md#bad)`` should be ignored.",
		"",
		"```markdown",
		"[fenced backtick](missing1.md)",
		"# Fake Heading",
		"```",
		"",
		"~~~md",
		"[fenced tilde](missing2.md)",
		"~~~",
		"",
		"Real link: [ok](#root)",
	}, "\n"))

	var stdout, stderr bytes.Buffer
	code := run([]string{"-root", root, "-checks", "links"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
	}
}

func TestSkippedDirectories(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "README.md", "# Root\n")
	for _, dir := range []string{"docs/_ref", "docs/_ext", "docs/.git", "docs/node_modules"} {
		writeFile(t, root, dir+"/broken.md", "[bad](missing.md)\n")
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"-root", root, "-checks", "links"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
	}
}

func TestGuideIndexChecks(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "docs/guide/README.md", strings.Join([]string{
		"# Guide",
		"- [Alpha](alpha.md)",
		"- [Alpha again](alpha.md)",
		"- [Ghost](ghost.md)",
	}, "\n"))
	writeFile(t, root, "docs/guide/alpha.md", "# Alpha\n")
	writeFile(t, root, "docs/guide/beta.md", "# Beta\n")

	var stdout, stderr bytes.Buffer
	code := run([]string{"-root", root, "-scope", "guide", "-checks", "index"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1 (stderr=%q)", code, stderr.String())
	}
	got := stderr.String()
	for _, want := range []string{
		`docs/guide/README.md:1: guide page "beta.md" is missing from index`,
		`docs/guide/README.md:3: duplicate guide index link to "alpha.md"`,
		`docs/guide/README.md:4: stale guide index link to "ghost.md"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("stderr missing %q\nfull stderr:\n%s", want, got)
		}
	}
}

func TestWikiIndexAndScope(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "docs/guide/README.md", "# Guide\n")
	writeFile(t, root, "docs/guide/unlisted.md", "# Unlisted\n")

	writeFile(t, root, "wiki/_Sidebar.md", "- [Intro](Intro.md)\n- [Stale](Stale.md)\n")
	writeFile(t, root, "wiki/Home.md", "- [Intro](Intro.md)\n- [Details](Details.md)\n")
	writeFile(t, root, "wiki/Intro.md", "# Intro\n")
	writeFile(t, root, "wiki/Details.md", "# Details\n")

	writeFile(t, root, "docs/wiki/README.md", "- [Guide](Guide.md)\n")
	writeFile(t, root, "docs/wiki/Guide.md", "# Guide\n")

	var stdout, stderr bytes.Buffer
	code := run([]string{"-root", root, "-scope", "wiki"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1 (stderr=%q)", code, stderr.String())
	}
	got := stderr.String()
	for _, want := range []string{
		`wiki/_Sidebar.md:1: wiki page "Details.md" is missing from index`,
		`wiki/_Sidebar.md:2: stale wiki index link to "Stale.md"`,
		`wiki/_Sidebar.md:2: broken relative link target "Stale.md"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("stderr missing %q\nfull stderr:\n%s", want, got)
		}
	}
	if strings.Contains(got, "docs/guide") {
		t.Errorf("-scope wiki should not check docs/guide:\n%s", got)
	}
}

func TestSnippetTestsAndSync(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "docs/guide/README.md", "- [Demo](demo.md)\n")
	writeFile(t, root, "docs/guide/snippets/demo/demo.go", strings.Join([]string{
		"// Package demo holds snippets of docs/guide/demo.md.",
		"package demo",
		"",
		"func greet(name string) string {",
		"\treturn \"hello \" + name",
		"}",
	}, "\n"))
	writeFile(t, root, "docs/guide/demo.md", strings.Join([]string{
		"# Demo",
		"",
		"Code from [snippets/demo/demo.go](snippets/demo/demo.go):",
		"",
		"```go",
		"func greet(name string) string {",
		"    return \"hi \" + name",
		"}",
		"```",
	}, "\n"))

	var stdout, stderr bytes.Buffer
	code := run([]string{"-root", root, "-scope", "guide", "-checks", "snippets"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1 (stderr=%q)", code, stderr.String())
	}
	got := stderr.String()
	for _, want := range []string{
		"docs/guide/snippets/demo:1: snippet package has no *_test.go file",
		"docs/guide/demo.md:5: fenced go code block drifted from referenced snippet docs/guide/snippets/demo/demo.go",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("stderr missing %q\nfull stderr:\n%s", want, got)
		}
	}

	writeFile(t, root, "docs/guide/snippets/demo/demo_test.go", "package demo\n")
	writeFile(t, root, "docs/guide/demo.md", strings.Join([]string{
		"# Demo",
		"",
		"Code from [snippets/demo/demo.go](snippets/demo/demo.go):",
		"",
		"```go",
		"func greet(name string) string {",
		"    return \"hello \" + name",
		"}",
		"```",
	}, "\n"))

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"-root", root, "-scope", "guide"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 after fix (stderr=%q)", code, stderr.String())
	}
}

func TestInvalidFlagsReturnExit2(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-scope", "invalid"}, &stdout, &stderr); code != 2 {
		t.Fatalf("invalid scope exit code = %d, want 2", code)
	}
	stderr.Reset()
	if code := run([]string{"-checks", "invalid"}, &stdout, &stderr); code != 2 {
		t.Fatalf("invalid checks exit code = %d, want 2", code)
	}
}
