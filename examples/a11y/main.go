// Command a11y is the accessibility (AccessKit) demo app.
//
// It uses GPUI's accessibility APIs to attach structured information to the element tree, so
// assistive technology can see and interact with the UI programmatically: a heading, a spin
// button counter with Increment and Decrement actions, a reset button, a switch and a list of
// three tasks, in a window titled "GPUI Accessibility Demo".
package main

import (
	"encoding/json/jsontext"
	"fmt"
	"log/slog"
	"reflect"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/examples/internal/support"
	"github.com/megascan/gpui-go/platform"
	"github.com/megascan/gpui-go/ui"
)

// Tab moves focus to the next tab stop.
type Tab struct{}

// Name returns the action name.
func (Tab) Name() string { return "a11y_example::Tab" }

// BoxedClone clones the action.
func (Tab) BoxedClone() gpui.Action { return Tab{} }

// PartialEq reports whether other is a Tab.
func (Tab) PartialEq(other gpui.Action) bool {
	_, ok := other.(Tab)
	return ok
}

// TabPrev moves focus to the previous tab stop.
type TabPrev struct{}

// Name returns the action name.
func (TabPrev) Name() string { return "a11y_example::TabPrev" }

// BoxedClone clones the action.
func (TabPrev) BoxedClone() gpui.Action { return TabPrev{} }

// PartialEq reports whether other is a TabPrev.
func (TabPrev) PartialEq(other gpui.Action) bool {
	_, ok := other.(TabPrev)
	return ok
}

func init() {
	gpui.RegisterAction(gpui.ActionData{
		Name:  "a11y_example::Tab",
		Type:  reflect.TypeFor[Tab](),
		Build: func(jsontext.Value) (gpui.Action, error) { return Tab{}, nil },
	})
	gpui.RegisterAction(gpui.ActionData{
		Name:  "a11y_example::TabPrev",
		Type:  reflect.TypeFor[TabPrev](),
		Build: func(jsontext.Value) (gpui.Action, error) { return TabPrev{}, nil },
	})
}

// A11yDemo is the a11y example view.
type A11yDemo struct {
	focusHandle gpui.FocusHandle
	count       int32
	enabled     bool
}

// NewA11yDemo creates the view and focuses it.
func NewA11yDemo(window *gpui.Window, cx *gpui.Context[A11yDemo]) *A11yDemo {
	focusHandle := cx.FocusHandle()
	window.Focus(focusHandle, cx.App)
	return &A11yDemo{
		focusHandle: focusHandle,
		count:       0,
		enabled:     false,
	}
}

// Drop releases the view's focus handle.
func (d *A11yDemo) Drop(_ *gpui.App) {
	d.focusHandle.Release()
}

func actionListener[A any](listener func(event *A, window *gpui.Window, cx *gpui.App)) func(action A, window *gpui.Window, cx *gpui.App) {
	return func(action A, window *gpui.Window, cx *gpui.App) {
		listener(&action, window, cx)
	}
}

