package main

import (
	"fmt"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/examples/internal/support"
	"github.com/megascan/gpui-go/platform"
	"github.com/megascan/gpui-go/slider"
)

var (
	colorBg      = gpui.Rgb(0x1e2127)
	colorTrack   = gpui.Rgb(0x656e7d)
	colorAccent  = gpui.Rgb(0x61afef)
	colorFocus   = gpui.Rgb(0x93c5fd)
	colorThumb   = gpui.Rgb(0xf5f6f7)
	colorText    = gpui.Rgb(0xdcdfe4)
	colorMuted   = gpui.Rgb(0x949cab)
	colorDanger  = gpui.Rgb(0xe06c75)
	colorFree    = gpui.Rgb(0x98c379)
	colorEase    = gpui.Rgb(0xe5c07b)
	colorBlocked = gpui.Rgb(0x656e7d)
)

var quadNames = []string{"Hard min", "Soft min", "Soft max", "Hard max"}

// Example is the slider example view.
type Example struct {
	single, pair, quad slider.Handle
	volume             float64
	cps                [2]float64
	limit              [4]float64
	status             string
	quadErr            string
}

// Drop releases the slider focus handles.
func (e *Example) Drop(_ *gpui.App) {
	e.single.Release()
	e.pair.Release()
	e.quad.Release()
}

func bar(color gpui.Rgba) gpui.IntoElement {
	return gpui.NewDiv().WFull().H(gpui.Px(4)).Rounded(gpui.Px(2)).Bg(color)
}

func thumb(t slider.ThumbState) gpui.IntoElement {
	border := colorAccent
	switch {
	case t.Rejected:
		border = colorDanger
	case t.Disabled:
		border = colorMuted
	}
	size := gpui.Px(16)
	if t.Dragging {
		size = gpui.Px(18)
	}
	el := gpui.NewDiv().Size(size).Rounded(size).Bg(colorThumb).Border2().BorderColor(border)
	if t.Focused {
		return gpui.NewDiv().
			Size(size + gpui.Px(8)).
			Rounded(size + gpui.Px(8)).
			Border2().
			BorderColor(colorFocus).
			Flex().
			ItemsCenter().
			JustifyCenter().
			Child(el)
	}
	return el
}

func rangeStyle(lit func(index, thumbs int) bool, thumbs int) slider.Style {
	return slider.Style{
		Height: gpui.Px(24),
		Track:  func(slider.State) gpui.IntoElement { return bar(colorTrack) },
		Fill: func(seg slider.Segment, _ slider.State) gpui.IntoElement {
			if !lit(seg.Index, thumbs) {
				return nil
			}
			return bar(colorAccent)
		},
		Tick: func(tick slider.Tick, _ float64, _ slider.State) gpui.IntoElement {
			return gpui.NewDiv().Mt(gpui.Px(30)).TextSize(gpui.Px(11)).TextColor(colorMuted).ChildText(tick.Label)
		},
		Thumb: thumb,
	}
}

func quadStyle() slider.Style {
	zone := []gpui.Rgba{colorBlocked, colorEase, colorFree, colorEase, colorBlocked}
	heights := []gpui.Pixels{gpui.Px(3), gpui.Px(6), gpui.Px(12), gpui.Px(6), gpui.Px(3)}
	return slider.Style{
		Height: gpui.Px(24),
		Fill: func(seg slider.Segment, _ slider.State) gpui.IntoElement {
			el := gpui.NewDiv().WFull().H(heights[seg.Index]).Bg(zone[seg.Index])
			if seg.Index == 2 {
				el = el.Border1().BorderColor(colorThumb)
			}
			return el
		},
		Thumb: func(t slider.ThumbState) gpui.IntoElement {
			if t.Index != 0 && t.Index != 3 {
				return thumb(t)
			}
			border := colorAccent
			if t.Rejected {
				border = colorDanger
			}
			barEl := gpui.NewDiv().W(gpui.Px(6)).H(gpui.Px(22)).Rounded(gpui.Px(2)).Bg(colorThumb).Border1().BorderColor(border)
			if t.Focused {
				return gpui.NewDiv().
					W(gpui.Px(14)).
					H(gpui.Px(24)).
					Rounded(gpui.Px(4)).
					Border2().
					BorderColor(colorFocus).
					Flex().
					ItemsCenter().
					JustifyCenter().
					Child(barEl)
			}
			return barEl
		},
	}
}

func label(text string) gpui.IntoElement {
	return gpui.NewDiv().TextSize(gpui.Px(13)).TextColor(colorText).ChildText(text)
}

