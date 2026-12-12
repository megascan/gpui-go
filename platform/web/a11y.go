//go:build js && wasm

package web

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"syscall/js"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
)

const a11yNodeIDAttr = "data-gpui-a11y-id"

type a11yDOM interface {
	createElement(tag string) a11yElement
	appendToBody(el a11yElement)
	isActiveElement(el a11yElement) bool
	isSameElement(a, b a11yElement) bool
}

type a11yElement interface {
	tagName() string
	setAttribute(name, value string)
	removeAttribute(name string)
	getAttribute(name string) (string, bool)
	setStyle(property, value string)
	setTextContent(text string)
	appendChild(child a11yElement)
	insertBefore(child, ref a11yElement)
	removeChild(child a11yElement)
	remove()
	focusPreventScroll()
	childCount() int
	childAt(index int) a11yElement
	parent() a11yElement
	addEventListener(eventName string, handler func(a11yDOMEvent)) a11yListener
}

type a11yListener interface {
	Close()
}

type a11yDOMEvent interface {
	target() a11yElement
	relatedTarget() a11yElement
	preventDefault()
	rawJS() (js.Value, bool)
}

type jsA11yDOM struct {
	document js.Value
	body     js.Value
}

func newJSA11yDOM(browserWindow js.Value) (*jsA11yDOM, bool) {
	document := jsGet(browserWindow, "document")
	if jsIsNullish(document) {
		return nil, false
	}
	body := jsGet(document, "body")
	if jsIsNullish(body) {
		return nil, false
	}
	return &jsA11yDOM{document: document, body: body}, true
}

func (d *jsA11yDOM) createElement(tag string) a11yElement {
	el, err := jsCall(d.document, "createElement", tag)
	if err != nil || jsIsNullish(el) {
		return nil
	}
	return &jsA11yElement{val: el, tag: strings.ToLower(tag)}
}

func (d *jsA11yDOM) appendToBody(el a11yElement) {
	if je, ok := el.(*jsA11yElement); ok && !jsIsNullish(je.val) {
		_, _ = jsCall(d.body, "appendChild", je.val)
	}
}

func (d *jsA11yDOM) isActiveElement(el a11yElement) bool {
	je, ok := el.(*jsA11yElement)
	if !ok || jsIsNullish(je.val) {
		return false
	}
	active := jsGet(d.document, "activeElement")
	return !jsIsNullish(active) && active.Equal(je.val)
}

func (d *jsA11yDOM) isSameElement(a, b a11yElement) bool {
	ja, okA := a.(*jsA11yElement)
	jb, okB := b.(*jsA11yElement)
	if !okA || !okB {
		return false
	}
	if jsIsNullish(ja.val) || jsIsNullish(jb.val) {
		return false
	}
	return ja.val.Equal(jb.val)
}

type jsA11yElement struct {
	val js.Value
	tag string
}

func (e *jsA11yElement) tagName() string {
	if e.tag != "" {
		return e.tag
	}
	if s, ok := jsString(jsGet(e.val, "tagName")); ok {
		e.tag = strings.ToLower(s)
	}
	return e.tag
}

func (e *jsA11yElement) setAttribute(name, value string) {
	_, _ = jsCall(e.val, "setAttribute", name, value)
}

func (e *jsA11yElement) removeAttribute(name string) {
	_, _ = jsCall(e.val, "removeAttribute", name)
}

func (e *jsA11yElement) getAttribute(name string) (string, bool) {
	v, err := jsCall(e.val, "getAttribute", name)
	if err != nil || jsIsNullish(v) {
		return "", false
	}
	return jsString(v)
}

func (e *jsA11yElement) setStyle(property, value string) {
	style := jsGet(e.val, "style")
	if !jsIsNullish(style) {
		_, _ = jsCall(style, "setProperty", property, value)
	}
}

func (e *jsA11yElement) setTextContent(text string) {
	_ = jsTry(func() { e.val.Set("textContent", text) })
}

func (e *jsA11yElement) appendChild(child a11yElement) {
	if jc, ok := child.(*jsA11yElement); ok && !jsIsNullish(jc.val) {
		_, _ = jsCall(e.val, "appendChild", jc.val)
	}
}

func (e *jsA11yElement) insertBefore(child, ref a11yElement) {
	jc, okC := child.(*jsA11yElement)
	if !okC || jsIsNullish(jc.val) {
		return
	}
	if ref == nil {
		_, _ = jsCall(e.val, "appendChild", jc.val)
		return
	}
	if jr, okR := ref.(*jsA11yElement); okR && !jsIsNullish(jr.val) {
		_, _ = jsCall(e.val, "insertBefore", jc.val, jr.val)
	} else {
		_, _ = jsCall(e.val, "appendChild", jc.val)
	}
}

func (e *jsA11yElement) removeChild(child a11yElement) {
	if jc, ok := child.(*jsA11yElement); ok && !jsIsNullish(jc.val) {
		_, _ = jsCall(e.val, "removeChild", jc.val)
	}
}

func (e *jsA11yElement) remove() {
	_, _ = jsCall(e.val, "remove")
}

func (e *jsA11yElement) focusPreventScroll() {
	options := js.Global().Get("Object").New()
	options.Set("preventScroll", true)
	_, _ = jsCall(e.val, "focus", options)
}

func (e *jsA11yElement) childCount() int {
	children := jsGet(e.val, "children")
	if jsIsNullish(children) {
		return 0
	}
	n, _ := jsNumber(jsGet(children, "length"))
	return int(n)
}

