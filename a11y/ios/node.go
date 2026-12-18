//go:build ios

package ios

import (
	"fmt"
	"sync"
	"weak"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
	"github.com/megascan/gpui-go/internal/apple/objc"
	"github.com/megascan/gpui-go/internal/apple/uikit"
)

const platformNodeClassName = "GPUIAccessibilityElement"

type platformNodeState struct {
	context weak.Pointer[Context]
	nodeID  consumer.NodeID
}

var (
	platformNodeClassOnce sync.Once
	platformNodeClassVal  objc.Class

	platformNodeStatesMu sync.Mutex
	platformNodeStates   = map[objc.ID]platformNodeState{}
)

type actionCollector struct {
	requests []a11y.ActionRequest
}

func (c *actionCollector) DoAction(request a11y.ActionRequest) {
	c.requests = append(c.requests, request)
}

func getPlatformNodeState(this objc.ID) (platformNodeState, bool) {
	platformNodeStatesMu.Lock()
	defer platformNodeStatesMu.Unlock()
	state, ok := platformNodeStates[this]
	return state, ok
}

func clearPlatformNodeState(this objc.ID) {
	platformNodeStatesMu.Lock()
	delete(platformNodeStates, this)
	platformNodeStatesMu.Unlock()
}

func platformNodeClass() objc.Class {
	platformNodeClassOnce.Do(func() {
		mustLoadRuntime()
		methods := []objc.MethodDef{
			{Cmd: objc.Sel("dealloc"), Fn: platformNodeDealloc},
			{Cmd: objc.Sel("isAccessibilityElement"), Fn: platformNodeIsAccessibilityElement},
			{Cmd: objc.Sel("accessibilityLabel"), Fn: platformNodeAccessibilityLabel},
			{Cmd: objc.Sel("accessibilityValue"), Fn: platformNodeAccessibilityValue},
			{Cmd: objc.Sel("accessibilityHint"), Fn: platformNodeAccessibilityHint},
			{Cmd: objc.Sel("accessibilityTraits"), Fn: platformNodeAccessibilityTraits},
			{Cmd: objc.Sel("accessibilityFrameInContainerSpace"), Fn: platformNodeAccessibilityFrameInContainerSpace},
			{Cmd: objc.Sel("accessibilityFrame"), Fn: platformNodeAccessibilityFrame},
			{Cmd: objc.Sel("accessibilityActivate"), Fn: platformNodeAccessibilityActivate},
			{Cmd: objc.Sel("accessibilityIncrement"), Fn: platformNodeAccessibilityIncrement},
			{Cmd: objc.Sel("accessibilityDecrement"), Fn: platformNodeAccessibilityDecrement},
			{Cmd: objc.Sel("accessibilityScroll:"), Fn: platformNodeAccessibilityScroll},
			{Cmd: objc.Sel("accessibilityElementDidBecomeFocused"), Fn: platformNodeDidBecomeFocused},
			{Cmd: objc.Sel("accessibilityElementDidLoseFocus"), Fn: platformNodeDidLoseFocus},
		}
		class, err := objc.RegisterClass(platformNodeClassName, objc.GetClass("UIAccessibilityElement"), []string{"NSObject"}, nil, methods)
		if err != nil {
			panic(fmt.Sprintf("failed to register %s: %v", platformNodeClassName, err))
		}
		platformNodeClassVal = class
	})
	return platformNodeClassVal
}

func newPlatformNode(container objc.ID, context weak.Pointer[Context], nodeID consumer.NodeID) objc.ID {
	this := objc.Send[objc.ID](objc.Alloc(platformNodeClass()), objc.Sel("initWithAccessibilityContainer:"), container)
	platformNodeStatesMu.Lock()
	platformNodeStates[this] = platformNodeState{context: context, nodeID: nodeID}
	platformNodeStatesMu.Unlock()
	return this
}

func withResolvedNode[R any](this objc.ID, fn func(ctx *Context, node *consumer.Node) R) (R, bool) {
	state, ok := getPlatformNodeState(this)
	if !ok {
		var zero R
		return zero, false
	}
	ctx, ok := upgradeContext(state.context)
	if !ok {
		var zero R
		return zero, false
	}
	tree, unlock := ctx.readTree()
	defer unlock()
	node, ok := tree.State().NodeByID(state.nodeID)
	if !ok {
		var zero R
		return zero, false
	}
	return fn(ctx, &node), true
}

