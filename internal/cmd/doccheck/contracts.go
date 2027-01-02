package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
)

var historicalContractAllowlist = map[string]bool{
	"A11y":          true,
	"Deref":         true,
	"DerefMut":      true,
	"FluentBuilder": true,
}

var stdlibPackages = map[string]bool{
	"iter":     true,
	"jsontext": true,
	"mytext":   true,
	"reflect":  true,
	"runtime":  true,
	"testing":  true,
	"time":     true,
	"unsafe":   true,
}

var receiverVarNames = map[string]bool{
	"a": true, "app": true, "b": true, "cx": true, "d": true,
	"div": true, "e": true, "f": true, "g": true, "h": true,
	"p": true, "rx": true, "s": true, "self": true, "style": true,
	"t": true, "task": true, "tc": true, "v": true, "w": true,
	"window": true,
}

var testingTMethods = map[string]bool{
	"Cleanup": true, "Error": true, "Errorf": true, "Fail": true,
	"FailNow": true, "Fatal": true, "Fatalf": true, "Helper": true,
	"Log": true, "Logf": true, "Name": true, "Parallel": true,
	"Run": true, "Skip": true, "Skipf": true,
}

var goBuiltinsAndKeywords = map[string]bool{
	"any": true, "bool": true, "byte": true, "comparable": true,
	"const": true, "defer": true, "error": true, "false": true,
	"float32": true, "float64": true, "func": true, "go": true,
	"init": true, "int": true, "int16": true, "int32": true,
	"int64": true, "int8": true, "interface": true, "len": true,
	"main": true, "make": true, "map": true, "new": true,
	"nil": true, "package": true, "range": true, "return": true,
	"rune": true, "string": true, "struct": true, "true": true,
	"type": true, "uint": true, "uint16": true, "uint32": true,
	"uint64": true, "uint8": true, "uintptr": true, "var": true,
}

var (
	backtickSpanRe = regexp.MustCompile("`([^`]+)`")
	recvMethodRe   = regexp.MustCompile(`^\(\*?([A-Za-z_][A-Za-z0-9_]*)(?:\[[^\]]*\])?\)\.([A-Za-z_][A-Za-z0-9_]*)(?:\[[^\]]*\])?(?:\([^)]*\))?`)
	qualMemberRe   = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)(?:\[[^\]]*\])?\.([A-Za-z_][A-Za-z0-9_]*)(?:\[[^\]]*\])?(?:\([^)]*\))?`)
	plainExportRe  = regexp.MustCompile(`^\*?([A-Z][A-Za-z0-9_]*)(?:\[[^\]]*\])?(?:\([^)]*\))?$`)
	plainUnexpRe   = regexp.MustCompile(`^([a-z][a-zA-Z0-9]*[A-Z][a-zA-Z0-9]*)(?:\[[^\]]*\])?(?:\([^)]*\))?$`)
	allCapsEnvRe   = regexp.MustCompile(`^[A-Z][A-Z0-9_]+$`)
)

type repoSymbols struct {
	all      map[string]bool
	packages map[string]bool
	byPkg    map[string]map[string]bool
	byType   map[string]map[string]bool
}

func newRepoSymbols() *repoSymbols {
	return &repoSymbols{
		all:      make(map[string]bool),
		packages: make(map[string]bool),
		byPkg:    make(map[string]map[string]bool),
		byType:   make(map[string]map[string]bool),
	}
}

func (s *repoSymbols) add(pkg, name string) {
	if name == "" || name == "_" {
		return
	}
	s.all[name] = true
	if pkg != "" {
		s.packages[pkg] = true
		if s.byPkg[pkg] == nil {
			s.byPkg[pkg] = make(map[string]bool)
		}
		s.byPkg[pkg][name] = true
	}
}

func (s *repoSymbols) addMember(typeName, member string) {
	if typeName == "" || member == "" || member == "_" {
		return
	}
	s.all[member] = true
	if s.byType[typeName] == nil {
		s.byType[typeName] = make(map[string]bool)
	}
	s.byType[typeName][member] = true
}

func checkContracts(root string) ([]Diagnostic, error) {
	contractsRel := "docs/api-contracts.md"
	contractsPath := filepath.Join(root, "docs", "api-contracts.md")

	lines, _, err := readLines(contractsPath)
	if err != nil {
		return nil, err
	}

	syms, err := indexRepoSymbols(root)
	if err != nil {
		return nil, err
	}

	var diags []Diagnostic
	inFence := false
	fenceLen := 0

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if n := backtickPrefixLen(trimmed); n >= 3 {
			if !inFence {
				inFence = true
				fenceLen = n
			} else if n >= fenceLen {
				inFence = false
				fenceLen = 0
			}
			continue
		}
		if inFence {
			continue
		}

		lineNum := i + 1
		seenOnLine := make(map[string]bool)
		for _, m := range backtickSpanRe.FindAllStringSubmatch(line, -1) {
			span := strings.TrimSpace(m[1])
			missing := checkContractSpan(span, syms)
			for _, sym := range missing {
				if seenOnLine[sym] {
					continue
				}
				seenOnLine[sym] = true
				diags = append(diags, Diagnostic{
					File:    contractsRel,
					Line:    lineNum,
					Check:   "contracts",
					Message: fmt.Sprintf("symbol %q (from `%s`) not found in repository AST", sym, span),
					Hint:    fmt.Sprintf("update or remove %q in %s, or add it to historicalContractAllowlist if intentionally historical", sym, contractsRel),
				})
			}
		}
	}
	return diags, nil
}

func checkContractSpan(span string, syms *repoSymbols) []string {
	if shouldSkipSpan(span) {
		return nil
	}

	if m := recvMethodRe.FindStringSubmatch(span); m != nil {
		typeName, method := m[1], m[2]
		var missing []string
		if !hasSymbol(typeName, syms) {
			missing = append(missing, typeName)
		}
		if !hasSymbol(method, syms) {
			missing = append(missing, method)
		}
		return missing
	}

	if m := qualMemberRe.FindStringSubmatch(span); m != nil {
		qual, member := m[1], m[2]
		if isFileExtension(member) {
			return nil
		}
		if stdlibPackages[qual] {
			return nil
		}
		if receiverVarNames[qual] {
			if qual == "t" && testingTMethods[member] {
				return nil
			}
			if !hasSymbol(member, syms) {
				return []string{member}
			}
			return nil
		}
		var missing []string
		if !syms.packages[qual] && !hasSymbol(qual, syms) {
			missing = append(missing, qual)
		}
		if !hasSymbol(member, syms) {
			missing = append(missing, member)
		}
		return missing
	}

	if m := plainExportRe.FindStringSubmatch(span); m != nil {
		sym := m[1]
		if len(sym) <= 2 || allCapsEnvRe.MatchString(sym) {
			return nil
		}
		if strings.HasPrefix(span, "*") && strings.HasSuffix(sym, "Defaults") {
			return nil
		}
		if !hasSymbol(sym, syms) {
			return []string{sym}
		}
		return nil
	}

	if m := plainUnexpRe.FindStringSubmatch(span); m != nil {
		sym := m[1]
		if !hasSymbol(sym, syms) {
			return []string{sym}
		}
	}
	return nil
}

func hasSymbol(name string, syms *repoSymbols) bool {
	if name == "" || goBuiltinsAndKeywords[name] || historicalContractAllowlist[name] {
		return true
	}
	return syms.all[name]
}

func shouldSkipSpan(span string) bool {
	if span == "" {
		return true
	}
	if strings.HasPrefix(span, `"`) || strings.HasPrefix(span, "//") || strings.HasPrefix(span, "/*") || strings.HasPrefix(span, "-") {
		return true
	}
	if strings.Contains(span, "::") || strings.Contains(span, "#[") || strings.Contains(span, "&mut") || strings.Contains(span, "&self") || strings.Contains(span, "<") || strings.Contains(span, ">") || strings.Contains(span, "/") {
		return true
	}
	return false
}