func (e *jsA11yElement) childAt(index int) a11yElement {
	children := jsGet(e.val, "children")
	if jsIsNullish(children) {
		return nil
	}
	child := children.Index(index)
	if jsIsNullish(child) {
		return nil
	}
	return &jsA11yElement{val: child}
}

func (e *jsA11yElement) parent() a11yElement {
	p := jsGet(e.val, "parentElement")
	if jsIsNullish(p) {
		return nil
	}
	return &jsA11yElement{val: p}
}

func (e *jsA11yElement) addEventListener(eventName string, handler func(a11yDOMEvent)) a11yListener {
	return eventListenerHandleAdd(e.val, eventName, func(event js.Value) {
		handler(jsA11yDOMEvent{val: event})
	})
}

type jsA11yDOMEvent struct {
	val js.Value
}

func (e jsA11yDOMEvent) target() a11yElement {
	t := jsGet(e.val, "target")
	if jsIsNullish(t) {
		return nil
	}
	return &jsA11yElement{val: t}
}

func (e jsA11yDOMEvent) relatedTarget() a11yElement {
	t := jsGet(e.val, "relatedTarget")
	if jsIsNullish(t) {
		return nil
	}
	return &jsA11yElement{val: t}
}

func (e jsA11yDOMEvent) preventDefault() {
	preventDefault(e.val)
}

func (e jsA11yDOMEvent) rawJS() (js.Value, bool) {
	return e.val, true
}

type a11yNodeRecord struct {
	element      a11yElement
	tag          string
	attrs        map[string]string
	textContent  string
	hasText      bool
	boundsOrigin [2]float64
	hasBounds    bool
	transformCSS string
	widthCSS     string
	heightCSS    string
	liveText     string
}

type a11yChangeBatch struct {
	added            map[consumer.NodeID]struct{}
	updated          map[consumer.NodeID]struct{}
	removed          map[consumer.NodeID]struct{}
	dirtyParents     map[consumer.NodeID]struct{}
	focusChanged     bool
	newFocusID       consumer.NodeID
	hasNewFocus      bool
	livePoliteText   string
	liveAssertiveTxt string
}

func newA11yChangeBatch() *a11yChangeBatch {
	return &a11yChangeBatch{
		added:        make(map[consumer.NodeID]struct{}),
		updated:      make(map[consumer.NodeID]struct{}),
		removed:      make(map[consumer.NodeID]struct{}),
		dirtyParents: make(map[consumer.NodeID]struct{}),
	}
}

func (b *a11yChangeBatch) markParentDirty(node *consumer.Node) {
	if parent, ok := node.FilteredParent(consumer.CommonFilterWithRootException); ok {
		b.dirtyParents[parent.ID()] = struct{}{}
	}
}

func (b *a11yChangeBatch) NodeAdded(node *consumer.Node) {
	if consumer.CommonFilterWithRootException(node) != consumer.FilterResultInclude {
		return
	}
	b.added[node.ID()] = struct{}{}
	b.markParentDirty(node)
}

func (b *a11yChangeBatch) NodeUpdated(oldNode, newNode *consumer.Node) {
	wasIncluded := consumer.CommonFilterWithRootException(oldNode) == consumer.FilterResultInclude
	isIncluded := consumer.CommonFilterWithRootException(newNode) == consumer.FilterResultInclude
	id := newNode.ID()
	switch {
	case !wasIncluded && isIncluded:
		b.added[id] = struct{}{}
		b.markParentDirty(newNode)
	case wasIncluded && !isIncluded:
		b.removed[id] = struct{}{}
		b.markParentDirty(oldNode)
	case wasIncluded && isIncluded:
		b.updated[id] = struct{}{}
		b.dirtyParents[id] = struct{}{}
		b.markParentDirty(newNode)
	}
}

func (b *a11yChangeBatch) FocusMoved(_, newNode *consumer.Node) {
	b.focusChanged = true
	if newNode != nil {
		b.newFocusID = newNode.ID()
		b.hasNewFocus = true
	} else {
		b.hasNewFocus = false
	}
}

func (b *a11yChangeBatch) NodeRemoved(node *consumer.Node) {
	id := node.ID()
	delete(b.added, id)
	delete(b.updated, id)
	b.removed[id] = struct{}{}
	b.markParentDirty(node)
}

type webA11yBridge struct {
	dom                   a11yDOM
	callbacks             gpui.A11yCallbacks
	hasCallbacks          bool
	active                bool
	closed                bool
	isHostFocused         bool
	scaleFactor           float32
	tree                  *consumer.Tree
	sentinel              a11yElement
	sentinelListeners     []a11yListener
	container             a11yElement
	treeRoot              a11yElement
	politeLiveRegion      a11yElement
	assertiveLiveRegion   a11yElement
	containerListeners    []a11yListener
	nodes                 map[consumer.NodeID]*a11yNodeRecord
	idByAttr              map[string]consumer.NodeID
	attrByID              map[consumer.NodeID]string
	nextAttrID            uint64
	suppressOutboundFocus bool
	imeMirrorElement      a11yElement
	onKeyDown             func(js.Value)
	onKeyUp               func(js.Value)
	onFocusTextInput      func(label string, isTextInput bool)
}

