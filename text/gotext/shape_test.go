package gotext

import (
	"math"
	"slices"
	"strings"
	"testing"

	gpui "github.com/megascan/gpui-go"
)

func newLilexAndPlexTextSystem(t *testing.T) *CosmicTextSystem {
	t.Helper()
	ts := NewTextSystemWithoutSystemFonts("IBM Plex Sans")
	if err := ts.AddFonts([][]byte{ibmPlex, lilex}); err != nil {
		t.Fatal(err)
	}
	return ts
}

func assertNearPixels(t *testing.T, label string, got, want gpui.Pixels) {
	t.Helper()
	if math.Abs(float64(got-want)) > 1e-3 {
		t.Fatalf("%s: got %v, want %v", label, got, want)
	}
}

func TestShape_SingleCallPerContiguousASCIIRun(t *testing.T) {
	ts := newLilexAndPlexTextSystem(t)
	lilexID := mustFontID(t, ts, gpui.NewFont("Lilex"))

	var calls []byteRange
	ts.state.fontSystem.shapeFallbackHook = func(startRun, endRun int) {
		calls = append(calls, byteRange{start: startRun, end: endRun})
	}
	defer func() { ts.state.fontSystem.shapeFallbackHook = nil }()

	text := "fn compute(a: i32, b: i32) -> bool { return a === b && a !== 0; }"
	layout := ts.LayoutLine(text, gpui.Px(14.0), []gpui.FontRun{{Len: len(text), FontID: lilexID}})
	if len(calls) != 1 {
		t.Fatalf("expected 1 shapeFallback call for contiguous ASCII run, got %d: %v", len(calls), calls)
	}
	if calls[0] != (byteRange{start: 0, end: len(text)}) {
		t.Fatalf("got range %v, want {0 %d}", calls[0], len(text))
	}
	if layout.Len != len(text) || !(layout.Width > 0) {
		t.Fatalf("unexpected layout: len=%d width=%v", layout.Len, layout.Width)
	}
}

func TestShape_ProgrammingLigatures(t *testing.T) {
	ts := newLilexAndPlexTextSystem(t)
	lilexID := mustFontID(t, ts, gpui.NewFont("Lilex"))

	noCaltFont := gpui.NewFont("Lilex")
	noCaltFont.Features = gpui.FontFeaturesDisableLigatures()
	noCaltID := mustFontID(t, ts, noCaltFont)

	for _, token := range []string{"->", "===", "!=="} {
		line := "a " + token + " b"
		tokenStart := 2
		tokenEnd := tokenStart + len(token)

		standalone := ts.LayoutLine(token, gpui.Px(14.0), []gpui.FontRun{{Len: len(token), FontID: lilexID}})
		embedded := ts.LayoutLine(line, gpui.Px(14.0), []gpui.FontRun{{Len: len(line), FontID: lilexID}})
		disabled := ts.LayoutLine(line, gpui.Px(14.0), []gpui.FontRun{{Len: len(line), FontID: noCaltID}})

		standaloneGlyphs := allGlyphs(standalone)
		var embeddedTokenGlyphs []gpui.ShapedGlyph
		for _, g := range allGlyphs(embedded) {
			if g.Index >= tokenStart && g.Index < tokenEnd {
				embeddedTokenGlyphs = append(embeddedTokenGlyphs, g)
			}
		}
		var disabledTokenGlyphs []gpui.ShapedGlyph
		for _, g := range allGlyphs(disabled) {
			if g.Index >= tokenStart && g.Index < tokenEnd {
				disabledTokenGlyphs = append(disabledTokenGlyphs, g)
			}
		}

		if len(embeddedTokenGlyphs) != len(standaloneGlyphs) {
			t.Fatalf("%q: embedded glyph count %d != standalone %d", token, len(embeddedTokenGlyphs), len(standaloneGlyphs))
		}
		baseX := embeddedTokenGlyphs[0].Position.X
		for i := range standaloneGlyphs {
			if embeddedTokenGlyphs[i].ID != standaloneGlyphs[i].ID {
				t.Fatalf("%q[%d]: glyph ID %d != standalone %d", token, i, embeddedTokenGlyphs[i].ID, standaloneGlyphs[i].ID)
			}
			if embeddedTokenGlyphs[i].Index != tokenStart+standaloneGlyphs[i].Index {
				t.Fatalf("%q[%d]: index %d != %d", token, i, embeddedTokenGlyphs[i].Index, tokenStart+standaloneGlyphs[i].Index)
			}
			assertNearPixels(t, token+" pos", embeddedTokenGlyphs[i].Position.X-baseX, standaloneGlyphs[i].Position.X)
		}

		embeddedIDs := make([]gpui.GlyphID, len(embeddedTokenGlyphs))
		for i, g := range embeddedTokenGlyphs {
			embeddedIDs[i] = g.ID
		}
		disabledIDs := make([]gpui.GlyphID, len(disabledTokenGlyphs))
		for i, g := range disabledTokenGlyphs {
			disabledIDs[i] = g.ID
		}
		if slices.Equal(embeddedIDs, disabledIDs) {
			t.Fatalf("%q: expected calt ligature glyphs %v to differ from calt=0 %v", token, embeddedIDs, disabledIDs)
		}
		assertNearPixels(t, token+" line width", embedded.Width, disabled.Width)
	}
}

