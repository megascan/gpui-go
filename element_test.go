package gpui

import (
	"slices"
	"testing"
	"time"
)

func globalElementIDTestPath(depth int, leaf uint64) []ElementID {
	ids := make([]ElementID, 0, depth+1)
	for level := range uint64(depth) {
		ids = append(ids, ElementIDNamedInteger("some-container-element", level))
	}
	ids = append(ids, ElementIDNamedInteger("leaf", leaf))
	return ids
}

func TestElementGlobalElementIDTests_EqualPathsAreEqualAndHashAlike(t *testing.T) {
	a := newGlobalElementID(globalElementIDTestPath(8, 1))
	b := newGlobalElementID(globalElementIDTestPath(8, 1))
	c := newGlobalElementID(globalElementIDTestPath(8, 2))
	shallower := newGlobalElementID(globalElementIDTestPath(7, 1))
	if !a.Equal(b) {
		t.Fatalf("a != b")
	}
	if Hash(a) != Hash(b) {
		t.Fatalf("hash(a) != hash(b)")
	}
	if a.accesskitNodeID() != b.accesskitNodeID() {
		t.Fatalf("accesskit ids differ")
	}
	if a.Equal(c) {
		t.Fatalf("a == c")
	}
	if a.Equal(shallower) {
		t.Fatalf("a == shallower")
	}
	if Hash(a) == Hash(c) {
		t.Fatalf("hash(a) == hash(c)")
	}
	if !slices.Equal(a.IDs(), globalElementIDTestPath(8, 1)) {
		t.Fatalf("ids differ: %v", a.IDs())
	}
	if a.String() != b.String() {
		t.Fatalf("%q != %q", a.String(), b.String())
	}
	if !DefaultGlobalElementID().Equal(newGlobalElementID(nil)) {
		t.Fatalf("default != new(&[])")
	}
	if !DefaultGlobalElementID().Equal(GlobalElementID{}) {
		t.Fatalf("default != zero value")
	}
}

func TestElementGlobalElementIDTests_SharedAncestorPrefixAndIndependentFrames(t *testing.T) {
	var stack elementIDStack
	stack.push(ElementIDName("root"))
	stack.push(ElementIDNamedInteger("container", 3))

	stack.push(ElementIDNamedInteger("leaf", 1))
	idA := stack.globalID()
	stack.pop()

	stack.push(ElementIDNamedInteger("leaf", 2))
	idB := stack.globalID()
	stack.pop()

	if idA.tail.parent != idB.tail.parent {
		t.Fatalf("expected shared ancestor node between siblings")
	}
	if idA.Equal(idB) || idB.Equal(idA) {
		t.Fatalf("distinct sibling paths compared equal")
	}

	collidedB := GlobalElementID{tail: idB.tail, hash: idA.hash}
	if idA.Equal(collidedB) || collidedB.Equal(idA) {
		t.Fatalf("distinct paths with matching hash compared equal")
	}
	collidedEmpty := GlobalElementID{tail: nil, hash: idA.hash}
	if idA.Equal(collidedEmpty) || collidedEmpty.Equal(idA) {
		t.Fatalf("non-empty and empty paths with matching hash compared equal")
	}
	collidedShallow := GlobalElementID{tail: idA.tail.parent, hash: idA.hash}
	if idA.Equal(collidedShallow) || collidedShallow.Equal(idA) {
		t.Fatalf("different-depth paths with matching hash compared equal")
	}

	var frame2Stack elementIDStack
	frame2Stack.push(ElementIDName("root"))
	frame2Stack.push(ElementIDNamedInteger("container", 3))
	frame2Stack.push(ElementIDNamedInteger("leaf", 1))
	idAFrame2 := frame2Stack.globalID()

	if idA.tail == idAFrame2.tail {
		t.Fatalf("expected independent node chains across frames")
	}
	if !idA.Equal(idAFrame2) || !idAFrame2.Equal(idA) {
		t.Fatalf("identical paths built independently across frames compared unequal")
	}
	if Hash(idA) != Hash(idAFrame2) {
		t.Fatalf("hashes differ across frames: %d != %d", Hash(idA), Hash(idAFrame2))
	}
	if !slices.Equal(idA.IDs(), idAFrame2.IDs()) {
		t.Fatalf("IDs differ across frames: %v != %v", idA.IDs(), idAFrame2.IDs())
	}
	if idA.String() != idAFrame2.String() {
		t.Fatalf("String differs across frames: %q != %q", idA.String(), idAFrame2.String())
	}
}

