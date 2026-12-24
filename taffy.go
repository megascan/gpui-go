package gpui

import (
	"fmt"
	"slices"
	"unsafe"

	"github.com/megascan/gpui-go/gpuiutil"
	"github.com/megascan/gpui-go/internal/taffy"
)

type measurer interface {
	measure(knownDimensions SizeOf[Option[Pixels]], availableSpace SizeOf[AvailableSpace], finalLayout bool, window *Window, cx *App) Size[Pixels]
}

type keyedMeasureFn[K any] func(key *K, knownDimensions SizeOf[Option[Pixels]], availableSpace SizeOf[AvailableSpace], finalLayout bool, window *Window, cx *App) Size[Pixels]

type keyedMeasure[K any] struct {
	key K
	fn  keyedMeasureFn[K]
}

func (m *keyedMeasure[K]) measure(knownDimensions SizeOf[Option[Pixels]], availableSpace SizeOf[AvailableSpace], finalLayout bool, window *Window, cx *App) Size[Pixels] {
	return m.fn(&m.key, knownDimensions, availableSpace, finalLayout, window, cx)
}

func replaceMeasureInPlace[K any](previous measurer, key K, reuse func(key, previous *K) bool, measure keyedMeasureFn[K]) (bool, bool) {
	prev, ok := previous.(*keyedMeasure[K])
	if !ok {
		return false, false
	}
	reused := reuse(&key, &prev.key)
	prev.key = key
	prev.fn = measure
	return reused, true
}

func boxMeasure[K any](key K, measure keyedMeasureFn[K]) measurer {
	return &keyedMeasure[K]{key: key, fn: measure}
}

// TaffyLayoutEngine lays out the element tree of a frame with taffy. Layout nodes are kept from
// one frame to the next, so taffy's layout cache can skip subtrees whose styles and children
// didn't change.
type TaffyLayoutEngine struct {
	taffy                    *taffy.TaffyTree[struct{}]
	contexts                 map[taffy.NodeID]measurer
	cache                    layoutCache
	layouts                  []absoluteLayout
	layoutGen                uint64
	layoutBoundsScratchSpace []LayoutID
}

type absoluteLayout struct {
	id          LayoutID
	boundsGen   uint64
	computedGen uint64
	bounds      Bounds[Pixels]
	outerOrigin Point[float32]
}

func (e *TaffyLayoutEngine) layoutSlot(id LayoutID) *absoluteLayout {
	idx := int(uint32(taffy.U64FromNodeID(id.id)))
	if idx >= len(e.layouts) {
		e.layouts = append(e.layouts, make([]absoluteLayout, idx+1-len(e.layouts))...)
	}
	slot := &e.layouts[idx]
	if slot.id != id {
		*slot = absoluteLayout{id: id}
	}
	return slot
}

func (e *TaffyLayoutEngine) cachedLayout(id LayoutID) (*absoluteLayout, bool) {
	idx := int(uint32(taffy.U64FromNodeID(id.id)))
	if idx >= len(e.layouts) {
		return nil, false
	}
	slot := &e.layouts[idx]
	if slot.id != id || slot.boundsGen != e.layoutGen {
		return nil, false
	}
	return slot, true
}

func (e *TaffyLayoutEngine) resetAbsoluteLayouts() {
	e.layoutGen++
}

type layoutScope struct {
	requested int
	nodes     []taffy.NodeID
}

type cachedNode struct {
	style     layoutStyle
	frame     uint64
	stretched bool
}

type layoutCache struct {
	scopes      map[pathHash]*layoutScope
	nodes       map[taffy.NodeID]*cachedNode
	freeNodes   []taffy.NodeID
	frame       uint64
	scaleFactor Option[float32]
}

func newLayoutCache() layoutCache {
	return layoutCache{
		scopes: make(map[pathHash]*layoutScope),
		nodes:  make(map[taffy.NodeID]*cachedNode),
	}
}

const expectMessage = "we should avoid taffy layout errors by construction if possible"

func expectTaffy(err error) {
	if err != nil {
		panic(fmt.Sprintf("%s: %v", expectMessage, err))
	}
}

// NewTaffyLayoutEngine creates a layout engine with taffy's rounding disabled.
func NewTaffyLayoutEngine() *TaffyLayoutEngine {
	tree := taffy.NewTaffyTree[struct{}]()
	tree.DisableRounding()
	return &TaffyLayoutEngine{
		taffy:                    tree,
		contexts:                 make(map[taffy.NodeID]measurer),
		cache:                    newLayoutCache(),
		layoutGen:                1,
		layoutBoundsScratchSpace: nil,
	}
}

func (e *TaffyLayoutEngine) clearLayoutCache() {
	e.taffy.Clear()
	clear(e.contexts)
	e.cache = newLayoutCache()
	e.resetAbsoluteLayouts()
}

func (e *TaffyLayoutEngine) clearIfScaleFactorChanged(scaleFactor float32) {
	if previous, ok := e.cache.scaleFactor.Get(); ok && previous != scaleFactor {
		e.clearLayoutCache()
	}
	e.cache.scaleFactor = Some(scaleFactor)
}

func (e *TaffyLayoutEngine) nodeCount() int {
	return e.taffy.TotalNodeCount()
}

// Clear ends the frame: nodes that weren't requested during it are evicted.
func (e *TaffyLayoutEngine) Clear() {
	e.cache.evictUnrequested(e.taffy, e.contexts)
	e.resetAbsoluteLayouts()
}

