package shaderparity

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

//go:embed patches/*.patch
var patchFS embed.FS

// Patch describes a registered unified diff applied on top of an upstream shader.
type Patch struct {
	// File is the patch filename under internal/shaderparity/patches/.
	File string
	// DeviationID is the parity deviation identifier registered in docs/port/parity/.
	DeviationID string
	// Summary briefly describes the local shader change.
	Summary string
}

// Entry declares the upstream and local verification metadata for one shader file.
type Entry struct {
	// LocalPath is the repository-relative slash path to the committed shader.
	LocalPath string
	// UpstreamPath is the _ref/-relative slash path to the upstream shader.
	UpstreamPath string
	// UpstreamSHA256 is the lowercase hex SHA-256 digest of the pinned upstream shader.
	UpstreamSHA256 string
	// LocalSHA256 is the lowercase hex SHA-256 digest of the expected local shader.
	LocalSHA256 string
	// Patches is the ordered list of patches applied to the upstream shader to produce the local shader.
	Patches []Patch
}

var manifestEntries = []Entry{
	{
		LocalPath:      "render/wgpu/shaders/shaders.wgsl",
		UpstreamPath:   "gpui_wgpu/src/shaders.wgsl",
		UpstreamSHA256: "f317ef559b84966b989ca624b20544cfacc3a7406a2c24c31d955059d8281e92",
		LocalSHA256:    "392dd97df8b0e73592e90b21de751144158c23e41593f7194cba9e9195b71728",
		Patches: []Patch{
			{
				File:        "shaders.wgsl-01-shadowclip.patch",
				DeviationID: "D-SHADOWCLIP",
				Summary:     "Cut drop shadows out of the element border box when shadow.inset == 2",
			},
			{
				File:        "shaders.wgsl-02-defaultaa.patch",
				DeviationID: "D-DEFAULTAA",
				Summary:     "Add edge_coverage and per-primitive aliased opt-out flags",
			},
		},
	},
	{
		LocalPath:      "render/wgpu/shaders/shaders_storage.wgsl",
		UpstreamPath:   "gpui_wgpu/src/shaders_storage.wgsl",
		UpstreamSHA256: "3a746a8291cfffc4da6023796ed4c6606474824d83b63014a4ef415d67fdd3cf",
		LocalSHA256:    "3a746a8291cfffc4da6023796ed4c6606474824d83b63014a4ef415d67fdd3cf",
	},
	{
		LocalPath:      "render/wgpu/shaders/shaders_webgl.wgsl",
		UpstreamPath:   "gpui_wgpu/src/shaders_webgl.wgsl",
		UpstreamSHA256: "65e3727f171445cfdab6ebc4ff312ed768ec353e1cfc9b7160bd26b2c1712d88",
		LocalSHA256:    "65e3727f171445cfdab6ebc4ff312ed768ec353e1cfc9b7160bd26b2c1712d88",
	},
	{
		LocalPath:      "render/wgpu/shaders/shaders_subpixel.wgsl",
		UpstreamPath:   "gpui_wgpu/src/shaders_subpixel.wgsl",
		UpstreamSHA256: "823df95d11a73c4923e04eba01b0b1abba0613aec0afcc94e317438d5019dc60",
		LocalSHA256:    "823df95d11a73c4923e04eba01b0b1abba0613aec0afcc94e317438d5019dc60",
	},
	{
		LocalPath:      "platform/apple/shaders.metal",
		UpstreamPath:   "gpui_apple/src/shaders.metal",
		UpstreamSHA256: "bb86d60f6e04c4ecf0994da41a9dfa4eb169679c6c93482b08fc956a28c292ec",
		LocalSHA256:    "422e70f24689d2f0af0ef799bf0144ba26f3aba7c2888e4ece40275dcac06ffe",
		Patches: []Patch{
			{
				File:        "shaders.metal-01-shadowclip.patch",
				DeviationID: "D-SHADOWCLIP",
				Summary:     "Cut drop shadows out of the element border box when shadow.inset == 2",
			},
			{
				File:        "shaders.metal-02-defaultaa.patch",
				DeviationID: "D-DEFAULTAA",
				Summary:     "Add edge_coverage and per-primitive aliased opt-out flags",
			},
			{
				File:        "shaders.metal-03-metal-aliased.patch",
				DeviationID: "D-DEFAULTAA",
				Summary:     "Rename Metal .pad field accesses to .aliased to match Go scene structs",
			},
		},
	},
	{
		LocalPath:      "platform/windows/shaders.hlsl",
		UpstreamPath:   "gpui_windows/src/shaders.hlsl",
		UpstreamSHA256: "fbfce2de66d9f28316e0ee91ea4d7af73055540d242804bab613ef2daa8d1588",
		LocalSHA256:    "06a67a456cc23748474f9a972f940d867517792a2b5244756294caf56e0afaae",
		Patches: []Patch{
			{
				File:        "shaders.hlsl-01-shadowclip.patch",
				DeviationID: "D-SHADOWCLIP",
				Summary:     "Cut drop shadows out of the element border box when shadow.inset == 2",
			},
			{
				File:        "shaders.hlsl-02-defaultaa.patch",
				DeviationID: "D-DEFAULTAA",
				Summary:     "Add edge_coverage and per-primitive aliased opt-out flags",
			},
		},
	},
	{
		LocalPath:      "platform/windows/alpha_correction.hlsl",
		UpstreamPath:   "gpui_windows/src/alpha_correction.hlsl",
		UpstreamSHA256: "d37b106f1266b40a0e17478455dfaac1205214f597e23fbd0a26455c49806bf4",
		LocalSHA256:    "d37b106f1266b40a0e17478455dfaac1205214f597e23fbd0a26455c49806bf4",
	},
}

