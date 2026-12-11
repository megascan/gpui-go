//go:build windows

package gpuiutil

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFakeExecutable(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("fake"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func isolatePowerShellEnv(t *testing.T) string {
	t.Helper()
	emptyDir := t.TempDir()
	t.Setenv("ProgramFiles", emptyDir)
	t.Setenv("ProgramFiles(x86)", emptyDir)
	t.Setenv("ProgramW6432", emptyDir)
	t.Setenv("LOCALAPPDATA", emptyDir)
	return emptyDir
}

func plantUserWritableShells(t *testing.T) (scoopExe, dotnetExe, pathPwsh, pathPowershell string) {
	t.Helper()
	root := t.TempDir()

	scoopDir := filepath.Join(root, "scoop")
	scoopExe = filepath.Join(scoopDir, "shims", "pwsh.exe")
	writeFakeExecutable(t, scoopExe)
	t.Setenv("SCOOP", scoopDir)

	userProfile := filepath.Join(root, "profile")
	dotnetExe = filepath.Join(userProfile, ".dotnet", "tools", "pwsh.exe")
	writeFakeExecutable(t, dotnetExe)
	t.Setenv("USERPROFILE", userProfile)

	pathDir := filepath.Join(root, "path")
	pathPwsh = filepath.Join(pathDir, "pwsh.exe")
	pathPowershell = filepath.Join(pathDir, "powershell.exe")
	writeFakeExecutable(t, pathPwsh)
	writeFakeExecutable(t, pathPowershell)
	t.Setenv("PATH", pathDir+";"+os.Getenv("PATH"))

	return scoopExe, dotnetExe, pathPwsh, pathPowershell
}

func TestFindPowershell_PrefersSystem32OverUserWritablePaths(t *testing.T) {
	isolatePowerShellEnv(t)
	plantUserWritableShells(t)

	systemDir := filepath.Join(t.TempDir(), "System32")
	want := filepath.Join(systemDir, "WindowsPowerShell", "v1.0", "powershell.exe")
	writeFakeExecutable(t, want)

	origGetSystemDirectory := getSystemDirectory
	getSystemDirectory = func() (string, error) { return systemDir, nil }
	t.Cleanup(func() { getSystemDirectory = origGetSystemDirectory })

	t.Setenv("SystemRoot", t.TempDir())

	got, ok := findPowershell()
	if !ok {
		t.Fatal("findPowershell() returned ok=false, want true")
	}
	if !strings.EqualFold(got, want) {
		t.Fatalf("findPowershell() = %q, want %q", got, want)
	}
}

func TestFindWindowsPowershell_SystemRootFallbackOnlyOnGetSystemDirectoryError(t *testing.T) {
	systemRoot := t.TempDir()
	fallbackExe := filepath.Join(systemRoot, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	writeFakeExecutable(t, fallbackExe)
	t.Setenv("SystemRoot", systemRoot)

	origGetSystemDirectory := getSystemDirectory
	t.Cleanup(func() { getSystemDirectory = origGetSystemDirectory })

	getSystemDirectory = func() (string, error) { return t.TempDir(), nil }
	if got, ok := findWindowsPowershell(); ok {
		t.Fatalf("findWindowsPowershell() = %q, true; want false when GetSystemDirectory succeeds without powershell.exe", got)
	}

	getSystemDirectory = func() (string, error) { return "", errors.New("boom") }
	got, ok := findWindowsPowershell()
	if !ok || !strings.EqualFold(got, fallbackExe) {
		t.Fatalf("findWindowsPowershell() = %q, %v; want %q, true", got, ok, fallbackExe)
	}
}

func TestFindPowershell_FallsBackToUserWritableWhenSystem32Missing(t *testing.T) {
	isolatePowerShellEnv(t)
	scoopExe, _, _, _ := plantUserWritableShells(t)

	origGetSystemDirectory := getSystemDirectory
	getSystemDirectory = func() (string, error) { return t.TempDir(), nil }
	t.Cleanup(func() { getSystemDirectory = origGetSystemDirectory })

	got, ok := findPowershell()
	if !ok {
		t.Fatal("findPowershell() returned ok=false, want true")
	}
	if !strings.EqualFold(got, scoopExe) {
		t.Fatalf("findPowershell() = %q, want Scoop fallback %q", got, scoopExe)
	}
}

func TestFindPowershell_ProgramFilesStillWinsOverSystem32(t *testing.T) {
	isolatePowerShellEnv(t)
	plantUserWritableShells(t)

	programFiles := t.TempDir()
	pwsh7 := filepath.Join(programFiles, "PowerShell", "7", "pwsh.exe")
	writeFakeExecutable(t, pwsh7)
	t.Setenv("ProgramFiles", programFiles)

	systemDir := filepath.Join(t.TempDir(), "System32")
	writeFakeExecutable(t, filepath.Join(systemDir, "WindowsPowerShell", "v1.0", "powershell.exe"))

	origGetSystemDirectory := getSystemDirectory
	getSystemDirectory = func() (string, error) { return systemDir, nil }
	t.Cleanup(func() { getSystemDirectory = origGetSystemDirectory })

	got, ok := findPowershell()
	if !ok {
		t.Fatal("findPowershell() returned ok=false, want true")
	}
	if !strings.EqualFold(got, pwsh7) {
		t.Fatalf("findPowershell() = %q, want ProgramFiles PowerShell 7 %q", got, pwsh7)
	}
}