type retainedGlobalIDProbe struct {
	id              ElementID
	onRequestLayout func(GlobalElementID)
	onWithGlobalID  func(GlobalElementID)
	onPrepaint      func(GlobalElementID)
	onPaint         func(GlobalElementID)
}

func (p *retainedGlobalIDProbe) ElementID() (ElementID, bool) {
	return p.id, true
}

func (p *retainedGlobalIDProbe) SourceLocation() *SourceLocation {
	return nil
}

func (p *retainedGlobalIDProbe) RequestLayout(id *GlobalElementID, _ *InspectorElementID, window *Window, cx *App) (LayoutID, struct{}) {
	if p.onRequestLayout != nil {
		p.onRequestLayout(*id)
	}
	window.WithGlobalID(ElementIDName("with-global-first"), func(gid *GlobalElementID, window *Window) struct{} {
		if p.onWithGlobalID != nil {
			p.onWithGlobalID(*gid)
		}
		window.WithID(ElementIDName("nested-push"), func(_ *Window) struct{} {
			return struct{}{}
		})
		return struct{}{}
	})
	window.WithGlobalID(ElementIDName("with-global-sibling"), func(_ *GlobalElementID, _ *Window) struct{} {
		return struct{}{}
	})
	return window.RequestLayout(DefaultStyle(), nil, cx), struct{}{}
}

func (p *retainedGlobalIDProbe) Prepaint(id *GlobalElementID, _ *InspectorElementID, _ Bounds[Pixels], _ *struct{}, _ *Window, _ *App) struct{} {
	if p.onPrepaint != nil {
		p.onPrepaint(*id)
	}
	return struct{}{}
}

func (p *retainedGlobalIDProbe) Paint(id *GlobalElementID, _ *InspectorElementID, _ Bounds[Pixels], _ *struct{}, _ *struct{}, _ *Window, _ *App) {
	if p.onPaint != nil {
		p.onPaint(*id)
	}
}

func (p *retainedGlobalIDProbe) IntoAnyElement() AnyElement {
	return NewAnyElement[struct{}, struct{}](p)
}

type retainedGlobalIDView struct {
	frame            int
	requestLayoutIDs []GlobalElementID
	withGlobalIDs    []GlobalElementID
	prepaintIDs      []GlobalElementID
	paintIDs         []GlobalElementID
}

func (v *retainedGlobalIDView) Render(_ *Window, _ *Context[retainedGlobalIDView]) IntoElement {
	v.frame++
	probe := &retainedGlobalIDProbe{
		id: ElementIDName("probe"),
		onRequestLayout: func(id GlobalElementID) {
			v.requestLayoutIDs = append(v.requestLayoutIDs, id)
		},
		onWithGlobalID: func(id GlobalElementID) {
			v.withGlobalIDs = append(v.withGlobalIDs, id)
		},
		onPrepaint: func(id GlobalElementID) {
			v.prepaintIDs = append(v.prepaintIDs, id)
		},
		onPaint: func(id GlobalElementID) {
			v.paintIDs = append(v.paintIDs, id)
		},
	}
	return NewDiv().
		ID(ElementIDName("outer")).
		Child(
			NewDiv().
				ID(ElementIDName("inner")).
				Child(probe).
				Child(NewDiv().ID(ElementIDNamedInteger("sibling", uint64(v.frame)))),
		)
}