// Manifest returns a copy of all declared shader parity entries.
func Manifest() []Entry {
	out := make([]Entry, len(manifestEntries))
	for i, e := range manifestEntries {
		if len(e.Patches) > 0 {
			e.Patches = append([]Patch(nil), e.Patches...)
		}
		out[i] = e
	}
	return out
}

// Lookup finds a manifest entry by its repository-relative LocalPath.
func Lookup(localPath string) (Entry, bool) {
	norm := filepath.ToSlash(localPath)
	for _, e := range manifestEntries {
		if e.LocalPath == norm {
			if len(e.Patches) > 0 {
				e.Patches = append([]Patch(nil), e.Patches...)
			}
			return e, true
		}
	}
	return Entry{}, false
}

// PatchBytes returns the raw bytes of an embedded patch file by filename.
func PatchBytes(filename string) ([]byte, error) {
	data, err := patchFS.ReadFile(path.Join("patches", filename))
	if err != nil {
		return nil, fmt.Errorf("read embedded patch %q: %w", filename, err)
	}
	return data, nil
}

// EmbeddedPatchFiles returns the sorted filenames of all embedded patch files.
func EmbeddedPatchFiles() ([]string, error) {
	entries, err := fs.ReadDir(patchFS, "patches")
	if err != nil {
		return nil, fmt.Errorf("read embedded patches dir: %w", err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// VerifyBytes checks embedded or in-memory shader bytes against the manifest entry for localPath.
// When <repoRoot>/_ref exists, it also verifies the upstream hash, applies registered patches in memory,
// and confirms the patched output matches got byte-for-byte.
func VerifyBytes(repoRoot, localPath string, got []byte) error {
	entry, ok := Lookup(localPath)
	if !ok {
		return fmt.Errorf("shader %q is not declared in shaderparity manifest", localPath)
	}
	return verifyEntryBytes(repoRoot, entry, got)
}

// VerifyFile reads the committed shader file under repoRoot and verifies it against entry.
func VerifyFile(repoRoot string, entry Entry) error {
	fullPath := filepath.Join(repoRoot, filepath.FromSlash(entry.LocalPath))
	got, err := os.ReadFile(fullPath)
	if err != nil {
		return fmt.Errorf("read shader %s: %w", entry.LocalPath, err)
	}
	return verifyEntryBytes(repoRoot, entry, got)
}

// VerifyAll verifies every shader declared in the manifest under repoRoot.
func VerifyAll(repoRoot string) error {
	var errs []error
	for _, entry := range manifestEntries {
		if err := VerifyFile(repoRoot, entry); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func verifyEntryBytes(repoRoot string, entry Entry, got []byte) error {
	if len(entry.Patches) == 0 && entry.UpstreamSHA256 != entry.LocalSHA256 {
		return fmt.Errorf("%s: unmodified shader has differing upstream (%s) and local (%s) hashes", entry.LocalPath, entry.UpstreamSHA256, entry.LocalSHA256)
	}
	if len(entry.Patches) > 0 && entry.UpstreamSHA256 == entry.LocalSHA256 {
		return fmt.Errorf("%s: patched shader has identical upstream and local hash (%s)", entry.LocalPath, entry.LocalSHA256)
	}

	gotHash := sha256Hex(got)
	if gotHash != entry.LocalSHA256 {
		return fmt.Errorf("%s: local sha256 mismatch: got %s, want %s (deviations: %s)", entry.LocalPath, gotHash, entry.LocalSHA256, formatDeviations(entry.Patches))
	}

	refRoot := filepath.Join(repoRoot, "_ref")
	if _, err := os.Stat(refRoot); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("%s: stat _ref: %w", entry.LocalPath, err)
	}

	upstreamFile := filepath.Join(refRoot, filepath.FromSlash(entry.UpstreamPath))
	upstreamBytes, err := os.ReadFile(upstreamFile)
	if err != nil {
		return fmt.Errorf("%s: read upstream _ref/%s: %w", entry.LocalPath, entry.UpstreamPath, err)
	}

	upstreamHash := sha256Hex(upstreamBytes)
	if upstreamHash != entry.UpstreamSHA256 {
		return fmt.Errorf("%s: upstream _ref/%s sha256 mismatch: got %s, want %s", entry.LocalPath, entry.UpstreamPath, upstreamHash, entry.UpstreamSHA256)
	}

	patched := upstreamBytes
	for _, p := range entry.Patches {
		patchData, err := PatchBytes(p.File)
		if err != nil {
			return fmt.Errorf("%s (%s): %w", entry.LocalPath, p.DeviationID, err)
		}
		patched, err = ApplyUnifiedDiff(patched, patchData)
		if err != nil {
			return fmt.Errorf("%s: apply patch %s (%s): %w", entry.LocalPath, p.File, p.DeviationID, err)
		}
	}

	if !bytes.Equal(patched, got) {
		return fmt.Errorf("%s: patched upstream output differs from local shader (patched sha256 %s, local sha256 %s, first diff at %s, deviations: %s)",
			entry.LocalPath, sha256Hex(patched), gotHash, firstDiffLine(patched, got), formatDeviations(entry.Patches))
	}
	return nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func formatDeviations(patches []Patch) string {
	if len(patches) == 0 {
		return "none"
	}
	seen := map[string]bool{}
	var ids []string
	for _, p := range patches {
		if !seen[p.DeviationID] {
			seen[p.DeviationID] = true
			ids = append(ids, p.DeviationID)
		}
	}
	return strings.Join(ids, ", ")
}

func firstDiffLine(a, b []byte) string {
	al := strings.Split(string(a), "\n")
	bl := strings.Split(string(b), "\n")
	n := min(len(al), len(bl))
	for i := range n {
		if al[i] != bl[i] {
			return fmt.Sprintf("line %d", i+1)
		}
	}
	return fmt.Sprintf("line %d (length %d vs %d)", n+1, len(al), len(bl))
}
