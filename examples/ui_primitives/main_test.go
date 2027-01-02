package main

import (
	"math"
	"testing"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/ui"
)

func srgbToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func relativeLuminance(c gpui.Rgba) float64 {
	return 0.2126*srgbToLinear(float64(c.R)) +
		0.7152*srgbToLinear(float64(c.G)) +
		0.0722*srgbToLinear(float64(c.B))
}

func wcagContrast(fg, bg gpui.Rgba) float64 {
	if fg.A < 1 {
		fg = bg.Blend(fg)
	}
	l1 := relativeLuminance(fg)
	l2 := relativeLuminance(bg)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func divSolidBg(t *testing.T, el gpui.IntoElement) gpui.Rgba {
	t.Helper()
	div, ok := el.(*gpui.Div)
	if !ok {
		t.Fatalf("expected *gpui.Div, got %T", el)
	}
	fill, ok := div.Style().Background.Get()
	if !ok {
		t.Fatal("div has no background fill")
	}
	bg, ok := fill.Color()
	if !ok {
		t.Fatal("background fill has no color")
	}
	hsla, ok := bg.AsSolid()
	if !ok {
		t.Fatal("background is not a solid color")
	}
	return hsla.ToRgb()
}

func TestShowcase_ContrastAndScrollbarTargetSize(t *testing.T) {
	white := gpui.Rgb(0xffffff)
	if r := wcagContrast(white, colorAccent); r < 4.5 {
		t.Fatalf("Save button text #ffffff on colorAccent contrast = %.2f:1, want >= 4.5:1", r)
	}
	if r := wcagContrast(white, colorAccentHover); r < 4.5 {
		t.Fatalf("Save button text #ffffff on colorAccentHover contrast = %.2f:1, want >= 4.5:1", r)
	}
	if r := wcagContrast(colorMuted, colorCard); r < 4.5 {
		t.Fatalf("colorMuted on colorCard contrast = %.2f:1, want >= 4.5:1", r)
	}

	idleThumb := divSolidBg(t, scrollbarStyle().Thumb(ui.ScrollbarState{Dragging: false}))
	if r := wcagContrast(idleThumb, colorSurface); r < 3.0 {
		t.Fatalf("scrollbarStyle idle thumb on colorSurface contrast = %.2f:1, want >= 3.0:1", r)
	}

	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[Example]) *Example {
			return newExample(cx)
		})
		defer view.Release()
		cx.Update(func(_ *gpui.Window, app *gpui.App) { app.SetReduceMotion(true) })
		cx.RunUntilParked()

		var scale float32
		cx.Update(func(window *gpui.Window, _ *gpui.App) { scale = window.ScaleFactor() })
		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		checked := 0
		for _, entry := range update.Nodes {
			switch entry.Node.Role() {
			case a11y.RoleScrollBar, a11y.RoleCheckBox, a11y.RoleSwitch:
				checked++
				bounds, ok := entry.Node.Bounds()
				if !ok {
					t.Fatalf("node role %v missing a11y bounds", entry.Node.Role())
				}
				w := (bounds.X1 - bounds.X0) / float64(scale)
				h := (bounds.Y1 - bounds.Y0) / float64(scale)
				if w < 24 || h < 24 {
					t.Fatalf("node role %v bounds = %.1fx%.1f logical px, want >= 24x24", entry.Node.Role(), w, h)
				}
			}
		}
		if checked < 7 {
			t.Fatalf("expected at least 7 audited controls (3 checkboxes, 2 switches, 2 scrollbars), found %d", checked)
		}
	})
}
