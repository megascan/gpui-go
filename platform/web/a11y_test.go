//go:build js && wasm

package web

import (
	"slices"
	"strings"
	"syscall/js"
	"testing"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/gpuiutil"
)

type fakeA11yDOM struct {
	body          *fakeA11yElement
	activeElement *fakeA11yElement
	allListeners  []*fakeA11yListener
}

func newFakeA11yDOM() *fakeA11yDOM {
	d := &fakeA11yDOM{}
	d.body = &fakeA11yElement{
		dom:    d,
		tag:    "body",
		attrs:  make(map[string]string),
		styles: make(map[string]string),
	}
	return d
}

func (d *fakeA11yDOM) createElement(tag string) a11yElement {
	return &fakeA11yElement{
		dom:    d,
		tag:    strings.ToLower(tag),
		attrs:  make(map[string]string),
		styles: make(map[string]string),
	}
}

func (d *fakeA11yDOM) appendToBody(el a11yElement) {
	d.body.appendChild(el)
}

func (d *fakeA11yDOM) isActiveElement(el a11yElement) bool {
	fe, ok := el.(*fakeA11yElement)
	return ok && d.activeElement == fe
}

func (d *fakeA11yDOM) isSameElement(a, b a11yElement) bool {
	fa, okA := a.(*fakeA11yElement)
	fb, okB := b.(*fakeA11yElement)
	return okA && okB && fa == fb
}

func (d *fakeA11yDOM) activeListenerCount() int {
	n := 0
	for _, l := range d.allListeners {
		if !l.closed {
			n++
		}
	}
	return n
}

func (d *fakeA11yDOM) findByID(id string) *fakeA11yElement {
	return d.body.findByAttr("id", id)
}

type fakeA11yListener struct {
	el        *fakeA11yElement
	eventName string
	handler   func(a11yDOMEvent)
	closed    bool
}

func (l *fakeA11yListener) Close() {
	if l.closed {
		return
	}
	l.closed = true
	if l.el != nil {
		l.el.listeners = slices.DeleteFunc(l.el.listeners, func(x *fakeA11yListener) bool { return x == l })
	}
}

type fakeA11yEvent struct {
	tgt       *fakeA11yElement
	rel       *fakeA11yElement
	prevented bool
}

func (e *fakeA11yEvent) target() a11yElement {
	if e.tgt == nil {
		return nil
	}
	return e.tgt
}

func (e *fakeA11yEvent) relatedTarget() a11yElement {
	if e.rel == nil {
		return nil
	}
	return e.rel
}

func (e *fakeA11yEvent) preventDefault() {
	e.prevented = true
}

func (e *fakeA11yEvent) rawJS() (js.Value, bool) {
	return js.Undefined(), false
}

type fakeA11yElement struct {
	dom         *fakeA11yDOM
	tag         string
	attrs       map[string]string
	styles      map[string]string
	text        string
	parentEl    *fakeA11yElement
	children    []*fakeA11yElement
	listeners   []*fakeA11yListener
	attrWrites  int
	styleWrites int
	focusCalls  int
}

func (e *fakeA11yElement) tagName() string { return e.tag }

func (e *fakeA11yElement) setAttribute(name, value string) {
	e.attrs[name] = value
	e.attrWrites++
}

func (e *fakeA11yElement) removeAttribute(name string) {
	delete(e.attrs, name)
	e.attrWrites++
}

func (e *fakeA11yElement) getAttribute(name string) (string, bool) {
	v, ok := e.attrs[name]
	return v, ok
}

func (e *fakeA11yElement) setStyle(property, value string) {
	e.styles[property] = value
	e.styleWrites++
}

func (e *fakeA11yElement) setTextContent(text string) {
	e.text = text
}

func (e *fakeA11yElement) detachFromParent() {
	if e.parentEl != nil {
		e.parentEl.children = slices.DeleteFunc(e.parentEl.children, func(c *fakeA11yElement) bool { return c == e })
		e.parentEl = nil
	}
}

func (e *fakeA11yElement) appendChild(child a11yElement) {
	fc := child.(*fakeA11yElement)
	fc.detachFromParent()
	fc.parentEl = e
	e.children = append(e.children, fc)
}

