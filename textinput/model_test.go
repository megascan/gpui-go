package textinput

import (
	"strings"
	"testing"
)

func check[T comparable](t *testing.T, name string, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
}

func checkSel(t *testing.T, m *Model, anchor, head int) {
	t.Helper()
	if m.Anchor() != anchor || m.Head() != head {
		t.Fatalf("selection = (%d, %d), want (%d, %d) in %q", m.Anchor(), m.Head(), anchor, head, m.Text())
	}
}

func TestModel_NewPutsCaretAtEnd(t *testing.T) {
	m := NewModel("héllo", 0)
	check(t, "text", m.Text(), "héllo")
	checkSel(t, &m, 6, 6)
}

func TestModel_GraphemeMovement(t *testing.T) {
	text := "a👍🏽éb"
	m := NewModel(text, 0)
	m.MoveHome(false)
	m.MoveRight(false, false)
	check(t, "after a", m.Head(), 1)
	m.MoveRight(false, false)
	check(t, "after emoji+modifier", m.Head(), 1+len("👍🏽"))
	m.MoveRight(false, false)
	check(t, "after combining e", m.Head(), 1+len("👍🏽")+len("é"))
	m.MoveLeft(false, false)
	check(t, "back over combining e", m.Head(), 1+len("👍🏽"))
	m.MoveLeft(false, false)
	check(t, "back over emoji", m.Head(), 1)
	m.MoveLeft(false, false)
	m.MoveLeft(false, false)
	check(t, "clamped at start", m.Head(), 0)
	m.MoveEnd(false)
	m.MoveRight(false, false)
	check(t, "clamped at end", m.Head(), len(text))
}

func TestModel_WordMovementFollowsUAX29(t *testing.T) {
	text := "hello, wörld  foo_bar 42.5"
	m := NewModel(text, 0)
	m.MoveHome(false)
	var stops []int
	for range 6 {
		m.MoveRight(true, false)
		stops = append(stops, m.Head())
	}
	want := []int{5, 13, 22, len(text), len(text), len(text)}
	for i := range want {
		check(t, "word right stop", stops[i], want[i])
	}
	stops = stops[:0]
	for range 5 {
		m.MoveLeft(true, false)
		stops = append(stops, m.Head())
	}
	wantBack := []int{23, 15, 7, 0, 0}
	for i := range wantBack {
		check(t, "word left stop", stops[i], wantBack[i])
	}
}

func TestModel_WordMovementCJK(t *testing.T) {
	m := NewModel("漢字 かな", 0)
	m.MoveHome(false)
	m.MoveRight(true, false)
	if m.Head() == 0 || m.Head() > len("漢字") {
		t.Fatalf("word right from start = %d", m.Head())
	}
}

func TestModel_ShiftSelectionAndCollapse(t *testing.T) {
	m := NewModel("abcdef", 0)
	m.MoveTo(2, false)
	m.MoveRight(false, true)
	m.MoveRight(false, true)
	checkSel(t, &m, 2, 4)
	check(t, "selected", m.SelectedText(), "cd")
	m.MoveLeft(false, false)
	checkSel(t, &m, 2, 2)
	m.MoveLeft(false, true)
	m.MoveLeft(false, true)
	checkSel(t, &m, 2, 0)
	check(t, "reversed", m.Reversed(), true)
	m.MoveRight(false, false)
	checkSel(t, &m, 2, 2)
	m.MoveEnd(true)
	check(t, "shift-end", m.SelectedText(), "cdef")
	m.MoveHome(true)
	check(t, "shift-home", m.SelectedText(), "ab")
}

func TestModel_CtrlShiftWordSelection(t *testing.T) {
	m := NewModel("one two three", 0)
	m.MoveHome(false)
	m.MoveRight(true, true)
	m.MoveRight(true, true)
	check(t, "selected", m.SelectedText(), "one two")
	m.MoveLeft(true, true)
	check(t, "shrunk", m.SelectedText(), "one ")
}

