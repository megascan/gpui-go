package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCheck_ValidFixture(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs/guide/README.md"), "- [Topic](topic.md)\n")
	writeFile(t, filepath.Join(root, "docs/guide/topic.md"), "# Topic\n\n```go\nfunc hello() string {\n\treturn \"hi\"\n}\n```\n\n<!-- doccheck:ignore: fragment -->\n```go\nnotInSnippets()\n```\n")
	writeFile(t, filepath.Join(root, "docs/guide/snippets/topic/topic.go"), "package topic\n\nfunc hello() string {\n\treturn \"hi\"\n}\n")

	var stdout, stderr bytes.Buffer
	code := run([]string{"-root", root}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run() = %d, stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "1 guides, 2 go blocks verified (1 ignored)") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
}

func TestCheck_DivergedBlockFailsWithFileAndLine(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs/guide/README.md"), "- [Topic](topic.md)\n")
	writeFile(t, filepath.Join(root, "docs/guide/topic.md"), "# Topic\n\n```go\nfunc drifted() {}\n```\n")
	writeFile(t, filepath.Join(root, "docs/guide/snippets/topic/topic.go"), "package topic\n\nfunc actual() {}\n")

	var stdout, stderr bytes.Buffer
	code := run([]string{"-root", root}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("run() = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "docs/guide/topic.md:3:") {
		t.Fatalf("stderr = %q, want file and line docs/guide/topic.md:3:", stderr.String())
	}
}

func TestCheck_MissingReadmeIndexFails(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs/guide/README.md"), "# Guides\n")
	writeFile(t, filepath.Join(root, "docs/guide/unindexed.md"), "# Unindexed\n")

	var stdout, stderr bytes.Buffer
	code := run([]string{"-root", root}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("run() = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "docs/guide/README.md: missing link to unindexed.md") {
		t.Fatalf("stderr = %q, want missing link report", stderr.String())
	}
}