func newWebA11yBridge(
	dom a11yDOM,
	scaleFactor float32,
	isHostFocused bool,
	imeMirrorElement a11yElement,
	onKeyDown func(js.Value),
	onKeyUp func(js.Value),
	onFocusTextInput func(label string, isTextInput bool),
) *webA11yBridge {
	if scaleFactor <= 0 {
		scaleFactor = 1
	}
	return &webA11yBridge{
		dom:              dom,
		scaleFactor:      scaleFactor,
		isHostFocused:    isHostFocused,
		nodes:            make(map[consumer.NodeID]*a11yNodeRecord),
		idByAttr:         make(map[string]consumer.NodeID),
		attrByID:         make(map[consumer.NodeID]string),
		imeMirrorElement: imeMirrorElement,
		onKeyDown:        onKeyDown,
		onKeyUp:          onKeyUp,
		onFocusTextInput: onFocusTextInput,
	}
}

func (b *webA11yBridge) init(callbacks gpui.A11yCallbacks) {
	if b == nil || b.closed {
		return
	}
	b.callbacks = callbacks
	b.hasCallbacks = true
	b.installSentinel()
}

func (b *webA11yBridge) installSentinel() {
	if b.dom == nil || b.sentinel != nil || b.active {
		return
	}
	sentinel := b.dom.createElement("div")
	if sentinel == nil {
		return
	}
	sentinel.setAttribute("id", "gpui-a11y-sentinel")
	sentinel.setAttribute("role", "region")
	sentinel.setAttribute("aria-label", "Enable accessibility")
	sentinel.setAttribute("tabindex", "0")
	for _, pv := range [...][2]string{
		{"position", "fixed"},
		{"top", "0"},
		{"left", "0"},
		{"width", "1px"},
		{"height", "1px"},
		{"opacity", "0"},
		{"overflow", "hidden"},
		{"pointer-events", "none"},
		{"clip-path", "inset(50%)"},
	} {
		sentinel.setStyle(pv[0], pv[1])
	}
	b.dom.appendToBody(sentinel)
	b.sentinel = sentinel

	activateHandler := func(_ a11yDOMEvent) {
		b.activate()
	}
	b.sentinelListeners = append(b.sentinelListeners,
		sentinel.addEventListener("focus", activateHandler),
		sentinel.addEventListener("click", activateHandler),
	)
}

func (b *webA11yBridge) removeSentinel() {
	for _, l := range b.sentinelListeners {
		l.Close()
	}
	b.sentinelListeners = nil
	if b.sentinel != nil {
		b.sentinel.remove()
		b.sentinel = nil
	}
}

func (b *webA11yBridge) isActive() bool {
	return b != nil && b.active
}

func (b *webA11yBridge) activate() bool {
	if b == nil || b.closed || b.active || !b.hasCallbacks || b.callbacks.Activation == nil {
		return b != nil && b.active
	}
	initialUpdate, ok := b.callbacks.Activation()
	if !ok {
		return false
	}
	b.active = true
	b.removeSentinel()
	b.createOverlayContainer()
	b.tree = consumer.NewTree(initialUpdate, b.isHostFocused)
	b.syncInitialTree()
	return true
}

func (b *webA11yBridge) createOverlayContainer() {
	if b.dom == nil || b.container != nil {
		return
	}
	container := b.dom.createElement("div")
	if container == nil {
		return
	}
	container.setAttribute("id", "gpui-a11y-overlay")
	for _, pv := range [...][2]string{
		{"position", "fixed"},
		{"top", "0"},
		{"left", "0"},
		{"width", "100%"},
		{"height", "100%"},
		{"opacity", "0"},
		{"pointer-events", "none"},
		{"overflow", "hidden"},
		{"z-index", "1"},
	} {
		container.setStyle(pv[0], pv[1])
	}

	treeRoot := b.dom.createElement("div")
	if treeRoot != nil {
		treeRoot.setAttribute("id", "gpui-a11y-tree")
		for _, pv := range [...][2]string{
			{"position", "relative"},
			{"width", "100%"},
			{"height", "100%"},
		} {
			treeRoot.setStyle(pv[0], pv[1])
		}
		container.appendChild(treeRoot)
		b.treeRoot = treeRoot
	}

	b.politeLiveRegion = b.createLiveRegion("gpui-a11y-live-polite", "status", "polite")
	if b.politeLiveRegion != nil {
		container.appendChild(b.politeLiveRegion)
	}
	b.assertiveLiveRegion = b.createLiveRegion("gpui-a11y-live-assertive", "alert", "assertive")
	if b.assertiveLiveRegion != nil {
		container.appendChild(b.assertiveLiveRegion)
	}

	b.dom.appendToBody(container)
	b.container = container

	b.containerListeners = append(b.containerListeners,
		container.addEventListener("focusin", b.handleFocusIn),
		container.addEventListener("focusout", b.handleFocusOut),
		container.addEventListener("click", b.handleClick),
		container.addEventListener("keydown", b.handleOverlayKeyDown),
		container.addEventListener("keyup", b.handleOverlayKeyUp),
	)
}

func (b *webA11yBridge) createLiveRegion(id, role, politeness string) a11yElement {
	el := b.dom.createElement("div")
	if el == nil {
		return nil
	}
	el.setAttribute("id", id)
	el.setAttribute("role", role)
	el.setAttribute("aria-live", politeness)
	el.setAttribute("aria-atomic", "true")
	for _, pv := range [...][2]string{
		{"position", "absolute"},
		{"width", "1px"},
		{"height", "1px"},
		{"overflow", "hidden"},
		{"clip-path", "inset(50%)"},
	} {
		el.setStyle(pv[0], pv[1])
	}
	return el
}

