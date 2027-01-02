// Command wgpuverify verifies the provenance of cached oliverbestmann/webgpu/libs-linux archives against a pinned manifest and official gfx-rs/wgpu-native releases.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const arMagic = "!<arch>\n"

type provenanceManifest struct {
	WgpuNativeVersion       string                    `json:"wgpu_native_version"`
	WebgpuModule            string                    `json:"webgpu_module"`
	WebgpuVersion           string                    `json:"webgpu_version"`
	LibsLinuxModule         string                    `json:"libs_linux_module"`
	LibsLinuxVersion        string                    `json:"libs_linux_version"`
	AllowedStrippedSections []string                  `json:"allowed_stripped_sections"`
	Targets                 map[string]targetManifest `json:"targets"`
}

type targetManifest struct {
	ReleaseZip           string `json:"release_zip"`
	ReleaseURL           string `json:"release_url"`
	ReleaseZipSHA256     string `json:"release_zip_sha256"`
	OfficialArchivePath  string `json:"official_archive_path"`
	OfficialArchiveSHA   string `json:"official_archive_sha256"`
	LibsLinuxArchivePath string `json:"libs_linux_archive_path"`
	LibsLinuxArchiveSHA  string `json:"libs_linux_archive_sha256"`
}

type arMember struct {
	name string
	data []byte
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("wgpuverify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "repository root")
	manifestPath := fs.String("manifest", "", "path to provenance manifest JSON (default <root>/docs/security/wgpu-provenance.json)")
	mode := fs.String("mode", "offline", "verification mode: offline or audit")
	modcache := fs.String("modcache", "", "path to GOMODCACHE (defaults to go env GOMODCACHE)")
	zipDir := fs.String("zip-dir", "", "optional directory containing pre-downloaded official release zips for audit mode")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *mode != "offline" && *mode != "audit" {
		fmt.Fprintf(stderr, "wgpuverify: unknown -mode %q (want offline or audit)\n", *mode)
		return 2
	}
	absRoot, err := filepath.Abs(*root)
	if err != nil {
		fmt.Fprintln(stderr, "wgpuverify:", err)
		return 2
	}
	mPath := *manifestPath
	if mPath == "" {
		mPath = filepath.Join(absRoot, "docs", "security", "wgpu-provenance.json")
	}
	manifest, err := loadManifest(mPath)
	if err != nil {
		fmt.Fprintln(stderr, "wgpuverify:", err)
		return 1
	}
	if err := verifyGoModPins(filepath.Join(absRoot, "go.mod"), manifest); err != nil {
		fmt.Fprintln(stderr, "wgpuverify:", err)
		return 1
	}
	cacheDir, err := resolveModCache(*modcache)
	if err != nil {
		fmt.Fprintln(stderr, "wgpuverify:", err)
		return 1
	}
	arches := sortedTargetKeys(manifest.Targets)
	if len(arches) == 0 {
		fmt.Fprintln(stderr, "wgpuverify: manifest has no targets")
		return 1
	}
	for _, arch := range arches {
		target := manifest.Targets[arch]
		localPath := filepath.Join(
			cacheDir,
			filepath.FromSlash(manifest.LibsLinuxModule)+"@"+manifest.LibsLinuxVersion,
			filepath.FromSlash(target.LibsLinuxArchivePath),
		)
		gotSHA, err := sha256File(localPath)
		if err != nil {
			fmt.Fprintf(stderr, "wgpuverify: %s: %v\n", arch, err)
			return 1
		}
		if !strings.EqualFold(gotSHA, target.LibsLinuxArchiveSHA) {
			fmt.Fprintf(stderr, "wgpuverify: %s: libs-linux archive SHA-256 mismatch:\n  file: %s\n  got:  %s\n  want: %s\n", arch, localPath, gotSHA, target.LibsLinuxArchiveSHA)
			return 1
		}
		fmt.Fprintf(stdout, "wgpuverify: %s offline sha256 ok (%s)\n", arch, gotSHA)

		if *mode == "audit" {
			members, err := auditTarget(arch, localPath, target, manifest.AllowedStrippedSections, *zipDir)
			if err != nil {
				fmt.Fprintf(stderr, "wgpuverify: %s audit failed: %v\n", arch, err)
				return 1
			}
			fmt.Fprintf(stdout, "wgpuverify: %s audit ok (%d ELF members, 0 .text diffs)\n", arch, members)
		}
	}
	return 0
}

func loadManifest(path string) (*provenanceManifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read manifest %s: %w", path, err)
	}
	var m provenanceManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parse manifest %s: %w", path, err)
	}
	if m.LibsLinuxModule == "" || m.LibsLinuxVersion == "" {
		return nil, errors.New("manifest missing libs_linux_module or libs_linux_version")
	}
	return &m, nil
}

