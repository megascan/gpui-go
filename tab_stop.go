package gpui

import (
	"cmp"
	"slices"

	"github.com/megascan/gpui-go/gpuiutil"
)

type tabStopMap struct {
	currentPath      tabStopPath
	insertionHistory []TabStopOperation
	byID             map[FocusID]int
	nodes            []tabStopNode
	sorted           bool
	trapStack        []int
	traps            []tabStopTrap
}

type tabStopTrapRange struct {
	start int
	end   int
}

type tabStopTrap struct {
	ranges     []tabStopTrapRange
	hasTabStop bool
}

func (t tabStopTrap) contains(insertionIndex int) bool {
	for _, r := range t.ranges {
		if insertionIndex >= r.start && (r.end < 0 || insertionIndex < r.end) {
			return true
		}
	}
	return false
}

// TabStopOperation is one recorded operation of a tab stop map: TabStopOperationInsert,
// TabStopOperationGroup, TabStopOperationGroupEnd, TabStopOperationTrapStart or
// TabStopOperationTrapEnd.
type TabStopOperation interface {
	isTabStopOperation()
}

// TabStopOperationInsert inserts a focus handle.
type TabStopOperationInsert struct {
	// FocusHandle is the inserted handle.
	FocusHandle FocusHandle
}

// TabStopOperationGroup begins a group at a tab index.
type TabStopOperationGroup struct {
	// TabIndex is the group's tab index.
	TabIndex int
}

// TabStopOperationGroupEnd ends the current group.
type TabStopOperationGroupEnd struct{}

// TabStopOperationTrapStart begins a focus trap scope.
type TabStopOperationTrapStart struct{}

// TabStopOperationTrapEnd ends the current focus trap scope.
type TabStopOperationTrapEnd struct{}

func (TabStopOperationInsert) isTabStopOperation()    {}
func (TabStopOperationGroup) isTabStopOperation()     {}
func (TabStopOperationGroupEnd) isTabStopOperation()  {}
func (TabStopOperationTrapStart) isTabStopOperation() {}
func (TabStopOperationTrapEnd) isTabStopOperation()   {}

func tabStopOperationFocusHandle(op TabStopOperation) (*FocusHandle, bool) {
	if insert, ok := op.(TabStopOperationInsert); ok {
		return &insert.FocusHandle, true
	}
	return nil, false
}

type tabStopPath []int

type tabStopNode struct {
	path               tabStopPath
	nodeInsertionIndex int
	tabStop            bool
}

func compareTabStopNodes(a, b tabStopNode) int {
	return cmp.Or(slices.Compare(a.path, b.path), cmp.Compare(a.nodeInsertionIndex, b.nodeInsertionIndex))
}

func (m *tabStopMap) insert(focusHandle *FocusHandle) {
	m.insertionHistory = append(m.insertionHistory, TabStopOperationInsert{FocusHandle: focusHandle.Clone()})
	path := append(slices.Clone(m.currentPath), focusHandle.TabIndex)
	if m.byID == nil {
		m.byID = make(map[FocusID]int)
	}
	m.byID[focusHandle.id] = len(m.nodes)
	m.sorted = false
	m.nodes = append(m.nodes, tabStopNode{
		nodeInsertionIndex: len(m.insertionHistory) - 1,
		tabStop:            focusHandle.TabStop,
		path:               path,
	})
	if focusHandle.TabStop {
		for _, trapIdx := range m.trapStack {
			m.traps[trapIdx].hasTabStop = true
		}
	}
}

func (m *tabStopMap) beginGroup(tabIndex int) {
	m.insertionHistory = append(m.insertionHistory, TabStopOperationGroup{TabIndex: tabIndex})
	m.currentPath = append(m.currentPath, tabIndex)
}

func (m *tabStopMap) endGroup() {
	m.insertionHistory = append(m.insertionHistory, TabStopOperationGroupEnd{})
	if len(m.currentPath) != 0 {
		m.currentPath = m.currentPath[:len(m.currentPath)-1]
	}
}

func (m *tabStopMap) beginTrap() int {
	start := len(m.insertionHistory)
	m.insertionHistory = append(m.insertionHistory, TabStopOperationTrapStart{})
	trapIdx := len(m.traps)
	m.trapStack = append(m.trapStack, trapIdx)
	m.traps = append(m.traps, tabStopTrap{
		ranges: []tabStopTrapRange{{start: start, end: -1}},
	})
	return trapIdx
}