// RequestLayout adds a node with the given style and children to the layout tree, reusing the
// node requested at the same position under scope in the previous frame.
func (e *TaffyLayoutEngine) RequestLayout(scope pathHash, style *Style, remSize Pixels, scaleFactor float32, children []LayoutID) LayoutID {
	id := e.acquireNode(scope, style, remSize, scaleFactor, children)
	if _, ok := e.contexts[id]; ok {
		delete(e.contexts, id)
		expectTaffy(e.taffy.MarkDirty(id))
	}
	return LayoutID{id: id}
}

func (e *TaffyLayoutEngine) requestKeyedMeasure[K any](scope pathHash, style *Style, remSize Pixels, scaleFactor float32, key K, reuse func(key, previous *K) bool, measure keyedMeasureFn[K]) LayoutID {
	id := e.acquireNode(scope, style, remSize, scaleFactor, nil)
	reused := false
	if previous, ok := e.contexts[id]; ok {
		var replaced bool
		reused, replaced = replaceMeasureInPlace(previous, key, reuse, measure)
		if !replaced {
			e.contexts[id] = boxMeasure(key, measure)
		}
	} else {
		e.contexts[id] = boxMeasure(key, measure)
	}
	if !reused {
		expectTaffy(e.taffy.MarkDirty(id))
	}
	return LayoutID{id: id}
}

func (e *TaffyLayoutEngine) acquireNode(scope pathHash, style *Style, remSize Pixels, scaleFactor float32, children []LayoutID) taffy.NodeID {
	childIDs := layoutIDToTaffySlice(children)
	tree := e.taffy
	cache := &e.cache

	frame := cache.frame
	sc, ok := cache.scopes[scope]
	if !ok {
		sc = &layoutScope{}
		cache.scopes[scope] = sc
	}
	ordinal := sc.requested
	sc.requested++
	var id taffy.NodeID
	if ordinal < len(sc.nodes) {
		id = sc.nodes[ordinal]
		node := cache.nodes[id]
		if gpuiutil.DebugAssertions && node.frame == frame {
			panic("layout node requested twice in one frame")
		}
		if node.stretched || !node.style.matches(style, remSize, scaleFactor) {
			node.style = newLayoutStyle(style, remSize, scaleFactor)
			node.stretched = false
			taffyStyle := node.style.toTaffy()
			current, err := tree.Style(id)
			expectTaffy(err)
			if !taffyStyleEqual(current, &taffyStyle) {
				expectTaffy(tree.SetStyle(id, taffyStyle))
			}
		}
		if !childIDsEqual(tree, id, childIDs) {
			expectTaffy(tree.SetChildren(id, childIDs))
		}
	} else {
		ls := newLayoutStyle(style, remSize, scaleFactor)
		taffyStyle := ls.toTaffy()
		if n := len(cache.freeNodes); n > 0 {
			id = cache.freeNodes[n-1]
			cache.freeNodes = cache.freeNodes[:n-1]
			expectTaffy(tree.SetStyle(id, taffyStyle))
			node := cache.nodes[id]
			node.style = ls
			node.stretched = false
		} else {
			var err error
			id, err = tree.NewLeaf(taffyStyle)
			expectTaffy(err)
			cache.nodes[id] = &cachedNode{style: ls, frame: frame}
		}
		if len(childIDs) != 0 {
			expectTaffy(tree.SetChildren(id, childIDs))
		}
		sc.nodes = append(sc.nodes, id)
	}

	cache.nodes[id].frame = frame
	return id
}

func taffyStyleEqual(a, b *taffy.Style[string]) bool {
	if a.Display != b.Display ||
		a.ItemIsTable != b.ItemIsTable ||
		a.ItemIsReplaced != b.ItemIsReplaced ||
		a.ItemIsCompressibleReplaced != b.ItemIsCompressibleReplaced ||
		a.BoxSizing != b.BoxSizing ||
		a.Direction != b.Direction ||
		a.Overflow != b.Overflow ||
		a.ScrollbarWidth != b.ScrollbarWidth ||
		a.Contain != b.Contain ||
		a.Float != b.Float ||
		a.Clear != b.Clear ||
		a.Position != b.Position ||
		a.Inset != b.Inset ||
		a.Size != b.Size ||
		a.MinSize != b.MinSize ||
		a.MaxSize != b.MaxSize ||
		a.AspectRatio != b.AspectRatio ||
		a.Margin != b.Margin ||
		a.Padding != b.Padding ||
		a.Border != b.Border ||
		a.AlignItems != b.AlignItems ||
		a.AlignSelf != b.AlignSelf ||
		a.JustifyItems != b.JustifyItems ||
		a.JustifySelf != b.JustifySelf ||
		a.AlignContent != b.AlignContent ||
		a.JustifyContent != b.JustifyContent ||
		a.Gap != b.Gap ||
		a.TextAlign != b.TextAlign ||
		a.FlexDirection != b.FlexDirection ||
		a.FlexWrap != b.FlexWrap ||
		a.FlexBasis != b.FlexBasis ||
		a.FlexGrow != b.FlexGrow ||
		a.FlexShrink != b.FlexShrink ||
		a.GridAutoFlow != b.GridAutoFlow ||
		a.GridRow != b.GridRow ||
		a.GridColumn != b.GridColumn {
		return false
	}
	if !gridTemplateComponentsEqual(a.GridTemplateRows, b.GridTemplateRows) ||
		!gridTemplateComponentsEqual(a.GridTemplateColumns, b.GridTemplateColumns) ||
		!slices.Equal(a.GridAutoRows, b.GridAutoRows) ||
		!slices.Equal(a.GridAutoColumns, b.GridAutoColumns) ||
		!gridTemplateAreasEqual(a.GridTemplateAreas, b.GridTemplateAreas) ||
		!stringSlices2DEqual(a.GridTemplateColumnNames, b.GridTemplateColumnNames) ||
		!stringSlices2DEqual(a.GridTemplateRowNames, b.GridTemplateRowNames) {
		return false
	}
	return true
}

