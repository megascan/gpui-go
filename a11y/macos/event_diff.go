package macos

import (
	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
)

const (
	announcementPriorityLow    = 10
	announcementPriorityMedium = 50
	announcementPriorityHigh   = 90
)

type diffEventKind uint8

const (
	diffEventGeneric diffEventKind = iota
	diffEventNodeDestroyed
	diffEventAnnouncement
)

type diffEvent struct {
	kind         diffEventKind
	nodeID       consumer.NodeID
	notification string
	text         string
	priority     int
}

func liveRegionAnnouncementDiff(node *consumer.Node) (diffEvent, bool) {
	text, ok := node.LiveRegionText()
	if !ok || text == "" {
		return diffEvent{}, false
	}
	priority := announcementPriorityMedium
	if node.Live() == a11y.LiveAssertive {
		priority = announcementPriorityHigh
	}
	return diffEvent{
		kind:     diffEventAnnouncement,
		text:     text,
		priority: priority,
	}, true
}

func focusDiffEvent(nodeID consumer.NodeID) diffEvent {
	return diffEvent{
		kind:         diffEventGeneric,
		nodeID:       nodeID,
		notification: "NSAccessibilityFocusedUIElementChangedNotification",
	}
}

type eventDiffGenerator struct {
	events              []diffEvent
	textChanged         map[consumer.NodeID]struct{}
	selectedRowsChanged map[consumer.NodeID]struct{}
}

func newEventDiffGenerator() *eventDiffGenerator {
	return &eventDiffGenerator{
		textChanged:         map[consumer.NodeID]struct{}{},
		selectedRowsChanged: map[consumer.NodeID]struct{}{},
	}
}

func (g *eventDiffGenerator) removeSubtree(node *consumer.Node) {
	toRemove := []consumer.Node{*node}
	for len(toRemove) > 0 {
		node := toRemove[0]
		toRemove = toRemove[1:]
		for child := range node.FilteredChildren(filter).All() {
			toRemove = append(toRemove, child)
		}
		g.events = append(g.events, diffEvent{kind: diffEventNodeDestroyed, nodeID: node.ID()})
	}
}

func (g *eventDiffGenerator) insertTextChangeIfNeededParent(node consumer.Node) {
	if !node.SupportsTextRanges() {
		return
	}
	id := node.ID()
	if _, ok := g.textChanged[id]; ok {
		return
	}
	g.events = append([]diffEvent{{kind: diffEventGeneric, nodeID: id, notification: "NSAccessibilityValueChangedNotification"}}, g.events...)
	g.textChanged[id] = struct{}{}
}

func (g *eventDiffGenerator) insertTextChangeIfNeeded(node *consumer.Node) {
	if node.Role() != a11y.RoleTextRun {
		return
	}
	if parent, ok := node.FilteredParent(filter); ok {
		g.insertTextChangeIfNeededParent(parent)
	}
}

func (g *eventDiffGenerator) enqueueSelectedRowsChangeIfNeededParent(node consumer.Node) {
	id := node.ID()
	if _, ok := g.selectedRowsChanged[id]; ok {
		return
	}
	g.events = append(g.events, diffEvent{kind: diffEventGeneric, nodeID: id, notification: "NSAccessibilitySelectedRowsChangedNotification"})
	g.selectedRowsChanged[id] = struct{}{}
}

func (g *eventDiffGenerator) enqueueSelectedRowsChangeIfNeeded(node *consumer.Node) {
	if !(nodeWrapper{node}).isItemLike() {
		return
	}
	if container, ok := node.SelectionContainer(filter); ok {
		g.enqueueSelectedRowsChangeIfNeededParent(container)
	}
}

func (g *eventDiffGenerator) NodeAdded(node *consumer.Node) {
	g.insertTextChangeIfNeeded(node)
	if filter(node) != consumer.FilterResultInclude {
		return
	}
	if selected, ok := node.IsSelected(); ok && selected {
		g.enqueueSelectedRowsChangeIfNeeded(node)
	}
	if node.Live() != a11y.LiveOff {
		if event, ok := liveRegionAnnouncementDiff(node); ok {
			g.events = append(g.events, event)
		}
	}
}

func selectedOpt(node *consumer.Node) (bool, bool) {
	return node.IsSelected()
}

