package gpui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDocsBranchRefs(t *testing.T) {
	readmeRaw, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}
	const wantInstall = "go get github.com/megascan/gpui-go@main"
	if !strings.Contains(string(readmeRaw), wantInstall) {
		t.Errorf("README.md missing install command %q", wantInstall)
	}

	docs := []string{
		"README.md",
		"AGENT.md",
		"docs/port/api-facts.md",
		"docs/port/OWNER-CHECKS.md",
	}
	forbidden := []string{
		"@dev",
		"feat/port",
		"-> dev",
	}

	for _, doc := range docs {
		raw, err := os.ReadFile(filepath.FromSlash(doc))
		if err != nil {
			t.Fatalf("read %s: %v", doc, err)
		}
		for i, line := range strings.Split(string(raw), "\n") {
			for _, token := range forbidden {
				if strings.Contains(line, token) {
					t.Errorf("%s:%d contains stale branch reference %q", doc, i+1, token)
				}
			}
		}
	}
}
