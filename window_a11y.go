package gpui

import (
	"fmt"
	"log/slog"
	"slices"
	"sync/atomic"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/gpuiutil"
)

const rootNodeID a11y.NodeID = 0

type a11yActionListener func(data a11y.ActionData, window *Window, cx *App)

type a11yActionEntry struct {
	action   a11y.Action
	listener a11yActionListener
}

type activeA11yElement struct {
	hasNode      bool
	nodeID       a11y.NodeID
	rawBounds    Bounds[Pixels]
	hasTransform bool
	transform    affine2
}

type windowA11y struct {
	forceDisabled        bool
	activeFlag           *atomic.Bool
	activeThisFrame      bool
	nodes                a11yNodeBuilder
	focusIDs             map[a11y.NodeID]FocusID
	nodeBounds           map[a11y.NodeID]Bounds[Pixels]
	scrollTargets        map[a11y.NodeID]focusTarget
	nodeExpanded         map[a11y.NodeID]bool
	actionListeners      map[a11y.NodeID][]a11yActionEntry
	windowTitle          Option[SharedString]
	lastFocusWithoutNode Option[FocusID]
	debug                a11yDebug
	viewTypeNames        map[EntityID]string
	activeElement        activeA11yElement
}

func newWindowA11y(activeFlag *atomic.Bool, forceDisabled bool, windowTitle Option[SharedString]) windowA11y {
	return windowA11y{
		forceDisabled:   forceDisabled,
		activeFlag:      activeFlag,
		nodes:           newA11yNodeBuilder(),
		focusIDs:        make(map[a11y.NodeID]FocusID),
		nodeBounds:      make(map[a11y.NodeID]Bounds[Pixels]),
		scrollTargets:   make(map[a11y.NodeID]focusTarget),
		nodeExpanded:    make(map[a11y.NodeID]bool),
		actionListeners: make(map[a11y.NodeID][]a11yActionEntry),
		windowTitle:     windowTitle,
		viewTypeNames:   make(map[EntityID]string),
	}
}

func (a *windowA11y) noteFocusWithoutNode(focusID FocusID, reason string) {
	if last, ok := a.lastFocusWithoutNode.Get(); !ok || last != focusID {
		a.lastFocusWithoutNode = Some(focusID)
		slog.Info(fmt.Sprintf("a11y: focused element (FocusId(%d)) has no accessibility node (%s); assistive technology will announce the whole window instead. Give it both an `.id(...)` and a `.role(...)` to expose it.", uint64(focusID), reason))
	}
}

func (a *windowA11y) setWindowTitle(title SharedString) {
	a.windowTitle = Some(title)
}

func (a *windowA11y) syncActiveFlag() {
	a.activeThisFrame = a.isEnabled() && a.activeFlag.Load()
}

func (a *windowA11y) isEnabled() bool {
	return !a.forceDisabled
}

func (a *windowA11y) isActive() bool {
	return a.activeThisFrame
}

func (a *windowA11y) setFocusable(nodeID a11y.NodeID, focusID FocusID) {
	a.focusIDs[nodeID] = focusID
}

func (a *windowA11y) setFocus(nodeID a11y.NodeID) {
	if _, ok := a.focusIDs[nodeID]; !ok {
		if gpuiutil.DebugAssertions {
			panic("set_focus called for a node that was not registered with set_focusable")
		} else {
			slog.Warn(fmt.Sprintf("a11y: set_focus called for a node that was not registered with set_focusable (%v)", nodeID))
		}
	}
	if a.nodes.hasNode(nodeID) {
		a.lastFocusWithoutNode = None[FocusID]()
		a.nodes.setFocus(nodeID)
	} else if focusID, ok := a.focusIDs[nodeID]; ok {
		a.noteFocusWithoutNode(focusID, "it has an id but no role")
	}
}

func (a *windowA11y) setActiveDescendant(nodeID a11y.NodeID) {
	if a.nodes.nodeIsFocused(nodeID) {
		if gpuiutil.DebugAssertions {
			panic("set_active_descendant called on the focused node")
		} else {
			slog.Warn(fmt.Sprintf("a11y: set_active_descendant called on the focused node (%v)", nodeID))
		}
		return
	}
	if a.nodes.hasNode(nodeID) && a.nodes.focusIsAncestorOfCurrent() {
		a.nodes.setActiveDescendant(nodeID)
	}
}

