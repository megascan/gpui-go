package snippets

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	inlineCodeRe   = regexp.MustCompile("`[^`]*`")
	markdownLinkRe = regexp.MustCompile(`!?\[[^\]]*\]\(([^)]+)\)`)
)

func extractMarkdownLinks(src string) []string {
	var links []string
	inFence := false
	for _, line := range strings.Split(src, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		cleaned := inlineCodeRe.ReplaceAllString(line, "")
		for _, match := range markdownLinkRe.FindAllStringSubmatch(cleaned, -1) {
			target := strings.TrimSpace(match[1])
			if fields := strings.Fields(target); len(fields) > 0 {
				target = fields[0]
			}
			target = strings.Trim(target, "<>")
			links = append(links, target)
		}
	}
	return links
}

func checkRelativeLinks(t *testing.T, mdPath string, content string) []string {
	t.Helper()
	dir := filepath.Dir(mdPath)
	links := extractMarkdownLinks(content)
	for _, target := range links {
		if target == "" ||
			strings.HasPrefix(target, "#") ||
			strings.HasPrefix(target, "http://") ||
			strings.HasPrefix(target, "https://") ||
			strings.HasPrefix(target, "mailto:") {
			continue
		}
		rel, _, _ := strings.Cut(target, "#")
		if rel == "" {
			continue
		}
		resolved := filepath.Join(dir, filepath.FromSlash(rel))
		if _, err := os.Stat(resolved); err != nil {
			t.Errorf("%s: broken relative link %q (resolved %q): %v", mdPath, target, resolved, err)
		}
	}
	return links
}

func TestGuideIndex_LinksAllGuidesAndResolvesLinks(t *testing.T) {
	guideDir := ".."
	readmePath := filepath.Join(guideDir, "README.md")
	readmeBytes, err := os.ReadFile(readmePath)
	if err != nil {
		t.Fatalf("read %s: %v", readmePath, err)
	}
	readme := string(readmeBytes)

	links := checkRelativeLinks(t, readmePath, readme)
	linked := make(map[string]bool, len(links))
	for _, target := range links {
		rel, _, _ := strings.Cut(target, "#")
		linked[filepath.Clean(filepath.FromSlash(rel))] = true
	}

	entries, err := os.ReadDir(guideDir)
	if err != nil {
		t.Fatalf("read dir %s: %v", guideDir, err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".md") || name == "README.md" {
			continue
		}
		if !linked[name] {
			t.Errorf("docs/guide/%s is not linked in docs/guide/README.md", name)
		}
		mdPath := filepath.Join(guideDir, name)
		data, err := os.ReadFile(mdPath)
		if err != nil {
			t.Fatalf("read %s: %v", mdPath, err)
		}
		checkRelativeLinks(t, mdPath, string(data))
	}
}

func TestGuideAndSkill_MentionGoOnlyPackages(t *testing.T) {
	files := []string{
		filepath.Join("..", "README.md"),
		filepath.Join("..", "..", "..", "skills", "gpui-go", "references", "api-cheatsheet.md"),
	}
	packages := []string{"textinput", "slider", "sticky", "ui"}
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		text := string(data)
		for _, pkg := range packages {
			re := regexp.MustCompile(`\b` + regexp.QuoteMeta(pkg) + `\b`)
			if !re.MatchString(text) {
				t.Errorf("%s does not mention package %q", path, pkg)
			}
		}
	}
}
