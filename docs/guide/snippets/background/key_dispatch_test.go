package background

import (
	"encoding/json/jsontext"
	"reflect"
	"testing"

	"github.com/megascan/gpui-go"
)

type MoveUp struct{}

func (MoveUp) Name() string            { return "background::MoveUp" }
func (MoveUp) BoxedClone() gpui.Action { return MoveUp{} }
func (MoveUp) PartialEq(other gpui.Action) bool {
	_, ok := other.(MoveUp)
	return ok
}

type MoveDown struct{}

func (MoveDown) Name() string            { return "background::MoveDown" }
func (MoveDown) BoxedClone() gpui.Action { return MoveDown{} }
func (MoveDown) PartialEq(other gpui.Action) bool {
	_, ok := other.(MoveDown)
	return ok
}

func init() {
	gpui.RegisterAction(gpui.ActionData{
		Name:  "background::MoveUp",
		Type:  reflect.TypeFor[MoveUp](),
		Build: func(jsontext.Value) (gpui.Action, error) { return MoveUp{}, nil },
	})
	gpui.RegisterAction(gpui.ActionData{
		Name:  "background::MoveDown",
		Type:  reflect.TypeFor[MoveDown](),
		Build: func(jsontext.Value) (gpui.Action, error) { return MoveDown{}, nil },
	})
}

type menuView struct {
	items       []string
	selected    int
	focusHandle gpui.FocusHandle
}

func newMenuView(cx *gpui.Context[menuView]) *menuView {
	return &menuView{
		items:       []string{"Open", "Save", "Close"},
		focusHandle: cx.FocusHandle(),
	}
}

func (m *menuView) Drop(_ *gpui.App) {
	m.focusHandle.Release()
}

func (m *menuView) FocusHandle(_ *gpui.App) gpui.FocusHandle {
	return m.focusHandle.Clone()
}

func (m *menuView) moveUp(_ MoveUp, _ *gpui.Window, cx *gpui.Context[menuView]) {
	if m.selected > 0 {
		m.selected--
		cx.Notify()
	}
}

func (m *menuView) moveDown(_ MoveDown, _ *gpui.Window, cx *gpui.Context[menuView]) {
	if m.selected < len(m.items)-1 {
		m.selected++
		cx.Notify()
	}
}

func (m *menuView) renderItems() []gpui.IntoElement {
	out := make([]gpui.IntoElement, 0, len(m.items))
	for _, item := range m.items {
		out = append(out, gpui.NewDiv().ChildText(item))
	}
	return out
}

func (m *menuView) Render(_ *gpui.Window, cx *gpui.Context[menuView]) gpui.IntoElement {
	return gpui.NewDiv().
		KeyContext("background_menu").
		TrackFocus(m.focusHandle).
		OnAction(cx.ListenerValue((*menuView).moveUp)).
		OnAction(cx.ListenerValue((*menuView).moveDown)).
		Children(m.renderItems()...)
}

func TestKeyDispatch_ListenerValueOnAction(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		cx := tc.Cx()
		cx.Update(func(cx *gpui.App) {
			cx.BindKeys([]gpui.KeyBinding{
				gpui.NewKeyBinding("up", MoveUp{}, gpui.Some("background_menu")),
				gpui.NewKeyBinding("down", MoveDown{}, gpui.Some("background_menu")),
			})
		})

		menu, vcx := cx.AddWindowView(func(_ *gpui.Window, cx *gpui.Context[menuView]) *menuView {
			return newMenuView(cx)
		})
		defer menu.Release()
		vcx.Focus(menu)

		vcx.SimulateKeystrokes("down down up")

		got := menu.ReadWith(vcx, func(m *menuView, _ *gpui.App) int { return m.selected })
		if got != 1 {
			t.Fatalf("selected = %d, want 1", got)
		}
	})
}
