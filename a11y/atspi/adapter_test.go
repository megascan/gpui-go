package atspi

import (
	"sync"
	"testing"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
	"github.com/megascan/gpui-go/gpuiutil"
)

type cacheOp struct {
	removed bool
	id      consumer.NodeID
}

type capturingCallback struct {
	mu  *sync.Mutex
	ops *[]cacheOp
}

func (capturingCallback) RegisterInterfaces(*Adapter, consumer.NodeID, InterfaceSet)   {}
func (capturingCallback) UnregisterInterfaces(*Adapter, consumer.NodeID, InterfaceSet) {}
func (c capturingCallback) EmitEvent(_ *Adapter, event Event) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cache, ok := event.(EventCache); ok {
		switch e := cache.Event.(type) {
		case CacheEventAdded:
			*c.ops = append(*c.ops, cacheOp{id: e.ID})
		case CacheEventRemoved:
			*c.ops = append(*c.ops, cacheOp{removed: true, id: e.ID})
		}
	}
}

type noOpActionHandler struct{}

func (noOpActionHandler) DoAction(a11y.ActionRequest) {}

func withChildren(role a11y.Role, children []a11y.NodeID) a11y.Node {
	node := a11y.NewNode(role)
	node.SetChildren(children)
	return node
}

type opLog struct {
	mu  sync.Mutex
	ops []cacheOp
}

func (l *opLog) get() []cacheOp {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]cacheOp(nil), l.ops...)
}

func (l *opLog) clear() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.ops = nil
}

func build(t *testing.T, initial a11y.TreeUpdate) (*Adapter, *opLog) {
	log := &opLog{}
	appContext := NewAppContext(gpuiutil.None[string]())
	adapter := NewAdapter(appContext, capturingCallback{mu: &log.mu, ops: &log.ops}, initial, false, WindowBounds{}, noOpActionHandler{})
	t.Cleanup(adapter.Release)
	return adapter, log
}

func initialTree() a11y.TreeUpdate {
	return a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: 0, Node: withChildren(a11y.RoleWindow, []a11y.NodeID{1})},
			{ID: 1, Node: a11y.NewNode(a11y.RoleButton)},
		},
		Tree:   gpuiutil.Some(a11y.NewTree(0)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  0,
	}
}

func update(nodes []a11y.NodeEntry) a11y.TreeUpdate {
	return a11y.TreeUpdate{Nodes: nodes, TreeID: a11y.TreeIDRoot(), Focus: 0}
}

func allOps(ops []cacheOp, removed bool) bool {
	for _, op := range ops {
		if op.removed != removed {
			return false
		}
	}
	return true
}

func TestAdapter_NoCacheEventsOnConstruction(t *testing.T) {
	_, log := build(t, initialTree())
	if ops := log.get(); len(ops) != 0 {
		t.Fatalf("ops = %v", ops)
	}
}

func TestAdapter_AddNodeEmitsOneAdded(t *testing.T) {
	adapter, log := build(t, initialTree())
	log.clear()
	adapter.Update(update([]a11y.NodeEntry{
		{ID: 0, Node: withChildren(a11y.RoleWindow, []a11y.NodeID{1, 2})},
		{ID: 2, Node: a11y.NewNode(a11y.RoleButton)},
	}))
	ops := log.get()
	if len(ops) != 1 || ops[0].removed {
		t.Fatalf("ops = %v", ops)
	}
}

func TestAdapter_RemoveNodeEmitsRemovedForSameID(t *testing.T) {
	adapter, log := build(t, initialTree())
	adapter.Update(update([]a11y.NodeEntry{
		{ID: 0, Node: withChildren(a11y.RoleWindow, []a11y.NodeID{1, 2})},
		{ID: 2, Node: a11y.NewNode(a11y.RoleButton)},
	}))
	ops := log.get()
	if len(ops) != 1 || ops[0].removed {
		t.Fatalf("expected exactly one Added, got %v", ops)
	}
	addedID := ops[0].id
	log.clear()
	adapter.Update(update([]a11y.NodeEntry{
		{ID: 0, Node: withChildren(a11y.RoleWindow, []a11y.NodeID{1})},
	}))
	if ops := log.get(); len(ops) != 1 || ops[0] != (cacheOp{removed: true, id: addedID}) {
		t.Fatalf("ops = %v", ops)
	}
}

