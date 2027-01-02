// Command winmanifestgen compiles a Windows application manifest XML file into deterministic
// COFF resource objects (.syso) for amd64, arm64, and 386 without external tools.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

const (
	machineAMD64 = 0x8664
	machineARM64 = 0xaa64
	machine386   = 0x014c

	relocAMD64Addr32NB = 0x0003
	relocARM64Addr32NB = 0x0002
	reloc386Dir32NB    = 0x0007

	coffChar32BitMachine = 0x0100
	scnInitializedRead   = 0x40000040

	rtManifest = 24
	manifestID = 1
	langEnUS   = 0x0409

	symClassStatic = 3
	symSecAbsolute = -1
)

type target struct {
	arch      string
	machine   uint16
	relocType uint16
}

var targets = []target{
	{arch: "amd64", machine: machineAMD64, relocType: relocAMD64Addr32NB},
	{arch: "arm64", machine: machineARM64, relocType: relocARM64Addr32NB},
	{arch: "386", machine: machine386, relocType: reloc386Dir32NB},
}

func main() {
	manifest := flag.String("manifest", "gpui.manifest.xml", "input Windows manifest XML file")
	out := flag.String("out", ".", "output directory for .syso files")
	flag.Parse()
	if err := run(*manifest, *out); err != nil {
		fmt.Fprintf(os.Stderr, "winmanifestgen: %v\n", err)
		os.Exit(1)
	}
}

func run(manifestPath, outDir string) error {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", manifestPath, err)
	}
	if len(data) == 0 {
		return fmt.Errorf("%s is empty", manifestPath)
	}
	for _, t := range targets {
		obj := buildCOFF(t.machine, t.relocType, data)
		outPath := filepath.Join(outDir, fmt.Sprintf("rsrc_windows_%s.syso", t.arch))
		if err := os.WriteFile(outPath, obj, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", outPath, err)
		}
	}
	return nil
}

func buildCOFF(machine, relocType uint16, manifest []byte) []byte {
	const (
		coffHeaderSize = 20
		secHeaderSize  = 40
		numSections    = 2
		rsrc01Size     = 88
		relocSize      = 10
		rsrc01Offset   = coffHeaderSize + numSections*secHeaderSize
		relocOffset    = rsrc01Offset + rsrc01Size
		rsrc02Offset   = (relocOffset + relocSize + 3) &^ 3
		numSymbols     = 6
	)
	alignedDataSize := uint32((len(manifest) + 7) &^ 7)
	symTableOffset := uint32(rsrc02Offset) + alignedDataSize

	var buf bytes.Buffer
	writeU16 := func(v uint16) { _ = binary.Write(&buf, binary.LittleEndian, v) }
	writeU32 := func(v uint32) { _ = binary.Write(&buf, binary.LittleEndian, v) }
	writeI16 := func(v int16) { _ = binary.Write(&buf, binary.LittleEndian, v) }

	writeU16(machine)
	writeU16(numSections)
	writeU32(0)
	writeU32(symTableOffset)
	writeU32(numSymbols)
	writeU16(0)
	writeU16(coffChar32BitMachine)

	buf.WriteString(".rsrc$01")
	writeU32(0)
	writeU32(0)
	writeU32(rsrc01Size)
	writeU32(rsrc01Offset)
	writeU32(relocOffset)
	writeU32(0)
	writeU16(1)
	writeU16(0)
	writeU32(scnInitializedRead)

	buf.WriteString(".rsrc$02")
	writeU32(0)
	writeU32(0)
	writeU32(alignedDataSize)
	writeU32(rsrc02Offset)
	writeU32(0)
	writeU32(0)
	writeU16(0)
	writeU16(0)
	writeU32(scnInitializedRead)

	writeResourceDir := func(id uint32, offset uint32) {
		writeU32(0)
		writeU32(0)
		writeU16(0)
		writeU16(0)
		writeU16(0)
		writeU16(1)
		writeU32(id)
		writeU32(offset)
	}
	writeResourceDir(rtManifest, 0x80000018)
	writeResourceDir(manifestID, 0x80000030)
	writeResourceDir(langEnUS, 0x00000048)

	writeU32(0)
	writeU32(uint32(len(manifest)))
	writeU32(0)
	writeU32(0)

	writeU32(0x48)
	writeU32(5)
	writeU16(relocType)

	for buf.Len() < rsrc02Offset {
		buf.WriteByte(0)
	}

	buf.Write(manifest)
	for uint32(buf.Len()-rsrc02Offset) < alignedDataSize {
		buf.WriteByte(0)
	}

	writeSym := func(name string, value uint32, section int16, numAux uint8) {
		var raw [8]byte
		copy(raw[:], name)
		buf.Write(raw[:])
		writeU32(value)
		writeI16(section)
		writeU16(0)
		buf.WriteByte(symClassStatic)
		buf.WriteByte(numAux)
	}
	writeAuxSection := func(length uint32, numRelocs uint16) {
		writeU32(length)
		writeU16(numRelocs)
		writeU16(0)
		writeU32(0)
		writeU16(0)
		writeU32(0)
	}

	writeSym("@feat.00", 0x11, symSecAbsolute, 0)
	writeSym(".rsrc$01", 0, 1, 1)
	writeAuxSection(rsrc01Size, 1)
	writeSym(".rsrc$02", 0, 2, 1)
	writeAuxSection(alignedDataSize, 0)
	writeSym("$R000000", 0, 2, 0)

	writeU32(0)

	return buf.Bytes()
}
