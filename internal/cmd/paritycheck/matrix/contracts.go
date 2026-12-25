package matrix

import (
	"fmt"
	"go/ast"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const apiContractsPath = "docs/api-contracts.md"

type typeAliasTarget struct {
	pkg  string
	name string
}

type pkgSymbols struct {
	decls      map[string]bool
	types      map[string]bool
	members    map[string]map[string]bool
	allMembers map[string]bool
	embeds     map[string][]string
	aliases    map[string]typeAliasTarget
}

func newPkgSymbols() *pkgSymbols {
	return &pkgSymbols{
		decls:      map[string]bool{},
		types:      map[string]bool{},
		members:    map[string]map[string]bool{},
		allMembers: map[string]bool{},
		embeds:     map[string][]string{},
		aliases:    map[string]typeAliasTarget{},
	}
}

func (p *pkgSymbols) addMember(typ, name string) {
	if typ == "" || name == "" {
		return
	}
	if p.members[typ] == nil {
		p.members[typ] = map[string]bool{}
	}
	p.members[typ][name] = true
	p.allMembers[name] = true
}

func (p *pkgSymbols) collectFile(f *ast.File) {
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil || len(d.Recv.List) == 0 {
				p.decls[d.Name.Name] = true
				continue
			}
			p.addMember(baseName(d.Recv.List[0].Type), d.Name.Name)
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch sp := spec.(type) {
				case *ast.TypeSpec:
					name := sp.Name.Name
					p.decls[name] = true
					p.types[name] = true
					if sp.Assign.IsValid() {
						if pkg, target := aliasTarget(sp.Type); target != "" {
							p.aliases[name] = typeAliasTarget{pkg: pkg, name: target}
						}
					}
					switch t := sp.Type.(type) {
					case *ast.InterfaceType:
						if t.Methods == nil {
							continue
						}
						for _, m := range t.Methods.List {
							if len(m.Names) == 0 {
								if emb := baseName(m.Type); emb != "" {
									p.embeds[name] = append(p.embeds[name], emb)
								}
								continue
							}
							for _, n := range m.Names {
								p.addMember(name, n.Name)
							}
						}
					case *ast.StructType:
						if t.Fields == nil {
							continue
						}
						for _, fld := range t.Fields.List {
							if len(fld.Names) == 0 {
								if emb := baseName(fld.Type); emb != "" {
									p.embeds[name] = append(p.embeds[name], emb)
									p.addMember(name, emb)
								}
								continue
							}
							for _, n := range fld.Names {
								p.addMember(name, n.Name)
							}
						}
					}
				case *ast.ValueSpec:
					for _, n := range sp.Names {
						p.decls[n.Name] = true
					}
				}
			}
		}
	}
}

func aliasTarget(e ast.Expr) (string, string) {
	switch t := e.(type) {
	case *ast.StarExpr:
		return aliasTarget(t.X)
	case *ast.IndexExpr:
		return aliasTarget(t.X)
	case *ast.IndexListExpr:
		return aliasTarget(t.X)
	case *ast.SelectorExpr:
		if id, ok := t.X.(*ast.Ident); ok {
			return id.Name, t.Sel.Name
		}
	case *ast.Ident:
		return "", t.Name
	}
	return "", ""
}

func (p *pkgSymbols) hasMember(typ, member string, pkgs map[string]*pkgSymbols) bool {
	return p.hasMemberVisited(typ, member, pkgs, map[string]bool{})
}

func (p *pkgSymbols) hasMemberVisited(typ, member string, pkgs map[string]*pkgSymbols, visited map[string]bool) bool {
	if visited[typ] {
		return false
	}
	visited[typ] = true
	if p.members[typ][member] {
		return true
	}
	if alias, ok := p.aliases[typ]; ok {
		if alias.pkg == "" {
			if p.hasMemberVisited(alias.name, member, pkgs, visited) {
				return true
			}
		} else if other := pkgs[alias.pkg]; other != nil {
			if other.hasMember(alias.name, member, pkgs) {
				return true
			}
		}
	}
	for _, emb := range p.embeds[typ] {
		if p.hasMemberVisited(emb, member, pkgs, visited) {
			return true
		}
	}
	return false
}