func gridTemplateComponentsEqual(a, b []taffy.GridTemplateComponent[string]) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Kind() != b[i].Kind() {
			return false
		}
		switch a[i].Kind() {
		case taffy.GridTemplateComponentKindSingle:
			if a[i].Single() != b[i].Single() {
				return false
			}
		case taffy.GridTemplateComponentKindRepeat:
			ra, rb := a[i].Repeat(), b[i].Repeat()
			if ra.Count != rb.Count || !slices.Equal(ra.Tracks, rb.Tracks) || !stringSlices2DEqual(ra.LineNames, rb.LineNames) {
				return false
			}
		}
	}
	return true
}

func gridTemplateAreasEqual(a, b Option[taffy.GridTemplateAreas[string]]) bool {
	av, aok := a.Get()
	bv, bok := b.Get()
	if aok != bok {
		return false
	}
	if !aok {
		return true
	}
	return av.RowCount == bv.RowCount && av.ColumnCount == bv.ColumnCount && slices.Equal(av.Areas, bv.Areas)
}

func stringSlices2DEqual(a, b [][]string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !slices.Equal(a[i], b[i]) {
			return false
		}
	}
	return true
}

func childIDsEqual(tree *taffy.TaffyTree[struct{}], id taffy.NodeID, children []taffy.NodeID) bool {
	if tree.ChildCount(id) != len(children) {
		return false
	}
	for i, child := range children {
		if tree.GetChildID(id, i) != child {
			return false
		}
	}
	return true
}

// StretchAutoSizeToFill treats any auto dimension of the node's style as filling size.
func (e *TaffyLayoutEngine) StretchAutoSizeToFill(id LayoutID, size Size[Pixels], scaleFactor float32) {
	style, err := e.taffy.Style(id.id)
	expectTaffy(err)
	stretchWidth := style.Size.Width.IsAuto()
	stretchHeight := style.Size.Height.IsAuto()
	if !stretchWidth && !stretchHeight {
		return
	}
	if node, ok := e.cache.nodes[id.id]; ok {
		node.stretched = true
	}
	cloned := *style
	if stretchWidth {
		cloned.Size.Width = taffy.DimensionLength(roundToDevicePixel(float32(size.Width), scaleFactor))
	}
	if stretchHeight {
		cloned.Size.Height = taffy.DimensionLength(roundToDevicePixel(float32(size.Height), scaleFactor))
	}
	expectTaffy(e.taffy.SetStyle(id.id, cloned))
}

func (e *TaffyLayoutEngine) countAllChildren(parent LayoutID) (uint32, error) {
	var count uint32
	children, err := e.taffy.Children(parent.id)
	if err != nil {
		return 0, err
	}
	for _, child := range children {
		count++
		n, err := e.countAllChildren(LayoutID{id: child})
		if err != nil {
			return 0, err
		}
		count += n
	}
	return count, nil
}

func (e *TaffyLayoutEngine) maxDepth(depth uint32, parent LayoutID) (uint32, error) {
	fmt.Printf("%v at depth %d has %d children\n", parent, depth, e.taffy.ChildCount(parent.id))

	var maxChildDepth uint32
	children, err := e.taffy.Children(parent.id)
	if err != nil {
		return 0, err
	}
	for _, child := range children {
		d, err := e.maxDepth(0, LayoutID{id: child})
		if err != nil {
			return 0, err
		}
		maxChildDepth = max(maxChildDepth, d)
	}
	return depth + 1 + maxChildDepth, nil
}

func (e *TaffyLayoutEngine) getEdges(parent LayoutID) ([][2]LayoutID, error) {
	var edges [][2]LayoutID
	children, err := e.taffy.Children(parent.id)
	if err != nil {
		return nil, err
	}
	for _, child := range children {
		edges = append(edges, [2]LayoutID{parent, {id: child}})
		sub, err := e.getEdges(LayoutID{id: child})
		if err != nil {
			return nil, err
		}
		edges = append(edges, sub...)
	}
	return edges, nil
}

