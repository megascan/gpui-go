package matrix

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

const apiContractsPath = "docs/api-contracts.md"

type rootSymbolTable struct {
	idx         *Index
	memberNames map[string]bool
	embeds      map[string][]string
	aliases     map[string]aliasTarget
}

type aliasTarget struct {
	pkg  string
	name string
}

func newRootSymbolTable(root string) *rootSymbolTable {
	idx := NewIndex(root)
	tbl := &rootSymbolTable{
		idx:         idx,
		memberNames: map[string]bool{},
		embeds:      map[string][]string{},
		aliases:     map[string]aliasTarget{},
	}
	d := idx.dir(".")
	for k := range d.all.members {
		if i := strings.Index(k, "."); i >= 0 {
			tbl.memberNames[k[i+1:]] = true
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return tbl
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(root, name), nil, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		collectRootRelations(f, tbl)
	}
	return tbl
}

func collectRootRelations(f *ast.File, tbl *rootSymbolTable) {
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gd.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			if ts.Assign.IsValid() {
				if pkg, name, ok := selectorTarget(ts.Type); ok {
					tbl.aliases[ts.Name.Name] = aliasTarget{pkg: pkg, name: name}
				} else if bn := baseName(ts.Type); bn != "" {
					tbl.embeds[ts.Name.Name] = append(tbl.embeds[ts.Name.Name], bn)
				}
				continue
			}
			switch st := ts.Type.(type) {
			case *ast.StructType:
				for _, fld := range st.Fields.List {
					if len(fld.Names) == 0 {
						if bn := baseName(fld.Type); bn != "" {
							tbl.embeds[ts.Name.Name] = append(tbl.embeds[ts.Name.Name], bn)
						}
					}
				}
			case *ast.InterfaceType:
				for _, fld := range st.Methods.List {
					if len(fld.Names) == 0 {
						if bn := baseName(fld.Type); bn != "" {
							tbl.embeds[ts.Name.Name] = append(tbl.embeds[ts.Name.Name], bn)
						}
					}
				}
			}
		}
	}
}

func selectorTarget(e ast.Expr) (string, string, bool) {
	switch t := e.(type) {
	case *ast.StarExpr:
		return selectorTarget(t.X)
	case *ast.IndexExpr:
		return selectorTarget(t.X)
	case *ast.IndexListExpr:
		return selectorTarget(t.X)
	case *ast.SelectorExpr:
		if id, ok := t.X.(*ast.Ident); ok {
			return id.Name, t.Sel.Name, true
		}
	}
	return "", "", false
}

func (t *rootSymbolTable) hasDecl(name string) bool {
	return t.idx.HasSymbol(".", name, true)
}

func (t *rootSymbolTable) hasMember(recv, member string) bool {
	seen := map[string]bool{}
	return t.hasMemberRec(recv, member, seen)
}

func (t *rootSymbolTable) hasMemberRec(recv, member string, seen map[string]bool) bool {
	if seen[recv] {
		return false
	}
	seen[recv] = true
	if t.idx.HasSymbol(".", recv+"."+member, true) {
		return true
	}
	if alias, ok := t.aliases[recv]; ok {
		if t.idx.HasSymbol(alias.pkg, alias.name+"."+member, false) {
			return true
		}
	}
	for _, emb := range t.embeds[recv] {
		if t.hasMemberRec(emb, member, seen) {
			return true
		}
	}
	return false
}

func (t *rootSymbolTable) hasAnyMemberName(name string) bool {
	return t.memberNames[name]
}

var nonRootKnownIdents = map[string]bool{
	"AllocID":                    true,
	"CVImageBufferRef":           true,
	"CVPixelBufferRef":           true,
	"Default":                    true,
	"Destroy":                    true,
	"DeviceLost":                 true,
	"End":                        true,
	"FnOnce":                     true,
	"LeakDetector":               true,
	"None":                       true,
	"Option":                     true,
	"Recover":                    true,
	"Result":                     true,
	"Run":                        true,
	"Abort":                      true,
	"SetSubpixelLayout":          true,
	"Some":                       true,
	"SpriteAtlas":                true,
	"SupportsDualSourceBlending": true,
	"Tab":                        true,
	"UpdateDrawableSize":         true,
	"UpdateTransparency":         true,
	"Uuid":                       true,
}

func lintAPIContracts(root string) ([]Problem, error) {
	path := filepath.Join(root, filepath.FromSlash(apiContractsPath))
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	tbl := newRootSymbolTable(root)
	return checkAPIContractsContent(root, tbl, string(data)), nil
}