// Render renders the example.
func (e *Example) Render(window *gpui.Window, cx *gpui.Context[Example]) gpui.IntoElement {
	weak := cx.WeakEntity()
	update := func(cx *gpui.App, f func(e *Example)) {
		_ = weak.Update(cx, func(e *Example, cx *gpui.Context[Example]) {
			f(e)
			cx.Notify()
		})
	}
	single := slider.New(e.single, slider.Options{
		ID:     gpui.ElementIDName("volume"),
		Values: []float64{e.volume},
		Model:  slider.Model{Min: 0, Max: 100, Step: 5},
		Labels: []string{"Volume"},
		Style:  rangeStyle(func(i, _ int) bool { return i == 0 }, 1),
		OnChange: func(v []float64, _ int, _ *gpui.Window, cx *gpui.App) {
			update(cx, func(e *Example) { e.volume = v[0] })
		},
	}, window, cx.App)
	pair := slider.New(e.pair, slider.Options{
		ID:        gpui.ElementIDName("cps"),
		Values:    e.cps[:],
		Model:     slider.Model{Min: 1, Max: 30, Step: 1},
		Labels:    []string{"Minimum CPS", "Maximum CPS"},
		ValueText: func(_ int, v float64) string { return fmt.Sprintf("%g CPS", v) },
		Ticks:     []slider.Tick{{Value: 1, Label: "1"}, {Value: 10, Label: "10"}, {Value: 20, Label: "20"}, {Value: 30, Label: "30"}},
		Style:     rangeStyle(func(i, _ int) bool { return i == 1 }, 2),
		OnChange: func(v []float64, _ int, _ *gpui.Window, cx *gpui.App) {
			update(cx, func(e *Example) { copy(e.cps[:], v) })
		},
		OnCommit: func(v []float64, _ *gpui.Window, cx *gpui.App) {
			update(cx, func(e *Example) { e.status = fmt.Sprintf("Committed %g-%g CPS", v[0], v[1]) })
		},
	}, window, cx.App)
	quad := slider.New(e.quad, slider.Options{
		ID:        gpui.ElementIDName("clamp"),
		Values:    e.limit[:],
		Model:     slider.Model{Min: 1, Max: 30, Step: 1, Relation: slider.Nested(4)},
		Labels:    quadNames,
		ValueText: func(_ int, v float64) string { return fmt.Sprintf("%g CPS", v) },
		Style:     quadStyle(),
		OnChange: func(v []float64, _ int, _ *gpui.Window, cx *gpui.App) {
			update(cx, func(e *Example) { copy(e.limit[:], v) })
		},
		OnReject: func(r slider.Rejection, _ *gpui.Window, cx *gpui.App) {
			dir := "below"
			if r.Limit > r.Thumb {
				dir = "above"
			}
			msg := fmt.Sprintf("%s can't go %s %s (%g CPS)", quadNames[r.Thumb], dir, quadNames[r.Limit], r.Value)
			update(cx, func(e *Example) { e.quadErr = msg })
		},
	}, window, cx.App)
	if _, ok := e.quad.Rejection(); !ok {
		e.quadErr = ""
	}
	return gpui.NewDiv().
		SizeFull().
		Flex().
		FlexCol().
		Gap(gpui.Px(18)).
		P(gpui.Px(28)).
		Bg(colorBg).
		TextColor(colorText).
		Child(label(fmt.Sprintf("Volume %g%%", e.volume))).
		Child(single).
		Child(label(fmt.Sprintf("Speed %g-%g CPS (thumbs swap)", e.cps[0], e.cps[1]))).
		Child(gpui.NewDiv().Pb(gpui.Px(18)).Child(pair)).
		Child(label(fmt.Sprintf("Clamp soft %g-%g (thick), hard %g-%g (thin)", e.limit[1], e.limit[2], e.limit[0], e.limit[3]))).
		Child(quad).
		Child(gpui.NewDiv().H(gpui.Px(16)).TextSize(gpui.Px(12)).TextColor(colorDanger).ChildText(e.quadErr)).
		Child(gpui.NewDiv().TextSize(gpui.Px(12)).TextColor(colorMuted).ChildText(e.status))
}

func runExample() {
	platform.Application().Run(func(cx *gpui.App) {
		if !support.LoadFonts(cx) {
			return
		}
		bounds := gpui.BoundsCentered(gpui.None[gpui.DisplayID](), gpui.NewSize(gpui.Px(480), gpui.Px(400)), cx)
		options := gpui.DefaultWindowOptions()
		options.WindowBounds = gpui.Some(gpui.WindowBoundsWindowed(bounds))
		if _, err := cx.OpenWindow(options, func(_ *gpui.Window, cx *gpui.App) gpui.Entity[Example] {
			return cx.New(func(_ *gpui.Context[Example]) *Example {
				return &Example{
					single: slider.NewHandle(),
					pair:   slider.NewHandle(),
					quad:   slider.NewHandle(),
					volume: 40,
					cps:    [2]float64{8, 12},
					limit:  [4]float64{6, 8, 17, 20},
					status: "Drag, click the track, or use the arrow keys.",
				}
			})
		}); err != nil {
			panic(err)
		}
		cx.Activate(true)
	})
}

func main() {
	runExample()
}
