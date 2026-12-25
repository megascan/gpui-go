package urlcheck

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestValidateOpenURL_AllowedAndNormalized(t *testing.T) {
	cases := []struct {
		raw   string
		extra []string
		want  string
	}{
		{raw: "https://example.invalid/a?q=1#f", want: "https://example.invalid/a?q=1#f"},
		{raw: "http://example.invalid/b", want: "http://example.invalid/b"},
		{raw: "HTTP://127.0.0.1/a", want: "http://127.0.0.1/a"},
		{raw: "hTtPs://127.0.0.1/b", want: "https://127.0.0.1/b"},
		{raw: "http://[::1]:8080/x", want: "http://[::1]:8080/x"},
		{raw: "mailto:someone@example.invalid", want: "mailto:someone@example.invalid"},
		{raw: "MAILTO:someone@example.invalid?Subject=hi&attach=/etc/passwd&body=ok", want: "mailto:someone@example.invalid?Subject=hi&body=ok"},
		{raw: "mailto:victim@example.com?attach=/home/user/.ssh/id_rsa", want: "mailto:victim@example.com"},
		{raw: "mailto:?to=a@example.com&attach=%2Fetc%2Fshadow&ATTACHMENT=x&%61ttach=y&cc=c&bcc=d&body=b", want: "mailto:?to=a@example.com&cc=c&bcc=d&body=b"},
		{raw: "zed://file/tmp/a", extra: []string{"ZED"}, want: "zed://file/tmp/a"},
		{raw: "myapp:open?x=1", extra: []string{"myapp"}, want: "myapp:open?x=1"},
	}
	for _, tc := range cases {
		got, err := ValidateOpenURL(tc.raw, tc.extra...)
		if err != nil {
			t.Errorf("ValidateOpenURL(%q, %v) err = %v", tc.raw, tc.extra, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ValidateOpenURL(%q, %v) = %q, want %q", tc.raw, tc.extra, got, tc.want)
		}
	}
}

func TestValidateOpenURL_Rejected(t *testing.T) {
	rejected := []string{
		"",
		"relative/path",
		"/etc/passwd",
		"//example.invalid/scheme-relative",
		" http://127.0.0.1/c",
		"\thttp://127.0.0.1/d",
		"http://127.0.0.1/e\t",
		"https://example.invalid/\x00a",
		"https://example.invalid/\r\nSet-Cookie:x",
		"https://example.invalid/\x1f",
		"https://example.invalid/\x7f",
		"file:///etc/passwd",
		"FILE:///etc/passwd",
		"File://localhost/etc/passwd",
		"smb://127.0.0.1/share/payload",
		"sftp://127.0.0.1/x",
		"javascript:alert(1)",
		"data:text/html,<script>alert(1)</script>",
		"vbscript:msgbox(1)",
		"vscode://file/etc/passwd",
		"ms-msdt:/id%20PCWDiagnostic",
		"custom-handler:--flag=1",
		"http:-x",
		"https:javascript:alert(1)",
		"http:/etc/passwd",
		"http://",
		"https://",
	}
	for _, raw := range rejected {
		if got, err := ValidateOpenURL(raw); err == nil {
			t.Errorf("ValidateOpenURL(%q) = %q, want error", raw, got)
		}
	}
}

func TestNormalizeAllowedSchemes(t *testing.T) {
	input := []string{
		" ZED ",
		"\tMy-App.1+dev\n",
		"zed",
		"slack",
		"",
		"   ",
		"1invalid",
		"+leading",
		"-leading",
		".leading",
		"has space",
		"zed:",
		"zed://",
		"bad\x00scheme",
		"file",
		"FILE",
		" javascript ",
		"Data",
		"VBScript",
		"SMB",
		"non-ascii-\u00e9",
	}
	got := NormalizeAllowedSchemes(input)
	want := []string{"zed", "my-app.1+dev", "slack"}
	if len(got) != len(want) {
		t.Fatalf("NormalizeAllowedSchemes = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("NormalizeAllowedSchemes[%d] = %q, want %q", i, got[i], want[i])
		}
	}

	input[0] = "mutated"
	if got[0] != "zed" {
		t.Fatalf("NormalizeAllowedSchemes aliased input slice: got[0] = %q", got[0])
	}

	if empty := NormalizeAllowedSchemes([]string{"", "file", "javascript", "1bad"}); empty != nil {
		t.Fatalf("NormalizeAllowedSchemes(all invalid) = %q, want nil", empty)
	}
}

func TestValidateOpenURL_ExtraSchemesRejectsReservedAndInvalid(t *testing.T) {
	extra := []string{"file", "FILE", "javascript", "data", "vbscript", "smb", "1bad", "zed:", " ZED "}
	for _, raw := range []string{
		"file:///etc/passwd",
		"javascript:alert(1)",
		"data:text/html,<script>alert(1)</script>",
		"vbscript:msgbox(1)",
		"smb://127.0.0.1/share",
	} {
		if got, err := ValidateOpenURL(raw, extra...); err == nil {
			t.Errorf("ValidateOpenURL(%q, %v) = %q, want error", raw, extra, got)
		}
	}
	got, err := ValidateOpenURL("zed://file/tmp/a", extra...)
	if err != nil || got != "zed://file/tmp/a" {
		t.Fatalf("ValidateOpenURL(zed://file/tmp/a) = %q, %v; want zed://file/tmp/a", got, err)
	}
}

func TestFilterMailtoQuery(t *testing.T) {
	got := FilterMailtoQuery("to=a@example.com&attach=%2Fetc%2Fshadow&Subject=hi&ATTACHMENT=x&%61ttach=y&%ZZ=bad&body=b&cc=c&bcc=d&in-reply-to=z")
	want := "to=a@example.com&Subject=hi&body=b&cc=c&bcc=d"
	if got != want {
		t.Fatalf("FilterMailtoQuery = %q, want %q", got, want)
	}
	if got := FilterMailtoQuery(""); got != "" {
		t.Fatalf("FilterMailtoQuery(\"\") = %q, want empty", got)
	}
}

func TestValidateLocalPath(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	dashFile := filepath.Join(dir, "-x")
	if err := os.WriteFile(dashFile, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		"",
		"missing",
		"file:///etc/passwd",
		"smb://127.0.0.1/share",
		"javascript:alert(1)",
		"custom:--flag",
		"-x\x00",
		"-x\n",
		"-x\x7f",
	} {
		if got, err := ValidateLocalPath(bad); err == nil {
			t.Errorf("ValidateLocalPath(%q) = %q, want error", bad, got)
		}
	}
	got, err := ValidateLocalPath("-x")
	if err != nil || got != dashFile {
		t.Fatalf("ValidateLocalPath(-x) = %q, %v; want %q", got, err, dashFile)
	}
	gotAbs, err := ValidateLocalPath(dashFile)
	if err != nil || gotAbs != dashFile {
		t.Fatalf("ValidateLocalPath(%q) = %q, %v", dashFile, gotAbs, err)
	}
	if runtime.GOOS != "windows" {
		sub := filepath.Join(dir, "sub")
		if err := os.Mkdir(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		colonFile := filepath.Join(sub, "a:b.txt")
		if err := os.WriteFile(colonFile, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		gotColon, err := ValidateLocalPath(filepath.Join("sub", "a:b.txt"))
		if err != nil || gotColon != colonFile {
			t.Fatalf("ValidateLocalPath(sub/a:b.txt) = %q, %v", gotColon, err)
		}
	}
}

func TestValidateWindowsLocalPathSyntax(t *testing.T) {
	valid := []string{
		`C:\Users\alice\file.txt`,
		`c:/Users/alice/file.txt`,
		`C:\`,
		`Z:\tmp\test.txt`,
		`relative\path\file.txt`,
		`relative/path/file.txt`,
		`file.txt`,
		`-x`,
	}
	for _, raw := range valid {
		if err := ValidateWindowsLocalPathSyntax(raw); err != nil {
			t.Errorf("ValidateWindowsLocalPathSyntax(%q) = %v, want nil", raw, err)
		}
	}
	invalid := []string{
		"",
		"foo\x00bar",
		"foo\nbar",
		"foo\rbar",
		"foo\tbar",
		"foo\x7fbar",
		`\\attacker\share`,
		`\\attacker\share\file.txt`,
		`//attacker/share/file.txt`,
		`\/attacker\share`,
		`/\attacker/share`,
		`\\?\C:\Windows\System32`,
		`\\.\C:\Windows\System32`,
		`\\?\UNC\attacker\share`,
		`//?/C:/Windows`,
		`//./PhysicalDrive0`,
		`\??\C:\Windows\System32`,
		`\??\UNC\attacker\share`,
		`/??/C:/Windows`,
		`C:`,
		`C:foo`,
		`C:foo\bar`,
		`1:\foo`,
		`file:///C:/Windows/win.ini`,
		`file://attacker/share/payload`,
		`http://example.invalid/a`,
		`https://example.invalid/a`,
		`smb://attacker/share`,
		`javascript:alert(1)`,
		`ms-msdt:/id`,
		`search-ms:query=test`,
		`custom:--flag`,
	}
	for _, raw := range invalid {
		if err := ValidateWindowsLocalPathSyntax(raw); err == nil {
			t.Errorf("ValidateWindowsLocalPathSyntax(%q) = nil, want error", raw)
		}
	}
}

func TestValidateWindowsLocalPath_FilesystemAndSymlinks(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	local := filepath.Join(dir, "local.txt")
	if err := os.WriteFile(local, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ValidateWindowsLocalPath("local.txt")
	if err != nil || got != local {
		t.Fatalf("ValidateWindowsLocalPath(local.txt) = %q, %v; want %q", got, err, local)
	}
	if got, err := ValidateWindowsLocalPath("missing.txt"); err == nil {
		t.Fatalf("ValidateWindowsLocalPath(missing.txt) = %q, want error", got)
	}
	if got, err := ValidateWindowsLocalPath(`\\attacker\share\file.txt`); err == nil {
		t.Fatalf("ValidateWindowsLocalPath(UNC) = %q, want error", got)
	}
	uncLink := filepath.Join(dir, "unc-link")
	if err := os.Symlink("//attacker/share/file", uncLink); err == nil {
		if got, err := ValidateWindowsLocalPath(uncLink); err == nil {
			t.Fatalf("ValidateWindowsLocalPath(unc symlink) = %q, want error", got)
		}
	}
	localLink := filepath.Join(dir, "local-link")
	if err := os.Symlink(local, localLink); err == nil {
		if got, err := ValidateWindowsLocalPath(localLink); err != nil || got != localLink {
			t.Fatalf("ValidateWindowsLocalPath(local symlink) = %q, %v; want %q", got, err, localLink)
		}
	}
}