func TestElementGlobalElementIDTests_RetainedIDImmutableAcrossPushesAndFrames(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		var viewEntity Entity[retainedGlobalIDView]
		window := cx.AddWindow(func(_ *Window, cx *Context[retainedGlobalIDView]) *retainedGlobalIDView {
			viewEntity = cx.Entity()
			return &retainedGlobalIDView{}
		}).AnyWindowHandle
		defer viewEntity.Release()

		drawFrame := func() {
			divTestUpdateWindow(cx, window, func(window *Window, cx *App) {
				window.Refresh()
				window.Draw(cx).Clear(cx)
			})
		}

		drawFrame()

		var reqFrame1, withFrame1 GlobalElementID
		var reqIDs1, withIDs1 []ElementID
		var reqHash1, withHash1 uint64
		var reqStr1, withStr1 string
		var initialCount int
		cx.Update(func(cx *App) {
			v := viewEntity.Read(cx)
			if len(v.requestLayoutIDs) == 0 || len(v.withGlobalIDs) == 0 {
				t.Fatalf("expected captured ids, got req=%d with=%d", len(v.requestLayoutIDs), len(v.withGlobalIDs))
			}
			initialCount = len(v.requestLayoutIDs)
			reqFrame1 = v.requestLayoutIDs[0]
			withFrame1 = v.withGlobalIDs[0]
			reqIDs1 = slices.Clone(reqFrame1.IDs())
			withIDs1 = slices.Clone(withFrame1.IDs())
			reqHash1 = Hash(reqFrame1)
			withHash1 = Hash(withFrame1)
			reqStr1 = reqFrame1.String()
			withStr1 = withFrame1.String()
			if !reqFrame1.Equal(v.prepaintIDs[0]) || !reqFrame1.Equal(v.paintIDs[0]) {
				t.Fatalf("frame 1 requestLayout/prepaint/paint ids diverged")
			}
		})

		drawFrame()
		drawFrame()

		cx.Update(func(cx *App) {
			v := viewEntity.Read(cx)
			if len(v.requestLayoutIDs) != initialCount+2 || len(v.withGlobalIDs) != initialCount+2 {
				t.Fatalf("expected %d frames of ids, got req=%d with=%d", initialCount+2, len(v.requestLayoutIDs), len(v.withGlobalIDs))
			}
			lastReq := v.requestLayoutIDs[len(v.requestLayoutIDs)-1]
			lastWith := v.withGlobalIDs[len(v.withGlobalIDs)-1]

			if !slices.Equal(reqFrame1.IDs(), reqIDs1) {
				t.Fatalf("retained RequestLayout IDs mutated: got %v want %v", reqFrame1.IDs(), reqIDs1)
			}
			if Hash(reqFrame1) != reqHash1 {
				t.Fatalf("retained RequestLayout Hash mutated: got %d want %d", Hash(reqFrame1), reqHash1)
			}
			if reqFrame1.String() != reqStr1 {
				t.Fatalf("retained RequestLayout String mutated: got %q want %q", reqFrame1.String(), reqStr1)
			}
			if !reqFrame1.Equal(lastReq) {
				t.Fatalf("retained RequestLayout ID no longer equals latest frame ID")
			}
			if reqFrame1.tail == lastReq.tail {
				t.Fatalf("expected distinct tail nodes across frames")
			}

			if !slices.Equal(withFrame1.IDs(), withIDs1) {
				t.Fatalf("retained WithGlobalID IDs mutated: got %v want %v", withFrame1.IDs(), withIDs1)
			}
			if Hash(withFrame1) != withHash1 {
				t.Fatalf("retained WithGlobalID Hash mutated: got %d want %d", Hash(withFrame1), withHash1)
			}
			if withFrame1.String() != withStr1 {
				t.Fatalf("retained WithGlobalID String mutated: got %q want %q", withFrame1.String(), withStr1)
			}
			if !withFrame1.Equal(lastWith) {
				t.Fatalf("retained WithGlobalID no longer equals latest frame ID")
			}
			if withFrame1.tail == lastWith.tail {
				t.Fatalf("expected distinct WithGlobalID tail nodes across frames")
			}
		})
	})
}

func TestElementGlobalElementIDTests_HashCost(t *testing.T) {
	t.Skip("prints timings; run by hand")
	ids := globalElementIDTestPath(11, 7)
	id := newGlobalElementID(ids)
	const n = 1_000_000
	var acc uint64
	started := time.Now()
	for range n {
		var h FxHasher
		h.WriteUsize(uint64(len(ids)))
		for _, id := range ids {
			id.Hash(&h)
		}
		acc ^= h.Finish()
	}
	walk := time.Since(started)
	started = time.Now()
	for range n {
		acc ^= Hash(id)
	}
	cached := time.Since(started)
	started = time.Now()
	for range n {
		acc ^= uint64(newGlobalElementID(ids).hash)
	}
	build := time.Since(started)
	t.Logf("12-deep path: hash by walking ids %.1f ns, cached %.1f ns, build (clone + hash once) %.1f ns [%d]",
		float64(walk.Nanoseconds())/n, float64(cached.Nanoseconds())/n, float64(build.Nanoseconds())/n, acc)
}

type deepStatefulTree struct {
	items int
	depth int
}

func (v *deepStatefulTree) Render(_ *Window, _ *Context[deepStatefulTree]) IntoElement {
	children := make([]IntoElement, 0, v.items)
	for item := range v.items {
		var element IntoElement = NewDiv().ID(ElementIDNamedInteger("leaf", uint64(item))).Size(Px(2.))
		for level := v.depth - 1; level >= 0; level-- {
			element = NewDiv().ID(ElementIDNamedInteger("some-container-element", uint64(level))).Child(element)
		}
		children = append(children, NewDiv().ID(ElementIDNamedInteger("item", uint64(item))).Child(element).Size(Px(4.)))
	}
	return NewDiv().Flex().FlexWrap().SizeFull().Children(children...)
}

