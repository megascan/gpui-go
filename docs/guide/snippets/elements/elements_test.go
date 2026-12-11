package elements

import (
	"testing"

	"github.com/megascan/gpui-go"
)

func TestResponsivePane_BoundsAndSizeChanged(t *testing.T) {
	type snapshot struct {
		bounds     gpui.Bounds[gpui.Pixels]
		size       gpui.Size[gpui.Pixels]
		sizeEvents int
	}
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		pane, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[ResponsivePane]) *ResponsivePane {
			return &ResponsivePane{top: gpui.Px(10), width: gpui.Px(120), height: gpui.Px(60)}
		})
		defer pane.Release()
		vcx.RunUntilParked()

		read := func() snapshot {
			return pane.ReadWith(vcx, func(p *ResponsivePane, _ *gpui.App) snapshot {
				return snapshot{bounds: p.lastBounds, size: p.lastSize, sizeEvents: p.sizeEvents}
			})
		}

		got := read()
		if got.bounds.Origin.Y != gpui.Px(10) || got.size != gpui.NewSize(gpui.Px(120), gpui.Px(60)) || got.sizeEvents != 1 {
			t.Fatalf("initial %+v", got)
		}

		pane.Update(vcx, func(p *ResponsivePane, cx *gpui.Context[ResponsivePane]) {
			p.top = gpui.Px(30)
			cx.Notify()
		})
		vcx.RunUntilParked()

		got = read()
		if got.bounds.Origin.Y != gpui.Px(30) || got.sizeEvents != 1 {
			t.Fatalf("after origin shift %+v, want y=30 and sizeEvents=1", got)
		}

		pane.Update(vcx, func(p *ResponsivePane, cx *gpui.Context[ResponsivePane]) {
			p.width = gpui.Px(200)
			cx.Notify()
		})
		vcx.RunUntilParked()

		got = read()
		if got.size.Width != gpui.Px(200) || got.sizeEvents != 2 {
			t.Fatalf("after resize %+v, want width=200 and sizeEvents=2", got)
		}
	})
}

func TestDynamicTexture_UpdateImageAPIs(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		tex, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[DynamicTexture]) *DynamicTexture {
			return NewDynamicTexture()
		})
		defer tex.Release()
		vcx.RunUntilParked()

		vcx.Update(func(window *gpui.Window, cx *gpui.App) {
			if err := tex.Read(cx).ReplaceFrame(window, 0, 255, 0, 255); err != nil {
				t.Fatalf("ReplaceFrame: %v", err)
			}
			if err := tex.Read(cx).ReplaceAllFrames(window, cx, 255, 255, 0, 255); err != nil {
				t.Fatalf("ReplaceAllFrames: %v", err)
			}
		})
	})
}
