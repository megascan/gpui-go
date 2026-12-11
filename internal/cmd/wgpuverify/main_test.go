package main

import (
	"archive/zip"
	"bytes"
	"debug/elf"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type syntheticSection struct {
	name string
	data []byte
}

func buildSyntheticELF64(t *testing.T, sections []syntheticSection) []byte {
	t.Helper()
	var shstrtab bytes.Buffer
	shstrtab.WriteByte(0)
	nameOff := make([]uint32, len(sections))
	for i, s := range sections {
		nameOff[i] = uint32(shstrtab.Len())
		shstrtab.WriteString(s.name)
		shstrtab.WriteByte(0)
	}
	shstrtabNameOff := uint32(shstrtab.Len())
	shstrtab.WriteString(".shstrtab")
	shstrtab.WriteByte(0)

	const ehdrSize = 64
	const shdrSize = 64
	numSections := uint16(len(sections) + 2)

	var body bytes.Buffer
	body.Write(make([]byte, ehdrSize))

	dataOffsets := make([]uint64, len(sections))
	for i, s := range sections {
		dataOffsets[i] = uint64(body.Len())
		body.Write(s.data)
	}
	shstrtabOff := uint64(body.Len())
	body.Write(shstrtab.Bytes())

	for body.Len()%8 != 0 {
		body.WriteByte(0)
	}
	shoff := uint64(body.Len())

	var shdrs bytes.Buffer
	writeShdr := func(name uint32, typ elf.SectionType, flags elf.SectionFlag, off, size uint64) {
		h := elf.Section64{
			Name:  name,
			Type:  uint32(typ),
			Flags: uint64(flags),
			Off:   off,
			Size:  size,
		}
		if err := binary.Write(&shdrs, binary.LittleEndian, h); err != nil {
			t.Fatal(err)
		}
	}
	writeShdr(0, elf.SHT_NULL, 0, 0, 0)
	for i, s := range sections {
		flags := elf.SectionFlag(0)
		if isTextSection(s.name) {
			flags = elf.SHF_ALLOC | elf.SHF_EXECINSTR
		}
		writeShdr(nameOff[i], elf.SHT_PROGBITS, flags, dataOffsets[i], uint64(len(s.data)))
	}
	writeShdr(shstrtabNameOff, elf.SHT_STRTAB, 0, shstrtabOff, uint64(shstrtab.Len()))
	body.Write(shdrs.Bytes())

	ehdr := elf.Header64{
		Ident: [elf.EI_NIDENT]byte{
			0x7f, 'E', 'L', 'F',
			byte(elf.ELFCLASS64),
			byte(elf.ELFDATA2LSB),
			byte(elf.EV_CURRENT),
		},
		Type:      uint16(elf.ET_REL),
		Machine:   uint16(elf.EM_X86_64),
		Version:   uint32(elf.EV_CURRENT),
		Shoff:     shoff,
		Ehsize:    ehdrSize,
		Shentsize: shdrSize,
		Shnum:     numSections,
		Shstrndx:  numSections - 1,
	}
	var ehdrBuf bytes.Buffer
	if err := binary.Write(&ehdrBuf, binary.LittleEndian, ehdr); err != nil {
		t.Fatal(err)
	}
	out := body.Bytes()
	copy(out[:ehdrSize], ehdrBuf.Bytes())
	return out
}

func buildSyntheticAr(members []arMember) []byte {
	var buf bytes.Buffer
	buf.WriteString(arMagic)
	var strtab bytes.Buffer
	longOffsets := make(map[int]int)
	for i, m := range members {
		if len(m.name)+1 > 16 {
			longOffsets[i] = strtab.Len()
			strtab.WriteString(m.name)
			strtab.WriteString("/\n")
		}
	}
	writeMember := func(nameField string, payload []byte) {
		hdr := fmt.Sprintf("%-16s%-12d%-6d%-6d%-8o%-10d`\n", nameField, 0, 0, 0, 0100644, len(payload))
		buf.WriteString(hdr)
		buf.Write(payload)
		if len(payload)%2 == 1 {
			buf.WriteByte('\n')
		}
	}
	if strtab.Len() > 0 {
		writeMember("//", strtab.Bytes())
	}
	for i, m := range members {
		if off, ok := longOffsets[i]; ok {
			writeMember(fmt.Sprintf("/%d", off), m.data)
		} else {
			writeMember(m.name+"/", m.data)
		}
	}
	return buf.Bytes()
}

func writeZipFile(t *testing.T, path, memberName string, data []byte) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create(memberName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

type fixturePaths struct {
	root     string
	modcache string
	zipDir   string
	manifest string
}

func setupFixture(t *testing.T, amd64Official, amd64Local, arm64Official, arm64Local []byte) fixturePaths {
	t.Helper()
	tmp := t.TempDir()
	root := filepath.Join(tmp, "repo")
	modcache := filepath.Join(tmp, "modcache")
	zipDir := filepath.Join(tmp, "zips")
	if err := os.MkdirAll(filepath.Join(root, "docs", "security"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(zipDir, 0o755); err != nil {
		t.Fatal(err)
	}

	const webgpuMod = "github.com/oliverbestmann/webgpu"
	const webgpuVer = "v1.38.1"
	const libsMod = "github.com/oliverbestmann/webgpu/libs-linux"
	const libsVer = "v0.0.0-20261112101129-823eab7d2391"

	goMod := fmt.Sprintf("module example.com/test\n\ngo 1.27.3\n\nrequire (\n\t%s %s\n\t%s %s // indirect\n)\n",
		webgpuMod, webgpuVer, libsMod, libsVer)
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}

	libsRoot := filepath.Join(modcache, filepath.FromSlash(libsMod)+"@"+libsVer)
	for _, tc := range []struct {
		arch string
		data []byte
	}{
		{"amd64", amd64Local},
		{"arm64", arm64Local},
	} {
		dir := filepath.Join(libsRoot, tc.arch)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "libwgpu_native.a"), tc.data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	amd64Zip := filepath.Join(zipDir, "wgpu-linux-x86_64-release.zip")
	arm64Zip := filepath.Join(zipDir, "wgpu-linux-aarch64-release.zip")
	writeZipFile(t, amd64Zip, "lib/libwgpu_native.a", amd64Official)
	writeZipFile(t, arm64Zip, "lib/libwgpu_native.a", arm64Official)

	amd64ZipSHA, err := sha256File(amd64Zip)
	if err != nil {
		t.Fatal(err)
	}
	arm64ZipSHA, err := sha256File(arm64Zip)
	if err != nil {
		t.Fatal(err)
	}

	m := provenanceManifest{
		WgpuNativeVersion:       "v29.0.1.1",
		WebgpuModule:            webgpuMod,
		WebgpuVersion:           webgpuVer,
		LibsLinuxModule:         libsMod,
		LibsLinuxVersion:        libsVer,
		AllowedStrippedSections: []string{".llvmbc", ".llvmcmd"},
		Targets: map[string]targetManifest{
			"amd64": {
				ReleaseZip:           "wgpu-linux-x86_64-release.zip",
				ReleaseZipSHA256:     amd64ZipSHA,
				OfficialArchivePath:  "lib/libwgpu_native.a",
				OfficialArchiveSHA:   sha256Bytes(amd64Official),
				LibsLinuxArchivePath: "amd64/libwgpu_native.a",
				LibsLinuxArchiveSHA:  sha256Bytes(amd64Local),
			},
			"arm64": {
				ReleaseZip:           "wgpu-linux-aarch64-release.zip",
				ReleaseZipSHA256:     arm64ZipSHA,
				OfficialArchivePath:  "lib/libwgpu_native.a",
				OfficialArchiveSHA:   sha256Bytes(arm64Official),
				LibsLinuxArchivePath: "arm64/libwgpu_native.a",
				LibsLinuxArchiveSHA:  sha256Bytes(arm64Local),
			},
		},
	}
	mBytes, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(root, "docs", "security", "wgpu-provenance.json")
	if err := os.WriteFile(manifestPath, mBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	return fixturePaths{root: root, modcache: modcache, zipDir: zipDir, manifest: manifestPath}
}

func TestWgpuverify_OfflineAndAuditPass(t *testing.T) {
	officialObj := buildSyntheticELF64(t, []syntheticSection{
		{name: ".text", data: []byte{0x90, 0xc3, 0x55, 0x48}},
		{name: ".text.hot", data: []byte{0x48, 0x89, 0xe5, 0xc3}},
		{name: ".rodata", data: []byte("wgpu")},
		{name: ".llvmbc", data: []byte("bitcode-payload")},
		{name: ".llvmcmd", data: []byte("-O2")},
	})
	strippedObj := buildSyntheticELF64(t, []syntheticSection{
		{name: ".text", data: []byte{0x90, 0xc3, 0x55, 0x48}},
		{name: ".text.hot", data: []byte{0x48, 0x89, 0xe5, 0xc3}},
		{name: ".rodata", data: []byte("wgpu")},
	})
	officialAr := buildSyntheticAr([]arMember{
		{name: "wgpu_native.very_long_object_member_name.rcgu.o", data: officialObj},
	})
	localAr := buildSyntheticAr([]arMember{
		{name: "wgpu_native.very_long_object_member_name.rcgu.o", data: strippedObj},
	})

	fx := setupFixture(t, officialAr, localAr, officialAr, localAr)

	var stdout, stderr bytes.Buffer
	if code := run([]string{"-root", fx.root, "-modcache", fx.modcache, "-mode", "offline"}, &stdout, &stderr); code != 0 {
		t.Fatalf("offline mode failed (code=%d): %s", code, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"-root", fx.root, "-modcache", fx.modcache, "-mode", "audit", "-zip-dir", fx.zipDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("audit mode failed (code=%d): %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "0 .text diffs") {
		t.Fatalf("unexpected audit stdout: %s", stdout.String())
	}
}

func TestWgpuverify_OfflineFailsOnHashMismatch(t *testing.T) {
	obj := buildSyntheticELF64(t, []syntheticSection{{name: ".text", data: []byte{0xc3}}})
	ar := buildSyntheticAr([]arMember{{name: "a.o", data: obj}})
	fx := setupFixture(t, ar, ar, ar, ar)

	arm64Path := filepath.Join(fx.modcache, "github.com/oliverbestmann/webgpu/libs-linux@v0.0.0-20261112101129-823eab7d2391", "arm64", "libwgpu_native.a")
	if err := os.WriteFile(arm64Path, append(ar, 0x00), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"-root", fx.root, "-modcache", fx.modcache, "-mode", "offline"}, &stdout, &stderr); code == 0 {
		t.Fatal("expected offline mode to fail on arm64 hash mismatch")
	}
	if !strings.Contains(stderr.String(), "SHA-256 mismatch") {
		t.Fatalf("expected SHA-256 mismatch error, got: %s", stderr.String())
	}
}

func TestWgpuverify_OfflineFailsOnStaleGoMod(t *testing.T) {
	obj := buildSyntheticELF64(t, []syntheticSection{{name: ".text", data: []byte{0xc3}}})
	ar := buildSyntheticAr([]arMember{{name: "a.o", data: obj}})
	fx := setupFixture(t, ar, ar, ar, ar)

	staleGoMod := "module example.com/test\n\ngo 1.27.3\n\nrequire (\n\tgithub.com/oliverbestmann/webgpu v1.39.0\n\tgithub.com/oliverbestmann/webgpu/libs-linux v0.0.0-20261112101129-823eab7d2391 // indirect\n)\n"
	if err := os.WriteFile(filepath.Join(fx.root, "go.mod"), []byte(staleGoMod), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"-root", fx.root, "-modcache", fx.modcache, "-mode", "offline"}, &stdout, &stderr); code == 0 {
		t.Fatal("expected offline mode to fail on stale go.mod")
	}
	if !strings.Contains(stderr.String(), "stale manifest") {
		t.Fatalf("expected stale manifest error, got: %s", stderr.String())
	}
}

func TestWgpuverify_AuditFailsOnModifiedTextByte(t *testing.T) {
	officialObj := buildSyntheticELF64(t, []syntheticSection{
		{name: ".text", data: []byte{0x90, 0xc3, 0x55, 0x48}},
		{name: ".llvmbc", data: []byte("bc")},
	})
	tamperedObj := buildSyntheticELF64(t, []syntheticSection{
		{name: ".text", data: []byte{0x90, 0xc3, 0x55, 0x49}},
	})
	officialAr := buildSyntheticAr([]arMember{{name: "a.o", data: officialObj}})
	tamperedAr := buildSyntheticAr([]arMember{{name: "a.o", data: tamperedObj}})

	fx := setupFixture(t, officialAr, tamperedAr, officialAr, officialAr)

	var stdout, stderr bytes.Buffer
	if code := run([]string{"-root", fx.root, "-modcache", fx.modcache, "-mode", "audit", "-zip-dir", fx.zipDir}, &stdout, &stderr); code == 0 {
		t.Fatal("expected audit mode to fail on modified .text byte")
	}
	if !strings.Contains(stderr.String(), `section ".text" bytes differ`) {
		t.Fatalf("expected .text diff error, got: %s", stderr.String())
	}
}

func TestWgpuverify_AuditFailsOnUnexpectedSectionChange(t *testing.T) {
	officialObj := buildSyntheticELF64(t, []syntheticSection{
		{name: ".text", data: []byte{0xc3}},
		{name: ".rodata", data: []byte("ok")},
	})
	missingRodata := buildSyntheticELF64(t, []syntheticSection{
		{name: ".text", data: []byte{0xc3}},
	})
	officialAr := buildSyntheticAr([]arMember{{name: "a.o", data: officialObj}})
	localAr := buildSyntheticAr([]arMember{{name: "a.o", data: missingRodata}})

	fx := setupFixture(t, officialAr, localAr, officialAr, officialAr)

	var stdout, stderr bytes.Buffer
	if code := run([]string{"-root", fx.root, "-modcache", fx.modcache, "-mode", "audit", "-zip-dir", fx.zipDir}, &stdout, &stderr); code == 0 {
		t.Fatal("expected audit mode to fail when disallowed section is removed")
	}
	if !strings.Contains(stderr.String(), `disallowed section ".rodata" removed`) {
		t.Fatalf("expected disallowed section error, got: %s", stderr.String())
	}
}

func TestWgpuverify_AuditFailsOnMemberMismatch(t *testing.T) {
	obj := buildSyntheticELF64(t, []syntheticSection{{name: ".text", data: []byte{0xc3}}})
	officialAr := buildSyntheticAr([]arMember{{name: "a.o", data: obj}})
	localAr := buildSyntheticAr([]arMember{{name: "b.o", data: obj}})

	fx := setupFixture(t, officialAr, localAr, officialAr, officialAr)

	var stdout, stderr bytes.Buffer
	if code := run([]string{"-root", fx.root, "-modcache", fx.modcache, "-mode", "audit", "-zip-dir", fx.zipDir}, &stdout, &stderr); code == 0 {
		t.Fatal("expected audit mode to fail on member name mismatch")
	}
	if !strings.Contains(stderr.String(), "name mismatch") {
		t.Fatalf("expected member name mismatch error, got: %s", stderr.String())
	}
}
