package gpui

import (
	"fmt"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/gpuiutil"
)

// Element is implemented by types that participate in laying out and painting the contents of a
// window. RL is the state returned from RequestLayout and PP the state returned from Prepaint.
type Element[RL, PP any] interface {
	// ElementID returns the element's unique identifier among the children of its nearest
	// ancestor with an id, if it has one; it is upstream's Element::id.
	ElementID() (ElementID, bool)
	// SourceLocation returns where the element was constructed, or nil.
	SourceLocation() *SourceLocation
	// RequestLayout requests a layout from taffy and initializes the element's state.
	RequestLayout(id *GlobalElementID, inspectorID *InspectorElementID, window *Window, cx *App) (LayoutID, RL)
	// Prepaint commits the element's bounds to the current frame.
	Prepaint(id *GlobalElementID, inspectorID *InspectorElementID, bounds Bounds[Pixels], requestLayout *RL, window *Window, cx *App) PP
	// Paint paints the element to the screen.
	Paint(id *GlobalElementID, inspectorID *InspectorElementID, bounds Bounds[Pixels], requestLayout *RL, prepaint *PP, window *Window, cx *App)
}

// ElementA11y is the optional accessibility hook of an Element. Elements that do not implement
// it, or whose A11yRole reports false, are not included in the accessibility tree.
type ElementA11y interface {
	// A11yRole returns the element's accessible role.
	A11yRole() (a11y.Role, bool)
	// WriteA11yInfo writes accessibility properties to node; it is called only when A11yRole
	// reports true.
	WriteA11yInfo(node *a11y.Node)
}

// ElementA11ySyntheticChildren is the optional hook that adds synthetic accessibility children to
// an element that has an id and an accessible role; PP is the element's prepaint state.
type ElementA11ySyntheticChildren[PP any] interface {
	// ElementA11ySyntheticChildren adds synthetic child nodes with builder.
	ElementA11ySyntheticChildren(prepaint *PP, builder *A11ySubtreeBuilder)
}

// IntoElement is implemented by any type that can be converted into an element.
type IntoElement interface {
	// IntoAnyElement converts the value into a dynamically typed AnyElement.
	IntoAnyElement() AnyElement
}

// Render is implemented by *T when entities of type T can be drawn to the screen as views.
type Render[T any] interface {
	// Render renders the view into an element tree.
	Render(window *Window, cx *Context[T]) IntoElement
}

// Render renders the empty element.
func (Empty) Render(window *Window, cx *Context[Empty]) IntoElement {
	return Empty{}
}

// RenderOnce is implemented by components: plain data rendered once into an element tree.
type RenderOnce interface {
	// Render renders the component into an element tree, consuming it.
	Render(window *Window, cx *App) IntoElement
}

// ParentElement is implemented by elements that accept child elements; embed Parent to get
// Child, Children and ChildText.
type ParentElement interface {
	// Extend extends the element's children with elements.
	Extend(elements []AnyElement)
}

type parentChildAppender interface {
	appendChild(element AnyElement)
	appendChildren(children []IntoElement)
}

// Parent is the ParentElement mixin; bind it with BindParent.
type Parent[S ParentElement] struct {
	self S
}

// BindParent binds a Parent mixin to the element that embeds it.
func BindParent[S ParentElement](m *Parent[S], self S) {
	m.self = self
}

func appendParentChild[S ParentElement](self S, element AnyElement) {
	if appender, ok := any(self).(parentChildAppender); ok {
		appender.appendChild(element)
		return
	}
	self.Extend([]AnyElement{element})
}

// Child adds a single child element.
func (p *Parent[S]) Child(child IntoElement) S {
	appendParentChild(p.self, child.IntoAnyElement())
	return p.self
}

// Children adds multiple child elements.
func (p *Parent[S]) Children(children ...IntoElement) S {
	if appender, ok := any(p.self).(parentChildAppender); ok {
		appender.appendChildren(children)
		return p.self
	}
	if len(children) == 0 {
		p.self.Extend(nil)
		return p.self
	}
	elements := make([]AnyElement, 0, len(children))
	for _, child := range children {
		elements = append(elements, child.IntoAnyElement())
	}
	p.self.Extend(elements)
	return p.self
}

