package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

type manifest struct {
	Title        string     `json:"title"`
	Repo         string     `json:"repo"`
	RepoBlobBase string     `json:"repo_blob_base"`
	WikiRemote   string     `json:"wiki_remote"`
	Ignore       []string   `json:"ignore"`
	Groups       []string   `json:"groups"`
	Pages        []pageSpec `json:"pages"`
}

type pageSpec struct {
	Source  string `json:"source"`
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	Group   string `json:"group"`
	Summary string `json:"summary,omitempty"`
}

type problem struct {
	File string
	Line int
	Msg  string
}

func (p problem) String() string {
	if p.Line > 0 {
		return fmt.Sprintf("%s:%d: %s", p.File, p.Line, p.Msg)
	}
	if p.File != "" {
		return fmt.Sprintf("%s: %s", p.File, p.Msg)
	}
	return p.Msg
}

func loadManifest(manifestPath string) (*manifest, error) {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("read manifest %s: %w", manifestPath, err)
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parse manifest %s: %w", manifestPath, err)
	}
	if m.Title == "" {
		m.Title = "Wiki"
	}
	m.RepoBlobBase = strings.TrimRight(m.RepoBlobBase, "/")
	for i := range m.Pages {
		m.Pages[i].Source = cleanSlash(m.Pages[i].Source)
	}
	for i := range m.Ignore {
		m.Ignore[i] = cleanSlash(m.Ignore[i])
	}
	return &m, nil
}

func cleanSlash(p string) string {
	return path.Clean(filepath.ToSlash(p))
}

func validateManifest(root string, m *manifest) []problem {
	var probs []problem
	if m.RepoBlobBase == "" {
		probs = append(probs, problem{File: "docs/wiki-manifest.json", Msg: "repo_blob_base must not be empty"})
	}
	if len(m.Pages) == 0 {
		probs = append(probs, problem{File: "docs/wiki-manifest.json", Msg: "manifest has no pages"})
		return probs
	}

	knownGroups := map[string]bool{}
	for _, g := range m.Groups {
		knownGroups[g] = true
	}
	seenSources := map[string]bool{}
	seenSlugs := map[string]bool{}
	reservedSlugs := map[string]bool{
		"Home":     true,
		"_Sidebar": true,
		"_Footer":  true,
	}

	for _, p := range m.Pages {
		if p.Source == "" || p.Source == "." {
			probs = append(probs, problem{File: "docs/wiki-manifest.json", Msg: "page entry has empty source"})
			continue
		}
		if p.Slug == "" {
			probs = append(probs, problem{File: p.Source, Msg: "page entry has empty slug"})
		} else if reservedSlugs[p.Slug] {
			probs = append(probs, problem{File: p.Source, Msg: fmt.Sprintf("slug %q is reserved for generated wiki chrome", p.Slug)})
		} else if seenSlugs[p.Slug] {
			probs = append(probs, problem{File: p.Source, Msg: fmt.Sprintf("duplicate wiki slug %q", p.Slug)})
		} else {
			seenSlugs[p.Slug] = true
		}
		if p.Title == "" {
			probs = append(probs, problem{File: p.Source, Msg: "page entry has empty title"})
		}
		if p.Group == "" {
			probs = append(probs, problem{File: p.Source, Msg: "page entry has empty group"})
		} else if len(m.Groups) > 0 && !knownGroups[p.Group] {
			probs = append(probs, problem{File: p.Source, Msg: fmt.Sprintf("group %q is not listed in manifest groups", p.Group)})
		}
		if seenSources[p.Source] {
			probs = append(probs, problem{File: p.Source, Msg: "duplicate source entry in manifest"})
		}
		seenSources[p.Source] = true

		abs := filepath.Join(root, filepath.FromSlash(p.Source))
		info, err := os.Stat(abs)
		if err != nil {
			probs = append(probs, problem{File: p.Source, Msg: fmt.Sprintf("manifest source missing: %v", err)})
		} else if info.IsDir() {
			probs = append(probs, problem{File: p.Source, Msg: "manifest source is a directory, expected markdown file"})
		}
	}

	ignored := map[string]bool{}
	for _, ig := range m.Ignore {
		ignored[ig] = true
	}

	guideDir := filepath.Join(root, "docs", "guide")
	entries, err := os.ReadDir(guideDir)
	if err == nil {
		var unmapped []string
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			rel := path.Join("docs/guide", e.Name())
			if !seenSources[rel] && !ignored[rel] {
				unmapped = append(unmapped, rel)
			}
		}
		sort.Strings(unmapped)
		for _, rel := range unmapped {
			probs = append(probs, problem{File: rel, Msg: "unmapped markdown file under docs/guide/; add it to docs/wiki-manifest.json"})
		}
	}

	return probs
}