func (a *windowA11y) beginFrame() {
	clear(a.focusIDs)
	clear(a.nodeBounds)
	clear(a.scrollTargets)
	clear(a.nodeExpanded)
	clear(a.actionListeners)
	a.activeElement = activeA11yElement{}
	var title *SharedString
	if t, ok := a.windowTitle.Get(); ok {
		title = &t
	}
	a.nodes.beginFrame(title)
}

func a11yRectFromBounds(bounds Bounds[Pixels], scale float32) a11y.Rect {
	return a11y.Rect{
		X0: float64(float32(bounds.Origin.X) * scale),
		Y0: float64(float32(bounds.Origin.Y) * scale),
		X1: float64((float32(bounds.Origin.X) + float32(bounds.Size.Width)) * scale),
		Y1: float64((float32(bounds.Origin.Y) + float32(bounds.Size.Height)) * scale),
	}
}

func transformA11yRect(a affine2, scale float32, rect a11y.Rect) a11y.Rect {
	sa := a.scaled(scale)
	return a11y.Rect{
		X0: rect.X0*float64(sa.scale.X) + float64(sa.offset.X),
		Y0: rect.Y0*float64(sa.scale.Y) + float64(sa.offset.Y),
		X1: rect.X1*float64(sa.scale.X) + float64(sa.offset.X),
		Y1: rect.Y1*float64(sa.scale.Y) + float64(sa.offset.Y),
	}
}

func (a *windowA11y) applyActiveElementTransform(transform affine2, scale float32) {
	if !a.isActive() || !a.activeElement.hasNode {
		return
	}
	transformed := affineBounds(transform, a.activeElement.rawBounds)
	if node, ok := a.nodes.currentNodeMutForID(a.activeElement.nodeID); ok {
		node.SetBounds(a11yRectFromBounds(transformed, scale))
	}
	a.nodeBounds[a.activeElement.nodeID] = transformed
	a.activeElement.hasTransform = true
	a.activeElement.transform = transform
}

func (a *windowA11y) endFrame(frame frameDebugInfo) a11y.TreeUpdate {
	update := a.nodes.finalize()
	a.nodes.allNodes = a.debug.capture(update, a.nodes.focus, a.nodes.activeDescendant, a.windowTitle, frame)
	if gpuiutil.DebugAssertions {
		a.nodes.nodeInfo = a.debug.captureNodeInfo(a.nodes.nodeInfo)
	}
	return update
}

func (a *windowA11y) debugTreeJSON() (string, bool) {
	return a.debug.toJSON()
}

// A11ySubtreeBuilder adds synthetic accessibility nodes below an element; see
// ElementA11ySyntheticChildren.
type A11ySubtreeBuilder struct {
	parentID     a11y.NodeID
	nodes        *a11yNodeBuilder
	creator      nodeCreator
	hasTransform bool
	transform    affine2
	scaleFactor  float32
}

func newA11ySubtreeBuilder(parentID a11y.NodeID, nodes *a11yNodeBuilder) A11ySubtreeBuilder {
	return A11ySubtreeBuilder{parentID: parentID, nodes: nodes}
}

func (b A11ySubtreeBuilder) withCreator(creator nodeCreator) A11ySubtreeBuilder {
	b.creator = creator
	return b
}

func (b A11ySubtreeBuilder) withTransform(transform affine2, scaleFactor float32) A11ySubtreeBuilder {
	b.hasTransform = true
	b.transform = transform
	b.scaleFactor = scaleFactor
	return b
}

func (b *A11ySubtreeBuilder) charScale(node *a11y.Node) float32 {
	dir, ok := node.TextDirection()
	if !ok {
		if parent, ok := b.nodes.currentNodeMut(); ok {
			dir, ok = parent.TextDirection()
		}
	}
	if ok && (dir == a11y.TextDirectionTopToBottom || dir == a11y.TextDirectionBottomToTop) {
		return b.transform.scale.Y
	}
	return b.transform.scale.X
}

// SyntheticNodeID derives a NodeID for a synthetic child from key and the parent's ID. Keys must
// be unique within one ElementA11ySyntheticChildren call.
func (b *A11ySubtreeBuilder) SyntheticNodeID[K any](key K) a11y.NodeID {
	var h FxHasher
	h.WriteU64(uint64(b.parentID))
	h.WriteU64(Hash(key))
	return a11y.NodeID(h.Finish())
}