// ChildText adds a text child, upstream's child("...").
func (p *Parent[S]) ChildText(text string) S {
	appendParentChild(p.self, SharedString(text).IntoAnyElement())
	return p.self
}

type globalElementIDNode struct {
	parent *globalElementIDNode
	id     ElementID
	hash   pathHash
	depth  uint32
}

// GlobalElementID is a globally unique identifier for an element, used to track state across
// frames: the path of element ids from the window root with its hash computed once. Equality
// compares the hash and then the full path; compare with Equal rather than ==.
type GlobalElementID struct {
	tail *globalElementIDNode
	hash pathHash
}

type pathHash uint64

const emptyPathHash pathHash = 0

func (h pathHash) extend(id ElementID) pathHash {
	hasher := FxHasher{hash: uint64(h)}
	id.Hash(&hasher)
	return pathHash(hasher.Finish())
}

func foldPathHash(ids []ElementID) pathHash {
	hash := emptyPathHash
	for _, id := range ids {
		hash = hash.extend(id)
	}
	return hash
}

func newGlobalElementID(ids []ElementID) GlobalElementID {
	var tail *globalElementIDNode
	hash := emptyPathHash
	for i, id := range ids {
		hash = hash.extend(id)
		tail = &globalElementIDNode{
			parent: tail,
			id:     id,
			hash:   hash,
			depth:  uint32(i + 1),
		}
	}
	return GlobalElementID{tail: tail, hash: hash}
}

func (g *GlobalElementID) accesskitNodeID() a11y.NodeID {
	return a11y.NodeID(uint64(g.hash))
}

// DefaultGlobalElementID returns the id of the empty path; it equals the zero value.
func DefaultGlobalElementID() GlobalElementID {
	return GlobalElementID{}
}

// IDs returns the path of element ids (upstream's Deref to [ElementId]); the slice is read-only.
func (g GlobalElementID) IDs() []ElementID {
	if g.tail == nil {
		return nil
	}
	ids := make([]ElementID, g.tail.depth)
	for node := g.tail; node != nil; node = node.parent {
		ids[node.depth-1] = node.id
	}
	return ids
}

// Equal reports whether g and other are the same path.
func (g GlobalElementID) Equal(other GlobalElementID) bool {
	if g.hash != other.hash {
		return false
	}
	if g.tail == other.tail {
		return true
	}
	a, b := g.tail, other.tail
	if a == nil || b == nil || a.depth != b.depth {
		return false
	}
	for a != b {
		if a.id != b.id {
			return false
		}
		a = a.parent
		b = b.parent
	}
	return true
}

// Hash feeds the precomputed path hash to h.
func (g GlobalElementID) Hash(h *FxHasher) {
	h.WriteU64(uint64(g.hash))
}

// String joins the ids of the path with ".".
func (g GlobalElementID) String() string {
	ids := g.IDs()
	var b strings.Builder
	for i, elementID := range ids {
		if i > 0 {
			b.WriteString(".")
		}
		b.WriteString(elementID.String())
	}
	return b.String()
}

// SourceLocation is a source position recorded when an element is constructed (upstream's
// &'static panic::Location). Values from CallerSourceLocation are interned per call site.
type SourceLocation struct {
	// File is the source file name.
	File string
	// Line is the 1-based line number.
	Line uint32
	// Column is the 1-based column number, or 0 when unknown.
	Column uint32
}

var sourceLocations sync.Map

// CallerSourceLocation returns a call site, the equivalent of #[track_caller] and
// Location::caller(): skip 0 is the line that calls CallerSourceLocation, 1 the line that called
// that function, and so on. It returns nil when the frame is unknown.
func CallerSourceLocation(skip int) *SourceLocation {
	var pcs [1]uintptr
	if runtime.Callers(skip+2, pcs[:]) == 0 {
		return nil
	}
	if loc, ok := sourceLocations.Load(pcs[0]); ok {
		return loc.(*SourceLocation)
	}
	frame, _ := runtime.CallersFrames(pcs[:]).Next()
	loc := &SourceLocation{File: frame.File, Line: uint32(frame.Line)}
	actual, _ := sourceLocations.LoadOrStore(pcs[0], loc)
	return actual.(*SourceLocation)
}

