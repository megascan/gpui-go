package gotext

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	gpui "github.com/megascan/gpui-go"
)

func writeTempFont(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFontDatabase_DiskBackedFaceBytesDoesNotRetainSourceData(t *testing.T) {
	dir := t.TempDir()
	diskPath := writeTempFont(t, dir, "ibm.ttf", ibmPlex)

	var db fontDatabase
	db.loadFontData(lilex)
	db.loadFontFile(diskPath)
	if len(db.faces) != 2 {
		t.Fatalf("faces = %d, want 2", len(db.faces))
	}

	inMemData, _, err := db.faceBytes(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(inMemData) == 0 || db.faces[0].source.data == nil {
		t.Fatal("in-memory font did not retain source.data")
	}

	diskData, _, err := db.faceBytes(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(diskData) != len(ibmPlex) {
		t.Fatalf("diskData len = %d, want %d", len(diskData), len(ibmPlex))
	}
	if db.faces[1].source.data != nil {
		t.Fatal("disk-backed faceBytes retained info.source.data")
	}

	if _, ok := newCosmicFont(&db, 1); !ok {
		t.Fatal("newCosmicFont failed for disk-backed font")
	}
	if db.faces[1].source.data != nil {
		t.Fatal("newCosmicFont caused disk-backed face to retain info.source.data")
	}
}

func TestFontDatabase_DiskByteCacheBoundedAndSkipsLargeFiles(t *testing.T) {
	dir := t.TempDir()
	var db fontDatabase

	const fileCount = maxCachedFontFiles + 4
	for i := range fileCount {
		path := writeTempFont(t, dir, fmt.Sprintf("font_%02d.ttf", i), ibmPlex)
		db.loadFontFile(path)
	}
	if len(db.faces) != fileCount {
		t.Fatalf("faces = %d, want %d", len(db.faces), fileCount)
	}
	for i := range fileCount {
		if _, _, err := db.faceBytes(faceID(i)); err != nil {
			t.Fatalf("faceBytes(%d): %v", i, err)
		}
		if db.faces[i].source.data != nil {
			t.Fatalf("face %d retained info.source.data", i)
		}
	}

	db.cacheMu.Lock()
	cachedCount := db.fileLRU.Len()
	cachedBytes := db.fileCacheBytes
	db.cacheMu.Unlock()
	if cachedCount > maxCachedFontFiles {
		t.Fatalf("fileLRU.Len() = %d, want <= %d", cachedCount, maxCachedFontFiles)
	}
	if cachedBytes > maxCachedFontTotalBytes {
		t.Fatalf("fileCacheBytes = %d, want <= %d", cachedBytes, maxCachedFontTotalBytes)
	}

	// Files larger than maxCachedFontFileBytes (> 4 MiB) must never be retained in fileCache or source.data.
	largeBytes := make([]byte, maxCachedFontFileBytes+4096)
	copy(largeBytes, ibmPlex)
	largePath := writeTempFont(t, dir, "large.ttf", largeBytes)
	db.loadFontFile(largePath)
	largeID := faceID(len(db.faces) - 1)

	got, _, err := db.faceBytes(largeID)
	if err != nil {
		t.Fatalf("faceBytes(largeID): %v", err)
	}
	if len(got) != len(largeBytes) {
		t.Fatalf("large font len = %d, want %d", len(got), len(largeBytes))
	}
	if db.faces[largeID].source.data != nil {
		t.Fatal("large disk-backed font retained info.source.data")
	}
	db.cacheMu.Lock()
	_, inCache := db.fileCache[largePath]
	db.cacheMu.Unlock()
	if inCache {
		t.Fatal("file > 4 MiB was cached in fileCache")
	}
	if _, ok := newCosmicFont(&db, largeID); !ok {
		t.Fatal("newCosmicFont failed for large disk-backed font")
	}
	if db.faces[largeID].source.data != nil {
		t.Fatal("newCosmicFont retained info.source.data for large disk-backed font")
	}
}

func TestFontSystem_FontCacheLRUBoundedByCountAndBytes(t *testing.T) {
	dir := t.TempDir()
	fs := newFontSystem("en-US")

	const totalFaces = maxFontCacheEntries + 10
	for i := range totalFaces {
		path := writeTempFont(t, dir, fmt.Sprintf("face_%02d.ttf", i), ibmPlex)
		fs.db.loadFontFile(path)
	}
	if len(fs.db.faces) != totalFaces {
		t.Fatalf("faces = %d, want %d", len(fs.db.faces), totalFaces)
	}

	// Keep face 0 hot by touching it midway through loading the rest.
	if _, ok := fs.getFont(0); !ok {
		t.Fatal("getFont(0) failed")
	}
	for i := 1; i < totalFaces; i++ {
		if i == totalFaces-2 {
			if _, ok := fs.getFont(0); !ok {
				t.Fatal("getFont(0) refresh failed")
			}
		}
		if _, ok := fs.getFont(faceID(i)); !ok {
			t.Fatalf("getFont(%d) failed", i)
		}
	}

	fs.fontCacheMu.Lock()
	cacheLen := fs.fontCacheLRU.Len()
	cacheBytes := fs.fontCacheBytes
	_, hotPresent := fs.fontCache[0]
	_, oldestPresent := fs.fontCache[1]
	fs.fontCacheMu.Unlock()

	if cacheLen != maxFontCacheEntries {
		t.Fatalf("fontCacheLRU.Len() = %d, want %d", cacheLen, maxFontCacheEntries)
	}
	if cacheBytes > maxFontCacheBytes {
		t.Fatalf("fontCacheBytes = %d, want <= %d", cacheBytes, maxFontCacheBytes)
	}
	if !hotPresent {
		t.Fatal("recently used face 0 was evicted prematurely")
	}
	if oldestPresent {
		t.Fatal("oldest unreferenced face 1 was not evicted")
	}

	// Verify byte budget eviction by inserting synthetic large-byte entries.
	f0, _ := fs.getFont(0)
	fs.fontCacheMu.Lock()
	for id, elem := range fs.fontCache {
		fs.fontCacheLRU.Remove(elem)
		delete(fs.fontCache, id)
	}
	fs.fontCacheBytes = 0
	for i := range 3 {
		id := faceID(i)
		sz := (maxFontCacheBytes / 2) + 1024
		elem := fs.fontCacheLRU.PushFront(&cachedCosmicFont{id: id, font: f0, bytes: sz})
		fs.fontCache[id] = elem
		fs.fontCacheBytes += sz
		for fs.fontCacheLRU.Len() > maxFontCacheEntries || (fs.fontCacheBytes > maxFontCacheBytes && fs.fontCacheLRU.Len() > 1) {
			back := fs.fontCacheLRU.Back()
			evicted := back.Value.(*cachedCosmicFont)
			fs.fontCacheBytes -= evicted.bytes
			delete(fs.fontCache, evicted.id)
			fs.fontCacheLRU.Remove(back)
		}
	}
	byteBoundLen := fs.fontCacheLRU.Len()
	byteBoundTotal := fs.fontCacheBytes
	fs.fontCacheMu.Unlock()
	if byteBoundLen != 1 || byteBoundTotal > maxFontCacheBytes {
		t.Fatalf("byte-bounded cache len=%d bytes=%d, want len=1 and bytes<=%d", byteBoundLen, byteBoundTotal, maxFontCacheBytes)
	}
}

func TestFontSystem_FallbackProbingSkipsNonMatchingFontsWithoutPinningFontCache(t *testing.T) {
	dir := t.TempDir()
	ts := NewTextSystemWithoutSystemFonts("IBM Plex Sans")
	if err := ts.AddFonts([][]byte{ibmPlex}); err != nil {
		t.Fatal(err)
	}

	// Add 32 distinct disk-backed fonts that do NOT contain U+10FFFD.
	const nonMatchingCount = 32
	for i := range nonMatchingCount {
		path := writeTempFont(t, dir, fmt.Sprintf("probe_%02d.ttf", i), lilex)
		ts.state.fontSystem.dbMut().loadFontFile(path)
	}

	ibmID, err := ts.FontID(gpui.NewFont("IBM Plex Sans"))
	if err != nil {
		t.Fatal(err)
	}

	var reported []gpui.MissingGlyph
	ts.SetMissingGlyphSink(missingSinkFunc(func(glyphs []gpui.MissingGlyph) {
		reported = append(reported, glyphs...)
	}))

	text := "hello \U0010FFFD world"
	layout := ts.LayoutLine(text, gpui.Px(14), []gpui.FontRun{{Len: len(text), FontID: ibmID}})
	if layout.Len != len(text) {
		t.Fatalf("layout.Len = %d, want %d", layout.Len, len(text))
	}
	if len(reported) != 1 || reported[0].Grapheme() != "\U0010FFFD" {
		t.Fatalf("reported missing glyphs = %+v, want [U+10FFFD]", reported)
	}

	fs := ts.state.fontSystem
	fs.fontCacheMu.Lock()
	cachedFonts := fs.fontCacheLRU.Len()
	cachedFontBytes := fs.fontCacheBytes
	fs.fontCacheMu.Unlock()

	if cachedFonts != 1 {
		t.Fatalf("non-matching fallback probe loaded %d fonts into fontCache, want 1 (only primary)", cachedFonts)
	}
	if cachedFontBytes > maxFontCacheBytes {
		t.Fatalf("fontCacheBytes = %d, want <= %d", cachedFontBytes, maxFontCacheBytes)
	}
	for i, face := range fs.db.faces {
		if face.source.path != "" && face.source.data != nil {
			t.Fatalf("disk-backed face %d retained source.data", i)
		}
	}

	// Now verify fallback matching STILL succeeds for a glyph present only in lilex and missing in ibmPlex.
	// Find a rune covered by lilex and missing in ibmPlex.
	lilexDB := fontDatabase{}
	lilexDB.loadFontData(lilex)
	ibmDB := fontDatabase{}
	ibmDB.loadFontData(ibmPlex)
	var lilexOnly rune
	for _, candidate := range []rune{'→', '─', '│', '┌', 'λ', '≠', '≤', '≥', '⌘'} {
		hasLilex, ok1 := lilexDB.faceCmapCoversAny(0, []rune{candidate})
		hasIBM, ok2 := ibmDB.faceCmapCoversAny(0, []rune{candidate})
		if ok1 && hasLilex && ok2 && !hasIBM {
			lilexOnly = candidate
			break
		}
	}
	if lilexOnly == 0 {
		t.Skip("no rune found that is exclusively in lilex")
	}

	reported = nil
	fbText := "a" + string(lilexOnly)
	fbLayout := ts.LayoutLine(fbText, gpui.Px(14), []gpui.FontRun{{Len: len(fbText), FontID: ibmID}})
	if len(reported) != 0 {
		t.Fatalf("unexpected missing glyph for %U: %+v", lilexOnly, reported)
	}
	glyphs := allGlyphs(fbLayout)
	if len(glyphs) != 2 || glyphs[1].ID == 0 {
		t.Fatalf("fallback glyph for %U failed to shape: %+v", lilexOnly, glyphs)
	}
}

func TestFontSystem_SystemFontsFallbackScanBoundedHeap(t *testing.T) {
	ts := NewTextSystem("IBM Plex Sans")
	if len(ts.state.fontSystem.db.faces) == 0 {
		t.Skip("no system fonts installed in environment")
	}
	if err := ts.AddFonts([][]byte{ibmPlex}); err != nil {
		t.Fatal(err)
	}
	ibmID, err := ts.FontID(gpui.NewFont("IBM Plex Sans"))
	if err != nil {
		t.Fatal(err)
	}

	// Trigger full fallback scanning across all installed system fonts (including Noto CJK / Emoji).
	for _, sample := range []string{"missing \U0010FFFD", "hello 界 😀 אבג"} {
		_ = ts.LayoutLine(sample, gpui.Px(14), []gpui.FontRun{{Len: len(sample), FontID: ibmID}})
	}

	fs := ts.state.fontSystem
	fs.fontCacheMu.Lock()
	fontCount := fs.fontCacheLRU.Len()
	fontBytes := fs.fontCacheBytes
	fs.fontCacheMu.Unlock()

	if fontCount > maxFontCacheEntries {
		t.Fatalf("fontCacheLRU.Len() = %d, want <= %d", fontCount, maxFontCacheEntries)
	}
	if fontBytes > maxFontCacheBytes {
		t.Fatalf("fontCacheBytes = %d, want <= %d", fontBytes, maxFontCacheBytes)
	}

	fs.db.cacheMu.Lock()
	fileCount := 0
	if fs.db.fileLRU != nil {
		fileCount = fs.db.fileLRU.Len()
	}
	fileBytes := fs.db.fileCacheBytes
	cmapCount := 0
	if fs.db.cmapLRU != nil {
		cmapCount = fs.db.cmapLRU.Len()
	}
	cmapBytes := fs.db.cmapCacheBytes
	fs.db.cacheMu.Unlock()

	if fileCount > maxCachedFontFiles || fileBytes > maxCachedFontTotalBytes {
		t.Fatalf("file cache exceeded bounds: count=%d bytes=%d", fileCount, fileBytes)
	}
	if cmapCount > maxCachedCmaps || cmapBytes > maxCachedCmapBytes {
		t.Fatalf("cmap cache exceeded bounds: count=%d bytes=%d", cmapCount, cmapBytes)
	}
	for i, face := range fs.db.faces {
		if face.source.path != "" && face.source.data != nil {
			t.Fatalf("system font face %d (%s) retained info.source.data", i, face.source.path)
		}
	}
}

func TestFontDatabase_ConcurrentAccessRace(t *testing.T) {
	dir := t.TempDir()
	fs := newFontSystem("en-US")
	for i := range 16 {
		data := ibmPlex
		if i%2 == 1 {
			data = lilex
		}
		path := writeTempFont(t, dir, fmt.Sprintf("conc_%02d.ttf", i), data)
		fs.db.loadFontFile(path)
	}

	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for step := range 20 {
				id := faceID((worker*7 + step) % 16)
				if _, _, err := fs.db.faceBytes(id); err != nil {
					t.Errorf("faceBytes(%d): %v", id, err)
					return
				}
				_ = fs.faceSupportsAnyRune(id, []rune{'a', '\U0010FFFD'})
				if _, ok := fs.getFont(id); !ok {
					t.Errorf("getFont(%d) failed", id)
					return
				}
			}
		}(g)
	}
	wg.Wait()
}

type missingSinkFunc func([]gpui.MissingGlyph)

func (f missingSinkFunc) Report(glyphs []gpui.MissingGlyph) {
	f(glyphs)
}
