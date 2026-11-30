package wgpu

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/megascan/gpui-go"
)

type antialiasView struct {
	root func() gpui.IntoElement
}

func (v *antialiasView) Render(_ *gpui.Window, _ *gpui.Context[antialiasView]) gpui.IntoElement {
	return v.root()
}

func renderAntialiasScene(t *testing.T, width, height float32, scale float32, setup func(cx *gpui.App), root func() gpui.IntoElement) *image.RGBA {
	t.Helper()
	var renderer *WgpuHeadlessRenderer
	cx := gpui.HeadlessAppContextWithPlatform(gpui.NewNoopTextSystem(), gpui.NoAssets{}, func() (gpui.PlatformHeadlessRenderer, error) {
		r, err := NewWgpuHeadlessRenderer()
		renderer = r
		return r, err
	})
	defer cx.Close()
	if setup != nil {
		cx.Update(setup)
	}
	window, err := cx.OpenWindow(gpui.NewSize(gpui.Px(width), gpui.Px(height)), func(_ *gpui.Window, cx *gpui.App) gpui.Entity[antialiasView] {
		return cx.New(func(*gpui.Context[antialiasView]) *antialiasView { return &antialiasView{root: root} })
	})
	if renderer == nil {
		t.Skipf("no GPU adapter: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	cx.SimulateWindowScaleFactorChange(window.AnyWindowHandle, scale)
	cx.RunUntilParked()
	img, err := cx.CaptureScreenshot(window.AnyWindowHandle)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func antialiasPage(children ...gpui.IntoElement) gpui.IntoElement {
	return gpui.NewDiv().Size(gpui.Px(200.)).Bg(gpui.Black()).Children(children...)
}

func antialiasAt(x, y float32, element *gpui.Div) *gpui.Div {
	return element.Absolute().Left(gpui.Px(x)).Top(gpui.Px(y))
}

func ringPixels(img *image.RGBA, cx, cy, inner, outer float64) []color.RGBA {
	var pixels []color.RGBA
	for y := int(cy - outer - 2); y <= int(cy+outer+2); y++ {
		for x := int(cx - outer - 2); x <= int(cx+outer+2); x++ {
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
			if d >= inner && d <= outer {
				pixels = append(pixels, img.RGBAAt(x, y))
			}
		}
	}
	return pixels
}

func TestAntialias_OpaqueBorderLeavesNoFillOutsideIt(t *testing.T) {
	for _, c := range []struct {
		name    string
		element func() *gpui.Div
	}{
		{"circle", func() *gpui.Div {
			return gpui.NewDiv().Size(gpui.Px(18.)).RoundedFull().Bg(gpui.White()).Border(gpui.Px(2.)).BorderColor(gpui.Red())
		}},
		{"scaled", func() *gpui.Div {
			return gpui.NewDiv().Size(gpui.Px(18.)).RoundedFull().Bg(gpui.White()).Border(gpui.Px(2.)).BorderColor(gpui.Red()).Scale(0.93)
		}},
		{"content inside", func() *gpui.Div {
			return gpui.NewDiv().Size(gpui.Px(18.)).RoundedFull().Bg(gpui.White()).Border(gpui.Px(2.)).BorderColor(gpui.Red()).
				Child(gpui.NewDiv().Absolute().Left(gpui.Px(6.)).Top(gpui.Px(6.)).Size(gpui.Px(4.)).Bg(gpui.Blue()))
		}},
		{"content over the border", func() *gpui.Div {
			return gpui.NewDiv().Size(gpui.Px(18.)).RoundedFull().Bg(gpui.White()).Border(gpui.Px(2.)).BorderColor(gpui.Red()).
				Child(gpui.NewDiv().Absolute().Left(gpui.Px(0.)).Top(gpui.Px(8.)).Size(gpui.Px(2.)).Bg(gpui.Blue()))
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			img := renderAntialiasScene(t, 200, 200, 1, nil, func() gpui.IntoElement {
				return antialiasPage(antialiasAt(41, 41, c.element()))
			})
			if border := img.RGBAAt(50, 42); border.R < 200 || border.G > 4 {
				t.Fatalf("border pixel %v", border)
			}
			for _, p := range ringPixels(img, 50, 50, 8.5, 11) {
				if p.G > 4 {
					t.Fatalf("fill bleeds outside the border: %v", p)
				}
			}
		})
	}
}

func TestAntialias_TranslucentAndFadedBordersKeepTheirOwnColourAtTheEdge(t *testing.T) {
	for _, c := range []struct {
		name    string
		element func() *gpui.Div
	}{
		{"translucent border", func() *gpui.Div {
			return gpui.NewDiv().Size(gpui.Px(40.)).RoundedFull().Bg(gpui.White()).Border(gpui.Px(3.)).BorderColor(gpui.Red().Opacity(0.5))
		}},
		{"faded element", func() *gpui.Div {
			return gpui.NewDiv().Size(gpui.Px(40.)).RoundedFull().Bg(gpui.White()).Border(gpui.Px(3.)).BorderColor(gpui.Red()).Opacity(0.6)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			img := renderAntialiasScene(t, 200, 200, 1, nil, func() gpui.IntoElement {
				return antialiasPage(antialiasAt(30, 30, c.element()))
			})
			ring := img.RGBAAt(50, 31)
			if ring.R < 100 {
				t.Fatalf("border pixel %v", ring)
			}
			reference := float64(ring.G) / float64(ring.R)
			for _, p := range ringPixels(img, 50, 50, 19.2, 20.6) {
				if p.R < 30 {
					continue
				}
				if ratio := float64(p.G) / float64(p.R); ratio > reference*1.15+0.03 {
					t.Fatalf("edge pixel %v has more fill (G/R %.3f) than the border itself %v (%.3f)", p, ratio, ring, reference)
				}
			}
		})
	}
}

func distinctFrom(p color.RGBA, palette []color.RGBA) bool {
	for _, c := range palette {
		if absDiff(p.R, c.R) <= 2 && absDiff(p.G, c.G) <= 2 && absDiff(p.B, c.B) <= 2 {
			return false
		}
	}
	return true
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func crispScene(antialias gpui.Option[bool]) gpui.IntoElement {
	green := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for i := range green.Pix {
		if i%4 == 1 || i%4 == 3 {
			green.Pix[i] = 255
		}
	}
	renderImage := gpui.NewRenderImage([]gpui.ImageFrame{{Buffer: green}})
	path := gpui.NewCanvas(func(gpui.Bounds[gpui.Pixels], *gpui.Window, *gpui.App) struct{} { return struct{}{} },
		func(bounds gpui.Bounds[gpui.Pixels], _ struct{}, window *gpui.Window, _ *gpui.App) {
			builder := gpui.PathBuilderFill()
			builder.MoveTo(bounds.Origin)
			builder.LineTo(bounds.Origin.Add(gpui.NewPoint(gpui.Px(30.), gpui.Px(7.))))
			builder.LineTo(bounds.Origin.Add(gpui.NewPoint(gpui.Px(9.), gpui.Px(29.))))
			builder.Close()
			if p, err := builder.Build(); err == nil {
				window.PaintPath(p, gpui.White().ToBackground())
			}
		})
	page := gpui.NewDiv().Size(gpui.Px(200.)).Bg(gpui.Black())
	if enabled, ok := antialias.Get(); ok {
		page = page.Antialias(enabled)
	}
	return page.Children(
		antialiasAt(10, 10, gpui.NewDiv().Size(gpui.Px(30.)).RoundedFull().Bg(gpui.White()).Border(gpui.Px(3.)).BorderColor(gpui.Red())),
		antialiasAt(60, 10, gpui.NewDiv().Size(gpui.Px(30.)).Rounded(gpui.Px(9.)).Border(gpui.Px(2.)).BorderColor(gpui.Red()).BorderDashed()),
		antialiasAt(110, 10, gpui.NewDiv().Size(gpui.Px(30.)).Rounded(gpui.Px(10.)).Bg(gpui.White()).
			Shadow([]gpui.BoxShadow{gpui.NewBoxShadow(gpui.Px(0.), gpui.Px(0.), gpui.Red()).SpreadRadius(gpui.Px(3.))})),
		antialiasAt(10, 60, gpui.NewDiv().Size(gpui.Px(30.)).Child(gpui.NewImg(gpui.ImageSourceFromRenderImage(renderImage)).Size(gpui.Px(30.)).Rounded(gpui.Px(11.)))),
		antialiasAt(60, 60, gpui.NewDiv().Size(gpui.Px(30.)).Child(path.Size(gpui.Px(30.)))),
	)
}

func TestAntialias_OffPaintsOnlyHardEdges(t *testing.T) {
	palette := []color.RGBA{{0, 0, 0, 255}, {255, 255, 255, 255}, {255, 0, 0, 255}, {0, 255, 0, 255}}
	count := func(img *image.RGBA) int {
		n := 0
		for y := range 100 {
			for x := range 150 {
				if distinctFrom(img.RGBAAt(x, y), palette) {
					n++
				}
			}
		}
		return n
	}
	on := renderAntialiasScene(t, 200, 200, 1, nil, func() gpui.IntoElement { return crispScene(gpui.None[bool]()) })
	off := renderAntialiasScene(t, 200, 200, 1, nil, func() gpui.IntoElement { return crispScene(gpui.Some(false)) })
	app := renderAntialiasScene(t, 200, 200, 1, func(cx *gpui.App) { cx.SetAntialias(false) }, func() gpui.IntoElement {
		return crispScene(gpui.None[bool]())
	})
	if n := count(on); n < 50 {
		t.Fatalf("anti-aliased scene has only %d blended edge pixels", n)
	}
	if n := count(off); n != 0 {
		t.Fatalf("Antialias(false) left %d blended pixels", n)
	}
	if n := count(app); n != 0 {
		t.Fatalf("App.SetAntialias(false) left %d blended pixels", n)
	}
	if dir := os.Getenv("GPUI_ANTIALIAS_SHOTS"); dir != "" {
		for name, img := range map[string]*image.RGBA{"antialias-on.png": on, "antialias-off.png": off} {
			f, err := os.Create(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, img); err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
	}
}
