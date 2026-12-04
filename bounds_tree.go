package gpui

const boundsTreeMaxChildren = 12

type boundsTree[U Number] struct {
	nodes       []boundsTreeNode[U]
	children    []boundsTreeNodeChildren
	root        Option[int32]
	maxLeaf     Option[int32]
	insertPath  []int32
	searchStack []int32
}

type boundsTreeNode[U Number] struct {
	bounds   nodeBounds[U]
	maxKey   boundsTreeKey
	children int32
}

func (n *boundsTreeNode[U]) leaf() bool { return n.children < 0 }

type nodeBounds[U Number] struct {
	minX U
	minY U
	maxX U
	maxY U
}

func nodeBoundsFromBounds[U Number](bounds Bounds[U]) nodeBounds[U] {
	return nodeBounds[U]{
		minX: bounds.Origin.X,
		minY: bounds.Origin.Y,
		maxX: bounds.Origin.X + bounds.Size.Width,
		maxY: bounds.Origin.Y + bounds.Size.Height,
	}
}

func (b *nodeBounds[U]) intersects(other *nodeBounds[U]) bool {
	return b.minX < other.maxX &&
		b.maxX > other.minX &&
		b.minY < other.maxY &&
		b.maxY > other.minY
}

func (b *nodeBounds[U]) union(other *nodeBounds[U]) nodeBounds[U] {
	return nodeBounds[U]{
		minX: boundsMinValue(b.minX, other.minX),
		minY: boundsMinValue(b.minY, other.minY),
		maxX: boundsMaxValue(b.maxX, other.maxX),
		maxY: boundsMaxValue(b.maxY, other.maxY),
	}
}

func (b nodeBounds[U]) halfPerimeter() U {
	return (b.maxX - b.minX) + (b.maxY - b.minY)
}

func boundsMinValue[U Number](a, b U) U {
	switch {
	case a > b:
		return b
	case a <= b:
		return a
	case a == a:
		return a
	}
	return b
}

func boundsMaxValue[U Number](a, b U) U {
	switch {
	case a < b:
		return b
	case a >= b:
		return a
	case a == a:
		return a
	}
	return b
}

type boundsTreeKey struct {
	ordering uint32
	kind     primitiveKind
}

func (k boundsTreeKey) cmp(other boundsTreeKey) int {
	switch {
	case k.ordering < other.ordering:
		return -1
	case k.ordering > other.ordering:
		return 1
	case k.kind < other.kind:
		return -1
	case k.kind > other.kind:
		return 1
	}
	return 0
}

func (k boundsTreeKey) less(other boundsTreeKey) bool { return k.cmp(other) < 0 }

func maxBoundsTreeKey(a, b boundsTreeKey) boundsTreeKey {
	if b.cmp(a) >= 0 {
		return b
	}
	return a
}

type boundsTreeNodeChildren struct {
	indices [boundsTreeMaxChildren]int32
	len     uint8
}

func (c *boundsTreeNodeChildren) push(index int32) {
	c.indices[c.len] = index
	c.len++
}

func (c *boundsTreeNodeChildren) length() int { return int(c.len) }

func (c *boundsTreeNodeChildren) asSlice() []int32 { return c.indices[:c.len] }

func (t *boundsTree[U]) clear() {
	t.nodes = t.nodes[:0]
	t.children = t.children[:0]
	t.root = None[int32]()
	t.maxLeaf = None[int32]()
	t.insertPath = t.insertPath[:0]
	t.searchStack = t.searchStack[:0]
}

func (t *boundsTree[U]) insert(bounds Bounds[U], kind primitiveKind, maxSharedKind primitiveKind) uint32 {
	newBounds := nodeBoundsFromBounds(bounds)
	var ordering uint32
	maxKey, found := t.findMaxKey(&newBounds)
	switch {
	case !found:
		ordering = 1
	case maxKey.kind <= maxSharedKind:
		ordering = maxKey.ordering
	default:
		ordering = maxKey.ordering + 1
	}
	key := boundsTreeKey{ordering: ordering, kind: kind}

	newLeafIdx := t.insertLeaf(newBounds, key)

	if oldIdx, ok := t.maxLeaf.Get(); !ok {
		t.maxLeaf = Some(newLeafIdx)
	} else if t.nodes[oldIdx].maxKey.less(key) {
		t.maxLeaf = Some(newLeafIdx)
	}

	return ordering
}

func (t *boundsTree[U]) findMaxKey(query *nodeBounds[U]) (boundsTreeKey, bool) {
	rootIdx, ok := t.root.Get()
	if !ok {
		return boundsTreeKey{}, false
	}

	if maxIdx, ok := t.maxLeaf.Get(); ok {
		maxNode := &t.nodes[maxIdx]
		if query.intersects(&maxNode.bounds) {
			return maxNode.maxKey, true
		}
	}

	t.searchStack = append(t.searchStack[:0], rootIdx)

	var maxFound boundsTreeKey
	hasMax := false

	for len(t.searchStack) > 0 {
		nodeIdx := t.searchStack[len(t.searchStack)-1]
		t.searchStack = t.searchStack[:len(t.searchStack)-1]
		node := &t.nodes[nodeIdx]

		if hasMax && node.maxKey.cmp(maxFound) <= 0 {
			continue
		}

		if !query.intersects(&node.bounds) {
			continue
		}

		if node.leaf() {
			if !hasMax || node.maxKey.cmp(maxFound) > 0 {
				maxFound = node.maxKey
				hasMax = true
			}
		} else {
			for _, childIdx := range t.children[node.children].asSlice() {
				if !hasMax || t.nodes[childIdx].maxKey.cmp(maxFound) > 0 {
					t.searchStack = append(t.searchStack, childIdx)
				}
			}
		}
	}

	return maxFound, hasMax
}

