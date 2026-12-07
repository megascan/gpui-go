//go:build !release && !quiet

package gpui

import (
	"embed"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"sync"
)

//go:embed styled.go styled_gen.go
var styledReflectionSources embed.FS

var (
	styledMethodDocsOnce  sync.Once
	styledMethodDocsCache map[string]string
)

func styledMethodDocs() map[string]string {
	styledMethodDocsOnce.Do(func() {
		docs := make(map[string]string)
		fset := token.NewFileSet()
		for _, name := range []string{"styled.go", "styled_gen.go"} {
			src, err := styledReflectionSources.ReadFile(name)
			if err != nil {
				panic(err)
			}
			file, err := parser.ParseFile(fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
			if err != nil {
				panic(err)
			}
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Recv == nil || fn.Doc == nil || !isStyledReceiver(fn.Recv) {
					continue
				}
				docs[fn.Name.Name] = strings.TrimSpace(fn.Doc.Text())
			}
		}
		styledMethodDocsCache = docs
	})
	return styledMethodDocsCache
}

func isStyledReceiver(recv *ast.FieldList) bool {
	if len(recv.List) != 1 {
		return false
	}
	expr := recv.List[0].Type
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	if index, ok := expr.(*ast.IndexExpr); ok {
		expr = index.X
	}
	ident, ok := expr.(*ast.Ident)
	return ok && ident.Name == "Styled"
}