func TestModel_SelectAllAndWord(t *testing.T) {
	m := NewModel("foo bar, baz", 0)
	m.SelectAll()
	check(t, "all", m.SelectedText(), "foo bar, baz")
	m.SelectWordAt(5)
	check(t, "word", m.SelectedText(), "bar")
	m.SelectWordAt(7)
	check(t, "word end", m.SelectedText(), "bar")
	m.SelectWordAt(8)
	check(t, "punct run", m.SelectedText(), ", ")
	m.SelectWordAt(len("foo bar, baz"))
	check(t, "last word at end", m.SelectedText(), "baz")
	e := NewModel("", 0)
	e.SelectWordAt(0)
	check(t, "empty", e.HasSelection(), false)
}

func TestModel_InsertReplacesSelectionAndDropsLineBreaks(t *testing.T) {
	m := NewModel("hello world", 0)
	m.SetSelection(6, 11)
	check(t, "changed", m.Insert("there"), true)
	check(t, "text", m.Text(), "hello there")
	checkSel(t, &m, 11, 11)
	check(t, "newline only", m.Insert("\n"), false)
	check(t, "tab only", m.Insert("\t"), false)
	m.Insert("a\r\nb")
	check(t, "text", m.Text(), "hello thereab")
}

func TestModel_PasteStripsNewlinesAndKeepsTabsAsSpaces(t *testing.T) {
	m := NewModel("", 0)
	m.Paste("line one\nline\ttwo\r\n")
	check(t, "text", m.Text(), "line oneline two")
}

func TestModel_MaxRunesCapsInsertAndPaste(t *testing.T) {
	m := NewModel("abcdefgh", 5)
	check(t, "capped on create", m.Text(), "abcde")
	check(t, "full insert", m.Insert("x"), false)
	m.SetSelection(1, 3)
	m.Paste("XYZW")
	check(t, "replace selection within room", m.Text(), "aXYde")
	m.DeleteBackward(false)
	m.Insert("🙂🙂🙂")
	check(t, "rune cap", m.Text(), "aX🙂de")
	n := NewModel("", 3)
	n.Insert("éé")
	check(t, "cut on grapheme boundary", n.Text(), "é")
}

func TestModel_MaxRunesDoesNotCutPreedit(t *testing.T) {
	m := NewModel("abcd", 5)
	m.Compose(4, 4, "にほんご", 0, 0, false)
	check(t, "preedit uncapped", m.Text(), "abcdにほんご")
	s, e, ok := m.Marked()
	check(t, "marked", ok, true)
	check(t, "mark range", e-s, len("にほんご"))
	m.Insert("日本語")
	check(t, "committed capped", m.Text(), "abcd日")
	_, _, ok = m.Marked()
	check(t, "unmarked", ok, false)
}

func TestModel_Delete(t *testing.T) {
	m := NewModel("foo bar baz", 0)
	check(t, "backspace", m.DeleteBackward(false), true)
	check(t, "text", m.Text(), "foo bar ba")
	m.DeleteBackward(true)
	check(t, "ctrl-backspace", m.Text(), "foo bar ")
	m.DeleteBackward(true)
	check(t, "ctrl-backspace over space", m.Text(), "foo ")
	m.MoveHome(false)
	m.DeleteForward(true)
	check(t, "ctrl-delete", m.Text(), " ")
	m.DeleteForward(false)
	check(t, "delete", m.Text(), "")
	check(t, "nothing left", m.DeleteForward(false), false)
	check(t, "nothing before", m.DeleteBackward(false), false)
	n := NewModel("x👍🏽", 0)
	n.DeleteBackward(false)
	check(t, "grapheme backspace", n.Text(), "x")
	o := NewModel("abc def", 0)
	o.SetSelection(1, 5)
	o.DeleteForward(true)
	check(t, "delete selection", o.Text(), "aef")
	o.MoveTo(2, false)
	o.DeleteToStart()
	check(t, "delete to start", o.Text(), "f")
}

