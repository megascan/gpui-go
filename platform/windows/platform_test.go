//go:build windows

package windows

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"sync"
	"testing"
	"unicode/utf16"
	"unsafe"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/internal/win/win32"
	"github.com/megascan/gpui-go/scheduler"
	xwin "golang.org/x/sys/windows"
)

func TestPlatform_ReadCredentialWithUsername(t *testing.T) {
	username, password := roundTripCredential(t, gpui.Some("alice"), []byte("secret"))
	if username != "alice" || string(password) != "secret" {
		t.Fatalf("got (%q, %q)", username, password)
	}
}

func TestPlatform_ReadCredentialWithoutUsername(t *testing.T) {
	username, password := roundTripCredential(t, gpui.None[string](), []byte("secret"))
	if username != "" || string(password) != "secret" {
		t.Fatalf("got (%q, %q)", username, password)
	}
}

func roundTripCredential(t *testing.T, username gpui.Option[string], secret []byte) (string, []byte) {
	t.Helper()
	targetName := append(utf16.Encode([]rune(fmt.Sprintf("zed-test-%d-%s", os.Getpid(), username.UnwrapOrDefault()))), 0)
	var usernameUTF16 []uint16
	if name, ok := username.Get(); ok {
		usernameUTF16 = append(utf16.Encode([]rune(name)), 0)
	}
	secret = append([]byte(nil), secret...)
	credential := win32.CREDENTIALW{
		Type:               win32.CRED_TYPE_GENERIC,
		TargetName:         &targetName[0],
		CredentialBlobSize: uint32(len(secret)),
		CredentialBlob:     &secret[0],
		Persist:            win32.CRED_PERSIST_SESSION,
	}
	if len(usernameUTF16) > 0 {
		credential.UserName = &usernameUTF16[0]
	}
	if err := win32.CredWriteW(&credential, 0); err != nil {
		t.Fatal(err)
	}
	credentials, err := win32.CredReadW(&targetName[0], win32.CRED_TYPE_GENERIC, 0)
	if err != nil {
		t.Fatal(err)
	}
	gotUsername, gotPassword, resultErr := usernameAndPassword(credentials)
	win32.CredFree(unsafe.Pointer(credentials))
	if err := win32.CredDeleteW(&targetName[0], win32.CRED_TYPE_GENERIC, 0); err != nil {
		t.Fatal(err)
	}
	if resultErr != nil {
		t.Fatal(resultErr)
	}
	return gotUsername, gotPassword
}