func TestElementGlobalElementIDTests_FrameCost(t *testing.T) {
	t.Skip("prints timings; run by hand")
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		for _, shape := range [][2]int{{500, 4}, {500, 12}, {2000, 12}} {
			items, depth := shape[0], shape[1]
			window := cx.AddWindow(func(_ *Window, _ *Context[deepStatefulTree]) *deepStatefulTree {
				return &deepStatefulTree{items: items, depth: depth}
			}).AnyWindowHandle
			frame := func() time.Duration {
				var elapsed time.Duration
				divTestUpdateWindow(cx, window, func(window *Window, cx *App) {
					window.Refresh()
					started := time.Now()
					window.Draw(cx).Clear(cx)
					elapsed = time.Since(started)
				})
				return elapsed
			}
			for range 5 {
				frame()
			}
			samples := make([]time.Duration, 0, 40)
			for range 40 {
				samples = append(samples, frame())
			}
			slices.Sort(samples)
			median := samples[len(samples)/2]
			stateful := items * (depth + 2)
			t.Logf("%d items x %d deep (%d stateful elements): median frame %.2f ms, %.0f ns per stateful element",
				items, depth, stateful, median.Seconds()*1e3, float64(median.Nanoseconds())/float64(stateful))
		}
	})
}

type parentTestMarker struct {
	tag string
}

func (m *parentTestMarker) ElementID() (ElementID, bool) {
	return ElementID{}, false
}

func (m *parentTestMarker) SourceLocation() *SourceLocation {
	return nil
}

func (m *parentTestMarker) RequestLayout(_ *GlobalElementID, _ *InspectorElementID, window *Window, cx *App) (LayoutID, struct{}) {
	return window.RequestLayout(DefaultStyle(), nil, cx), struct{}{}
}

func (m *parentTestMarker) Prepaint(_ *GlobalElementID, _ *InspectorElementID, _ Bounds[Pixels], _ *struct{}, _ *Window, _ *App) struct{} {
	return struct{}{}
}

func (m *parentTestMarker) Paint(_ *GlobalElementID, _ *InspectorElementID, _ Bounds[Pixels], _ *struct{}, _ *struct{}, _ *Window, _ *App) {
}

func (m *parentTestMarker) IntoAnyElement() AnyElement {
	return NewAnyElement[struct{}, struct{}](m)
}

type customExtendOnlyParent struct {
	Parent[*customExtendOnlyParent]
	children    []AnyElement
	extendCalls int
}

func newCustomExtendOnlyParent() *customExtendOnlyParent {
	p := &customExtendOnlyParent{}
	BindParent(&p.Parent, p)
	return p
}

func (p *customExtendOnlyParent) Extend(elements []AnyElement) {
	p.extendCalls++
	p.children = append(p.children, elements...)
}

func (p *customExtendOnlyParent) IntoAnyElement() AnyElement {
	return Empty{}.IntoAnyElement()
}

type nonParentTestElement struct{}

func (nonParentTestElement) IntoAnyElement() AnyElement {
	return Empty{}.IntoAnyElement()
}

func parentTestChildTags(t *testing.T, children []AnyElement) []string {
	t.Helper()
	got := make([]string, 0, len(children))
	for i := range children {
		if m, ok := children[i].DowncastMut[parentTestMarker](); ok {
			got = append(got, m.tag)
			continue
		}
		if s, ok := children[i].element.innerElement().(SharedString); ok {
			got = append(got, "text:"+string(s))
			continue
		}
		t.Fatalf("unexpected child %d: %T", i, children[i].element.innerElement())
	}
	return got
}

func assertParentPanicsWith(t *testing.T, name string, wantSubstr string, fn func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatalf("%s: expected panic, got none", name)
		}
		if wantSubstr != "" {
			msg, ok := r.(string)
			if !ok || msg != wantSubstr {
				t.Fatalf("%s: panic = %#v, want %q", name, r, wantSubstr)
			}
		}
	}()
	fn()
}

