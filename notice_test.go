package gpui

import (
	"os"
	"strings"
	"testing"
)

func TestNoticeAttributions(t *testing.T) {
	noticeBytes, err := os.ReadFile("NOTICE")
	if err != nil {
		t.Fatalf("read NOTICE: %v", err)
	}
	licenseBytes, err := os.ReadFile("LICENSE")
	if err != nil {
		t.Fatalf("read LICENSE: %v", err)
	}

	notice := strings.ReplaceAll(string(noticeBytes), "\r\n", "\n")
	license := strings.ReplaceAll(string(licenseBytes), "\r\n", "\n")

	for _, forbidden := range []string{
		"are not claimed",
		"have no licence file",
	} {
		if strings.Contains(notice, forbidden) {
			t.Errorf("NOTICE still contains unclaimed-crate disclaimer %q", forbidden)
		}
	}

	crates := parseNoticePortedCrates(t, notice)
	if len(crates) < 17 {
		t.Fatalf("expected at least 17 ported crates in NOTICE, got %d (%v)", len(crates), crates)
	}

	entries := parseNoticeCopyrightEntries(notice)
	for _, crate := range crates {
		text, ok := entries[crate]
		if !ok {
			t.Errorf("NOTICE missing copyright entry for declared crate %q", crate)
			continue
		}
		if !strings.Contains(text, "Copyright") {
			t.Errorf("NOTICE entry for crate %q has no Copyright line: %q", crate, text)
		}
	}

	for _, want := range []string{
		"Dual-licensed MIT OR Apache-2.0",
		"\nMIT:\n",
		"\nBSD-3-Clause:\n",
		"non-OSI",
		"internal/taffy/",
		"internal/linux/xkb/",
		"hdrhistogram",
		"MIT permission notice",
		"BSD-3-Clause permission notice",
	} {
		if !strings.Contains(notice, want) {
			t.Errorf("NOTICE missing required text %q", want)
		}
	}

	if strings.Contains(notice, "Apache-2.0") {
		for _, want := range []string{
			"Apache License",
			"Version 2.0, January 2004",
			"END OF TERMS AND CONDITIONS",
		} {
			if !strings.Contains(license, want) {
				t.Errorf("LICENSE missing Apache-2.0 text %q", want)
			}
		}
	}

	if strings.Contains(notice, "\nMIT:\n") || strings.Contains(notice, "MIT OR Apache-2.0") {
		for _, want := range []string{
			"Permission is hereby granted, free of charge, to any person obtaining a copy",
			"to deal\nin the Software without restriction",
			`THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND`,
		} {
			if !strings.Contains(notice, want) {
				t.Errorf("NOTICE missing standard MIT permission text %q", want)
			}
		}
	}

	if strings.Contains(notice, "\nModified MIT") {
		for _, want := range []string{
			"Permission is hereby granted, free of charge, to any person obtaining a copy\nof this software and associated documentation files (the \"Software\").",
			"Permission to use, copy, modify, merge, publish, distribute, sublicense, and/or sell\ncopies of the Software is only granted to those that have a higher competitive rank\nthan the copyright holder in Valorant (Riot Games, 2020), subject to the following\nconditions:",
		} {
			if !strings.Contains(notice, want) {
				t.Errorf("NOTICE missing verbatim modified MIT permission text %q", want)
			}
		}
	}

	if strings.Contains(notice, "BSD-3-Clause") {
		for _, want := range []string{
			"Redistribution and use in source and binary forms, with or without\nmodification, are permitted provided that the following conditions are\nmet:",
			"THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS",
		} {
			if !strings.Contains(notice, want) {
				t.Errorf("NOTICE missing BSD-3-Clause permission text %q", want)
			}
		}
	}
}

func parseNoticePortedCrates(t *testing.T, notice string) []string {
	t.Helper()
	const prefix = "Parts of this product are ported from third-party Rust crates"
	var para string
	for _, block := range strings.Split(notice, "\n\n") {
		if strings.HasPrefix(block, prefix) {
			para = block
			break
		}
	}
	if para == "" {
		t.Fatalf("NOTICE missing ported crates paragraph starting with %q", prefix)
	}
	colon := strings.Index(para, ":")
	if colon < 0 {
		t.Fatalf("ported crates paragraph missing colon: %q", para)
	}
	listText := strings.TrimSpace(para[colon+1:])
	listText = strings.TrimSuffix(listText, ".")
	listText = strings.ReplaceAll(listText, "\n", " ")

	var crates []string
	for _, part := range strings.Split(listText, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if before, after, ok := strings.Cut(part, " and "); ok {
			if a := strings.TrimSpace(before); a != "" {
				crates = append(crates, a)
			}
			if b := strings.TrimSpace(after); b != "" {
				crates = append(crates, b)
			}
			continue
		}
		crates = append(crates, part)
	}
	return crates
}

func parseNoticeCopyrightEntries(notice string) map[string]string {
	entries := make(map[string]string)
	var current string
	for _, line := range strings.Split(notice, "\n") {
		if strings.HasPrefix(line, "- ") {
			rest := strings.TrimPrefix(line, "- ")
			name, val, ok := strings.Cut(rest, ":")
			if ok {
				current = strings.TrimSpace(name)
				entries[current] = strings.TrimSpace(val)
				continue
			}
		}
		if current != "" && strings.HasPrefix(line, "  ") {
			entries[current] += "\n" + strings.TrimSpace(line)
			continue
		}
		current = ""
	}
	return entries
}
