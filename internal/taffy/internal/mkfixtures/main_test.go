package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestMkfixtures_MissingSrcErrors(t *testing.T) {
	err := run(filepath.Join(t.TempDir(), "does-not-exist"), filepath.Join(t.TempDir(), "out.zip"))
	if err == nil {
		t.Fatal("expected error when -src does not exist")
	}
}

func TestMkfixtures_DeterministicZip(t *testing.T) {
	srcDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(srcDir, "b.xml"), []byte("<b/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "a.xml"), []byte("<a/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	out1 := filepath.Join(t.TempDir(), "1.zip")
	out2 := filepath.Join(t.TempDir(), "2.zip")
	if err := run(srcDir, out1); err != nil {
		t.Fatal(err)
	}
	if err := run(srcDir, out2); err != nil {
		t.Fatal(err)
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatal("zip output is not deterministic")
	}
	zr, err := zip.NewReader(bytes.NewReader(b1), int64(len(b1)))
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) != 2 || zr.File[0].Name != "a.xml" || zr.File[1].Name != "b.xml" {
		t.Fatalf("unexpected zip entries: %+v", zr.File)
	}
}