func verifyGoModPins(goModPath string, m *provenanceManifest) error {
	data, err := os.ReadFile(goModPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", goModPath, err)
	}
	requires := parseGoModRequires(string(data))
	if m.WebgpuModule != "" && m.WebgpuVersion != "" {
		got, ok := requires[m.WebgpuModule]
		if !ok {
			return fmt.Errorf("%s does not require %s", goModPath, m.WebgpuModule)
		}
		if got != m.WebgpuVersion {
			return fmt.Errorf("stale manifest: go.mod pins %s %s, manifest expects %s", m.WebgpuModule, got, m.WebgpuVersion)
		}
	}
	got, ok := requires[m.LibsLinuxModule]
	if !ok {
		return fmt.Errorf("%s does not require %s", goModPath, m.LibsLinuxModule)
	}
	if got != m.LibsLinuxVersion {
		return fmt.Errorf("stale manifest: go.mod pins %s %s, manifest expects %s", m.LibsLinuxModule, got, m.LibsLinuxVersion)
	}
	return nil
}

func parseGoModRequires(content string) map[string]string {
	out := map[string]string{}
	inBlock := false
	for _, rawLine := range strings.Split(content, "\n") {
		line := rawLine
		if idx := strings.Index(line, "//"); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "require (") || line == "require(" {
			inBlock = true
			continue
		}
		if inBlock {
			if line == ")" {
				inBlock = false
				continue
			}
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				out[fields[0]] = fields[1]
			}
			continue
		}
		if rest, ok := strings.CutPrefix(line, "require "); ok {
			fields := strings.Fields(rest)
			if len(fields) >= 2 {
				out[fields[0]] = fields[1]
			}
		}
	}
	return out
}

func resolveModCache(override string) (string, error) {
	if override != "" {
		return override, nil
	}
	if env := os.Getenv("GOMODCACHE"); env != "" {
		return env, nil
	}
	out, err := exec.Command("go", "env", "GOMODCACHE").Output()
	if err != nil {
		return "", fmt.Errorf("resolve GOMODCACHE: %w", err)
	}
	dir := strings.TrimSpace(string(out))
	if dir == "" {
		return "", errors.New("GOMODCACHE is empty")
	}
	return dir, nil
}

func sortedTargetKeys(m map[string]targetManifest) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func sha256Bytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func auditTarget(arch, localArchivePath string, target targetManifest, allowedStripped []string, zipDir string) (int, error) {
	zipPath, cleanup, err := obtainReleaseZip(target, zipDir)
	if err != nil {
		return 0, err
	}
	if cleanup != nil {
		defer cleanup()
	}
	gotZipSHA, err := sha256File(zipPath)
	if err != nil {
		return 0, fmt.Errorf("hash release zip: %w", err)
	}
	if !strings.EqualFold(gotZipSHA, target.ReleaseZipSHA256) {
		return 0, fmt.Errorf("release zip %s SHA-256 mismatch: got %s, want %s", target.ReleaseZip, gotZipSHA, target.ReleaseZipSHA256)
	}
	officialBytes, err := readZipMember(zipPath, target.OfficialArchivePath)
	if err != nil {
		return 0, fmt.Errorf("extract %s from %s: %w", target.OfficialArchivePath, target.ReleaseZip, err)
	}
	gotOfficialSHA := sha256Bytes(officialBytes)
	if !strings.EqualFold(gotOfficialSHA, target.OfficialArchiveSHA) {
		return 0, fmt.Errorf("official archive %s SHA-256 mismatch: got %s, want %s", target.OfficialArchivePath, gotOfficialSHA, target.OfficialArchiveSHA)
	}
	localBytes, err := os.ReadFile(localArchivePath)
	if err != nil {
		return 0, fmt.Errorf("read local archive %s: %w", localArchivePath, err)
	}
	return compareArchives(officialBytes, localBytes, allowedStripped)
}

