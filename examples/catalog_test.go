package examples_test

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var catalogEntryRE = regexp.MustCompile("^\\|\\s*\\[`([^`]+)`\\]\\(([^)]+)/\\)\\s*\\|")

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