func TestAdapter_SubtreeAddEmitsAddedPerNode(t *testing.T) {
	adapter, log := build(t, initialTree())
	log.clear()
	adapter.Update(update([]a11y.NodeEntry{
		{ID: 0, Node: withChildren(a11y.RoleWindow, []a11y.NodeID{1, 2})},
		{ID: 2, Node: withChildren(a11y.RoleGroup, []a11y.NodeID{3, 4})},
		{ID: 3, Node: a11y.NewNode(a11y.RoleButton)},
		{ID: 4, Node: a11y.NewNode(a11y.RoleButton)},
	}))
	if ops := log.get(); len(ops) != 3 || !allOps(ops, false) {
		t.Fatalf("ops = %v", ops)
	}
}

func TestAdapter_SubtreeRemoveEmitsRemovedPerNode(t *testing.T) {
	adapter, log := build(t, initialTree())
	adapter.Update(update([]a11y.NodeEntry{
		{ID: 0, Node: withChildren(a11y.RoleWindow, []a11y.NodeID{1, 2})},
		{ID: 2, Node: withChildren(a11y.RoleGroup, []a11y.NodeID{3, 4})},
		{ID: 3, Node: a11y.NewNode(a11y.RoleButton)},
		{ID: 4, Node: a11y.NewNode(a11y.RoleButton)},
	}))
	log.clear()
	adapter.Update(update([]a11y.NodeEntry{
		{ID: 0, Node: withChildren(a11y.RoleWindow, []a11y.NodeID{1})},
	}))
	if ops := log.get(); len(ops) != 3 || !allOps(ops, true) {
		t.Fatalf("ops = %v", ops)
	}
}

func TestAdapter_FilterTransitionIntoTreeEmitsAdded(t *testing.T) {
	hidden := a11y.NewNode(a11y.RoleButton)
	hidden.SetHidden()
	adapter, log := build(t, a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: 0, Node: withChildren(a11y.RoleWindow, []a11y.NodeID{1, 2})},
			{ID: 1, Node: a11y.NewNode(a11y.RoleButton)},
			{ID: 2, Node: hidden},
		},
		Tree:   gpuiutil.Some(a11y.NewTree(0)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  0,
	})
	log.clear()
	adapter.Update(update([]a11y.NodeEntry{{ID: 2, Node: a11y.NewNode(a11y.RoleButton)}}))
	if ops := log.get(); len(ops) != 1 || ops[0].removed {
		t.Fatalf("ops = %v", ops)
	}
}

func TestAdapter_FilterTransitionOutOfTreeEmitsRemoved(t *testing.T) {
	adapter, log := build(t, initialTree())
	log.clear()
	hidden := a11y.NewNode(a11y.RoleButton)
	hidden.SetHidden()
	adapter.Update(update([]a11y.NodeEntry{{ID: 1, Node: hidden}}))
	if ops := log.get(); len(ops) != 1 || !ops[0].removed {
		t.Fatalf("ops = %v", ops)
	}
}

type eventLog struct {
	events []Event
}

func (*eventLog) RegisterInterfaces(*Adapter, consumer.NodeID, InterfaceSet)   {}
func (*eventLog) UnregisterInterfaces(*Adapter, consumer.NodeID, InterfaceSet) {}
func (l *eventLog) EmitEvent(_ *Adapter, event Event)                          { l.events = append(l.events, event) }

func textTree(value string) a11y.TreeUpdate {
	input := withChildren(a11y.RoleTextInput, []a11y.NodeID{2})
	run := a11y.NewNode(a11y.RoleTextRun)
	run.SetValue(value)
	lengths := make([]uint8, len([]rune(value)))
	for i := range lengths {
		lengths[i] = uint8(len(string([]rune(value)[i])))
	}
	run.SetCharacterLengths(lengths)
	return a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: 0, Node: withChildren(a11y.RoleWindow, []a11y.NodeID{1})},
			{ID: 1, Node: input},
			{ID: 2, Node: run},
		},
		Tree:   gpuiutil.Some(a11y.NewTree(0)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  0,
	}
}

func TestAdapter_TextChangeEmitsRemovedAndInserted(t *testing.T) {
	log := &eventLog{}
	adapter := NewAdapter(NewAppContext(gpuiutil.None[string]()), log, textTree("héllo"), true, WindowBounds{}, noOpActionHandler{})
	defer adapter.Release()
	log.events = nil
	next := textTree("héyo")
	next.Tree = gpuiutil.None[a11y.Tree]()
	adapter.Update(next)
	var got []ObjectEvent
	for _, e := range log.events {
		if o, ok := e.(EventObject); ok {
			switch o.Event.(type) {
			case ObjectEventTextRemoved, ObjectEventTextInserted:
				got = append(got, o.Event)
			}
		}
	}
	want := []ObjectEvent{
		ObjectEventTextRemoved{StartIndex: 2, Length: 2, Content: "ll"},
		ObjectEventTextInserted{StartIndex: 2, Length: 1, Content: "y"},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("events = %+v", got)
	}
}

