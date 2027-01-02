package textinput

import (
	"fmt"
	"strings"
	"testing"

	"github.com/megascan/gpui-go"
)

func makeMultilineBenchDoc(lines int) string {
	var b strings.Builder
	b.Grow(lines * 64)
	for i := range lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "Line %04d: the quick brown fox jumps over the lazy dog 1234567890", i)
	}
	return b.String()
}

func setupMultilineBench(b *testing.B, lines int, fixedHeight bool) (*gpui.TestAppContext, *gpui.VisualTestContext, gpui.Entity[styledMultilineHost]) {
	b.Helper()
	dispatcher := gpui.NewTestDispatcher(0)
	tcx := gpui.TestAppContextBuild(dispatcher, gpui.None[string]())
	opts := Options{
		Text:      makeMultilineBenchDoc(lines),
		Multiline: true,
	}
	var fh gpui.Option[gpui.Pixels]
	if fixedHeight {
		fh = gpui.Some(gpui.Px(200))
		opts.Style = Style{
			Container: func(el *gpui.Stateful[*gpui.Div], _ State) *gpui.Stateful[*gpui.Div] {
				return el.W(gpui.Px(360)).H(gpui.Px(200))
			},
		}
	}
	view, vcx := tcx.AddWindowView(func(_ *gpui.Window, cx *gpui.Context[styledMultilineHost]) *styledMultilineHost {
		input := cx.New(func(cx *gpui.Context[TextInput]) *TextInput { return New(cx, opts) })
		return &styledMultilineHost{
			input:       input,
			width:       gpui.Px(360),
			fixedHeight: fh,
		}
	})
	vcx.Update(func(window *gpui.Window, cx *gpui.App) {
		window.ActivateWindow()
		view.Read(cx).input.Read(cx).Focus(window, cx)
	})
	vcx.RunUntilParked()
	return tcx, vcx, view
}

func teardownMultilineBench(tcx *gpui.TestAppContext, view gpui.Entity[styledMultilineHost]) {
	view.Release()
	tcx.Update(func(cx *gpui.App) { cx.Quit() })
	tcx.RunUntilParked()
}

func benchMultilineBlink(b *testing.B, lines int, fixedHeight bool) {
	tcx, vcx, view := setupMultilineBench(b, lines, fixedHeight)
	defer teardownMultilineBench(tcx, view)

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		vcx.Update(func(_ *gpui.Window, cx *gpui.App) {
			view.Read(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
				in.caretOn = !in.caretOn
				cx.Notify()
			})
		})
		vcx.Update(func(window *gpui.Window, cx *gpui.App) {
			window.Refresh()
			cx.RefreshWindows()
		})
	}
	b.StopTimer()
}

func benchMultilineScroll(b *testing.B, lines int) {
	tcx, vcx, view := setupMultilineBench(b, lines, true)
	defer teardownMultilineBench(tcx, view)

	var maxScrollY gpui.Pixels
	vcx.Update(func(_ *gpui.Window, cx *gpui.App) {
		in := view.Read(cx).input.Read(cx)
		maxScrollY = max(gpui.PixelsZero, in.contentH-in.textBounds.Size.Height)
	})

	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		var nextY gpui.Pixels
		if maxScrollY > 0 {
			nextY = gpui.Pixels(float32((i*37)%1000) / 1000.0 * float32(maxScrollY))
		}
		vcx.Update(func(_ *gpui.Window, cx *gpui.App) {
			view.Read(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
				in.scrollY = nextY
				in.scrollToCaret = false
				cx.Notify()
			})
		})
		vcx.Update(func(window *gpui.Window, cx *gpui.App) {
			window.Refresh()
			cx.RefreshWindows()
		})
	}
	b.StopTimer()
}

func BenchmarkMultilineTextInput_FixedHeight_Blink(b *testing.B) {
	for _, lines := range []int{50, 200, 1000} {
		b.Run(fmt.Sprintf("%dLines", lines), func(b *testing.B) {
			benchMultilineBlink(b, lines, true)
		})
	}
}

func BenchmarkMultilineTextInput_AutoHeight_Blink(b *testing.B) {
	for _, lines := range []int{50, 200, 1000} {
		b.Run(fmt.Sprintf("%dLines", lines), func(b *testing.B) {
			benchMultilineBlink(b, lines, false)
		})
	}
}

func BenchmarkMultilineTextInput_FixedHeight_Scroll_1000Lines(b *testing.B) {
	benchMultilineScroll(b, 1000)
}

func BenchmarkMultilineTextInput_FixedHeight_Scroll(b *testing.B) {
	for _, lines := range []int{50, 200, 1000} {
		b.Run(fmt.Sprintf("%dLines", lines), func(b *testing.B) {
			benchMultilineScroll(b, lines)
		})
	}
}