func debugCallerSourceLocation(skip int) *SourceLocation {
	if !gpuiutil.DebugAssertions {
		return nil
	}
	return CallerSourceLocation(skip + 1)
}

// String formats the location as file:line:column.
func (l SourceLocation) String() string {
	return l.File + ":" + strconv.FormatUint(uint64(l.Line), 10) + ":" + strconv.FormatUint(uint64(l.Column), 10)
}

// Hash feeds the location to h as Rust's derived Hash for Location does.
func (l SourceLocation) Hash(h *FxHasher) {
	h.WriteString(l.File)
	h.WriteU64(uint64(l.Line))
	h.WriteU64(uint64(l.Column))
}

type elementObject interface {
	innerElement() any
	requestLayout(window *Window, cx *App) LayoutID
	prepaint(window *Window, cx *App)
	paint(window *Window, cx *App)
	layoutAsRoot(availableSpace SizeOf[AvailableSpace], window *Window, cx *App) Size[Pixels]
}

// Drawable is a wrapper around an Element that allows it to be drawn in a window.
type Drawable[RL, PP any] struct {
	// Element is the drawn element.
	Element  Element[RL, PP]
	globalID GlobalElementID
	phase    elementDrawPhase[RL, PP]
}

type elementDrawPhaseKind uint8

const (
	elementDrawPhaseStart elementDrawPhaseKind = iota
	elementDrawPhaseInProgress
	elementDrawPhaseRequestLayout
	elementDrawPhaseLayoutComputed
	elementDrawPhasePrepaint
	elementDrawPhasePainted
)

type elementDrawPhase[RL, PP any] struct {
	kind           elementDrawPhaseKind
	layoutID       LayoutID
	nodeID         dispatchNodeID
	inspectorID    *InspectorElementID
	availableSpace SizeOf[AvailableSpace]
	bounds         Bounds[Pixels]
	requestLayout  RL
	prepaint       PP
}

func (d *Drawable[RL, PP]) globalIDPtr() *GlobalElementID {
	if d.globalID.tail == nil {
		return nil
	}
	return &d.globalID
}

func newDrawable[RL, PP any](element Element[RL, PP]) *Drawable[RL, PP] {
	return &Drawable[RL, PP]{
		Element: element,
		phase:   elementDrawPhase[RL, PP]{kind: elementDrawPhaseStart},
	}
}

func (d *Drawable[RL, PP]) requestLayout(window *Window, cx *App) LayoutID {
	if d.phase.kind != elementDrawPhaseStart {
		panic("must call request_layout only once")
	}
	d.phase.kind = elementDrawPhaseInProgress

	var globalID *GlobalElementID
	if elementID, ok := d.Element.ElementID(); ok {
		d.globalID = prepareElementID(elementID, window)
		globalID = &d.globalID
	} else {
		d.globalID = GlobalElementID{}
	}

	var inspectorID *InspectorElementID
	if window.inspectorEnabled() {
		if source := d.Element.SourceLocation(); source != nil {
			id := prepareInspectorID(source, window)
			inspectorID = &id
		}
	}

	d.phase.layoutID, d.phase.requestLayout = d.Element.RequestLayout(globalID, inspectorID, window, cx)

	if globalID != nil {
		window.elementIDStack.pop()
	}

	d.phase.inspectorID = inspectorID
	d.phase.kind = elementDrawPhaseRequestLayout
	return d.phase.layoutID
}

func debugAssertIDStack(globalID *GlobalElementID, window *Window) {
	if !gpuiutil.DebugAssertions {
		return
	}
	if globalID == nil {
		panic("called `Option::unwrap()` on a `None` value")
	}
	if !globalID.Equal(window.elementIDStack.globalID()) {
		panic(fmt.Sprintf("assertion `left == right` failed\n  left: %#v\n right: %#v", globalID.IDs(), window.elementIDStack.globalID().IDs()))
	}
}