func TestAdapter_DisabledToggleEmitsEnabledAndSensitiveStateChanges(t *testing.T) {
	log := &eventLog{}
	adapter := NewAdapter(NewAppContext(gpuiutil.None[string]()), log, initialTree(), true, WindowBounds{}, noOpActionHandler{})
	defer adapter.Release()

	collectStateChanges := func(events []Event) []ObjectEventStateChanged {
		var got []ObjectEventStateChanged
		for _, e := range events {
			if o, ok := e.(EventObject); ok {
				if sc, ok := o.Event.(ObjectEventStateChanged); ok {
					got = append(got, sc)
				}
			}
		}
		return got
	}

	assertStateChanges := func(step string, got []ObjectEventStateChanged, wantVal bool) {
		t.Helper()
		var sawEnabled, sawSensitive bool
		for _, sc := range got {
			switch sc.State {
			case StateEnabled:
				if sc.Value != wantVal {
					t.Fatalf("%s: StateEnabled value = %v, want %v", step, sc.Value, wantVal)
				}
				sawEnabled = true
			case StateSensitive:
				if sc.Value != wantVal {
					t.Fatalf("%s: StateSensitive value = %v, want %v", step, sc.Value, wantVal)
				}
				sawSensitive = true
			default:
				t.Fatalf("%s: unexpected state change %+v", step, sc)
			}
		}
		if !sawEnabled || !sawSensitive {
			t.Fatalf("%s: got %+v, want StateEnabled=%v and StateSensitive=%v", step, got, wantVal, wantVal)
		}
	}

	button := a11y.NewNode(a11y.RoleButton)
	button.SetDisabled()
	log.events = nil
	adapter.Update(update([]a11y.NodeEntry{{ID: 1, Node: button}}))
	assertStateChanges("disable", collectStateChanges(log.events), false)

	button.ClearDisabled()
	log.events = nil
	adapter.Update(update([]a11y.NodeEntry{{ID: 1, Node: button}}))
	assertStateChanges("enable", collectStateChanges(log.events), true)
}

func TestAdapter_ReleaseRemovesAdapter(t *testing.T) {
	log := &eventLog{}
	appContext := NewAppContext(gpuiutil.None[string]())
	adapter := NewAdapter(appContext, log, initialTree(), false, WindowBounds{}, noOpActionHandler{})
	root := NewPlatformRoot(appContext)
	if n, _ := root.ChildCount(); n != 1 {
		t.Fatalf("child count = %d", n)
	}
	node := adapter.PlatformNode(adapter.RootID())
	adapter.Release()
	adapter.Release()
	if n, _ := root.ChildCount(); n != 0 {
		t.Fatalf("child count after release = %d", n)
	}
	if _, err := node.Name(); err != ErrorDefunct {
		t.Fatalf("err = %v", err)
	}
	last, ok := log.events[len(log.events)-1].(EventObject)
	if _, removed := last.Event.(ObjectEventChildRemoved); !ok || !last.Target.IsRoot() || !removed {
		t.Fatalf("last event = %+v", log.events[len(log.events)-1])
	}
}

