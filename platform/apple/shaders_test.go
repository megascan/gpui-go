//go:build darwin

package apple

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/megascan/gpui-go/internal/apple/mtl"
	"github.com/megascan/gpui-go/internal/apple/objc"
	"github.com/megascan/gpui-go/internal/shaderparity"
)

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

func TestShaders_CompileAndResolveFunctions(t *testing.T) {
	if err := mtl.Load(); err != nil {
		t.Skipf("Metal unavailable: %v", err)
	}
	device, ok := mtl.CreateSystemDefaultDevice()
	if !ok {
		t.Skip("no Metal device")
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
