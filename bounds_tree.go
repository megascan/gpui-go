package gpui

const (
	boundsTreeMaxChildren = 12
	boundsTreeMinChildren = boundsTreeMaxChildren / 2
)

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
		if t.nodes[children[0]].leaf() {
			break
		}

		t.insertPath = append(t.insertPath, currentIdx)

		bestChildIdx := children[0]
		bestHP := t.nodes[bestChildIdx].bounds.halfPerimeter()
		bestEnlargement := bounds.union(&t.nodes[bestChildIdx].bounds).halfPerimeter() - bestHP

		for pos := 1; pos < len(children); pos++ {
			childIdx := children[pos]
			childHP := t.nodes[childIdx].bounds.halfPerimeter()
			enlargement := bounds.union(&t.nodes[childIdx].bounds).halfPerimeter() - childHP
			if enlargement < bestEnlargement || (enlargement == bestEnlargement && childHP < bestHP) {
				bestEnlargement = enlargement
				bestHP = childHP
				bestChildIdx = childIdx
			}
		}

		currentIdx = bestChildIdx
	}

	splitSibling := None[int32]()
	updatedChildIdx := currentIdx

	if t.children[t.nodes[currentIdx].children].length() < boundsTreeMaxChildren {
		node := &t.nodes[currentIdx]
		c := &t.children[node.children]
		c.push(newLeafIdx)
		if key.cmp(node.maxKey) <= 0 {
			last := c.length() - 1
			c.indices[last-1], c.indices[last] = c.indices[last], c.indices[last-1]
		}
		node.bounds = node.bounds.union(&bounds)
		node.maxKey = maxBoundsTreeKey(node.maxKey, key)
	} else {
		splitSibling = Some(t.splitNode(currentIdx, newLeafIdx))
	}

	for i := len(t.insertPath) - 1; i >= 0; i-- {
		parentIdx := t.insertPath[i]
		if siblingIdx, hasSplit := splitSibling.Get(); hasSplit {
			if t.children[t.nodes[parentIdx].children].length() < boundsTreeMaxChildren {
				parent := &t.nodes[parentIdx]
				c := &t.children[parent.children]
				c.push(siblingIdx)
				parent.bounds = parent.bounds.union(&bounds)
				t.placeMaxKeyChildLast(parentIdx)
				splitSibling = None[int32]()
				updatedChildIdx = parentIdx
			} else {
				splitSibling = Some(t.splitNode(parentIdx, siblingIdx))
			}
		} else {
			parent := &t.nodes[parentIdx]
			parent.bounds = parent.bounds.union(&bounds)
			if parent.maxKey.less(key) {
				parent.maxKey = key
				c := &t.children[parent.children]
				for pos, ch := range c.asSlice() {
					if ch == updatedChildIdx {
						last := c.length() - 1
						if pos != last {
							c.indices[pos], c.indices[last] = c.indices[last], c.indices[pos]
						}
						break
					}
				}
			}
			updatedChildIdx = parentIdx
		}
	}

	if siblingIdx, hasSplit := splitSibling.Get(); hasSplit {
		leftBounds := t.nodes[rootIdx].bounds
		leftKey := t.nodes[rootIdx].maxKey
		rightBounds := t.nodes[siblingIdx].bounds
		rightKey := t.nodes[siblingIdx].maxKey

		var rootChildren boundsTreeNodeChildren
		if rightKey.cmp(leftKey) > 0 {
			rootChildren.push(rootIdx)
			rootChildren.push(siblingIdx)
		} else {
			rootChildren.push(siblingIdx)
			rootChildren.push(rootIdx)
		}

		newRootIdx := t.pushInternal(
			leftBounds.union(&rightBounds),
			maxBoundsTreeKey(leftKey, rightKey),
			rootChildren,
		)
		t.root = Some(newRootIdx)
	}

	return newLeafIdx
}