// PushChild appends a synthetic leaf node as a child of this element's node. It returns false
// if a node with this id is already in the tree, in which case the node is discarded.
func (b *A11ySubtreeBuilder) PushChild(id a11y.NodeID, node a11y.Node) bool {
	if b.hasTransform && !b.transform.isIdentity() {
		if rect, ok := node.Bounds(); ok {
			node.SetBounds(transformA11yRect(b.transform, b.scaleFactor, rect))
		}
		if charScale := b.charScale(&node); charScale != 1 {
			if positions, ok := node.CharacterPositions(); ok && len(positions) > 0 {
				scaled := make([]float32, len(positions))
				for i, p := range positions {
					scaled[i] = p * charScale
				}
				node.SetCharacterPositions(scaled)
			}
			if widths, ok := node.CharacterWidths(); ok && len(widths) > 0 {
				scaled := make([]float32, len(widths))
				for i, w := range widths {
					scaled[i] = w * charScale
				}
				node.SetCharacterWidths(scaled)
			}
		}
	}
	pushed := b.nodes.pushLeaf(id, node)
	if gpuiutil.DebugAssertions && pushed {
		b.nodes.recordNodeInfo(id, nodeDebugInfo{
			synthetic:      true,
			view:           b.creator.view,
			elementID:      b.creator.elementID,
			sourceLocation: b.creator.sourceLocation,
		})
	}
	return pushed
}

// ParentNode returns the parent node for modification.
func (b *A11ySubtreeBuilder) ParentNode() *a11y.Node {
	node, ok := b.nodes.currentNodeMut()
	if !ok {
		panic("A11ySubtreeBuilder exists only while its element's node is on the stack")
	}
	return node
}

type a11yPendingRelations struct {
	nodeID       a11y.NodeID
	describedBy  []SharedString
	labelledBy   []SharedString
	controls     []SharedString
	owns         []SharedString
	errorMessage Option[SharedString]
}

type a11yTooltipLink struct {
	triggerNodeID a11y.NodeID
	tooltipNodeID a11y.NodeID
}

type a11yNodeBuilder struct {
	idsStack            []a11y.NodeID
	nodesStack          []a11y.Node
	childrenStack       [][]a11y.NodeID
	allNodes            []a11y.NodeEntry
	seenIDs             map[a11y.NodeID]struct{}
	focus               Option[a11y.NodeID]
	activeDescendant    Option[a11y.NodeID]
	nodeInfo            map[a11y.NodeID]nodeDebugInfo
	pendingRelations    []a11yPendingRelations
	pendingTooltipLinks []a11yTooltipLink
}

func newA11yNodeBuilder() a11yNodeBuilder {
	return a11yNodeBuilder{
		seenIDs:  make(map[a11y.NodeID]struct{}),
		nodeInfo: make(map[a11y.NodeID]nodeDebugInfo),
	}
}

func (b *a11yNodeBuilder) recordNodeInfo(id a11y.NodeID, info nodeDebugInfo) {
	b.nodeInfo[id] = info
}

func (b *a11yNodeBuilder) recordPendingRelations(rel a11yPendingRelations) {
	b.pendingRelations = append(b.pendingRelations, rel)
}

func (b *a11yNodeBuilder) recordTooltipLink(triggerNodeID, tooltipNodeID a11y.NodeID) {
	b.pendingTooltipLinks = append(b.pendingTooltipLinks, a11yTooltipLink{
		triggerNodeID: triggerNodeID,
		tooltipNodeID: tooltipNodeID,
	})
}

func (b *a11yNodeBuilder) canPush(id a11y.NodeID) bool {
	if gpuiutil.DebugAssertions && len(b.idsStack) == 0 {
		panic("node pushed before push_root")
	}
	if _, seen := b.seenIDs[id]; seen {
		if gpuiutil.DebugAssertions {
			panic(fmt.Sprintf("Duplicate a11y node id: %v. In a release build, this node would be silently discarded from the a11y tree.", id))
		}
		return false
	}
	b.seenIDs[id] = struct{}{}
	return true
}

func (b *a11yNodeBuilder) pushChildrenFrame() {
	n := len(b.childrenStack)
	if n < cap(b.childrenStack) {
		b.childrenStack = b.childrenStack[:n+1]
		b.childrenStack[n] = b.childrenStack[n][:0]
	} else {
		b.childrenStack = append(b.childrenStack, nil)
	}
}

func (b *a11yNodeBuilder) appendChildID(id a11y.NodeID) {
	top := len(b.childrenStack) - 1
	if top >= 0 {
		b.childrenStack[top] = append(b.childrenStack[top], id)
	}
}