func TestAdapter_LiveRegionAnnouncements(t *testing.T) {
	log := &eventLog{}
	adapter := NewAdapter(NewAppContext(gpuiutil.None[string]()), log, initialTree(), true, WindowBounds{}, noOpActionHandler{})
	defer adapter.Release()

	collectAnnouncements := func(events []Event) []ObjectEventAnnouncement {
		var out []ObjectEventAnnouncement
		for _, e := range events {
			if o, ok := e.(EventObject); ok {
				if a, ok := o.Event.(ObjectEventAnnouncement); ok {
					out = append(out, a)
				}
			}
		}
		return out
	}

	status := a11y.NewNode(a11y.RoleStatus)
	status.SetLabel("Saved")

	alert := a11y.NewNode(a11y.RoleAlert)
	alert.SetValue("Invalid email")

	logNode := a11y.NewNode(a11y.RoleLog)
	logNode.SetLabel("Step 1")

	emptyStatus := a11y.NewNode(a11y.RoleStatus)

	offStatus := a11y.NewNode(a11y.RoleStatus)
	offStatus.SetLive(a11y.LiveOff)
	offStatus.SetLabel("Silent")

	dedupStatus := withChildren(a11y.RoleStatus, []a11y.NodeID{8})
	dedupStatus.SetLabel("Synced")
	dedupChild := a11y.NewNode(a11y.RoleLabel)
	dedupChild.SetValue("Synced")

	log.events = nil
	adapter.Update(update([]a11y.NodeEntry{
		{ID: 0, Node: withChildren(a11y.RoleWindow, []a11y.NodeID{1, 2, 3, 4, 5, 6, 7})},
		{ID: 2, Node: status},
		{ID: 3, Node: alert},
		{ID: 4, Node: logNode},
		{ID: 5, Node: emptyStatus},
		{ID: 6, Node: offStatus},
		{ID: 7, Node: dedupStatus},
		{ID: 8, Node: dedupChild},
	}))

	added := collectAnnouncements(log.events)
	if len(added) != 4 {
		t.Fatalf("added announcements = %+v, want 4", added)
	}
	gotAdded := map[ObjectEventAnnouncement]int{}
	for _, a := range added {
		gotAdded[a]++
	}
	for _, want := range []ObjectEventAnnouncement{
		{Message: "Saved", Politeness: PolitenessPolite},
		{Message: "Invalid email", Politeness: PolitenessAssertive},
		{Message: "Step 1", Politeness: PolitenessPolite},
		{Message: "Synced", Politeness: PolitenessPolite},
	} {
		if gotAdded[want] != 1 {
			t.Fatalf("added announcement %+v count = %d, want 1 (all: %+v)", want, gotAdded[want], added)
		}
	}

	status.SetLabel("Exported")
	alert.SetValue("Connection lost")
	dedupStatus.SetLabel("Synced 2")
	dedupChild.SetValue("Synced 2")
	log.events = nil
	adapter.Update(update([]a11y.NodeEntry{
		{ID: 2, Node: status},
		{ID: 3, Node: alert},
		{ID: 7, Node: dedupStatus},
		{ID: 8, Node: dedupChild},
	}))

	updated := collectAnnouncements(log.events)
	if len(updated) != 3 {
		t.Fatalf("updated announcements = %+v, want 3", updated)
	}
	gotUpdated := map[ObjectEventAnnouncement]int{}
	for _, a := range updated {
		gotUpdated[a]++
	}
	for _, want := range []ObjectEventAnnouncement{
		{Message: "Exported", Politeness: PolitenessPolite},
		{Message: "Connection lost", Politeness: PolitenessAssertive},
		{Message: "Synced 2", Politeness: PolitenessPolite},
	} {
		if gotUpdated[want] != 1 {
			t.Fatalf("updated announcement %+v count = %d, want 1 (all: %+v)", want, gotUpdated[want], updated)
		}
	}

	status.ClearLabel()
	log.events = nil
	adapter.Update(update([]a11y.NodeEntry{{ID: 2, Node: status}}))
	if cleared := collectAnnouncements(log.events); len(cleared) != 0 {
		t.Fatalf("clearing live text emitted %+v, want none", cleared)
	}
}

type interfaceOp struct {
	id         consumer.NodeID
	interfaces InterfaceSet
}

type recordingCallback struct {
	mu           sync.Mutex
	registered   []interfaceOp
	unregistered []interfaceOp
	cacheRemoved []consumer.NodeID
	events       []Event
}

func (c *recordingCallback) RegisterInterfaces(_ *Adapter, id consumer.NodeID, interfaces InterfaceSet) {
	c.mu.Lock()
	c.registered = append(c.registered, interfaceOp{id: id, interfaces: interfaces})
	c.mu.Unlock()
}

func (c *recordingCallback) UnregisterInterfaces(_ *Adapter, id consumer.NodeID, interfaces InterfaceSet) {
	c.mu.Lock()
	c.unregistered = append(c.unregistered, interfaceOp{id: id, interfaces: interfaces})
	c.mu.Unlock()
}

func (c *recordingCallback) EmitEvent(_ *Adapter, event Event) {
	c.mu.Lock()
	c.events = append(c.events, event)
	if cache, ok := event.(EventCache); ok {
		if removed, ok := cache.Event.(CacheEventRemoved); ok {
			c.cacheRemoved = append(c.cacheRemoved, removed.ID)
		}
	}
	c.mu.Unlock()
}

