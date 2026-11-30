package main

import (
	"os"
	"time"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/examples/internal/support"
	"github.com/megascan/gpui-go/platform"
)

var (
	pageBg    = gpui.Rgb(0x16181d)
	cardBg    = gpui.Rgb(0x23262e)
	cardLine  = gpui.Rgb(0x353945)
	textMain  = gpui.Rgb(0xe8eaf0)
	textMuted = gpui.Rgb(0x9aa0ad)
	accent    = gpui.Rgb(0x6aa7ff)
)

// MotionExample shows the Go-only motion and overlay features: element transforms, anchored
// keyboard tooltips, exit animations, clipped drop shadows and the system reduced-motion setting.
type MotionExample struct {
	buttons  [3]gpui.FocusHandle
	menuOpen bool
	choice   string
}

// Drop releases the focus handles.
func (m *MotionExample) Drop(*gpui.App) {
	for _, handle := range m.buttons {
		handle.Release()
	}
}

func styled(style *gpui.StyleRefinement) *gpui.Styled[*gpui.StyleRefinement] {
	var s gpui.Styled[*gpui.StyleRefinement]
	gpui.BindStyled(&s, style)
	return &s
}

type tip struct{ text string }

func (t *tip) Render(_ *gpui.Window, _ *gpui.Context[tip]) gpui.IntoElement {
	return gpui.NewDiv().
		Px2().
		Py1().
		RoundedMd().
		Bg(gpui.Rgb(0x0c0d10)).
		Border1().
		BorderColor(cardLine).
		TextColor(textMain).
		TextXs().
		ChildText(t.text)
}

func section(title string) *gpui.Div {
	return gpui.NewDiv().
		Flex().
		FlexCol().
		Gap3().
		P4().
		RoundedLg().
		Bg(cardBg).
		Border1().
		BorderColor(cardLine).
		Child(gpui.NewDiv().TextSm().TextColor(textMuted).ChildText(title))
}

func swatch(label string) *gpui.Div {
	return gpui.NewDiv().
		Flex().
		ItemsCenter().
		JustifyCenter().
		Size(gpui.Px(64)).
		RoundedMd().
		Bg(accent.Opacity(0.25)).
		Border1().
		BorderColor(accent).
		TextXs().
		TextColor(textMain).
		ChildText(label)
}

func (m *MotionExample) transforms() *gpui.Div {
	pulse := gpui.WithAnimation(
		swatch("pulse").ID("pulse"),
		"pulse",
		gpui.NewAnimation(1200*time.Millisecond).Repeat().WithEasing(gpui.PulsatingBetween(0, 1)),
		func(el *gpui.Stateful[*gpui.Div], t float32) *gpui.Stateful[*gpui.Div] {
			return el.TransformOrigin(0.5, 1).Scale(0.85 + 0.15*t)
		},
	)
	return section("Transforms: paint-time scale and translate, layout untouched").Child(
		gpui.NewDiv().Flex().FlexRow().Gap4().ItemsEnd().
			Child(swatch("1.0")).
			Child(swatch("0.8").Scale(0.8)).
			Child(swatch("x 1.3").ScaleXY(1.3, 1)).
			Child(swatch("+8, -8").Translate(gpui.Px(8), gpui.Px(-8))).
			Child(pulse).
			Child(swatch("press").ID("press").CursorPointer().Active(func(s *gpui.StyleRefinement) *gpui.StyleRefinement {
				return styled(s).Scale(0.94)
			})),
	)
}

func (m *MotionExample) tooltips() *gpui.Div {
	button := func(i int, label, help string) *gpui.Stateful[*gpui.Div] {
		return gpui.NewDiv().
			ID(label).
			TrackFocus(m.buttons[i]).
			Px3().
			Py1p5().
			RoundedMd().
			Bg(cardLine).
			TextSm().
			TextColor(textMain).
			Border2().
			BorderColor(gpui.TransparentBlack()).
			FocusVisible(func(s *gpui.StyleRefinement) *gpui.StyleRefinement { return styled(s).BorderColor(accent) }).
			ChildText(label).
			Tooltip(func(_ *gpui.Window, cx *gpui.App) gpui.AnyView {
				return gpui.AnyViewFromEntity(cx.New(func(*gpui.Context[tip]) *tip { return &tip{text: help} }))
			}).
			TooltipOptions(gpui.AnchoredTooltipOptions())
	}
	return section("Tooltips: hover or Tab to a button, Escape closes").Child(
		gpui.NewDiv().Flex().FlexRow().Gap3().
			Child(button(0, "Save", "Save the preset (Ctrl+S)")).
			Child(button(1, "Duplicate", "Copy it under a new name")).
			Child(button(2, "Delete", "Remove the preset")),
	)
}