func (t *boundsTree[U]) splitNodeLess(a, b int32, splitX bool) bool {
	ba := &t.nodes[a].bounds
	bb := &t.nodes[b].bounds
	if splitX {
		if ba.minX != bb.minX {
			return ba.minX < bb.minX
		}
		if ba.maxX != bb.maxX {
			return ba.maxX < bb.maxX
		}
		if ba.minY != bb.minY {
			return ba.minY < bb.minY
		}
		return ba.maxY < bb.maxY
	}
	if ba.minY != bb.minY {
		return ba.minY < bb.minY
	}
	if ba.maxY != bb.maxY {
		return ba.maxY < bb.maxY
	}
	if ba.minX != bb.minX {
		return ba.minX < bb.minX
	}
	return ba.maxX < bb.maxX
}

func (t *boundsTree[U]) splitNode(nodeIdx int32, extraChildIdx int32) int32 {
	var all [boundsTreeMaxChildren + 1]int32
	c := &t.children[t.nodes[nodeIdx].children]
	copy(all[:boundsTreeMaxChildren], c.indices[:boundsTreeMaxChildren])
	all[boundsTreeMaxChildren] = extraChildIdx

	totalBounds := t.nodes[all[0]].bounds
	for i := 1; i < len(all); i++ {
		totalBounds = totalBounds.union(&t.nodes[all[i]].bounds)
	}
	splitX := (totalBounds.maxX - totalBounds.minX) >= (totalBounds.maxY - totalBounds.minY)

	for i := 1; i < len(all); i++ {
		keyIdx := all[i]
		j := i
		for j > 0 && t.splitNodeLess(keyIdx, all[j-1], splitX) {
			all[j] = all[j-1]
			j--
		}
		all[j] = keyIdx
	}

	left6 := t.nodes[all[0]].bounds
	for i := 1; i < boundsTreeMinChildren; i++ {
		left6 = left6.union(&t.nodes[all[i]].bounds)
	}
	left7 := left6.union(&t.nodes[all[boundsTreeMinChildren]].bounds)

	right6 := t.nodes[all[boundsTreeMinChildren+1]].bounds
	for i := boundsTreeMinChildren + 2; i < len(all); i++ {
		right6 = right6.union(&t.nodes[all[i]].bounds)
	}
	right7 := right6.union(&t.nodes[all[boundsTreeMinChildren]].bounds)

	splitPos := boundsTreeMinChildren
	leftBounds := left6
	rightBounds := right7
	if left7.halfPerimeter()+right6.halfPerimeter() < left6.halfPerimeter()+right7.halfPerimeter() {
		splitPos = boundsTreeMinChildren + 1
		leftBounds = left7
		rightBounds = right6
	}

	leftChildren, leftMaxKey := t.buildChildrenGroup(all[:splitPos])
	rightChildren, rightMaxKey := t.buildChildrenGroup(all[splitPos:])

	node := &t.nodes[nodeIdx]
	t.children[node.children] = leftChildren
	node.bounds = leftBounds
	node.maxKey = leftMaxKey

	return t.pushInternal(rightBounds, rightMaxKey, rightChildren)
}

func (t *boundsTree[U]) buildChildrenGroup(indices []int32) (boundsTreeNodeChildren, boundsTreeKey) {
	var children boundsTreeNodeChildren
	maxPos := 0
	maxKey := t.nodes[indices[0]].maxKey
	children.push(indices[0])
	for i := 1; i < len(indices); i++ {
		idx := indices[i]
		children.push(idx)
		if k := t.nodes[idx].maxKey; k.cmp(maxKey) > 0 {
			maxKey = k
			maxPos = i
		}
	}
	last := children.length() - 1
	if maxPos != last {
		children.indices[maxPos], children.indices[last] = children.indices[last], children.indices[maxPos]
	}
	return children, maxKey
}

func (t *boundsTree[U]) placeMaxKeyChildLast(nodeIdx int32) {
	node := &t.nodes[nodeIdx]
	c := &t.children[node.children]
	slice := c.asSlice()
	maxPos := 0
	maxKey := t.nodes[slice[0]].maxKey
	for i := 1; i < len(slice); i++ {
		if k := t.nodes[slice[i]].maxKey; k.cmp(maxKey) > 0 {
			maxKey = k
			maxPos = i
		}
	}
	last := len(slice) - 1
	if maxPos != last {
		c.indices[maxPos], c.indices[last] = c.indices[last], c.indices[maxPos]
	}
	node.maxKey = maxKey
}