func TestAdapter_OutOfOrderRegistrationSortedAndRemoved(t *testing.T) {
	appContext := NewAppContext(gpuiutil.Some("multi"))
	ids := []int{30, 10, 20, 5, 25}
	adapters := make(map[int]*Adapter, len(ids))
	for _, id := range ids {
		adapters[id] = NewAdapterWithID(id, appContext, &recordingCallback{}, initialTree(), false, WindowBounds{}, noOpActionHandler{})
	}
	t.Cleanup(func() {
		for _, a := range adapters {
			a.Release()
		}
	})

	sortedIDs := []int{5, 10, 20, 25, 30}
	for wantIdx, id := range sortedIDs {
		a := adapters[id]
		rootNode := a.PlatformNode(a.RootID())
		gotIdx, err := rootNode.IndexInParent()
		if err != nil {
			t.Fatalf("adapter %d IndexInParent error: %v", id, err)
		}
		if int(gotIdx) != wantIdx {
			t.Fatalf("adapter %d IndexInParent = %d, want %d", id, gotIdx, wantIdx)
		}
		cn, err := rootNode.CacheNode()
		if err != nil {
			t.Fatalf("adapter %d CacheNode error: %v", id, err)
		}
		if int(cn.IndexInParent) != wantIdx {
			t.Fatalf("adapter %d CacheNode.IndexInParent = %d, want %d", id, cn.IndexInParent, wantIdx)
		}
	}

	replacement := NewAdapterWithID(20, appContext, &recordingCallback{}, initialTree(), false, WindowBounds{}, noOpActionHandler{})
	root := NewPlatformRoot(appContext)
	if count, err := root.ChildCount(); err != nil || count != int32(len(sortedIDs)) {
		t.Fatalf("ChildCount after duplicate ID = %d, %v, want %d", count, err, len(sortedIDs))
	}
	adapters[20] = replacement

	removeOrder := []int{20, 5, 30, 10, 25}
	for _, id := range removeOrder {
		adapters[id].Release()
		delete(adapters, id)
	}
	if count, err := root.ChildCount(); err != nil || count != 0 {
		t.Fatalf("ChildCount after all releases = %d, %v, want 0", count, err)
	}
}

func TestAdapter_ReleaseUnregistersAllFilteredNodes(t *testing.T) {
	hidden := a11y.NewNode(a11y.RoleButton)
	hidden.SetHidden()
	tree := a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: 0, Node: withChildren(a11y.RoleWindow, []a11y.NodeID{1, 4})},
			{ID: 1, Node: withChildren(a11y.RoleGroup, []a11y.NodeID{2, 3})},
			{ID: 2, Node: a11y.NewNode(a11y.RoleButton)},
			{ID: 3, Node: a11y.NewNode(a11y.RoleButton)},
			{ID: 4, Node: hidden},
		},
		Tree:   gpuiutil.Some(a11y.NewTree(0)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  0,
	}
	cb := &recordingCallback{}
	appContext := NewAppContext(gpuiutil.Some("release"))
	adapter := NewAdapter(appContext, cb, tree, false, WindowBounds{}, noOpActionHandler{})

	registeredByID := make(map[consumer.NodeID]InterfaceSet, len(cb.registered))
	for _, op := range cb.registered {
		registeredByID[op.id] = op.interfaces
	}
	if len(registeredByID) != 4 {
		t.Fatalf("registered node count = %d, want 4", len(registeredByID))
	}

	adapter.Release()
	adapter.Release()

	if len(cb.unregistered) != len(registeredByID) {
		t.Fatalf("unregistered count = %d, want %d", len(cb.unregistered), len(registeredByID))
	}
	unregisteredByID := make(map[consumer.NodeID]InterfaceSet, len(cb.unregistered))
	for _, op := range cb.unregistered {
		unregisteredByID[op.id] = op.interfaces
	}
	for id, wantIfaces := range registeredByID {
		gotIfaces, ok := unregisteredByID[id]
		if !ok {
			t.Fatalf("node %v was registered but not unregistered on Release", id)
		}
		if gotIfaces != wantIfaces {
			t.Fatalf("node %v unregistered interfaces = %v, want %v", id, gotIfaces, wantIfaces)
		}
	}
	if len(cb.cacheRemoved) != len(registeredByID) {
		t.Fatalf("cacheRemoved count = %d, want %d", len(cb.cacheRemoved), len(registeredByID))
	}
}

type reentrantCallback struct{}

func (reentrantCallback) query(adapter *Adapter, id consumer.NodeID) {
	node := adapter.PlatformNode(id)
	_, _ = node.IndexInParent()
	_, _ = node.CacheNode()
	root := adapter.PlatformRoot()
	_, _, _ = root.ChildAtIndex(0)
	_, _ = root.MapDescendantCacheNodes(func(c CacheNode) CacheNode { return c })
	_ = adapter.RootID()
}

