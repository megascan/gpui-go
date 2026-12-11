package matrix

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const puregoImportPath = "github.com/ebitengine/purego"

var dlopenGlobalAllowlist = map[string]string{}

func importsPurego(file *ast.File) bool {
	for _, imp := range file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err == nil && path == puregoImportPath {
			return true
		}
	}
	return false
}

func scanDlopenGlobalViolations(fset *token.FileSet, relPath string, file *ast.File, allowlist map[string]string) (int, []string) {
	aliases := map[string]bool{}
	dotImport := false
	for _, imp := range file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil || path != puregoImportPath {
			continue
		}
		if imp.Name == nil {
			aliases["purego"] = true
			continue
		}
		switch imp.Name.Name {
		case ".":
			dotImport = true
		case "_":
		default:
			aliases[imp.Name.Name] = true
		}
	}
	if len(aliases) == 0 && !dotImport {
		return 0, nil
	}

	isPuregoIdent := func(expr ast.Expr, name string) bool {
		switch e := expr.(type) {
		case *ast.SelectorExpr:
			id, ok := e.X.(*ast.Ident)
			return ok && aliases[id.Name] && e.Sel.Name == name
		case *ast.Ident:
			return dotImport && e.Name == name
		default:
			return false
		}
	}

	globalValues := map[string]ast.Expr{}
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || (gd.Tok != token.CONST && gd.Tok != token.VAR) {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range vs.Names {
				if i < len(vs.Values) {
					globalValues[name.Name] = vs.Values[i]
				}
			}
		}
	}

	var exprUsesRTLDGlobal func(expr ast.Expr, seen map[string]bool) bool
	exprUsesRTLDGlobal = func(expr ast.Expr, seen map[string]bool) bool {
		found := false
		ast.Inspect(expr, func(n ast.Node) bool {
			if found || n == nil {
				return false
			}
			if e, ok := n.(ast.Expr); ok && isPuregoIdent(e, "RTLD_GLOBAL") {
				found = true
				return false
			}
			if id, ok := n.(*ast.Ident); ok && !seen[id.Name] {
				if v, exists := globalValues[id.Name]; exists {
					seen[id.Name] = true
					if exprUsesRTLDGlobal(v, seen) {
						found = true
						return false
					}
				}
			}
			return true
		})
		return found
	}

	calls := 0
	var violations []string
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || !isPuregoIdent(call.Fun, "Dlopen") || len(call.Args) < 2 {
			return true
		}
		calls++
		if !exprUsesRTLDGlobal(call.Args[1], map[string]bool{}) {
			return true
		}
		if reason, ok := allowlist[relPath]; ok && strings.TrimSpace(reason) != "" {
			return true
		}
		pos := fset.Position(call.Pos())
		violations = append(violations, fmt.Sprintf("%s:%d: purego.Dlopen must use purego.RTLD_LOCAL instead of purego.RTLD_GLOBAL", relPath, pos.Line))
		return true
	})
	return calls, violations
}

func repoRootForDlopenGuard(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not locate repository root containing go.mod")
		}
		dir = parent
	}
}

func TestLint_DlopenUsesRTLDLocal(t *testing.T) {
	root := repoRootForDlopenGuard(t)
	fset := token.NewFileSet()
	totalCalls := 0
	var violations []string

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != root && (strings.HasPrefix(name, ".") || name == "_ref" || name == "_ext" || name == "node_modules" || name == "vendor") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		importsFile, parseErr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if parseErr != nil {
			return fmt.Errorf("parse imports %s: %w", path, parseErr)
		}
		if !importsPurego(importsFile) {
			return nil
		}
		file, parseErr := parser.ParseFile(fset, path, nil, 0)
		if parseErr != nil {
			return fmt.Errorf("parse %s: %w", path, parseErr)
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		calls, fileViolations := scanDlopenGlobalViolations(fset, filepath.ToSlash(rel), file, dlopenGlobalAllowlist)
		totalCalls += calls
		violations = append(violations, fileViolations...)
		return nil
	})
	if err != nil {
		t.Fatalf("walk repository: %v", err)
	}
	if totalCalls == 0 {
		t.Fatal("expected to scan at least one purego.Dlopen call across repository")
	}
	for _, v := range violations {
		t.Error(v)
	}
}

func TestLint_DlopenGuardRejectsRTLDGlobal(t *testing.T) {
	tests := []struct {
		name      string
		relPath   string
		src       string
		allowlist map[string]string
		wantCount int
	}{
		{
			name:    "rejects RTLD_NOW|RTLD_GLOBAL",
			relPath: "internal/example/lib.go",
			src: `package example
import "github.com/ebitengine/purego"
func load(path string) (uintptr, error) {
	return purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
}
`,
			wantCount: 1,
		},
		{
			name:    "rejects RTLD_LAZY|RTLD_GLOBAL",
			relPath: "internal/example/lazy.go",
			src: `package example
import "github.com/ebitengine/purego"
func load(path string) (uintptr, error) {
	return purego.Dlopen(path, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
}
`,
			wantCount: 1,
		},
		{
			name:    "rejects aliased purego import with RTLD_GLOBAL",
			relPath: "internal/example/alias.go",
			src: `package example
import pg "github.com/ebitengine/purego"
func load(path string) (uintptr, error) {
	return pg.Dlopen(path, pg.RTLD_NOW|pg.RTLD_GLOBAL)
}
`,
			wantCount: 1,
		},
		{
			name:    "rejects const indirection to RTLD_GLOBAL",
			relPath: "internal/example/const.go",
			src: `package example
import "github.com/ebitengine/purego"
const dlopenFlags = purego.RTLD_NOW | purego.RTLD_GLOBAL
func load(path string) (uintptr, error) {
	return purego.Dlopen(path, dlopenFlags)
}
`,
			wantCount: 1,
		},
		{
			name:    "accepts RTLD_NOW|RTLD_LOCAL",
			relPath: "internal/example/local.go",
			src: `package example
import "github.com/ebitengine/purego"
func load(path string) (uintptr, error) {
	return purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
}
`,
			wantCount: 0,
		},
		{
			name:    "accepts RTLD_LAZY|RTLD_LOCAL",
			relPath: "internal/example/local_lazy.go",
			src: `package example
import "github.com/ebitengine/purego"
func load(path string) (uintptr, error) {
	return purego.Dlopen(path, purego.RTLD_LAZY|purego.RTLD_LOCAL)
}
`,
			wantCount: 0,
		},
		{
			name:    "accepts allowlisted RTLD_GLOBAL",
			relPath: "internal/example/allowed.go",
			src: `package example
import "github.com/ebitengine/purego"
func load(path string) (uintptr, error) {
	return purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
}
`,
			allowlist: map[string]string{
				"internal/example/allowed.go": "documented exception for plugin symbol resolution",
			},
			wantCount: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, tc.relPath, tc.src, 0)
			if err != nil {
				t.Fatalf("parse fixture: %v", err)
			}
			_, got := scanDlopenGlobalViolations(fset, tc.relPath, file, tc.allowlist)
			if len(got) != tc.wantCount {
				t.Fatalf("violations = %v (count %d), want count %d", got, len(got), tc.wantCount)
			}
		})
	}
}