func (e *fakeA11yElement) insertBefore(child, ref a11yElement) {
	fc := child.(*fakeA11yElement)
	if ref == nil {
		e.appendChild(fc)
		return
	}
	fr := ref.(*fakeA11yElement)
	fc.detachFromParent()
	idx := slices.Index(e.children, fr)
	if idx < 0 {
		e.appendChild(fc)
		return
	}
	fc.parentEl = e
	e.children = slices.Insert(e.children, idx, fc)
}

func (e *fakeA11yElement) removeChild(child a11yElement) {
	fc := child.(*fakeA11yElement)
	if fc.parentEl == e {
		fc.detachFromParent()
	}
}

func (e *fakeA11yElement) remove() {
	e.detachFromParent()
}

func (e *fakeA11yElement) focusPreventScroll() {
	e.focusCalls++
	prev := e.dom.activeElement
	e.dom.activeElement = e
	if prev != e {
		if prev != nil {
			prev.dispatch("focusout", &fakeA11yEvent{tgt: prev, rel: e}, true)
		}
		e.dispatch("focus", &fakeA11yEvent{tgt: e, rel: prev}, false)
		e.dispatch("focusin", &fakeA11yEvent{tgt: e, rel: prev}, true)
	}
}

func (e *fakeA11yElement) childCount() int { return len(e.children) }

func (e *fakeA11yElement) childAt(index int) a11yElement {
	if index < 0 || index >= len(e.children) {
		return nil
	}
	return e.children[index]
}

func (e *fakeA11yElement) parent() a11yElement {
	if e.parentEl == nil {
		return nil
	}
	return e.parentEl
}

func (e *fakeA11yElement) addEventListener(eventName string, handler func(a11yDOMEvent)) a11yListener {
	l := &fakeA11yListener{el: e, eventName: eventName, handler: handler}
	e.listeners = append(e.listeners, l)
	e.dom.allListeners = append(e.dom.allListeners, l)
	return l
}

func (e *fakeA11yElement) dispatch(eventName string, ev *fakeA11yEvent, bubbles bool) {
	for cur := e; cur != nil; cur = cur.parentEl {
		listeners := slices.Clone(cur.listeners)
		for _, l := range listeners {
			if !l.closed && l.eventName == eventName {
				l.handler(ev)
			}
		}
		if !bubbles {
			break
		}
	}
}

func (e *fakeA11yElement) findByAttr(name, value string) *fakeA11yElement {
	if e.attrs[name] == value {
		return e
	}
	for _, c := range e.children {
		if found := c.findByAttr(name, value); found != nil {
			return found
		}
	}
	return nil
}