func (b *a11yNodeBuilder) push(id a11y.NodeID, node a11y.Node) bool {
	if !b.canPush(id) {
		return false
	}
	b.appendChildID(id)
	b.idsStack = append(b.idsStack, id)
	b.nodesStack = append(b.nodesStack, node)
	b.pushChildrenFrame()
	return true
}

func (b *a11yNodeBuilder) pushLeaf(id a11y.NodeID, node a11y.Node) bool {
	if !b.canPush(id) {
		return false
	}
	b.appendChildID(id)
	b.allNodes = append(b.allNodes, a11y.NodeEntry{ID: id, Node: node})
	return true
}

func (b *a11yNodeBuilder) currentNodeMut() (*a11y.Node, bool) {
	if len(b.nodesStack) == 0 {
		return nil, false
	}
	return &b.nodesStack[len(b.nodesStack)-1], true
}

func (b *a11yNodeBuilder) currentNodeMutForID(id a11y.NodeID) (*a11y.Node, bool) {
	n := len(b.nodesStack)
	if n == 0 || len(b.idsStack) != n || b.idsStack[n-1] != id {
		return nil, false
	}
	return &b.nodesStack[n-1], true
}

func (b *a11yNodeBuilder) pop() {
	if gpuiutil.DebugAssertions && len(b.idsStack) <= 1 {
		panic("pop would remove the root node")
	}
	b.popAny()
}

func (b *a11yNodeBuilder) popAny() {
	if len(b.idsStack) == 0 || len(b.nodesStack) == 0 {
		if len(b.idsStack) > 0 {
			b.idsStack = b.idsStack[:len(b.idsStack)-1]
		}
		if len(b.nodesStack) > 0 {
			b.nodesStack = b.nodesStack[:len(b.nodesStack)-1]
		}
		return
	}
	id := b.idsStack[len(b.idsStack)-1]
	node := b.nodesStack[len(b.nodesStack)-1]
	b.idsStack = b.idsStack[:len(b.idsStack)-1]
	b.nodesStack[len(b.nodesStack)-1] = a11y.Node{}
	b.nodesStack = b.nodesStack[:len(b.nodesStack)-1]
	if top := len(b.childrenStack) - 1; top >= 0 {
		children := b.childrenStack[top]
		b.childrenStack = b.childrenStack[:top]
		if len(children) > 0 {
			node.SetChildren(children)
		}
	}
	b.allNodes = append(b.allNodes, a11y.NodeEntry{ID: id, Node: node})
}

func (b *a11yNodeBuilder) beginFrame(windowTitle *SharedString) {
	clear(b.allNodes)
	b.allNodes = b.allNodes[:0]
	b.idsStack = b.idsStack[:0]
	clear(b.nodesStack)
	b.nodesStack = b.nodesStack[:0]
	b.childrenStack = b.childrenStack[:0]
	clear(b.pendingRelations)
	b.pendingRelations = b.pendingRelations[:0]
	b.pendingTooltipLinks = b.pendingTooltipLinks[:0]
	if b.seenIDs == nil {
		b.seenIDs = make(map[a11y.NodeID]struct{})
	}
	clear(b.seenIDs)
	if b.nodeInfo == nil {
		b.nodeInfo = make(map[a11y.NodeID]nodeDebugInfo)
	} else if gpuiutil.DebugAssertions {
		clear(b.nodeInfo)
	}
	rootNode := a11y.NewNode(a11y.RoleWindow)
	if windowTitle != nil {
		rootNode.SetLabel(string(*windowTitle))
	}
	b.idsStack = append(b.idsStack, rootNodeID)
	b.nodesStack = append(b.nodesStack, rootNode)
	b.pushChildrenFrame()
	b.focus = None[a11y.NodeID]()
	b.activeDescendant = None[a11y.NodeID]()
}

func (b *a11yNodeBuilder) hasNode(id a11y.NodeID) bool {
	if id == rootNodeID {
		return true
	}
	_, ok := b.seenIDs[id]
	return ok
}

func (b *a11yNodeBuilder) nodeIsFocused(id a11y.NodeID) bool {
	focus, ok := b.focus.Get()
	return ok && focus == id
}

func (b *a11yNodeBuilder) focusIsAncestorOfCurrent() bool {
	focus, ok := b.focus.Get()
	if !ok {
		return false
	}
	ancestorCount := max(len(b.idsStack)-1, 0)
	return slices.Contains(b.idsStack[:ancestorCount], focus)
}