func (b *webA11yBridge) syncInitialTree() {
	if b.tree == nil {
		return
	}
	state := b.tree.State()
	batch := newA11yChangeBatch()
	root := state.Root()
	var walk func(n consumer.Node)
	walk = func(n consumer.Node) {
		batch.added[n.ID()] = struct{}{}
		batch.dirtyParents[n.ID()] = struct{}{}
		for child := range n.FilteredChildren(consumer.CommonFilterWithRootException).All() {
			walk(child)
		}
	}
	walk(root)
	if focused, ok := state.Focus(); ok {
		batch.focusChanged = true
		batch.newFocusID = focused.ID()
		batch.hasNewFocus = true
	}
	b.flushBatch(state, batch)
}

func (b *webA11yBridge) updateTree(update a11y.TreeUpdate) {
	if b == nil || b.closed || !b.active || b.tree == nil {
		return
	}
	batch := newA11yChangeBatch()
	b.tree.UpdateAndProcessChanges(update, batch)
	b.flushBatch(b.tree.State(), batch)
}

func (b *webA11yBridge) updateHostFocus(focused bool) {
	if b == nil || b.closed {
		return
	}
	b.isHostFocused = focused
	if !b.active || b.tree == nil {
		return
	}
	batch := newA11yChangeBatch()
	b.tree.UpdateHostFocusStateAndProcessChanges(focused, batch)
	b.flushBatch(b.tree.State(), batch)
}

func (b *webA11yBridge) setScaleFactor(scale float32) {
	if b == nil || scale <= 0 || b.scaleFactor == scale {
		return
	}
	b.scaleFactor = scale
	if !b.active || b.tree == nil {
		return
	}
	state := b.tree.State()
	for id, rec := range b.nodes {
		if node, ok := state.NodeByID(id); ok {
			b.syncBounds(&node, rec)
		}
	}
}

func (b *webA11yBridge) flushBatch(state *consumer.State, batch *a11yChangeBatch) {
	if b.treeRoot == nil {
		return
	}

	for id := range batch.removed {
		b.removeNodeRecord(id)
	}

	for id := range batch.added {
		node, ok := state.NodeByID(id)
		if !ok || consumer.CommonFilterWithRootException(&node) != consumer.FilterResultInclude {
			continue
		}
		b.ensureNodeElement(&node)
	}
	for id := range batch.updated {
		node, ok := state.NodeByID(id)
		if !ok || consumer.CommonFilterWithRootException(&node) != consumer.FilterResultInclude {
			continue
		}
		b.ensureNodeElement(&node)
	}

	rootID := state.RootID()
	if rootRec, ok := b.nodes[rootID]; ok {
		if rootRec.element.parent() == nil || !b.dom.isSameElement(rootRec.element.parent(), b.treeRoot) {
			b.treeRoot.appendChild(rootRec.element)
		}
	}
	for parentID := range batch.dirtyParents {
		parentNode, ok := state.NodeByID(parentID)
		if !ok {
			continue
		}
		parentRec, ok := b.nodes[parentID]
		if !ok {
			continue
		}
		b.reconcileChildren(&parentNode, parentRec)
	}

	boundsChanged := make(map[consumer.NodeID]struct{})
	syncNode := func(id consumer.NodeID, isNew bool) {
		node, ok := state.NodeByID(id)
		if !ok {
			return
		}
		rec, ok := b.nodes[id]
		if !ok {
			return
		}
		b.syncNodeAttributes(&node, rec)
		if b.syncBounds(&node, rec) {
			boundsChanged[id] = struct{}{}
		}
		b.collectLiveAnnouncement(&node, rec, isNew, batch)
	}
	for id := range batch.added {
		syncNode(id, true)
	}
	for id := range batch.updated {
		if _, wasAdded := batch.added[id]; !wasAdded {
			syncNode(id, false)
		}
	}

	for parentID := range boundsChanged {
		parentNode, ok := state.NodeByID(parentID)
		if !ok {
			continue
		}
		for child := range parentNode.FilteredChildren(consumer.CommonFilterWithRootException).All() {
			if childRec, ok := b.nodes[child.ID()]; ok {
				b.syncBounds(&child, childRec)
			}
		}
	}

	if batch.livePoliteText != "" && b.politeLiveRegion != nil {
		b.politeLiveRegion.setTextContent(batch.livePoliteText)
	}
	if batch.liveAssertiveTxt != "" && b.assertiveLiveRegion != nil {
		b.assertiveLiveRegion.setTextContent(batch.liveAssertiveTxt)
	}

	if batch.focusChanged && batch.hasNewFocus {
		b.syncFocus(state, batch.newFocusID)
	}
}

func (b *webA11yBridge) ensureNodeElement(node *consumer.Node) *a11yNodeRecord {
	id := node.ID()
	tag, _ := mapA11yRole(node)
	if existing, ok := b.nodes[id]; ok {
		if existing.tag == tag {
			return existing
		}
		newEl := b.createNodeElement(id, tag)
		if newEl == nil {
			return existing
		}
		for existing.element.childCount() > 0 {
			child := existing.element.childAt(0)
			newEl.appendChild(child)
		}
		if parentEl := existing.element.parent(); parentEl != nil {
			parentEl.insertBefore(newEl, existing.element)
		}
		existing.element.remove()
		existing.element = newEl
		existing.tag = tag
		clear(existing.attrs)
		existing.hasText = false
		existing.textContent = ""
		existing.transformCSS = ""
		existing.widthCSS = ""
		existing.heightCSS = ""
		return existing
	}

	el := b.createNodeElement(id, tag)
	if el == nil {
		return nil
	}
	rec := &a11yNodeRecord{
		element: el,
		tag:     tag,
		attrs:   make(map[string]string),
	}
	b.nodes[id] = rec
	return rec
}

