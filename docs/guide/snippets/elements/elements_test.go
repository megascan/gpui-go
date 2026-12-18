package elements

import (
	"testing"

	"github.com/megascan/gpui-go"
)

type showcaseView struct {
	clicked int
}

func (v *showcaseView) Render(_ *gpui.Window, cx *gpui.Context[showcaseView]) gpui.IntoElement {
	return gpui.NewDiv().
		Flex().
		FlexCol().
		SizeFull().
		Child(card("Title", "Body")).
		Child(toolbar()).
		Child(lengths()).
		Child(colors()).
		Child(button("action", "Click", cx.Listener(func(this *showcaseView, _ *gpui.ClickEvent, _ *gpui.Window, cx *gpui.Context[showcaseView]) {
			this.clicked++
			cx.Notify()
		}))).
		Child(row(true, gpui.Some("subtitle"))).
		Child(statefulRow(0, true)).
		Child(badges()).
		Child(spinner())
}

func TestElements_RenderAndAssets(t *testing.T) {
	if media() == nil {
		t.Fatal("media() returned nil")
	}
	data, ok, err := (Assets{}).Load("assets/check.svg")
	if err != nil || !ok || len(data) == 0 {
		t.Fatalf("Load(assets/check.svg) = (%d bytes, %v, %v), want non-empty ok", len(data), ok, err)
	}
	names, err := (Assets{}).List("assets")
	if err != nil || len(names) == 0 {
		t.Fatalf("List(assets) = (%v, %v), want non-empty list", names, err)
	}

	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[showcaseView]) *showcaseView {
			return &showcaseView{}
		})
		defer view.Release()
		vcx.RunUntilParked()
	})
}