func TestShape_FeatureBoundarySplitsRuns(t *testing.T) {
	ts := newLilexAndPlexTextSystem(t)
	lilexID := mustFontID(t, ts, gpui.NewFont("Lilex"))

	noCaltFont := gpui.NewFont("Lilex")
	noCaltFont.Features = gpui.FontFeaturesDisableLigatures()
	noCaltID := mustFontID(t, ts, noCaltFont)

	var calls []byteRange
	ts.state.fontSystem.shapeFallbackHook = func(startRun, endRun int) {
		calls = append(calls, byteRange{start: startRun, end: endRun})
	}
	defer func() { ts.state.fontSystem.shapeFallbackHook = nil }()

	text := "-> ->"
	runs := []gpui.FontRun{
		{Len: 3, FontID: lilexID},
		{Len: 2, FontID: noCaltID},
	}
	layout := ts.LayoutLine(text, gpui.Px(14.0), runs)
	wantCalls := []byteRange{{start: 0, end: 3}, {start: 3, end: 5}}
	if !slices.Equal(calls, wantCalls) {
		t.Fatalf("feature boundary calls: got %v, want %v", calls, wantCalls)
	}
	if len(layout.Runs) != 2 {
		t.Fatalf("expected 2 shaped runs, got %d", len(layout.Runs))
	}
	if layout.Runs[0].Glyphs[0].ID == layout.Runs[1].Glyphs[0].ID {
		t.Fatalf("expected first run to ligate '->' and second run not to: %v vs %v", layout.Runs[0].Glyphs, layout.Runs[1].Glyphs)
	}
}

func TestShape_TabStopExpansion(t *testing.T) {
	ts := newLilexAndPlexTextSystem(t)
	lilexID := mustFontID(t, ts, gpui.NewFont("Lilex"))

	spaceLayout := ts.LayoutLine(" ", gpui.Px(14.0), []gpui.FontRun{{Len: 1, FontID: lilexID}})
	spaceW := spaceLayout.Width
	tabStop := spaceW * 4

	for _, tc := range []struct {
		text  string
		wantX []gpui.Pixels
		wantW gpui.Pixels
	}{
		{
			text:  "\ta",
			wantX: []gpui.Pixels{0, tabStop},
			wantW: tabStop + spaceW,
		},
		{
			text:  "a\tb",
			wantX: []gpui.Pixels{0, spaceW, tabStop},
			wantW: tabStop + spaceW,
		},
		{
			text:  "abcd\te",
			wantX: []gpui.Pixels{0, spaceW, spaceW * 2, spaceW * 3, tabStop, tabStop * 2},
			wantW: tabStop*2 + spaceW,
		},
		{
			text:  "\t\tx",
			wantX: []gpui.Pixels{0, tabStop, tabStop * 2},
			wantW: tabStop*2 + spaceW,
		},
	} {
		layout := ts.LayoutLine(tc.text, gpui.Px(14.0), []gpui.FontRun{{Len: len(tc.text), FontID: lilexID}})
		glyphs := allGlyphs(layout)
		if len(glyphs) != len(tc.wantX) {
			t.Fatalf("%q: got %d glyphs, want %d", tc.text, len(glyphs), len(tc.wantX))
		}
		for i, wantX := range tc.wantX {
			assertNearPixels(t, tc.text+" glyph x", glyphs[i].Position.X, wantX)
		}
		assertNearPixels(t, tc.text+" width", layout.Width, tc.wantW)
	}
}

