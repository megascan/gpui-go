package gotext

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"runtime"
	"testing"
	"time"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/text/gotext/internal/zeno"
)

func securityTableDir(data []byte) map[string][2]int {
	out := map[string][2]int{}
	n := int(binary.BigEndian.Uint16(data[4:]))
	for i := range n {
		r := data[12+16*i:]
		out[string(r[:4])] = [2]int{int(binary.BigEndian.Uint32(r[8:])), int(binary.BigEndian.Uint32(r[12:]))}
	}
	return out
}

func securityDecreasingLoca(data []byte) []byte {
	mut := bytes.Clone(data)
	tb := securityTableDir(mut)
	head, loca := tb["head"][0], tb["loca"][0]
	if binary.BigEndian.Uint16(mut[head+50:]) == 1 {
		a := binary.BigEndian.Uint32(mut[loca+8:])
		binary.BigEndian.PutUint32(mut[loca+4:], a+64)
	} else {
		a := binary.BigEndian.Uint16(mut[loca+4:])
		binary.BigEndian.PutUint16(mut[loca+2:], a+32)
	}
	return mut
}

func securityTinyImage() image.Image {
	return image.NewNRGBA(image.Rect(0, 0, 2, 2))
}

func TestSecurity_SEC008_PanickingFaceIsUnloadable(t *testing.T) {
	broken := securityDecreasingLoca(ibmPlex)
	db := fontDatabase{}
	db.loadFontData(broken)
	if len(db.faces) != 1 {
		t.Fatalf("faces = %d, want 1", len(db.faces))
	}
	if _, ok := newCosmicFont(&db, 0); ok {
		t.Fatalf("face with decreasing loca loaded")
	}

	ts := NewTextSystemWithoutSystemFonts("")
	if err := ts.AddFonts([][]byte{broken}); err != nil {
		t.Fatalf("AddFonts: %v", err)
	}
	if _, err := ts.FontID(gpui.Font{Family: "IBM Plex Sans", Weight: gpui.FontWeightNormal}); err == nil {
		t.Fatalf("FontID of a panicking face returned no error")
	}

	fb := NewTextSystemWithoutSystemFonts("")
	if err := fb.AddFonts([][]byte{lilex, broken}); err != nil {
		t.Fatalf("AddFonts: %v", err)
	}
	id, err := fb.FontID(gpui.Font{Family: "Lilex", Weight: gpui.FontWeightNormal})
	if err != nil {
		t.Fatalf("FontID: %v", err)
	}
	text := "ab\U0010FFFD中"
	layout := fb.LayoutLine(text, 16, []gpui.FontRun{{Len: len(text), FontID: id}})
	if len(layout.Runs) == 0 {
		t.Fatalf("fallback layout produced no runs")
	}
}

func TestSecurity_SEC009_GlyphSizeNoWrap(t *testing.T) {
	if _, ok := glyphImageBytes(32768, 32768, 4); ok {
		t.Fatalf("32768x32768 RGBA accepted (w*h*4 wraps to 0 in uint32)")
	}
	if _, ok := glyphImageBytes(maxGlyphImageDim+1, 1, 1); ok {
		t.Fatalf("over-wide glyph accepted")
	}
	if n, ok := glyphImageBytes(64, 32, 4); !ok || n != 64*32*4 {
		t.Fatalf("small glyph = %d, %v", n, ok)
	}
	if _, ok := glyphDim(1e12); ok {
		t.Fatalf("huge scaled dimension accepted")
	}
	if n := zeno.FormatSubpixel.BufferSize(32768, 32768); n != 32768*32768*4 {
		t.Fatalf("zeno BufferSize wrapped: %d", n)
	}
	if _, ok := maskBufferSize(zeno.FormatAlpha, 65535, 65535); ok {
		t.Fatalf("65535x65535 mask accepted")
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, securityTinyImage()); err != nil {
		t.Fatal(err)
	}
	pngData := buf.Bytes()
	binary.BigEndian.PutUint32(pngData[16:], 32768)
	binary.BigEndian.PutUint32(pngData[20:], 32768)
	binary.BigEndian.PutUint32(pngData[29:], crc32.ChecksumIEEE(pngData[12:29]))
	data := swashBitmapData{data: pngData, ppem: 16, isPng: true}
	if _, ok := newSwashBitmap(&data, 1000, false); ok {
		t.Fatalf("CBDT PNG with IHDR 32768x32768 accepted")
	}
	if _, _, ok := decodePng(pngData, nil); ok {
		t.Fatalf("decodePng accepted 32768x32768 into an empty target")
	}
	small := swashBitmap{format: swashBitmapFormat{kind: swashBitmapFormatPng}, ppem: 1, width: 2, height: 2}
	if _, _, _, ok := small.scaledSize(1e6); ok {
		t.Fatalf("1e6x upscaled strike accepted")
	}
}

