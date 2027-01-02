// Package urlcheck validates URLs and local paths before handing them to OS launchers.
package urlcheck

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var (
	defaultOpenURLSchemes = []string{"http", "https", "mailto"}
	reservedUnsafeSchemes = []string{"file", "javascript", "data", "vbscript", "smb"}
	mailtoAllowedFields   = []string{"to", "cc", "bcc", "subject", "body"}
)

func hasControlByte(s string) bool {
	for i := range len(s) {
		b := s[i]
		if b < 0x20 || b == 0x7f {
			return true
		}
	}
	return false
}

func isValidScheme(scheme string) bool {
	if scheme == "" {
		return false
	}
	if scheme[0] < 'a' || scheme[0] > 'z' {
		return false
	}
	for i := 1; i < len(scheme); i++ {
		b := scheme[i]
		if (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '+' || b == '-' || b == '.' {
			continue
		}
		return false
	}
	return true
}

func normalizeScheme(raw string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if !isValidScheme(s) || slices.Contains(reservedUnsafeSchemes, s) {
		return "", false
	}
	return s, true
}

// NormalizeAllowedSchemes trims whitespace, lowercases scheme names, validates RFC 3986 scheme
// syntax, rejects reserved unsafe schemes (file, javascript, data, vbscript, smb), deduplicates
// entries, and returns a defensive copy.
func NormalizeAllowedSchemes(schemes []string) []string {
	var normalized []string
	for _, raw := range schemes {
		s, ok := normalizeScheme(raw)
		if !ok || slices.Contains(normalized, s) {
			continue
		}
		normalized = append(normalized, s)
	}
	return normalized
}

func isAllowedScheme(scheme string, extraSchemes []string) bool {
	if slices.Contains(defaultOpenURLSchemes, scheme) {
		return true
	}
	if slices.Contains(reservedUnsafeSchemes, scheme) {
		return false
	}
	for _, extra := range extraSchemes {
		if normalized, ok := normalizeScheme(extra); ok && normalized == scheme {
			return true
		}
	}
	return false
}

// ValidateOpenURL validates raw against the http, https, mailto and optional extraSchemes
// allowlist, rejecting control characters and relative URLs and stripping unsafe mailto fields.
func ValidateOpenURL(raw string, extraSchemes ...string) (string, error) {
	if raw == "" {
		return "", errors.New("empty URL")
	}
	if hasControlByte(raw) {
		return "", fmt.Errorf("control character in URL: %q", raw)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if !parsed.IsAbs() {
		return "", fmt.Errorf("relative URL without a base: %q", raw)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if !isAllowedScheme(scheme, extraSchemes) {
		return "", fmt.Errorf("refusing to open URL with scheme %q: %q", parsed.Scheme, raw)
	}
	if (scheme == "http" || scheme == "https") && (parsed.Opaque != "" || parsed.Host == "") {
		return "", fmt.Errorf("missing host in %s URL: %q", scheme, raw)
	}
	if scheme == "mailto" {
		parsed.RawQuery = FilterMailtoQuery(parsed.RawQuery)
		if parsed.RawQuery == "" {
			parsed.ForceQuery = false
		}
	}
	return parsed.String(), nil
}

// FilterMailtoQuery keeps only safe mailto query parameters (to, cc, bcc, subject, body).
func FilterMailtoQuery(raw string) string {
	if raw == "" {
		return ""
	}
	var kept []string
	for field := range strings.SplitSeq(raw, "&") {
		key, _, _ := strings.Cut(field, "=")
		name, err := url.QueryUnescape(key)
		if err != nil {
			continue
		}
		if slices.Contains(mailtoAllowedFields, strings.ToLower(name)) {
			kept = append(kept, field)
		}
	}
	return strings.Join(kept, "&")
}

// ValidateLocalPath resolves raw to an existing local filesystem path, rejecting empty strings,
// control characters and URL-shaped relative strings.
func ValidateLocalPath(raw string) (string, error) {
	if raw == "" {
		return "", errors.New("empty path")
	}
	if hasControlByte(raw) {
		return "", fmt.Errorf("control character in path: %q", raw)
	}
	if !filepath.IsAbs(raw) {
		if scheme, _, found := strings.Cut(raw, ":"); found && !strings.Contains(scheme, "/") {
			return "", fmt.Errorf("refusing URL-shaped target %q", raw)
		}
		abs, err := filepath.Abs(raw)
		if err != nil {
			return "", err
		}
		raw = abs
	}
	if _, err := os.Stat(raw); err != nil {
		return "", err
	}
	return raw, nil
}

func isSlash(b byte) bool {
	return b == '\\' || b == '/'
}

func isASCIILetter(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

func isWindowsUNCOrDevicePath(p string) bool {
	if len(p) >= 2 && isSlash(p[0]) && isSlash(p[1]) {
		return true
	}
	if len(p) >= 3 && isSlash(p[0]) && p[1] == '?' && p[2] == '?' {
		return true
	}
	return false
}

// ValidateWindowsLocalPathSyntax checks raw for empty strings, control bytes, UNC or Win32/NT
// device prefixes, drive-relative paths and URL-shaped strings without touching the filesystem.
func ValidateWindowsLocalPathSyntax(raw string) error {
	if raw == "" {
		return errors.New("empty path")
	}
	if hasControlByte(raw) {
		return fmt.Errorf("control character in path: %q", raw)
	}
	if isWindowsUNCOrDevicePath(raw) {
		return fmt.Errorf("refusing UNC or device path %q", raw)
	}
	if colon := strings.IndexByte(raw, ':'); colon >= 0 {
		slash := strings.IndexAny(raw, `/\`)
		if slash < 0 || colon < slash {
			if !(colon == 1 && isASCIILetter(raw[0]) && len(raw) >= 3 && isSlash(raw[2])) {
				return fmt.Errorf("refusing URL-shaped or drive-relative Windows path %q", raw)
			}
		}
	}
	return nil
}

// ValidateWindowsLocalPath validates raw as an existing non-UNC local Windows path.
func ValidateWindowsLocalPath(raw string) (string, error) {
	if err := ValidateWindowsLocalPathSyntax(raw); err != nil {
		return "", err
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return "", err
	}
	if isWindowsUNCOrDevicePath(abs) || isWindowsUNCOrDevicePath(filepath.VolumeName(abs)) {
		return "", fmt.Errorf("refusing UNC or device path %q", abs)
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		if target, err := os.Readlink(abs); err == nil && isWindowsUNCOrDevicePath(target) {
			return "", fmt.Errorf("refusing UNC or device symlink target %q", target)
		}
	}
	if _, err := os.Stat(abs); err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		if isWindowsUNCOrDevicePath(resolved) || isWindowsUNCOrDevicePath(filepath.VolumeName(resolved)) {
			return "", fmt.Errorf("refusing UNC or device symlink target %q", resolved)
		}
	}
	return abs, nil
}