func (b *webA11yBridge) createNodeElement(id consumer.NodeID, tag string) a11yElement {
	el := b.dom.createElement(tag)
	if el == nil {
		return nil
	}
	attrID, ok := b.attrByID[id]
	if !ok {
		b.nextAttrID++
		attrID = strconv.FormatUint(b.nextAttrID, 10)
		b.attrByID[id] = attrID
		b.idByAttr[attrID] = id
	}
	el.setAttribute(a11yNodeIDAttr, attrID)
	if tag == "button" {
		el.setAttribute("type", "button")
	}
	for _, pv := range [...][2]string{
		{"position", "absolute"},
		{"top", "0"},
		{"left", "0"},
		{"margin", "0"},
		{"padding", "0"},
		{"border", "0"},
		{"box-sizing", "border-box"},
		{"pointer-events", "none"},
	} {
		el.setStyle(pv[0], pv[1])
	}
	return el
}

func (b *webA11yBridge) removeNodeRecord(id consumer.NodeID) {
	rec, ok := b.nodes[id]
	if !ok {
		return
	}
	rec.element.remove()
	delete(b.nodes, id)
	if attrID, ok := b.attrByID[id]; ok {
		delete(b.attrByID, id)
		delete(b.idByAttr, attrID)
	}
}

func (b *webA11yBridge) reconcileChildren(parentNode *consumer.Node, parentRec *a11yNodeRecord) {
	desired := make([]a11yElement, 0)
	for child := range parentNode.FilteredChildren(consumer.CommonFilterWithRootException).All() {
		childRec := b.nodes[child.ID()]
		if childRec == nil {
			childRec = b.ensureNodeElement(&child)
		}
		if childRec != nil {
			desired = append(desired, childRec.element)
		}
	}

	parentEl := parentRec.element
	for i, want := range desired {
		if i < parentEl.childCount() {
			current := parentEl.childAt(i)
			if b.dom.isSameElement(current, want) {
				continue
			}
			parentEl.insertBefore(want, current)
		} else {
			parentEl.appendChild(want)
		}
	}
}

func (b *webA11yBridge) syncNodeAttributes(node *consumer.Node, rec *a11yNodeRecord) {
	_, ariaRole := mapA11yRole(node)
	desired := make(map[string]string)

	if ariaRole != "" {
		desired["role"] = ariaRole
	}

	hasChildren := false
	if _, ok := node.FilteredChildren(consumer.CommonFilterWithRootException).Next(); ok {
		hasChildren = true
	}

	label, hasLabel := node.Label()
	value, hasValue := node.Value()

	if hasLabel && label != "" {
		desired["aria-label"] = label
	}

	if desc, ok := node.Description(); ok && desc != "" {
		desired["aria-description"] = desc
	}
	if roleDesc, ok := node.RoleDescription(); ok && roleDesc != "" {
		desired["aria-roledescription"] = roleDesc
	}
	if node.IsDisabled() {
		desired["aria-disabled"] = "true"
	}

	if toggled, ok := node.Toggled(); ok {
		val := toggledToARIA(toggled)
		switch node.Role() {
		case a11y.RoleButton, a11y.RoleDefaultButton:
			desired["aria-pressed"] = val
		default:
			desired["aria-checked"] = val
		}
	}

	if expanded, ok := node.Data().IsExpanded(); ok {
		desired["aria-expanded"] = strconv.FormatBool(expanded)
	}
	if selected, ok := node.IsSelected(); ok {
		desired["aria-selected"] = strconv.FormatBool(selected)
	}
	if node.IsMultiselectable() {
		desired["aria-multiselectable"] = "true"
	}
	if node.IsRequired() {
		desired["aria-required"] = "true"
	}
	if node.Data().IsReadOnly() {
		desired["aria-readonly"] = "true"
	}
	if node.IsBusy() {
		desired["aria-busy"] = "true"
	}
	if node.IsModal() {
		desired["aria-modal"] = "true"
	}
	if invalid, ok := node.Data().Invalid(); ok {
		desired["aria-invalid"] = invalidToARIA(invalid)
	}
	if current, ok := node.AriaCurrent(); ok {
		desired["aria-current"] = ariaCurrentToARIA(current)
	}
	if popup, ok := node.HasPopup(); ok {
		desired["aria-haspopup"] = hasPopupToARIA(popup)
	}
	if level, ok := node.Level(); ok && level > 0 {
		desired["aria-level"] = strconv.Itoa(level)
	}
	if pos, ok := node.PositionInSet(); ok {
		desired["aria-posinset"] = strconv.Itoa(pos)
	}
	if size, ok := node.SizeOfSet(); ok {
		desired["aria-setsize"] = strconv.Itoa(size)
	}
	if orient, ok := node.Orientation(); ok {
		if orient == a11y.OrientationHorizontal {
			desired["aria-orientation"] = "horizontal"
		} else {
			desired["aria-orientation"] = "vertical"
		}
	}
	if sortDir, ok := node.SortDirection(); ok {
		desired["aria-sort"] = sortDirectionToARIA(sortDir)
	}
	if numVal, ok := node.NumericValue(); ok {
		desired["aria-valuenow"] = formatF64(numVal)
	}
	if minVal, ok := node.MinNumericValue(); ok {
		desired["aria-valuemin"] = formatF64(minVal)
	}
	if maxVal, ok := node.MaxNumericValue(); ok {
		desired["aria-valuemax"] = formatF64(maxVal)
	}
	if hasValue && value != "" && !node.LabelComesFromValue() {
		if isRangeOrValueRole(node.Role()) {
			desired["aria-valuetext"] = value
		}
	}
	if placeholder, ok := node.Data().Placeholder(); ok && placeholder != "" {
		desired["aria-placeholder"] = placeholder
	}
	if node.IsMultiline() {
		desired["aria-multiline"] = "true"
	}

	if live, ok := node.Data().Live(); ok && live != a11y.LiveOff {
		if live == a11y.LiveAssertive {
			desired["aria-live"] = "assertive"
		} else {
			desired["aria-live"] = "polite"
		}
	}
	if node.IsLiveAtomic() {
		desired["aria-atomic"] = "true"
	}

	if !node.IsRoot() && !node.IsDisabled() && node.IsFocusable(consumer.CommonFilterWithRootException) {
		desired["tabindex"] = "0"
	} else if node.IsFocused() {
		desired["tabindex"] = "-1"
	}

	for k := range rec.attrs {
		if _, keep := desired[k]; !keep {
			rec.element.removeAttribute(k)
			delete(rec.attrs, k)
		}
	}
	for k, v := range desired {
		if prev, ok := rec.attrs[k]; !ok || prev != v {
			rec.element.setAttribute(k, v)
			rec.attrs[k] = v
		}
	}

	if !hasChildren {
		var leafText string
		switch {
		case node.IsTextInput() && hasValue:
			leafText = value
		case node.LabelComesFromValue() && hasValue:
			leafText = value
		case hasLabel:
			leafText = label
		case hasValue:
			leafText = value
		}
		if !rec.hasText || rec.textContent != leafText {
			rec.element.setTextContent(leafText)
			rec.textContent = leafText
			rec.hasText = true
		}
	}
}

