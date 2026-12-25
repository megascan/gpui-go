//go:build linux

package xcursor

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/render"
	"github.com/jezek/xgb/xproto"

	"github.com/megascan/gpui-go/platform/linux/x11/internal/xrm"
)

func sec026Stream(width, height uint32) []byte {
	var b bytes.Buffer
	le := func(vs ...uint32) {
		for _, v := range vs {
			_ = binary.Write(&b, binary.LittleEndian, v)
		}
	}
	le(0x72756358, 16, 1, 1, 0xfffd0002, 16, 28)
	le(36, 0xfffd0002, 16, 1, width, height, 0, 0, 0)
	return b.Bytes()
}

func validMinimalXcursor() []byte {
	var b bytes.Buffer
	b.WriteString("Xcur")
	le := func(vs ...uint32) {
		for _, v := range vs {
			_ = binary.Write(&b, binary.LittleEndian, v)
		}
	}
	le(16, 0x10000, 1)
	le(0xfffd0002, 1, 28)
	le(36, 0xfffd0002, 1, 1, 1, 1, 0, 0, 0)
	b.Write([]byte{0xff, 0xff, 0xff, 0xff})
	return b.Bytes()
}

func TestSecurity_SEC026_xcursor_allocation_from_header(t *testing.T) {
	data := sec026Stream(0x2000, 0x2000)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := ParseXcursorStream(bytes.NewReader(data))
	runtime.ReadMemStats(&after)
	if err == nil {
		t.Fatal("truncated image with a header larger than the file must fail")
	}
	if grown := after.TotalAlloc - before.TotalAlloc; grown > 16<<20 {
		t.Fatalf("parser allocated %d bytes for a %d-byte file", grown, len(data))
	}
}

