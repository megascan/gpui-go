package gpui

import (
	"testing"

	"github.com/megascan/gpui-go/a11y"
)

func TestAriaDisabledLiveHasPopup(t *testing.T) {
	d := NewDiv().ID("x").AriaDisabled(true).AriaLive(a11y.LiveAssertive).AriaHasPopup(a11y.HasPopupDialog)
	node := a11y.NewNode(a11y.RoleButton)
	d.Interactivity().writeA11yInfo(&node)
	if !node.IsDisabled() {
		t.Fatal("disabled not written")
	}
	if live, ok := node.Live(); !ok || live != a11y.LiveAssertive {
		t.Fatalf("live = %v %v", live, ok)
	}
	if popup, ok := node.HasPopup(); !ok || popup != a11y.HasPopupDialog {
		t.Fatalf("popup = %v %v", popup, ok)
	}
	off := a11y.NewNode(a11y.RoleButton)
	NewDiv().ID("y").AriaDisabled(false).Interactivity().writeA11yInfo(&off)
	if off.IsDisabled() {
		t.Fatal("disabled false wrote the flag")
	}
}