func checkAPIContractsContent(root string, tbl *rootSymbolTable, content string) []Problem {
	var probs []Problem
	lines := strings.Split(content, "\n")
	inFence := false
	upstreamCol := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		lineNo := i + 1
		if strings.HasPrefix(trimmed, "|") {
			cols := splitTableCells(trimmed)
			if isTableSeparator(cols) {
				continue
			}
			if idx := findUpstreamColumn(cols); idx >= 0 {
				upstreamCol = idx
				continue
			}
			for colIdx, cell := range cols {
				if colIdx == upstreamCol {
					continue
				}
				probs = append(probs, checkContractLine(root, tbl, lineNo, cell)...)
			}
			continue
		}
		upstreamCol = -1
		probs = append(probs, checkContractLine(root, tbl, lineNo, line)...)
	}
	return probs
}

func checkContractLine(root string, tbl *rootSymbolTable, lineNo int, line string) []Problem {
	var probs []Problem
	checkedFiles := map[string]bool{}
	for _, span := range extractBacktickSpans(line) {
		if span.upstreamContext {
			continue
		}
		if strings.HasSuffix(span.text, ".go") {
			checkedFiles[span.text] = true
		}
		if p, ok := checkContractSpan(root, tbl, lineNo, span.text); ok {
			probs = append(probs, p)
		}
	}
	for _, fileRef := range extractPlainGoFileRefs(line) {
		if checkedFiles[fileRef] {
			continue
		}
		if p, ok := checkGoFileRef(root, lineNo, fileRef); ok {
			probs = append(probs, p)
		}
	}
	return probs
}

type backtickSpan struct {
	text            string
	upstreamContext bool
}

func extractBacktickSpans(line string) []backtickSpan {
	var spans []backtickSpan
	offset := 0
	for offset < len(line) {
		relStart := strings.IndexByte(line[offset:], '`')
		if relStart < 0 {
			break
		}
		start := offset + relStart
		relEnd := strings.IndexByte(line[start+1:], '`')
		if relEnd < 0 {
			break
		}
		end := start + 1 + relEnd
		prefix := strings.ToLower(strings.TrimSpace(line[max(0, start-24):start]))
		isUpstream := strings.HasSuffix(prefix, "upstream") || strings.HasSuffix(prefix, "upstream's")
		spans = append(spans, backtickSpan{
			text:            line[start+1 : end],
			upstreamContext: isUpstream,
		})
		offset = end + 1
	}
	return spans
}

func extractPlainGoFileRefs(line string) []string {
	var out []string
	var buf strings.Builder
	inBacktick := false
	for i := 0; i < len(line); i++ {
		if line[i] == '`' {
			inBacktick = !inBacktick
			buf.WriteByte(' ')
			continue
		}
		if !inBacktick {
			buf.WriteByte(line[i])
		}
	}
	for _, tok := range strings.Fields(buf.String()) {
		tok = strings.Trim(tok, "()[]{},.;:'\"")
		if strings.HasSuffix(tok, ".go") && len(tok) > 3 {
			out = append(out, tok)
		}
	}
	return out
}

