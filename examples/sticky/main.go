package main

import (
	"fmt"
	"os"
	"strconv"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/examples/internal/support"
	"github.com/megascan/gpui-go/platform"
	"github.com/megascan/gpui-go/sticky"
)

var (
	colorBg     = gpui.Rgb(0x1e2127)
	colorPanel  = gpui.Rgb(0x252931)
	colorText   = gpui.Rgb(0xdcdfe4)
	colorMuted  = gpui.Rgb(0x7f848e)
	colorAccent = gpui.Rgb(0xe5c07b)
	colorLine   = gpui.Rgb(0x3e4451)
)

type item struct{ name, about string }

type group struct {
	name  string
	items []item
}

var groups = []group{
	{"Tempo", []item{{"Drift", "Speed wanders slowly"}, {"Wave", "Speed rises and falls in a smooth cycle"}, {"Warm-up", "Starts slow and settles into the target speed"}, {"Fatigue", "Slows down the longer you hold"}}},
	{"Events", []item{{"Doubles", "Some clicks register twice"}, {"Bursts", "Quick runs of clicks with pauses between"}, {"Clusters", "Tight clusters of clicks, like drag clicking"}, {"Butterfly", "Gaps alternate between long and short"}, {"Stutter", "Brief hesitations now and then"}, {"Quick taps", "Some gaps are cut much shorter"}}},
	{"Hold", []item{{"Fixed", "Every press lasts the same time"}, {"Range", "Press length varies inside a band"}, {"Recorded", "Press lengths from a recording"}}},
}

// Example is the sticky header example view.
type Example struct {
	handle    sticky.Handle
	collapsed [3]bool
	status    string
	start     gpui.Pixels
	frames    int
}

func (e *Example) header(cx *gpui.Context[Example], i int) func(bool) gpui.IntoElement {
	weak := cx.WeakEntity()
	g := groups[i]
	return func(_ bool) gpui.IntoElement {
		mark := "v"
		if e.collapsed[i] {
			mark = ">"
		}
		return gpui.NewDiv().ID(fmt.Sprintf("header-%d", i)).Flex().FlexRow().ItemsCenter().Gap2().
			H(gpui.Px(36)).Px(gpui.Px(14)).Bg(colorPanel).BorderB1().BorderColor(colorLine).
			TextSize(gpui.Px(12)).TextColor(colorAccent).
			Child(gpui.NewDiv().Flex1().ChildText(g.name)).
			Child(gpui.NewDiv().TextColor(colorMuted).ChildText(fmt.Sprintf("%d  %s", len(g.items), mark))).
			OnClick(func(_ *gpui.ClickEvent, _ *gpui.Window, cx *gpui.App) {
				_ = weak.Update(cx, func(e *Example, cx *gpui.Context[Example]) {
					e.collapsed[i] = !e.collapsed[i]
					e.status = "Toggled " + g.name
					cx.Notify()
				})
			})
	}
}

// Render draws the menu.
func (e *Example) Render(window *gpui.Window, cx *gpui.Context[Example]) gpui.IntoElement {
	if e.start > 0 && e.frames < 60 {
		e.frames++
		e.handle.Scroll().SetOffset(gpui.NewPoint(gpui.Px(0), -e.start))
		window.RequestAnimationFrame()
	}
	sections := make([]sticky.Section, 0, len(groups))
	for i, g := range groups {
		var rows []gpui.IntoElement
		if !e.collapsed[i] {
			for j, it := range g.items {
				rows = append(rows, gpui.NewDiv().ID(fmt.Sprintf("row-%d-%d", i, j)).Flex().FlexCol().Gap1().
					Px(gpui.Px(14)).Py(gpui.Px(10)).
					Child(gpui.NewDiv().TextSize(gpui.Px(14)).TextColor(colorText).ChildText(it.name)).
					Child(gpui.NewDiv().TextSize(gpui.Px(13)).TextColor(colorMuted).ChildText(it.about)))
			}
		}
		sections = append(sections, sticky.Section{Header: e.header(cx, i), Rows: rows})
	}
	return gpui.NewDiv().SizeFull().Bg(colorBg).Flex().FlexCol().P(gpui.Px(16)).Gap2().
		Child(gpui.NewDiv().TextColor(colorText).TextSize(gpui.Px(14)).ChildText("Add layer")).
		Child(sticky.New(e.handle, sticky.Options{ID: gpui.ElementIDName("menu"), Sections: sections}).
			Flex1().Rounded(gpui.Px(8)).Border1().BorderColor(colorLine)).
		Child(gpui.NewDiv().H(gpui.Px(16)).TextSize(gpui.Px(12)).TextColor(colorMuted).ChildText(e.status))
}

func runExample() {
	start, _ := strconv.ParseFloat(os.Getenv("STICKY_SCROLL"), 32)
	platform.Application().Run(func(cx *gpui.App) {
		if !support.LoadFonts(cx) {
			return
		}
		bounds := gpui.BoundsCentered(gpui.None[gpui.DisplayID](), gpui.NewSize(gpui.Px(360), gpui.Px(420)), cx)
		options := gpui.DefaultWindowOptions()
		options.WindowBounds = gpui.Some(gpui.WindowBoundsWindowed(bounds))
		if _, err := cx.OpenWindow(options, func(_ *gpui.Window, cx *gpui.App) gpui.Entity[Example] {
			return cx.New(func(_ *gpui.Context[Example]) *Example {
				return &Example{handle: sticky.NewHandle(), start: gpui.Px(float32(start)), status: "Scroll: headers pin and push. Click one to collapse."}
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
