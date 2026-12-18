//go:build ios

package ios

import (
	"github.com/megascan/gpui-go/internal/apple/objc"
	"github.com/megascan/gpui-go/internal/apple/uikit"
)

// QueuedEvents holds UIKit accessibility notifications produced by a tree update.
type QueuedEvents struct {
	context *Context
	events  []Event
}

func newQueuedEvents(context *Context, events []Event) *QueuedEvents {
	return &QueuedEvents{context: context, events: events}
}

// Raise posts all queued UIKit accessibility notifications synchronously on the iOS main thread.
func (q *QueuedEvents) Raise() {
	if q == nil || q.context == nil || q.context.released.Load() {
		return
	}
	if _, ok := objc.NewMainThreadMarker(); !ok {
		panic("UIAccessibility notifications require the main thread")
	}
	for _, event := range q.events {
		switch event.Kind {
		case EventNodeRemoved:
			if elem, ok := q.context.removePlatformNode(event.NodeID); ok {
				clearPlatformNodeState(elem)
				objc.Release(elem)
			}
		case EventLayoutChanged:
			arg := objc.Nil
			if event.HasNodeID {
				arg = q.context.getOrCreatePlatformNode(event.NodeID)
			}
			uikit.UIAccessibilityPostNotification(uikit.UIAccessibilityLayoutChangedNotification(), arg)
		case EventScreenChanged:
			arg := objc.Nil
			if event.HasNodeID {
				arg = q.context.getOrCreatePlatformNode(event.NodeID)
			}
			uikit.UIAccessibilityPostNotification(uikit.UIAccessibilityScreenChangedNotification(), arg)
		case EventAnnouncement:
			if event.Text == "" {
				continue
			}
			text := objc.NSStringFromGo(event.Text)
			uikit.UIAccessibilityPostNotification(uikit.UIAccessibilityAnnouncementNotification(), text)
			objc.Release(text)
		}
	}
}
