//go:build windows

package windows

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/internal/urlcheck"
	"github.com/megascan/gpui-go/internal/win/win32"
)

func TestOpenURL_RefusesUnsafeSchemesAndControlBytes(t *testing.T) {
	logs := captureLogs(t)
	var p WindowsPlatform
	rejected := []string{
		"",
		"file:///C:/Windows/win.ini",
		"FILE:///C:/Windows/win.ini",
		"smb://attacker/share/payload",
		"javascript:alert(1)",
		"ms-msdt:/id%20PCWDiagnostic",
		"custom:--flag",
		"http:-x",
		"https://example.invalid/\x00",
		"https://example.invalid/\n",
	}
	for _, raw := range rejected {
		before := len(*logs)
		p.OpenURL(raw)
		if len(*logs) == before {
			t.Errorf("OpenURL(%q) logged no rejection error", raw)
		}
	}
}

func TestOpenURL_AllowedCustomSchemes(t *testing.T) {
	logs := captureLogs(t)
	var p WindowsPlatform
	input := []string{" ZED ", "file", "smb", "javascript", "1bad"}
	p.SetAllowedURLSchemes(input)
	input[0] = "mutated"

	if len(p.allowedURLSchemes) != 1 || p.allowedURLSchemes[0] != "zed" {
		t.Fatalf("allowedURLSchemes = %q, want [zed]", p.allowedURLSchemes)
	}
	if got, err := urlcheck.ValidateOpenURL("zed://file/tmp/a", p.allowedURLSchemes...); err != nil || got != "zed://file/tmp/a" {
		t.Fatalf("ValidateOpenURL(zed://file/tmp/a) = %q, %v; want zed://file/tmp/a", got, err)
	}
	for _, blocked := range []string{"other://blocked", "file:///C:/Windows/win.ini", "smb://attacker/share"} {
		before := len(*logs)
		p.OpenURL(blocked)
		if len(*logs) == before {
			t.Errorf("OpenURL(%q) logged no rejection error", blocked)
		}
	}
}

func TestRevealPath_RefusesUNCDeviceAndURLTargets(t *testing.T) {
	logs := captureLogs(t)
	var p WindowsPlatform
	rejected := []string{
		"",
		`\\attacker\share`,
		`\\attacker\share\file.txt`,
		`//attacker/share/file.txt`,
		`\/attacker\share`,
		`\\?\C:\Windows\win.ini`,
		`\\.\PhysicalDrive0`,
		`\??\UNC\attacker\share`,
		`C:relative`,
		`file:///C:/Windows/win.ini`,
		`http://example.invalid/a`,
		`javascript:alert(1)`,
		"nonexistent-gpui-security-path.txt",
	}
	for _, raw := range rejected {
		before := len(*logs)
		p.RevealPath(raw)
		if len(*logs) == before {
			t.Errorf("RevealPath(%q) logged no rejection error", raw)
		}
	}
}

func TestOpenWithSystem_RefusesUNCDeviceAndURLTargets(t *testing.T) {
	logs := captureLogs(t)
	var p WindowsPlatform
	rejected := []string{
		"",
		`\\attacker\share\evil.exe`,
		`//attacker/share/evil.exe`,
		`\\?\UNC\attacker\share\evil.exe`,
		`\??\C:\Windows\win.ini`,
		`C:evil.exe`,
		`file://attacker/share/evil.exe`,
		`smb://attacker/share`,
		`https://example.invalid/a`,
		"nonexistent-gpui-security-path.txt",
	}
	for _, raw := range rejected {
		before := len(*logs)
		p.OpenWithSystem(raw)
		if len(*logs) == before {
			t.Errorf("OpenWithSystem(%q) logged no rejection error", raw)
		}
	}
}

func TestSecurity_ValidateWindowsLocalPathAcceptsLocalFile(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	file := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(file, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := urlcheck.ValidateWindowsLocalPath("sample.txt")
	if err != nil || got != file {
		t.Fatalf("ValidateWindowsLocalPath(sample.txt) = %q, %v; want %q", got, err, file)
	}
	gotAbs, err := urlcheck.ValidateWindowsLocalPath(file)
	if err != nil || gotAbs != file {
		t.Fatalf("ValidateWindowsLocalPath(%q) = %q, %v", file, gotAbs, err)
	}
}

func makeTestBMP(width, height uint32, pixels []byte) []byte {
	const fileHeaderSize = 14
	const dibHeaderSize = 40
	fileSize := uint32(fileHeaderSize + dibHeaderSize + len(pixels))
	buf := make([]byte, fileHeaderSize+dibHeaderSize, fileSize)
	buf[0], buf[1] = 'B', 'M'
	binary.LittleEndian.PutUint32(buf[2:6], fileSize)
	binary.LittleEndian.PutUint32(buf[10:14], fileHeaderSize+dibHeaderSize)
	binary.LittleEndian.PutUint32(buf[14:18], dibHeaderSize)
	binary.LittleEndian.PutUint32(buf[18:22], width)
	binary.LittleEndian.PutUint32(buf[22:26], height)
	binary.LittleEndian.PutUint16(buf[26:28], 1)
	binary.LittleEndian.PutUint16(buf[28:30], 32)
	return append(buf, pixels...)
}

func TestSecurity_SEC088_ClipboardConvertToPngEnforcesDecodeBudget(t *testing.T) {
	validBMP := makeTestBMP(2, 2, make([]byte, 2*2*4))
	pngBytes, ok := convertToPng(validBMP, gpui.ImageFormatBmp)
	if !ok || len(pngBytes) == 0 {
		t.Fatalf("convertToPng(valid 2x2 BMP) failed")
	}
	decoded, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil || decoded.Bounds() != image.Rect(0, 0, 2, 2) {
		t.Fatalf("decoded PNG = %v, %v", decoded, err)
	}

	bombBMP := makeTestBMP(30000, 30000, make([]byte, 16))
	if out, ok := convertToPng(bombBMP, gpui.ImageFormatBmp); ok || out != nil {
		t.Fatalf("convertToPng accepted 30000x30000 BMP bomb")
	}

	var gifBomb bytes.Buffer
	gifBomb.WriteString("GIF89a")
	_ = binary.Write(&gifBomb, binary.LittleEndian, uint16(1))
	_ = binary.Write(&gifBomb, binary.LittleEndian, uint16(1))
	gifBomb.Write([]byte{0x80, 0, 0, 0, 0, 0, 255, 255, 255})
	gifBomb.WriteByte(0x2c)
	_ = binary.Write(&gifBomb, binary.LittleEndian, uint16(0))
	_ = binary.Write(&gifBomb, binary.LittleEndian, uint16(0))
	_ = binary.Write(&gifBomb, binary.LittleEndian, uint16(30000))
	_ = binary.Write(&gifBomb, binary.LittleEndian, uint16(30000))
	gifBomb.Write([]byte{0, 2, 0, 0x3b})
	if out, ok := convertToPng(gifBomb.Bytes(), gpui.ImageFormatGif); ok || out != nil {
		t.Fatalf("convertToPng accepted 30000x30000 GIF bomb")
	}
}

func TestSecurity_Win32BoolWrappersReturnError(t *testing.T) {
	var pt win32.POINT
	if err := win32.ScreenToClient(0, &pt); err == nil {
		t.Fatal("ScreenToClient(0) = nil, want error")
	}
	if err := win32.ShowWindowAsync(0, win32.SW_HIDE); err == nil {
		t.Fatal("ShowWindowAsync(0) = nil, want error")
	}
}
