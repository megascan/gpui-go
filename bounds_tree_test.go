package gpui

import (
	"math/rand/v2"
	"testing"
)

func TestBoundsTree_Insert(t *testing.T) {
	var tree boundsTree[float32]
	quad, shadow := primitiveKindQuad, primitiveKindShadow
	square := func(x, y float32) Bounds[float32] {
		return Bounds[float32]{Origin: Point[float32]{X: x, Y: y}, Size: Size[float32]{Width: 10.0, Height: 10.0}}
	}
	bounds1 := square(0.0, 0.0)
	bounds2 := square(5.0, 5.0)
	bounds3 := square(10.0, 10.0)

	for i, tc := range []struct {
		bounds Bounds[float32]
		want   uint32
	}{{bounds1, 1}, {bounds2, 2}, {bounds3, 3}} {
		if got := tree.insert(tc.bounds, quad, shadow); got != tc.want {
			t.Fatalf("insert %d: got ordering %d, want %d", i+1, got, tc.want)
		}
	}

	bounds4 := square(20.0, 20.0)
	bounds5 := square(40.0, 40.0)
	bounds6 := square(25.0, 25.0)
	for i, tc := range []struct {
		bounds Bounds[float32]
		want   uint32
	}{{bounds4, 1}, {bounds5, 1}, {bounds6, 2}} {
		if got := tree.insert(tc.bounds, quad, shadow); got != tc.want {
			t.Fatalf("insert %d: got ordering %d, want %d", i+4, got, tc.want)
		}
	}
}

func TestBoundsTree_RandomIterations(t *testing.T) {
	const maxBounds = 100
	kinds := [...]primitiveKind{primitiveKindShadow, primitiveKindQuad, primitiveKindPath, primitiveKindUnderline}
	type expectedQuad struct {
		bounds   Bounds[float32]
		ordering uint32
		kind     primitiveKind
	}
	for seed := uint64(1); seed <= 1000; seed++ {
		var tree boundsTree[float32]
		rng := rand.New(rand.NewPCG(seed, 0))
		var expectedQuads []expectedQuad

		numBounds := 1 + rng.IntN(maxBounds)
		for range numBounds {
			minX := rng.Float32()*200.0 - 100.0
			minY := rng.Float32()*200.0 - 100.0
			width := rng.Float32() * 50.0
			height := rng.Float32() * 50.0
			bounds := Bounds[float32]{Origin: Point[float32]{X: minX, Y: minY}, Size: Size[float32]{Width: width, Height: height}}
			kind := kinds[rng.IntN(len(kinds))]
			maxSharedKind := kinds[rng.IntN(len(kinds))]

			found := false
			var maxKey boundsTreeKey
			for _, quad := range expectedQuads {
				if !quad.bounds.Intersects(bounds) {
					continue
				}
				key := boundsTreeKey{ordering: quad.ordering, kind: quad.kind}
				if !found || key.cmp(maxKey) > 0 {
					maxKey = key
					found = true
				}
			}
			var expectedOrdering uint32
			switch {
			case !found:
				expectedOrdering = 1
			case maxKey.kind <= maxSharedKind:
				expectedOrdering = maxKey.ordering
			default:
				expectedOrdering = maxKey.ordering + 1
			}
			expectedQuads = append(expectedQuads, expectedQuad{bounds: bounds, ordering: expectedOrdering, kind: kind})

			if actual := tree.insert(bounds, kind, maxSharedKind); actual != expectedOrdering {
				t.Fatalf("seed %d: got ordering %d, want %d", seed, actual, expectedOrdering)
			}
		}
	}
}

func boundsTreeMaxDepth[U Number](t *testing.T, tree *boundsTree[U]) int {
	t.Helper()
	rootIdx, ok := tree.root.Get()
	if !ok {
		return 0
	}
	minDepth := -1
	maxDepth := 0
	var walk func(nodeIdx int32, depth int)
	walk = func(nodeIdx int32, depth int) {
		node := &tree.nodes[nodeIdx]
		if node.leaf() {
			if minDepth == -1 || depth < minDepth {
				minDepth = depth
			}
			if depth > maxDepth {
				maxDepth = depth
			}
			return
		}
		children := tree.children[node.children].asSlice()
		if len(children) == 0 {
			t.Fatalf("internal node %d has no children", nodeIdx)
		}
		lastKey := tree.nodes[children[len(children)-1]].maxKey
		if lastKey != node.maxKey {
			t.Fatalf("internal node %d: last child maxKey %+v != node maxKey %+v", nodeIdx, lastKey, node.maxKey)
		}
		for _, childIdx := range children {
			if tree.nodes[childIdx].maxKey.cmp(node.maxKey) > 0 {
				t.Fatalf("internal node %d: child %d maxKey %+v > node maxKey %+v", nodeIdx, childIdx, tree.nodes[childIdx].maxKey, node.maxKey)
			}
			walk(childIdx, depth+1)
		}
	}
	walk(rootIdx, 0)
	if minDepth != maxDepth {
		t.Fatalf("non-uniform leaf depth: min=%d max=%d", minDepth, maxDepth)
	}
	return maxDepth
}