func TestParentFastPath_OrderingAndFallbacks(t *testing.T) {
	want := []string{"a", "b", "c", "text:hello"}
	makeInputs := func() (IntoElement, []IntoElement) {
		return &parentTestMarker{tag: "a"}, []IntoElement{
			&parentTestMarker{tag: "b"},
			&parentTestMarker{tag: "c"},
		}
	}

	t.Run("Div", func(t *testing.T) {
		first, rest := makeInputs()
		d := NewDiv()
		got := d.Child(first).Children().Children(rest...).ChildText("hello")
		if got != d {
			t.Fatalf("fluent return mismatch")
		}
		if tags := parentTestChildTags(t, d.children); !slices.Equal(tags, want) {
			t.Fatalf("got %v, want %v", tags, want)
		}
	})

	t.Run("StatefulDiv", func(t *testing.T) {
		first, rest := makeInputs()
		d := NewDiv()
		s := d.ID(ElementIDName("stateful-div"))
		got := s.Child(first).Children().Children(rest...).ChildText("hello")
		if got != s {
			t.Fatalf("fluent return mismatch")
		}
		if tags := parentTestChildTags(t, d.children); !slices.Equal(tags, want) {
			t.Fatalf("got %v, want %v", tags, want)
		}
	})

	t.Run("Anchored", func(t *testing.T) {
		first, rest := makeInputs()
		a := NewAnchored()
		got := a.Child(first).Children().Children(rest...).ChildText("hello")
		if got != a {
			t.Fatalf("fluent return mismatch")
		}
		if tags := parentTestChildTags(t, a.children); !slices.Equal(tags, want) {
			t.Fatalf("got %v, want %v", tags, want)
		}
	})

	t.Run("ImageCacheElement", func(t *testing.T) {
		first, rest := makeInputs()
		e := NewImageCache(AnyImageCache{})
		got := e.Child(first).Children().Children(rest...).ChildText("hello")
		if got != e {
			t.Fatalf("fluent return mismatch")
		}
		if tags := parentTestChildTags(t, e.children); !slices.Equal(tags, want) {
			t.Fatalf("got %v, want %v", tags, want)
		}
	})

	t.Run("AnimationElementDiv", func(t *testing.T) {
		first, rest := makeInputs()
		d := NewDiv()
		anim := WithAnimation(d, ElementIDName("anim-div"), NewAnimation(time.Second), func(el *Div, _ float32) *Div {
			return el
		})
		got := anim.Child(first).Children().Children(rest...).ChildText("hello")
		if got != anim {
			t.Fatalf("fluent return mismatch")
		}
		if tags := parentTestChildTags(t, d.children); !slices.Equal(tags, want) {
			t.Fatalf("got %v, want %v", tags, want)
		}
	})

	t.Run("SpringAnimationElementDiv", func(t *testing.T) {
		first, rest := makeInputs()
		d := NewDiv()
		spring := WithSpring(d, ElementIDName("spring-div"), NewSpringAnimation(NewSpringConfig(100, 10, 1)).To(float32(1)), func(el *Div, _ float32) *Div {
			return el
		})
		got := spring.Child(first).Children().Children(rest...).ChildText("hello")
		if got != spring {
			t.Fatalf("fluent return mismatch")
		}
		if tags := parentTestChildTags(t, d.children); !slices.Equal(tags, want) {
			t.Fatalf("got %v, want %v", tags, want)
		}
	})

	t.Run("CustomParentFallback", func(t *testing.T) {
		first, rest := makeInputs()
		p := newCustomExtendOnlyParent()
		if _, ok := any(p).(parentChildAppender); ok {
			t.Fatalf("customExtendOnlyParent must not satisfy parentChildAppender")
		}
		got := p.Child(first).Children().Children(rest...).ChildText("hello")
		if got != p {
			t.Fatalf("fluent return mismatch")
		}
		if p.extendCalls != 4 {
			t.Fatalf("extendCalls = %d, want 4", p.extendCalls)
		}
		if tags := parentTestChildTags(t, p.children); !slices.Equal(tags, want) {
			t.Fatalf("got %v, want %v", tags, want)
		}
	})

	t.Run("StatefulCustomFallback", func(t *testing.T) {
		first, rest := makeInputs()
		p := newCustomExtendOnlyParent()
		s := &Stateful[*customExtendOnlyParent]{element: p}
		BindParent(&s.Parent, s)
		got := s.Child(first).Children().Children(rest...).ChildText("hello")
		if got != s {
			t.Fatalf("fluent return mismatch")
		}
		if tags := parentTestChildTags(t, p.children); !slices.Equal(tags, want) {
			t.Fatalf("got %v, want %v", tags, want)
		}
	})

	t.Run("AnimatedCustomFallback", func(t *testing.T) {
		first, rest := makeInputs()
		p := newCustomExtendOnlyParent()
		anim := WithAnimation(p, ElementIDName("anim-custom"), NewAnimation(time.Second), func(el *customExtendOnlyParent, _ float32) *customExtendOnlyParent {
			return el
		})
		anim.Child(first).Children().Children(rest...).ChildText("hello")
		if tags := parentTestChildTags(t, p.children); !slices.Equal(tags, want) {
			t.Fatalf("got %v, want %v", tags, want)
		}

		first2, rest2 := makeInputs()
		p2 := newCustomExtendOnlyParent()
		spring := WithSpring(p2, ElementIDName("spring-custom"), NewSpringAnimation(NewSpringConfig(100, 10, 1)).To(float32(1)), func(el *customExtendOnlyParent, _ float32) *customExtendOnlyParent {
			return el
		})
		spring.Child(first2).Children().Children(rest2...).ChildText("hello")
		if tags := parentTestChildTags(t, p2.children); !slices.Equal(tags, want) {
			t.Fatalf("got %v, want %v", tags, want)
		}
	})

	t.Run("AnimatedNoneIsNoOp", func(t *testing.T) {
		anim := &AnimationElement[*Div]{element: None[*Div]()}
		BindParent(&anim.Parent, anim)
		anim.Child(&parentTestMarker{tag: "a"}).Children().Children(&parentTestMarker{tag: "b"}).ChildText("x")

		spring := &SpringAnimationElement[*Div]{element: None[*Div]()}
		BindParent(&spring.Parent, spring)
		spring.Child(&parentTestMarker{tag: "a"}).Children().Children(&parentTestMarker{tag: "b"}).ChildText("x")
	})

	t.Run("NonParentPanics", func(t *testing.T) {
		s := &Stateful[nonParentTestElement]{element: nonParentTestElement{}}
		BindParent(&s.Parent, s)
		assertParentPanicsWith(t, "Stateful.Child", "", func() { s.Child(Empty{}) })
		assertParentPanicsWith(t, "Stateful.Children", "", func() { s.Children(Empty{}) })
		assertParentPanicsWith(t, "Stateful.ChildrenEmpty", "", func() { s.Children() })
		assertParentPanicsWith(t, "Stateful.ChildText", "", func() { s.ChildText("x") })

		wantMsg := "gpui: gpui.nonParentTestElement does not implement ParentElement"
		anim := WithAnimation(nonParentTestElement{}, ElementIDName("anim-non-parent"), NewAnimation(time.Second), func(el nonParentTestElement, _ float32) nonParentTestElement {
			return el
		})
		assertParentPanicsWith(t, "AnimationElement.Child", wantMsg, func() { anim.Child(Empty{}) })
		assertParentPanicsWith(t, "AnimationElement.Children", wantMsg, func() { anim.Children(Empty{}) })
		assertParentPanicsWith(t, "AnimationElement.ChildrenEmpty", wantMsg, func() { anim.Children() })
		assertParentPanicsWith(t, "AnimationElement.ChildText", wantMsg, func() { anim.ChildText("x") })

		spring := WithSpring(nonParentTestElement{}, ElementIDName("spring-non-parent"), NewSpringAnimation(NewSpringConfig(100, 10, 1)).To(float32(1)), func(el nonParentTestElement, _ float32) nonParentTestElement {
			return el
		})
		assertParentPanicsWith(t, "SpringAnimationElement.Child", wantMsg, func() { spring.Child(Empty{}) })
		assertParentPanicsWith(t, "SpringAnimationElement.Children", wantMsg, func() { spring.Children(Empty{}) })
		assertParentPanicsWith(t, "SpringAnimationElement.ChildrenEmpty", wantMsg, func() { spring.Children() })
		assertParentPanicsWith(t, "SpringAnimationElement.ChildText", wantMsg, func() { spring.ChildText("x") })
	})
}