func isFileExtension(ext string) bool {
	switch ext {
	case "go", "rs", "md", "tsv", "toml", "json", "yml", "yaml", "sh", "txt", "png", "svg":
		return true
	}
	return false
}

func indexRepoSymbols(root string) (*repoSymbols, error) {
	syms := newRepoSymbols()
	fset := token.NewFileSet()

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != root && (strings.HasPrefix(name, ".") || name == "_ref" || name == "_ext" || name == "node_modules" || name == "docs" || name == "skills") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return nil
		}
		pkg := f.Name.Name
		syms.packages[pkg] = true
		for _, decl := range f.Decls {
			switch dd := decl.(type) {
			case *ast.FuncDecl:
				if dd.Recv != nil && len(dd.Recv.List) > 0 {
					recvName := receiverBaseName(dd.Recv.List[0].Type)
					syms.addMember(recvName, dd.Name.Name)
				} else {
					syms.add(pkg, dd.Name.Name)
				}
			case *ast.GenDecl:
				for _, spec := range dd.Specs {
					switch sp := spec.(type) {
					case *ast.TypeSpec:
						typeName := sp.Name.Name
						syms.add(pkg, typeName)
						indexTypeMembers(syms, typeName, sp.Type)
					case *ast.ValueSpec:
						for _, id := range sp.Names {
							syms.add(pkg, id.Name)
						}
					}
				}
			}
		}
		return nil
	})
	return syms, err
}

func indexTypeMembers(syms *repoSymbols, typeName string, expr ast.Expr) {
	switch t := expr.(type) {
	case *ast.StructType:
		if t.Fields == nil {
			return
		}
		for _, field := range t.Fields.List {
			for _, id := range field.Names {
				syms.addMember(typeName, id.Name)
			}
		}
	case *ast.InterfaceType:
		if t.Methods == nil {
			return
		}
		for _, field := range t.Methods.List {
			for _, id := range field.Names {
				syms.addMember(typeName, id.Name)
			}
		}
	}
}

func receiverBaseName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.StarExpr:
		return receiverBaseName(t.X)
	case *ast.IndexExpr:
		return receiverBaseName(t.X)
	case *ast.IndexListExpr:
		return receiverBaseName(t.X)
	case *ast.Ident:
		return t.Name
	}
	return ""
}