func makeInitialRootUpdate(title string) a11y.TreeUpdate {
	root := a11y.NewNode(a11y.RoleWindow)
	if title != "" {
		root.SetLabel(title)
	}
	return a11y.TreeUpdate{
		Nodes:  []a11y.NodeEntry{{ID: 0, Node: root}},
		Tree:   gpuiutil.Some(a11y.NewTree(0)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  0,
	}
}

func TestA11y_LazyActivationAndTeardown(t *testing.T) {
	dom := newFakeA11yDOM()
	activations := 0
	deactivations := 0
	bridge := newWebA11yBridge(dom, 1, true, nil, nil, nil, nil)
	bridge.init(gpui.A11yCallbacks{
		Activation: func() (a11y.TreeUpdate, bool) {
			activations++
			return makeInitialRootUpdate("Demo"), true
		},
		Action: func(a11y.ActionRequest) {},
		Deactivation: func() {
			deactivations++
		},
	})

	if bridge.isActive() {
		t.Fatal("bridge should be inactive before activation trigger")
	}
	sentinel := dom.findByID("gpui-a11y-sentinel")
	if sentinel == nil {
		t.Fatal("expected lightweight sentinel in DOM")
	}
	if dom.findByID("gpui-a11y-overlay") != nil {
		t.Fatal("overlay should not exist before activation")
	}

	bridge.updateTree(makeInitialRootUpdate("Ignored"))
	if dom.findByID("gpui-a11y-overlay") != nil {
		t.Fatal("updateTree while inactive should not create overlay")
	}

	sentinel.focusPreventScroll()
	if !bridge.isActive() || activations != 1 {
		t.Fatalf("expected active after sentinel focus: active=%v activations=%d", bridge.isActive(), activations)
	}
	if dom.findByID("gpui-a11y-sentinel") != nil {
		t.Fatal("sentinel should be removed after activation")
	}
	overlay := dom.findByID("gpui-a11y-overlay")
	if overlay == nil {
		t.Fatal("overlay container missing after activation")
	}
	if overlay.styles["opacity"] != "0" || overlay.styles["pointer-events"] != "none" {
		t.Fatalf("unexpected overlay styles: %+v", overlay.styles)
	}
	if dom.findByID("gpui-a11y-live-polite") == nil || dom.findByID("gpui-a11y-live-assertive") == nil {
		t.Fatal("live regions missing")
	}

	bridge.Close()
	bridge.Close()
	if deactivations != 1 {
		t.Fatalf("deactivations = %d, want 1", deactivations)
	}
	if dom.findByID("gpui-a11y-overlay") != nil {
		t.Fatal("overlay should be removed on Close")
	}
	if got := dom.activeListenerCount(); got != 0 {
		t.Fatalf("leaked %d listeners after Close", got)
	}
}

func TestA11y_FilteringRolesStatesAndBounds(t *testing.T) {
	dom := newFakeA11yDOM()
	bridge := newWebA11yBridge(dom, 2.0, true, nil, nil, nil, nil)
	bridge.init(gpui.A11yCallbacks{
		Activation: func() (a11y.TreeUpdate, bool) {
			return makeInitialRootUpdate("App"), true
		},
		Action:       func(a11y.ActionRequest) {},
		Deactivation: func() {},
	})
	if !bridge.activate() {
		t.Fatal("activate failed")
	}

	root := a11y.NewNode(a11y.RoleWindow)
	root.SetLabel("App")
	root.SetChildren([]a11y.NodeID{1})

	mainNode := a11y.NewNode(a11y.RoleMain)
	mainNode.SetBounds(a11y.Rect{X0: 20, Y0: 40, X1: 820, Y1: 640})
	mainNode.SetChildren([]a11y.NodeID{2, 6})

	wrapper := a11y.NewNode(a11y.RoleGenericContainer)
	wrapper.SetChildren([]a11y.NodeID{3, 4, 5})

	heading := a11y.NewNode(a11y.RoleHeading)
	heading.SetLevel(1)
	heading.SetLabel("Dashboard")
	heading.SetBounds(a11y.Rect{X0: 40, Y0: 60, X1: 440, Y1: 120})

	btn := a11y.NewNode(a11y.RoleButton)
	btn.SetLabel("Save")
	btn.AddAction(a11y.ActionFocus)
	btn.AddAction(a11y.ActionClick)
	btn.SetBounds(a11y.Rect{X0: 60, Y0: 140, X1: 260, Y1: 200})

	sw := a11y.NewNode(a11y.RoleSwitch)
	sw.SetLabel("Dark mode")
	sw.SetToggled(a11y.ToggledTrue)
	sw.AddAction(a11y.ActionFocus)
	sw.SetBounds(a11y.Rect{X0: 60, Y0: 220, X1: 260, Y1: 260})

	hidden := a11y.NewNode(a11y.RoleGroup)
	hidden.SetHidden()
	hidden.SetChildren([]a11y.NodeID{7})

	hiddenChild := a11y.NewNode(a11y.RoleButton)
	hiddenChild.SetLabel("Secret")

	update := a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: 0, Node: root},
			{ID: 1, Node: mainNode},
			{ID: 2, Node: wrapper},
			{ID: 3, Node: heading},
			{ID: 4, Node: btn},
			{ID: 5, Node: sw},
			{ID: 6, Node: hidden},
			{ID: 7, Node: hiddenChild},
		},
		Tree:   gpuiutil.Some(a11y.NewTree(0)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  4,
	}
	bridge.updateTree(update)

	treeRoot := dom.findByID("gpui-a11y-tree")
	if treeRoot == nil || len(treeRoot.children) != 1 {
		t.Fatalf("expected 1 root element under gpui-a11y-tree")
	}
	winEl := treeRoot.children[0]
	if len(winEl.children) != 1 {
		t.Fatalf("expected 1 child (main) under window, got %d", len(winEl.children))
	}
	mainEl := winEl.children[0]
	if mainEl.tag != "main" {
		t.Fatalf("mainEl.tag = %q, want main", mainEl.tag)
	}
	if len(mainEl.children) != 3 {
		t.Fatalf("mainEl children = %d, want 3 (wrapper flattened, hidden excluded)", len(mainEl.children))
	}

	h1El := mainEl.children[0]
	btnEl := mainEl.children[1]
	swEl := mainEl.children[2]

	if h1El.tag != "h1" || h1El.attrs["aria-label"] != "Dashboard" || h1El.text != "Dashboard" {
		t.Fatalf("heading mismatch: tag=%q attrs=%+v text=%q", h1El.tag, h1El.attrs, h1El.text)
	}
	if btnEl.tag != "button" || btnEl.attrs["type"] != "button" || btnEl.attrs["aria-label"] != "Save" || btnEl.attrs["tabindex"] != "0" {
		t.Fatalf("button mismatch: tag=%q attrs=%+v", btnEl.tag, btnEl.attrs)
	}
	if swEl.tag != "button" || swEl.attrs["role"] != "switch" || swEl.attrs["aria-checked"] != "true" {
		t.Fatalf("switch mismatch: tag=%q attrs=%+v", swEl.tag, swEl.attrs)
	}

	if mainEl.styles["transform"] != "translate3d(10px, 20px, 0)" || mainEl.styles["width"] != "400px" || mainEl.styles["height"] != "300px" {
		t.Fatalf("main bounds mismatch: %+v", mainEl.styles)
	}
	if btnEl.styles["transform"] != "translate3d(20px, 50px, 0)" || btnEl.styles["width"] != "100px" || btnEl.styles["height"] != "30px" {
		t.Fatalf("btn bounds mismatch: %+v", btnEl.styles)
	}

	if dom.activeElement != btnEl {
		t.Fatalf("expected activeElement to be btnEl")
	}

	prevAttrWrites := btnEl.attrWrites
	prevStyleWrites := btnEl.styleWrites
	bridge.updateTree(update)
	if btnEl.attrWrites != prevAttrWrites || btnEl.styleWrites != prevStyleWrites {
		t.Fatalf("redundant writes on unchanged update: attr %d->%d style %d->%d",
			prevAttrWrites, btnEl.attrWrites, prevStyleWrites, btnEl.styleWrites)
	}

	bridge.Close()
}

