package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeFixtureFile(t *testing.T, root, rel, content string) {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func makeFixtureRepo(t *testing.T) (string, *manifest) {
	t.Helper()
	root := t.TempDir()
	writeFixtureFile(t, root, "TECH_DEBT.md", "# Tech Debt\n\n## CI-BILLING\n\nDetails.\n")
	writeFixtureFile(t, root, "examples/hello/main.go", "package main\n")
	writeFixtureFile(t, root, "docs/guide/README.md", "# Guide\n")
	writeFixtureFile(t, root, "docs/guide/getting-started.md", strings.Join([]string{
		"# Getting started",
		"",
		"See [Concepts](concepts.md#updates-are-leases), [Contexts](../contexts.md), [Examples](../../examples/hello/main.go), [Debt](../../TECH_DEBT.md#ci-billing), and [Guide](README.md).",
		"",
		"Skip inline code `[A any](not-a-link.md)` and fenced code:",
		"```go",
		"func Foo[T any](x T) {}",
		"```",
		"",
		"## Local Section",
		"",
		"Jump to [local](#local-section).",
		"",
	}, "\n"))
	writeFixtureFile(t, root, "docs/guide/concepts.md", "# Concepts\n\n## Updates are leases\n\nBody.\n\n## Duplicate\n\n## Duplicate\n\nSee [second](#duplicate-1).\n")
	writeFixtureFile(t, root, "docs/contexts.md", "# Contexts\n\nBody.\n")

	m := &manifest{
		Title:        "Test Wiki",
		Repo:         "megascan/gpui-go",
		RepoBlobBase: "https://github.com/megascan/gpui-go/blob/dev",
		WikiRemote:   "https://github.com/megascan/gpui-go.wiki.git",
		Ignore:       []string{"docs/guide/README.md"},
		Groups:       []string{"Tutorial", "Explanation", "Reference"},
		Pages: []pageSpec{
			{Source: "docs/guide/getting-started.md", Slug: "Getting-Started", Title: "Getting started", Group: "Tutorial", Summary: "Start here."},
			{Source: "docs/guide/concepts.md", Slug: "Concepts", Title: "Concepts", Group: "Explanation"},
			{Source: "docs/contexts.md", Slug: "Contexts", Title: "Contexts", Group: "Reference"},
		},
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	writeFixtureFile(t, root, "docs/wiki-manifest.json", string(raw))
	return root, m
}

func TestLoadManifestAndValidation(t *testing.T) {
	root, _ := makeFixtureRepo(t)
	m, err := loadManifest(filepath.Join(root, "docs", "wiki-manifest.json"))
	if err != nil {
		t.Fatalf("loadManifest failed: %v", err)
	}
	if probs := validateManifest(root, m); len(probs) != 0 {
		t.Fatalf("expected no validation problems, got: %v", probs)
	}

	writeFixtureFile(t, root, "docs/guide/unmapped.md", "# Unmapped\n")
	probs := validateManifest(root, m)
	if len(probs) != 1 || !strings.Contains(probs[0].String(), "unmapped markdown file") {
		t.Fatalf("expected unmapped guide problem, got: %v", probs)
	}
}

func TestValidateManifestMissingSourceAndDuplicateSlug(t *testing.T) {
	root, m := makeFixtureRepo(t)
	m.Pages = append(m.Pages,
		pageSpec{Source: "docs/guide/missing.md", Slug: "Missing", Title: "Missing", Group: "Tutorial"},
		pageSpec{Source: "docs/contexts.md", Slug: "Contexts", Title: "Dup", Group: "Reference"},
	)
	probs := validateManifest(root, m)
	var joined []string
	for _, p := range probs {
		joined = append(joined, p.String())
	}
	all := strings.Join(joined, "\n")
	if !strings.Contains(all, "manifest source missing") {
		t.Errorf("expected missing source error, got:\n%s", all)
	}
	if !strings.Contains(all, "duplicate wiki slug") {
		t.Errorf("expected duplicate slug error, got:\n%s", all)
	}
	if !strings.Contains(all, "duplicate source entry") {
		t.Errorf("expected duplicate source error, got:\n%s", all)
	}
}

func TestLinkRewritingAndCodePreservation(t *testing.T) {
	root, m := makeFixtureRepo(t)
	res, err := buildWiki(root, m)
	if err != nil {
		t.Fatalf("buildWiki failed: %v", err)
	}
	if len(res.Problems) != 0 {
		t.Fatalf("unexpected problems: %v", res.Problems)
	}

	byName := map[string]string{}
	for _, f := range res.Files {
		byName[f.Name] = f.Content
	}

	gs := byName["Getting-Started.md"]
	wantContains := []string{
		"[Concepts](Concepts#updates-are-leases)",
		"[Contexts](Contexts)",
		"[Examples](https://github.com/megascan/gpui-go/blob/dev/examples/hello/main.go)",
		"[Debt](https://github.com/megascan/gpui-go/blob/dev/TECH_DEBT.md#ci-billing)",
		"[Guide](Home)",
		"`[A any](not-a-link.md)`",
		"func Foo[T any](x T) {}",
		"[local](#local-section)",
	}
	for _, want := range wantContains {
		if !strings.Contains(gs, want) {
			t.Errorf("Getting-Started.md missing %q\ncontent:\n%s", want, gs)
		}
	}
}

func TestAnchorValidationErrors(t *testing.T) {
	root, m := makeFixtureRepo(t)
	writeFixtureFile(t, root, "docs/guide/getting-started.md", strings.Join([]string{
		"# Getting started",
		"",
		"Broken [file](does-not-exist.md).",
		"Broken [cross anchor](concepts.md#missing-anchor).",
		"Broken [same anchor](#missing-local).",
		"Broken [repo anchor](../../TECH_DEBT.md#nope).",
		"",
	}, "\n"))

	res, err := buildWiki(root, m)
	if err != nil {
		t.Fatalf("buildWiki failed: %v", err)
	}
	if len(res.Problems) != 4 {
		t.Fatalf("expected 4 problems, got %d: %v", len(res.Problems), res.Problems)
	}
}

func TestSidebarHomeFooterGeneration(t *testing.T) {
	root, m := makeFixtureRepo(t)
	res, err := buildWiki(root, m)
	if err != nil {
		t.Fatalf("buildWiki failed: %v", err)
	}
	byName := map[string]string{}
	for _, f := range res.Files {
		byName[f.Name] = f.Content
	}

	sidebar := byName["_Sidebar.md"]
	for _, want := range []string{"- [Home](Home)", "### Tutorial", "- [Getting started](Getting-Started)", "### Explanation", "- [Concepts](Concepts)", "### Reference", "- [Contexts](Contexts)"} {
		if !strings.Contains(sidebar, want) {
			t.Errorf("_Sidebar.md missing %q\n%s", want, sidebar)
		}
	}

	home := byName["Home.md"]
	for _, want := range []string{"# Test Wiki", "## Tutorial", "- [Getting started](Getting-Started): Start here.", "## Reference", "- [Contexts](Contexts)"} {
		if !strings.Contains(home, want) {
			t.Errorf("Home.md missing %q\n%s", want, home)
		}
	}

	footer := byName["_Footer.md"]
	if !strings.Contains(footer, "go run ./internal/cmd/wikisync") {
		t.Errorf("_Footer.md missing sync command: %s", footer)
	}
}

func TestCLICheckAndDryRun(t *testing.T) {
	root, _ := makeFixtureRepo(t)
	outDir := filepath.Join(t.TempDir(), "wiki-out")

	var stdout, stderr bytes.Buffer
	code := run([]string{"-root", root, "-check"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("-check exited %d, stderr=%s", code, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"-root", root, "-dry-run", "-out", outDir}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("-dry-run exited %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Generated 6 wiki files:") {
		t.Errorf("unexpected dry-run stdout:\n%s", stdout.String())
	}
	if _, err := os.Stat(filepath.Join(outDir, "Home.md")); err != nil {
		t.Errorf("expected Home.md in output dir: %v", err)
	}

	writeFixtureFile(t, root, "docs/guide/getting-started.md", "# Broken\n\n[Bad](nope.md)\n")
	stdout.Reset()
	stderr.Reset()
	code = run([]string{"-root", root, "-check"}, &stdout, &stderr)
	if code == 0 {
		t.Fatalf("expected non-zero exit code on broken link")
	}
}

func TestPushToBareWikiRepoAndIdempotency(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available on PATH")
	}

	root, _ := makeFixtureRepo(t)
	bareRepo := filepath.Join(t.TempDir(), "test.wiki.git")
	if err := runGit("", "init", "--bare", bareRepo); err != nil {
		t.Fatalf("git init --bare: %v", err)
	}

	seedDir := filepath.Join(t.TempDir(), "seed")
	if err := runGit("", "clone", bareRepo, seedDir); err != nil {
		t.Fatalf("git clone seed: %v", err)
	}
	if err := runGit(seedDir, "config", "user.name", "Test User"); err != nil {
		t.Fatalf("git config user.name: %v", err)
	}
	if err := runGit(seedDir, "config", "user.email", "test@example.com"); err != nil {
		t.Fatalf("git config user.email: %v", err)
	}
	writeFixtureFile(t, seedDir, "Stale-Page.md", "# Stale\n")
	if err := runGit(seedDir, "add", "-A"); err != nil {
		t.Fatalf("seed git add: %v", err)
	}
	if err := runGit(seedDir, "commit", "-m", "Initial wiki"); err != nil {
		t.Fatalf("seed git commit: %v", err)
	}
	if err := runGit(seedDir, "push", "origin", "HEAD"); err != nil {
		t.Fatalf("seed git push: %v", err)
	}

	t.Setenv("GIT_AUTHOR_NAME", "Wiki Bot")
	t.Setenv("GIT_AUTHOR_EMAIL", "bot@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Wiki Bot")
	t.Setenv("GIT_COMMITTER_EMAIL", "bot@example.com")

	var stdout, stderr bytes.Buffer
	code := run([]string{"-root", root, "-push", "-remote", bareRepo, "-message", "Sync test"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("first -push failed (%d): %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "pushed 6 wiki files") {
		t.Errorf("unexpected first push output: %s", stdout.String())
	}

	verifyDir := filepath.Join(t.TempDir(), "verify")
	if err := runGit("", "clone", bareRepo, verifyDir); err != nil {
		t.Fatalf("clone verify: %v", err)
	}
	if _, err := os.Stat(filepath.Join(verifyDir, "Stale-Page.md")); !os.IsNotExist(err) {
		t.Errorf("expected Stale-Page.md to be removed, err=%v", err)
	}
	for _, name := range []string{"Home.md", "_Sidebar.md", "_Footer.md", "Getting-Started.md", "Concepts.md", "Contexts.md"} {
		if _, err := os.Stat(filepath.Join(verifyDir, name)); err != nil {
			t.Errorf("expected %s in pushed wiki repo: %v", name, err)
		}
	}
	rev1, err := runGitOutput(verifyDir, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("rev-parse after first push: %v", err)
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"-root", root, "-push", "-remote", bareRepo}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("second -push failed (%d): %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "no changes to push") {
		t.Errorf("expected idempotent no-op message, got: %s", stdout.String())
	}

	verifyDir2 := filepath.Join(t.TempDir(), "verify2")
	if err := runGit("", "clone", bareRepo, verifyDir2); err != nil {
		t.Fatalf("clone verify2: %v", err)
	}
	rev2, err := runGitOutput(verifyDir2, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("rev-parse after second push: %v", err)
	}
	if strings.TrimSpace(rev1) != strings.TrimSpace(rev2) {
		t.Errorf("expected no new commit on idempotent push: %s != %s", strings.TrimSpace(rev1), strings.TrimSpace(rev2))
	}
}

func TestRepositoryManifestPassesCheck(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("abs repo root: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := run([]string{"-root", repoRoot, "-check"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("repository wikisync -check failed (%d):\n%s", code, stderr.String())
	}
}