// Render renders the view.
func (d *A11yDemo) Render(window *gpui.Window, cx *gpui.Context[A11yDemo]) gpui.IntoElement {
	weak := cx.WeakEntity()

	labels := []string{"Write code", "Run tests", "Ship it"}
	tasks := make([]gpui.IntoElement, 0, len(labels))
	for i, label := range labels {
		tasks = append(tasks, gpui.NewDiv().
			ID(gpui.ElementIDNamedInteger("task", uint64(i))).
			Role(a11y.RoleListItem).
			AriaLabel(gpui.SharedString(label)).
			AriaPositionInSet(i+1).
			AriaSizeOfSet(3).
			Py1().
			Px2().
			Child(gpui.TextMacro(gpui.SharedString(fmt.Sprintf("%d. %s", i+1, label)))))
	}

	return gpui.NewDiv().
		ID("root").
		Role(a11y.RoleApplication).
		AriaLabel("Accessibility Demo").
		TrackFocus(d.focusHandle).
		OnAction(actionListener(cx.Listener(func(_ *A11yDemo, _ *Tab, window *gpui.Window, cx *gpui.Context[A11yDemo]) {
			window.FocusNext(cx.App)
		}))).
		OnAction(actionListener(cx.Listener(func(_ *A11yDemo, _ *TabPrev, window *gpui.Window, cx *gpui.Context[A11yDemo]) {
			window.FocusPrev(cx.App)
		}))).
		SizeFull().
		Flex().
		FlexCol().
		Gap4().
		P4().
		Bg(gpui.Rgb(0x1e1e2e)).
		TextColor(gpui.Rgb(0xcdd6f4)).
		Child(
			gpui.NewDiv().
				ID("heading").
				Role(a11y.RoleHeading).
				AriaLevel(1).
				AriaLabel("Accessibility Demo").
				TextXl().
				FontWeight(gpui.FontWeightBold).
				Child(gpui.TextMacro("Accessibility Demo")),
		).
		Child(
			gpui.NewDiv().
				Flex().
				ItemsCenter().
				Gap3().
				Child(
					gpui.NewDiv().
						ID("counter").
						Focusable().
						TabStop(true).
						Role(a11y.RoleSpinButton).
						AriaLabel(gpui.SharedString(fmt.Sprintf("Counter: %d", d.count))).
						AriaNumericValue(float64(d.count)).
						AriaMinNumericValue(0.0).
						OnA11yAction(a11y.ActionIncrement, func() func(a11y.ActionData, *gpui.Window, *gpui.App) {
							this := cx.WeakEntity()
							return func(_ a11y.ActionData, _ *gpui.Window, cx *gpui.App) {
								_ = this.Update(cx, func(this *A11yDemo, cx *gpui.Context[A11yDemo]) {
									this.count++
									cx.Notify()
								})
							}
						}()).
						OnA11yAction(a11y.ActionDecrement, func() func(a11y.ActionData, *gpui.Window, *gpui.App) {
							this := cx.WeakEntity()
							return func(_ a11y.ActionData, _ *gpui.Window, cx *gpui.App) {
								_ = this.Update(cx, func(this *A11yDemo, cx *gpui.Context[A11yDemo]) {
									this.count = max(this.count-1, 0)
									cx.Notify()
								})
							}
						}()).
						OnClick(cx.Listener(func(this *A11yDemo, _ *gpui.ClickEvent, _ *gpui.Window, cx *gpui.Context[A11yDemo]) {
							this.count++
							cx.Notify()
						})).
						Px3().
						Py1().
						RoundedMd().
						Bg(gpui.Rgb(0x89b4fa)).
						TextColor(gpui.Rgb(0x1e1e2e)).
						CursorPointer().
						FocusVisible(ui.DefaultFocusRing).
						Child(gpui.TextMacro(gpui.SharedString(fmt.Sprintf("Count: %d", d.count)))),
				).
				Child(
					ui.Button(ui.ButtonOptions{
						ID:        gpui.ElementIDName("reset"),
						Label:     "Reset",
						AriaLabel: "Reset counter",
						OnClick: cx.Listener(func(this *A11yDemo, _ *gpui.ClickEvent, _ *gpui.Window, cx *gpui.Context[A11yDemo]) {
							this.count = 0
							cx.Notify()
						}),
						Style: ui.ButtonStyle{
							Container: func(el *gpui.Stateful[*gpui.Div], _ ui.ButtonState) *gpui.Stateful[*gpui.Div] {
								return el.
									Px3().
									Py1().
									RoundedMd().
									Bg(gpui.Rgb(0x585b70))
							},
						},
					}, window, cx.App),
				),
		).
		Child(
			ui.Switch(ui.SwitchOptions{
				ID:      gpui.ElementIDName("toggle"),
				Checked: d.enabled,
				Label:   "Enable feature",
				OnChange: func(checked bool, _ *gpui.Window, app *gpui.App) {
					_ = weak.Update(app, func(this *A11yDemo, cx *gpui.Context[A11yDemo]) {
						this.enabled = checked
						cx.Notify()
					})
				},
				Style: ui.SwitchStyle{
					TrackWidth:  gpui.Px(44.),
					TrackHeight: gpui.Px(24.),
					ThumbInset:  gpui.Px(2.),
					Track: func(st ui.SwitchState) gpui.IntoElement {
						bg := gpui.Rgb(0x585b70)
						if st.Checked {
							bg = gpui.Rgb(0x89b4fa)
						}
						return gpui.NewDiv().SizeFull().RoundedFull().Bg(bg)
					},
					Thumb: func(_ ui.SwitchState) gpui.IntoElement {
						return gpui.NewDiv().Size(gpui.Px(20.)).RoundedFull().Bg(gpui.White())
					},
					Container: func(el *gpui.Stateful[*gpui.Div], _ ui.SwitchState) *gpui.Stateful[*gpui.Div] {
						return el.Rounded(gpui.Px(4))
					},
				},
			}, window, cx.App),
		).
		Child(
			gpui.NewDiv().
				ID("task-list").
				Role(a11y.RoleList).
				AriaLabel("Tasks").
				Flex().
				FlexCol().
				Gap1().
				Children(tasks...),
		)
}

func runExample() {
	platform.Application().Run(func(cx *gpui.App) {
		if !support.LoadFonts(cx) {
			return
		}
		cx.BindKeys([]gpui.KeyBinding{
			gpui.NewKeyBinding("tab", Tab{}, gpui.None[string]()),
			gpui.NewKeyBinding("shift-tab", TabPrev{}, gpui.None[string]()),
		})

		bounds := gpui.BoundsCentered(gpui.None[gpui.DisplayID](), gpui.NewSize(gpui.Px(500.), gpui.Px(400.0)), cx)
		options := gpui.DefaultWindowOptions()
		options.WindowBounds = gpui.Some(gpui.WindowBoundsWindowed(bounds))
		options.Titlebar = gpui.Some(gpui.TitlebarOptions{
			Title:                gpui.Some[gpui.SharedString]("GPUI Accessibility Demo"),
			TrafficLightPosition: gpui.None[gpui.Point[gpui.Pixels]](),
		})
		if _, err := cx.OpenWindow(options, func(window *gpui.Window, cx *gpui.App) gpui.Entity[A11yDemo] {
			return cx.New(func(cx *gpui.Context[A11yDemo]) *A11yDemo { return NewA11yDemo(window, cx) })
		}); err != nil {
			panic(err)
		}

		cx.Activate(true)
	})
}

func main() {
	slog.SetLogLoggerLevel(slog.LevelInfo)
	runExample()
}