func (b *webA11yBridge) syncBounds(node *consumer.Node, rec *a11yNodeRecord) bool {
	bbox, ok := node.BoundingBox()
	if !ok {
		return false
	}
	scale := float64(b.scaleFactor)
	if scale <= 0 || math.IsNaN(scale) || math.IsInf(scale, 0) {
		scale = 1
	}

	absX := bbox.X0 / scale
	absY := bbox.Y0 / scale
	width := max((bbox.X1-bbox.X0)/scale, 0)
	height := max((bbox.Y1-bbox.Y0)/scale, 0)

	var parentX, parentY float64
	if parent, ok := node.FilteredParent(consumer.CommonFilterWithRootException); ok {
		if parentRec, ok := b.nodes[parent.ID()]; ok && parentRec.hasBounds {
			parentX = parentRec.boundsOrigin[0]
			parentY = parentRec.boundsOrigin[1]
		} else if parentBbox, ok := parent.BoundingBox(); ok {
			parentX = parentBbox.X0 / scale
			parentY = parentBbox.Y0 / scale
		}
	}

	relX := absX - parentX
	relY := absY - parentY

	originChanged := !rec.hasBounds || rec.boundsOrigin[0] != absX || rec.boundsOrigin[1] != absY
	rec.boundsOrigin = [2]float64{absX, absY}
	rec.hasBounds = true

	transformCSS := fmt.Sprintf("translate3d(%spx, %spx, 0)", formatCSSPx(relX), formatCSSPx(relY))
	widthCSS := formatCSSPx(width) + "px"
	heightCSS := formatCSSPx(height) + "px"

	if rec.transformCSS != transformCSS {
		rec.element.setStyle("transform", transformCSS)
		rec.transformCSS = transformCSS
	}
	if rec.widthCSS != widthCSS {
		rec.element.setStyle("width", widthCSS)
		rec.widthCSS = widthCSS
	}
	if rec.heightCSS != heightCSS {
		rec.element.setStyle("height", heightCSS)
		rec.heightCSS = heightCSS
	}
	return originChanged
}

func (b *webA11yBridge) collectLiveAnnouncement(node *consumer.Node, rec *a11yNodeRecord, isNew bool, batch *a11yChangeBatch) {
	role := node.Role()
	live := node.Live()
	isAlert := role == a11y.RoleAlert || live == a11y.LiveAssertive
	isStatus := role == a11y.RoleStatus || role == a11y.RoleLog || live == a11y.LivePolite
	if !isAlert && !isStatus {
		return
	}
	text := liveAnnouncementText(node)
	if text == "" {
		rec.liveText = ""
		return
	}
	if !isNew && rec.liveText == text {
		return
	}
	rec.liveText = text
	if isAlert {
		batch.liveAssertiveTxt = text
	} else {
		batch.livePoliteText = text
	}
}

func liveAnnouncementText(node *consumer.Node) string {
	if label, ok := node.Label(); ok && label != "" {
		return label
	}
	if value, ok := node.Value(); ok && value != "" {
		return value
	}
	return ""
}

func (b *webA11yBridge) syncFocus(state *consumer.State, focusID consumer.NodeID) {
	node, ok := state.NodeByID(focusID)
	if !ok {
		return
	}
	isTextInput := node.IsTextInput()
	label, _ := node.Label()
	if b.onFocusTextInput != nil {
		b.onFocusTextInput(label, isTextInput)
	}
	if (isTextInput || node.IsRoot()) && b.imeMirrorElement != nil && b.dom.isActiveElement(b.imeMirrorElement) {
		return
	}
	rec, ok := b.nodes[focusID]
	if !ok {
		return
	}
	if b.dom.isActiveElement(rec.element) {
		return
	}
	b.suppressOutboundFocus = true
	rec.element.focusPreventScroll()
	b.suppressOutboundFocus = false
}