func TestModel_ComposeSelectionIsRelativeUTF16(t *testing.T) {
	m := NewModel("A🙂Z", 0)
	m.Compose(1, 5, "é🙂", 1, 3, true)
	check(t, "text", m.Text(), "Aé🙂Z")
	s, e, _ := m.Marked()
	check(t, "mark start", s, 1)
	check(t, "mark end", e, 7)
	checkSel(t, &m, 3, 7)
	m.Compose(s, e, "", 0, 0, true)
	check(t, "removed", m.Text(), "AZ")
	_, _, ok := m.Marked()
	check(t, "no mark", ok, false)
	checkSel(t, &m, 1, 1)
}

func TestModel_UTF16Conversion(t *testing.T) {
	m := NewModel("e🙂漢", 0)
	check(t, "len", m.LenUTF16(), 4)
	check(t, "to", m.ToUTF16(5), 3)
	check(t, "from", m.FromUTF16(3), 5)
	check(t, "from clamps", m.FromUTF16(99), len(m.Text()))
	check(t, "mid-rune snaps", m.ToUTF16(3), 1)
}

func TestModel_SnapsInvalidOffsets(t *testing.T) {
	m := NewModel("漢字", 0)
	m.SetSelection(1, 100)
	checkSel(t, &m, 0, len("漢字"))
	m.SetSelection(-5, 4)
	checkSel(t, &m, 0, 3)
}

func TestModel_SetTextSanitizesAndReportsChange(t *testing.T) {
	m := NewModel("", 4)
	check(t, "changed", m.SetText("ab\ncdef"), true)
	check(t, "text", m.Text(), "abcd")
	check(t, "same", m.SetText("abcd"), false)
	m.SetMaxRunes(2)
	check(t, "recapped", m.Text(), "ab")
	inv := NewModel("a\xffb", 0)
	check(t, "invalid utf8", inv.Text(), "ab")
	long := strings.Repeat("x", 10000)
	l := NewModel(long, 0)
	check(t, "long", len(l.Text()), 10000)
}

func TestModel_UndoRedoCoalescingAndCheckpoints(t *testing.T) {
	m := NewModel("", 0)
	check(t, "initial can undo", m.CanUndo(), false)
	check(t, "initial can redo", m.CanRedo(), false)
	check(t, "empty undo", m.Undo(), false)
	check(t, "empty redo", m.Redo(), false)

	m.Insert("a")
	m.Insert("b")
	m.Insert("👍🏽")
	check(t, "coalesced text", m.Text(), "ab👍🏽")
	check(t, "can undo", m.CanUndo(), true)
	check(t, "undo coalesced insert", m.Undo(), true)
	check(t, "after undo", m.Text(), "")
	check(t, "can redo", m.CanRedo(), true)
	check(t, "redo coalesced insert", m.Redo(), true)
	check(t, "after redo", m.Text(), "ab👍🏽")

	m.Checkpoint()
	m.Insert("c")
	m.Insert("d")
	check(t, "undo after checkpoint", m.Undo(), true)
	check(t, "restored pre-checkpoint", m.Text(), "ab👍🏽")

	m.MoveLeft(false, false)
	m.Insert("X")
	check(t, "edit clears redo", m.CanRedo(), false)
	check(t, "after mid insert", m.Text(), "abX👍🏽")
	check(t, "undo mid insert", m.Undo(), true)
	check(t, "back before mid insert", m.Text(), "ab👍🏽")

	m.Paste("123")
	m.Insert("4")
	check(t, "after paste+insert", m.Text(), "ab1234👍🏽")
	check(t, "undo insert after paste", m.Undo(), true)
	check(t, "paste kept", m.Text(), "ab123👍🏽")
	check(t, "undo paste", m.Undo(), true)
	check(t, "before paste", m.Text(), "ab👍🏽")

	m.SetText("hello")
	m.Insert("!")
	check(t, "undo after setText", m.Undo(), true)
	check(t, "restored setText", m.Text(), "hello")
	check(t, "undo setText", m.Undo(), true)
	check(t, "before setText", m.Text(), "ab👍🏽")

	d := NewModel("abcdef", 0)
	d.DeleteBackward(false)
	d.DeleteBackward(false)
	check(t, "after 2 backspaces", d.Text(), "abcd")
	check(t, "undo coalesced backspaces", d.Undo(), true)
	check(t, "restored from backspaces", d.Text(), "abcdef")

	d.MoveTo(1, false)
	d.DeleteForward(false)
	d.DeleteForward(false)
	check(t, "after 2 forward deletes", d.Text(), "adef")
	d.DeleteBackward(false)
	check(t, "switch delete dir", d.Text(), "def")
	check(t, "undo switch dir", d.Undo(), true)
	check(t, "after undo backspace", d.Text(), "adef")
	check(t, "undo forward deletes", d.Undo(), true)
	check(t, "restored from forward deletes", d.Text(), "abcdef")

	d.ClearHistory()
	check(t, "cleared undo", d.CanUndo(), false)
	check(t, "cleared redo", d.CanRedo(), false)

	comp := NewModel("A", 0)
	comp.Compose(1, 1, "に", 0, 0, false)
	comp.Compose(1, 1+len("に"), "にほん", 0, 0, false)
	comp.Insert("日本")
	check(t, "committed ime", comp.Text(), "A日本")
	check(t, "undo ime commit", comp.Undo(), true)
	check(t, "restored pre-compose", comp.Text(), "A")
	check(t, "no extra compose entries", comp.Undo(), false)

	bounded := NewModel("", 0)
	for range defaultMaxHistory + 50 {
		bounded.Checkpoint()
		bounded.Insert("x")
	}
	steps := 0
	for bounded.Undo() {
		steps++
	}
	check(t, "bounded history cap", steps, defaultMaxHistory)
}

