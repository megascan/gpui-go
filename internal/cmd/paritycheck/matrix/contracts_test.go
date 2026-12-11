package matrix

import (
	"strings"
	"testing"
)

func TestLint_APIContractsValid(t *testing.T) {
	files := map[string]string{
		"gpui.go": `package gpui

type App struct{}

func (a *App) Quit() {}

type Context[T any] struct {
	*App
}

type pathHash uint64

func (h pathHash) extend() pathHash { return h }

type PlatformAtlas interface {
	Update() error
}

type Style struct{}
`,
		"text_system_line.go": "package gpui\n\ntype DecorationRun struct{}\n",
		"render/render.go": `package render

type Renderer interface {
	Draw()
}
`,
		"docs/api-contracts.md": `# Root API contracts

## 1. Contexts (gpui.go)

- ` + "`App`" + `, ` + "`Context[T]`" + `, ` + "`Context.Quit`" + `, ` + "`(pathHash).extend`" + `, ` + "`PlatformAtlas.Update`" + `.
- ` + "`render.Renderer`" + ` and ` + "`render.Draw`" + ` in ` + "`render/render.go`" + `.
- Text files ` + "`text_system*.go`" + ` define ` + "`DecorationRun`" + `.
- Upstream Rust notes ` + "`App::global`" + `, ` + "`&mut Window`" + `, ` + "`#[derive(IntoElement)]`" + `, ` + "`Task<Result<()>>`" + `, ` + "`impl Styled for Style`" + ` are ignored.

| Primitive | Upstream | Contract |
|---|---|---|
| ` + "`Quit`" + ` | ` + "`upstream_quit_fn`" + ` | quits the app |

` + "```go\ntype ExampleOnlyType struct{}\n```" + `
`,
	}
	probs := lintTree(t, files)
	if len(probs) != 0 {
		t.Fatalf("expected no problems, got %v", probs)
	}
}

func TestLint_APIContractsMissingFile(t *testing.T) {
	files := map[string]string{
		"gpui.go": "package gpui\n\ntype App struct{}\n",
		"docs/api-contracts.md": `# Root API contracts

Line 3 cites ` + "`stubs.go`" + ` which was deleted.
Line 4 cites ` + "`missing_*.go`" + ` which matches nothing.
`,
	}
	probs := lintTree(t, files)
	want := []struct {
		line int
		sub  string
	}{
		{3, `documented Go file "stubs.go" does not exist`},
		{4, `documented Go file "missing_*.go" does not exist`},
	}
	for _, w := range want {
		found := false
		for _, p := range probs {
			if p.File == apiContractsPath && p.Line == w.line && strings.Contains(p.Msg, w.sub) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected problem at %s:%d containing %q, got %v", apiContractsPath, w.line, w.sub, probs)
		}
	}
}

func TestLint_APIContractsMissingSymbols(t *testing.T) {
	files := map[string]string{
		"gpui.go": `package gpui

type Style struct{}

type PlatformAtlas interface {
	Update() error
}
`,
		"render/render.go": "package render\n\ntype Renderer interface{}\n",
		"docs/api-contracts.md": `# Root API contracts

- Removed helper ` + "`extendPathHash(prefix, id)`" + `.
- Removed receiver method ` + "`(*Style).toTaffy()`" + `.
- Missing interface method ` + "`PlatformAtlas.MissingMethod`" + `.
- Missing type ` + "`DeletedType.Run`" + `.
- Missing render symbol ` + "`render.DeletedRenderer`" + `.
- Stale teardown call ` + "`cx.drop()`" + `.
`,
	}
	probs := lintTree(t, files)
	want := []struct {
		line int
		sub  string
	}{
		{3, "extendPathHash"},
		{4, "(*Style).toTaffy()"},
		{5, "PlatformAtlas.MissingMethod"},
		{6, "DeletedType.Run"},
		{7, "render.DeletedRenderer"},
		{8, "cx.drop"},
	}
	for _, w := range want {
		found := false
		for _, p := range probs {
			if p.File == apiContractsPath && p.Line == w.line && strings.Contains(p.Msg, w.sub) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected problem at %s:%d containing %q, got %v", apiContractsPath, w.line, w.sub, probs)
		}
	}
}