func (b *webA11yBridge) resolveNodeFromElement(el a11yElement) (a11y.NodeID, a11y.TreeID, bool) {
	if b.tree == nil {
		return 0, a11y.TreeID{}, false
	}
	current := el
	for current != nil {
		if attrID, ok := current.getAttribute(a11yNodeIDAttr); ok {
			if nodeID, ok := b.idByAttr[attrID]; ok {
				return b.tree.State().LocateNode(nodeID)
			}
			return 0, a11y.TreeID{}, false
		}
		if b.container != nil && b.dom.isSameElement(current, b.container) {
			return 0, a11y.TreeID{}, false
		}
		current = current.parent()
	}
	return 0, a11y.TreeID{}, false
}

func (b *webA11yBridge) isInsideOverlayOrMirror(el a11yElement) bool {
	if el == nil {
		return false
	}
	if b.imeMirrorElement != nil && b.dom.isSameElement(el, b.imeMirrorElement) {
		return true
	}
	current := el
	for current != nil {
		if b.container != nil && b.dom.isSameElement(current, b.container) {
			return true
		}
		current = current.parent()
	}
	return false
}

func (b *webA11yBridge) dispatchAction(action a11y.Action, target a11y.NodeID, treeID a11y.TreeID) {
	if !b.hasCallbacks || b.callbacks.Action == nil {
		return
	}
	b.callbacks.Action(a11y.ActionRequest{
		Action:     action,
		TargetTree: treeID,
		TargetNode: target,
	})
}

func (b *webA11yBridge) handleFocusIn(event a11yDOMEvent) {
	if b.suppressOutboundFocus {
		return
	}
	localID, treeID, ok := b.resolveNodeFromElement(event.target())
	if !ok {
		return
	}
	b.dispatchAction(a11y.ActionFocus, localID, treeID)
}

func (b *webA11yBridge) handleFocusOut(event a11yDOMEvent) {
	if b.suppressOutboundFocus {
		return
	}
	if b.isInsideOverlayOrMirror(event.relatedTarget()) {
		return
	}
	localID, treeID, ok := b.resolveNodeFromElement(event.target())
	if !ok {
		return
	}
	b.dispatchAction(a11y.ActionBlur, localID, treeID)
}

func (b *webA11yBridge) handleClick(event a11yDOMEvent) {
	localID, treeID, ok := b.resolveNodeFromElement(event.target())
	if !ok {
		return
	}
	event.preventDefault()
	b.dispatchAction(a11y.ActionClick, localID, treeID)
}

func (b *webA11yBridge) handleOverlayKeyDown(event a11yDOMEvent) {
	if b.onKeyDown == nil {
		return
	}
	if raw, ok := event.rawJS(); ok {
		b.onKeyDown(raw)
	}
}

func (b *webA11yBridge) handleOverlayKeyUp(event a11yDOMEvent) {
	if b.onKeyUp == nil {
		return
	}
	if raw, ok := event.rawJS(); ok {
		b.onKeyUp(raw)
	}
}

func (b *webA11yBridge) focusedNodeLabel() (string, bool) {
	if b == nil || !b.active || b.tree == nil {
		return "", false
	}
	focused, ok := b.tree.State().Focus()
	if !ok {
		return "", false
	}
	return focused.Label()
}

// Close deactivates accessibility, removes the DOM overlay and sentinel, and releases all listeners.
func (b *webA11yBridge) Close() {
	if b == nil || b.closed {
		return
	}
	b.closed = true
	wasActive := b.active
	b.active = false

	b.removeSentinel()
	for _, l := range b.containerListeners {
		l.Close()
	}
	b.containerListeners = nil

	if b.container != nil {
		b.container.remove()
		b.container = nil
	}
	b.treeRoot = nil
	b.politeLiveRegion = nil
	b.assertiveLiveRegion = nil
	b.tree = nil
	clear(b.nodes)
	clear(b.idByAttr)
	clear(b.attrByID)

	if wasActive && b.hasCallbacks && b.callbacks.Deactivation != nil {
		b.callbacks.Deactivation()
	}
}

