package ui

import (
	"time"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

// TooltipStyle configures how TextTooltip and TooltipWithShortcut style the tooltip box.
type TooltipStyle struct {
	// Container styles the tooltip root element; nil uses a high-contrast dark pill.
	Container func(*gpui.Stateful[*gpui.Div]) *gpui.Stateful[*gpui.Div]
	// Shortcut styles the keyboard shortcut badge in TooltipWithShortcut; nil uses a subtle pill.
	Shortcut func(*gpui.Div) *gpui.Div
}

type tooltipView struct {
	id       gpui.ElementID
	authorID gpui.SharedString
	label    string
	shortcut string
	build    func(*gpui.Window, *gpui.App) gpui.IntoElement
	style    TooltipStyle
}

func (v *tooltipView) Render(window *gpui.Window, cx *gpui.Context[tooltipView]) gpui.IntoElement {
	el := gpui.NewDiv().ID(v.id).Role(a11y.RoleTooltip)
	if v.authorID != "" {
		el = el.AccessibilityID(v.authorID)
	} else if s := v.id.String(); s != "" {
		el = el.AccessibilityID(gpui.SharedString(s))
	}
	if v.label != "" {
		el = el.AriaLabel(gpui.SharedString(v.label))
	}
	if v.shortcut != "" {
		el = el.AriaKeyshortcuts(gpui.SharedString(v.shortcut))
	}
	if v.style.Container != nil {
		el = v.style.Container(el)
	}
	if v.build != nil {
		if child := v.build(window, cx.App); child != nil {
			el = el.Child(child)
		}
	}
	return el
}

// TooltipView returns a tooltip builder wrapping build's element in a stateful Div with a11y.RoleTooltip.
func TooltipView(id gpui.ElementID, build func(*gpui.Window, *gpui.App) gpui.IntoElement) func(*gpui.Window, *gpui.App) gpui.AnyView {
	return func(_ *gpui.Window, cx *gpui.App) gpui.AnyView {
		return gpui.AnyViewFromEntity(cx.New(func(*gpui.Context[tooltipView]) *tooltipView {
			return &tooltipView{id: id, build: build}
		}))
	}
}

// TextTooltip returns a tooltip builder rendering text inside a RoleTooltip container.
func TextTooltip(text string, style TooltipStyle) func(*gpui.Window, *gpui.App) gpui.AnyView {
	return TooltipWithShortcut(text, "", style)
}

// TooltipWithShortcut returns a tooltip builder rendering text and an optional keyboard shortcut hint.
func TooltipWithShortcut(text, shortcut string, style TooltipStyle) func(*gpui.Window, *gpui.App) gpui.AnyView {
	return tooltipWithShortcutAndAuthorID(text, shortcut, style, "")
}

func tooltipWithShortcutAndAuthorID(text, shortcut string, style TooltipStyle, authorID gpui.SharedString) func(*gpui.Window, *gpui.App) gpui.AnyView {
	if style.Container == nil {
		style.Container = defaultTooltipContainer
	}
	return func(_ *gpui.Window, cx *gpui.App) gpui.AnyView {
		return gpui.AnyViewFromEntity(cx.New(func(*gpui.Context[tooltipView]) *tooltipView {
			return &tooltipView{
				id:       gpui.ElementIDName("ui-tooltip"),
				authorID: authorID,
				label:    text,
				shortcut: shortcut,
				style:    style,
				build: func(_ *gpui.Window, _ *gpui.App) gpui.IntoElement {
					if shortcut == "" {
						return gpui.NewDiv().ChildText(text)
					}
					badge := gpui.NewDiv().ChildText(shortcut)
					if style.Shortcut != nil {
						badge = style.Shortcut(badge)
					} else {
						badge = defaultTooltipShortcut(badge)
					}
					return gpui.NewDiv().
						Flex().
						FlexRow().
						ItemsCenter().
						Gap(gpui.Px(8)).
						Child(gpui.NewDiv().ChildText(text)).
						Child(badge)
				},
			}
		}))
	}
}

type tooltipConfig struct {
	options   gpui.TooltipOptions
	style     TooltipStyle
	shortcut  string
	hoverable bool
}

// TooltipOption customizes WithTooltip.
type TooltipOption func(*tooltipConfig)

// TooltipPlacement overrides where the anchored tooltip is placed relative to the element.
func TooltipPlacement(p gpui.TooltipPlacement) TooltipOption {
	return func(c *tooltipConfig) {
		c.options.Placement = p
	}
}

// TooltipDelay overrides the hover delay before showing the tooltip.
func TooltipDelay(d time.Duration) TooltipOption {
	return func(c *tooltipConfig) {
		c.options.ShowDelay = gpui.Some(d)
	}
}

// TooltipStyleOpt sets the TooltipStyle used to render the tooltip.
func TooltipStyleOpt(s TooltipStyle) TooltipOption {
	return func(c *tooltipConfig) {
		c.style = s
	}
}

// TooltipShortcut displays a keyboard shortcut hint alongside the tooltip text.
func TooltipShortcut(shortcut string) TooltipOption {
	return func(c *tooltipConfig) {
		c.shortcut = shortcut
	}
}

// TooltipHoverable keeps the tooltip visible while the pointer moves over the tooltip itself.
func TooltipHoverable(hoverable bool) TooltipOption {
	return func(c *tooltipConfig) {
		c.hoverable = hoverable
	}
}

// WithTooltip attaches an accessible anchored tooltip (gpui.AnchoredTooltipOptions with RoleTooltip)
// to el, applying any optional overrides. Tooltips are hoverable by default.
func WithTooltip(el *gpui.Stateful[*gpui.Div], text string, opts ...TooltipOption) *gpui.Stateful[*gpui.Div] {
	cfg := tooltipConfig{
		options:   gpui.AnchoredTooltipOptions(),
		hoverable: true,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	authorID := tooltipAuthorID(el)
	if text != "" && !el.Interactivity().HasAriaDescription() {
		el = el.AriaDescription(gpui.SharedString(text))
	}
	if cfg.shortcut != "" && !el.Interactivity().HasAriaKeyshortcuts() {
		el = el.AriaKeyshortcuts(gpui.SharedString(cfg.shortcut))
	}
	builder := tooltipWithShortcutAndAuthorID(text, cfg.shortcut, cfg.style, authorID)
	if cfg.hoverable {
		el = el.HoverableTooltip(builder)
	} else {
		el = el.Tooltip(builder)
	}
	return el.TooltipOptions(cfg.options)
}

func tooltipAuthorID(el *gpui.Stateful[*gpui.Div]) gpui.SharedString {
	if id, ok := el.Interactivity().ElementID.Get(); ok {
		if s := id.String(); s != "" {
			return gpui.SharedString("ui-tooltip-" + s)
		}
	}
	return gpui.SharedString("ui-tooltip")
}

func defaultTooltipContainer(el *gpui.Stateful[*gpui.Div]) *gpui.Stateful[*gpui.Div] {
	return el.
		Px(gpui.Px(8)).
		Py(gpui.Px(4)).
		Rounded(gpui.Px(6)).
		Bg(gpui.Black().Opacity(0.88)).
		TextColor(gpui.White()).
		TextSize(gpui.Px(12))
}

func defaultTooltipShortcut(el *gpui.Div) *gpui.Div {
	return el.
		Px(gpui.Px(5)).
		Py(gpui.Px(1)).
		Rounded(gpui.Px(4)).
		Bg(gpui.White().Opacity(0.16)).
		TextSize(gpui.Px(11))
}