func (m *MotionExample) dropdown(cx *gpui.Context[MotionExample]) *gpui.Div {
	item := func(label string) *gpui.Stateful[*gpui.Div] {
		return gpui.NewDiv().
			ID(label).
			Px3().
			Py1p5().
			RoundedMd().
			TextSm().
			Hover(func(s *gpui.StyleRefinement) *gpui.StyleRefinement { return styled(s).Bg(cardLine) }).
			ChildText(label).
			OnClick(cx.Listener(func(this *MotionExample, _ *gpui.ClickEvent, _ *gpui.Window, cx *gpui.Context[MotionExample]) {
				this.choice, this.menuOpen = label, false
				cx.Notify()
			}))
	}
	menu := gpui.NewPresence("menu", m.menuOpen, func(state gpui.PresenceState) *gpui.Div {
		return gpui.NewDiv().Absolute().Top(gpui.Px(40)).Left0().Child(gpui.NewDeferred(gpui.NewAnchored().Child(
			gpui.NewDiv().
				ID("menu-card").
				Occlude().
				W(gpui.Px(180)).
				P1().
				RoundedLg().
				Bg(cardBg).
				Border1().
				BorderColor(cardLine).
				ShadowLg().
				Opacity(state.Visibility).
				TransformOrigin(0.5, 0).
				Scale(0.95 + 0.05*state.Visibility).
				Child(item("Linear")).
				Child(item("Ease out")).
				Child(item("Spring")),
		)))
	})
	trigger := gpui.NewDiv().
		ID("trigger").
		Px3().
		Py1p5().
		RoundedMd().
		Bg(cardLine).
		TextSm().
		Active(func(s *gpui.StyleRefinement) *gpui.StyleRefinement { return styled(s).Scale(0.96) }).
		ChildText("Easing: " + m.choice).
		OnClick(cx.Listener(func(this *MotionExample, _ *gpui.ClickEvent, _ *gpui.Window, cx *gpui.Context[MotionExample]) {
			this.menuOpen = !this.menuOpen
			cx.Notify()
		}))
	return section("Presence: the menu scales and fades out after it is closed").Child(
		gpui.NewDiv().Relative().Flex().FlexCol().ItemsStart().Child(trigger).Child(menu),
	)
}

func (m *MotionExample) shadows() *gpui.Div {
	ring := func(label string, outsideOnly bool) *gpui.Div {
		shadow := gpui.NewBoxShadow(gpui.Px(0), gpui.Px(6), gpui.NewHsla(0, 0, 0, 0.8)).BlurRadius(gpui.Px(10)).SpreadRadius(gpui.Px(2))
		if outsideOnly {
			shadow = shadow.ClipOutside()
		}
		return gpui.NewDiv().
			Flex().
			ItemsCenter().
			JustifyCenter().
			W(gpui.Px(150)).
			H(gpui.Px(56)).
			RoundedLg().
			Border1().
			BorderColor(accent).
			Shadow([]gpui.BoxShadow{shadow}).
			TextXs().
			TextColor(textMain).
			ChildText(label)
	}
	return section("Shadows: a transparent card, upstream default vs ClipOutside").Child(
		gpui.NewDiv().Flex().FlexRow().Gap6().Pb2().
			Child(ring("Default", false)).
			Child(ring("ClipOutside()", true)),
	)
}

// Render renders the view.
func (m *MotionExample) Render(_ *gpui.Window, cx *gpui.Context[MotionExample]) gpui.IntoElement {
	motion := "Reduce motion: off (system setting)"
	if cx.ReduceMotion() {
		motion = "Reduce motion: on, animations show their final frame"
	}
	return gpui.NewDiv().
		ID("root").
		OnKeyDown(cx.Listener(func(this *MotionExample, ev *gpui.KeyDownEvent, window *gpui.Window, cx *gpui.Context[MotionExample]) {
			switch ev.Keystroke.Key {
			case "tab":
				if ev.Keystroke.Modifiers.Shift {
					window.FocusPrev(cx.App)
				} else {
					window.FocusNext(cx.App)
				}
			}
		})).
		Flex().
		FlexCol().
		Gap4().
		P6().
		SizeFull().
		Bg(pageBg).
		TextColor(textMain).
		Child(m.transforms()).
		Child(m.tooltips()).
		Child(m.dropdown(cx)).
		Child(m.shadows()).
		Child(gpui.NewDiv().TextXs().TextColor(textMuted).ChildText(motion))
}

func newMotionExample(cx *gpui.Context[MotionExample]) *MotionExample {
	m := &MotionExample{choice: "Ease out", menuOpen: os.Getenv("MOTION_MENU_OPEN") != ""}
	for i := range m.buttons {
		m.buttons[i] = cx.FocusHandle().WithTabStop(true).WithTabIndex(i)
	}
	return m
}

func main() {
	platform.Application().Run(func(cx *gpui.App) {
		if !support.LoadFonts(cx) {
			return
		}
		options := gpui.DefaultWindowOptions()
		if _, err := cx.OpenWindow(options, func(window *gpui.Window, cx *gpui.App) gpui.Entity[MotionExample] {
			return cx.New(newMotionExample)
		}); err != nil {
			panic(err)
		}
		cx.Activate(true)
	})
}