func splitTableCells(line string) []string {
	s := strings.TrimPrefix(line, "|")
	s = strings.TrimSuffix(s, "|")
	parts := strings.Split(s, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func isTableSeparator(cols []string) bool {
	if len(cols) == 0 {
		return false
	}
	for _, c := range cols {
		trimmed := strings.Trim(c, "-: ")
		if trimmed != "" {
			return false
		}
	}
	return true
}

func findUpstreamColumn(cols []string) int {
	for i, c := range cols {
		if strings.EqualFold(c, "Upstream") {
			return i
		}
	}
	return -1
}

func checkContractSpan(root string, tbl *rootSymbolTable, lineNo int, raw string) (Problem, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || s == ".go" {
		return Problem{}, false
	}
	if strings.HasSuffix(s, ".go") && !strings.ContainsAny(s, " \t()[]{}") {
		return checkGoFileRef(root, lineNo, s)
	}
	if strings.Contains(s, "*") && !strings.HasPrefix(s, "*") && !strings.HasPrefix(s, "(*") {
		return Problem{}, false
	}
	recv, member, kind := parseExportedRootSymbol(s)
	switch kind {
	case symKindNone:
		return Problem{}, false
	case symKindMember:
		if !tbl.hasDecl(recv) {
			return Problem{
				File: apiContractsPath,
				Line: lineNo,
				Msg:  fmt.Sprintf("referenced root symbol %q: type %q not found in package gpui", s, recv),
			}, true
		}
		if !tbl.hasMember(recv, member) {
			return Problem{
				File: apiContractsPath,
				Line: lineNo,
				Msg:  fmt.Sprintf("referenced root symbol %q: member %q not found on %q in package gpui", s, member, recv),
			}, true
		}
		return Problem{}, false
	case symKindDeclOnly:
		if nonRootKnownIdents[recv] {
			return Problem{}, false
		}
		if !tbl.hasDecl(recv) && !tbl.hasAnyMemberName(recv) {
			return Problem{
				File: apiContractsPath,
				Line: lineNo,
				Msg:  fmt.Sprintf("referenced root symbol %q not found in package gpui", s),
			}, true
		}
		return Problem{}, false
	}
	return Problem{}, false
}

func checkGoFileRef(root string, lineNo int, ref string) (Problem, bool) {
	if strings.HasPrefix(ref, "runtime/") {
		return Problem{}, false
	}
	pattern := filepath.Join(root, filepath.FromSlash(ref))
	if strings.ContainsAny(ref, "*?[") {
		matches, err := filepath.Glob(pattern)
		if err != nil || len(matches) == 0 {
			return Problem{
				File: apiContractsPath,
				Line: lineNo,
				Msg:  fmt.Sprintf("referenced Go file pattern %q matches no files", ref),
			}, true
		}
		return Problem{}, false
	}
	if _, err := os.Stat(pattern); err != nil {
		return Problem{
			File: apiContractsPath,
			Line: lineNo,
			Msg:  fmt.Sprintf("referenced Go file %q does not exist", ref),
		}, true
	}
	return Problem{}, false
}

type symKind uint8

const (
	symKindNone symKind = iota
	symKindDeclOnly
	symKindMember
)

func parseExportedRootSymbol(s string) (string, string, symKind) {
	if strings.HasPrefix(s, "//") || strings.HasPrefix(s, "#[") || strings.HasPrefix(s, "&") || strings.HasPrefix(s, "-") {
		return "", "", symKindNone
	}
	if strings.Contains(s, "::") || strings.ContainsAny(s, "<>!\"'\\/") {
		return "", "", symKindNone
	}
	if strings.Contains(s, " ") && !strings.ContainsAny(s, "([") {
		return "", "", symKindNone
	}
	if strings.HasPrefix(s, "(") {
		end := strings.IndexByte(s, ')')
		if end <= 1 || end+1 >= len(s) || s[end+1] != '.' {
			return "", "", symKindNone
		}
		recv := stripTypeArgs(strings.TrimPrefix(strings.TrimSpace(s[1:end]), "*"))
		if !isExportedIdent(recv) {
			return "", "", symKindNone
		}
		rest := s[end+2:]
		member := leadingIdent(rest)
		if isExportedIdent(member) {
			return recv, member, symKindMember
		}
		return recv, "", symKindDeclOnly
	}
	trimmed := strings.TrimPrefix(s, "*")
	if dot := findTopLevelDot(trimmed); dot > 0 {
		left := stripTypeArgs(trimmed[:dot])
		if !isExportedIdent(left) {
			return "", "", symKindNone
		}
		right := leadingIdent(trimmed[dot+1:])
		if isExportedIdent(right) {
			return left, right, symKindMember
		}
		return left, "", symKindDeclOnly
	}
	ident := leadingIdent(trimmed)
	if !isExportedIdent(ident) || len(ident) <= 2 || isAllUpper(ident) {
		return "", "", symKindNone
	}
	after := trimmed[len(ident):]
	if after != "" && !strings.HasPrefix(after, "[") && !strings.HasPrefix(after, "(") && !strings.HasPrefix(after, "{") {
		return "", "", symKindNone
	}
	return ident, "", symKindDeclOnly
}

func findTopLevelDot(s string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '[', '(', '{':
			depth++
		case ']', ')', '}':
			if depth > 0 {
				depth--
			}
		case '.':
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func stripTypeArgs(s string) string {
	if i := strings.IndexByte(s, '['); i >= 0 {
		return s[:i]
	}
	return s
}

func leadingIdent(s string) string {
	for i, r := range s {
		if i == 0 {
			if !unicode.IsLetter(r) && r != '_' {
				return ""
			}
		} else if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return s[:i]
		}
	}
	return s
}

func isExportedIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !unicode.IsUpper(r) {
				return false
			}
		} else if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
	}
	return true
}

func isAllUpper(s string) bool {
	hasLetter := false
	for _, r := range s {
		if unicode.IsLower(r) {
			return false
		}
		if unicode.IsUpper(r) {
			hasLetter = true
		}
	}
	return hasLetter
}