// ComputeLayout computes the layout of id and its descendants within availableSpace.
func (e *TaffyLayoutEngine) ComputeLayout(id LayoutID, availableSpace SizeOf[AvailableSpace], window *Window, cx *App) {
	if parent, ok := e.taffy.Parent(id.id).Get(); ok {
		if node, ok := e.cache.nodes[parent]; !ok || node.frame != e.cache.frame {
			_, err := e.taffy.RemoveChild(parent, id.id)
			expectTaffy(err)
		}
	}

	if root := e.layoutSlot(id); root.computedGen == e.layoutGen {
		stack := e.layoutBoundsScratchSpace
		stack = append(stack, id)
		for len(stack) > 0 {
			id := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if slot, ok := e.cachedLayout(id); ok {
				slot.boundsGen = 0
			}
			children, err := e.taffy.Children(id.id)
			expectTaffy(err)
			for _, child := range children {
				stack = append(stack, LayoutID{id: child})
			}
		}
		e.layoutBoundsScratchSpace = stack[:0]
	} else {
		root.computedGen = e.layoutGen
	}

	scaleFactor := window.ScaleFactor()

	transform := func(v AvailableSpace) AvailableSpace {
		if pixels, ok := v.AsDefinite(); ok {
			return AvailableSpaceDefinite(Pixels(float32(pixels) * scaleFactor))
		}
		return v
	}
	availableSpace = NewSizeOf(transform(availableSpace.Width), transform(availableSpace.Height))

	err := e.taffy.ComputeLayoutWithMeasure(
		id.id,
		sizeAvailableSpaceToTaffy(availableSpace),
		func(input taffy.LayoutInput, nodeID taffy.NodeID, _ *struct{}, style *taffy.Style[string]) taffy.LayoutOutput {
			nodeContext := e.contexts[nodeID]
			return taffy.ComputeLeafLayout(
				input,
				style.Ref(),
				func(unsafe.Pointer, float32) float32 { return 0.0 },
				func(knownDimensions taffy.Size[Option[float32]], availableSpace taffy.Size[taffy.AvailableSpace]) taffy.Size[float32] {
					if nodeContext == nil {
						return taffy.Size[float32]{}
					}

					known := SizeOf[Option[Pixels]]{
						Width:  optionPixelsFromF32(knownDimensions.Width, scaleFactor),
						Height: optionPixelsFromF32(knownDimensions.Height, scaleFactor),
					}

					space := sizeAvailableSpaceFromTaffy(availableSpace)
					untransform := func(ev AvailableSpace) AvailableSpace {
						if pixels, ok := ev.AsDefinite(); ok {
							return AvailableSpaceDefinite(Pixels(float32(pixels) / scaleFactor))
						}
						return ev
					}
					space = NewSizeOf(untransform(space.Width), untransform(space.Height))

					finalLayout := input.RunMode == taffy.RunModePerformLayout
					measuredSize := nodeContext.measure(known, space, finalLayout, window, cx)
					snapped := snapMeasuredSizeToDevicePixels(measuredSize, scaleFactor)
					return taffy.Size[float32]{Width: snapped.Width, Height: snapped.Height}
				},
			)
		},
	)
	expectTaffy(err)
}

func optionPixelsFromF32(v Option[float32], scaleFactor float32) Option[Pixels] {
	if e, ok := v.Get(); ok {
		return Some(Pixels(e / scaleFactor))
	}
	return None[Pixels]()
}

// LayoutBounds returns the bounds of id relative to the window, snapped to device pixels.
func (e *TaffyLayoutEngine) LayoutBounds(id LayoutID, scaleFactor float32) Bounds[Pixels] {
	if slot, ok := e.cachedLayout(id); ok {
		return slot.bounds
	}

	layout, err := e.taffy.Layout(id.id)
	expectTaffy(err)
	layoutLocation := layout.Location
	layoutSize := layout.Size
	parent := e.taffy.Parent(id.id)

	var absoluteOuterOrigin Point[float32]
	if parentNode, ok := parent.Get(); ok {
		parentID := LayoutID{id: parentNode}
		e.LayoutBounds(parentID, scaleFactor)
		parentSlot, ok := e.cachedLayout(parentID)
		if !ok {
			panic("parent absolute outer origin should be cached")
		}
		absoluteOuterOrigin = parentSlot.outerOrigin.Add(pointFromTaffy(layoutLocation))
	} else {
		absoluteOuterOrigin = pointFromTaffy(layoutLocation)
	}

	absoluteFar := absoluteOuterOrigin.Add(Point[float32]{X: layoutSize.Width, Y: layoutSize.Height})
	snappedBounds := BoundsFromCorners(
		absoluteOuterOrigin.Map(roundHalfTowardZero),
		absoluteFar.Map(roundHalfTowardZero),
	)

	bounds := snappedBounds.Div(scaleFactor).Map(func(v float32) Pixels { return Pixels(v) })
	slot := e.layoutSlot(id)
	slot.boundsGen = e.layoutGen
	slot.bounds = bounds
	slot.outerOrigin = absoluteOuterOrigin
	return bounds
}

func (c *layoutCache) evictUnrequested(tree *taffy.TaffyTree[struct{}], contexts map[taffy.NodeID]measurer) {
	for _, id := range c.freeNodes {
		delete(c.nodes, id)
		_, err := tree.Remove(id)
		expectTaffy(err)
	}
	c.freeNodes = c.freeNodes[:0]

	for hash, sc := range c.scopes {
		requested := sc.requested
		sc.requested = 0
		c.freeNodes = append(c.freeNodes, sc.nodes[requested:]...)
		clear(sc.nodes[requested:])
		sc.nodes = sc.nodes[:requested]
		if requested == 0 {
			delete(c.scopes, hash)
		}
	}

	for _, id := range c.freeNodes {
		delete(contexts, id)
		if tree.ChildCount(id) > 0 {
			expectTaffy(tree.SetChildren(id, nil))
		}
	}
	if gpuiutil.DebugAssertions {
		for _, id := range c.freeNodes {
			if tree.Parent(id).IsSome() {
				panic("assertion failed: self.free_nodes.iter().all(|&id| taffy.parent(id).is_none())")
			}
		}
	}
	c.frame++
}