func TestModel_MultilineEditingAndNavigation(t *testing.T) {
	m := NewMultilineModel("first\r\nsecond\rthird", 0)
	check(t, "multiline flag", m.Multiline(), true)
	check(t, "normalized newlines", m.Text(), "first\nsecond\nthird")
	check(t, "initial no undo", m.CanUndo(), false)

	check(t, "line start 0", m.LineStart(0), 0)
	check(t, "line end 0", m.LineEnd(0), 5)
	check(t, "line start mid", m.LineStart(8), 6)
	check(t, "line end mid", m.LineEnd(8), 12)
	check(t, "line start last", m.LineStart(15), 13)
	check(t, "line end last", m.LineEnd(15), 18)

	m.SelectLineAt(8)
	check(t, "select middle line", m.SelectedText(), "second")

	m.MoveHome(false)
	m.Insert("\n")
	check(t, "insert newline", m.Text(), "\nfirst\nsecond\nthird")
	m.Paste("a\tb\r\nc")
	check(t, "paste multiline", m.Text(), "\na b\ncfirst\nsecond\nthird")

	v := NewMultilineModel("abcdef\nx\n123456", 0)
	v.MoveTo(5, false)
	line, col := v.LineCol(5)
	check(t, "line 0", line, 0)
	check(t, "col 5", col, 5)
	v.MoveLine(1, false)
	check(t, "clamped on short line", v.Head(), len("abcdef\nx"))
	v.MoveLine(1, false)
	check(t, "sticky col restored", v.Head(), len("abcdef\nx\n12345"))
	v.MoveLine(-1, true)
	check(t, "extend up", v.SelectedText(), "\n12345")
	v.MoveLineStart(false)
	check(t, "line start", v.Head(), len("abcdef\n"))
	v.MoveLineEnd(false)
	check(t, "line end", v.Head(), len("abcdef\nx"))
	v.DeleteToLineStart()
	check(t, "delete to line start", v.Text(), "abcdef\n\n123456")

	v.SetMultiline(false)
	check(t, "single-line strips newlines", v.Text(), "abcdef123456")
}
