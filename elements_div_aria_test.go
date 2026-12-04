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

func TestDiv_AriaReadOnly(t *testing.T) {
	d := NewDiv().ID("ro").AriaReadOnly(true)
	node := a11y.NewNode(a11y.RoleTextInput)
	d.Interactivity().writeA11yInfo(&node)
	if !node.IsReadOnly() {
		t.Fatal("readOnly not written")
	}
	off := a11y.NewNode(a11y.RoleTextInput)
	NewDiv().ID("rw").AriaReadOnly(false).Interactivity().writeA11yInfo(&off)
	if off.IsReadOnly() {
		t.Fatal("readOnly false wrote the flag")
	}
	direct := a11y.NewNode(a11y.RoleTextInput)
	inter := NewInteractivity()
	inter.AriaReadOnly(true)
	inter.writeA11yInfo(&direct)
	if !direct.IsReadOnly() {
		t.Fatal("Interactivity.AriaReadOnly not written")
	}
}