// LayoutID is a unique identifier for a layout node, generated when requesting a layout from taffy.
type LayoutID struct {
	id taffy.NodeID
}

func layoutIDToTaffySlice(nodeIDs []LayoutID) []taffy.NodeID {
	if len(nodeIDs) == 0 {
		return nil
	}
	return unsafe.Slice((*taffy.NodeID)(unsafe.Pointer(unsafe.SliceData(nodeIDs))), len(nodeIDs))
}

// Hash feeds the node id to h as upstream's Hash impl does.
func (id LayoutID) Hash(h *FxHasher) {
	h.WriteU64(taffy.U64FromNodeID(id.id))
}

// String formats the id like upstream's Debug impl.
func (id LayoutID) String() string {
	return fmt.Sprintf("LayoutId(%v)", id.id)
}

func snapMeasuredSizeToDevicePixels(size Size[Pixels], scaleFactor float32) Size[float32] {
	return Size[float32]{
		Width:  ceilToDevicePixel(max(float32(size.Width), 0.0), scaleFactor),
		Height: ceilToDevicePixel(max(float32(size.Height), 0.0), scaleFactor),
	}
}

func borderWidthsToTaffy(widths *EdgesOf[AbsoluteLength], remSize Pixels, scaleFactor float32) taffy.Rect[taffy.LengthPercentage] {
	snap := func(w *AbsoluteLength) taffy.LengthPercentage {
		return taffy.LengthPercentageLength(roundStrokeToDevicePixel(float32(w.ToPixels(remSize)), scaleFactor))
	}
	return taffy.Rect[taffy.LengthPercentage]{
		Top:    snap(&widths.Top),
		Right:  snap(&widths.Right),
		Bottom: snap(&widths.Bottom),
		Left:   snap(&widths.Left),
	}
}

type layoutStyle struct {
	remSize        Pixels
	scaleFactor    float32
	display        Display
	overflow       PointOf[Overflow]
	scrollbarWidth AbsoluteLength
	position       Position
	inset          EdgesOf[Length]
	size           SizeOf[Length]
	minSize        SizeOf[Length]
	maxSize        SizeOf[Length]
	aspectRatio    Option[float32]
	margin         EdgesOf[Length]
	padding        EdgesOf[DefiniteLength]
	borderWidths   EdgesOf[AbsoluteLength]
	alignItems     Option[AlignItems]
	alignSelf      Option[AlignSelf]
	alignContent   Option[AlignContent]
	justifyContent Option[JustifyContent]
	gap            SizeOf[DefiniteLength]
	flexDirection  FlexDirection
	flexWrap       FlexWrap
	flexBasis      Length
	flexGrow       float32
	flexShrink     float32
	gridRows       Option[GridTemplate]
	gridCols       Option[GridTemplate]
	gridLocation   Option[GridLocation]
}

func newLayoutStyle(style *Style, remSize Pixels, scaleFactor float32) layoutStyle {
	return layoutStyle{
		remSize:        remSize,
		scaleFactor:    scaleFactor,
		display:        style.Display,
		overflow:       style.Overflow,
		scrollbarWidth: style.ScrollbarWidth,
		position:       style.Position,
		inset:          style.Inset,
		size:           style.Size,
		minSize:        style.MinSize,
		maxSize:        style.MaxSize,
		aspectRatio:    style.AspectRatio,
		margin:         style.Margin,
		padding:        style.Padding,
		borderWidths:   style.BorderWidths,
		alignItems:     style.AlignItems,
		alignSelf:      style.AlignSelf,
		alignContent:   style.AlignContent,
		justifyContent: style.JustifyContent,
		gap:            style.Gap,
		flexDirection:  style.FlexDirection,
		flexWrap:       style.FlexWrap,
		flexBasis:      style.FlexBasis,
		flexGrow:       style.FlexGrow,
		flexShrink:     style.FlexShrink,
		gridRows:       style.GridRows,
		gridCols:       style.GridCols,
		gridLocation:   style.GridLocation,
	}
}

func (l *layoutStyle) matches(style *Style, remSize Pixels, scaleFactor float32) bool {
	return *l == newLayoutStyle(style, remSize, scaleFactor)
}

