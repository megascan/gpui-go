package main

import (
	"image"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/examples/internal/support"
	"github.com/megascan/gpui-go/platform"
)

var (
	pageBg    = gpui.Rgb(0x16181d)
	cardLine  = gpui.Rgb(0x353945)
	textMain  = gpui.Rgb(0xe8eaf0)
	textMuted = gpui.Rgb(0x9aa0ad)
	light     = gpui.Rgb(0xdfe3ea)
	accent    = gpui.Rgb(0x6aa7ff)
)

// Antialias is the anti-aliasing example view.
type Antialias struct {
	image *gpui.RenderImage
}

func newAntialias() *Antialias {
	pixels := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			i := pixels.PixOffset(x, y)
			pixels.Pix[i] = uint8(60 + x*3)
			pixels.Pix[i+1] = uint8(120 + y*2)
			pixels.Pix[i+2] = 230
			pixels.Pix[i+3] = 255
		}
	}
	return &Antialias{image: gpui.NewRenderImage([]gpui.ImageFrame{{Buffer: pixels}})}
}

func sample(label gpui.SharedString, element gpui.IntoElement) gpui.IntoElement {
	return gpui.NewDiv().
		Flex().
		FlexCol().
		ItemsCenter().
		Gap(gpui.Px(10.)).
		W(gpui.Px(96.)).
		Child(gpui.NewDiv().Size(gpui.Px(64.)).Flex().ItemsCenter().JustifyCenter().Child(element)).
		Child(gpui.NewDiv().TextColor(textMuted).TextXs().Child(label))
}

func strokes() gpui.IntoElement {
	return gpui.NewCanvas(
		func(gpui.Bounds[gpui.Pixels], *gpui.Window, *gpui.App) struct{} { return struct{}{} },
		func(bounds gpui.Bounds[gpui.Pixels], _ struct{}, window *gpui.Window, _ *gpui.App) {
			builder := gpui.PathBuilderFill()
			o := bounds.Origin
			builder.MoveTo(o.Add(gpui.NewPoint(gpui.Px(4.), gpui.Px(6.))))
			builder.LineTo(o.Add(gpui.NewPoint(gpui.Px(44.), gpui.Px(14.))))
			builder.LineTo(o.Add(gpui.NewPoint(gpui.Px(14.), gpui.Px(36.))))
			builder.Close()
			if path, err := builder.Build(); err == nil {
				window.PaintPath(path, light.ToBackground())
			}
			window.PaintUnderline(o.Add(gpui.NewPoint(gpui.Px(2.), gpui.Px(42.))), gpui.Px(44.), gpui.UnderlineStyle{
				Thickness: gpui.Px(1.5),
				Color:     gpui.Some(accent.ToHsla()),
				Wavy:      true,
			})
		}).Size(gpui.Px(48.))
}

func (v *Antialias) row(title gpui.SharedString, antialias bool) gpui.IntoElement {
	return gpui.NewDiv().
		Flex().
		FlexCol().
		Gap(gpui.Px(14.)).
		Antialias(antialias).
		Child(gpui.NewDiv().TextColor(textMain).TextSm().Child(title)).
		Child(gpui.NewDiv().Flex().FlexRow().FlexWrap().Gap(gpui.Px(8.)).Children(
			sample("Opaque border", gpui.NewDiv().Size(gpui.Px(36.)).RoundedFull().Bg(light).Border(gpui.Px(3.)).BorderColor(pageBg)),
			sample("Translucent", gpui.NewDiv().Size(gpui.Px(44.)).Rounded(gpui.Px(14.)).Bg(light).Border(gpui.Px(4.)).BorderColor(accent.Opacity(0.5))),
			sample("Faded 60%", gpui.NewDiv().Size(gpui.Px(44.)).RoundedFull().Bg(light).Border(gpui.Px(3.)).BorderColor(accent).Opacity(0.6)),
			sample("Scale 0.93", gpui.NewDiv().Size(gpui.Px(44.)).Rounded(gpui.Px(12.)).Bg(light).Border(gpui.Px(2.)).BorderColor(accent).Scale(0.93)),
			sample("Dashed", gpui.NewDiv().Size(gpui.Px(44.)).Rounded(gpui.Px(12.)).Border(gpui.Px(2.)).BorderColor(accent).BorderDashed()),
			sample("Spread shadow", gpui.NewDiv().Size(gpui.Px(40.)).RoundedFull().Bg(light).
				Shadow([]gpui.BoxShadow{gpui.NewBoxShadow(gpui.Px(0.), gpui.Px(0.), accent.ToHsla()).SpreadRadius(gpui.Px(3.))})),
			sample("Rounded image", gpui.NewImg(gpui.ImageSourceFromRenderImage(v.image)).Size(gpui.Px(44.)).Rounded(gpui.Px(14.))),
			sample("Path, wavy", strokes()),
		))
}

// Render renders the view.
func (v *Antialias) Render(_ *gpui.Window, _ *gpui.Context[Antialias]) gpui.IntoElement {
	return gpui.NewDiv().
		SizeFull().
		Bg(pageBg).
		P(gpui.Px(24.)).
		Flex().
		FlexCol().
		Gap(gpui.Px(28.)).
		Child(v.row("Default (anti-aliased)", true)).
		Child(gpui.NewDiv().H(gpui.Px(1.)).WFull().Bg(cardLine)).
		Child(v.row("Antialias(false)", false))
}

func main() {
	platform.Application().Run(func(cx *gpui.App) {
		if !support.LoadFonts(cx) {
			return
		}
		bounds := gpui.BoundsCentered(gpui.None[gpui.DisplayID](), gpui.NewSize(gpui.Px(900.0), gpui.Px(420.0)), cx)
		options := gpui.DefaultWindowOptions()
		options.WindowBounds = gpui.Some(gpui.WindowBoundsWindowed(bounds))
		if _, err := cx.OpenWindow(options, func(_ *gpui.Window, cx *gpui.App) gpui.Entity[Antialias] {
			return cx.New(func(_ *gpui.Context[Antialias]) *Antialias { return newAntialias() })
		}); err != nil {
			panic(err)
		}
		cx.Activate(true)
	})
}
