package elements

import (
	"testing"

	"github.com/megascan/gpui-go"
)

type showcaseView struct {
	saveHandle gpui.FocusHandle
	menu       menuView
	clicks     int
	dragged    bool
}

func (v *showcaseView) Drop(_ *gpui.App) {
	v.saveHandle.Release()
}

func (v *showcaseView) Render(_ *gpui.Window, cx *gpui.Context[showcaseView]) gpui.IntoElement {
	weak := cx.WeakEntity()
	return gpui.NewDiv().
		Flex().
		FlexCol().
		Gap2().
		SizeFull().
		Child(card("Title", "Body")).
		Child(toolbar()).
		Child(lengths()).
		Child(colors()).
		Child(antialias()).
		Child(button("action", "Click", func(_ *gpui.ClickEvent, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(v *showcaseView, cx *gpui.Context[showcaseView]) {
				v.clicks++
				cx.Notify()
			})
		})).
		Child(saveTooltip(v.saveHandle)).
		Child(row(true, gpui.Some("subtitle"))).
		Child(statefulRow(0, true)).
		Child(badges()).
		Child(spinner()).
		Child(animatedMenu(gpui.NewDiv().ID("menu-item").ChildText("Item"))).
		Child(clippedShadow(gpui.NewDiv().Size8())).
		Child(v.menu.presenceMenu()).
		Child(anchoredTrigger(gpui.NewDiv().ChildText("Open"), menuCard())).
		Child(dragCanvas(func(_ gpui.Point[gpui.Pixels]) {
			v.dragged = true
		}))
}

func TestElements_Render(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[showcaseView]) *showcaseView {
			return &showcaseView{
				saveHandle: cx.FocusHandle(),
				menu:       menuView{menuOpen: true},
			}
		})
		defer view.Release()

		vcx.RunUntilParked()
		if media() == nil {
			t.Fatal("media() returned nil")
		}
	})
}

func TestAssets_LoadAndList(t *testing.T) {
	var assets Assets
	data, ok, err := assets.Load("assets/check.svg")
	if err != nil || !ok || len(data) == 0 {
		t.Fatalf("Load(assets/check.svg) = (%d bytes, %v, %v)", len(data), ok, err)
	}
	names, err := assets.List("assets")
	if err != nil || len(names) == 0 {
		t.Fatalf("List(assets) = (%v, %v)", names, err)
	}
}
