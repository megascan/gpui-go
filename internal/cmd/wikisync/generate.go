package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type generatedFile struct {
	Name    string
	Content string
}

type buildResult struct {
	Files    []generatedFile
	Rewrites []linkRewrite
	Problems []problem
}

func buildWiki(root string, m *manifest) (*buildResult, error) {
	res := &buildResult{}
	res.Problems = append(res.Problems, validateManifest(root, m)...)

	slugBySource := map[string]string{}
	for _, p := range m.Pages {
		if p.Source != "" && p.Slug != "" {
			slugBySource[p.Source] = p.Slug
		}
	}
	homeAliases := map[string]bool{}
	for _, ig := range m.Ignore {
		homeAliases[ig] = true
	}

	anchors := newAnchorCache(root)

	res.Files = append(res.Files,
		generatedFile{Name: "Home.md", Content: renderHome(m)},
		generatedFile{Name: "_Sidebar.md", Content: renderSidebar(m)},
		generatedFile{Name: "_Footer.md", Content: renderFooter(m)},
	)

	for _, p := range m.Pages {
		abs := filepath.Join(root, filepath.FromSlash(p.Source))
		data, err := os.ReadFile(abs)
		if err != nil {
			continue
		}
		content, rewrites, probs := rewriteMarkdown(root, m, p, string(data), slugBySource, homeAliases, anchors)
		res.Rewrites = append(res.Rewrites, rewrites...)
		res.Problems = append(res.Problems, probs...)
		res.Files = append(res.Files, generatedFile{
			Name:    p.Slug + ".md",
			Content: content,
		})
	}

	return res, nil
}

func orderedGroups(m *manifest) []string {
	var groups []string
	seen := map[string]bool{}
	for _, g := range m.Groups {
		if !seen[g] {
			seen[g] = true
			groups = append(groups, g)
		}
	}
	for _, p := range m.Pages {
		if p.Group != "" && !seen[p.Group] {
			seen[p.Group] = true
			groups = append(groups, p.Group)
		}
	}
	return groups
}

func renderHome(m *manifest) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", m.Title)
	if m.Repo != "" {
		fmt.Fprintf(&b, "Documentation for [%s](https://github.com/%s), generated from `docs/`.\n\n", m.Repo, m.Repo)
	} else {
		b.WriteString("Documentation generated from `docs/`.\n\n")
	}

	for _, g := range orderedGroups(m) {
		var inGroup []pageSpec
		for _, p := range m.Pages {
			if p.Group == g {
				inGroup = append(inGroup, p)
			}
		}
		if len(inGroup) == 0 {
			continue
		}
		fmt.Fprintf(&b, "## %s\n\n", g)
		for _, p := range inGroup {
			if p.Summary != "" {
				fmt.Fprintf(&b, "- [%s](%s): %s\n", p.Title, p.Slug, p.Summary)
			} else {
				fmt.Fprintf(&b, "- [%s](%s)\n", p.Title, p.Slug)
			}
		}
		b.WriteByte('\n')
	}

	if m.Repo != "" {
		b.WriteString("## Additional links\n\n")
		fmt.Fprintf(&b, "- [API reference](https://pkg.go.dev/github.com/%s) on pkg.go.dev\n", m.Repo)
		if m.RepoBlobBase != "" {
			fmt.Fprintf(&b, "- [Examples](%s/examples)\n", m.RepoBlobBase)
			fmt.Fprintf(&b, "- [Source guides](%s/docs/guide/README.md)\n", m.RepoBlobBase)
		}
	}
	return b.String()
}

func renderSidebar(m *manifest) string {
	var b strings.Builder
	b.WriteString("- [Home](Home)\n")
	for _, g := range orderedGroups(m) {
		var inGroup []pageSpec
		for _, p := range m.Pages {
			if p.Group == g {
				inGroup = append(inGroup, p)
			}
		}
		if len(inGroup) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n### %s\n\n", g)
		for _, p := range inGroup {
			fmt.Fprintf(&b, "- [%s](%s)\n", p.Title, p.Slug)
		}
	}
	return b.String()
}

func renderFooter(m *manifest) string {
	if m.Repo != "" && m.RepoBlobBase != "" {
		return fmt.Sprintf("Generated from [`docs/`](%s/docs/guide/README.md) in [%s](https://github.com/%s) via `go run ./internal/cmd/wikisync`.\n", m.RepoBlobBase, m.Repo, m.Repo)
	}
	return "Generated from `docs/` via `go run ./internal/cmd/wikisync`.\n"
}

func writeFiles(dir string, files []generatedFile) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create output dir %s: %w", dir, err)
	}
	for _, f := range files {
		dst := filepath.Join(dir, f.Name)
		if err := os.WriteFile(dst, []byte(f.Content), 0o644); err != nil {
			return fmt.Errorf("write %s: %w", dst, err)
		}
	}
	return nil
}
