//go:build !js

package shaderparity

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func isCI() bool {
	v := strings.TrimSpace(os.Getenv("CI"))
	return v != "" && !strings.EqualFold(v, "false") && v != "0"
}

var hlslEntryModules = []string{
	"quad",
	"opaque_quad",
	"shadow",
	"underline",
	"path_tile",
	"monochrome_sprite",
	"subpixel_sprite",
	"polychrome_sprite",
}

func TestHLSL_OfflineEntryModulesMatchDirectxShadersGo(t *testing.T) {
	srcPath := filepath.Join(repoRoot(t), "platform", "windows", "directx_shaders.go")
	src, err := os.ReadFile(srcPath)
	if err != nil {
		t.Fatalf("reading %s: %v", srcPath, err)
	}
	re := regexp.MustCompile(`case ShaderModule\w+:\s*\n\s*return "(\w+)"`)
	matches := re.FindAllStringSubmatch(string(src), -1)
	if len(matches) != len(hlslEntryModules) {
		t.Fatalf("directx_shaders.go declares %d ShaderModule cases, offline list has %d", len(matches), len(hlslEntryModules))
	}
	for i, m := range matches {
		if m[1] != hlslEntryModules[i] {
			t.Errorf("module %d: directx_shaders.go has %q, offline list has %q", i, m[1], hlslEntryModules[i])
		}
	}
}

func TestHLSL_CompileOfflineWithGlslangValidator(t *testing.T) {
	compiler, err := exec.LookPath("glslangValidator")
	if err != nil {
		if isCI() && runtime.GOOS == "linux" {
			t.Fatalf("glslangValidator not found in PATH (required in Linux CI): %v", err)
		}
		t.Skipf("glslangValidator not found in PATH: %v", err)
	}

	winDir := filepath.Join(repoRoot(t), "platform", "windows")
	shaderPath := filepath.Join(winDir, "shaders.hlsl")
	tmpDir := t.TempDir()
	compiled := 0
	for _, module := range hlslEntryModules {
		for _, stage := range []struct {
			suffix string
			flag   string
		}{
			{suffix: "vertex", flag: "vert"},
			{suffix: "fragment", flag: "frag"},
		} {
			entry := module + "_" + stage.suffix
			t.Run(entry, func(t *testing.T) {
				outPath := filepath.Join(tmpDir, entry+".spv")
				cmd := exec.Command(compiler, "-V", "-D", "-S", stage.flag, "-e", entry, "-I"+winDir, "-o", outPath, shaderPath)
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("glslangValidator failed for HLSL entry %s: %v\n%s", entry, err, out)
				}
			})
			compiled++
		}
	}
	if compiled != 16 {
		t.Fatalf("compiled %d HLSL entry points, want 16", compiled)
	}

	t.Run("rejects_invalid_hlsl", func(t *testing.T) {
		badPath := filepath.Join(tmpDir, "invalid.hlsl")
		badSrc := "float4 bad_fragment() : SV_Target { return undefined_symbol; }\n"
		if err := os.WriteFile(badPath, []byte(badSrc), 0o644); err != nil {
			t.Fatal(err)
		}
		outPath := filepath.Join(tmpDir, "invalid.spv")
		cmd := exec.Command(compiler, "-V", "-D", "-S", "frag", "-e", "bad_fragment", "-o", outPath, badPath)
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Fatalf("expected glslangValidator to reject invalid HLSL, but it succeeded:\n%s", out)
		}
	})
}
