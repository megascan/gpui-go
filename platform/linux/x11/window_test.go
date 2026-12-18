//go:build linux

package x11

import (
	"encoding/binary"
	"image"
	"image/color"
	"testing"

	"github.com/jezek/xgb/xproto"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

func TestWindow_EdgeConstraintsToTiling(t *testing.T) {
	ec := edgeConstraintsFromAtom(1<<0 | 1<<4 | 1<<3)
	got := ec.toTiling()
	want := gpui.Tiling{Top: true, Bottom: true}
	if got != want {
		t.Fatalf("tiling = %+v, want %+v", got, want)
	}
	if !ec.rightResizable || ec.rightTiled {
		t.Fatalf("right flags = %+v", ec)
	}
}

func TestWindow_ResizeEdgeToMoveresize(t *testing.T) {
	edges := []gpui.ResizeEdge{gpui.ResizeEdgeTopLeft, gpui.ResizeEdgeTop, gpui.ResizeEdgeTopRight, gpui.ResizeEdgeRight,
		gpui.ResizeEdgeBottomRight, gpui.ResizeEdgeBottom, gpui.ResizeEdgeBottomLeft, gpui.ResizeEdgeLeft}
	for i, edge := range edges {
		if got := resizeEdgeToMoveresize(edge); got != uint32(i) {
			t.Fatalf("edge %d = %d", edge, got)
		}
	}
}

func TestWindow_WmHintsUrgencyRoundTrip(t *testing.T) {
	value := u32Bytes(hintInput|hintWindowGroup, 1, 0, 0, 0, 0, 0, 0, 42)
	reply := &xproto.GetPropertyReply{Format: 32, Type: xproto.AtomWmHints, Value: value, ValueLen: 9}
	hints, ok, err := parseWmHints(reply)
	if err != nil || !ok || hints.urgent {
		t.Fatalf("parse = %+v %v %v", hints, ok, err)
	}
	hints.urgent = true
	out := hints.serialize()
	flags := binary.LittleEndian.Uint32(out)
	if flags != hintInput|hintWindowGroup|hintUrgency {
		t.Fatalf("flags = %#x", flags)
	}
	if binary.LittleEndian.Uint32(out[8*4:]) != 42 || binary.LittleEndian.Uint32(out[4:]) != 1 {
		t.Fatalf("values not preserved: %v", out)
	}
	if _, ok, err := parseWmHints(&xproto.GetPropertyReply{Type: xproto.AtomNone}); ok || err != nil {
		t.Fatalf("absent property: ok=%v err=%v", ok, err)
	}
	if _, _, err := parseWmHints(&xproto.GetPropertyReply{Type: xproto.AtomString, Format: 32}); err == nil {
		t.Fatal("wrong type accepted")
	}
}

func TestWindow_WmSizeHints(t *testing.T) {
	out := wmSizeHintsNormal(gpui.Some([2]int32{100, 50}), gpui.Some([2]int32{8192, 8192}))
	if len(out) != numWmSizeHintsElements*4 {
		t.Fatalf("len = %d", len(out))
	}
	word := func(i int) uint32 { return binary.LittleEndian.Uint32(out[i*4:]) }
	if word(0) != pMinSize|pMaxSize || word(5) != 100 || word(6) != 50 || word(7) != 8192 || word(8) != 8192 {
		t.Fatalf("hints = %v", out)
	}
}

func TestWindow_IconPropertyData(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 1, G: 2, B: 3, A: 4})
	img.SetNRGBA(1, 0, color.NRGBA{R: 5, G: 6, B: 7, A: 8})
	got := iconPropertyData(img)
	want := []uint32{2, 1, 0x04010203, 0x08050607}
	if len(got) != len(want) {
		t.Fatalf("data = %x", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("data = %x, want %x", got, want)
		}
	}
}

func TestWindow_FindVisuals(t *testing.T) {
	setup := &xproto.SetupInfo{Roots: []xproto.ScreenInfo{{
		Root: 7, RootVisual: 33, DefaultColormap: 9, RootDepth: 24, BlackPixel: 0,
		AllowedDepths: []xproto.DepthInfo{
			{Depth: 24, Visuals: []xproto.VisualInfo{{VisualId: 33, RedMask: 0xFF0000, GreenMask: 0xFF00, BlueMask: 0xFF}}},
			{Depth: 32, Visuals: []xproto.VisualInfo{{VisualId: 90, RedMask: 0xFF0000, GreenMask: 0xFF00, BlueMask: 0xFF}}},
		},
	}}}
	set := findVisuals(setup, 0)
	opaque, ok := set.opaque.Get()
	if !ok || opaque.id != 33 {
		t.Fatalf("opaque = %+v", set.opaque)
	}
	transparent, ok := set.transparent.Get()
	if !ok || transparent.id != 90 || transparent.depth != 32 || transparent.colormap != 0 {
		t.Fatalf("transparent = %+v", set.transparent)
	}
	if set.inherit.colormap != 9 || set.root != 7 {
		t.Fatalf("inherit = %+v", set)
	}
}

