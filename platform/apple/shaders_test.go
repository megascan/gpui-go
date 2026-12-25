//go:build darwin

package apple

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/megascan/gpui-go/internal/apple/mtl"
	"github.com/megascan/gpui-go/internal/apple/objc"
	"github.com/megascan/gpui-go/internal/shaderparity"
)

func isCI() bool {
	v := strings.TrimSpace(os.Getenv("CI"))
	return v != "" && !strings.EqualFold(v, "false") && v != "0"
}

func compileMetalOffline(tmpDir, source string) ([]byte, error) {
	xcrun, err := exec.LookPath("xcrun")
	if err != nil {
		return nil, fmt.Errorf("xcrun not found in PATH: %w", err)
	}
	srcPath := filepath.Join(tmpDir, "shaders.metal")
	if err := os.WriteFile(srcPath, []byte(source), 0o644); err != nil {
		return nil, fmt.Errorf("writing stitched Metal source: %w", err)
	}
	airPath := filepath.Join(tmpDir, "shaders.air")
	cmd := exec.Command(xcrun, "-sdk", "macosx", "metal", "-x", "metal", "-c", srcPath, "-o", airPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("xcrun -sdk macosx metal failed: %w\n%s", err, out)
	}
	air, err := os.ReadFile(airPath)
	if err != nil {
		return nil, fmt.Errorf("reading compiled Metal AIR: %w", err)
	}
	if len(air) == 0 {
		return nil, fmt.Errorf("xcrun -sdk macosx metal produced empty AIR output")
	}
	return air, nil
}

func TestShaders_MetalSourceMatchesUpstream(t *testing.T) {
	if err := shaderparity.VerifyBytes(filepath.Join("..", ".."), "platform/apple/shaders.metal", []byte(shadersMetal)); err != nil {
		t.Fatal(err)
	}
}

func TestShaders_StitchedSourceLayout(t *testing.T) {
	src := stitchedShaderSource()
	if !strings.HasPrefix(src, "#ifndef SCENE_H\n") {
		t.Fatal("stitched source does not start with the scene.h include guard")
	}
	if !strings.HasSuffix(src, shadersMetal) || !strings.Contains(src, "#endif  /* SCENE_H */\n\n") {
		t.Fatal("stitched source is not scene.h + \"\\n\" + shaders.metal")
	}
}

func TestShaders_CompileOfflineWithMetalCLI(t *testing.T) {
	if _, err := exec.LookPath("xcrun"); err != nil {
		if isCI() {
			t.Fatalf("xcrun not found in PATH (required in macOS CI): %v", err)
		}
		t.Skipf("xcrun not found in PATH: %v", err)
	}
	if _, err := compileMetalOffline(t.TempDir(), stitchedShaderSource()); err != nil {
		t.Fatal(err)
	}
}

func TestShaders_CompileAndResolveFunctions(t *testing.T) {
	fallbackOrSkip := func(reason string) {
		if isCI() {
			if _, err := compileMetalOffline(t.TempDir(), stitchedShaderSource()); err != nil {
				t.Fatalf("runtime Metal unavailable (%s) and offline xcrun compilation failed: %v", reason, err)
			}
			t.Logf("runtime Metal unavailable (%s); verified shaders via offline xcrun compilation", reason)
			return
		}
		t.Skip(reason)
	}

	if err := mtl.Load(); err != nil {
		fallbackOrSkip(fmt.Sprintf("Metal unavailable: %v", err))
		return
	}
	device, ok := mtl.CreateSystemDefaultDevice()
	if !ok {
		fallbackOrSkip("no Metal device")
		return
	}
	defer mtl.Release(device)
	objc.AutoreleasePool(func() {
		options := mtl.NewCompileOptions()
		defer mtl.Release(options)
		library, err := device.NewLibraryWithSource(stitchedShaderSource(), options)
		if err != nil {
			t.Fatalf("building Metal library: %v", err)
		}
		defer mtl.Release(library)
		for _, pair := range shaderFunctionNames {
			for _, name := range pair {
				f, ok := library.NewFunctionWithName(name)
				if !ok {
					t.Errorf("locating function %s", name)
					continue
				}
				mtl.Release(f)
			}
		}
	})
}