func TestParentFastPath_ZeroExtraAllocs(t *testing.T) {
	childA := (&parentTestMarker{tag: "a"}).IntoAnyElement()
	childB := (&parentTestMarker{tag: "b"}).IntoAnyElement()
	childC := (&parentTestMarker{tag: "c"}).IntoAnyElement()
	var singleChild IntoElement = childA
	batch := []IntoElement{childA, childB, childC}

	text := string([]byte("hello"))
	var sink AnyElement
	baselineTextAllocs := testing.AllocsPerRun(100, func() {
		sink = SharedString(text).IntoAnyElement()
	})
	_ = sink

	type allocCase struct {
		name      string
		reset     func()
		child     func()
		children  func()
		empty     func()
		childText func()
	}

	div := NewDiv()
	div.children = make([]AnyElement, 0, 8)

	statefulDiv := NewDiv()
	statefulDiv.children = make([]AnyElement, 0, 8)
	stateful := statefulDiv.ID(ElementIDName("alloc-stateful"))

	anchored := NewAnchored()
	anchored.children = make([]AnyElement, 0, 8)

	imgCache := NewImageCache(AnyImageCache{})
	imgCache.children = make([]AnyElement, 0, 8)

	animDiv := NewDiv()
	animDiv.children = make([]AnyElement, 0, 8)
	anim := WithAnimation(animDiv, ElementIDName("alloc-anim"), NewAnimation(time.Second), func(el *Div, _ float32) *Div {
		return el
	})

	springDiv := NewDiv()
	springDiv.children = make([]AnyElement, 0, 8)
	spring := WithSpring(springDiv, ElementIDName("alloc-spring"), NewSpringAnimation(NewSpringConfig(100, 10, 1)).To(float32(1)), func(el *Div, _ float32) *Div {
		return el
	})

	cases := []allocCase{
		{
			name:      "Div",
			reset:     func() { div.children = div.children[:0] },
			child:     func() { div.Child(singleChild) },
			children:  func() { div.Children(batch...) },
			empty:     func() { div.Children() },
			childText: func() { div.ChildText(text) },
		},
		{
			name:      "Stateful",
			reset:     func() { statefulDiv.children = statefulDiv.children[:0] },
			child:     func() { stateful.Child(singleChild) },
			children:  func() { stateful.Children(batch...) },
			empty:     func() { stateful.Children() },
			childText: func() { stateful.ChildText(text) },
		},
		{
			name:      "Anchored",
			reset:     func() { anchored.children = anchored.children[:0] },
			child:     func() { anchored.Child(singleChild) },
			children:  func() { anchored.Children(batch...) },
			empty:     func() { anchored.Children() },
			childText: func() { anchored.ChildText(text) },
		},
		{
			name:      "ImageCacheElement",
			reset:     func() { imgCache.children = imgCache.children[:0] },
			child:     func() { imgCache.Child(singleChild) },
			children:  func() { imgCache.Children(batch...) },
			empty:     func() { imgCache.Children() },
			childText: func() { imgCache.ChildText(text) },
		},
		{
			name:      "AnimationElement",
			reset:     func() { animDiv.children = animDiv.children[:0] },
			child:     func() { anim.Child(singleChild) },
			children:  func() { anim.Children(batch...) },
			empty:     func() { anim.Children() },
			childText: func() { anim.ChildText(text) },
		},
		{
			name:      "SpringAnimationElement",
			reset:     func() { springDiv.children = springDiv.children[:0] },
			child:     func() { spring.Child(singleChild) },
			children:  func() { spring.Children(batch...) },
			empty:     func() { spring.Children() },
			childText: func() { spring.ChildText(text) },
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if allocs := testing.AllocsPerRun(100, func() {
				tc.reset()
				tc.child()
			}); allocs != 0 {
				t.Fatalf("Child allocs = %.2f, want 0", allocs)
			}
			if allocs := testing.AllocsPerRun(100, func() {
				tc.reset()
				tc.children()
			}); allocs != 0 {
				t.Fatalf("Children allocs = %.2f, want 0", allocs)
			}
			if allocs := testing.AllocsPerRun(100, func() {
				tc.reset()
				tc.empty()
			}); allocs != 0 {
				t.Fatalf("Children() empty allocs = %.2f, want 0", allocs)
			}
			if allocs := testing.AllocsPerRun(100, func() {
				tc.reset()
				tc.childText()
			}); allocs != baselineTextAllocs {
				t.Fatalf("ChildText allocs = %.2f, want %.2f (0 extra over SharedString.IntoAnyElement)", allocs, baselineTextAllocs)
			}
		})
	}

	custom := newCustomExtendOnlyParent()
	if allocs := testing.AllocsPerRun(100, func() {
		custom.Children()
	}); allocs != 0 {
		t.Fatalf("custom ParentElement Children() empty allocs = %.2f, want 0", allocs)
	}
}

