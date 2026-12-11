package matrix

import (
	"testing"
)

func TestLint_APIContractsFreshness(t *testing.T) {
	baseFiles := map[string]string{
		"window.go": `package gpui

type Window struct{}

func (w *Window) InactiveFrameInterval() int { return 0 }
func (w *Window) WithFocusTrap(active bool, f func(*Window)) {}

type ElementStateDropper interface {
	DropElementState()
}
`,
		"tab_stop.go": `package gpui

type TabStopOperationTrapStart struct{}
type TabStopOperationTrapEnd struct{}
`,
		"docs/api-contracts.md": `# Root API contracts

- Files: ` + "`window.go`" + `, ` + "`tab_stop.go`" + `, ` + "`tab_*.go`" + `.
- Symbols: ` + "`Window.InactiveFrameInterval`" + `, ` + "`(Window).WithFocusTrap`" + `, ` + "`ElementStateDropper`" + `, ` + "`TabStopOperationTrapStart`" + `, ` + "`TabStopOperationTrapEnd`" + `.
- Rust identifiers ignored: ` + "`App::global`" + `, ` + "`anyhow::Result<T>`" + `, ` + "`#[derive(AppContext)]`" + `, upstream ` + "`A11y`" + `.
- Non-root package types ignored: ` + "`scheduler.Scope`" + `, ` + "`a11y.Role`" + `, ` + "`gpuiutil.Deferred`" + `.

` + "```go\n// Fenced code blocks are ignored: missing_example.go DeletedSymbol\nvar _ = NonExistentType{}\n```" + `
`,
	}

	t.Run("valid", func(t *testing.T) {
		probs := lintTree(t, baseFiles)
		if len(probs) != 0 {
			t.Fatalf("unexpected problems: %v", probs)
		}
	})

	t.Run("deleted_filename_in_backticks", func(t *testing.T) {
		files := cloneMap(baseFiles)
		files["docs/api-contracts.md"] += "\n- Stale file: `stubs.go`.\n"
		probs := lintTree(t, files)
		if !hasProblem(probs, `referenced Go file "stubs.go" does not exist`) {
			t.Fatalf("expected missing stubs.go error, got %v", probs)
		}
	})

	t.Run("deleted_filename_in_prose", func(t *testing.T) {
		files := cloneMap(baseFiles)
		files["docs/api-contracts.md"] += "\n- Stale file in prose: stubs.go.\n"
		probs := lintTree(t, files)
		if !hasProblem(probs, `referenced Go file "stubs.go" does not exist`) {
			t.Fatalf("expected missing stubs.go error, got %v", probs)
		}
	})

	t.Run("missing_exported_type", func(t *testing.T) {
		files := cloneMap(baseFiles)
		files["docs/api-contracts.md"] += "\n- Missing type: `DeletedRootType`.\n"
		probs := lintTree(t, files)
		if !hasProblem(probs, `referenced root symbol "DeletedRootType" not found in package gpui`) {
			t.Fatalf("expected missing DeletedRootType error, got %v", probs)
		}
	})

	t.Run("missing_exported_member", func(t *testing.T) {
		files := cloneMap(baseFiles)
		files["docs/api-contracts.md"] += "\n- Missing method: `Window.DeletedMethod`.\n"
		probs := lintTree(t, files)
		if !hasProblem(probs, `member "DeletedMethod" not found on "Window"`) {
			t.Fatalf("expected missing Window.DeletedMethod error, got %v", probs)
		}
	})
}

func cloneMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