func (p *pkgSymbols) hasAny(name string) bool {
	return p.decls[name] || p.allMembers[name]
}

var (
	goFileRefRe  = regexp.MustCompile(`(?:^|[\s(\x60,;:])([A-Za-z0-9_.*-]+(?:/[A-Za-z0-9_.*-]+)*\.go)(?:$|[\s)\x60,;:.])`)
	backtickRe   = regexp.MustCompile("`([^`\n]+)`")
	identRe      = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	recvMethodRe = regexp.MustCompile(`^\(\*?([A-Za-z_][A-Za-z0-9_]*)(?:\[[^\]]*\])?\)\.([A-Za-z_][A-Za-z0-9_]*)`)
	qualSymRe    = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)(?:\[[^\]]*\])?\.([A-Za-z_][A-Za-z0-9_]*)`)
)

var goBuiltinsAndKeywords = map[string]bool{
	"any": true, "bool": true, "byte": true, "comparable": true,
	"complex64": true, "complex128": true, "error": true,
	"float32": true, "float64": true, "int": true, "int8": true,
	"int16": true, "int32": true, "int64": true, "rune": true,
	"string": true, "uint": true, "uint8": true, "uint16": true,
	"uint32": true, "uint64": true, "uintptr": true,
	"true": true, "false": true, "iota": true, "nil": true,
	"append": true, "cap": true, "clear": true, "close": true,
	"complex": true, "copy": true, "delete": true, "imag": true,
	"len": true, "make": true, "max": true, "min": true,
	"new": true, "panic": true, "print": true, "println": true,
	"real": true, "recover": true,
	"break": true, "case": true, "chan": true, "const": true,
	"continue": true, "default": true, "defer": true, "else": true,
	"fallthrough": true, "for": true, "func": true, "go": true,
	"goto": true, "if": true, "import": true, "interface": true,
	"map": true, "package": true, "range": true, "return": true,
	"select": true, "struct": true, "switch": true, "type": true,
	"var": true, "init": true,
}

var externalPkgPrefixes = map[string]bool{
	"fmt": true, "iter": true, "jsontext": true, "os": true,
	"reflect": true, "runtime": true, "strings": true, "sync": true,
	"testing": true, "time": true, "unsafe": true, "weak": true,
}

var localReceiverVars = map[string]bool{
	"a": true, "app": true, "b": true, "c": true, "cx": true,
	"d": true, "e": true, "entity": true, "f": true, "g": true,
	"h": true, "id": true, "l": true, "m": true, "mytext": true,
	"p": true, "rx": true, "s": true, "self": true, "sub": true,
	"t": true, "task": true, "tc": true, "this": true, "tx": true,
	"v": true, "w": true, "window": true,
}

var rustOrNonGoBareWords = map[string]bool{
	"Default": true, "Deref": true, "DerefMut": true, "Drop": true,
	"Err": true, "Evt": true, "None": true, "Of": true, "PP": true,
	"RL": true, "Result": true, "Self": true, "Uuid": true,
	"a11y": true, "cfg": true, "detach": true, "gpui": true,
	"render": true, "scheduler": true, "stylegen": true,
	"refinegen": true, "strict": true,
	"u8": true, "u16": true, "u32": true, "u64": true, "usize": true,
	"i32": true, "f32": true, "str": true, "mut": true, "dyn": true,
}

var coreCompanionDirs = []string{"scheduler", "gpuiutil", "a11y", "internal/etagere"}

func lintAPIContractsAST(root string, byDir map[string][]*goFile) ([]Problem, error) {
	docAbs := filepath.Join(root, filepath.FromSlash(apiContractsPath))
	raw, err := os.ReadFile(docAbs)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	pkgs := map[string]*pkgSymbols{}
	for dir, files := range byDir {
		ps := newPkgSymbols()
		for _, f := range files {
			ps.collectFile(f.ast)
		}
		pkgs[dir] = ps
	}
	gpuiPkg := pkgs["."]
	if gpuiPkg == nil {
		gpuiPkg = newPkgSymbols()
	}
	renderPkg := pkgs["render"]
	if renderPkg == nil {
		renderPkg = newPkgSymbols()
	}

	var probs []Problem
	lines := strings.Split(string(raw), "\n")
	inFence := false
	upstreamCol := -1
	for i, line := range lines {
		lineNum := i + 1
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}

		for _, m := range goFileRefRe.FindAllStringSubmatch(line, -1) {
			ref := m[1]
			if strings.HasPrefix(ref, "runtime/") {
				continue
			}
			if !goFileExists(root, ref) {
				probs = append(probs, Problem{
					File: apiContractsPath,
					Line: lineNum,
					Msg:  fmt.Sprintf("documented Go file %q does not exist", ref),
				})
			}
		}

		if strings.HasPrefix(trimmed, "|") {
			cells := cellsOf(trimmed)
			if isSeparator(cells) {
				continue
			}
			if idx := indexOf(cells, "Upstream"); idx >= 0 {
				upstreamCol = idx
				continue
			}
			for colIdx, cell := range cells {
				if colIdx == upstreamCol {
					continue
				}
				probs = append(probs, verifyLineTokens(cell, lineNum, gpuiPkg, renderPkg, pkgs)...)
			}
			continue
		}
		upstreamCol = -1
		probs = append(probs, verifyLineTokens(line, lineNum, gpuiPkg, renderPkg, pkgs)...)
	}
	return probs, nil
}

func verifyLineTokens(text string, lineNum int, gpuiPkg, renderPkg *pkgSymbols, pkgs map[string]*pkgSymbols) []Problem {
	var probs []Problem
	for _, m := range backtickRe.FindAllStringSubmatch(text, -1) {
		token := strings.TrimSpace(m[1])
		if msg := verifyContractToken(token, gpuiPkg, renderPkg, pkgs); msg != "" {
			probs = append(probs, Problem{
				File: apiContractsPath,
				Line: lineNum,
				Msg:  msg,
			})
		}
	}
	return probs
}

func goFileExists(root, ref string) bool {
	full := filepath.Join(root, filepath.FromSlash(ref))
	if strings.ContainsAny(ref, "*?[") {
		matches, err := filepath.Glob(full)
		return err == nil && len(matches) > 0
	}
	info, err := os.Stat(full)
	return err == nil && !info.IsDir()
}

func isLowerSnakeCase(s string) bool {
	if !strings.Contains(s, "_") {
		return false
	}
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_') {
			return false
		}
	}
	return true
}

func isRustOrNonGoToken(tok string) bool {
	if tok == "" || tok == "*Defaults" {
		return true
	}
	for _, needle := range []string{
		"::", "&mut", "&self", "#[", "<", ">", "->", "'static",
		"impl ", "dyn ", "fn ", "||", "&&", "==", "!=", "//",
		`"`, "'", " -", " / ",
	} {
		if strings.Contains(tok, needle) {
			return true
		}
	}
	for _, prefix := range []string{
		"-", ".", "/", "go ", "defer ", "var ", "type ", "func(", "func ",
		"struct{", "struct {", "map[", "[]", "GPUI_", "D-",
	} {
		if strings.HasPrefix(tok, prefix) {
			return true
		}
	}
	for _, suffix := range []string{".go", ".rs", ".md", ".tsv", "*"} {
		if strings.HasSuffix(tok, suffix) {
			return true
		}
	}
	return false
}

