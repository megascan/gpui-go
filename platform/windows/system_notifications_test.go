//go:build windows

package windows

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/megascan/gpui-go/internal/win/com"
	"github.com/megascan/gpui-go/internal/win/wintest"
)

func TestSystemNotifications_TagHashMatchesDefaultHasher(t *testing.T) {
	for _, tc := range []struct {
		tag  string
		want uint64
	}{
		{"", 0x30406ea523c53def},
		{"tag", 0x3344c74822e37db7},
		{"a-much-longer-notification-tag-value", 0x455d1819a108c6a0},
	} {
		if got := hashString(tc.tag); got != tc.want {
			t.Errorf("hashString(%q) = %016x, want %016x", tc.tag, got, tc.want)
		}
	}
}

func TestSystemNotifications_StartMenuShortcutPath(t *testing.T) {
	programsDir := `C:\Users\dev\AppData\Roaming\Microsoft\Windows\Start Menu\Programs`
	for _, tc := range []struct {
		name string
		app  string
		id   string
		want string
	}{
		{
			name: "display name",
			app:  "GPUI Notifications",
			id:   "dev.zed.gpui.system-notifications",
			want: filepath.Join(programsDir, "GPUI Notifications.lnk"),
		},
		{
			name: "fallback to identifier",
			app:  "   ",
			id:   "dev.zed.gpui.system-notifications",
			want: filepath.Join(programsDir, "dev.zed.gpui.system-notifications.lnk"),
		},
		{
			name: "path traversal and forbidden chars sanitized",
			app:  `..\evil/app:name*?"<>|`,
			id:   "dev.zed.gpui.test",
			want: filepath.Join(programsDir, "_evil_app_name______.lnk"),
		},
		{
			name: "reserved device name prefixed",
			app:  "CON",
			id:   "dev.zed.gpui.test",
			want: filepath.Join(programsDir, "_CON.lnk"),
		},
		{
			name: "empty falls back to default",
			app:  "...",
			id:   "",
			want: filepath.Join(programsDir, "GPUI App.lnk"),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := startMenuShortcutPath(programsDir, tc.app, tc.id)
			if err != nil {
				t.Fatalf("startMenuShortcutPath error: %v", err)
			}
			if got != tc.want {
				t.Errorf("startMenuShortcutPath = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSystemNotifications_EnsureStartMenuShortcut(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := com.CoInitializeEx(com.COINIT_APARTMENTTHREADED); err != nil && err != com.RPC_E_CHANGED_MODE {
		t.Fatalf("CoInitializeEx: %v", err)
	}
	defer com.CoUninitialize()

	programsDir := t.TempDir()
	exePath, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	if err := ensureStartMenuShortcut(programsDir, exePath, "dev.zed.gpui.test-toast", "GPUI Test Toast"); err != nil {
		wintest.SkipIfWineNotImpl(t, err, "Start Menu shortcut creation")
		t.Fatalf("ensureStartMenuShortcut: %v", err)
	}
	shortcutPath := filepath.Join(programsDir, "GPUI Test Toast.lnk")
	info, err := os.Stat(shortcutPath)
	if err != nil {
		t.Fatalf("expected shortcut at %q: %v", shortcutPath, err)
	}
	if info.Size() == 0 {
		t.Fatalf("shortcut at %q is empty", shortcutPath)
	}
}