func TestWindow_WmNormalSizeHintsFixedWhenNotResizable(t *testing.T) {
	size := gpui.Size[gpui.DevicePixels]{Width: 976, Height: 528}
	params := gpui.WindowParams{IsResizable: false, WindowMinSize: gpui.Some(gpui.Size[gpui.Pixels]{Width: 100, Height: 50})}
	minSize, maxSize := wmNormalSizeHints(params, size, 8192)
	if v, ok := minSize.Get(); !ok || v != [2]int32{976, 528} {
		t.Fatalf("min = %v", minSize)
	}
	if v, ok := maxSize.Get(); !ok || v != [2]int32{976, 528} {
		t.Fatalf("max = %v", maxSize)
	}

	params.IsResizable = true
	minSize, maxSize = wmNormalSizeHints(params, size, 8192)
	if v, ok := minSize.Get(); !ok || v != [2]int32{100, 50} {
		t.Fatalf("resizable min = %v", minSize)
	}
	if v, ok := maxSize.Get(); !ok || v != [2]int32{8192, 8192} {
		t.Fatalf("resizable max = %v", maxSize)
	}

	params.WindowMinSize = gpui.None[gpui.Size[gpui.Pixels]]()
	if minSize, _ = wmNormalSizeHints(params, size, 8192); minSize.IsSome() {
		t.Fatalf("resizable min without WindowMinSize = %v", minSize)
	}
}

type mockX11A11yAdapter struct {
	focusCalls  []bool
	boundsCalls [][2]a11y.Rect
}

func (m *mockX11A11yAdapter) UpdateWindowFocusState(isFocused bool) {
	m.focusCalls = append(m.focusCalls, isFocused)
}

func (m *mockX11A11yAdapter) UpdateIfActive(func() a11y.TreeUpdate) {}

func (m *mockX11A11yAdapter) SetRootWindowBounds(outer, inner a11y.Rect) {
	m.boundsCalls = append(m.boundsCalls, [2]a11y.Rect{outer, inner})
}

func (m *mockX11A11yAdapter) Release() {}

func TestWindow_A11yInitSyncsFocusAndBounds(t *testing.T) {
	origFactory := newA11yAdapter
	t.Cleanup(func() { newA11yAdapter = origFactory })

	for _, active := range []bool{true, false} {
		mock := &mockX11A11yAdapter{}
		newA11yAdapter = func(gpui.A11yCallbacks) a11yAdapter { return mock }

		state := &X11WindowState{
			active:      active,
			scaleFactor: 2.0,
			bounds: gpui.NewBounds(
				gpui.NewPoint(gpui.Px(100), gpui.Px(50)),
				gpui.NewSize(gpui.Px(400), gpui.Px(300)),
			),
			lastInsets: [4]uint32{10, 12, 14, 16},
		}
		w := &X11Window{ptr: X11WindowStatePtr{state: state}}
		w.A11yInit(gpui.A11yCallbacks{})

		if len(mock.focusCalls) != 1 || mock.focusCalls[0] != active {
			t.Fatalf("active=%v: focusCalls = %v, want [%v]", active, mock.focusCalls, active)
		}
		if len(mock.boundsCalls) != 1 {
			t.Fatalf("active=%v: boundsCalls len = %d, want 1", active, len(mock.boundsCalls))
		}
		wantOuter := a11y.Rect{X0: 200, Y0: 100, X1: 1000, Y1: 700}
		wantInner := a11y.Rect{X0: 210, Y0: 114, X1: 988, Y1: 684}
		if mock.boundsCalls[0][0] != wantOuter || mock.boundsCalls[0][1] != wantInner {
			t.Fatalf("active=%v: bounds = (%+v, %+v), want (%+v, %+v)", active, mock.boundsCalls[0][0], mock.boundsCalls[0][1], wantOuter, wantInner)
		}
	}
}

func TestWindow_A11yUpdateWindowBoundsTracksChanges(t *testing.T) {
	mock := &mockX11A11yAdapter{}
	state := &X11WindowState{
		scaleFactor: 1.5,
		bounds: gpui.NewBounds(
			gpui.NewPoint(gpui.Px(20), gpui.Px(40)),
			gpui.NewSize(gpui.Px(200), gpui.Px(100)),
		),
		lastInsets:       [4]uint32{4, 4, 4, 4},
		accesskitAdapter: mock,
	}
	w := &X11Window{ptr: X11WindowStatePtr{state: state}}
	w.A11yUpdateWindowBounds()

	state.bounds = gpui.NewBounds(
		gpui.NewPoint(gpui.Px(80), gpui.Px(60)),
		gpui.NewSize(gpui.Px(500), gpui.Px(400)),
	)
	state.scaleFactor = 2.0
	state.lastInsets = [4]uint32{8, 8, 8, 8}
	w.A11yUpdateWindowBounds()

	if len(mock.boundsCalls) != 2 {
		t.Fatalf("boundsCalls len = %d, want 2", len(mock.boundsCalls))
	}
	wantOuter := a11y.Rect{X0: 160, Y0: 120, X1: 1160, Y1: 920}
	wantInner := a11y.Rect{X0: 168, Y0: 128, X1: 1152, Y1: 912}
	if mock.boundsCalls[1][0] != wantOuter || mock.boundsCalls[1][1] != wantInner {
		t.Fatalf("updated bounds = (%+v, %+v), want (%+v, %+v)", mock.boundsCalls[1][0], mock.boundsCalls[1][1], wantOuter, wantInner)
	}
}