func TestShape_MixedBidiVisualOrder(t *testing.T) {
	ts := newLilexAndPlexTextSystem(t)
	plexID := mustFontID(t, ts, gpui.NewFont("IBM Plex Sans"))
	lilexID := mustFontID(t, ts, gpui.NewFont("Lilex"))

	ltrText := "ab אב cd"
	ltrLayout := ts.LayoutLine(ltrText, gpui.Px(14.0), []gpui.FontRun{{Len: len(ltrText), FontID: plexID}})
	ltrGlyphs := allGlyphs(ltrLayout)
	wantLTRIndices := []int{0, 1, 2, 5, 3, 7, 8, 9}
	gotLTRIndices := make([]int, len(ltrGlyphs))
	for i, g := range ltrGlyphs {
		gotLTRIndices[i] = g.Index
		if i > 0 && !(ltrGlyphs[i-1].Position.X < g.Position.X) {
			t.Fatalf("LTR positions not strictly increasing at %d: %v >= %v", i, ltrGlyphs[i-1].Position.X, g.Position.X)
		}
	}
	if !slices.Equal(gotLTRIndices, wantLTRIndices) {
		t.Fatalf("LTR mixed bidi indices: got %v, want %v", gotLTRIndices, wantLTRIndices)
	}

	rtlText := "אב ab גד"
	rtlLayout := ts.LayoutLine(rtlText, gpui.Px(14.0), []gpui.FontRun{
		{Len: len("אב "), FontID: plexID},
		{Len: len("ab"), FontID: lilexID},
		{Len: len(" גד"), FontID: plexID},
	})
	rtlGlyphs := allGlyphs(rtlLayout)
	wantRTLIndices := []int{0, 2, 4, 6, 5, 7, 8, 10}
	gotRTLIndices := make([]int, len(rtlGlyphs))
	for i, g := range rtlGlyphs {
		gotRTLIndices[i] = g.Index
		if i > 0 && !(rtlGlyphs[i-1].Position.X > g.Position.X) {
			t.Fatalf("RTL positions not strictly decreasing at %d: %v <= %v", i, rtlGlyphs[i-1].Position.X, g.Position.X)
		}
	}
	if !slices.Equal(gotRTLIndices, wantRTLIndices) {
		t.Fatalf("RTL mixed bidi indices: got %v, want %v", gotRTLIndices, wantRTLIndices)
	}
}

func TestShape_UserFallbackChain(t *testing.T) {
	ts := newLilexAndPlexTextSystem(t)
	primary := gpui.NewFont("IBM Plex Sans")
	primary.Fallbacks = gpui.Some(gpui.FontFallbacksFromFonts([]string{"Lilex"}))
	primaryID := mustFontID(t, ts, primary)
	lilexID := mustFontID(t, ts, gpui.NewFont("Lilex"))
	wantGlyph, ok := ts.GlyphForChar(lilexID, '─')
	if !ok {
		t.Fatal("expected Lilex to cover U+2500")
	}

	text := "abc─def"
	layout := ts.LayoutLine(text, gpui.Px(14.0), []gpui.FontRun{{Len: len(text), FontID: primaryID}})
	if len(layout.Runs) != 3 {
		t.Fatalf("expected 3 runs (primary, user fallback, primary), got %d", len(layout.Runs))
	}
	if layout.Runs[0].FontID != primaryID || layout.Runs[2].FontID != primaryID {
		t.Fatalf("unexpected outer run font IDs: %v, %v", layout.Runs[0].FontID, layout.Runs[2].FontID)
	}
	if len(layout.Runs[1].Glyphs) != 1 || layout.Runs[1].Glyphs[0].ID != wantGlyph || layout.Runs[1].Glyphs[0].Index != 3 {
		t.Fatalf("unexpected fallback run: %+v", layout.Runs[1])
	}
	glyphs := allGlyphs(layout)
	for i := 1; i < len(glyphs); i++ {
		if !(glyphs[i-1].Position.X < glyphs[i].Position.X) {
			t.Fatalf("positions not increasing at %d: %v >= %v", i, glyphs[i-1].Position.X, glyphs[i].Position.X)
		}
	}
}