func (l *layoutStyle) toTaffy() taffy.Style[string] {
	s := l
	remSize, scaleFactor := l.remSize, l.scaleFactor
	toGridLine := func(placement GridPlacementRange) taffy.Line[taffy.GridPlacement[string]] {
		return taffy.Line[taffy.GridPlacement[string]]{
			Start: gridPlacementToTaffy(placement.Start),
			End:   gridPlacementToTaffy(placement.End),
		}
	}

	toGridRepeat := func(unit Option[GridTemplate]) []taffy.GridTemplateComponent[string] {
		template, ok := unit.Get()
		if !ok {
			return nil
		}
		switch template.MinSize {
		case GridTemplateMinSizeMinContent:
			return []taffy.GridTemplateComponent[string]{taffy.Repeat[string](
				template.Repeat,
				[]taffy.TrackSizingFunction{taffy.Minmax[taffy.TrackSizingFunction](taffy.MinContent[taffy.MinTrackSizingFunction](), taffy.Fr[taffy.MaxTrackSizingFunction](1.0))},
			)}
		case GridTemplateMinSizeMaxContent:
			return []taffy.GridTemplateComponent[string]{taffy.Repeat[string](
				template.Repeat,
				[]taffy.TrackSizingFunction{taffy.Minmax[taffy.TrackSizingFunction](taffy.Length[taffy.MinTrackSizingFunction](0.0), taffy.MaxContent[taffy.MaxTrackSizingFunction]())},
			)}
		default:
			return []taffy.GridTemplateComponent[string]{taffy.Repeat[string](
				template.Repeat,
				[]taffy.TrackSizingFunction{taffy.Minmax[taffy.TrackSizingFunction](taffy.Length[taffy.MinTrackSizingFunction](0.0), taffy.Fr[taffy.MaxTrackSizingFunction](1.0))},
			)}
		}
	}

	t := taffy.StyleDefault[string]()
	t.Display = displayToTaffy(s.display)
	t.Overflow = taffy.Point[taffy.Overflow]{X: overflowToTaffy(s.overflow.X), Y: overflowToTaffy(s.overflow.Y)}
	t.ScrollbarWidth = absoluteLengthToTaffy(s.scrollbarWidth, remSize, scaleFactor)
	t.Position = positionToTaffy(s.position)
	t.Inset = edgesLengthToTaffy(s.inset, remSize, scaleFactor)
	t.Size = taffy.Size[taffy.Dimension]{
		Width:  lengthToTaffyDimension(s.size.Width, remSize, scaleFactor),
		Height: lengthToTaffyDimension(s.size.Height, remSize, scaleFactor),
	}
	t.MinSize = sizeLengthToTaffy(s.minSize, remSize, scaleFactor)
	t.MaxSize = sizeLengthToTaffy(s.maxSize, remSize, scaleFactor)
	t.AspectRatio = s.aspectRatio
	t.Margin = edgesLengthToTaffy(s.margin, remSize, scaleFactor)
	t.Padding = taffy.Rect[taffy.LengthPercentage]{
		Top:    definiteLengthToTaffyLengthPercentage(s.padding.Top, remSize, scaleFactor),
		Right:  definiteLengthToTaffyLengthPercentage(s.padding.Right, remSize, scaleFactor),
		Bottom: definiteLengthToTaffyLengthPercentage(s.padding.Bottom, remSize, scaleFactor),
		Left:   definiteLengthToTaffyLengthPercentage(s.padding.Left, remSize, scaleFactor),
	}
	t.Border = borderWidthsToTaffy(&s.borderWidths, remSize, scaleFactor)
	t.AlignItems = taffy.AlignItemsDefault
	if v, ok := s.alignItems.Get(); ok {
		t.AlignItems = alignItemsToTaffy(v)
	}
	t.AlignSelf = None[taffy.AlignSelf]()
	if v, ok := s.alignSelf.Get(); ok {
		t.AlignSelf = Some(alignItemsToTaffy(v))
	}
	t.AlignContent = taffy.AlignContentDefault
	if v, ok := s.alignContent.Get(); ok {
		t.AlignContent = alignContentToTaffy(v)
	}
	t.JustifyContent = taffy.AlignContentDefault
	if v, ok := s.justifyContent.Get(); ok {
		t.JustifyContent = alignContentToTaffy(v)
	}
	t.Gap = taffy.Size[taffy.LengthPercentage]{
		Width:  definiteLengthToTaffyLengthPercentage(s.gap.Width, remSize, scaleFactor),
		Height: definiteLengthToTaffyLengthPercentage(s.gap.Height, remSize, scaleFactor),
	}
	t.FlexDirection = flexDirectionToTaffy(s.flexDirection)
	t.FlexWrap = flexWrapToTaffy(s.flexWrap)
	t.FlexBasis = lengthToTaffyDimension(s.flexBasis, remSize, scaleFactor)
	t.FlexGrow = s.flexGrow
	t.FlexShrink = s.flexShrink
	t.GridTemplateRows = toGridRepeat(s.gridRows)
	t.GridTemplateColumns = toGridRepeat(s.gridCols)
	t.GridRow = taffy.Line[taffy.GridPlacement[string]]{}
	t.GridColumn = taffy.Line[taffy.GridPlacement[string]]{}
	if location, ok := s.gridLocation.Get(); ok {
		t.GridRow = toGridLine(location.Row)
		t.GridColumn = toGridLine(location.Column)
	}
	return t
}

func absoluteLengthToTaffy(a AbsoluteLength, remSize Pixels, scaleFactor float32) float32 {
	return roundToDevicePixel(float32(a.ToPixels(remSize)), scaleFactor)
}

func lengthToTaffyLengthPercentageAuto(l Length, remSize Pixels, scaleFactor float32) taffy.LengthPercentageAuto {
	if length, ok := l.AsDefinite(); ok {
		return definiteLengthToTaffyLengthPercentageAuto(length, remSize, scaleFactor)
	}
	return taffy.LengthPercentageAutoAuto()
}

func lengthToTaffyDimension(l Length, remSize Pixels, scaleFactor float32) taffy.Dimension {
	if length, ok := l.AsDefinite(); ok {
		return definiteLengthToTaffyDimension(length, remSize, scaleFactor)
	}
	return taffy.DimensionAuto()
}

