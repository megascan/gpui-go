package shaderparity

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	return root
}

func TestShaderParity_AllCommittedShaders(t *testing.T) {
	root := repoRoot(t)
	entries := Manifest()
	if len(entries) != 7 {
		t.Fatalf("manifest has %d entries, want 7", len(entries))
	}
	for _, entry := range entries {
		t.Run(entry.LocalPath, func(t *testing.T) {
			if err := VerifyFile(root, entry); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestShaderParity_NoOrphanedPatches(t *testing.T) {
	files, err := EmbeddedPatchFiles()
	if err != nil {
		t.Fatal(err)
	}
	referenced := map[string]bool{}
	for _, entry := range Manifest() {
		for _, p := range entry.Patches {
			if p.File == "" {
				t.Errorf("%s: empty patch filename", entry.LocalPath)
			}
			if p.DeviationID == "" {
				t.Errorf("%s (%s): empty deviation ID", entry.LocalPath, p.File)
			}
			if _, err := PatchBytes(p.File); err != nil {
				t.Errorf("%s: %v", entry.LocalPath, err)
			}
			referenced[p.File] = true
		}
	}
	for _, f := range files {
		if !referenced[f] {
			t.Errorf("patch file %q is not referenced in manifest", f)
		}
	}
}

func TestShaderParity_DeviationIDsRegistered(t *testing.T) {
	root := repoRoot(t)
	registered := loadRegisteredDeviations(t, root)
	for _, entry := range Manifest() {
		for _, p := range entry.Patches {
			if !registered[p.DeviationID] {
				t.Errorf("%s (%s): deviation ID %q is not registered in docs/port/PARITY.md or docs/port/parity/*.md", entry.LocalPath, p.File, p.DeviationID)
			}
		}
	}
}

func TestShaderParity_ParityDocLineCounts(t *testing.T) {
	root := repoRoot(t)
	docPath := filepath.Join(root, "docs", "port", "PARITY.md")
	data, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatalf("read %s: %v", docPath, err)
	}

	tableCounts := parseShaderTableLineCounts(string(data))
	for _, entry := range Manifest() {
		docCount, ok := tableCounts[entry.UpstreamPath]
		if !ok {
			t.Errorf("docs/port/PARITY.md missing shader table row for %s", entry.UpstreamPath)
			continue
		}
		shaderPath := filepath.Join(root, filepath.FromSlash(entry.LocalPath))
		shaderBytes, err := os.ReadFile(shaderPath)
		if err != nil {
			t.Fatalf("read %s: %v", entry.LocalPath, err)
		}
		actualCount := bytes.Count(shaderBytes, []byte("\n"))
		if docCount != actualCount {
			t.Errorf("docs/port/PARITY.md lists %d lines for %s (%s), actual committed file has %d lines",
				docCount, entry.UpstreamPath, entry.LocalPath, actualCount)
		}
	}
}

func TestShaderParity_TamperDetection(t *testing.T) {
	root := repoRoot(t)
	tmp := t.TempDir()

	for _, entry := range Manifest() {
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(entry.LocalPath)))
		if err != nil {
			t.Fatalf("read %s: %v", entry.LocalPath, err)
		}
		dst := filepath.Join(tmp, filepath.FromSlash(entry.LocalPath))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, src, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if err := VerifyAll(tmp); err != nil {
		t.Fatalf("VerifyAll without _ref failed: %v", err)
	}

	entry, ok := Lookup("render/wgpu/shaders/shaders.wgsl")
	if !ok {
		t.Fatal("missing shaders.wgsl in manifest")
	}
	wgslPath := filepath.Join(tmp, filepath.FromSlash(entry.LocalPath))
	origWGSL, err := os.ReadFile(wgslPath)
	if err != nil {
		t.Fatal(err)
	}
	tampered := append([]byte(nil), origWGSL...)
	tampered[0] ^= 0x01
	if err := os.WriteFile(wgslPath, tampered, 0o644); err != nil {
		t.Fatal(err)
	}
	err = VerifyFile(tmp, entry)
	if err == nil {
		t.Fatal("expected local hash mismatch error when committed shader is modified")
	}
	if !strings.Contains(err.Error(), "local sha256 mismatch") || !strings.Contains(err.Error(), "D-SHADOWCLIP") {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := os.WriteFile(wgslPath, origWGSL, 0o644); err != nil {
		t.Fatal(err)
	}

	refShader := filepath.Join(tmp, "_ref", filepath.FromSlash(entry.UpstreamPath))
	if err := os.MkdirAll(filepath.Dir(refShader), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(refShader, []byte("modified upstream"), 0o644); err != nil {
		t.Fatal(err)
	}
	err = VerifyFile(tmp, entry)
	if err == nil {
		t.Fatal("expected upstream hash mismatch error when _ref shader is modified")
	}
	if !strings.Contains(err.Error(), "upstream _ref/") || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApplyUnifiedDiff_BasicAndMultipleHunks(t *testing.T) {
	src := "line1\nline2\nline3\nline4\nline5\nline6\nline7\n"
	patch := `--- a/file.txt
+++ b/file.txt
@@ -1,3 +1,4 @@
 line1
-line2
+line2-edited
+line2-extra
 line3
@@ -5,3 +6,2 @@
 line5
-line6
 line7
`
	got, err := ApplyUnifiedDiff([]byte(src), []byte(patch))
	if err != nil {
		t.Fatalf("ApplyUnifiedDiff failed: %v", err)
	}
	want := "line1\nline2-edited\nline2-extra\nline3\nline4\nline5\nline7\n"
	if string(got) != want {
		t.Fatalf("got:\n%q\nwant:\n%q", string(got), want)
	}
}

func TestApplyUnifiedDiff_PreservesCRLFAndNoTrailingNewline(t *testing.T) {
	src := "alpha\r\nbeta\r\ngamma"
	patch := `--- a/file.txt
+++ b/file.txt
@@ -1,3 +1,3 @@
 alpha
-beta
+BETA
 gamma
\ No newline at end of file
`
	got, err := ApplyUnifiedDiff([]byte(src), []byte(patch))
	if err != nil {
		t.Fatalf("ApplyUnifiedDiff failed: %v", err)
	}
	want := "alpha\r\nBETA\r\ngamma"
	if string(got) != want {
		t.Fatalf("got %q, want %q", string(got), want)
	}
}

func TestApplyUnifiedDiff_ErrorsOnContextMismatch(t *testing.T) {
	src := "a\nb\nc\n"
	patch := `--- a/file.txt
+++ b/file.txt
@@ -1,3 +1,3 @@
 a
-x
+y
 c
`
	_, err := ApplyUnifiedDiff([]byte(src), []byte(patch))
	if err == nil {
		t.Fatal("expected error on removal mismatch")
	}
	if !strings.Contains(err.Error(), "removal mismatch") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func loadRegisteredDeviations(t *testing.T, root string) map[string]bool {
	t.Helper()
	idRe := regexp.MustCompile(`^[LD]-[A-Z0-9][A-Z0-9-]*$`)
	registered := map[string]bool{}

	scanTable := func(content string, sectionPrefix string) {
		inSection := false
		for _, line := range strings.Split(content, "\n") {
			if strings.HasPrefix(line, "## ") {
				inSection = strings.HasPrefix(strings.TrimPrefix(line, "## "), sectionPrefix)
				continue
			}
			if !inSection || !strings.HasPrefix(strings.TrimSpace(line), "|") {
				continue
			}
			parts := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
			if len(parts) == 0 {
				continue
			}
			id := strings.Trim(strings.TrimSpace(parts[0]), "`")
			if idRe.MatchString(id) {
				registered[id] = true
			}
		}
	}

	parityBytes, err := os.ReadFile(filepath.Join(root, "docs", "port", "PARITY.md"))
	if err != nil {
		t.Fatalf("read PARITY.md: %v", err)
	}
	scanTable(string(parityBytes), "5. ")

	parityDir := filepath.Join(root, "docs", "port", "parity")
	entries, err := os.ReadDir(parityDir)
	if err != nil {
		t.Fatalf("read %s: %v", parityDir, err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || strings.HasPrefix(e.Name(), "_") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(parityDir, e.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", e.Name(), err)
		}
		scanTable(string(b), "Deviations registered here")
	}
	return registered
}

func parseShaderTableLineCounts(content string) map[string]int {
	counts := map[string]int{}
	inTable := false
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, "Non-Rust upstream files") {
			inTable = true
			continue
		}
		if inTable && strings.HasPrefix(line, "## ") {
			break
		}
		if !inTable || !strings.HasPrefix(strings.TrimSpace(line), "|") {
			continue
		}
		parts := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if len(parts) < 3 {
			continue
		}
		upstream := strings.Trim(strings.TrimSpace(parts[0]), "`")
		linesStr := strings.TrimSpace(parts[1])
		n, err := strconv.Atoi(linesStr)
		if err != nil {
			continue
		}
		counts[upstream] = n
	}
	return counts
}