func (b *a11yNodeBuilder) setActiveDescendant(id a11y.NodeID) {
	if existing, ok := b.activeDescendant.Get(); ok && existing != id {
		if gpuiutil.DebugAssertions {
			panic("active descendant claimed by multiple nodes in one frame")
		} else {
			slog.Warn(fmt.Sprintf("a11y: multiple nodes claimed the active descendant this frame; using last-wins (%v)", id))
		}
	}
	b.activeDescendant = Some(id)
}

func (b *a11yNodeBuilder) setFocus(id a11y.NodeID) {
	if b.focus.IsSome() {
		if gpuiutil.DebugAssertions {
			panic("set_focus called more than once in a single frame")
		} else {
			slog.Warn(fmt.Sprintf("a11y: set_focus called more than once in a single frame; using last-wins (%v)", id))
		}
	}
	b.focus = Some(id)
}

func (b *a11yNodeBuilder) finalize() a11y.TreeUpdate {
	if gpuiutil.DebugAssertions {
		if len(b.idsStack) != 1 {
			panic(fmt.Sprintf("assertion `left == right` failed\n  left: %d\n right: %d", len(b.idsStack), 1))
		}
		if b.idsStack[0] != rootNodeID {
			panic(fmt.Sprintf("assertion `left == right` failed\n  left: %v\n right: %v", b.idsStack[0], rootNodeID))
		}
	}
	if len(b.idsStack) != 1 {
		slog.Error(fmt.Sprintf("a11y: Stack imbalance at end of frame: expected 1 (root), got %d. Some elements may have pushed without popping.", len(b.idsStack)))
	}
	for len(b.idsStack) > 0 {
		b.popAny()
	}

	b.resolveRelations()

	var focus a11y.NodeID
	if id, ok := b.activeDescendant.Get(); ok {
		if b.hasNode(id) {
			focus = id
		} else if gpuiutil.DebugAssertions {
			panic(fmt.Sprintf("active_descendant set to %v, which is not in the tree", id))
		} else {
			slog.Warn(fmt.Sprintf("active_descendant set to %v, which is not in the tree", id))
			focus = b.focus.UnwrapOr(rootNodeID)
		}
	} else {
		focus = b.focus.UnwrapOr(rootNodeID)
	}

	nodes := b.allNodes
	b.allNodes = nil
	update := a11y.TreeUpdate{
		Nodes:  nodes,
		Tree:   Some(a11y.NewTree(rootNodeID)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  focus,
	}
	if b.seenIDs != nil && len(nodes) > 0 {
		b.seenIDs[rootNodeID] = struct{}{}
	}
	return repairTreeUpdate(update, b.seenIDs)
}

func resolveAuthorIDs(selfID a11y.NodeID, ids []SharedString, authorMap map[string]a11y.NodeID) []a11y.NodeID {
	if len(ids) == 0 {
		return nil
	}
	resolved := make([]a11y.NodeID, 0, len(ids))
	for _, authorID := range ids {
		if authorID == "" {
			continue
		}
		targetID, ok := authorMap[string(authorID)]
		if !ok || targetID == selfID || slices.Contains(resolved, targetID) {
			continue
		}
		resolved = append(resolved, targetID)
	}
	return resolved
}

func (b *a11yNodeBuilder) resolveRelations() {
	if len(b.pendingRelations) == 0 && len(b.pendingTooltipLinks) == 0 {
		return
	}

	nodeIndexByID := make(map[a11y.NodeID]int, len(b.allNodes))
	for idx, entry := range b.allNodes {
		nodeIndexByID[entry.ID] = idx
	}

	if len(b.pendingRelations) > 0 {
		authorIDToNodeID := make(map[string]a11y.NodeID)
		for _, entry := range b.allNodes {
			authorID, ok := entry.Node.AuthorID()
			if !ok || authorID == "" {
				continue
			}
			if existing, dup := authorIDToNodeID[authorID]; dup {
				if existing != entry.ID {
					slog.Warn(fmt.Sprintf("a11y: duplicate AccessibilityID %q in frame; keeping %v and ignoring %v", authorID, existing, entry.ID))
				}
				continue
			}
			authorIDToNodeID[authorID] = entry.ID
		}

		for _, rel := range b.pendingRelations {
			idx, ok := nodeIndexByID[rel.nodeID]
			if !ok {
				continue
			}
			node := &b.allNodes[idx].Node
			if ids := resolveAuthorIDs(rel.nodeID, rel.describedBy, authorIDToNodeID); len(ids) > 0 {
				node.SetDescribedBy(ids)
			}
			if ids := resolveAuthorIDs(rel.nodeID, rel.labelledBy, authorIDToNodeID); len(ids) > 0 {
				node.SetLabelledBy(ids)
			}
			if ids := resolveAuthorIDs(rel.nodeID, rel.controls, authorIDToNodeID); len(ids) > 0 {
				node.SetControls(ids)
			}
			if ids := resolveAuthorIDs(rel.nodeID, rel.owns, authorIDToNodeID); len(ids) > 0 {
				node.SetOwns(ids)
			}
			if authorID, ok := rel.errorMessage.Get(); ok && authorID != "" {
				if targetID, ok := authorIDToNodeID[string(authorID)]; ok && targetID != rel.nodeID {
					node.SetErrorMessage(targetID)
				}
			}
		}
		clear(b.pendingRelations)
		b.pendingRelations = b.pendingRelations[:0]
	}

	if len(b.pendingTooltipLinks) > 0 {
		for _, link := range b.pendingTooltipLinks {
			triggerIdx, ok := nodeIndexByID[link.triggerNodeID]
			if !ok {
				continue
			}
			if _, ok := nodeIndexByID[link.tooltipNodeID]; !ok {
				continue
			}
			triggerNode := &b.allNodes[triggerIdx].Node
			if !slices.Contains(triggerNode.DescribedBy(), link.tooltipNodeID) {
				triggerNode.PushDescribedBy(link.tooltipNodeID)
			}
		}
		b.pendingTooltipLinks = b.pendingTooltipLinks[:0]
	}
}

func filterValidNodeIDs(ids []a11y.NodeID, contains func(a11y.NodeID) bool) ([]a11y.NodeID, bool) {
	if len(ids) == 0 {
		return nil, false
	}
	invalidCount := 0
	for _, id := range ids {
		if !contains(id) {
			invalidCount++
		}
	}
	if invalidCount == 0 {
		return ids, false
	}
	if invalidCount == len(ids) {
		return nil, true
	}
	valid := make([]a11y.NodeID, 0, len(ids)-invalidCount)
	for _, id := range ids {
		if contains(id) {
			valid = append(valid, id)
		}
	}
	return valid, true
}
func repairTreeUpdate(update a11y.TreeUpdate, nodeIDs map[a11y.NodeID]struct{}) a11y.TreeUpdate {
	if nodeIDs == nil {
		nodeIDs = make(map[a11y.NodeID]struct{}, len(update.Nodes))
		for _, entry := range update.Nodes {
			nodeIDs[entry.ID] = struct{}{}
		}
	}
	contains := func(id a11y.NodeID) bool {
		_, ok := nodeIDs[id]
		return ok
	}

	if !contains(update.Focus) {
		slog.Error(fmt.Sprintf("a11y: Focused node %v is not in the tree (%d nodes). Falling back to root. This is a bug in the a11y tree builder.", update.Focus, len(update.Nodes)))
		update.Focus = rootNodeID
	}

	for i := range update.Nodes {
		node := &update.Nodes[i].Node
		children := node.Children()
		invalidCount := 0
		for _, child := range children {
			if !contains(child) {
				invalidCount++
			}
		}
		if invalidCount > 0 {
			slog.Error(fmt.Sprintf("a11y: Node %v references %d children not present in the tree. Stripping invalid child references.", update.Nodes[i].ID, invalidCount))
			valid := make([]a11y.NodeID, 0, len(children)-invalidCount)
			for _, child := range children {
				if contains(child) {
					valid = append(valid, child)
				}
			}
			node.SetChildren(valid)
		}
		if valid, changed := filterValidNodeIDs(node.DescribedBy(), contains); changed {
			if len(valid) == 0 {
				node.ClearDescribedBy()
			} else {
				node.SetDescribedBy(valid)
			}
		}
		if valid, changed := filterValidNodeIDs(node.LabelledBy(), contains); changed {
			if len(valid) == 0 {
				node.ClearLabelledBy()
			} else {
				node.SetLabelledBy(valid)
			}
		}
		if valid, changed := filterValidNodeIDs(node.Controls(), contains); changed {
			if len(valid) == 0 {
				node.ClearControls()
			} else {
				node.SetControls(valid)
			}
		}
		if valid, changed := filterValidNodeIDs(node.Owns(), contains); changed {
			if len(valid) == 0 {
				node.ClearOwns()
			} else {
				node.SetOwns(valid)
			}
		}
		if errID, ok := node.ErrorMessage(); ok && !contains(errID) {
			node.ClearErrorMessage()
		}
	}
	return update
}
