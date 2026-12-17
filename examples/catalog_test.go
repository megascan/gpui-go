package examples_test

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var (
	catalogEntryRE   = regexp.MustCompile("^\\|\\s*\\[`([^`]+)`\\]\\(([^)]+)/\\)\\s*\\|")
	sharedBinaryRE   = regexp.MustCompile(`sharedBinary\.has\([^)]*\)\s*\?\s*"/([^"]+\.wasm)"`)
	sharedModulesRE  = regexp.MustCompile(`sharedBinary\s*=\s*new Set\(\[([^\]]+)\]\)`)
	quotedStringRE   = regexp.MustCompile(`"([^"]+)"`)
	galleryDataModRE = regexp.MustCompile(`data-module="([^"]+)"`)
)

func TestExamplesCatalogSync(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read examples directory: %v", err)
	}

	dirs := make(map[string]struct{})
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if name == "internal" || strings.HasPrefix(name, ".") {
			continue
		}
		dirs[name] = struct{}{}
	}

	raw, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("read examples/README.md: %v", err)
	}

	documented := make(map[string]int)
	for _, line := range strings.Split(string(raw), "\n") {
		matches := catalogEntryRE.FindStringSubmatch(line)
		if matches == nil {
			continue
		}
		name, target := matches[1], matches[2]
		if name != target {
			t.Errorf("examples/README.md entry %q links to %q instead of %q", name, target+"/", name+"/")
		}
		documented[name]++
	}

	var duplicates []string
	for name, count := range documented {
		if count > 1 {
			duplicates = append(duplicates, name)
		}
	}
	sort.Strings(duplicates)
	if len(duplicates) > 0 {
		t.Errorf("examples/README.md lists duplicate examples: %s", strings.Join(duplicates, ", "))
	}

	var missing []string
	for name := range dirs {
		if _, ok := documented[name]; !ok {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("examples missing from examples/README.md (%d): %s", len(missing), strings.Join(missing, ", "))
	}

	var stale []string
	for name := range documented {
		if _, ok := dirs[name]; !ok {
			stale = append(stale, name)
		}
	}
	sort.Strings(stale)
	if len(stale) > 0 {
		t.Errorf("stale entries in examples/README.md (%d): %s", len(stale), strings.Join(stale, ", "))
	}
}

func TestWebGalleryWasmDocsSync(t *testing.T) {
	galleryRaw, err := os.ReadFile(filepath.Join("web_hello_web", "gallery.js"))
	if err != nil {
		t.Fatalf("read examples/web_hello_web/gallery.js: %v", err)
	}
	galleryText := string(galleryRaw)

	binaryMatch := sharedBinaryRE.FindStringSubmatch(galleryText)
	if len(binaryMatch) != 2 {
		t.Fatalf("could not find shared wasm binary name in examples/web_hello_web/gallery.js")
	}
	sharedBinary := binaryMatch[1]

	sharedModulesMatch := sharedModulesRE.FindStringSubmatch(galleryText)
	if len(sharedModulesMatch) != 2 {
		t.Fatalf("could not find sharedBinary set in examples/web_hello_web/gallery.js")
	}
	sharedModules := make(map[string]struct{})
	for _, m := range quotedStringRE.FindAllStringSubmatch(sharedModulesMatch[1], -1) {
		sharedModules[m[1]] = struct{}{}
	}

	indexRaw, err := os.ReadFile(filepath.Join("web_hello_web", "index.html"))
	if err != nil {
		t.Fatalf("read examples/web_hello_web/index.html: %v", err)
	}
	var perModuleBinaries []string
	for _, m := range galleryDataModRE.FindAllStringSubmatch(string(indexRaw), -1) {
		mod := m[1]
		if _, isShared := sharedModules[mod]; !isShared {
			perModuleBinaries = append(perModuleBinaries, mod+".wasm")
		}
	}
	if len(perModuleBinaries) == 0 {
		t.Fatalf("could not find per-module gallery links in examples/web_hello_web/index.html")
	}

	expectedSharedBuild := "go build -o web/" + sharedBinary + " ./examples/web_hello_web"
	docs := []struct {
		label string
		path  string
		all   bool
	}{
		{label: "examples/README.md", path: "README.md", all: false},
		{label: "docs/guide/platforms.md", path: filepath.Join("..", "docs", "guide", "platforms.md"), all: true},
	}

	for _, doc := range docs {
		raw, err := os.ReadFile(doc.path)
		if err != nil {
			t.Fatalf("read %s: %v", doc.label, err)
		}
		text := string(raw)

		if strings.Contains(text, "app.wasm") {
			t.Errorf("%s still references app.wasm instead of %s", doc.label, sharedBinary)
		}
		if !strings.Contains(text, expectedSharedBuild) {
			t.Errorf("%s does not contain %q", doc.label, expectedSharedBuild)
		}
		for _, asset := range []string{"wasm_exec.js", "examples/web_hello_web/index.html", "examples/web_hello_web/gallery.js"} {
			if !strings.Contains(text, asset) {
				t.Errorf("%s does not document copying %s", doc.label, asset)
			}
		}
		if doc.all {
			for _, bin := range perModuleBinaries {
				if !strings.Contains(text, "web/"+bin) {
					t.Errorf("%s does not document building web/%s", doc.label, bin)
				}
			}
		}
	}
}