func (c reentrantCallback) RegisterInterfaces(adapter *Adapter, id consumer.NodeID, _ InterfaceSet) {
	c.query(adapter, id)
}

func (c reentrantCallback) UnregisterInterfaces(adapter *Adapter, id consumer.NodeID, _ InterfaceSet) {
	c.query(adapter, id)
}

func (c reentrantCallback) EmitEvent(adapter *Adapter, _ Event) {
	c.query(adapter, adapter.RootID())
}

func TestAdapter_CallbacksInvokedWithoutHoldingLocks(t *testing.T) {
	appContext := NewAppContext(gpuiutil.Some("reentrant"))
	adapter := NewAdapterWithID(42, appContext, reentrantCallback{}, initialTree(), false, WindowBounds{}, noOpActionHandler{})
	adapter.Update(update([]a11y.NodeEntry{
		{ID: 0, Node: withChildren(a11y.RoleWindow, []a11y.NodeID{1, 2})},
		{ID: 2, Node: a11y.NewNode(a11y.RoleButton)},
	}))
	adapter.UpdateWindowFocusState(true)
	adapter.UpdateWindowFocusState(false)
	adapter.Update(update([]a11y.NodeEntry{
		{ID: 0, Node: withChildren(a11y.RoleWindow, []a11y.NodeID{1})},
	}))
	adapter.Release()
}

func TestAdapter_ConcurrentLifecycleAndQueries(t *testing.T) {
	appContext := NewAppContext(gpuiutil.Some("concurrent"))
	root := NewPlatformRoot(appContext)
	persistent := NewAdapterWithID(500, appContext, &recordingCallback{}, initialTree(), true, WindowBounds{}, noOpActionHandler{})
	defer persistent.Release()
	persistentRoot := persistent.PlatformNode(persistent.RootID())

	var wg sync.WaitGroup
	stop := make(chan struct{})

	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 60; i++ {
			id := 100 - (i%7)*10 + (i % 3)
			a := NewAdapterWithID(id, appContext, &recordingCallback{}, initialTree(), false, WindowBounds{}, noOpActionHandler{})
			a.Update(update([]a11y.NodeEntry{
				{ID: 0, Node: withChildren(a11y.RoleWindow, []a11y.NodeID{1, 2})},
				{ID: 2, Node: a11y.NewNode(a11y.RoleButton)},
			}))
			a.UpdateWindowFocusState(i%2 == 0)
			a.Release()
		}
		close(stop)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		toggle := false
		for {
			select {
			case <-stop:
				return
			default:
			}
			toggle = !toggle
			if toggle {
				persistent.Update(update([]a11y.NodeEntry{
					{ID: 0, Node: withChildren(a11y.RoleWindow, []a11y.NodeID{1, 2})},
					{ID: 2, Node: a11y.NewNode(a11y.RoleButton)},
				}))
			} else {
				persistent.Update(update([]a11y.NodeEntry{
					{ID: 0, Node: withChildren(a11y.RoleWindow, []a11y.NodeID{1})},
				}))
			}
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			_, _ = persistentRoot.CacheNode()
			_, _ = persistentRoot.IndexInParent()
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			_, _ = root.MapDescendantCacheNodes(func(c CacheNode) CacheNode { return c })
			_, _ = root.MapDescendants(func(n PlatformNode, _, _ int) PlatformNode { return n })
			_, _ = root.MapChildren(func(n PlatformNode) PlatformNode { return n })
			_, _ = root.MapChildIDs(func(r AdapterRoot) AdapterRoot { return r })
			_, _, _ = root.ChildAtIndex(0)
			_, _, _ = root.ChildIDAtIndex(0)
		}
	}()

	wg.Wait()
}

func namedWindowTree(windowName, buttonName string) a11y.TreeUpdate {
	window := withChildren(a11y.RoleWindow, []a11y.NodeID{1})
	window.SetLabel(windowName)
	button := a11y.NewNode(a11y.RoleButton)
	button.SetLabel(buttonName)
	return a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: 0, Node: window},
			{ID: 1, Node: button},
		},
		Tree:   gpuiutil.Some(a11y.NewTree(0)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  0,
	}
}

