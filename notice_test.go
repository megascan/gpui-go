package gpui

import (
	"os"
	"strings"
	"testing"
)

func TestNoticeCompleteness(t *testing.T) {
	data, err := os.ReadFile("NOTICE")
	if err != nil {
		t.Fatalf("read NOTICE: %v", err)
	}
	text := string(data)

	crates := parseNoticePortedCrates(t, text)
	if len(crates) < 17 {
		t.Fatalf("expected at least 17 ported crates in NOTICE, got %d (%v)", len(crates), crates)
	}

	entries := parseNoticeCopyrightEntries(text)
	for _, crate := range crates {
		notice, ok := entries[crate]
		if !ok {
			t.Errorf("ported crate %q has no copyright entry in NOTICE", crate)
			continue
		}
		if !strings.Contains(notice, "Copyright") {
			t.Errorf("ported crate %q entry %q lacks a Copyright line", crate, notice)
		}
	}

	requiredSubstrings := []string{
		"Dual-licensed MIT OR Apache-2.0",
		"\nMIT:\n",
		"\nBSD-3-Clause:\n",
		"non-OSI",
		"Permission to use, copy, modify, merge, publish, distribute, sublicense, and/or sell",
		"higher competitive rank",
		"Valorant (Riot Games, 2020)",
		"internal/taffy/",
		"internal/linux/xkb/",
		"hdrhistogram",
		"MIT permission notice",
		"BSD-3-Clause permission notice",
	}
	for _, sub := range requiredSubstrings {
		if !strings.Contains(text, sub) {
			t.Errorf("NOTICE is missing required text %q", sub)
		}
	}

	if strings.Contains(text, "Crates not listed here have no licence file") {
		t.Errorf("NOTICE still contains outdated missing-licence disclaimer")
	}
}

func parseNoticePortedCrates(t *testing.T, text string) []string {
	t.Helper()
	const prefix = "Parts of this product are ported from third-party Rust crates"
	start := strings.Index(text, prefix)
	if start < 0 {
		t.Fatalf("NOTICE missing ported crates paragraph starting with %q", prefix)
	}
	rest := text[start:]
	end := strings.Index(rest, "\n\n")
	if end >= 0 {
		rest = rest[:end]
	}
	colon := strings.Index(rest, ":")
	if colon < 0 {
		t.Fatalf("ported crates paragraph missing colon: %q", rest)
	}
	list := strings.TrimSpace(rest[colon+1:])
	list = strings.TrimSuffix(list, ".")
	list = strings.ReplaceAll(list, "\n", " ")
	list = strings.ReplaceAll(list, " and ", ", ")

	var crates []string
	for part := range strings.SplitSeq(list, ",") {
		name := strings.TrimSpace(part)
		if name != "" {
			crates = append(crates, name)
		}
	}
	return crates
}

func parseNoticeCopyrightEntries(text string) map[string]string {
	entries := make(map[string]string)
	for line := range strings.SplitSeq(text, "\n") {
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		body := strings.TrimPrefix(line, "- ")
		name, notice, ok := strings.Cut(body, ":")
		if !ok {
			continue
		}
		entries[strings.TrimSpace(name)] = strings.TrimSpace(notice)
	}
	return entries
}
