package ios

import (
	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
)

// EventKind identifies a queued UIKit accessibility event produced by a tree diff.
type EventKind uint8

const (
	// EventNodeRemoved evicts a removed node's cached proxy element.
	EventNodeRemoved EventKind = iota
	// EventLayoutChanged posts UIAccessibilityLayoutChangedNotification.
	EventLayoutChanged
	// EventScreenChanged posts UIAccessibilityScreenChangedNotification.
	EventScreenChanged
	// EventAnnouncement posts UIAccessibilityAnnouncementNotification.
	EventAnnouncement
)

// Event is a single pending accessibility notification or proxy lifecycle event.
type Event struct {
	Kind      EventKind
	NodeID    consumer.NodeID
	HasNodeID bool
	Text      string
	Assertive bool
}

// EventCollector implements consumer.TreeChangeHandler and collects UIKit notifications.
type EventCollector struct {
	removedNodes    []consumer.NodeID
	removedSet      map[consumer.NodeID]struct{}
	announcements   []Event
	layoutChanged   bool
	screenChanged   bool
	screenTarget    consumer.NodeID
	hasScreenTarget bool
	focusTarget     consumer.NodeID
	hasFocusTarget  bool
}

// NewEventCollector creates an empty EventCollector.
func NewEventCollector() *EventCollector {
	return &EventCollector{
		removedSet: make(map[consumer.NodeID]struct{}),
	}
}

func (c *EventCollector) addRemoved(id consumer.NodeID) {
	if _, seen := c.removedSet[id]; seen {
		return
	}
	c.removedSet[id] = struct{}{}
	c.removedNodes = append(c.removedNodes, id)
}

func (c *EventCollector) removeSubtree(node *consumer.Node) {
	queue := []consumer.Node{*node}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for child := range current.FilteredChildren(filter).All() {
			queue = append(queue, child)
		}
		c.addRemoved(current.ID())
	}
}

func liveRegionText(node *consumer.Node) (string, bool) {
	if value, ok := node.Value(); ok && value != "" {
		return value, true
	}
	if label, ok := node.Label(); ok && label != "" {
		return label, true
	}
	return "", false
}

func (c *EventCollector) enqueueAnnouncement(node *consumer.Node, text string) {
	c.announcements = append(c.announcements, Event{
		Kind:      EventAnnouncement,
		NodeID:    node.ID(),
		HasNodeID: true,
		Text:      text,
		Assertive: node.Live() == a11y.LiveAssertive,
	})
}

// NodeAdded handles a node newly inserted into the accessibility tree.
func (c *EventCollector) NodeAdded(node *consumer.Node) {
	if filter(node) != consumer.FilterResultInclude {
		return
	}
	c.layoutChanged = true
	if node.IsDialog() || node.IsModal() {
		c.screenChanged = true
		c.screenTarget = node.ID()
		c.hasScreenTarget = true
	}
	if node.Live() != a11y.LiveOff {
		if text, ok := liveRegionText(node); ok {
			c.enqueueAnnouncement(node, text)
		}
	}
}

// NodeUpdated handles a node whose properties or visibility changed.
func (c *EventCollector) NodeUpdated(oldNode, newNode *consumer.Node) {
	oldFilter := filter(oldNode)
	newFilter := filter(newNode)
	if newFilter != consumer.FilterResultInclude {
		if oldFilter == consumer.FilterResultInclude {
			c.layoutChanged = true
			if newFilter == consumer.FilterResultExcludeSubtree {
				c.removeSubtree(oldNode)
			} else {
				c.addRemoved(newNode.ID())
			}
		}
		return
	}
	if oldFilter != consumer.FilterResultInclude {
		c.layoutChanged = true
	}
	if oldBounds, okOld := oldNode.BoundingBox(); okOld {
		if newBounds, okNew := newNode.BoundingBox(); !okNew || oldBounds != newBounds {
			c.layoutChanged = true
		}
	} else if _, okNew := newNode.BoundingBox(); okNew {
		c.layoutChanged = true
	}
	if LabelForNode(oldNode) != LabelForNode(newNode) ||
		ValueForNode(oldNode) != ValueForNode(newNode) ||
		TraitsForNode(oldNode) != TraitsForNode(newNode) ||
		HintForNode(oldNode) != HintForNode(newNode) {
		c.layoutChanged = true
	}
	if newNode.Live() != a11y.LiveOff {
		newText, hasNew := liveRegionText(newNode)
		oldText, hasOld := liveRegionText(oldNode)
		if hasNew && (newText != oldText || hasNew != hasOld || newNode.Live() != oldNode.Live() || oldFilter != consumer.FilterResultInclude) {
			c.enqueueAnnouncement(newNode, newText)
		}
	}
}

// FocusMoved handles focus moving to a new node.
func (c *EventCollector) FocusMoved(_, newNode *consumer.Node) {
	if newNode == nil {
		return
	}
	if filter(newNode) != consumer.FilterResultInclude {
		return
	}
	c.layoutChanged = true
	c.focusTarget = newNode.ID()
	c.hasFocusTarget = true
}

// NodeRemoved handles a node removed from the accessibility tree.
func (c *EventCollector) NodeRemoved(node *consumer.Node) {
	c.addRemoved(node.ID())
	c.layoutChanged = true
}

// IntoEvents returns the coalesced events ready to be raised on the iOS main thread.
func (c *EventCollector) IntoEvents() []Event {
	var events []Event
	for _, id := range c.removedNodes {
		events = append(events, Event{
			Kind:      EventNodeRemoved,
			NodeID:    id,
			HasNodeID: true,
		})
	}
	if c.screenChanged {
		target := c.screenTarget
		hasTarget := c.hasScreenTarget
		if c.hasFocusTarget {
			target = c.focusTarget
			hasTarget = true
		}
		events = append(events, Event{
			Kind:      EventScreenChanged,
			NodeID:    target,
			HasNodeID: hasTarget,
		})
	} else if c.layoutChanged {
		events = append(events, Event{
			Kind:      EventLayoutChanged,
			NodeID:    c.focusTarget,
			HasNodeID: c.hasFocusTarget,
		})
	}
	events = append(events, c.announcements...)
	return events
}