func TestSecurity_SEC010_StrikeCountBounded(t *testing.T) {
	table := make([]byte, 8+2*48)
	binary.BigEndian.PutUint32(table[4:], 0xFFFFFFFF)
	if s := newSwashBitmapStrikes(table, nil, 1000, false, false); s.len != 2 {
		t.Fatalf("CBLC strike count = %d, want 2", s.len)
	}
	if s := newSwashBitmapStrikes(table, nil, 1000, true, false); s.len != (len(table)-8)/4 {
		t.Fatalf("sbix strike count = %d", s.len)
	}

	d := make([]byte, 256)
	const strikeBase = 8
	const arrayOffset = 64
	binary.BigEndian.PutUint32(d[strikeBase:], arrayOffset)
	binary.BigEndian.PutUint32(d[strikeBase+8:], 1)
	binary.BigEndian.PutUint16(d[strikeBase+40:], 0)
	binary.BigEndian.PutUint16(d[strikeBase+42:], 10)
	d[strikeBase+45] = 16
	d[strikeBase+46] = 8
	binary.BigEndian.PutUint16(d[arrayOffset:], 0)
	binary.BigEndian.PutUint16(d[arrayOffset+2:], 10)
	binary.BigEndian.PutUint32(d[arrayOffset+4:], 8)
	binary.BigEndian.PutUint16(d[arrayOffset+8:], 4)
	binary.BigEndian.PutUint16(d[arrayOffset+10:], 5)
	binary.BigEndian.PutUint32(d[arrayOffset+16:], 1)
	done := make(chan struct{})
	go func() {
		getLocation(d, strikeBase, false, 5)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("index format 4 lookup with numGlyphs=1 still looping after 5s")
	}
}