func TestA11y_EventForwardingAndFocusLoopSuppression(t *testing.T) {
	dom := newFakeA11yDOM()
	mirrorEl := dom.createElement("textarea").(*fakeA11yElement)
	dom.appendToBody(mirrorEl)

	var actions []a11y.ActionRequest
	bridge := newWebA11yBridge(dom, 1.0, true, mirrorEl, nil, nil, nil)
	bridge.init(gpui.A11yCallbacks{
		Activation: func() (a11y.TreeUpdate, bool) {
			return makeInitialRootUpdate("App"), true
		},
		Action: func(req a11y.ActionRequest) {
			actions = append(actions, req)
		},
		Deactivation: func() {},
	})
	bridge.activate()

	root := a11y.NewNode(a11y.RoleWindow)
	root.SetChildren([]a11y.NodeID{10, 11})
	btn1 := a11y.NewNode(a11y.RoleButton)
	btn1.SetLabel("First")
	btn1.AddAction(a11y.ActionFocus)
	btn1.AddAction(a11y.ActionClick)
	btn2 := a11y.NewNode(a11y.RoleButton)
	btn2.SetLabel("Second")
	btn2.AddAction(a11y.ActionFocus)
	btn2.AddAction(a11y.ActionClick)

	bridge.updateTree(a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: 0, Node: root},
			{ID: 10, Node: btn1},
			{ID: 11, Node: btn2},
		},
		Tree:   gpuiutil.Some(a11y.NewTree(0)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  10,
	})

	if len(actions) != 0 {
		t.Fatalf("programmatic focus leaked outbound actions: %+v", actions)
	}

	winEl := dom.findByID("gpui-a11y-tree").children[0]
	btn1El := winEl.children[0]
	btn2El := winEl.children[1]

	btn2El.focusPreventScroll()
	if len(actions) != 1 || actions[0].Action != a11y.ActionFocus || actions[0].TargetNode != 11 {
		t.Fatalf("after user focus on btn2: actions = %+v", actions)
	}

	clickEv := &fakeA11yEvent{tgt: btn2El}
	btn2El.dispatch("click", clickEv, true)
	if !clickEv.prevented {
		t.Fatal("click event should call preventDefault")
	}
	if len(actions) != 2 || actions[1].Action != a11y.ActionClick || actions[1].TargetNode != 11 {
		t.Fatalf("after click on btn2: actions = %+v", actions)
	}

	btn2El.dispatch("focusout", &fakeA11yEvent{tgt: btn2El, rel: mirrorEl}, true)
	if len(actions) != 2 {
		t.Fatalf("moving focus to imeMirror should not emit ActionBlur: %+v", actions)
	}

	btn2El.dispatch("focusout", &fakeA11yEvent{tgt: btn2El, rel: nil}, true)
	if len(actions) != 3 || actions[2].Action != a11y.ActionBlur || actions[2].TargetNode != 11 {
		t.Fatalf("after blur outside overlay: actions = %+v", actions)
	}

	_ = btn1El
	bridge.Close()
}