func mapA11yRole(node *consumer.Node) (tag string, ariaRole string) {
	switch node.Role() {
	case a11y.RoleButton, a11y.RoleDefaultButton:
		return "button", ""
	case a11y.RoleLink:
		return "a", "link"
	case a11y.RoleHeading:
		level, ok := node.Level()
		if ok && level >= 1 && level <= 6 {
			return "h" + strconv.Itoa(level), ""
		}
		return "div", "heading"
	case a11y.RoleMain:
		return "main", ""
	case a11y.RoleNavigation:
		return "nav", ""
	case a11y.RoleBanner:
		return "header", "banner"
	case a11y.RoleContentInfo, a11y.RoleFooter:
		return "footer", "contentinfo"
	case a11y.RoleComplementary:
		return "aside", ""
	case a11y.RoleRegion:
		return "section", "region"
	case a11y.RoleSearch:
		return "div", "search"
	case a11y.RoleForm:
		return "form", ""
	case a11y.RoleArticle:
		return "article", ""
	case a11y.RoleParagraph:
		return "p", ""
	case a11y.RoleList:
		return "ul", "list"
	case a11y.RoleListItem:
		return "li", ""
	case a11y.RoleDialog:
		return "div", "dialog"
	case a11y.RoleAlertDialog:
		return "div", "alertdialog"
	case a11y.RoleCheckBox:
		return "div", "checkbox"
	case a11y.RoleRadioButton:
		return "div", "radio"
	case a11y.RoleSwitch:
		return "button", "switch"
	case a11y.RoleSlider:
		return "div", "slider"
	case a11y.RoleSpinButton:
		return "div", "spinbutton"
	case a11y.RoleProgressIndicator:
		return "div", "progressbar"
	case a11y.RoleMeter:
		return "div", "meter"
	case a11y.RoleSearchInput:
		return "div", "searchbox"
	case a11y.RoleTextInput, a11y.RoleMultilineTextInput, a11y.RoleDateInput,
		a11y.RoleDateTimeInput, a11y.RoleWeekInput, a11y.RoleMonthInput, a11y.RoleTimeInput,
		a11y.RoleEmailInput, a11y.RoleNumberInput, a11y.RolePasswordInput, a11y.RolePhoneNumberInput,
		a11y.RoleUrlInput:
		return "div", "textbox"
	case a11y.RoleComboBox, a11y.RoleEditableComboBox:
		return "div", "combobox"
	case a11y.RoleTabList:
		return "div", "tablist"
	case a11y.RoleTab:
		return "div", "tab"
	case a11y.RoleTabPanel:
		return "div", "tabpanel"
	case a11y.RoleMenu:
		return "div", "menu"
	case a11y.RoleMenuBar:
		return "div", "menubar"
	case a11y.RoleMenuItem:
		return "div", "menuitem"
	case a11y.RoleMenuItemCheckBox:
		return "div", "menuitemcheckbox"
	case a11y.RoleMenuItemRadio:
		return "div", "menuitemradio"
	case a11y.RoleListBox:
		return "div", "listbox"
	case a11y.RoleListBoxOption, a11y.RoleMenuListOption:
		return "div", "option"
	case a11y.RoleTree:
		return "div", "tree"
	case a11y.RoleTreeItem:
		return "div", "treeitem"
	case a11y.RoleTreeGrid:
		return "div", "treegrid"
	case a11y.RoleTable:
		return "div", "table"
	case a11y.RoleGrid, a11y.RoleListGrid:
		return "div", "grid"
	case a11y.RoleRow:
		return "div", "row"
	case a11y.RoleRowGroup:
		return "div", "rowgroup"
	case a11y.RoleCell:
		return "div", "cell"
	case a11y.RoleGridCell:
		return "div", "gridcell"
	case a11y.RoleColumnHeader:
		return "div", "columnheader"
	case a11y.RoleRowHeader:
		return "div", "rowheader"
	case a11y.RoleToolbar:
		return "div", "toolbar"
	case a11y.RoleTooltip:
		return "div", "tooltip"
	case a11y.RoleStatus:
		return "div", "status"
	case a11y.RoleAlert:
		return "div", "alert"
	case a11y.RoleLog:
		return "div", "log"
	case a11y.RoleTimer:
		return "div", "timer"
	case a11y.RoleGroup:
		return "div", "group"
	case a11y.RoleRadioGroup:
		return "div", "radiogroup"
	case a11y.RoleSplitter:
		return "div", "separator"
	case a11y.RoleScrollBar:
		return "div", "scrollbar"
	case a11y.RoleImage:
		return "div", "img"
	case a11y.RoleLabel:
		return "span", ""
	case a11y.RoleApplication:
		return "div", "application"
	case a11y.RoleDocument:
		return "div", "document"
	case a11y.RoleNote:
		return "div", "note"
	case a11y.RoleFeed:
		return "div", "feed"
	case a11y.RoleFigure:
		return "figure", ""
	case a11y.RoleWindow, a11y.RoleRootWebArea, a11y.RolePane:
		return "div", ""
	default:
		return "div", ""
	}
}

func isRangeOrValueRole(role a11y.Role) bool {
	switch role {
	case a11y.RoleSlider, a11y.RoleSpinButton, a11y.RoleProgressIndicator, a11y.RoleMeter, a11y.RoleScrollBar:
		return true
	}
	return false
}

func toggledToARIA(t a11y.Toggled) string {
	switch t {
	case a11y.ToggledTrue:
		return "true"
	case a11y.ToggledMixed:
		return "mixed"
	default:
		return "false"
	}
}

func invalidToARIA(v a11y.Invalid) string {
	switch v {
	case a11y.InvalidGrammar:
		return "grammar"
	case a11y.InvalidSpelling:
		return "spelling"
	default:
		return "true"
	}
}

func ariaCurrentToARIA(c a11y.AriaCurrent) string {
	switch c {
	case a11y.AriaCurrentTrue:
		return "true"
	case a11y.AriaCurrentPage:
		return "page"
	case a11y.AriaCurrentStep:
		return "step"
	case a11y.AriaCurrentLocation:
		return "location"
	case a11y.AriaCurrentDate:
		return "date"
	case a11y.AriaCurrentTime:
		return "time"
	default:
		return "false"
	}
}

func hasPopupToARIA(p a11y.HasPopup) string {
	switch p {
	case a11y.HasPopupMenu:
		return "menu"
	case a11y.HasPopupListbox:
		return "listbox"
	case a11y.HasPopupTree:
		return "tree"
	case a11y.HasPopupGrid:
		return "grid"
	case a11y.HasPopupDialog:
		return "dialog"
	default:
		return "true"
	}
}

func sortDirectionToARIA(d a11y.SortDirection) string {
	switch d {
	case a11y.SortDirectionAscending:
		return "ascending"
	case a11y.SortDirectionDescending:
		return "descending"
	default:
		return "other"
	}
}

func formatCSSPx(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "0"
	}
	if math.Abs(v) < 1e-6 {
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}
