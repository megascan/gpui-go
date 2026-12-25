package main

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type publicPackage struct {
	rel  string
	name string
}

func checkSkills(root string) ([]Diagnostic, error) {
	var diags []Diagnostic
	skillRel := "skills/gpui-go/SKILL.md"
	skillPath := filepath.Join(root, "skills", "gpui-go", "SKILL.md")

	skillLines, skillText, err := readLines(skillPath)
	if err != nil {
		return nil, err
	}

	skeletonDiags, err := checkSkillSkeleton(root, skillRel, skillLines)
	if err != nil {
		return nil, err
	}
	diags = append(diags, skeletonDiags...)

	corpus := skillText
	refsDir := filepath.Join(root, "skills", "gpui-go", "references")
	if entries, err := os.ReadDir(refsDir); err == nil {
		var refNames []string
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
				refNames = append(refNames, e.Name())
			}
		}
		sort.Strings(refNames)
		for _, name := range refNames {
			_, text, err := readLines(filepath.Join(refsDir, name))
			if err != nil {
				return nil, err
			}
			corpus += "\n" + text
		}
	}

	modPath := readModulePath(root)
	pkgs, err := discoverPublicPackages(root)
	if err != nil {
		return nil, err
	}
	for _, pkg := range pkgs {
		if !skillMentionsPackage(corpus, modPath, pkg) {
			label := pkg.rel
			if label == "." {
				label = pkg.name
			}
			diags = append(diags, Diagnostic{
				File:    skillRel,
				Line:    1,
				Check:   "skills",
				Message: fmt.Sprintf("public Go package %q (%s) is not mentioned in %s or skills/gpui-go/references/", label, pkg.name, skillRel),
				Hint:    fmt.Sprintf("document package %s in %s or a reference file under skills/gpui-go/references/", label, skillRel),
			})
		}
	}
	return diags, nil
}

func checkSkillSkeleton(root, skillRel string, skillLines []string) ([]Diagnostic, error) {
	helloPath := filepath.Join(root, "examples", "hello_world", "main.go")
	_, helloText, err := readLines(helloPath)
	if err != nil {
		return nil, err
	}

	sectionLine := -1
	for i, line := range skillLines {
		if strings.TrimSpace(line) == "## Canonical skeleton" {
			sectionLine = i
			break
		}
	}
	if sectionLine < 0 {
		return []Diagnostic{{
			File:    skillRel,
			Line:    1,
			Check:   "skills",
			Message: "missing '## Canonical skeleton' section",
			Hint:    "add a '## Canonical skeleton' section containing examples/hello_world/main.go verbatim",
		}}, nil
	}

	sectionEnd := len(skillLines)
	for i := sectionLine + 1; i < len(skillLines); i++ {
		if strings.HasPrefix(strings.TrimSpace(skillLines[i]), "## ") {
			sectionEnd = i
			break
		}
	}

	blocks := extractFencedBlocks(skillLines[sectionLine+1 : sectionEnd])
	for _, b := range blocks {
		if b.lang != "go" {
			continue
		}
		blockLine := sectionLine + 1 + b.line
		got := strings.TrimRight(b.content, "\n")
		want := strings.TrimRight(helloText, "\n")
		if got != want {
			diffLine, gotLine, wantLine := firstDiffLine(got, want)
			return []Diagnostic{{
				File:    skillRel,
				Line:    blockLine + diffLine,
				Check:   "skills",
				Message: fmt.Sprintf("canonical skeleton diverges from examples/hello_world/main.go (%s)", formatFirstDiff(diffLine, gotLine, wantLine)),
				Hint:    "update the Canonical skeleton code block in skills/gpui-go/SKILL.md to match examples/hello_world/main.go verbatim",
			}}, nil
		}
		return nil, nil
	}

	return []Diagnostic{{
		File:    skillRel,
		Line:    sectionLine + 1,
		Check:   "skills",
		Message: "missing fenced go block under '## Canonical skeleton'",
		Hint:    "add a fenced go code block matching examples/hello_world/main.go verbatim",
	}}, nil
}

func discoverPublicPackages(root string) ([]publicPackage, error) {
	fset := token.NewFileSet()
	found := make(map[string]string)

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		name := d.Name()
		if path != root && shouldSkipPublicDir(name) {
			return filepath.SkipDir
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, filepath.Join(path, e.Name()), nil, parser.PackageClauseOnly)
			if err != nil {
				continue
			}
			pkgName := f.Name.Name
			if pkgName == "main" || strings.HasSuffix(pkgName, "_test") {
				continue
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			found[filepath.ToSlash(rel)] = pkgName
			break
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	var rels []string
	for rel := range found {
		rels = append(rels, rel)
	}
	sort.Strings(rels)

	var topLevel []publicPackage
	for _, rel := range rels {
		if rel != "." && hasPublicAncestor(rel, found) {
			continue
		}
		topLevel = append(topLevel, publicPackage{rel: rel, name: found[rel]})
	}
	return topLevel, nil
}

func shouldSkipPublicDir(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	switch name {
	case "_ref", "_ext", "node_modules", "internal", "examples", "docs", "skills", "testdata":
		return true
	}
	return false
}

func hasPublicAncestor(rel string, found map[string]string) bool {
	parts := strings.Split(rel, "/")
	for i := 1; i < len(parts); i++ {
		prefix := strings.Join(parts[:i], "/")
		if _, ok := found[prefix]; ok {
			return true
		}
	}
	return false
}

func skillMentionsPackage(corpus, modPath string, pkg publicPackage) bool {
	if pkg.rel != "." {
		if modPath != "" && strings.Contains(corpus, modPath+"/"+pkg.rel) {
			return true
		}
		if strings.Contains(pkg.rel, "/") && strings.Contains(corpus, pkg.rel) {
			return true
		}
	}
	pattern := `\b` + regexp.QuoteMeta(pkg.name) + `\b`
	re := regexp.MustCompile(pattern)
	return re.FindStringIndex(corpus) != nil
}

func readModulePath(root string) string {
	lines, _, err := readLines(filepath.Join(root, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range lines {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}