func TestA11y_LiveRegionsAndStatusMessages(t *testing.T) {
	dom := newFakeA11yDOM()
	bridge := newWebA11yBridge(dom, 1.0, true, nil, nil, nil, nil)
	bridge.init(gpui.A11yCallbacks{
		Activation: func() (a11y.TreeUpdate, bool) {
			return makeInitialRootUpdate("App"), true
		},
		Action:       func(a11y.ActionRequest) {},
		Deactivation: func() {},
	})
	bridge.activate()

	root := a11y.NewNode(a11y.RoleWindow)
	root.SetChildren([]a11y.NodeID{1, 2})

	status := a11y.NewNode(a11y.RoleStatus)
	status.SetLabel("Saved draft")

	alert := a11y.NewNode(a11y.RoleAlert)
	alert.SetLabel("Connection lost")

	bridge.updateTree(a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: 0, Node: root},
			{ID: 1, Node: status},
			{ID: 2, Node: alert},
		},
		Tree:   gpuiutil.Some(a11y.NewTree(0)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  0,
	})

	polite := dom.findByID("gpui-a11y-live-polite")
	assertive := dom.findByID("gpui-a11y-live-assertive")
	if polite.attrs["role"] != "status" || polite.text != "Saved draft" {
		t.Fatalf("polite live region = role:%q text:%q", polite.attrs["role"], polite.text)
	}
	if assertive.attrs["role"] != "alert" || assertive.text != "Connection lost" {
		t.Fatalf("assertive live region = role:%q text:%q", assertive.attrs["role"], assertive.text)
	}

	status2 := a11y.NewNode(a11y.RoleStatus)
	status2.SetLabel("All changes saved")
	bridge.updateTree(a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: 0, Node: root},
			{ID: 1, Node: status2},
			{ID: 2, Node: alert},
		},
		Tree:   gpuiutil.Some(a11y.NewTree(0)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  0,
	})
	if polite.text != "All changes saved" {
		t.Fatalf("updated polite live region text = %q", polite.text)
	}

	bridge.Close()
}

func TestA11y_ChildReorderingAndTagChange(t *testing.T) {
	dom := newFakeA11yDOM()
	bridge := newWebA11yBridge(dom, 1.0, true, nil, nil, nil, nil)
	bridge.init(gpui.A11yCallbacks{
		Activation: func() (a11y.TreeUpdate, bool) {
			return makeInitialRootUpdate("App"), true
		},
		Action:       func(a11y.ActionRequest) {},
		Deactivation: func() {},
	})
	bridge.activate()

	root := a11y.NewNode(a11y.RoleWindow)
	root.SetChildren([]a11y.NodeID{1, 2})
	n1 := a11y.NewNode(a11y.RoleHeading)
	n1.SetLevel(1)
	n1.SetLabel("Alpha")
	n2 := a11y.NewNode(a11y.RoleButton)
	n2.SetLabel("Beta")

	bridge.updateTree(a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: 0, Node: root},
			{ID: 1, Node: n1},
			{ID: 2, Node: n2},
		},
		Tree:   gpuiutil.Some(a11y.NewTree(0)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  0,
	})

	winEl := dom.findByID("gpui-a11y-tree").children[0]
	if winEl.children[0].tag != "h1" || winEl.children[1].tag != "button" {
		t.Fatalf("initial order: %q, %q", winEl.children[0].tag, winEl.children[1].tag)
	}

	rootSwapped := a11y.NewNode(a11y.RoleWindow)
	rootSwapped.SetChildren([]a11y.NodeID{2, 1})
	n1Updated := a11y.NewNode(a11y.RoleHeading)
	n1Updated.SetLevel(2)
	n1Updated.SetLabel("Alpha")

	bridge.updateTree(a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: 0, Node: rootSwapped},
			{ID: 1, Node: n1Updated},
			{ID: 2, Node: n2},
		},
		Tree:   gpuiutil.Some(a11y.NewTree(0)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  0,
	})

	if len(winEl.children) != 2 || winEl.children[0].tag != "button" || winEl.children[1].tag != "h2" {
		t.Fatalf("after reorder + tag change: %q, %q", winEl.children[0].tag, winEl.children[1].tag)
	}

	bridge.Close()
}

