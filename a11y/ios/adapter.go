//go:build ios

package ios

import (
	"fmt"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
	"github.com/megascan/gpui-go/gpuiutil"
	"github.com/megascan/gpui-go/internal/apple/objc"
	"github.com/megascan/gpui-go/internal/apple/uikit"
)

const placeholderRootID a11y.NodeID = 0

type stateKind uint8

const (
	stateInactive stateKind = iota
	statePlaceholder
	stateActive
)

type state struct {
	kind                stateKind
	view                *weakID
	scaleFactor         float64
	isViewFocused       bool
	activationHandler   a11y.ActivationHandler
	actionHandler       actionHandlerNoMut
	deactivationHandler a11y.DeactivationHandler
	placeholderContext  *Context
	context             *Context
}

type placeholderActionHandler struct{}

func (placeholderActionHandler) DoAction(a11y.ActionRequest) {}

// Adapter exposes an a11y/consumer tree to UIKit's UIAccessibility system for one UIView.
type Adapter struct {
	state    state
	released bool
}

// String formats a for diagnostics.
func (a *Adapter) String() string {
	switch a.state.kind {
	case stateInactive:
		return fmt.Sprintf("Adapter { state: Inactive { view: %p, is_view_focused: %v } }", a.state.view, a.state.isViewFocused)
	case statePlaceholder:
		return fmt.Sprintf("Adapter { state: Placeholder { placeholder_context: %v, is_view_focused: %v } }", a.state.placeholderContext, a.state.isViewFocused)
	}
	return fmt.Sprintf("Adapter { state: Active { context: %v } }", a.state.context)
}

// NewAdapter creates an iOS accessibility adapter for view. It must be called on the main thread.
func NewAdapter(
	view objc.ID,
	scaleFactor float64,
	isViewFocused bool,
	activationHandler a11y.ActivationHandler,
	actionHandler a11y.ActionHandler,
	deactivationHandler a11y.DeactivationHandler,
) *Adapter {
	if view == objc.Nil {
		panic("a11y/ios: view must not be nil")
	}
	if _, ok := objc.NewMainThreadMarker(); !ok {
		panic("a11y/ios: UIAccessibility requires the main thread")
	}
	return &Adapter{state: state{
		kind:                stateInactive,
		view:                newWeakID(view),
		scaleFactor:         EffectiveScaleFactor(scaleFactor),
		isViewFocused:       isViewFocused,
		activationHandler:   activationHandler,
		actionHandler:       newActionHandlerWrapper(actionHandler),
		deactivationHandler: deactivationHandler,
	}}
}

// IsActive reports whether the adapter has initialized a tree or placeholder state.
func (a *Adapter) IsActive() bool {
	return a.state.kind != stateInactive
}

