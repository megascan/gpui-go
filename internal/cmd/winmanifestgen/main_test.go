package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

const manifestDir = "../../../platform/windows/winmanifest"

func TestWinmanifestgen_MatchesCommittedSyso(t *testing.T) {
	outDir := t.TempDir()
	if err := run(filepath.Join(manifestDir, "gpui.manifest.xml"), outDir); err != nil {
		t.Fatal(err)
	}
	for _, tc := range targets {
		name := "rsrc_windows_" + tc.arch + ".syso"
		got, err := os.ReadFile(filepath.Join(outDir, name))
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join(manifestDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("%s differs from generated output (got %d bytes, want %d bytes)", name, len(got), len(want))
		}
	}
}

func TestWinmanifestgen_DeterministicAndZeroTimestamp(t *testing.T) {
	xml := []byte("<assembly xmlns=\"urn:schemas-microsoft-com:asm.v1\" manifestVersion=\"1.0\"/>\n")
	for _, tc := range targets {
		a := buildCOFF(tc.machine, tc.relocType, xml)
		b := buildCOFF(tc.machine, tc.relocType, xml)
		if !bytes.Equal(a, b) {
			t.Fatalf("%s: non-deterministic output", tc.arch)
		}
		if got := binary.LittleEndian.Uint16(a[0:2]); got != tc.machine {
			t.Fatalf("%s: machine = 0x%x, want 0x%x", tc.arch, got, tc.machine)
		}
		if ts := binary.LittleEndian.Uint32(a[4:8]); ts != 0 {
			t.Fatalf("%s: TimeDateStamp = %d, want 0", tc.arch, ts)
		}
		if !bytes.Contains(a, xml) {
			t.Fatalf("%s: manifest XML not embedded in COFF output", tc.arch)
		}
	}
}

func TestWinmanifestgen_MissingManifestErrors(t *testing.T) {
	if err := run(filepath.Join(t.TempDir(), "missing.xml"), t.TempDir()); err == nil {
		t.Fatal("expected error for missing manifest file")
	}
}