type panicPhaseElement struct {
	panicOnRequestLayout bool
	panicOnPrepaint      bool
	panicOnPaint         bool
}

func (e *panicPhaseElement) ElementID() (ElementID, bool) { return ElementID{}, false }

func (e *panicPhaseElement) SourceLocation() *SourceLocation { return nil }

func (e *panicPhaseElement) RequestLayout(_ *GlobalElementID, _ *InspectorElementID, window *Window, cx *App) (LayoutID, int) {
	if e.panicOnRequestLayout {
		panic("boom in request_layout")
	}
	return window.RequestLayout(DefaultStyle(), nil, cx), 42
}

func (e *panicPhaseElement) Prepaint(_ *GlobalElementID, _ *InspectorElementID, _ Bounds[Pixels], rl *int, _ *Window, _ *App) int {
	if e.panicOnPrepaint {
		panic("boom in prepaint")
	}
	return *rl + 1
}

func (e *panicPhaseElement) Paint(_ *GlobalElementID, _ *InspectorElementID, _ Bounds[Pixels], _ *int, _ *int, _ *Window, _ *App) {
	if e.panicOnPaint {
		panic("boom in paint")
	}
}

func assertPanicsWith(t *testing.T, want string, fn func()) {
	t.Helper()
	var got any
	func() {
		defer func() {
			got = recover()
		}()
		fn()
	}()
	if got == nil {
		t.Fatalf("expected panic %q, got none", want)
	}
	if s, ok := got.(string); !ok || s != want {
		t.Fatalf("panic = %#v, want %q", got, want)
	}
}

