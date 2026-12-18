package webglsl

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var rendererEntryPoints = [][3]string{
	{"quads", "vs_quad", "fs_quad"},
	{"opaque_quads", "vs_opaque_quad", "fs_opaque_quad"},
	{"shadows", "vs_shadow", "fs_shadow"},
	{"path_tiles", "vs_path_tile", "fs_path_tile"},
	{"underlines", "vs_underline", "fs_underline"},
	{"mono_sprites", "vs_mono_sprite", "fs_mono_sprite"},
	{"poly_sprites", "vs_poly_sprite", "fs_poly_sprite"},
	{"surfaces", "vs_surface", "fs_surface"},
}

func TestWebglsl_TableCoversRendererEntryPoints(t *testing.T) {
	if len(WebglPrograms()) != len(rendererEntryPoints) {
		t.Fatalf("got %d programs, want %d", len(WebglPrograms()), len(rendererEntryPoints))
	}
	for _, want := range rendererEntryPoints {
		p, ok := ProgramByName(want[0])
		if !ok {
			t.Fatalf("missing program %s", want[0])
		}
		if p.VertexEntry != want[1] || p.FragmentEntry != want[2] {
			t.Errorf("%s: entries %s/%s, want %s/%s", want[0], p.VertexEntry, p.FragmentEntry, want[1], want[2])
		}
		for _, st := range []Stage{p.Vertex, p.Fragment} {
			if !strings.HasPrefix(st.Source, "#version 300 es\n") {
				t.Errorf("%s: source does not start with #version 300 es", st.File)
			}
			for _, u := range st.UniformBlocks {
				if !strings.Contains(st.Source, "uniform "+u.Name+" ") {
					t.Errorf("%s: uniform block %s not in source", st.File, u.Name)
				}
			}
			for _, tex := range st.Textures {
				if tex.Unit != tex.Group*16+tex.Binding || !strings.Contains(st.Source, " "+tex.Name+";") {
					t.Errorf("%s: bad texture %+v", st.File, tex)
				}
			}
		}
	}
}

func TestWebglsl_SourceHashMatchesRendererWGSL(t *testing.T) {
	var src []byte
	for _, f := range []string{"shaders.wgsl", "shaders_webgl.wgsl"} {
		b, err := os.ReadFile("../../render/wgpu/shaders/" + f)
		if err != nil {
			t.Fatal(err)
		}
		src = append(src, b...)
	}
	sum := sha256.Sum256(src)
	if got := hex.EncodeToString(sum[:]); got != WebglWGSLSHA256 {
		t.Fatalf("WGSL changed (%s != %s); run go generate ./internal/webglsl", got, WebglWGSLSHA256)
	}
}

func isCI() bool {
	v := strings.TrimSpace(os.Getenv("CI"))
	return v != "" && !strings.EqualFold(v, "false") && v != "0"
}

func TestWebglsl_CompileWithGlslangValidator(t *testing.T) {
	compiler, err := exec.LookPath("glslangValidator")
	if err != nil {
		if isCI() && runtime.GOOS == "linux" {
			t.Fatalf("glslangValidator not found in PATH (required in Linux CI): %v", err)
		}
		t.Skipf("glslangValidator not found in PATH: %v", err)
	}

	programs := WebglPrograms()
	if len(programs) == 0 {
		t.Fatal("WebglPrograms() returned no programs")
	}

	tmpDir := t.TempDir()
	compiled := 0
	for _, p := range programs {
		for _, stage := range []struct {
			flag string
			st   Stage
		}{
			{flag: "vert", st: p.Vertex},
			{flag: "frag", st: p.Fragment},
		} {
			st := stage.st
			t.Run(st.File, func(t *testing.T) {
				srcPath := filepath.Join(tmpDir, st.File)
				if err := os.WriteFile(srcPath, []byte(st.Source), 0o644); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command(compiler, "-S", stage.flag, srcPath)
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("glslangValidator failed for %s: %v\n%s", st.File, err, out)
				}
			})
			compiled++
		}
	}
	if compiled != 16 {
		t.Fatalf("compiled %d GLSL stages, want 16", compiled)
	}

	t.Run("rejects_invalid_glsl", func(t *testing.T) {
		badPath := filepath.Join(tmpDir, "invalid.frag.glsl")
		badSrc := "#version 300 es\nprecision highp float;\nout vec4 outColor;\nvoid main() { outColor = undefined_var; }\n"
		if err := os.WriteFile(badPath, []byte(badSrc), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(compiler, "-S", "frag", badPath)
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Fatalf("expected glslangValidator to reject invalid GLSL ES 3.00, but it succeeded:\n%s", out)
		}
	})
}
