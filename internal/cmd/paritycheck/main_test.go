package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/megascan/gpui-go/internal/cmd/paritycheck/matrix"
)

func TestRun_RescannerReceivesAreas(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.27\n",
		"docs/port/PARITY.md": `# Parity

## 2. Totals

| Area file | Upstream scope | Milestone | Go paths owned | Files | Public items | Tests |
|---|---|---|---|---|---|---|
| [parity/a.md](parity/a.md) | a | M0 | root | 1 | 1 | 0 |
| [parity/b.md](parity/b.md) | b | M0 | root | 1 | 1 | 0 |

## 5. Deviations and limits

| Id | Limit | Upstream | Source |
|---|---|---|---|
| L-GLYPH | x | y | z |
`,
		"docs/port/parity/a.md":               "# Parity: a\n\n## src/a.rs\n\nGo target: `a.go` (package `gpui`)\n\n| Upstream item | Kind | Line | Cfg | Go symbol | Status |\n|---|---|---|---|---|---|\n| `Foo` | struct | 1 |  | `Foo` | done |\n",
		"docs/port/parity/b.md":               "# Parity: b\n\n## src/b.rs\n\nGo target: `a.go` (package `gpui`)\n\n| Upstream item | Kind | Line | Cfg | Go symbol | Status |\n|---|---|---|---|---|---|\n| `Foo` | struct | 1 |  | `Foo` | done |\n",
		"docs/port/parity/styled-methods.tsv": "# header\n",
		"a.go":                                "package gpui\n\ntype Foo struct{}\n",
		"_ref/placeholder":                    "",
	}
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	orig := matrix.Rescanner
	t.Cleanup(func() { matrix.Rescanner = orig })

	var gotAreas []string
	matrix.Rescanner = func(_ string, _ *matrix.Matrix, areas []string, _ io.Writer) error {
		gotAreas = append([]string(nil), areas...)
		return nil
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"-root", root, "-rescan", "-area", "a, b"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, stderr.String())
	}
	if !slices.Equal(gotAreas, []string{"a", "b"}) {
		t.Fatalf("Rescanner areas = %q, want [a b]", gotAreas)
	}
}