func TestAdapter_OutOfOrderRegistrationAndRelease(t *testing.T) {
	appContext := NewAppContext(gpuiutil.Some("multi"))
	a30 := NewAdapterWithID(30, appContext, &eventLog{}, namedWindowTree("W30", "B30"), false, WindowBounds{}, noOpActionHandler{})
	a10 := NewAdapterWithID(10, appContext, &eventLog{}, namedWindowTree("W10", "B10"), false, WindowBounds{}, noOpActionHandler{})
	a20 := NewAdapterWithID(20, appContext, &eventLog{}, namedWindowTree("W20", "B20"), false, WindowBounds{}, noOpActionHandler{})

	root := NewPlatformRoot(appContext)
	if n, err := root.ChildCount(); err != nil || n != 3 {
		t.Fatalf("child count = %d, %v", n, err)
	}

	gotIDs, err := root.MapChildIDs(func(r AdapterRoot) int { return r.AdapterID })
	if err != nil {
		t.Fatal(err)
	}
	wantIDs := []int{10, 20, 30}
	if len(gotIDs) != len(wantIDs) || gotIDs[0] != 10 || gotIDs[1] != 20 || gotIDs[2] != 30 {
		t.Fatalf("adapter IDs = %v, want %v", gotIDs, wantIDs)
	}

	for wantIdx, adapter := range []*Adapter{a10, a20, a30} {
		node := adapter.PlatformNode(adapter.RootID())
		if idx, err := node.IndexInParent(); err != nil || idx != int32(wantIdx) {
			t.Fatalf("adapter %d IndexInParent = %d, %v, want %d", adapter.ID(), idx, err, wantIdx)
		}
		cache, err := node.CacheNode()
		if err != nil || cache.IndexInParent != int32(wantIdx) {
			t.Fatalf("adapter %d CacheNode = %+v, %v, want IndexInParent=%d", adapter.ID(), cache, err, wantIdx)
		}
	}

	a10.Release()
	if n, err := root.ChildCount(); err != nil || n != 2 {
		t.Fatalf("child count after releasing 10 = %d, %v", n, err)
	}
	if idx, err := a20.PlatformNode(a20.RootID()).IndexInParent(); err != nil || idx != 0 {
		t.Fatalf("adapter 20 IndexInParent = %d, %v", idx, err)
	}
	if idx, err := a30.PlatformNode(a30.RootID()).IndexInParent(); err != nil || idx != 1 {
		t.Fatalf("adapter 30 IndexInParent = %d, %v", idx, err)
	}

	a30.Release()
	if n, err := root.ChildCount(); err != nil || n != 1 {
		t.Fatalf("child count after releasing 30 = %d, %v", n, err)
	}

	a20.Release()
	if n, err := root.ChildCount(); err != nil || n != 0 {
		t.Fatalf("child count after releasing 20 = %d, %v", n, err)
	}
	if _, err := a10.PlatformNode(a10.RootID()).IndexInParent(); err != ErrorDefunct {
		t.Fatalf("released adapter 10 err = %v", err)
	}
}

func TestAdapter_DuplicateIDOverwritesEntry(t *testing.T) {
	appContext := NewAppContext(gpuiutil.Some("dup"))
	first := NewAdapterWithID(42, appContext, &eventLog{}, namedWindowTree("First", "B1"), false, WindowBounds{}, noOpActionHandler{})
	second := NewAdapterWithID(42, appContext, &eventLog{}, namedWindowTree("Second", "B2"), false, WindowBounds{}, noOpActionHandler{})
	defer second.Release()
	_ = first

	root := NewPlatformRoot(appContext)
	if n, err := root.ChildCount(); err != nil || n != 1 {
		t.Fatalf("child count = %d, %v", n, err)
	}
	child, ok, err := root.ChildAtIndex(0)
	if err != nil || !ok {
		t.Fatalf("child = %+v, %v, %v", child, ok, err)
	}
	if name, err := child.Name(); err != nil || name != "Second" {
		t.Fatalf("child name = %q, %v", name, err)
	}
}

type reentrantProbeCallback struct {
	mu    sync.Mutex
	calls int
	err   error
}

func (c *reentrantProbeCallback) probe(adapter *Adapter) {
	rootID := adapter.RootID()
	node := adapter.PlatformNode(rootID)
	_, errName := node.Name()
	_, errIdx := node.IndexInParent()
	_, errCache := node.CacheNode()
	_, errCount := adapter.PlatformRoot().ChildCount()

	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	if c.err == nil {
		for _, err := range []error{errName, errIdx, errCache, errCount} {
			if err != nil {
				c.err = err
				break
			}
		}
	}
}

func (c *reentrantProbeCallback) RegisterInterfaces(adapter *Adapter, _ consumer.NodeID, _ InterfaceSet) {
	c.probe(adapter)
}