func obtainReleaseZip(target targetManifest, zipDir string) (string, func(), error) {
	if zipDir != "" {
		return filepath.Join(zipDir, target.ReleaseZip), nil, nil
	}
	if target.ReleaseURL == "" {
		return "", nil, fmt.Errorf("release_url is empty for %s", target.ReleaseZip)
	}
	resp, err := http.Get(target.ReleaseURL)
	if err != nil {
		return "", nil, fmt.Errorf("download %s: %w", target.ReleaseURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", nil, fmt.Errorf("download %s: unexpected HTTP status %s", target.ReleaseURL, resp.Status)
	}
	tmp, err := os.CreateTemp("", "wgpuverify-*.zip")
	if err != nil {
		return "", nil, err
	}
	tmpPath := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpPath) }
	if _, err := io.Copy(tmp, resp.Body); err != nil {
		_ = tmp.Close()
		cleanup()
		return "", nil, fmt.Errorf("write %s: %w", tmpPath, err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return "", nil, err
	}
	return tmpPath, cleanup, nil
}

func readZipMember(zipPath, memberPath string) ([]byte, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name == memberPath {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(rc)
		}
	}
	return nil, fmt.Errorf("member %q not found in %s", memberPath, zipPath)
}

func compareArchives(officialData, localData []byte, allowedStripped []string) (int, error) {
	officialMembers, err := parseArArchive(officialData)
	if err != nil {
		return 0, fmt.Errorf("parse official archive: %w", err)
	}
	localMembers, err := parseArArchive(localData)
	if err != nil {
		return 0, fmt.Errorf("parse libs-linux archive: %w", err)
	}
	if len(officialMembers) != len(localMembers) {
		return 0, fmt.Errorf("archive member count mismatch: official=%d libs-linux=%d", len(officialMembers), len(localMembers))
	}
	allowed := make(map[string]bool, len(allowedStripped))
	for _, name := range allowedStripped {
		allowed[name] = true
	}
	for i := range officialMembers {
		om := officialMembers[i]
		lm := localMembers[i]
		if om.name != lm.name {
			return 0, fmt.Errorf("member %d name mismatch: official=%q libs-linux=%q", i, om.name, lm.name)
		}
		if err := compareELFMembers(om.name, om.data, lm.data, allowed); err != nil {
			return 0, err
		}
	}
	return len(officialMembers), nil
}

func parseArArchive(data []byte) ([]arMember, error) {
	if len(data) < len(arMagic) || string(data[:len(arMagic)]) != arMagic {
		return nil, errors.New("invalid ar magic")
	}
	pos := len(arMagic)
	var strtab []byte
	var members []arMember
	for pos < len(data) {
		if pos+60 > len(data) {
			return nil, fmt.Errorf("truncated ar header at offset %d", pos)
		}
		hdr := data[pos : pos+60]
		if hdr[58] != '`' || hdr[59] != '\n' {
			return nil, fmt.Errorf("invalid ar header trailer at offset %d", pos)
		}
		rawName := strings.TrimRight(string(hdr[0:16]), " ")
		sizeStr := strings.TrimSpace(string(hdr[48:58]))
		size, err := strconv.ParseInt(sizeStr, 10, 64)
		if err != nil || size < 0 {
			return nil, fmt.Errorf("invalid ar member size %q at offset %d", sizeStr, pos)
		}
		pos += 60
		if pos+int(size) > len(data) {
			return nil, fmt.Errorf("truncated ar member %q at offset %d", rawName, pos)
		}
		body := data[pos : pos+int(size)]
		pos += int(size)
		if pos%2 == 1 {
			pos++
		}
		if rawName == "/" || rawName == "/SYM64/" {
			continue
		}
		if rawName == "//" {
			strtab = body
			continue
		}
		name, payload, err := resolveArName(rawName, body, strtab)
		if err != nil {
			return nil, err
		}
		members = append(members, arMember{name: name, data: payload})
	}
	return members, nil
}

