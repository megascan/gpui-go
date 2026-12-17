package guide_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallDocsNoDevRef(t *testing.T) {
	checkFile := func(path string) []byte {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		for i, line := range strings.Split(string(raw), "\n") {
			if strings.Contains(line, "@dev") {
				t.Errorf("%s:%d contains forbidden @dev reference: %s", path, i+1, strings.TrimSpace(line))
			}
		}
		return raw
	}

	readmePath := filepath.Join("..", "..", "README.md")
	readmeRaw := checkFile(readmePath)
	hasInstallHeading := false
	for _, line := range strings.Split(string(readmeRaw), "\n") {
		if strings.TrimSpace(line) == "## Install" {
			hasInstallHeading = true
			break
		}
	}
	if !hasInstallHeading {
		t.Errorf("%s is missing the \"## Install\" heading", readmePath)
	}

	gettingStartedRaw, err := os.ReadFile("getting-started.md")
	if err != nil {
		t.Fatalf("read getting-started.md: %v", err)
	}
	if !strings.Contains(string(gettingStartedRaw), "../../README.md#install") {
		t.Errorf("docs/guide/getting-started.md does not link to ../../README.md#install")
	}

	err = filepath.WalkDir(".", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}
		checkFile(path)
		return nil
	})
	if err != nil {
		t.Fatalf("walk docs/guide: %v", err)
	}
}
