package gpui

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/xo/okage"
	"github.com/xo/okage/svg"
)

//go:embed text/gotext/testdata/fonts/ibm-plex-sans_IBMPlexSans-Regular.ttf
var svgRendererTestIBMPlexRegular []byte

//go:embed text/gotext/testdata/fonts/lilex_Lilex-Regular.ttf
var svgRendererTestLilexRegular []byte

func svgRendererTestMust[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func TestSvgRenderer_RendersParsedSvgAtRequestedSize(t *testing.T) {
	renderer := NewSvgRenderer(NoAssets{})
	parsed := svgRendererTestMust(renderer.ParseSvg([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24pt" height="12pt"></svg>`)))
	requestedSize := NewSize(DevicePixels(24), DevicePixels(12))
	image := svgRendererTestMust(renderer.RenderParsed(parsed, SvgSizeExactSize(requestedSize)))

	if got := image.Size(0); got != requestedSize {
		t.Fatalf("size = %v, want %v", got, requestedSize)
	}
}

func TestSvgRenderer_PreservesAspectRatioForWidthConstrainedSize(t *testing.T) {
	renderer := NewSvgRenderer(NoAssets{})
	parsed := svgRendererTestMust(renderer.ParseSvg([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24pt" height="12pt"></svg>`)))
	image := svgRendererTestMust(renderer.RenderParsed(parsed, SvgSizeSize(NewSize(DevicePixels(24), DevicePixels(24)))))

	if got, want := image.Size(0), NewSize(DevicePixels(24), DevicePixels(12)); got != want {
		t.Fatalf("size = %v, want %v", got, want)
	}
}

func TestSvgRenderer_MeasuredTextWidthMatchesRasterizedAdvance(t *testing.T) {
	renderer := NewSvgRenderer(svgRendererTestBundledFonts{})
	font := SvgTextFont{
		Family: "IBM Plex Sans",
		Size:   40.,
		Weight: "normal",
		Style:  "normal",
	}
	frameWidth := svgRendererTestRasterizedTextWidth(t, renderer, "MM")
	if !(frameWidth > 0.) {
		t.Fatalf("frame width = %v", frameWidth)
	}

	for _, text := range []string{"MMMM", " ", "   ", " ", "​", "M​"} {
		measured := svgRendererTestMust(renderer.MeasureTextWidth(text, font))
		rasterized := svgRendererTestRasterizedTextWidth(t, renderer, "M"+text+"M") - frameWidth
		if svgTestAbs(measured-rasterized) > 1. {
			t.Fatalf("%q measured %vpx, rasterized %vpx", text, measured, rasterized)
		}
	}
	if a, b := svgRendererTestMust(renderer.MeasureTextWidth("M​", font)), svgRendererTestMust(renderer.MeasureTextWidth("M", font)); a != b {
		t.Fatalf("width of M+ZWSP = %v, width of M = %v", a, b)
	}
	if w := svgRendererTestMust(renderer.MeasureTextWidth("<&\"\u0001>", font)); !(w > 0.) {
		t.Fatalf("escaped width = %v", w)
	}
}

func TestSvgRenderer_OwnsFontBytesWithinBudget(t *testing.T) {
	dir := t.TempDir()
	fontPath := func(name string) string {
		return filepath.Join(dir, fmt.Sprintf("gpui-svg-renderer-%d-%s.ttf", os.Getpid(), name))
	}
	plexPath, lilexPath := fontPath("plex"), fontPath("lilex")
	if err := os.WriteFile(plexPath, svgRendererTestIBMPlexRegular, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lilexPath, svgRendererTestLilexRegular, 0o644); err != nil {
		t.Fatal(err)
	}
	files := newFontFileDatabase()
	files.loadFontFile(plexPath)
	files.loadFontFile(lilexPath)
	fonts := &fontDatabase{
		database:            files.database,
		faceFiles:           files.faceFiles,
		ownedFaces:          map[svg.FontID]svg.FontID{},
		remainingOwnedBytes: uint64(len(svgRendererTestIBMPlexRegular)),
		fallbackFaces:       map[fallbackFaceKey]Option[svg.FontID]{},
	}
	db := fonts.database.Clone()
	var faceIDs []svg.FontID
	for face := range db.Faces() {
		faceIDs = append(faceIDs, face.ID)
	}
	plexID, lilexID := faceIDs[0], faceIDs[1]

	ownedPlexID := fonts.ownedFace(db, plexID)
	ownedLilexID := fonts.ownedFace(db, lilexID)
	if err := os.WriteFile(plexPath, []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	dataLen := func(id svg.FontID) Option[int] {
		data, _, ok := db.FaceData(id)
		if !ok {
			return None[int]()
		}
		return Some(len(data))
	}
	dataLens := [2]Option[int]{dataLen(plexID), dataLen(ownedPlexID)}

	if want := [2]Option[int]{Some(7), Some(len(svgRendererTestIBMPlexRegular))}; dataLens != want {
		t.Fatalf("data lengths = %v, want %v", dataLens, want)
	}
	if ownedLilexID != lilexID {
		t.Fatalf("owned lilex = %v, want %v", ownedLilexID, lilexID)
	}
	if fonts.remainingOwnedBytes != 0 {
		t.Fatalf("remaining owned bytes = %d", fonts.remainingOwnedBytes)
	}
	if got := fonts.ownedFace(db, plexID); got != ownedPlexID {
		t.Fatalf("owned plex = %v, want %v", got, ownedPlexID)
	}
}

func TestSvgRenderer_FallbackFacesAreRememberedUntilExcluded(t *testing.T) {
	database := svgRendererTestDBWithBundledFonts()
	var faceIDs []svg.FontID
	for face := range database.Faces() {
		faceIDs = append(faceIDs, face.ID)
	}
	base, fallback := faceIDs[0], faceIDs[1]
	fontdb := &fontDatabase{
		database:            database,
		faceFiles:           map[svg.FontID]string{},
		ownedFaces:          map[svg.FontID]svg.FontID{},
		remainingOwnedBytes: 0,
		fallbackFaces:       map[fallbackFaceKey]Option[svg.FontID]{},
	}
	selections := 0
	fallbackFace := func(ch rune, fonts []svg.FontID) Option[svg.FontID] {
		id, ok := cachedFallbackFace(fontdb, ch, fonts, func(excluded []svg.FontID) (svg.FontID, bool) {
			selections++
			if slices.Contains(excluded, fallback) {
				return 0, false
			}
			return fallback, true
		})
		if !ok {
			return None[svg.FontID]()
		}
		return Some(id)
	}

	check := func(got, want Option[svg.FontID]) {
		t.Helper()
		if got != want {
			t.Fatalf("face = %v, want %v", got, want)
		}
	}
	checkSelections := func(want int) {
		t.Helper()
		if selections != want {
			t.Fatalf("selections = %d, want %d", selections, want)
		}
	}
	check(fallbackFace('x', []svg.FontID{base}), Some(fallback))
	check(fallbackFace('x', []svg.FontID{base}), Some(fallback))
	checkSelections(1)
	check(fallbackFace('x', []svg.FontID{base, fallback}), None[svg.FontID]())
	checkSelections(2)
	check(fallbackFace('y', []svg.FontID{base, fallback}), None[svg.FontID]())
	checkSelections(4)
	check(fallbackFace('y', []svg.FontID{base}), Some(fallback))
	checkSelections(4)
}

func svgRendererTestDBWithBundledFonts() *svg.FontDatabase {
	db := svg.NewFontDatabase()
	db.LoadFontData(slices.Clone(svgRendererTestIBMPlexRegular))
	db.LoadFontData(slices.Clone(svgRendererTestLilexRegular))
	return db
}

func TestSvgRenderer_TextWithSplitGlyphClustersInMixedFontsDoesNotPanic(t *testing.T) {
	db := svg.NewFontDatabase()
	db.LoadFontData(slices.Clone(svgRendererTestIBMPlexRegular))
	db.LoadFontData(slices.Clone(svgRendererTestLilexRegular))

	zalgo := "é̂̃̄̆̇̈̊"
	data := fmt.Sprintf(`<svg viewBox="0 0 200 200" xmlns="http://www.w3.org/2000/svg"><text font-family="Lilex" font-size="32">%s<tspan font-family="IBM Plex Sans">%s</tspan></text></svg>`, zalgo, zalgo)

	if _, err := svg.FromData([]byte(data), svg.WithFontDatabase(db)); err != nil {
		t.Fatalf("SVG with mixed-font text should parse: %v", err)
	}
}

func TestSvgRenderer_IsEmojiPresentation(t *testing.T) {
	cases := []struct {
		s        string
		expected bool
	}{
		{"a", false},
		{"Z", false},
		{"1", false},
		{"#", false},
		{"*", false},
		{"漢", false},
		{"中", false},
		{"カ", false},
		{"©", false},
		{"♥", false},
		{"😀", true},
		{"✅", true},
		{"🇺🇸", true},
		{"©️", false},
		{"♥️", false},
		{"1️⃣", false},
	}
	for _, c := range cases {
		first := []rune(c.s)[0]
		if got := isEmojiPresentation(first); got != c.expected {
			t.Fatalf("for char %q: got %v, want %v", first, got, c.expected)
		}
	}
}

func TestSvgRenderer_FixGenericFontFamiliesSetsAllFamilies(t *testing.T) {
	db := svgRendererTestDBWithBundledFonts()
	fixGenericFontFamilies(db)

	families := []svg.FontFamilyKind{
		svg.FontFamilySansSerif,
		svg.FontFamilySerif,
		svg.FontFamilyMonospace,
		svg.FontFamilyCursive,
		svg.FontFamilyFantasy,
	}

	for _, family := range families {
		if _, ok := db.Query(normalFontQuery(svg.FontFamily{Kind: family})); !ok {
			t.Fatalf("Expected generic family %v to resolve after fix_generic_font_families", family)
		}
	}
}

func TestSvgRenderer_SelectEmojiFontSkipsFamilyWithoutGlyph(t *testing.T) {
	db := svgRendererTestDBWithBundledFonts()

	ibmPlexSans, ok := db.Query(normalFontQuery(svg.FontFamily{Kind: svg.FontFamilyNamed, Name: "IBM Plex Sans"}))
	if !ok {
		t.Fatal("IBM Plex Sans should resolve")
	}
	lilex, ok := db.Query(normalFontQuery(svg.FontFamily{Kind: svg.FontFamilyNamed, Name: "Lilex"}))
	if !ok {
		t.Fatal("Lilex should resolve")
	}
	selected, ok := selectEmojiFont('│', nil, db, []string{"IBM Plex Sans", "Lilex"})
	if !ok {
		t.Fatal("a font should be selected")
	}

	if selected != lilex {
		t.Fatalf("selected = %v, want %v", selected, lilex)
	}
	if fontHasChar(db, ibmPlexSans, '│') {
		t.Fatal("IBM Plex Sans should not have │")
	}
	if !fontHasChar(db, selected, '│') {
		t.Fatal("the selected font should have │")
	}
}

func TestSvgRenderer_FixGenericFontFamiliesMonospaceResolvesToLilex(t *testing.T) {
	db := svgRendererTestDBWithBundledFonts()
	fixGenericFontFamilies(db)

	id, ok := db.Query(normalFontQuery(svg.FontFamily{Kind: svg.FontFamilyMonospace}))
	if !ok {
		t.Fatal("Monospace should resolve")
	}
	face, ok := db.Face(id)
	if !ok {
		t.Fatal("Face should exist")
	}
	if !slices.ContainsFunc(face.Families, func(name svg.FontFamilyName) bool { return strings.Contains(name.Name, "Lilex") }) {
		t.Fatalf("Monospace should map to Lilex, got %v", face.Families)
	}
}

type svgRendererTestBundledFonts struct{}

func (svgRendererTestBundledFonts) Load(path string) ([]byte, bool, error) {
	switch path {
	case "fonts/ibm-plex-sans/IBMPlexSans-Regular.ttf":
		return svgRendererTestIBMPlexRegular, true, nil
	case "fonts/lilex/Lilex-Regular.ttf":
		return svgRendererTestLilexRegular, true, nil
	}
	return nil, false, nil
}

func (svgRendererTestBundledFonts) List(string) ([]SharedString, error) {
	return nil, nil
}

func svgRendererTestRasterizedTextWidth(t *testing.T, renderer SvgRenderer, text string) float32 {
	t.Helper()
	data := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="400" height="60"><text xml:space="preserve" x="10" y="45" font-family="IBM Plex Sans" font-size="40">%s</text></svg>`, text)
	pixmap := svgRendererTestMust(renderer.renderPixmap([]byte(data), SvgSizeScaleFactor(1.)))
	return svgRendererTestInkedWidth(pixmap)
}

func svgRendererTestInkedWidth(pixmap *okage.Pixmap) float32 {
	width := int(pixmap.Width())
	data := pixmap.Data()
	pixels := len(data) / 4
	first, last := -1, -1
	for column := range width {
		for i := column; i < pixels; i += width {
			if data[i*4+3] > 0 {
				if first < 0 {
					first = column
				}
				last = column
				break
			}
		}
	}
	if first < 0 {
		return 0.
	}
	return float32(last - first + 1)
}

type svgRendererTestMapAssets map[string][]byte

func (m svgRendererTestMapAssets) Load(path string) ([]byte, bool, error) {
	data, ok := m[path]
	return data, ok, nil
}

func (m svgRendererTestMapAssets) List(string) ([]SharedString, error) {
	return nil, nil
}

var benchmarkSampleSvg = []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5">
<path d="M12 2L2 7l10 5 10-5-10-5z"/>
<path d="M2 17l10 5 10-5"/>
<path d="M2 12l10 5 10-5"/>
<circle cx="12" cy="12" r="9"/>
<rect x="4" y="4" width="16" height="16" rx="2"/>
<path d="M6 6l12 12M18 6L6 18"/>
<path d="M8 3h8v18H8z"/>
<path d="M3 8h18v8H3z"/>
</svg>`)

func BenchmarkSvgRenderer_RenderAlphaMaskMultiSize(b *testing.B) {
	renderer := NewSvgRenderer(svgRendererTestMapAssets{
		"icons/sample.svg": benchmarkSampleSvg,
	})
	sizes := []Size[DevicePixels]{
		NewSize(DevicePixels(16), DevicePixels(16)),
		NewSize(DevicePixels(20), DevicePixels(20)),
		NewSize(DevicePixels(24), DevicePixels(24)),
		NewSize(DevicePixels(32), DevicePixels(32)),
		NewSize(DevicePixels(48), DevicePixels(48)),
		NewSize(DevicePixels(64), DevicePixels(64)),
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		params := RenderSvgParams{
			Path: "icons/sample.svg",
			Size: sizes[i%len(sizes)],
		}
		if _, _, ok, err := renderer.renderAlphaMask(params, nil); err != nil || !ok {
			b.Fatalf("renderAlphaMask failed: ok=%v err=%v", ok, err)
		}
	}
}

func BenchmarkSvgRenderer_ConcurrentFontOwnership(b *testing.B) {
	dir := b.TempDir()
	fontBytes := [][]byte{
		svgRendererTestIBMPlexRegular,
		svgRendererTestLilexRegular,
		svgRendererTestIBMPlexRegular,
		svgRendererTestLilexRegular,
	}
	paths := make([]string, len(fontBytes))
	for i, data := range fontBytes {
		p := filepath.Join(dir, fmt.Sprintf("bench-font-%d.ttf", i))
		if err := os.WriteFile(p, data, 0o644); err != nil {
			b.Fatal(err)
		}
		paths[i] = p
	}
	baseFiles := newFontFileDatabase()
	for _, p := range paths {
		baseFiles.loadFontFile(p)
	}
	var faceIDs []svg.FontID
	for face := range baseFiles.database.Faces() {
		faceIDs = append(faceIDs, face.ID)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		b.StopTimer()
		files := baseFiles.clone()
		fonts := &fontDatabase{
			database:            files.database,
			faceFiles:           files.faceFiles,
			ownedFaces:          map[svg.FontID]svg.FontID{},
			remainingOwnedBytes: maxOwnedFontBytes,
			fallbackFaces:       map[fallbackFaceKey]Option[svg.FontID]{},
		}
		dbs := make([]*svg.FontDatabase, len(faceIDs))
		for i := range faceIDs {
			dbs[i] = fonts.database.Clone()
		}
		b.StartTimer()

		var wg sync.WaitGroup
		wg.Add(len(faceIDs))
		for i, id := range faceIDs {
			go func(idx int, faceID svg.FontID) {
				defer wg.Done()
				_ = fonts.ownedFace(dbs[idx], faceID)
			}(i, id)
		}
		wg.Wait()
	}
}

type svgRendererCountingAssets struct {
	data  map[string][]byte
	loads atomic.Int32
}

func (a *svgRendererCountingAssets) Load(path string) ([]byte, bool, error) {
	a.loads.Add(1)
	b, ok := a.data[path]
	return b, ok, nil
}

func (a *svgRendererCountingAssets) List(string) ([]SharedString, error) {
	return nil, nil
}

func TestSvgRenderer_RenderAlphaMaskCachesParsedSvgAcrossSizes(t *testing.T) {
	assets := &svgRendererCountingAssets{
		data: map[string][]byte{
			"icons/sample.svg": benchmarkSampleSvg,
		},
	}
	renderer := NewSvgRenderer(assets)
	rendererCopy := renderer

	sizes := []Size[DevicePixels]{
		NewSize(DevicePixels(16), DevicePixels(16)),
		NewSize(DevicePixels(24), DevicePixels(24)),
		NewSize(DevicePixels(48), DevicePixels(48)),
		NewSize(DevicePixels(64), DevicePixels(64)),
	}
	var firstParsed *ParsedSvg
	for i, sz := range sizes {
		r := renderer
		if i%2 == 1 {
			r = rendererCopy
		}
		gotSize, mask, ok, err := r.renderAlphaMask(RenderSvgParams{
			Path: "icons/sample.svg",
			Size: sz,
		}, nil)
		if err != nil || !ok {
			t.Fatalf("size %v: ok=%v err=%v", sz, ok, err)
		}
		if gotSize != sz {
			t.Fatalf("size %v: got %v", sz, gotSize)
		}
		if len(mask) != int(sz.Width)*int(sz.Height) {
			t.Fatalf("size %v: mask len = %d, want %d", sz, len(mask), int(sz.Width)*int(sz.Height))
		}
		cached, cachedOK := renderer.parsedCache.get("icons/sample.svg")
		if !cachedOK || cached == nil {
			t.Fatal("expected parsed SVG to be cached")
		}
		if i == 0 {
			firstParsed = cached
		} else if cached != firstParsed {
			t.Fatal("expected cached ParsedSvg pointer to be reused across sizes")
		}
	}
	if loads := assets.loads.Load(); loads != 1 {
		t.Fatalf("assetSource.Load calls = %d, want 1", loads)
	}

	lru := newParsedSvgCache(2)
	p1, p2, p3 := &ParsedSvg{}, &ParsedSvg{}, &ParsedSvg{}
	lru.put("a", p1)
	lru.put("b", p2)
	if got, ok := lru.get("a"); !ok || got != p1 {
		t.Fatal("expected key a to remain cached")
	}
	lru.put("c", p3)
	if _, ok := lru.get("b"); ok {
		t.Fatal("expected least-recently-used key b to be evicted")
	}
	if got, ok := lru.get("a"); !ok || got != p1 {
		t.Fatal("expected recently-used key a to survive eviction")
	}
	if got, ok := lru.get("c"); !ok || got != p3 {
		t.Fatal("expected newly-inserted key c to be cached")
	}
}

func TestSvgRenderer_OwnedFaceReleasesLockDuringIOAndDeduplicates(t *testing.T) {
	dir := t.TempDir()
	plexPath := filepath.Join(dir, "plex.ttf")
	lilexPath := filepath.Join(dir, "lilex.ttf")
	if err := os.WriteFile(plexPath, svgRendererTestIBMPlexRegular, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lilexPath, svgRendererTestLilexRegular, 0o644); err != nil {
		t.Fatal(err)
	}

	files := newFontFileDatabase()
	files.loadFontFile(plexPath)
	files.loadFontFile(lilexPath)
	var faceIDs []svg.FontID
	for face := range files.database.Faces() {
		faceIDs = append(faceIDs, face.ID)
	}
	plexID, lilexID := faceIDs[0], faceIDs[1]

	var plexReads, lilexReads atomic.Int32
	plexStarted := make(chan struct{})
	releasePlex := make(chan struct{})
	var startOnce sync.Once

	totalBudget := uint64(len(svgRendererTestIBMPlexRegular) + len(svgRendererTestLilexRegular))
	fonts := &fontDatabase{
		database:            files.database,
		faceFiles:           files.faceFiles,
		ownedFaces:          map[svg.FontID]svg.FontID{},
		inFlightFiles:       map[string]*inFlightFontLoad{},
		remainingOwnedBytes: totalBudget,
		fallbackFaces:       map[fallbackFaceKey]Option[svg.FontID]{},
		readFontFile: func(path string, maxBytes uint64) ([]byte, error) {
			switch path {
			case plexPath:
				plexReads.Add(1)
				startOnce.Do(func() { close(plexStarted) })
				<-releasePlex
			case lilexPath:
				lilexReads.Add(1)
			}
			return readFontFileWithinBudget(path, maxBytes)
		},
	}

	db1 := fonts.database.Clone()
	db2 := fonts.database.Clone()
	db3 := fonts.database.Clone()

	var owned1, owned2 svg.FontID
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		owned1 = fonts.ownedFace(db1, plexID)
	}()
	go func() {
		defer wg.Done()
		owned2 = fonts.ownedFace(db2, plexID)
	}()

	<-plexStarted

	if !fonts.mu.TryLock() {
		t.Fatal("fontdb.mu remained locked during font file I/O")
	}
	fonts.mu.Unlock()

	ownedLilex := fonts.ownedFace(db3, lilexID)
	if ownedLilex == lilexID {
		t.Fatal("expected lilex font to be owned while plex I/O was in progress")
	}

	close(releasePlex)
	wg.Wait()

	if reads := plexReads.Load(); reads != 1 {
		t.Fatalf("plex read count = %d, want 1", reads)
	}
	if reads := lilexReads.Load(); reads != 1 {
		t.Fatalf("lilex read count = %d, want 1", reads)
	}
	if owned1 == plexID || owned1 != owned2 {
		t.Fatalf("concurrent ownedFace returned (%v, %v), want identical owned ID != %v", owned1, owned2, plexID)
	}
	if fonts.remainingOwnedBytes != 0 {
		t.Fatalf("remainingOwnedBytes = %d, want 0", fonts.remainingOwnedBytes)
	}

	budgetFiles := newFontFileDatabase()
	budgetFiles.loadFontFile(plexPath)
	budgetFiles.loadFontFile(lilexPath)
	var budgetIDs []svg.FontID
	for face := range budgetFiles.database.Faces() {
		budgetIDs = append(budgetIDs, face.ID)
	}
	budget := uint64(max(len(svgRendererTestIBMPlexRegular), len(svgRendererTestLilexRegular)))
	bothStarted := make(chan struct{}, 2)
	releaseBoth := make(chan struct{})
	budgetFonts := &fontDatabase{
		database:            budgetFiles.database,
		faceFiles:           budgetFiles.faceFiles,
		ownedFaces:          map[svg.FontID]svg.FontID{},
		inFlightFiles:       map[string]*inFlightFontLoad{},
		remainingOwnedBytes: budget,
		fallbackFaces:       map[fallbackFaceKey]Option[svg.FontID]{},
		readFontFile: func(path string, maxBytes uint64) ([]byte, error) {
			bothStarted <- struct{}{}
			<-releaseBoth
			return readFontFileWithinBudget(path, maxBytes)
		},
	}
	bdb1 := budgetFonts.database.Clone()
	bdb2 := budgetFonts.database.Clone()
	var bOwned1, bOwned2 svg.FontID
	var bwg sync.WaitGroup
	bwg.Add(2)
	go func() {
		defer bwg.Done()
		bOwned1 = budgetFonts.ownedFace(bdb1, budgetIDs[0])
	}()
	go func() {
		defer bwg.Done()
		bOwned2 = budgetFonts.ownedFace(bdb2, budgetIDs[1])
	}()
	<-bothStarted
	<-bothStarted
	close(releaseBoth)
	bwg.Wait()

	ownedCount := 0
	if bOwned1 != budgetIDs[0] {
		ownedCount++
	}
	if bOwned2 != budgetIDs[1] {
		ownedCount++
	}
	if ownedCount != 1 {
		t.Fatalf("concurrent budget-limited owned count = %d, want 1", ownedCount)
	}
	if budgetFonts.remainingOwnedBytes > budget {
		t.Fatalf("remainingOwnedBytes underflowed: %d > %d", budgetFonts.remainingOwnedBytes, budget)
	}
}

func TestSvgRenderer_NewAppPrewarmsSystemFontDBOnBackgroundExecutor(t *testing.T) {
	origLoaded := systemFontDBLoaded.Load()
	origVal := systemFontDBVal
	origLoader := loadSystemFontDB
	t.Cleanup(func() {
		systemFontDBOnce = sync.Once{}
		systemFontDBVal = origVal
		loadSystemFontDB = origLoader
		if origLoaded {
			systemFontDBOnce.Do(func() {})
			systemFontDBLoaded.Store(true)
		} else {
			systemFontDBLoaded.Store(false)
		}
	})

	resetSystemFontDB := func(loader func() *fontFileDatabase) {
		systemFontDBOnce = sync.Once{}
		systemFontDBVal = nil
		systemFontDBLoaded.Store(false)
		loadSystemFontDB = loader
	}

	var loadCalls atomic.Int32
	stubLoader := func() *fontFileDatabase {
		loadCalls.Add(1)
		db := newFontFileDatabase()
		db.database.LoadFontData(slices.Clone(svgRendererTestIBMPlexRegular))
		return db
	}

	resetSystemFontDB(stubLoader)
	_ = NewSvgRenderer(NoAssets{})
	if calls := loadCalls.Load(); calls != 0 {
		t.Fatalf("NewSvgRenderer directly triggered %d system font loads, want 0", calls)
	}

	dispatcher, _, app := createExecutorTestApp()
	if calls := loadCalls.Load(); calls != 0 {
		t.Fatalf("newApp loaded system fonts synchronously (%d calls), want 0 before bgExecutor runs", calls)
	}

	dispatcher.RunUntilParked()
	if calls := loadCalls.Load(); calls != 1 {
		t.Fatalf("loadSystemFontDB calls after bgExecutor drain = %d, want 1", calls)
	}

	borrow := app.Borrow()
	renderer := borrow.Get().svgRenderer
	borrow.Release()

	textSvg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="120" height="40"><text x="4" y="24" font-family="IBM Plex Sans" font-size="16">hello</text></svg>`)
	if _, err := renderer.ParseSvg(textSvg); err != nil {
		t.Fatalf("ParseSvg with text failed: %v", err)
	}
	if calls := loadCalls.Load(); calls != 1 {
		t.Fatalf("loadSystemFontDB calls after text SVG parse = %d, want 1", calls)
	}
}
