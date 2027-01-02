//go:build ios

package ios

import (
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/megascan/gpui-go/internal/urlcheck"
)

type securityLogWriter func([]byte) (int, error)

func (f securityLogWriter) Write(p []byte) (int, error) { return f(p) }

func captureSecurityLogs(t *testing.T) *[]string {
	t.Helper()
	var mu sync.Mutex
	var lines []string
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(securityLogWriter(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, string(p))
		return len(p), nil
	}), nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &lines
}

func TestSecurity_SEC018_OpenURLRefusesNonWebSchemes(t *testing.T) {
	logs := captureSecurityLogs(t)
	var p IosPlatform
	for _, raw := range []string{
		"",
		"file:///etc/passwd",
		"FILE:///etc/passwd",
		"smb://127.0.0.1/share",
		"javascript:alert(1)",
		"tel:+15551234",
		"http:-x",
		"https://example.invalid/\x00",
	} {
		before := len(*logs)
		p.OpenURL(raw)
		if len(*logs) == before {
			t.Errorf("OpenURL(%q) logged no rejection error", raw)
		}
	}
}

func TestSecurity_OpenURLAllowedCustomSchemes(t *testing.T) {
	logs := captureSecurityLogs(t)
	var p IosPlatform
	input := []string{" ZED ", "file", "javascript", "1bad"}
	p.SetAllowedURLSchemes(input)
	input[0] = "mutated"

	if len(p.allowedURLSchemes) != 1 || p.allowedURLSchemes[0] != "zed" {
		t.Fatalf("allowedURLSchemes = %q, want [zed]", p.allowedURLSchemes)
	}
	got, err := urlcheck.ValidateOpenURL("zed://file/tmp/a", p.allowedURLSchemes...)
	if err != nil || got != "zed://file/tmp/a" {
		t.Fatalf("ValidateOpenURL(zed://file/tmp/a) = %q, %v; want zed://file/tmp/a", got, err)
	}
	if strings.HasPrefix(got, "https://") || strings.HasPrefix(got, "http://") {
		t.Fatalf("custom scheme URL %q unexpectedly matched Safari http(s) prefix", got)
	}
	for _, blocked := range []string{"other://blocked", "file:///etc/passwd", "javascript:alert(1)"} {
		before := len(*logs)
		p.OpenURL(blocked)
		if len(*logs) == before {
			t.Errorf("OpenURL(%q) logged no rejection error", blocked)
		}
	}
}