func (m *tabStopMap) endTrap() {
	end := len(m.insertionHistory)
	m.insertionHistory = append(m.insertionHistory, TabStopOperationTrapEnd{})
	if len(m.trapStack) != 0 {
		trapIdx := m.trapStack[len(m.trapStack)-1]
		m.trapStack = m.trapStack[:len(m.trapStack)-1]
		ranges := m.traps[trapIdx].ranges
		if len(ranges) != 0 {
			ranges[len(ranges)-1].end = end
		}
	}
}

func (m *tabStopMap) resumeTrap(trapIdx int) {
	if trapIdx < 0 || trapIdx >= len(m.traps) {
		return
	}
	start := len(m.insertionHistory)
	m.traps[trapIdx].ranges = append(m.traps[trapIdx].ranges, tabStopTrapRange{start: start, end: -1})
	m.trapStack = append(m.trapStack, trapIdx)
}

func (m *tabStopMap) pauseTrap() {
	if len(m.trapStack) == 0 {
		return
	}
	trapIdx := m.trapStack[len(m.trapStack)-1]
	m.trapStack = m.trapStack[:len(m.trapStack)-1]
	ranges := m.traps[trapIdx].ranges
	if len(ranges) != 0 {
		ranges[len(ranges)-1].end = len(m.insertionHistory)
	}
}

func (m *tabStopMap) trapCount() int {
	return len(m.traps)
}

func (m *tabStopMap) activeTrap() (tabStopTrap, bool) {
	for i := len(m.traps) - 1; i >= 0; i-- {
		if m.traps[i].hasTabStop {
			return m.traps[i], true
		}
	}
	return tabStopTrap{}, false
}

func (m *tabStopMap) containsInTrap(id FocusID, trapID int) bool {
	if trapID < 0 || trapID >= len(m.traps) {
		return false
	}
	m.ensureSorted()
	position, ok := m.byID[id]
	if !ok {
		return false
	}
	return m.traps[trapID].contains(m.nodes[position].nodeInsertionIndex)
}

func (m *tabStopMap) firstInTrap(trapID int) (FocusHandle, bool) {
	if trapID < 0 || trapID >= len(m.traps) {
		return FocusHandle{}, false
	}
	m.ensureSorted()
	trap := m.traps[trapID]
	for i := range m.nodes {
		node := &m.nodes[i]
		if node.tabStop && trap.contains(node.nodeInsertionIndex) {
			return m.focusHandleForOrder(node)
		}
	}
	return FocusHandle{}, false
}

func (m *tabStopMap) clear() {
	m.currentPath = m.currentPath[:0]
	for _, op := range m.insertionHistory {
		if handle, ok := tabStopOperationFocusHandle(op); ok {
			handle.Release()
		}
	}
	clear(m.insertionHistory)
	m.insertionHistory = m.insertionHistory[:0]
	clear(m.byID)
	clear(m.nodes)
	m.nodes = m.nodes[:0]
	m.trapStack = m.trapStack[:0]
	clear(m.traps)
	m.traps = m.traps[:0]
	m.sorted = false
}

func (m *tabStopMap) next(focusedID Option[FocusID]) (FocusHandle, bool) {
	handle, ok, _ := m.nextStep(focusedID, true)
	return handle, ok
}

func (m *tabStopMap) nextBounded(focusedID Option[FocusID]) (FocusHandle, bool, bool) {
	return m.nextStep(focusedID, false)
}

func (m *tabStopMap) nextStep(focusedID Option[FocusID], allowWrap bool) (FocusHandle, bool, bool) {
	m.ensureSorted()
	trap, hasTrap := m.activeTrap()
	start := 0
	hasFocusedPosition := false
	if id, ok := focusedID.Get(); ok {
		if position, ok := m.byID[id]; ok {
			if !hasTrap || trap.contains(m.nodes[position].nodeInsertionIndex) {
				start = position + 1
				hasFocusedPosition = true
			}
		}
	}
	for i := start; i < len(m.nodes); i++ {
		node := &m.nodes[i]
		if node.tabStop && (!hasTrap || trap.contains(node.nodeInsertionIndex)) {
			handle, ok := m.focusHandleForOrder(node)
			return handle, ok, false
		}
	}
	if !allowWrap && !hasTrap && hasFocusedPosition {
		for i := 0; i < start && i < len(m.nodes); i++ {
			if m.nodes[i].tabStop {
				return FocusHandle{}, false, true
			}
		}
		return FocusHandle{}, false, false
	}
	for i := 0; i < start && i < len(m.nodes); i++ {
		node := &m.nodes[i]
		if node.tabStop && (!hasTrap || trap.contains(node.nodeInsertionIndex)) {
			handle, ok := m.focusHandleForOrder(node)
			return handle, ok, false
		}
	}
	return FocusHandle{}, false, false
}