func TestSecurity_SEC011_BitmapDecodeLength(t *testing.T) {
	for _, tc := range []struct {
		name string
		bits uint8
		size uint32
		w, h uint8
		want bool
	}{
		{"8bit_exact", 8, 4, 2, 2, true},
		{"8bit_short", 8, 3, 2, 2, false},
		{"8bit_long", 8, 5, 2, 2, false},
		{"1bit_short", 1, 1, 16, 16, false},
		{"4bit_short", 4, 1, 4, 4, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := make([]byte, 64)
			loc := swashLocation{format: 5, size: tc.size, ppem: 16, bitDepth: tc.bits, width: tc.w, height: tc.h}
			bitmap, ok := loc.get(data, 1000, false)
			if !ok {
				t.Fatalf("location rejected")
			}
			target := resizeBytes(nil, bitmap.format.bufferSize(bitmap.width, bitmap.height))
			var got bool
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("decode panicked: %v", r)
					}
				}()
				got = bitmap.decode(target)
			}()
			if got != tc.want {
				t.Fatalf("decode = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSecurity_COLRLayerCap(t *testing.T) {
	s := newTestTextSystem(t)
	fontID := mustFontID(t, s, gpui.NewFont("IBM Plex Sans"))
	base, ok := s.GlyphForChar(fontID, 'O')
	if !ok {
		t.Fatal("missing glyph 'O'")
	}
	inner, ok := s.GlyphForChar(fontID, 'o')
	if !ok {
		t.Fatal("missing glyph 'o'")
	}

	makeLayers := func(n int) [][2]uint16 {
		out := make([][2]uint16, n)
		for i := range out {
			out[i] = [2]uint16{uint16(base), 0}
		}
		return out
	}

	colrAtCap, cpal := buildColrCpal(uint16(base), makeLayers(maxColorGlyphLayers), [][4]byte{{255, 0, 0, 255}})
	if layers, ok := (swashColorProxy{colr: colrAtCap, cpal: cpal}).layers(uint16(base)); !ok || layers.len != maxColorGlyphLayers {
		t.Fatalf("layers at cap: ok=%v len=%d, want true/%d", ok, layers.len, maxColorGlyphLayers)
	}

	colrOverCap, _ := buildColrCpal(uint16(base), makeLayers(maxColorGlyphLayers+1), [][4]byte{{255, 0, 0, 255}})
	if _, ok := (swashColorProxy{colr: colrOverCap, cpal: cpal}).layers(uint16(base)); ok {
		t.Fatalf("COLR glyph with %d layers accepted", maxColorGlyphLayers+1)
	}

	colr20k, _ := buildColrCpal(uint16(base), makeLayers(20000), [][4]byte{{255, 0, 0, 255}})
	if _, ok := (swashColorProxy{colr: colr20k, cpal: cpal}).layers(uint16(base)); ok {
		t.Fatal("COLR glyph with 20000 layers accepted")
	}

	loaded := s.state.loadedFonts[fontID].font
	saved := loaded.color
	defer func() { loaded.color = saved }()

	loaded.color = swashColorProxy{colr: colr20k, cpal: cpal}
	params := gpui.RenderGlyphParams{FontID: fontID, GlyphID: base, FontSize: 32, ScaleFactor: 1, IsEmoji: true}

	image, err := s.state.renderGlyphImage(params)
	if err != nil {
		t.Fatalf("renderGlyphImage: %v", err)
	}
	if image.source != swashSourceOutline || image.content != swashContentMask {
		t.Fatalf("20000-layer COLR rendered as source=%d content=%d, want monochrome outline fallback", image.source, image.content)
	}

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	bounds, err := s.GlyphRasterBounds(params)
	if err != nil {
		t.Fatalf("GlyphRasterBounds: %v", err)
	}
	size, data, err := s.RasterizeGlyph(params, bounds)
	elapsed := time.Since(start)
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatalf("RasterizeGlyph: %v", err)
	}
	if len(data) != int(size.Width*size.Height) {
		t.Fatalf("fallback raster len=%d, want %d (monochrome %dx%d)", len(data), int(size.Width*size.Height), size.Width, size.Height)
	}
	if alloc := after.TotalAlloc - before.TotalAlloc; alloc > 4<<20 {
		t.Fatalf("excessive allocation %d bytes for rejected 20000-layer COLR glyph", alloc)
	}
	if elapsed > time.Second {
		t.Fatalf("excessive latency %v for rejected 20000-layer COLR glyph", elapsed)
	}

	colrNormal, cpalNormal := buildColrCpal(uint16(base), [][2]uint16{{uint16(base), 0}, {uint16(inner), 0xFFFF}}, [][4]byte{{255, 0, 0, 255}})
	loaded.color = swashColorProxy{colr: colrNormal, cpal: cpalNormal}
	colorImg, err := s.state.renderGlyphImage(params)
	if err != nil {
		t.Fatalf("normal COLR renderGlyphImage: %v", err)
	}
	if colorImg.source != swashSourceColorOutline || colorImg.content != swashContentColor {
		t.Fatalf("normal COLR rendered as source=%d content=%d", colorImg.source, colorImg.content)
	}
	colorBounds, err := s.GlyphRasterBounds(params)
	if err != nil {
		t.Fatalf("normal COLR GlyphRasterBounds: %v", err)
	}
	colorSize, colorData, err := s.RasterizeGlyph(params, colorBounds)
	if err != nil {
		t.Fatalf("normal COLR RasterizeGlyph: %v", err)
	}
	if len(colorData) != int(colorSize.Width*colorSize.Height*4) {
		t.Fatalf("normal COLR len=%d, want %d", len(colorData), int(colorSize.Width*colorSize.Height*4))
	}
}