// Activate transitions the adapter from inactive to active (or placeholder) by requesting the
// initial tree. When events are returned, the caller must call Raise on them.
func (a *Adapter) Activate() (*QueuedEvents, bool) {
	if a.released || a.state.kind != stateInactive {
		return nil, false
	}
	if a.state.activationHandler != nil {
		if initialState, ok := a.state.activationHandler.RequestInitialTree(); ok {
			tree := consumer.NewTree(initialState, a.state.isViewFocused)
			context := newContext(a.state.view, tree, a.state.scaleFactor, a.state.actionHandler)
			var events []Event
			if node, focused := context.tree.State().Focus(); focused && filter(&node) == consumer.FilterResultInclude {
				events = append(events, Event{Kind: EventScreenChanged, NodeID: node.ID(), HasNodeID: true})
			} else {
				events = append(events, Event{Kind: EventScreenChanged})
			}
			a.state.kind = stateActive
			a.state.context = context
			return newQueuedEvents(context, events), true
		}
	}
	placeholderUpdate := a11y.TreeUpdate{
		Nodes:  []a11y.NodeEntry{{ID: placeholderRootID, Node: a11y.NewNode(a11y.RoleWindow)}},
		Tree:   gpuiutil.Some(a11y.NewTree(placeholderRootID)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  placeholderRootID,
	}
	placeholderTree := consumer.NewTree(placeholderUpdate, false)
	placeholderContext := newContext(a.state.view, placeholderTree, a.state.scaleFactor, newActionHandlerWrapper(placeholderActionHandler{}))
	a.state.kind = statePlaceholder
	a.state.placeholderContext = placeholderContext
	return nil, false
}

// Deactivate releases any active tree and proxy elements, transitions back to inactive, and
// invokes the deactivation handler.
func (a *Adapter) Deactivate() {
	if a.released || a.state.kind == stateInactive {
		return
	}
	switch a.state.kind {
	case statePlaceholder:
		if a.state.placeholderContext != nil {
			a.state.placeholderContext.Release()
			a.state.placeholderContext = nil
		}
	case stateActive:
		if a.state.context != nil {
			a.state.context.Release()
			a.state.context = nil
		}
	}
	a.state.kind = stateInactive
	if a.state.deactivationHandler != nil {
		a.state.deactivationHandler.DeactivateAccessibility()
	}
}

// SyncAssistiveTechnologyStatus activates or deactivates the adapter to match whether VoiceOver
// or Switch Control is running.
func (a *Adapter) SyncAssistiveTechnologyStatus(active bool) (*QueuedEvents, bool) {
	if active {
		if !a.IsActive() {
			return a.Activate()
		}
		return nil, false
	}
	if a.IsActive() {
		a.Deactivate()
	}
	return nil, false
}

// UpdateIfActive applies updateFactory when the adapter is active or in placeholder state.
// When events are returned, the caller must call Raise on them.
func (a *Adapter) UpdateIfActive(updateFactory func() a11y.TreeUpdate) (*QueuedEvents, bool) {
	if a.released {
		return nil, false
	}
	switch a.state.kind {
	case stateInactive:
		return nil, false
	case statePlaceholder:
		placeholderContext := a.state.placeholderContext
		tree := consumer.NewTree(updateFactory(), a.state.isViewFocused)
		context := newContext(placeholderContext.view, tree, a.state.scaleFactor, a.state.actionHandler)
		var events []Event
		if node, focused := context.tree.State().Focus(); focused && filter(&node) == consumer.FilterResultInclude {
			events = append(events, Event{Kind: EventLayoutChanged, NodeID: node.ID(), HasNodeID: true})
		} else {
			events = append(events, Event{Kind: EventLayoutChanged})
		}
		a.state.kind = stateActive
		a.state.context = context
		a.state.placeholderContext = nil
		placeholderContext.Release()
		return newQueuedEvents(context, events), true
	}
	context := a.state.context
	collector := NewEventCollector()
	tree, unlock := context.writeTree()
	tree.UpdateAndProcessChanges(updateFactory(), collector)
	unlock()
	context.refreshFrames()
	events := collector.IntoEvents()
	if len(events) == 0 {
		return nil, false
	}
	return newQueuedEvents(context, events), true
}

// UpdateViewFocusState updates the tree's host focus state and returns any resulting events.
func (a *Adapter) UpdateViewFocusState(isFocused bool) (*QueuedEvents, bool) {
	if a.released {
		return nil, false
	}
	a.state.isViewFocused = isFocused
	if a.state.kind != stateActive {
		return nil, false
	}
	context := a.state.context
	collector := NewEventCollector()
	tree, unlock := context.writeTree()
	tree.UpdateHostFocusStateAndProcessChanges(isFocused, collector)
	unlock()
	events := collector.IntoEvents()
	if len(events) == 0 {
		return nil, false
	}
	return newQueuedEvents(context, events), true
}

// UpdateWindowBounds updates the scale factor, refreshes cached proxy element frames, and returns
// a layout-changed notification when active.
func (a *Adapter) UpdateWindowBounds(scaleFactor float64) (*QueuedEvents, bool) {
	if a.released {
		return nil, false
	}
	a.state.scaleFactor = EffectiveScaleFactor(scaleFactor)
	if a.state.kind != stateActive || a.state.context == nil {
		return nil, false
	}
	context := a.state.context
	context.setScaleFactor(a.state.scaleFactor)
	context.refreshFrames()
	return newQueuedEvents(context, []Event{{Kind: EventLayoutChanged}}), true
}

func (a *Adapter) activeContext() *Context {
	if a.released {
		return nil
	}
	if a.state.kind == stateInactive {
		if uikit.UIAccessibilityIsVoiceOverRunning() || uikit.UIAccessibilityIsSwitchControlRunning() {
			a.Activate()
		}
	}
	switch a.state.kind {
	case stateActive:
		return a.state.context
	case statePlaceholder:
		return a.state.placeholderContext
	default:
		return nil
	}
}

func (a *Adapter) collectElements() []objc.ID {
	context := a.activeContext()
	if context == nil {
		return nil
	}
	tree, unlock := context.readTree()
	ids := CollectAccessibilityElements(tree.State())
	unlock()
	if len(ids) == 0 {
		return nil
	}
	elements := make([]objc.ID, 0, len(ids))
	for _, id := range ids {
		if elem := context.getOrCreatePlatformNode(id); elem != objc.Nil {
			elements = append(elements, elem)
		}
	}
	return elements
}

// AccessibilityElements returns an autoreleased NSArray of proxy elements for UIAccessibilityContainer.
func (a *Adapter) AccessibilityElements() objc.ID {
	elements := a.collectElements()
	if len(elements) == 0 {
		return objc.Nil
	}
	return nsArrayAutoreleased(elements)
}

// AccessibilityElementCount returns the number of exposed proxy elements.
func (a *Adapter) AccessibilityElementCount() objc.NSInteger {
	return objc.NSInteger(len(a.collectElements()))
}

// AccessibilityElementAtIndex returns the autoreleased proxy element at index, or nil.
func (a *Adapter) AccessibilityElementAtIndex(index objc.NSInteger) objc.ID {
	if index < 0 {
		return objc.Nil
	}
	elements := a.collectElements()
	if int(index) >= len(elements) {
		return objc.Nil
	}
	return autoreleaseReturn(elements[index])
}

// IndexOfAccessibilityElement returns the index of element, or objc.NSNotFound.
func (a *Adapter) IndexOfAccessibilityElement(element objc.ID) objc.NSInteger {
	if element == objc.Nil {
		return objc.NSNotFound
	}
	elements := a.collectElements()
	for i, candidate := range elements {
		if candidate == element {
			return objc.NSInteger(i)
		}
	}
	return objc.NSNotFound
}

// Release releases all contexts and proxy elements owned by the adapter. It is idempotent.
func (a *Adapter) Release() {
	if a.released {
		return
	}
	a.released = true
	switch a.state.kind {
	case statePlaceholder:
		if a.state.placeholderContext != nil {
			a.state.placeholderContext.Release()
			a.state.placeholderContext = nil
		}
	case stateActive:
		if a.state.context != nil {
			a.state.context.Release()
			a.state.context = nil
		}
	}
	a.state.kind = stateInactive
	if a.state.view != nil {
		a.state.view.destroy()
	}
}