func (d *Drawable[RL, PP]) prepaint(window *Window, cx *App) {
	if d.phase.kind != elementDrawPhaseRequestLayout && d.phase.kind != elementDrawPhaseLayoutComputed {
		panic("must call request_layout before prepaint")
	}
	d.phase.kind = elementDrawPhaseInProgress
	layoutID := d.phase.layoutID
	globalID := d.globalIDPtr()
	inspectorID := d.phase.inspectorID

	if elementID, ok := d.Element.ElementID(); ok {
		if globalID == nil {
			if gpuiutil.DebugAssertions {
				panic("called `Option::unwrap()` on a `None` value")
			}
			window.elementIDStack.push(elementID)
		} else {
			if gpuiutil.DebugAssertions && globalID.tail.id != elementID {
				panic(fmt.Sprintf("assertion `left == right` failed\n  left: %#v\n right: %#v", globalID.tail.id, elementID))
			}
			window.elementIDStack.pushNode(globalID.tail)
		}
		debugAssertIDStack(globalID, window)
	}

	bounds := window.LayoutBounds(layoutID)
	pushedA11yNode := false
	a11yActive := window.a11y.isActive()
	var prevA11yElement activeA11yElement
	if a11yActive {
		prevA11yElement = window.a11y.activeElement
		window.a11y.activeElement = activeA11yElement{}
	}
	if a11yActive && !window.IsInert() && !window.IsPresentationOnly() {
		if globalID != nil {
			if withA11y, ok := any(d.Element).(ElementA11y); ok {
				if role, ok := withA11y.A11yRole(); ok {
					nodeID := globalID.accesskitNodeID()
					node := a11y.NewNode(role)
					scale := window.ScaleFactor()
					effectiveBounds := bounds
					var activeTransform affine2
					hasTransform := false
					if t, ok := window.currentTransform(); ok {
						effectiveBounds = affineBounds(t.affine, bounds)
						activeTransform = t.affine
						hasTransform = true
					}
					node.SetBounds(a11yRectFromBounds(effectiveBounds, scale))
					withA11y.WriteA11yInfo(&node)
					if len(window.revealScrollers) != 0 {
						node.AddAction(a11y.ActionScrollIntoView)
					}
					window.a11y.nodeBounds[nodeID] = effectiveBounds
					if expanded, ok := node.IsExpanded(); ok {
						window.a11y.nodeExpanded[nodeID] = expanded
					}
					pushedA11yNode = window.a11y.nodes.push(nodeID, node)
					if pushedA11yNode {
						if len(window.revealScrollers) != 0 {
							window.a11y.scrollTargets[nodeID] = focusTarget{
								bounds:    bounds,
								scrollers: slices.Clone(window.revealScrollers),
							}
						}
						window.a11y.activeElement = activeA11yElement{
							hasNode:      true,
							nodeID:       nodeID,
							rawBounds:    bounds,
							hasTransform: hasTransform,
							transform:    activeTransform,
						}
						if gpuiutil.DebugAssertions {
							window.a11y.nodes.recordNodeInfo(nodeID, nodeDebugInfo{
								synthetic:      false,
								view:           a11yViewTypeName(window),
								elementID:      lastElementIDDebug(globalID),
								sourceLocation: d.Element.SourceLocation(),
							})
						}
					}
				}
			}
		}
	}

	nodeID := window.nextFrame.dispatchTree.pushNode()
	d.phase.prepaint = d.Element.Prepaint(globalID, inspectorID, bounds, &d.phase.requestLayout, window, cx)
	window.nextFrame.dispatchTree.popNode()

	if pushedA11yNode {
		if globalID != nil {
			builder := newA11ySubtreeBuilder(globalID.accesskitNodeID(), &window.a11y.nodes)
			if window.a11y.activeElement.hasTransform {
				builder = builder.withTransform(window.a11y.activeElement.transform, window.ScaleFactor())
			}
			if gpuiutil.DebugAssertions {
				builder = builder.withCreator(nodeCreator{
					view:           a11yViewTypeName(window),
					elementID:      lastElementIDDebug(globalID),
					sourceLocation: d.Element.SourceLocation(),
				})
			}
			if synthetic, ok := any(d.Element).(ElementA11ySyntheticChildren[PP]); ok {
				synthetic.ElementA11ySyntheticChildren(&d.phase.prepaint, &builder)
			}
		}
		window.a11y.nodes.pop()
	}
	if a11yActive {
		window.a11y.activeElement = prevA11yElement
	}

	if globalID != nil {
		window.elementIDStack.pop()
	}

	d.phase.layoutID = LayoutID{}
	d.phase.availableSpace = SizeOf[AvailableSpace]{}
	d.phase.nodeID = nodeID
	d.phase.bounds = bounds
	d.phase.kind = elementDrawPhasePrepaint
}

