//go:build linux

package dbus

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	godbus "github.com/godbus/dbus/v5"

	gpui "github.com/megascan/gpui-go"
)

const defaultAction = "default"

const (
	notificationsService   = "org.freedesktop.Notifications"
	notificationsPath      = godbus.ObjectPath("/org/freedesktop/Notifications")
	notificationsInterface = "org.freedesktop.Notifications"
)

// SystemNotificationState shows XDG notifications and forwards their activations.
type SystemNotificationState struct {
	conn            *godbus.Conn
	ctx             context.Context
	cancel          context.CancelFunc
	mu              sync.Mutex
	closed          bool
	wg              sync.WaitGroup
	responses       chan gpui.SystemNotificationResponse
	callback        *func(gpui.SystemNotificationResponse)
	startedResponse sync.Once
}

// NewSystemNotificationState returns notification state that talks over conn.
func NewSystemNotificationState(conn *godbus.Conn) *SystemNotificationState {
	ctx, cancel := context.WithCancel(context.Background())
	return &SystemNotificationState{
		conn:      conn,
		ctx:       ctx,
		cancel:    cancel,
		responses: make(chan gpui.SystemNotificationResponse, 16),
		callback:  new(func(gpui.SystemNotificationResponse)),
	}
}

// Close cancels active notification waiters and the response dispatcher, waiting for them to exit.
// It is idempotent.
func (s *SystemNotificationState) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		s.cancel()
	}
	s.mu.Unlock()
	s.wg.Wait()
}

// Show sends notification to the notification server and waits for its action on a goroutine.
func (s *SystemNotificationState) Show(appName gpui.Option[string], notification gpui.SystemNotification) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.wg.Add(1)
	s.mu.Unlock()

	name, ok := appName.Get()
	if !ok {
		name = executableName()
	}
	actions := []string{defaultAction, defaultAction}
	actionIDs := make(map[string]gpui.SharedString, len(notification.Actions))
	for index, action := range notification.Actions {
		transportID := fmt.Sprintf("gpui-action-%d", index)
		actions = append(actions, transportID, string(action.Label))
		actionIDs[transportID] = action.ID
	}
	tag := notification.Tag
	go func() {
		defer s.wg.Done()
		s.showAndWait(name, string(notification.Title), string(notification.Body), actions, func(action string) {
			if action == "__closed" {
				return
			}
			actionID, ok := responseActionID(action, actionIDs)
			if !ok {
				slog.Warn(fmt.Sprintf("system notification returned unknown action %q", action))
				return
			}
			select {
			case s.responses <- gpui.SystemNotificationResponse{Tag: tag, ActionID: actionID}:
			case <-s.ctx.Done():
			}
		})
	}()
}

func (s *SystemNotificationState) showAndWait(appName, summary, body string, actions []string, onAction func(string)) {
	signals := make(chan *godbus.Signal, 16)
	s.conn.Signal(signals)
	defer s.conn.RemoveSignal(signals)
	match := []godbus.MatchOption{
		godbus.WithMatchObjectPath(notificationsPath),
		godbus.WithMatchInterface(notificationsInterface),
	}
	if err := s.conn.AddMatchSignalContext(s.ctx, match...); err != nil {
		slog.Warn("failed to show system notification: " + err.Error())
		return
	}
	defer func() { _ = s.conn.RemoveMatchSignal(match...) }()
	var id uint32
	err := s.conn.Object(notificationsService, notificationsPath).CallWithContext(s.ctx, notificationsInterface+".Notify", 0,
		appName, uint32(0), "", summary, body, actions, map[string]godbus.Variant{}, int32(-1)).Store(&id)
	if err != nil {
		slog.Warn("failed to show system notification: " + err.Error())
		return
	}
	owner, err := NameOwner(s.conn, notificationsService)
	if err != nil {
		slog.Warn("failed to resolve the notification server: " + err.Error())
		return
	}
	for {
		select {
		case <-s.ctx.Done():
			return
		case sig, ok := <-signals:
			if !ok {
				return
			}
			if sig.Sender != owner || sig.Path != notificationsPath || len(sig.Body) < 2 {
				continue
			}
			if sigID, ok := sig.Body[0].(uint32); !ok || sigID != id {
				continue
			}
			switch sig.Name {
			case notificationsInterface + ".ActionInvoked":
				if action, ok := sig.Body[1].(string); ok {
					onAction(action)
					return
				}
			case notificationsInterface + ".NotificationClosed":
				onAction("__closed")
				return
			}
		}
	}
}

// Dismiss is a no-op: the XDG protocol closes only by the server-assigned id of a live handle.
func (s *SystemNotificationState) Dismiss(tag string) {}

// OnResponse registers callback; responses are handed to dispatch, which must
// run the given function on the main thread.
func (s *SystemNotificationState) OnResponse(dispatch func(func()), callback func(gpui.SystemNotificationResponse)) {
	*s.callback = callback
	s.startedResponse.Do(func() {
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			return
		}
		s.wg.Add(1)
		s.mu.Unlock()
		slot := s.callback
		go func() {
			defer s.wg.Done()
			for {
				if s.ctx.Err() != nil {
					return
				}
				select {
				case <-s.ctx.Done():
					return
				case response := <-s.responses:
					dispatch(func() {
						taken := *slot
						*slot = nil
						if taken != nil {
							taken(response)
							if *slot == nil {
								*slot = taken
							}
						}
					})
				}
			}
		}()
	})
}

func responseActionID(transportID string, actionIDs map[string]gpui.SharedString) (gpui.Option[gpui.SharedString], bool) {
	if transportID == defaultAction {
		return gpui.None[gpui.SharedString](), true
	}
	id, ok := actionIDs[transportID]
	if !ok {
		return gpui.None[gpui.SharedString](), false
	}
	return gpui.Some(id), true
}

func executableName() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Base(exe)
}