func TestA11y_TextInputImeMirrorCoordinationAndRichRoles(t *testing.T) {
	dom := newFakeA11yDOM()
	mirrorEl := dom.createElement("textarea").(*fakeA11yElement)
	dom.appendToBody(mirrorEl)
	dom.activeElement = mirrorEl

	var focusedLabel string
	var focusedIsText bool
	bridge := newWebA11yBridge(dom, 1.0, true, mirrorEl, nil, nil, func(label string, isTextInput bool) {
		focusedLabel = label
		focusedIsText = isTextInput
	})
	bridge.init(gpui.A11yCallbacks{
		Activation: func() (a11y.TreeUpdate, bool) {
			return makeInitialRootUpdate("App"), true
		},
		Action:       func(a11y.ActionRequest) {},
		Deactivation: func() {},
	})
	bridge.activate()

	root := a11y.NewNode(a11y.RoleWindow)
	root.SetChildren([]a11y.NodeID{1, 2, 3, 4})

	input := a11y.NewNode(a11y.RoleTextInput)
	input.SetLabel("Username")
	input.SetPlaceholder("Enter username")
	input.SetRequired()
	input.AddAction(a11y.ActionFocus)
	input.SetBounds(a11y.Rect{X0: 10, Y0: 20, X1: 210, Y1: 50})

	dialog := a11y.NewNode(a11y.RoleDialog)
	dialog.SetLabel("Confirm")
	dialog.SetModal()

	cb := a11y.NewNode(a11y.RoleCheckBox)
	cb.SetLabel("Select all")
	cb.SetToggled(a11y.ToggledMixed)
	cb.SetDisabled()

	spin := a11y.NewNode(a11y.RoleSpinButton)
	spin.SetLabel("Quantity")
	spin.SetNumericValue(5)
	spin.SetMinNumericValue(0)
	spin.SetMaxNumericValue(10)

	bridge.updateTree(a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: 0, Node: root},
			{ID: 1, Node: input},
			{ID: 2, Node: dialog},
			{ID: 3, Node: cb},
			{ID: 4, Node: spin},
		},
		Tree:   gpuiutil.Some(a11y.NewTree(0)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  1,
	})

	if !focusedIsText || focusedLabel != "Username" {
		t.Fatalf("text input focus callback = (%q, %v)", focusedLabel, focusedIsText)
	}
	if dom.activeElement != mirrorEl {
		t.Fatal("imeMirror focus should be retained when focusing a text input")
	}

	winEl := dom.findByID("gpui-a11y-tree").children[0]
	inputEl := winEl.children[0]
	dialogEl := winEl.children[1]
	cbEl := winEl.children[2]
	spinEl := winEl.children[3]

	if inputEl.attrs["role"] != "textbox" || inputEl.attrs["aria-placeholder"] != "Enter username" || inputEl.attrs["aria-required"] != "true" {
		t.Fatalf("input attrs = %+v", inputEl.attrs)
	}
	if dialogEl.attrs["role"] != "dialog" || dialogEl.attrs["aria-modal"] != "true" {
		t.Fatalf("dialog attrs = %+v", dialogEl.attrs)
	}
	if cbEl.attrs["role"] != "checkbox" || cbEl.attrs["aria-checked"] != "mixed" || cbEl.attrs["aria-disabled"] != "true" {
		t.Fatalf("checkbox attrs = %+v", cbEl.attrs)
	}
	if _, hasTabIndex := cbEl.attrs["tabindex"]; hasTabIndex {
		t.Fatalf("disabled checkbox should not have tabindex: %+v", cbEl.attrs)
	}
	if spinEl.attrs["role"] != "spinbutton" || spinEl.attrs["aria-valuenow"] != "5" || spinEl.attrs["aria-valuemin"] != "0" || spinEl.attrs["aria-valuemax"] != "10" {
		t.Fatalf("spinbutton attrs = %+v", spinEl.attrs)
	}

	bridge.setScaleFactor(2.0)
	if inputEl.styles["transform"] != "translate3d(5px, 10px, 0)" || inputEl.styles["width"] != "100px" {
		t.Fatalf("after setScaleFactor(2.0): %+v", inputEl.styles)
	}

	bridge.Close()
}