func (g *eventDiffGenerator) NodeUpdated(oldNode, newNode *consumer.Node) {
	oldRaw, oldRawOK := oldNode.RawValue()
	newRaw, newRawOK := newNode.RawValue()
	if oldRaw != newRaw || oldRawOK != newRawOK {
		g.insertTextChangeIfNeeded(newNode)
	}
	oldFilterResult := filter(oldNode)
	newFilterResult := filter(newNode)
	if newFilterResult != consumer.FilterResultInclude {
		if oldSelected, ok := oldNode.IsSelected(); oldFilterResult == consumer.FilterResultInclude && ok && oldSelected {
			g.enqueueSelectedRowsChangeIfNeeded(oldNode)
		}
		if newFilterResult == consumer.FilterResultExcludeSubtree {
			g.removeSubtree(oldNode)
		} else {
			g.events = append(g.events, diffEvent{kind: diffEventNodeDestroyed, nodeID: newNode.ID()})
		}
		return
	}
	nodeID := newNode.ID()
	oldWrapper := nodeWrapper{oldNode}
	newWrapper := nodeWrapper{newNode}
	oldTitle, oldTitleOK := oldWrapper.title()
	newTitle, newTitleOK := newWrapper.title()
	if oldTitle != newTitle || oldTitleOK != newTitleOK {
		g.events = append(g.events, diffEvent{kind: diffEventGeneric, nodeID: nodeID, notification: "NSAccessibilityTitleChangedNotification"})
	}
	newValue := newWrapper.value()
	valueChanged := oldWrapper.value() != newValue
	if valueChanged {
		event := diffEvent{kind: diffEventGeneric, nodeID: nodeID, notification: "NSAccessibilityValueChangedNotification"}
		_, hasToggle := newNode.Toggled()
		if !newNode.IsFocused() && (newValue.kind == valueBool || hasToggle) {
			g.events = append([]diffEvent{event}, g.events...)
		} else {
			g.events = append(g.events, event)
		}
	}
	oldExpanded, oldExpandedOK := oldNode.Data().IsExpanded()
	newExpanded, newExpandedOK := newNode.Data().IsExpanded()
	if newExpandedOK && (!oldExpandedOK || oldExpanded != newExpanded) {
		if newNode.Role() == a11y.RoleTreeItem {
			notification := "NSAccessibilityRowCollapsedNotification"
			if newExpanded {
				notification = "NSAccessibilityRowExpandedNotification"
			}
			g.events = append(g.events, diffEvent{kind: diffEventGeneric, nodeID: nodeID, notification: notification})
		} else if !valueChanged {
			g.events = append(g.events, diffEvent{kind: diffEventGeneric, nodeID: nodeID, notification: "NSAccessibilityValueChangedNotification"})
		}
	}
	if oldWrapper.supportsTextRanges() && newWrapper.supportsTextRanges() {
		oldSel, oldSelOK := oldWrapper.rawTextSelection()
		newSel, newSelOK := newWrapper.rawTextSelection()
		if oldSel != newSel || oldSelOK != newSelOK {
			g.events = append(g.events, diffEvent{kind: diffEventGeneric, nodeID: nodeID, notification: "NSAccessibilitySelectedTextChangedNotification"})
		}
	}
	newLiveText, newLiveTextOK := newNode.LiveRegionText()
	oldLiveText, oldLiveTextOK := oldNode.LiveRegionText()
	if newLiveTextOK && newNode.Live() != a11y.LiveOff &&
		(newLiveText != oldLiveText || newLiveTextOK != oldLiveTextOK ||
			newNode.Live() != oldNode.Live() ||
			oldFilterResult != consumer.FilterResultInclude) {
		if event, ok := liveRegionAnnouncementDiff(newNode); ok {
			g.events = append(g.events, event)
		}
	}
	newSelected, newSelectedOK := selectedOpt(newNode)
	oldSelected, oldSelectedOK := selectedOpt(oldNode)
	if newSelected != oldSelected || newSelectedOK != oldSelectedOK ||
		(oldFilterResult != consumer.FilterResultInclude && newSelectedOK && newSelected) {
		g.enqueueSelectedRowsChangeIfNeeded(newNode)
	}
}

func (g *eventDiffGenerator) FocusMoved(_, newNode *consumer.Node) {
	if newNode != nil {
		if filter(newNode) != consumer.FilterResultInclude {
			return
		}
		g.events = append(g.events, focusDiffEvent(newNode.ID()))
	}
}

func (g *eventDiffGenerator) NodeRemoved(node *consumer.Node) {
	g.insertTextChangeIfNeeded(node)
	if selected, ok := node.IsSelected(); ok && selected {
		g.enqueueSelectedRowsChangeIfNeeded(node)
	}
	g.events = append(g.events, diffEvent{kind: diffEventNodeDestroyed, nodeID: node.ID()})
}