func verifyBoundsTreeAgainstReference(t *testing.T, name string, items []Bounds[float32], kind, maxSharedKind primitiveKind) *boundsTree[float32] {
	t.Helper()
	type expectedQuad struct {
		bounds   Bounds[float32]
		ordering uint32
		kind     primitiveKind
	}
	var tree boundsTree[float32]
	expectedQuads := make([]expectedQuad, 0, len(items))
	for i, bounds := range items {
		found := false
		var maxKey boundsTreeKey
		for _, quad := range expectedQuads {
			if !quad.bounds.Intersects(bounds) {
				continue
			}
			k := boundsTreeKey{ordering: quad.ordering, kind: quad.kind}
			if !found || k.cmp(maxKey) > 0 {
				maxKey = k
				found = true
			}
		}
		var expectedOrdering uint32
		switch {
		case !found:
			expectedOrdering = 1
		case maxKey.kind <= maxSharedKind:
			expectedOrdering = maxKey.ordering
		default:
			expectedOrdering = maxKey.ordering + 1
		}
		expectedQuads = append(expectedQuads, expectedQuad{bounds: bounds, ordering: expectedOrdering, kind: kind})
		if actual := tree.insert(bounds, kind, maxSharedKind); actual != expectedOrdering {
			t.Fatalf("%s item %d: got ordering %d, want %d", name, i, actual, expectedOrdering)
		}
	}
	return &tree
}

func TestBoundsTree_Depth(t *testing.T) {
	const count = 4096
	const extent = float32(512.0)

	var stripeTree boundsTree[float32]
	stripeCount := int(extent / 4.0)
	for i := range count {
		bounds := Bounds[float32]{
			Origin: Point[float32]{X: 32.0, Y: 32.0 + float32(i%stripeCount)*4.0},
			Size:   Size[float32]{Width: extent, Height: 2.0},
		}
		stripeTree.insert(bounds, primitiveKindQuad, primitiveKindShadow)
	}
	if depth := boundsTreeMaxDepth(t, &stripeTree); depth > 6 {
		t.Fatalf("monotonic stripes depth = %d, want <= 6", depth)
	}

	var gridTree boundsTree[float32]
	const cols = 64
	cell := extent / float32(cols)
	for i := range count {
		bounds := Bounds[float32]{
			Origin: Point[float32]{X: 32.0 + float32(i%cols)*cell, Y: 32.0 + float32(i/cols)*cell},
			Size:   Size[float32]{Width: cell * 0.4, Height: cell * 0.4},
		}
		gridTree.insert(bounds, primitiveKindQuad, primitiveKindShadow)
	}
	if depth := boundsTreeMaxDepth(t, &gridTree); depth > 6 {
		t.Fatalf("monotonic grid depth = %d, want <= 6", depth)
	}

	const refCount = 512
	stripes := make([]Bounds[float32], refCount)
	for i := range refCount {
		stripes[i] = Bounds[float32]{
			Origin: Point[float32]{X: 32.0, Y: 32.0 + float32(i%stripeCount)*4.0},
			Size:   Size[float32]{Width: extent, Height: 2.0},
		}
	}
	refStripeTree := verifyBoundsTreeAgainstReference(t, "stripes", stripes, primitiveKindQuad, primitiveKindShadow)
	if depth := boundsTreeMaxDepth(t, refStripeTree); depth > 6 {
		t.Fatalf("ref stripes depth = %d, want <= 6", depth)
	}

	grid := make([]Bounds[float32], refCount)
	for i := range refCount {
		grid[i] = Bounds[float32]{
			Origin: Point[float32]{X: 32.0 + float32(i%24)*cell, Y: 32.0 + float32(i/24)*cell},
			Size:   Size[float32]{Width: cell * 0.4, Height: cell * 0.4},
		}
	}
	refGridTree := verifyBoundsTreeAgainstReference(t, "grid", grid, primitiveKindQuad, primitiveKindShadow)
	if depth := boundsTreeMaxDepth(t, refGridTree); depth > 6 {
		t.Fatalf("ref grid depth = %d, want <= 6", depth)
	}

	identical := make([]Bounds[float32], refCount)
	for i := range refCount {
		identical[i] = Bounds[float32]{
			Origin: Point[float32]{X: 32.0, Y: 32.0},
			Size:   Size[float32]{Width: extent, Height: extent},
		}
	}
	refIdenticalTree := verifyBoundsTreeAgainstReference(t, "identical", identical, primitiveKindQuad, primitiveKindShadow)
	if depth := boundsTreeMaxDepth(t, refIdenticalTree); depth > 6 {
		t.Fatalf("identical bounds depth = %d, want <= 6", depth)
	}

	zeroArea := make([]Bounds[float32], refCount)
	for i := range refCount {
		zeroArea[i] = Bounds[float32]{
			Origin: Point[float32]{X: 10.0, Y: 10.0},
			Size:   Size[float32]{Width: 0.0, Height: 0.0},
		}
	}
	refZeroTree := verifyBoundsTreeAgainstReference(t, "zero-area", zeroArea, primitiveKindQuad, primitiveKindShadow)
	if depth := boundsTreeMaxDepth(t, refZeroTree); depth > 6 {
		t.Fatalf("zero-area bounds depth = %d, want <= 6", depth)
	}
}
