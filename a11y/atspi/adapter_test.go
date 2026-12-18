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

type reentrantCallback struct {
	mu    sync.Mutex
	calls int
	err   error
}

func (c *reentrantCallback) probe(adapter *Adapter) {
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

func (c *reentrantCallback) RegisterInterfaces(adapter *Adapter, _ consumer.NodeID, _ InterfaceSet) {
	c.probe(adapter)
}

func (c *reentrantCallback) UnregisterInterfaces(adapter *Adapter, _ consumer.NodeID, _ InterfaceSet) {
	c.probe(adapter)
}

func (c *reentrantCallback) EmitEvent(adapter *Adapter, _ Event) {
	c.probe(adapter)
}

func TestAdapter_ReentrantCallback(t *testing.T) {
	cb := &reentrantCallback{}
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
