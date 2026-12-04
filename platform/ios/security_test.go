//go:build ios

package ios

import (
	"log/slog"
	"sync"
	"testing"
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