func TestPlatform_EncodeRestartArguments(t *testing.T) {
	if got := encodeRestartArguments(nil); got != "" {
		t.Fatalf("empty: %q", got)
	}
	if got, want := encodeRestartArguments([]string{"--user-data-dir", `C:\Zed Data`}), `"--user-data-dir" "C:\Zed Data"`; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got, want := encodeRestartArguments([]string{`C:\`}), `"C:\\"`; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func parseWindowsCommandLine(t *testing.T, args string) []string {
	t.Helper()
	cmdLine := "gpui.exe"
	if args != "" {
		cmdLine += " " + args
	}
	cmdPtr, err := xwin.UTF16PtrFromString(cmdLine)
	if err != nil {
		t.Fatalf("UTF16PtrFromString(%q): %v", cmdLine, err)
	}
	var argc int32
	argv, err := xwin.CommandLineToArgv(cmdPtr, &argc)
	if err != nil {
		t.Fatalf("CommandLineToArgv(%q): %v", cmdLine, err)
	}
	defer func() {
		_, _ = xwin.LocalFree(xwin.Handle(unsafe.Pointer(argv)))
	}()
	out := make([]string, 0, max(0, int(argc)-1))
	for i := int32(1); i < argc; i++ {
		out = append(out, xwin.UTF16PtrToString(&argv[i][0]))
	}
	return out
}

func TestPlatform_RecentFolderArguments(t *testing.T) {
	cases := []struct {
		name        string
		folderPath  []string
		wantEncoded string
		wantParsed  []string
	}{
		{
			name:        "nil",
			folderPath:  nil,
			wantEncoded: "",
			wantParsed:  []string{},
		},
		{
			name:        "empty slice",
			folderPath:  []string{},
			wantEncoded: "",
			wantParsed:  []string{},
		},
		{
			name:        "empty argument",
			folderPath:  []string{""},
			wantEncoded: `""`,
			wantParsed:  []string{""},
		},
		{
			name:        "drive root with flag-like sibling",
			folderPath:  []string{`C:\`, `dir --gpui-canary-flag`},
			wantEncoded: `"C:\\" "dir --gpui-canary-flag"`,
			wantParsed:  []string{`C:\`, `dir --gpui-canary-flag`},
		},
		{
			name:        "multiple trailing backslashes",
			folderPath:  []string{`C:\work\\\`, `D:\a\\`},
			wantEncoded: `"C:\work\\\\\\" "D:\a\\\\"`,
			wantParsed:  []string{`C:\work\\\`, `D:\a\\`},
		},
		{
			name:        "embedded double quotes and preceding backslashes",
			folderPath:  []string{`C:\a"b`, `C:\a\"b`, `C:\a\\"b`},
			wantEncoded: `"C:\a\"b" "C:\a\\\"b" "C:\a\\\\\"b"`,
			wantParsed:  []string{`C:\a"b`, `C:\a\"b`, `C:\a\\"b`},
		},
		{
			name:        "paths with spaces",
			folderPath:  []string{`C:\Program Files\Zed`, `D:\My Projects\demo --flag`},
			wantEncoded: `"C:\Program Files\Zed" "D:\My Projects\demo --flag"`,
			wantParsed:  []string{`C:\Program Files\Zed`, `D:\My Projects\demo --flag`},
		},
		{
			name:        "embedded nul truncates only that argument",
			folderPath:  []string{"C:\\foo\x00bar", `C:\baz`},
			wantEncoded: `"C:\foo" "C:\baz"`,
			wantParsed:  []string{`C:\foo`, `C:\baz`},
		},
		{
			name:        "trailing backslash before nul stays escaped",
			folderPath:  []string{"C:\\\x00ignored", `dir --gpui-canary-flag`},
			wantEncoded: `"C:\\" "dir --gpui-canary-flag"`,
			wantParsed:  []string{`C:\`, `dir --gpui-canary-flag`},
		},
		{
			name:        "leading nul becomes empty argument",
			folderPath:  []string{"\x00ignored", `C:\ok`},
			wantEncoded: `"" "C:\ok"`,
			wantParsed:  []string{"", `C:\ok`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := recentFolderArguments(tc.folderPath)
			if got != tc.wantEncoded {
				t.Fatalf("recentFolderArguments(%q) = %q, want %q", tc.folderPath, got, tc.wantEncoded)
			}
			gotRestart := encodeRestartArguments(tc.folderPath)
			if gotRestart != tc.wantEncoded {
				t.Fatalf("encodeRestartArguments(%q) = %q, want %q", tc.folderPath, gotRestart, tc.wantEncoded)
			}
			parsed := parseWindowsCommandLine(t, got)
			if !reflect.DeepEqual(parsed, tc.wantParsed) {
				t.Fatalf("CommandLineToArgv(%q) = %q, want %q", got, parsed, tc.wantParsed)
			}
		})
	}
}

func TestPlatform_Clipboard(t *testing.T) {
	if os.Getenv("GPUI_TEST_CLIPBOARD") != "1" {
		t.Skip("touches the system clipboard; set GPUI_TEST_CLIPBOARD=1 to run")
	}
	check := func(want gpui.ClipboardItem) {
		t.Helper()
		got, ok := readFromClipboard()
		if !ok || !reflect.DeepEqual(got, want) {
			t.Fatalf("read %#v (%v), want %#v", got, ok, want)
		}
	}

	item := gpui.NewClipboardItemString("你好，我是张小白")
	writeToClipboard(item)
	check(item)

	item = gpui.NewClipboardItemString("12345")
	writeToClipboard(item)
	check(item)

	item = gpui.NewClipboardItemStringWithJSONMetadata("abcdef", []int{3, 4})
	writeToClipboard(item)
	check(item)

	writeToClipboard(gpui.NewClipboardItemStringWithJSONMetadata("before\x00after", []int{12}))
	check(gpui.NewClipboardItemStringWithJSONMetadata("before after", []int{12}))

	item = gpui.NewClipboardItemStringWithJSONMetadata("a\nb\nc", []int{5})
	writeToClipboard(item)
	if raw, ok := readRawClipboardText(); !ok || raw != "a\r\nb\r\nc" {
		t.Fatalf("raw %q (%v)", raw, ok)
	}
	check(item)

	writeToClipboard(gpui.NewClipboardItemStringWithJSONMetadata("a\r\nb\nc\rd", []int{6}))
	if raw, ok := readRawClipboardText(); !ok || raw != "a\r\nb\r\nc\rd" {
		t.Fatalf("raw %q (%v)", raw, ok)
	}
	check(gpui.NewClipboardItemStringWithJSONMetadata("a\nb\nc\rd", []int{6}))
}

type stubScapBackend struct {
	mu      sync.Mutex
	targets []gpui.ScapTarget
	err     error
}

var (
	registerTestScapBackendOnce sync.Once
	testScapBackendRegistered   bool
	testScapBackend             = &stubScapBackend{}
)

func (b *stubScapBackend) GetAllTargets() ([]gpui.ScapTarget, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.err != nil {
		return nil, b.err
	}
	return append([]gpui.ScapTarget(nil), b.targets...), nil
}

func (b *stubScapBackend) BuildCapturer(gpui.ScapCapturerOptions) (gpui.ScapCapturer, error) {
	return nil, errors.New("not implemented")
}

func setTestScapBackend(t *testing.T, targets []gpui.ScapTarget, err error) {
	t.Helper()
	registerTestScapBackendOnce.Do(func() {
		gpui.RegisterScapBackend(testScapBackend)
		testScapBackendRegistered = true
	})
	testScapBackend.mu.Lock()
	testScapBackend.targets = targets
	testScapBackend.err = err
	testScapBackend.mu.Unlock()
	t.Cleanup(func() {
		testScapBackend.mu.Lock()
		testScapBackend.targets = nil
		testScapBackend.err = nil
		testScapBackend.mu.Unlock()
	})
}

func newTestScapPlatform() *WindowsPlatform {
	dispatcher := gpui.NewTestDispatcher(0)
	dispatcher.AllowParking()
	return &WindowsPlatform{
		foregroundExecutor: gpui.NewForegroundExecutor(dispatcher),
	}
}

func recvScapSources(executor gpui.ForegroundExecutor, rx *scheduler.OneshotReceiver[scheduler.Result[[]gpui.ScreenCaptureSource]]) ([]gpui.ScreenCaptureSource, error) {
	result := executor.BlockTest(scheduler.Future[scheduler.Result[scheduler.Result[[]gpui.ScreenCaptureSource]]](rx))
	if result.Err != nil {
		return nil, result.Err
	}
	return result.Value.Value, result.Value.Err
}

func TestPlatform_ScreenCaptureSources(t *testing.T) {
	p := newTestScapPlatform()
	if !p.IsScreenCaptureSupported() {
		t.Fatal("IsScreenCaptureSupported() = false, want true")
	}

	if !testScapBackendRegistered {
		_, err := recvScapSources(p.foregroundExecutor, p.ScreenCaptureSources())
		if err == nil || err.Error() != "Screen capturing is not supported" {
			t.Fatalf("unregistered ScreenCaptureSources() error = %v, want %q", err, "Screen capturing is not supported")
		}
	}

	display := &gpui.ScapDisplay{ID: 7, Title: "Main", Width: 1920, Height: 1080}
	window := &gpui.ScapWindow{ID: 3, Title: "Window"}
	setTestScapBackend(t, []gpui.ScapTarget{window, display}, nil)

	sources, err := recvScapSources(p.foregroundExecutor, p.ScreenCaptureSources())
	if err != nil {
		t.Fatalf("ScreenCaptureSources() error = %v", err)
	}
	if len(sources) != 1 {
		t.Fatalf("got %d sources, want 1", len(sources))
	}

	metadata, err := sources[0].Metadata()
	if err != nil {
		t.Fatalf("Metadata() error = %v", err)
	}
	label, ok := metadata.Label.Get()
	if !ok || label.String() != "Main" || metadata.ID != 7 || metadata.IsMain.IsSome() || metadata.Resolution != gpui.NewSize(gpui.DevicePixels(1920), gpui.DevicePixels(1080)) {
		t.Fatalf("metadata = %+v", metadata)
	}
}

func TestPlatform_ScreenCaptureSourcesError(t *testing.T) {
	wantErr := errors.New("enumeration failed")
	setTestScapBackend(t, nil, wantErr)

	p := newTestScapPlatform()
	sources, err := recvScapSources(p.foregroundExecutor, p.ScreenCaptureSources())
	if !errors.Is(err, wantErr) {
		t.Fatalf("ScreenCaptureSources() error = %v, want %v", err, wantErr)
	}
	if len(sources) != 0 {
		t.Fatalf("got %d sources, want 0", len(sources))
	}
}