func a11yViewTypeName(window *Window) Option[string] {
	if name, ok := window.a11y.viewTypeNames[window.CurrentView()]; ok {
		return Some(name)
	}
	return None[string]()
}

func lastElementIDDebug(globalID *GlobalElementID) Option[string] {
	if globalID.tail == nil {
		return None[string]()
	}
	return Some(fmt.Sprintf("%#v", globalID.tail.id))
}

func (d *Drawable[RL, PP]) paintState(window *Window, cx *App) {
	if d.phase.kind != elementDrawPhasePrepaint {
		panic("must call prepaint before paint")
	}
	d.phase.kind = elementDrawPhaseInProgress
	globalID := d.globalIDPtr()

	if elementID, ok := d.Element.ElementID(); ok {
		if globalID == nil {
			if gpuiutil.DebugAssertions {
				panic("called `Option::unwrap()` on a `None` value")
			}
			window.elementIDStack.push(elementID)
		} else {
			if gpuiutil.DebugAssertions && globalID.tail.id != elementID {
				panic(fmt.Sprintf("assertion `left == right` failed\n  left: %#v\n right: %#v", globalID.tail.id, elementID))
			}
			window.elementIDStack.pushNode(globalID.tail)
		}
		debugAssertIDStack(globalID, window)
	}

	window.nextFrame.dispatchTree.setActiveNode(d.phase.nodeID)
	d.Element.Paint(globalID, d.phase.inspectorID, d.phase.bounds, &d.phase.requestLayout, &d.phase.prepaint, window, cx)

	if globalID != nil {
		window.elementIDStack.pop()
	}
}

func (d *Drawable[RL, PP]) paint(window *Window, cx *App) (RL, PP) {
	d.paintState(window, cx)
	requestLayout := d.phase.requestLayout
	prepaint := d.phase.prepaint
	d.phase = elementDrawPhase[RL, PP]{kind: elementDrawPhasePainted}
	return requestLayout, prepaint
}

func (d *Drawable[RL, PP]) paintInPlace(window *Window, cx *App) {
	d.paintState(window, cx)
	d.phase = elementDrawPhase[RL, PP]{kind: elementDrawPhasePainted}
}

func (d *Drawable[RL, PP]) layoutAsRoot(availableSpace SizeOf[AvailableSpace], window *Window, cx *App) Size[Pixels] {
	if d.phase.kind == elementDrawPhaseStart {
		d.requestLayout(window, cx)
	}

	var layoutID LayoutID
	switch d.phase.kind {
	case elementDrawPhaseRequestLayout:
		d.phase.kind = elementDrawPhaseInProgress
		layoutID = d.phase.layoutID
		window.ComputeLayout(layoutID, availableSpace, cx)
	case elementDrawPhaseLayoutComputed:
		d.phase.kind = elementDrawPhaseInProgress
		layoutID = d.phase.layoutID
		if availableSpace != d.phase.availableSpace {
			window.ComputeLayout(layoutID, availableSpace, cx)
		}
	default:
		panic("cannot measure after painting")
	}
	d.phase.availableSpace = availableSpace
	d.phase.kind = elementDrawPhaseLayoutComputed

	return window.LayoutBounds(layoutID).Size
}

type drawableObject[RL, PP any] struct {
	*Drawable[RL, PP]
}

func (d drawableObject[RL, PP]) innerElement() any {
	return d.Element
}

func (d drawableObject[RL, PP]) paint(window *Window, cx *App) {
	d.Drawable.paintInPlace(window, cx)
}

// AnyElement is a dynamically typed element that can be used to store any element type. Copying
// the value aliases the same element, as a Rust move does.
type AnyElement struct {
	element elementObject
}