func definiteLengthToTaffyLengthPercentage(d DefiniteLength, remSize Pixels, scaleFactor float32) taffy.LengthPercentage {
	if fraction, ok := d.AsFraction(); ok {
		return taffy.LengthPercentagePercent(fraction)
	}
	length, _ := d.AsAbsolute()
	return taffy.LengthPercentageLength(absoluteLengthToTaffy(length, remSize, scaleFactor))
}

func definiteLengthToTaffyLengthPercentageAuto(d DefiniteLength, remSize Pixels, scaleFactor float32) taffy.LengthPercentageAuto {
	if fraction, ok := d.AsFraction(); ok {
		return taffy.LengthPercentageAutoPercent(fraction)
	}
	length, _ := d.AsAbsolute()
	return taffy.LengthPercentageAutoLength(absoluteLengthToTaffy(length, remSize, scaleFactor))
}

func definiteLengthToTaffyDimension(d DefiniteLength, remSize Pixels, scaleFactor float32) taffy.Dimension {
	if fraction, ok := d.AsFraction(); ok {
		return taffy.DimensionPercent(fraction)
	}
	length, _ := d.AsAbsolute()
	return taffy.DimensionLength(absoluteLengthToTaffy(length, remSize, scaleFactor))
}

func sizeLengthToTaffy(s SizeOf[Length], remSize Pixels, scaleFactor float32) taffy.Size[taffy.LengthPercentageAuto] {
	return taffy.Size[taffy.LengthPercentageAuto]{
		Width:  lengthToTaffyLengthPercentageAuto(s.Width, remSize, scaleFactor),
		Height: lengthToTaffyLengthPercentageAuto(s.Height, remSize, scaleFactor),
	}
}

func edgesLengthToTaffy(e EdgesOf[Length], remSize Pixels, scaleFactor float32) taffy.Rect[taffy.LengthPercentageAuto] {
	return taffy.Rect[taffy.LengthPercentageAuto]{
		Top:    lengthToTaffyLengthPercentageAuto(e.Top, remSize, scaleFactor),
		Right:  lengthToTaffyLengthPercentageAuto(e.Right, remSize, scaleFactor),
		Bottom: lengthToTaffyLengthPercentageAuto(e.Bottom, remSize, scaleFactor),
		Left:   lengthToTaffyLengthPercentageAuto(e.Left, remSize, scaleFactor),
	}
}

func pointFromTaffy[T Number](point taffy.Point[T]) Point[T] {
	return Point[T]{X: point.X, Y: point.Y}
}

func pointToTaffy[T Number](point Point[T]) taffy.Point[T] {
	return taffy.Point[T]{X: point.X, Y: point.Y}
}

func sizeFromTaffy[T Number](size taffy.Size[T]) Size[T] {
	return Size[T]{Width: size.Width, Height: size.Height}
}

func sizeToTaffy[T Number](size Size[T]) taffy.Size[T] {
	return taffy.Size[T]{Width: size.Width, Height: size.Height}
}

// AvailableSpace is the space available for an element to be laid out in. The zero value is
// AvailableSpaceMinContent, upstream's default.
type AvailableSpace struct {
	kind     availableSpaceKind
	definite Pixels
}

type availableSpaceKind uint8

const (
	availableSpaceMinContent availableSpaceKind = iota
	availableSpaceDefinite
	availableSpaceMaxContent
)

// AvailableSpaceDefinite is the Definite variant: the specified number of pixels.
func AvailableSpaceDefinite(pixels Pixels) AvailableSpace {
	return AvailableSpace{kind: availableSpaceDefinite, definite: pixels}
}

// AvailableSpaceMinContent is the MinContent variant: layout under a min-content constraint.
func AvailableSpaceMinContent() AvailableSpace {
	return AvailableSpace{kind: availableSpaceMinContent}
}

// AvailableSpaceMaxContent is the MaxContent variant: layout under a max-content constraint.
func AvailableSpaceMaxContent() AvailableSpace {
	return AvailableSpace{kind: availableSpaceMaxContent}
}

// AsDefinite returns the pixels when a is the Definite variant.
func (a AvailableSpace) AsDefinite() (Pixels, bool) {
	return a.definite, a.kind == availableSpaceDefinite
}

// IsMinContent reports whether a is the MinContent variant.
func (a AvailableSpace) IsMinContent() bool {
	return a.kind == availableSpaceMinContent
}

// IsMaxContent reports whether a is the MaxContent variant.
func (a AvailableSpace) IsMaxContent() bool {
	return a.kind == availableSpaceMaxContent
}

// String formats the value like upstream's Debug impl.
func (a AvailableSpace) String() string {
	switch a.kind {
	case availableSpaceDefinite:
		return fmt.Sprintf("Definite(%v)", a.definite)
	case availableSpaceMaxContent:
		return "MaxContent"
	}
	return "MinContent"
}

// AvailableSpaceMinSize returns a size with both dimensions set to AvailableSpaceMinContent.
func AvailableSpaceMinSize() SizeOf[AvailableSpace] {
	return SizeOf[AvailableSpace]{
		Width:  AvailableSpaceMinContent(),
		Height: AvailableSpaceMinContent(),
	}
}

// SizeAvailableSpaceFromPixels converts a size in pixels into a definite available space.
func SizeAvailableSpaceFromPixels(size Size[Pixels]) SizeOf[AvailableSpace] {
	return SizeOf[AvailableSpace]{
		Width:  AvailableSpaceDefinite(size.Width),
		Height: AvailableSpaceDefinite(size.Height),
	}
}