func (c *reentrantProbeCallback) UnregisterInterfaces(adapter *Adapter, _ consumer.NodeID, _ InterfaceSet) {
	c.probe(adapter)
}

func (c *reentrantProbeCallback) EmitEvent(adapter *Adapter, _ Event) {
	c.probe(adapter)
}

func TestAdapter_ReentrantCallback(t *testing.T) {
	cb := &reentrantProbeCallback{}
	appContext := NewAppContext(gpuiutil.Some("reentrant"))
	adapter := NewAdapter(appContext, cb, namedWindowTree("Main", "Initial"), false, WindowBounds{}, noOpActionHandler{})
	defer adapter.Release()

	button := a11y.NewNode(a11y.RoleButton)
	button.SetLabel("Updated")
	button.SetDisabled()
	adapter.Update(update([]a11y.NodeEntry{
		{ID: 0, Node: withChildren(a11y.RoleWindow, []a11y.NodeID{1, 2})},
		{ID: 1, Node: button},
		{ID: 2, Node: a11y.NewNode(a11y.RoleCheckBox)},
	}))
	adapter.UpdateWindowFocusState(true)
	adapter.UpdateWindowFocusState(false)

	cb.mu.Lock()
	defer cb.mu.Unlock()
	if cb.calls == 0 {
		t.Fatal("expected callback invocations")
	}
	if cb.err != nil {
		t.Fatalf("re-entrant probe failed: %v", cb.err)
	}
}

type noopCallback struct{}

func (noopCallback) RegisterInterfaces(*Adapter, consumer.NodeID, InterfaceSet)   {}
func (noopCallback) UnregisterInterfaces(*Adapter, consumer.NodeID, InterfaceSet) {}
func (noopCallback) EmitEvent(*Adapter, Event)                                    {}

func TestAdapter_ConcurrentUpdateAndTraversal(t *testing.T) {
	appContext := NewAppContext(gpuiutil.Some("concurrent"))
	a1 := NewAdapterWithID(20, appContext, noopCallback{}, namedWindowTree("W20", "B20"), false, WindowBounds{}, noOpActionHandler{})
	a2 := NewAdapterWithID(10, appContext, noopCallback{}, namedWindowTree("W10", "B10"), true, WindowBounds{}, noOpActionHandler{})
	defer a1.Release()
	defer a2.Release()

	root := NewPlatformRoot(appContext)
	rootNode1 := a1.PlatformNode(a1.RootID())
	rootNode2 := a2.PlatformNode(a2.RootID())

	const iterations = 80
	var wg sync.WaitGroup
	wg.Add(5)

	go func() {
		defer wg.Done()
		for i := range iterations {
			btn := a11y.NewNode(a11y.RoleButton)
			if i%2 == 0 {
				btn.SetLabel("Even")
				btn.SetDisabled()
			} else {
				btn.SetLabel("Odd")
			}
			a1.Update(update([]a11y.NodeEntry{{ID: 1, Node: btn}}))
		}
	}()

	go func() {
		defer wg.Done()
		for i := range iterations {
			a1.UpdateWindowFocusState(i%2 == 0)
			a2.UpdateWindowFocusState(i%2 == 1)
		}
	}()

	go func() {
		defer wg.Done()
		for range iterations {
			_, _ = rootNode1.IndexInParent()
			_, _ = rootNode1.CacheNode()
			_, _ = rootNode2.IndexInParent()
			_, _ = rootNode2.CacheNode()
		}
	}()

	go func() {
		defer wg.Done()
		for range iterations {
			_, _, _ = root.ChildAtIndex(0)
			_, _, _ = root.ChildIDAtIndex(0)
			_, _ = root.MapChildren(func(n PlatformNode) string {
				name, _ := n.Name()
				return name
			})
			_, _ = root.MapChildIDs(func(r AdapterRoot) int { return r.AdapterID })
			_, _ = root.MapDescendants(func(n PlatformNode, indexInParent, childCount int) int {
				_, _ = n.Name()
				return indexInParent + childCount
			})
			_, _ = root.MapDescendantCacheNodes(func(c CacheNode) CacheNode { return c })
		}
	}()

	go func() {
		defer wg.Done()
		for i := range iterations {
			id := 100 + (iterations - i)
			tmp := NewAdapterWithID(id, appContext, noopCallback{}, namedWindowTree("Tmp", "TmpBtn"), false, WindowBounds{}, noOpActionHandler{})
			tmp.UpdateWindowFocusState(true)
			tmp.Release()
		}
	}()

	wg.Wait()
}