func hasInCorePackages(name string, pkgs map[string]*pkgSymbols) bool {
	for _, dir := range coreCompanionDirs {
		if ps := pkgs[dir]; ps != nil && ps.hasAny(name) {
			return true
		}
	}
	return false
}

func hasMemberInCorePackages(typ, member string, pkgs map[string]*pkgSymbols) bool {
	for _, dir := range coreCompanionDirs {
		if ps := pkgs[dir]; ps != nil && ps.types[typ] && ps.hasMember(typ, member, pkgs) {
			return true
		}
	}
	return false
}

func verifyContractToken(tok string, gpuiPkg, renderPkg *pkgSymbols, pkgs map[string]*pkgSymbols) string {
	if isRustOrNonGoToken(tok) {
		return ""
	}
	if strings.HasPrefix(tok, "*") && !strings.HasPrefix(tok, "*(") {
		tok = strings.TrimPrefix(tok, "*")
	}
	if strings.HasPrefix(tok, "(") {
		m := recvMethodRe.FindStringSubmatch(tok)
		if m == nil {
			return ""
		}
		recv, method := m[1], m[2]
		if !gpuiPkg.hasMember(recv, method, pkgs) && !renderPkg.hasMember(recv, method, pkgs) {
			return fmt.Sprintf("documented symbol %q not found in package gpui or render", tok)
		}
		return ""
	}

	if strings.Contains(tok, " ") {
		head := tok
		if idx := strings.IndexAny(head, "({["); idx > 0 {
			head = strings.TrimSpace(head[:idx])
		} else {
			return ""
		}
		tok = head
	}

	if idx := strings.IndexAny(tok, "({"); idx > 0 {
		tok = tok[:idx]
	}

	if m := qualSymRe.FindStringSubmatch(tok); m != nil {
		left, right := m[1], m[2]
		if strings.Count(tok, ".") > 1 && left == "cx" {
			return ""
		}
		if externalPkgPrefixes[left] {
			return ""
		}
		if left == "gpui" {
			if !gpuiPkg.hasAny(right) {
				return fmt.Sprintf("documented symbol %q not found in package gpui", tok)
			}
			return ""
		}
		if pkg, ok := pkgs[left]; ok {
			if !pkg.hasAny(right) {
				return fmt.Sprintf("documented symbol %q not found in package %s", tok, left)
			}
			return ""
		}
		if gpuiPkg.types[left] {
			if !gpuiPkg.hasMember(left, right, pkgs) {
				return fmt.Sprintf("documented symbol %q not found on type %s in package gpui", tok, left)
			}
			return ""
		}
		if renderPkg.types[left] {
			if !renderPkg.hasMember(left, right, pkgs) {
				return fmt.Sprintf("documented symbol %q not found on type %s in package render", tok, left)
			}
			return ""
		}
		if hasMemberInCorePackages(left, right, pkgs) {
			return ""
		}
		if localReceiverVars[left] {
			if left == "cx" || left == "tc" || left == "window" {
				if !gpuiPkg.hasAny(right) {
					return fmt.Sprintf("documented method %q not found in package gpui", tok)
				}
			}
			return ""
		}
		if left[0] >= 'A' && left[0] <= 'Z' {
			return fmt.Sprintf("documented symbol %q: type %s not found in package gpui or render", tok, left)
		}
		return ""
	}

	base := tok
	if idx := strings.Index(base, "["); idx > 0 {
		base = base[:idx]
	}
	if !identRe.MatchString(base) {
		return ""
	}
	if len(base) <= 1 || isLowerSnakeCase(base) || goBuiltinsAndKeywords[base] || rustOrNonGoBareWords[base] {
		return ""
	}
	if gpuiPkg.hasAny(base) || renderPkg.hasAny(base) || hasInCorePackages(base, pkgs) {
		return ""
	}
	return fmt.Sprintf("documented symbol %q not found in package gpui or render", tok)
}
