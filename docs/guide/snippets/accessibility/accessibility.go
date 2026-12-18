// Package accessibilityguide holds the compiled snippets of docs/accessibility.md.
package accessibilityguide

import (
	"unicode/utf8"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

// Slider is a view that handles a11y.ActionIncrement via OnA11yAction.
type Slider struct {
	position int
}

func myCoolSlider() *gpui.Div {
	return gpui.NewDiv().Size8()
}

// Render renders the slider view.
func (s *Slider) Render(_ *gpui.Window, cx *gpui.Context[Slider]) gpui.IntoElement {
	this := cx.WeakEntity()
	return gpui.NewDiv().
		ID("my-slider").
		Role(a11y.RoleSlider).
		AriaLabel("Volume").
		AriaNumericValue(float64(s.position)).
		OnA11yAction(a11y.ActionIncrement, func(_ a11y.ActionData, _ *gpui.Window, cx *gpui.App) {
			_ = this.Update(cx, func(slider *Slider, cx *gpui.Context[Slider]) {
				slider.position += 1
				cx.Notify()
			})
		}).
		Child(myCoolSlider())
}

type myPrepaintState struct{}

// MyCustomTextField is a custom element that exposes synthetic RoleTextRun children.
type MyCustomTextField struct {
	id     gpui.ElementID
	text   string
	cursor int
}

var (
	_ gpui.Element[struct{}, myPrepaintState]            = (*MyCustomTextField)(nil)
	_ gpui.ElementA11y                                   = (*MyCustomTextField)(nil)
	_ gpui.ElementA11ySyntheticChildren[myPrepaintState] = (*MyCustomTextField)(nil)
	_ gpui.IntoElement                                   = (*MyCustomTextField)(nil)
)

// IntoAnyElement converts the field into an AnyElement.
func (f *MyCustomTextField) IntoAnyElement() gpui.AnyElement {
	return gpui.NewAnyElement(f)
}

// ElementID returns the field's element ID.
func (f *MyCustomTextField) ElementID() (gpui.ElementID, bool) {
	return f.id, true
}

// SourceLocation returns nil.
func (f *MyCustomTextField) SourceLocation() *gpui.SourceLocation {
	return nil
}

// RequestLayout requests a fixed layout box for the field.
func (f *MyCustomTextField) RequestLayout(_ *gpui.GlobalElementID, _ *gpui.InspectorElementID, window *gpui.Window, cx *gpui.App) (gpui.LayoutID, struct{}) {
	return window.RequestLayout(gpui.Style{}, nil, cx), struct{}{}
}

// Prepaint returns the prepaint state for the field.
func (f *MyCustomTextField) Prepaint(_ *gpui.GlobalElementID, _ *gpui.InspectorElementID, _ gpui.Bounds[gpui.Pixels], _ *struct{}, _ *gpui.Window, _ *gpui.App) myPrepaintState {
	return myPrepaintState{}
}

// Paint is a no-op for this headless snippet element.
func (f *MyCustomTextField) Paint(_ *gpui.GlobalElementID, _ *gpui.InspectorElementID, _ gpui.Bounds[gpui.Pixels], _ *struct{}, _ *myPrepaintState, _ *gpui.Window, _ *gpui.App) {
}

// A11yRole reports the element as a text input.
func (f *MyCustomTextField) A11yRole() (a11y.Role, bool) {
	return a11y.RoleTextInput, true
}

// WriteA11yInfo writes additional accessibility properties onto node.
func (f *MyCustomTextField) WriteA11yInfo(node *a11y.Node) {}

// ElementA11ySyntheticChildren adds a synthetic RoleTextRun child and sets the caret selection.
func (f *MyCustomTextField) ElementA11ySyntheticChildren(prepaint *myPrepaintState, builder *gpui.A11ySubtreeBuilder) {
	run := a11y.NewNode(a11y.RoleTextRun)
	run.SetValue(f.text)
	lengths := make([]uint8, 0, len(f.text))
	for _, r := range f.text {
		lengths = append(lengths, uint8(utf8.RuneLen(r)))
	}
	run.SetCharacterLengths(lengths)

	runID := builder.SyntheticNodeID(0)
	builder.PushChild(runID, run)

	caret := a11y.TextPosition{Node: runID, CharacterIndex: f.cursor}
	builder.ParentNode().SetTextSelection(a11y.TextSelection{Anchor: caret, Focus: caret})
}

// CustomTextFieldView wraps MyCustomTextField for testing.
type CustomTextFieldView struct {
	text   string
	cursor int
}

// Render renders the custom text field.
func (v *CustomTextFieldView) Render(_ *gpui.Window, _ *gpui.Context[CustomTextFieldView]) gpui.IntoElement {
	return &MyCustomTextField{
		id:     gpui.ElementIDName("my-text-field"),
		text:   v.text,
		cursor: v.cursor,
	}
}

// MotionView renders a label reflecting App.ReduceMotion.
type MotionView struct{}

// Render renders the motion status label.
func (v *MotionView) Render(_ *gpui.Window, cx *gpui.Context[MotionView]) gpui.IntoElement {
	status := "Animations enabled"
	if cx.ReduceMotion() {
		status = "Reduced motion active"
	}
	return gpui.NewDiv().
		ID("motion-status").
		Role(a11y.RoleLabel).
		AriaLabel(gpui.SharedString(status)).
		Child(gpui.NewTextInaccessible(gpui.SharedString(status)))
}