func TestShape_SingleRuneSystemFallbackInLongASCIILine(t *testing.T) {
	ts := newLilexAndPlexTextSystem(t)
	plexID := mustFontID(t, ts, gpui.NewFont("IBM Plex Sans"))
	lilexID := mustFontID(t, ts, gpui.NewFont("Lilex"))
	wantFallbackGlyph, ok := ts.GlyphForChar(lilexID, '─')
	if !ok {
		t.Fatal("expected Lilex to cover U+2500")
	}

	prefix := strings.Repeat("hello world ", 40)
	suffix := strings.Repeat(" more ascii text", 40)
	missingRune := "─"
	missingStart := len(prefix)
	missingEnd := missingStart + len(missingRune)
	text := prefix + missingRune + suffix

	var calls []byteRange
	ts.state.fontSystem.shapeFallbackHook = func(startRun, endRun int) {
		calls = append(calls, byteRange{start: startRun, end: endRun})
	}
	defer func() { ts.state.fontSystem.shapeFallbackHook = nil }()

	layout := ts.LayoutLine(text, gpui.Px(14.0), []gpui.FontRun{{Len: len(text), FontID: plexID}})

	if len(calls) < 2 {
		t.Fatalf("expected at least 2 shapeFallback calls (primary + fallback), got %v", calls)
	}
	if calls[0] != (byteRange{start: 0, end: len(text)}) {
		t.Fatalf("primary call range: got %v, want {0 %d}", calls[0], len(text))
	}
	for i, c := range calls[1:] {
		if c != (byteRange{start: missingStart, end: missingEnd}) {
			t.Fatalf("fallback call %d shaped full or wrong range %v, want {%d %d}", i+1, c, missingStart, missingEnd)
		}
	}

	if len(layout.Runs) != 3 {
		t.Fatalf("expected 3 shaped runs, got %d", len(layout.Runs))
	}
	if layout.Runs[0].FontID != plexID || layout.Runs[2].FontID != plexID {
		t.Fatalf("unexpected outer font IDs: %v, %v", layout.Runs[0].FontID, layout.Runs[2].FontID)
	}
	if len(layout.Runs[1].Glyphs) != 1 {
		t.Fatalf("expected 1 fallback glyph, got %d", len(layout.Runs[1].Glyphs))
	}
	fbGlyph := layout.Runs[1].Glyphs[0]
	if fbGlyph.ID != wantFallbackGlyph || fbGlyph.Index != missingStart {
		t.Fatalf("unexpected fallback glyph: %+v (want ID=%d Index=%d)", fbGlyph, wantFallbackGlyph, missingStart)
	}

	glyphs := allGlyphs(layout)
	for i := 1; i < len(glyphs); i++ {
		if !(glyphs[i-1].Index < glyphs[i].Index) {
			t.Fatalf("indices out of order at %d: %d >= %d", i, glyphs[i-1].Index, glyphs[i].Index)
		}
		if !(glyphs[i-1].Position.X < glyphs[i].Position.X) {
			t.Fatalf("positions out of order at %d: %v >= %v", i, glyphs[i-1].Position.X, glyphs[i].Position.X)
		}
	}
	if !(layout.Width > glyphs[len(glyphs)-1].Position.X) {
		t.Fatalf("line width %v <= last glyph X %v", layout.Width, glyphs[len(glyphs)-1].Position.X)
	}
}