func (m *tabStopMap) prev(focusedID Option[FocusID]) (FocusHandle, bool) {
	handle, ok, _ := m.prevStep(focusedID, true)
	return handle, ok
}

func (m *tabStopMap) prevBounded(focusedID Option[FocusID]) (FocusHandle, bool, bool) {
	return m.prevStep(focusedID, false)
}

func (m *tabStopMap) prevStep(focusedID Option[FocusID], allowWrap bool) (FocusHandle, bool, bool) {
	m.ensureSorted()
	trap, hasTrap := m.activeTrap()
	end := len(m.nodes)
	hasFocusedPosition := false
	if id, ok := focusedID.Get(); ok {
		if position, ok := m.byID[id]; ok {
			if !hasTrap || trap.contains(m.nodes[position].nodeInsertionIndex) {
				end = position
				hasFocusedPosition = true
			}
		}
	}
	for i := end - 1; i >= 0; i-- {
		if m.nodes[i].tabStop && (!hasTrap || trap.contains(m.nodes[i].nodeInsertionIndex)) {
			handle, ok := m.focusHandleForOrder(&m.nodes[i])
			return handle, ok, false
		}
	}
	if !allowWrap && !hasTrap && hasFocusedPosition {
		for i := len(m.nodes) - 1; i >= end; i-- {
			if m.nodes[i].tabStop {
				return FocusHandle{}, false, true
			}
		}
		return FocusHandle{}, false, false
	}
	for i := len(m.nodes) - 1; i >= end; i-- {
		if m.nodes[i].tabStop && (!hasTrap || trap.contains(m.nodes[i].nodeInsertionIndex)) {
			handle, ok := m.focusHandleForOrder(&m.nodes[i])
			return handle, ok, false
		}
	}
	return FocusHandle{}, false, false
}

func (m *tabStopMap) ensureSorted() {
	if m.sorted {
		return
	}
	slices.SortFunc(m.nodes, compareTabStopNodes)
	clear(m.byID)
	if m.byID == nil {
		m.byID = make(map[FocusID]int)
	}
	for position, node := range m.nodes {
		if node.nodeInsertionIndex >= len(m.insertionHistory) {
			continue
		}
		focusHandle, ok := tabStopOperationFocusHandle(m.insertionHistory[node.nodeInsertionIndex])
		if !ok {
			continue
		}
		latest, ok := m.byID[focusHandle.id]
		if !ok {
			latest = position
		}
		if m.nodes[latest].nodeInsertionIndex < node.nodeInsertionIndex {
			latest = position
		}
		m.byID[focusHandle.id] = latest
	}
	m.sorted = true
}

func (m *tabStopMap) replay(nodes []TabStopOperation) {
	for _, node := range nodes {
		switch node := node.(type) {
		case TabStopOperationInsert:
			m.insert(&node.FocusHandle)
		case TabStopOperationGroup:
			m.beginGroup(node.TabIndex)
		case TabStopOperationGroupEnd:
			m.endGroup()
		case TabStopOperationTrapStart:
			m.beginTrap()
		case TabStopOperationTrapEnd:
			m.endTrap()
		}
	}
}

func (m *tabStopMap) paintIndex() int {
	return len(m.insertionHistory)
}

func (m *tabStopMap) tabStopCount() int {
	count := 0
	for _, index := range m.byID {
		if index < len(m.nodes) && m.nodes[index].tabStop {
			count++
		}
	}
	return count
}

func (m *tabStopMap) focusHandleForOrder(order *tabStopNode) (FocusHandle, bool) {
	handle, ok := tabStopOperationFocusHandle(m.insertionHistory[order.nodeInsertionIndex])
	if gpuiutil.DebugAssertions && !ok {
		panic("The order node did not correspond to an element, this is a GPUI bug")
	}
	if !ok {
		return FocusHandle{}, false
	}
	return handle.Clone(), true
}