func (t *boundsTree[U]) pushInternal(bounds nodeBounds[U], maxKey boundsTreeKey, children boundsTreeNodeChildren) int32 {
	t.children = append(t.children, children)
	t.nodes = append(t.nodes, boundsTreeNode[U]{bounds: bounds, maxKey: maxKey, children: int32(len(t.children) - 1)})
	return int32(len(t.nodes) - 1)
}

func (t *boundsTree[U]) insertLeaf(bounds nodeBounds[U], key boundsTreeKey) int32 {
	newLeafIdx := int32(len(t.nodes))
	t.nodes = append(t.nodes, boundsTreeNode[U]{
		bounds:   bounds,
		maxKey:   key,
		children: -1,
	})

	rootIdx, ok := t.root.Get()
	if !ok {
		t.root = Some(newLeafIdx)
		return newLeafIdx
	}

	if t.nodes[rootIdx].leaf() {
		rootBounds := t.nodes[rootIdx].bounds
		rootKey := t.nodes[rootIdx].maxKey

		var children boundsTreeNodeChildren
		if key.cmp(rootKey) > 0 {
			children.push(rootIdx)
			children.push(newLeafIdx)
		} else {
			children.push(newLeafIdx)
			children.push(rootIdx)
		}

		newRootIdx := t.pushInternal(rootBounds.union(&bounds), maxBoundsTreeKey(rootKey, key), children)
		t.root = Some(newRootIdx)
		return newLeafIdx
	}

	t.insertPath = t.insertPath[:0]
	currentIdx := rootIdx

	for {
		current := &t.nodes[currentIdx]
		if current.leaf() {
			panic("internal error: entered unreachable code: Should only traverse internal nodes")
		}
		children := t.children[current.children].asSlice()

		t.insertPath = append(t.insertPath, currentIdx)

		bestChildIdx := children[0]
		bestChildPos := 0
		bestCost := bounds.union(&t.nodes[bestChildIdx].bounds).halfPerimeter()

		for pos := 1; pos < len(children); pos++ {
			childIdx := children[pos]
			cost := bounds.union(&t.nodes[childIdx].bounds).halfPerimeter()
			if cost < bestCost {
				bestCost = cost
				bestChildIdx = childIdx
				bestChildPos = pos
			}
		}

		if t.nodes[bestChildIdx].leaf() {
			if t.children[current.children].length() < boundsTreeMaxChildren {
				node := &t.nodes[currentIdx]
				c := &t.children[node.children]
				c.push(newLeafIdx)
				if key.cmp(node.maxKey) <= 0 {
					last := c.length() - 1
					c.indices[last-1], c.indices[last] = c.indices[last], c.indices[last-1]
				}

				node.bounds = node.bounds.union(&bounds)
				node.maxKey = maxBoundsTreeKey(node.maxKey, key)
				break
			}
			siblingBounds := t.nodes[bestChildIdx].bounds
			siblingKey := t.nodes[bestChildIdx].maxKey

			var newChildren boundsTreeNodeChildren
			if key.cmp(siblingKey) > 0 {
				newChildren.push(bestChildIdx)
				newChildren.push(newLeafIdx)
			} else {
				newChildren.push(newLeafIdx)
				newChildren.push(bestChildIdx)
			}

			newInternalMaxKey := maxBoundsTreeKey(siblingKey, key)
			newInternalIdx := t.pushInternal(siblingBounds.union(&bounds), newInternalMaxKey, newChildren)

			parent := &t.nodes[currentIdx]
			c := &t.children[parent.children]
			childrenLen := c.length()

			c.indices[bestChildPos] = newInternalIdx

			if newInternalMaxKey.cmp(parent.maxKey) > 0 {
				c.indices[bestChildPos], c.indices[childrenLen-1] = c.indices[childrenLen-1], c.indices[bestChildPos]
			}
			break
		}
		currentIdx = bestChildIdx
	}

	updatedChildIdx := None[int32]()
	for i := len(t.insertPath) - 1; i >= 0; i-- {
		nodeIdx := t.insertPath[i]
		node := &t.nodes[nodeIdx]
		node.bounds = node.bounds.union(&bounds)

		if node.maxKey.less(key) {
			node.maxKey = key

			if childIdx, ok := updatedChildIdx.Get(); ok && !node.leaf() {
				c := &t.children[node.children]
				for pos, ch := range c.asSlice() {
					if ch == childIdx {
						last := c.length() - 1
						if pos != last {
							c.indices[pos], c.indices[last] = c.indices[last], c.indices[pos]
						}
						break
					}
				}
			}
		}

		updatedChildIdx = Some(nodeIdx)
	}

	return newLeafIdx
}