func dispatchNodeAction(this objc.ID, collect func(node *consumer.Node, collector a11y.ActionHandler) bool) bool {
	state, ok := getPlatformNodeState(this)
	if !ok {
		return false
	}
	ctx, ok := upgradeContext(state.context)
	if !ok {
		return false
	}
	var collector actionCollector
	tree, unlock := ctx.readTree()
	handled := false
	if node, exists := tree.State().NodeByID(state.nodeID); exists {
		handled = collect(&node, &collector)
	}
	unlock()
	for _, req := range collector.requests {
		ctx.doAction(req)
	}
	return handled
}

func platformNodeDealloc(this objc.ID, _ objc.SEL) {
	clearPlatformNodeState(this)
	objc.SendSuper[objc.ID](this, objc.Sel("dealloc"))
}

func platformNodeIsAccessibilityElement(this objc.ID, _ objc.SEL) bool {
	val, ok := withResolvedNode(this, func(_ *Context, node *consumer.Node) bool {
		return IsAccessibilityElement(node)
	})
	return ok && val
}

func platformNodeAccessibilityLabel(this objc.ID, _ objc.SEL) objc.ID {
	val, ok := withResolvedNode(this, func(_ *Context, node *consumer.Node) string {
		return LabelForNode(node)
	})
	if !ok {
		return objc.Nil
	}
	return nsStringAutoreleased(val)
}

func platformNodeAccessibilityValue(this objc.ID, _ objc.SEL) objc.ID {
	val, ok := withResolvedNode(this, func(_ *Context, node *consumer.Node) string {
		return ValueForNode(node)
	})
	if !ok {
		return objc.Nil
	}
	return nsStringAutoreleased(val)
}

func platformNodeAccessibilityHint(this objc.ID, _ objc.SEL) objc.ID {
	val, ok := withResolvedNode(this, func(_ *Context, node *consumer.Node) string {
		return HintForNode(node)
	})
	if !ok {
		return objc.Nil
	}
	return nsStringAutoreleased(val)
}

func platformNodeAccessibilityTraits(this objc.ID, _ objc.SEL) uint64 {
	val, ok := withResolvedNode(this, func(_ *Context, node *consumer.Node) uikit.UIAccessibilityTraits {
		return toUIKitTraits(TraitsForNode(node))
	})
	if !ok {
		return uint64(uikit.UIAccessibilityTraitNone())
	}
	return uint64(val)
}

func platformNodeAccessibilityFrameInContainerSpace(this objc.ID, _ objc.SEL) objc.CGRect {
	rect, ok := withResolvedNode(this, func(ctx *Context, node *consumer.Node) objc.CGRect {
		r, hasBounds := NodeFrameInContainerSpace(node, ctx.getScaleFactor())
		if !hasBounds {
			return objc.CGRect{}
		}
		return objc.MakeCGRect(r.X, r.Y, r.Width, r.Height)
	})
	if !ok {
		return objc.CGRect{}
	}
	return rect
}

func platformNodeAccessibilityFrame(this objc.ID, _ objc.SEL) objc.CGRect {
	state, ok := getPlatformNodeState(this)
	if !ok {
		return objc.CGRect{}
	}
	ctx, ok := upgradeContext(state.context)
	if !ok {
		return objc.CGRect{}
	}
	view := ctx.view.load()
	if view == objc.Nil {
		return objc.CGRect{}
	}
	defer objc.Release(view)
	containerRect := platformNodeAccessibilityFrameInContainerSpace(this, objc.Sel("accessibilityFrameInContainerSpace"))
	return uikit.UIAccessibilityConvertFrameToScreenCoordinates(containerRect, view)
}

func platformNodeAccessibilityActivate(this objc.ID, _ objc.SEL) bool {
	return dispatchNodeAction(this, DispatchActivate)
}

func platformNodeAccessibilityIncrement(this objc.ID, _ objc.SEL) {
	dispatchNodeAction(this, DispatchIncrement)
}

func platformNodeAccessibilityDecrement(this objc.ID, _ objc.SEL) {
	dispatchNodeAction(this, DispatchDecrement)
}

func platformNodeAccessibilityScroll(this objc.ID, _ objc.SEL, direction objc.NSInteger) bool {
	return dispatchNodeAction(this, func(node *consumer.Node, collector a11y.ActionHandler) bool {
		return DispatchScroll(node, ScrollDirection(direction), collector)
	})
}

func platformNodeDidBecomeFocused(this objc.ID, _ objc.SEL) {
	dispatchNodeAction(this, DispatchFocus)
}

func platformNodeDidLoseFocus(_ objc.ID, _ objc.SEL) {}
