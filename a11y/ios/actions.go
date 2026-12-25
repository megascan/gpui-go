package ios

import (
	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
)

// ScrollDirection mirrors UIAccessibilityScrollDirection.
type ScrollDirection int

const (
	// ScrollDirectionRight scrolls right.
	ScrollDirectionRight ScrollDirection = 1
	// ScrollDirectionLeft scrolls left.
	ScrollDirectionLeft ScrollDirection = 2
	// ScrollDirectionUp scrolls up.
	ScrollDirectionUp ScrollDirection = 3
	// ScrollDirectionDown scrolls down.
	ScrollDirectionDown ScrollDirection = 4
	// ScrollDirectionNext scrolls to the next page.
	ScrollDirectionNext ScrollDirection = 5
	// ScrollDirectionPrevious scrolls to the previous page.
	ScrollDirectionPrevious ScrollDirection = 6
)

func actionRequestForNode(node *consumer.Node, action a11y.Action, data a11y.ActionData) a11y.ActionRequest {
	targetNode, targetTree := node.Locate()
	return a11y.ActionRequest{
		Action:     action,
		TargetTree: targetTree,
		TargetNode: targetNode,
		Data:       data,
	}
}

// DispatchActivate dispatches a click (and focus for text inputs when focusable) action for node.
func DispatchActivate(node *consumer.Node, handler a11y.ActionHandler) bool {
	if node == nil || handler == nil || node.IsDisabled() {
		return false
	}
	dispatched := false
	if node.IsTextInput() && node.IsFocusable(filter) && !node.IsFocused() {
		handler.DoAction(actionRequestForNode(node, a11y.ActionFocus, nil))
		dispatched = true
	}
	if node.IsClickable(filter) || node.SupportsToggle() || node.SupportsExpandCollapse() || node.IsTextInput() {
		handler.DoAction(actionRequestForNode(node, a11y.ActionClick, nil))
		return true
	}
	if node.IsFocusable(filter) && !node.IsFocused() {
		handler.DoAction(actionRequestForNode(node, a11y.ActionFocus, nil))
		return true
	}
	return dispatched
}

// DispatchIncrement dispatches ActionIncrement when node supports it.
func DispatchIncrement(node *consumer.Node, handler a11y.ActionHandler) bool {
	if node == nil || handler == nil || node.IsDisabled() {
		return false
	}
	if !node.SupportsIncrement(filter) {
		return false
	}
	handler.DoAction(actionRequestForNode(node, a11y.ActionIncrement, nil))
	return true
}

// DispatchDecrement dispatches ActionDecrement when node supports it.
func DispatchDecrement(node *consumer.Node, handler a11y.ActionHandler) bool {
	if node == nil || handler == nil || node.IsDisabled() {
		return false
	}
	if !node.SupportsDecrement(filter) {
		return false
	}
	handler.DoAction(actionRequestForNode(node, a11y.ActionDecrement, nil))
	return true
}

// ScrollActionForDirection maps a UIKit scroll direction to an AccessKit scroll action.
func ScrollActionForDirection(direction ScrollDirection) (a11y.Action, bool) {
	switch direction {
	case ScrollDirectionUp, ScrollDirectionPrevious:
		return a11y.ActionScrollUp, true
	case ScrollDirectionDown, ScrollDirectionNext:
		return a11y.ActionScrollDown, true
	case ScrollDirectionLeft:
		return a11y.ActionScrollLeft, true
	case ScrollDirectionRight:
		return a11y.ActionScrollRight, true
	default:
		return 0, false
	}
}

// DispatchScroll dispatches a scroll action on node or its nearest scrollable ancestor.
func DispatchScroll(node *consumer.Node, direction ScrollDirection, handler a11y.ActionHandler) bool {
	if node == nil || handler == nil {
		return false
	}
	action, ok := ScrollActionForDirection(direction)
	if !ok {
		return false
	}
	current := *node
	for {
		if current.SupportsAction(action, filter) {
			handler.DoAction(actionRequestForNode(&current, action, a11y.ActionDataScrollUnit(a11y.ScrollUnitPage)))
			return true
		}
		parent, hasParent := current.Parent()
		if !hasParent {
			return false
		}
		current = parent
	}
}

// DispatchFocus dispatches ActionFocus when VoiceOver focuses a focusable node.
func DispatchFocus(node *consumer.Node, handler a11y.ActionHandler) bool {
	if node == nil || handler == nil || node.IsDisabled() {
		return false
	}
	if !node.IsFocusable(filter) || node.IsFocused() {
		return false
	}
	handler.DoAction(actionRequestForNode(node, a11y.ActionFocus, nil))
	return true
}