func resolveArName(rawName string, body, strtab []byte) (string, []byte, error) {
	if rest, ok := strings.CutPrefix(rawName, "#1/"); ok {
		n, err := strconv.Atoi(rest)
		if err != nil || n < 0 || n > len(body) {
			return "", nil, fmt.Errorf("invalid BSD extended ar name %q", rawName)
		}
		name := strings.TrimRight(string(body[:n]), "\x00")
		return name, body[n:], nil
	}
	if rest, ok := strings.CutPrefix(rawName, "/"); ok {
		off, err := strconv.Atoi(rest)
		if err != nil || off < 0 || off >= len(strtab) {
			return "", nil, fmt.Errorf("invalid GNU extended ar name %q", rawName)
		}
		end := off
		for end < len(strtab) && strtab[end] != '\n' && strtab[end] != 0 {
			end++
		}
		name := strings.TrimSuffix(string(strtab[off:end]), "/")
		return name, body, nil
	}
	return strings.TrimSuffix(rawName, "/"), body, nil
}

func compareELFMembers(memberName string, officialData, localData []byte, allowedStripped map[string]bool) error {
	oe, err := elf.NewFile(bytes.NewReader(officialData))
	if err != nil {
		return fmt.Errorf("member %s: parse official ELF: %w", memberName, err)
	}
	defer oe.Close()
	le, err := elf.NewFile(bytes.NewReader(localData))
	if err != nil {
		return fmt.Errorf("member %s: parse libs-linux ELF: %w", memberName, err)
	}
	defer le.Close()

	officialSections := map[string][]*elf.Section{}
	for _, s := range oe.Sections {
		if s.Name == "" {
			continue
		}
		officialSections[s.Name] = append(officialSections[s.Name], s)
	}
	localSections := map[string][]*elf.Section{}
	for _, s := range le.Sections {
		if s.Name == "" {
			continue
		}
		localSections[s.Name] = append(localSections[s.Name], s)
	}

	for name := range localSections {
		if _, ok := officialSections[name]; !ok {
			return fmt.Errorf("member %s: unexpected extra section %q in libs-linux", memberName, name)
		}
	}

	for name, oList := range officialSections {
		lList, ok := localSections[name]
		if !ok {
			if !allowedStripped[name] {
				return fmt.Errorf("member %s: disallowed section %q removed in libs-linux", memberName, name)
			}
			continue
		}
		if len(oList) != len(lList) {
			return fmt.Errorf("member %s: section %q count mismatch: official=%d libs-linux=%d", memberName, name, len(oList), len(lList))
		}
		if isTextSection(name) {
			for i := range oList {
				ob, err := oList[i].Data()
				if err != nil {
					return fmt.Errorf("member %s: read official section %q: %w", memberName, name, err)
				}
				lb, err := lList[i].Data()
				if err != nil {
					return fmt.Errorf("member %s: read libs-linux section %q: %w", memberName, name, err)
				}
				if !bytes.Equal(ob, lb) {
					return fmt.Errorf("member %s: section %q bytes differ (official sha256=%s len=%d, libs-linux sha256=%s len=%d)",
						memberName, name, sha256Bytes(ob), len(ob), sha256Bytes(lb), len(lb))
				}
			}
		}
	}
	return nil
}

func isTextSection(name string) bool {
	return name == ".text" || strings.HasPrefix(name, ".text.")
}