func TestSecurity_OutlineBudgetAndScratchRelease(t *testing.T) {
	s := newTestTextSystem(t)
	fontID := mustFontID(t, s, gpui.NewFont("IBM Plex Sans"))
	gid, ok := s.GlyphForChar(fontID, 'O')
	if !ok {
		t.Fatal("missing glyph 'O'")
	}
	loaded := s.state.loadedFonts[fontID].font
	cx := newSwashScaleContext()
	scaler := cx.builder(loaded, 32)

	if !scaler.scaleOutline(uint16(gid)) {
		t.Fatal("baseline scaleOutline failed")
	}
	glyphPoints := len(cx.outline.points)
	glyphVerbs := len(cx.outline.verbs)
	if glyphPoints == 0 || glyphVerbs == 0 {
		t.Fatalf("unexpected empty outline: points=%d verbs=%d", glyphPoints, glyphVerbs)
	}

	cx.outline.clear()
	cx.outline.points = make([]zeno.Point, maxOutlinePoints-glyphPoints)
	cx.outline.verbs = make([]zeno.Verb, maxOutlineVerbs-glyphVerbs)
	cx.outline.verbs[len(cx.outline.verbs)-1] = zeno.VerbClose
	if !scaler.scaleOutlineImpl(uint16(gid), 0, false) {
		t.Fatal("outline fitting exact point and verb budget was rejected")
	}
	if len(cx.outline.points) != maxOutlinePoints || len(cx.outline.verbs) != maxOutlineVerbs {
		t.Fatalf("exact budget counts: points=%d verbs=%d, want %d/%d", len(cx.outline.points), len(cx.outline.verbs), maxOutlinePoints, maxOutlineVerbs)
	}

	cx.outline.clear()
	cx.outline.points = make([]zeno.Point, maxOutlinePoints-glyphPoints+1)
	cx.outline.verbs = []zeno.Verb{zeno.VerbClose}
	if scaler.scaleOutlineImpl(uint16(gid), 0, false) {
		t.Fatal("outline exceeding maxOutlinePoints was accepted")
	}
	if len(cx.outline.points) != 0 || len(cx.outline.verbs) != 0 || len(cx.outline.layers) != 0 {
		t.Fatalf("partial outline retained after point budget failure: points=%d verbs=%d layers=%d", len(cx.outline.points), len(cx.outline.verbs), len(cx.outline.layers))
	}

	cx.outline.clear()
	cx.outline.points = nil
	cx.outline.verbs = make([]zeno.Verb, maxOutlineVerbs-glyphVerbs+1)
	cx.outline.verbs[len(cx.outline.verbs)-1] = zeno.VerbClose
	if scaler.scaleOutlineImpl(uint16(gid), 0, false) {
		t.Fatal("outline exceeding maxOutlineVerbs was accepted")
	}
	if len(cx.outline.points) != 0 || len(cx.outline.verbs) != 0 || len(cx.outline.layers) != 0 {
		t.Fatalf("partial outline retained after verb budget failure: points=%d verbs=%d layers=%d", len(cx.outline.points), len(cx.outline.verbs), len(cx.outline.layers))
	}

	atGlyph, ok := s.GlyphForChar(fontID, '@')
	if ok {
		cx.outline.clear()
		if scaler.scaleOutline(uint16(atGlyph)) && len(cx.outline.points) > 0 {
			needed := maxOutlinePoints/len(cx.outline.points) + 1
			if needed <= maxColorGlyphLayers {
				layers := make([][2]uint16, needed)
				for i := range layers {
					layers[i] = [2]uint16{uint16(atGlyph), 0}
				}
				colr, cpal := buildColrCpal(uint16(atGlyph), layers, [][4]byte{{255, 0, 0, 255}})
				saved := loaded.color
				loaded.color = swashColorProxy{colr: colr, cpal: cpal}
				ok := scaler.scaleColorOutlineImpl(uint16(atGlyph))
				loaded.color = saved
				if ok {
					t.Fatalf("COLR glyph with %d layers exceeding outline point budget was accepted", needed)
				}
				if len(cx.outline.points) != 0 || len(cx.outline.verbs) != 0 || len(cx.outline.layers) != 0 {
					t.Fatalf("partial outline retained after COLR budget failure: points=%d verbs=%d layers=%d", len(cx.outline.points), len(cx.outline.verbs), len(cx.outline.layers))
				}
			}
		}
	}

	var o swashOutline
	o.points = make([]zeno.Point, 10, maxRetainedOutlinePoints)
	o.verbs = make([]zeno.Verb, 10, maxRetainedOutlineVerbs)
	o.layers = make([]swashLayerData, 2, maxRetainedOutlineLayers)
	o.clear()
	if len(o.points) != 0 || cap(o.points) != maxRetainedOutlinePoints {
		t.Fatalf("small points buffer not retained: len=%d cap=%d", len(o.points), cap(o.points))
	}
	if len(o.verbs) != 0 || cap(o.verbs) != maxRetainedOutlineVerbs {
		t.Fatalf("small verbs buffer not retained: len=%d cap=%d", len(o.verbs), cap(o.verbs))
	}
	if len(o.layers) != 0 || cap(o.layers) != maxRetainedOutlineLayers {
		t.Fatalf("small layers buffer not retained: len=%d cap=%d", len(o.layers), cap(o.layers))
	}

	o.points = make([]zeno.Point, 10, maxRetainedOutlinePoints+1)
	o.verbs = make([]zeno.Verb, 10, maxRetainedOutlineVerbs+1)
	o.layers = make([]swashLayerData, 2, maxRetainedOutlineLayers+1)
	o.clear()
	if o.points != nil || cap(o.points) != 0 {
		t.Fatalf("oversized points buffer not released: cap=%d", cap(o.points))
	}
	if o.verbs != nil || cap(o.verbs) != 0 {
		t.Fatalf("oversized verbs buffer not released: cap=%d", cap(o.verbs))
	}
	if o.layers != nil || cap(o.layers) != 0 {
		t.Fatalf("oversized layers buffer not released: cap=%d", cap(o.layers))
	}
}