func availableSpaceToTaffy(space AvailableSpace) taffy.AvailableSpace {
	switch space.kind {
	case availableSpaceDefinite:
		return taffy.AvailableSpaceDefinite(float32(space.definite))
	case availableSpaceMaxContent:
		return taffy.AvailableSpaceMaxContent
	}
	return taffy.AvailableSpaceMinContent
}

func availableSpaceFromTaffy(space taffy.AvailableSpace) AvailableSpace {
	switch space.Kind() {
	case taffy.AvailableSpaceKindDefinite:
		return AvailableSpaceDefinite(Pixels(space.Unwrap()))
	case taffy.AvailableSpaceKindMaxContent:
		return AvailableSpaceMaxContent()
	}
	return AvailableSpaceMinContent()
}

func sizeAvailableSpaceToTaffy(size SizeOf[AvailableSpace]) taffy.Size[taffy.AvailableSpace] {
	return taffy.Size[taffy.AvailableSpace]{Width: availableSpaceToTaffy(size.Width), Height: availableSpaceToTaffy(size.Height)}
}

func sizeAvailableSpaceFromTaffy(size taffy.Size[taffy.AvailableSpace]) SizeOf[AvailableSpace] {
	return SizeOf[AvailableSpace]{Width: availableSpaceFromTaffy(size.Width), Height: availableSpaceFromTaffy(size.Height)}
}

func alignItemsToTaffy(value AlignItems) taffy.AlignItems {
	switch value {
	case AlignItemsStart:
		return taffy.AlignItemsStart
	case AlignItemsEnd:
		return taffy.AlignItemsEnd
	case AlignItemsFlexStart:
		return taffy.AlignItemsFlexStart
	case AlignItemsFlexEnd:
		return taffy.AlignItemsFlexEnd
	case AlignItemsCenter:
		return taffy.AlignItemsCenter
	case AlignItemsBaseline:
		return taffy.AlignItemsBaseline
	case AlignItemsStretch:
		return taffy.AlignItemsStretch
	}
	panic(fmt.Sprintf("gpui: invalid AlignItems %d", value))
}

func alignContentToTaffy(value AlignContent) taffy.AlignContent {
	switch value {
	case AlignContentStart:
		return taffy.AlignContentStart
	case AlignContentEnd:
		return taffy.AlignContentEnd
	case AlignContentFlexStart:
		return taffy.AlignContentFlexStart
	case AlignContentFlexEnd:
		return taffy.AlignContentFlexEnd
	case AlignContentCenter:
		return taffy.AlignContentCenter
	case AlignContentStretch:
		return taffy.AlignContentStretch
	case AlignContentSpaceBetween:
		return taffy.AlignContentSpaceBetween
	case AlignContentSpaceEvenly:
		return taffy.AlignContentSpaceEvenly
	case AlignContentSpaceAround:
		return taffy.AlignContentSpaceAround
	}
	panic(fmt.Sprintf("gpui: invalid AlignContent %d", value))
}

func displayToTaffy(value Display) taffy.Display {
	switch value {
	case DisplayBlock:
		return taffy.DisplayBlock
	case DisplayFlex:
		return taffy.DisplayFlex
	case DisplayGrid:
		return taffy.DisplayGrid
	case DisplayNone:
		return taffy.DisplayNone
	}
	panic(fmt.Sprintf("gpui: invalid Display %d", value))
}

func flexWrapToTaffy(value FlexWrap) taffy.FlexWrap {
	switch value {
	case FlexWrapNoWrap:
		return taffy.FlexWrapNoWrap
	case FlexWrapWrap:
		return taffy.FlexWrapWrap
	case FlexWrapWrapReverse:
		return taffy.FlexWrapWrapReverse
	}
	panic(fmt.Sprintf("gpui: invalid FlexWrap %d", value))
}

func flexDirectionToTaffy(value FlexDirection) taffy.FlexDirection {
	switch value {
	case FlexDirectionRow:
		return taffy.FlexDirectionRow
	case FlexDirectionColumn:
		return taffy.FlexDirectionColumn
	case FlexDirectionRowReverse:
		return taffy.FlexDirectionRowReverse
	case FlexDirectionColumnReverse:
		return taffy.FlexDirectionColumnReverse
	}
	panic(fmt.Sprintf("gpui: invalid FlexDirection %d", value))
}

func overflowToTaffy(value Overflow) taffy.Overflow {
	switch value {
	case OverflowVisible:
		return taffy.OverflowVisible
	case OverflowClip:
		return taffy.OverflowClip
	case OverflowHidden:
		return taffy.OverflowHidden
	case OverflowScroll:
		return taffy.OverflowScroll
	}
	panic(fmt.Sprintf("gpui: invalid Overflow %d", value))
}

func positionToTaffy(value Position) taffy.Position {
	switch value {
	case PositionRelative:
		return taffy.PositionRelative
	case PositionAbsolute:
		return taffy.PositionAbsolute
	}
	panic(fmt.Sprintf("gpui: invalid Position %d", value))
}

func gridPlacementToTaffy(placement GridPlacement) taffy.GridPlacement[string] {
	if index, ok := placement.AsLine(); ok {
		return taffy.GridPlacement[string]{}.FromLineIndex(index)
	}
	if span, ok := placement.AsSpan(); ok {
		return taffy.GridPlacement[string]{}.FromSpan(span)
	}
	return taffy.GridPlacementAuto[string]()
}