func TestSecurity_ThemeAndIconNameValidation(t *testing.T) {
	root := t.TempDir()
	searchDir := filepath.Join(root, "icons")
	outsideTheme := filepath.Join(root, "outside")
	if err := os.MkdirAll(filepath.Join(outsideTheme, "cursors"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outsideTheme, "cursors", "left_ptr"), validMinimalXcursor(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(searchDir, "valid", "cursors"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(searchDir, "valid", "cursors", "left_ptr"), validMinimalXcursor(), 0o644); err != nil {
		t.Fatal(err)
	}

	invalidNames := []string{"", ".", "..", "../outside", "a/b", "a\\b", "a\x00b"}
	for _, bad := range invalidNames {
		theme := CursorTheme{theme: loadCursorThemeImpl(bad, []string{searchDir}), searchPaths: []string{searchDir}}
		if path, ok := theme.LoadIcon("left_ptr"); ok {
			t.Fatalf("invalid theme %q loaded icon %q", bad, path)
		}
	}

	validTheme := CursorTheme{theme: loadCursorThemeImpl("valid", []string{searchDir}), searchPaths: []string{searchDir}}
	if path, ok := validTheme.LoadIcon("left_ptr"); !ok || path != filepath.Join(searchDir, "valid", "cursors", "left_ptr") {
		t.Fatalf("valid theme failed to load left_ptr: %q, %v", path, ok)
	}
	for _, badIcon := range invalidNames {
		if path, ok := validTheme.LoadIcon(badIcon); ok {
			t.Fatalf("invalid icon %q loaded %q", badIcon, path)
		}
	}

	if err := os.MkdirAll(filepath.Join(searchDir, "evil_inherits"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(searchDir, "evil_inherits", "index.theme"), []byte("Inherits=../outside\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	evilTheme := CursorTheme{theme: loadCursorThemeImpl("evil_inherits", []string{searchDir}), searchPaths: []string{searchDir}}
	if path, ok := evilTheme.LoadIcon("left_ptr"); ok {
		t.Fatalf("traversal Inherits loaded %q", path)
	}
}

func TestSecurity_ThemeInheritDepthCap(t *testing.T) {
	dir := t.TempDir()
	total := maxThemeInheritDepth + 5
	for i := 0; i < total; i++ {
		themeDir := filepath.Join(dir, fmt.Sprintf("t%d", i))
		if err := os.MkdirAll(themeDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if i+1 < total {
			content := fmt.Sprintf("Inherits=t%d\n", i+1)
			if err := os.WriteFile(filepath.Join(themeDir, "index.theme"), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	deepCursors := filepath.Join(dir, fmt.Sprintf("t%d", total-1), "cursors")
	if err := os.MkdirAll(deepCursors, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(deepCursors, "left_ptr"), validMinimalXcursor(), 0o644); err != nil {
		t.Fatal(err)
	}

	tooDeep := CursorTheme{theme: loadCursorThemeImpl("t0", []string{dir}), searchPaths: []string{dir}}
	if path, ok := tooDeep.LoadIcon("left_ptr"); ok {
		t.Fatalf("inheritance chain exceeding depth cap loaded %q", path)
	}

	atCapStart := fmt.Sprintf("t%d", total-1-maxThemeInheritDepth)
	withinCap := CursorTheme{theme: loadCursorThemeImpl(atCapStart, []string{dir}), searchPaths: []string{dir}}
	if _, ok := withinCap.LoadIcon("left_ptr"); !ok {
		t.Fatalf("inheritance chain at depth cap %d failed to load", maxThemeInheritDepth)
	}
}

func TestSecurity_IndexThemeFifoAndSizeCap(t *testing.T) {
	dir := t.TempDir()

	fifoThemeDir := filepath.Join(dir, "fifo_theme")
	if err := os.MkdirAll(fifoThemeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fifoPath := filepath.Join(fifoThemeDir, "index.theme")
	if err := syscall.Mkfifo(fifoPath, 0o600); err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		if inh, ok := themeInherits(fifoPath); ok {
			t.Errorf("FIFO index.theme unexpectedly parsed %q", inh)
		}
		_ = loadCursorThemeImpl("fifo_theme", []string{dir})
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("reading FIFO index.theme blocked for more than 2s")
	}

	bigThemeDir := filepath.Join(dir, "big_theme")
	if err := os.MkdirAll(bigThemeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	bigPath := filepath.Join(bigThemeDir, "index.theme")
	payload := append([]byte("Inherits=parent\n"), bytes.Repeat([]byte("a"), maxIndexThemeBytes)...)
	if err := os.WriteFile(bigPath, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	if inh, ok := themeInherits(bigPath); ok {
		t.Fatalf("oversized index.theme unexpectedly returned Inherits=%q", inh)
	}
}

func TestSecurity_CursorFileOpenHardeningAndFallbacks(t *testing.T) {
	dir := t.TempDir()

	fifoCursor := filepath.Join(dir, "fifo_cursor")
	if err := syscall.Mkfifo(fifoCursor, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if f, ok := openRegularFile(fifoCursor); ok {
			_ = f.Close()
			t.Error("openRegularFile accepted a FIFO")
		}
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("openRegularFile blocked on FIFO for more than 2s")
	}

	searchDir := filepath.Join(dir, "icons")
	if err := os.MkdirAll(filepath.Join(searchDir, "default", "cursors"), 0o755); err != nil {
		t.Fatal(err)
	}
	defaultCursorPath := filepath.Join(searchDir, "default", "cursors", "left_ptr")
	if err := os.WriteFile(defaultCursorPath, validMinimalXcursor(), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XCURSOR_PATH", searchDir)

	cf, ok := openCursor("../outside", true, "left_ptr")
	if !ok || cf.isCore || cf.file == nil {
		t.Fatalf("invalid theme did not fall back to default theme: %+v, %v", cf, ok)
	}
	_ = cf.file.Close()

	coreFile, ok := findCursor("core", "left_ptr")
	if !ok || !coreFile.isCore {
		t.Fatalf("core cursor path was not preserved: %+v, %v", coreFile, ok)
	}
}

func setResourceManagerProp(t *testing.T, conn *xgb.Conn, root xproto.Window, value string) {
	t.Helper()
	err := xproto.ChangePropertyChecked(
		conn,
		xproto.PropModeReplace,
		root,
		xrm.AtomResourceManager,
		xrm.AtomString,
		8,
		uint32(len(value)),
		[]byte(value),
	).Check()
	if err != nil {
		t.Fatalf("ChangeProperty RESOURCE_MANAGER failed: %v", err)
	}
}

func loadResourceDatabaseForTest(t *testing.T, conn *xgb.Conn) *xrm.Database {
	t.Helper()
	root := xproto.Setup(conn).Roots[0].Root
	reply, err := xproto.GetProperty(conn, false, root, xrm.AtomResourceManager, xrm.AtomString, 0, xrm.GetResourceDatabaseLongLength).Reply()
	if err != nil {
		t.Fatalf("GetProperty RESOURCE_MANAGER failed: %v", err)
	}
	hostname, _ := os.Hostname()
	return xrm.NewFromDefault(reply.Format, reply.Value, hostname)
}

func TestSecurity_ResourceManagerX11CursorHardening(t *testing.T) {
	if os.Getenv("GPUI_TEST_DISPLAY") != "1" {
		t.Skip("set GPUI_TEST_DISPLAY=1 to run against a live X server")
	}
	conn, err := xgb.NewConn()
	if err != nil {
		t.Fatalf("xgb.NewConn failed: %v", err)
	}
	defer conn.Close()
	if err := render.Init(conn); err != nil {
		t.Fatalf("render.Init failed: %v", err)
	}
	screen := &xproto.Setup(conn).Roots[0]

	if orig, had := os.LookupEnv("XCURSOR_THEME"); had {
		_ = os.Unsetenv("XCURSOR_THEME")
		t.Cleanup(func() { _ = os.Setenv("XCURSOR_THEME", orig) })
	}

	root := t.TempDir()
	searchDir := filepath.Join(root, "icons")
	if err := os.MkdirAll(searchDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outsideTheme := filepath.Join(root, "outside")
	if err := os.MkdirAll(filepath.Join(outsideTheme, "cursors"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outsideTheme, "cursors", "left_ptr"), validMinimalXcursor(), 0o644); err != nil {
		t.Fatal(err)
	}
	fifoTheme := filepath.Join(searchDir, "fifo_theme")
	if err := os.MkdirAll(fifoTheme, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(fifoTheme, "index.theme"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("XCURSOR_PATH", searchDir)

	relTheme := "../outside"
	setResourceManagerProp(t, conn, screen.Root, fmt.Sprintf("Xcursor.theme: %s\n", relTheme))
	db := loadResourceDatabaseForTest(t, conn)
	handle, err := NewHandle(conn, screen, db)
	if err != nil {
		t.Fatalf("NewHandle failed: %v", err)
	}
	cursor1, err := handle.LoadCursor(conn, "left_ptr")
	if err != nil {
		t.Fatalf("LoadCursor returned unexpected error: %v", err)
	}
	if cursor1 != 0 {
		t.Fatalf("expected cursor1 == 0 for traversal theme %q, got %d", relTheme, cursor1)
	}

	setResourceManagerProp(t, conn, screen.Root, "Xcursor.theme: fifo_theme\n")
	db = loadResourceDatabaseForTest(t, conn)
	handle, err = NewHandle(conn, screen, db)
	if err != nil {
		t.Fatalf("NewHandle failed for fifo_theme: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		cursor2, loadErr := handle.LoadCursor(conn, "left_ptr")
		if loadErr != nil {
			t.Errorf("LoadCursor for fifo_theme returned error: %v", loadErr)
		}
		if cursor2 != 0 {
			t.Errorf("expected cursor2 == 0 for fifo_theme, got %d", cursor2)
		}
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("handle.LoadCursor blocked on FIFO index.theme for more than 2s")
	}
}