func TestDrawable_PhaseOrderAndPanicRecovery(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		window := cx.AddWindow(func(_ *Window, _ *Context[Empty]) *Empty {
			return &Empty{}
		}).AnyWindowHandle

		divTestUpdateWindow(cx, window, func(window *Window, cx *App) {
			window.invalidator.setPhase(drawPhasePrepaint)
			defer window.invalidator.setPhase(drawPhaseNone)

			space := NewSizeOf(AvailableSpaceDefinite(Px(100)), AvailableSpaceDefinite(Px(100)))

			d := newDrawable[int, int](&panicPhaseElement{})
			assertPanicsWith(t, "must call request_layout before prepaint", func() {
				d.prepaint(window, cx)
			})
			assertPanicsWith(t, "must call prepaint before paint", func() {
				d.paint(window, cx)
			})

			d2 := newDrawable[int, int](&panicPhaseElement{})
			d2.layoutAsRoot(space, window, cx)
			assertPanicsWith(t, "must call request_layout only once", func() {
				d2.requestLayout(window, cx)
			})
			assertPanicsWith(t, "must call prepaint before paint", func() {
				d2.paint(window, cx)
			})
			d2.prepaint(window, cx)
			rl, pp := d2.paint(window, cx)
			if rl != 42 || pp != 43 {
				t.Fatalf("paint returned (%d, %d), want (42, 43)", rl, pp)
			}
			assertPanicsWith(t, "cannot measure after painting", func() {
				d2.layoutAsRoot(space, window, cx)
			})
			assertPanicsWith(t, "must call prepaint before paint", func() {
				d2.paint(window, cx)
			})

			dPanicRL := newDrawable[int, int](&panicPhaseElement{panicOnRequestLayout: true})
			assertPanicsWith(t, "boom in request_layout", func() {
				dPanicRL.requestLayout(window, cx)
			})
			assertPanicsWith(t, "must call request_layout only once", func() {
				dPanicRL.requestLayout(window, cx)
			})
			assertPanicsWith(t, "must call request_layout before prepaint", func() {
				dPanicRL.prepaint(window, cx)
			})

			dPanicPP := newDrawable[int, int](&panicPhaseElement{panicOnPrepaint: true})
			dPanicPP.layoutAsRoot(space, window, cx)
			assertPanicsWith(t, "boom in prepaint", func() {
				dPanicPP.prepaint(window, cx)
			})
			assertPanicsWith(t, "must call request_layout before prepaint", func() {
				dPanicPP.prepaint(window, cx)
			})
			assertPanicsWith(t, "must call prepaint before paint", func() {
				dPanicPP.paint(window, cx)
			})

			dPanicPaint := newDrawable[int, int](&panicPhaseElement{panicOnPaint: true})
			dPanicPaint.layoutAsRoot(space, window, cx)
			dPanicPaint.prepaint(window, cx)
			assertPanicsWith(t, "boom in paint", func() {
				dPanicPaint.paint(window, cx)
			})
			assertPanicsWith(t, "must call prepaint before paint", func() {
				dPanicPaint.paint(window, cx)
			})
			assertPanicsWith(t, "cannot measure after painting", func() {
				dPanicPaint.layoutAsRoot(space, window, cx)
			})
		})
	})
}