// NewAnyElement boxes element into an AnyElement, erasing its concrete type.
func NewAnyElement[RL, PP any](element Element[RL, PP]) AnyElement {
	return AnyElement{element: drawableObject[RL, PP]{newDrawable(element)}}
}

// IntoAnyElement returns the element itself.
func (e AnyElement) IntoAnyElement() AnyElement {
	return e
}

// DowncastMut returns the boxed element as a *T when the element stored in e is a *T.
func (e *AnyElement) DowncastMut[T any]() (*T, bool) {
	inner, ok := e.element.innerElement().(*T)
	return inner, ok
}

// RequestLayout requests the layout id of the element stored in this AnyElement; parents use it
// to lay out their children.
func (e *AnyElement) RequestLayout(window *Window, cx *App) LayoutID {
	return e.element.requestLayout(window, cx)
}

// Prepaint prepares the element to be painted by storing its bounds, giving it a chance to draw
// hitboxes and request autoscroll before the final paint pass is confirmed.
func (e *AnyElement) Prepaint(window *Window, cx *App) {
	e.element.prepaint(window, cx)
}

// Paint paints the element stored in this AnyElement.
func (e *AnyElement) Paint(window *Window, cx *App) {
	e.element.paint(window, cx)
}

// LayoutAsRoot performs layout for this element within availableSpace and returns its size.
func (e *AnyElement) LayoutAsRoot(availableSpace SizeOf[AvailableSpace], window *Window, cx *App) Size[Pixels] {
	return e.element.layoutAsRoot(availableSpace, window, cx)
}

// PrepaintAt prepaints this element at the given absolute origin.
func (e *AnyElement) PrepaintAt(origin Point[Pixels], window *Window, cx *App) {
	window.WithAbsoluteElementOffset(origin, func(window *Window) struct{} {
		e.Prepaint(window, cx)
		return struct{}{}
	})
}

// PrepaintAsRoot performs layout on this element in availableSpace, then prepaints it at the
// given absolute origin.
func (e *AnyElement) PrepaintAsRoot(origin Point[Pixels], availableSpace SizeOf[AvailableSpace], window *Window, cx *App) {
	e.LayoutAsRoot(availableSpace, window, cx)
	window.WithAbsoluteElementOffset(origin, func(window *Window) struct{} {
		e.Prepaint(window, cx)
		return struct{}{}
	})
}

// Empty is the empty element, which renders nothing.
type Empty struct{}

// ElementID reports that Empty has no id.
func (Empty) ElementID() (ElementID, bool) {
	return ElementID{}, false
}

// SourceLocation returns nil.
func (Empty) SourceLocation() *SourceLocation {
	return nil
}

// RequestLayout requests a layout node with display none.
func (Empty) RequestLayout(id *GlobalElementID, inspectorID *InspectorElementID, window *Window, cx *App) (LayoutID, struct{}) {
	style := DefaultStyle()
	style.Display = DisplayNone
	return window.RequestLayout(style, nil, cx), struct{}{}
}

// Prepaint does nothing.
func (Empty) Prepaint(id *GlobalElementID, inspectorID *InspectorElementID, bounds Bounds[Pixels], state *struct{}, window *Window, cx *App) struct{} {
	return struct{}{}
}

// Paint does nothing.
func (Empty) Paint(id *GlobalElementID, inspectorID *InspectorElementID, bounds Bounds[Pixels], requestLayout *struct{}, prepaint *struct{}, window *Window, cx *App) {
}

// IntoAnyElement converts the element into an AnyElement.
func (e Empty) IntoAnyElement() AnyElement {
	return NewAnyElement[struct{}, struct{}](e)
}

func prepareElementID(elementID ElementID, window *Window) GlobalElementID {
	window.elementIDStack.push(elementID)
	return window.elementIDStack.globalID()
}

func prepareInspectorID(source *SourceLocation, window *Window) InspectorElementID {
	path := InspectorElementPath{
		GlobalID:       window.elementIDStack.globalID(),
		SourceLocation: source,
	}
	return window.buildInspectorElementID(path)
}
