package matrix

import (
	"strings"
	"testing"
)

const foundRow = "| `Foo::bar` | method | 2 |  | `(Foo).Bar` | todo |"

func withStatus(sym, status string) string {
	return strings.Replace(fixtureArea, "| `Foo::bar` | method | 2 |  | `(Foo).Bar` | todo |", "| `Foo::bar` | method | 2 |  | `"+sym+"` | "+status+" |", 1)
}

func mustLoadRoot(t *testing.T, root string) *Matrix {
	t.Helper()
	m, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func hasProblem(ps []Problem, sub string) bool {
	for _, p := range ps {
		if strings.Contains(p.Msg, sub) {
			return true
		}
	}
	return false
}

func TestLoad_ParsesRowsTargetsAndRegistry(t *testing.T) {
	m := mustLoadRoot(t, newFixture(t, nil))
	a := m.Area("a")
	if a == nil || len(a.Rows) != 3 {
		t.Fatalf("want area a with 3 rows, got %+v", m.Areas)
	}
	if a.Rows[0].Target != "." || a.Rows[0].Status != "done" || a.Rows[0].Test {
		t.Errorf("first row: %+v", a.Rows[0])
	}
	if !a.Rows[2].Test || a.Rows[2].Symbol != "TestA_Foo" {
		t.Errorf("test row: %+v", a.Rows[2])
	}
	if !m.IsRegistered("L-GLYPH") || !m.IsRegistered("D-NAME") || m.IsRegistered("D-NOPE") {
		t.Errorf("registry: %v %v", m.Registered, a.Deviations)
	}
	if !m.Styled["W0p5"] {
		t.Errorf("styled methods: %v", m.Styled)
	}
}

func TestLoad_RejectsBadStatus(t *testing.T) {
	_, err := Load(newFixture(t, map[string]string{"docs/port/parity/a.md": withStatus("(Foo).Bar", "todo dev:D-NAME")}))
	if err == nil || !strings.Contains(err.Error(), "bad status") {
		t.Fatalf("want bad status error, got %v", err)
	}
}

func TestCheck_IDRegistration(t *testing.T) {
	tests := []struct {
		name    string
		status  string
		problem string
	}{
		{"registered deviation", "dev:D-NAME", ""},
		{"registered limit", "n/a:L-GLYPH", ""},
		{"unregistered id", "dev:D-MISSING", "not registered"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := mustLoadRoot(t, newFixture(t, map[string]string{"docs/port/parity/a.md": withStatus("(Foo).Bar", tt.status)}))
			rep, err := Check(m, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if tt.problem == "" && len(rep.Problems) != 0 {
				t.Fatalf("unexpected problems: %v", rep.Problems)
			}
			if tt.problem != "" && !hasProblem(rep.Problems, tt.problem) {
				t.Fatalf("want %q, got %v", tt.problem, rep.Problems)
			}
		})
	}
}

func TestCheck_Options(t *testing.T) {
	tests := []struct {
		name    string
		status  string
		opt     Options
		wantMsg string
	}{
		{"todo under all-done", "todo", Options{AllDone: true}, "todo row under -all-done"},
		{"todo under done prefix", "todo", Options{Done: []string{"src/"}}, "todo row under -done"},
		{"done prefix not matched", "done", Options{Done: []string{"zzz/"}}, "matches no upstream file"},
		{"blocked fails all-done", "blocked:M1-x", Options{AllDone: true}, "blocked row under -all-done"},
		{"blocked tolerated", "blocked:M1-x", Options{AllDone: true, AllowBlocked: true}, ""},
		{"owner fails all-done", "blocked:owner", Options{AllDone: true, AllowBlocked: true}, "blocked:owner is not allowed"},
		{"unknown area", "done", Options{Areas: []string{"nope"}}, "unknown area"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := mustLoadRoot(t, newFixture(t, map[string]string{"docs/port/parity/a.md": withStatus("(Foo).Bar", tt.status)}))
			rep, err := Check(m, tt.opt)
			if tt.wantMsg == "" {
				if err != nil || len(rep.Problems) != 0 {
					t.Fatalf("want clean, got err=%v problems=%v", err, rep.Problems)
				}
				return
			}
			if err != nil {
				if !strings.Contains(err.Error(), tt.wantMsg) {
					t.Fatalf("err %v, want %q", err, tt.wantMsg)
				}
				return
			}
			if !hasProblem(rep.Problems, tt.wantMsg) {
				t.Fatalf("want %q, got %v", tt.wantMsg, rep.Problems)
			}
		})
	}
}

func TestCheck_OwnerWarningOutsideAllDone(t *testing.T) {
	m := mustLoadRoot(t, newFixture(t, map[string]string{"docs/port/parity/a.md": withStatus("(Foo).Bar", "blocked:owner")}))
	rep, err := Check(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Problems) != 0 || len(rep.Warnings) != 1 {
		t.Fatalf("want one warning, got problems=%v warnings=%v", rep.Problems, rep.Warnings)
	}
}

func TestCheck_DoneSymbolAndCounts(t *testing.T) {
	m := mustLoadRoot(t, newFixture(t, map[string]string{"docs/port/parity/a.md": withStatus("(Foo).Missing", "done")}))
	rep, err := Check(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !hasProblem(rep.Problems, "not found in .") {
		t.Fatalf("want missing symbol, got %v", rep.Problems)
	}

	short := strings.Replace(fixtureParity, "| 2 | 1 |", "| 3 | 1 |", 1)
	m = mustLoadRoot(t, newFixture(t, map[string]string{"docs/port/PARITY.md": short}))
	rep, err = Check(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !hasProblem(rep.Problems, "item rows") {
		t.Fatalf("want count shortfall, got %v", rep.Problems)
	}
}

func TestCheck_StrictCountsAndMissingArea(t *testing.T) {
	tests := []struct {
		name    string
		edits   map[string]string
		wantMsg string
	}{
		{
			name:    "item count over",
			edits:   map[string]string{"docs/port/PARITY.md": strings.Replace(fixtureParity, "| 1 | 2 | 1 |", "| 1 | 1 | 1 |", 1)},
			wantMsg: "item rows",
		},
		{
			name:    "test count mismatch",
			edits:   map[string]string{"docs/port/PARITY.md": strings.Replace(fixtureParity, "| 1 | 2 | 1 |", "| 1 | 2 | 0 |", 1)},
			wantMsg: "test rows",
		},
		{
			name:    "file count mismatch",
			edits:   map[string]string{"docs/port/PARITY.md": strings.Replace(fixtureParity, "| 1 | 2 | 1 |", "| 2 | 2 | 1 |", 1)},
			wantMsg: "file headings",
		},
		{
			name: "area missing from section 2",
			edits: map[string]string{
				"docs/port/parity/ext-b.md": "# Parity: ext-b\n\nScope: ext-b. Milestone: M0.\n\n## src/b.rs\n\nGo target: `a.go`\n\n| Upstream item | Kind | Line | Cfg | Go symbol | Status |\n|---|---|---|---|---|---|\n| `Foo` | struct | 1 |  | `Foo` | done |\n",
			},
			wantMsg: "missing from PARITY.md section 2",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := mustLoadRoot(t, newFixture(t, tt.edits))
			rep, err := Check(m, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if !hasProblem(rep.Problems, tt.wantMsg) {
				t.Fatalf("want %q, got %v", tt.wantMsg, rep.Problems)
			}
		})
	}
}

func TestCheck_DeviationsStrict(t *testing.T) {
	unfoldedParity := strings.Replace(fixtureParity, "| D-NAME | `a` | x | y | z |\n", "", 1)
	dupSec5Parity := strings.Replace(fixtureParity, "| D-NAME | `a` | x | y | z |", "| D-NAME | `a` | x | y | z |\n| D-NAME | `a` | x | y | z |", 1)
	badSec5Parity := strings.Replace(fixtureParity, "| D-NAME | `a` | x | y | z |", "| D-NAME | `a` | x | y | z |\n| WEB-BAD | `a` | x | y | z |", 1)

	tests := []struct {
		name    string
		edits   map[string]string
		wantMsg string
	}{
		{
			name:    "unfolded area deviation",
			edits:   map[string]string{"docs/port/PARITY.md": unfoldedParity},
			wantMsg: "not folded into PARITY.md section 5",
		},
		{
			name:    "duplicate id in section 5",
			edits:   map[string]string{"docs/port/PARITY.md": dupSec5Parity},
			wantMsg: "duplicate deviation id \"D-NAME\" in PARITY.md section 5",
		},
		{
			name:    "invalid prefix in section 5",
			edits:   map[string]string{"docs/port/PARITY.md": badSec5Parity},
			wantMsg: "invalid deviation id \"WEB-BAD\"",
		},
		{
			name: "invalid prefix in area file",
			edits: map[string]string{
				"docs/port/parity/a.md": strings.Replace(fixtureArea, "| D-NAME | x | y | z |", "| D-NAME | x | y | z |\n| S-BAD | x | y | z |", 1),
			},
			wantMsg: "invalid deviation id \"S-BAD\"",
		},
		{
			name: "limit id forbidden in area file",
			edits: map[string]string{
				"docs/port/parity/a.md": strings.Replace(fixtureArea, "| D-NAME | x | y | z |", "| D-NAME | x | y | z |\n| L-NEWLIMIT | x | y | z |", 1),
			},
			wantMsg: "may not be registered in an area file",
		},
		{
			name: "duplicate id within area file",
			edits: map[string]string{
				"docs/port/parity/a.md": strings.Replace(fixtureArea, "| D-NAME | x | y | z |", "| D-NAME | x | y | z |\n| D-NAME | x2 | y2 | z2 |", 1),
			},
			wantMsg: "duplicate deviation id \"D-NAME\"",
		},
		{
			name: "duplicate id across area files",
			edits: map[string]string{
				"docs/port/PARITY.md":   strings.Replace(fixtureParity, "| [parity/a.md](parity/a.md) | a | M0 | root | 1 | 2 | 1 |", "| [parity/a.md](parity/a.md) | a | M0 | root | 1 | 2 | 1 |\n| [parity/b.md](parity/b.md) | b | M0 | root | 0 | 0 | 0 |", 1),
				"docs/port/parity/b.md": "# Parity: b\n\n## Deviations registered here\n\n| Id | Deviation | Upstream | Reason |\n|---|---|---|---|\n| D-NAME | dup | u | r |\n",
			},
			wantMsg: "duplicate deviation id \"D-NAME\"",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := mustLoadRoot(t, newFixture(t, tt.edits))
			rep, err := Check(m, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if !hasProblem(rep.Problems, tt.wantMsg) {
				t.Fatalf("want %q, got %v", tt.wantMsg, rep.Problems)
			}
		})
	}
}

func TestCheck_Section4PathsAndSection6Examples(t *testing.T) {
	withSec4 := strings.Replace(fixtureParity, "## 5. Deviations and limits", `## 4. File map

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `+"`src/a.rs`"+` | 10 | `+"`a.go`"+` | 2 | 1 |
| `+"`src/missing.rs`"+` | 5 | `+"`does_not_exist.go`"+` | 0 | 0 |
| `+"`src/skip.rs`"+` | 5 | `+"`-`"+` | 0 | 0 |

## 5. Deviations and limits`, 1)

	m := mustLoadRoot(t, newFixture(t, map[string]string{"docs/port/PARITY.md": withSec4}))
	rep, err := Check(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !hasProblem(rep.Problems, `section 4 Go path "does_not_exist.go" does not exist`) {
		t.Fatalf("want missing section 4 path, got %v", rep.Problems)
	}

	withSec6 := fixtureParity + `
| Upstream | LOC | Go package | Notes | Status |
|---|---|---|---|---|
| ` + "`examples/a.rs`" + ` | 10 | ` + "`examples/a`" + ` |  | todo |
| ` + "`examples/b.rs`" + ` | 10 | ` + "`examples/b`" + ` |  | done |
`
	m = mustLoadRoot(t, newFixture(t, map[string]string{
		"docs/port/PARITY.md": withSec6,
		"examples/a/main.go":  "package main\nfunc main() {}\n",
	}))
	rep, err = Check(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !hasProblem(rep.Problems, `section 6 example "examples/a" is marked todo but .go files exist`) {
		t.Fatalf("want stale todo example, got %v", rep.Problems)
	}
	if !hasProblem(rep.Problems, `section 6 example "examples/b" is marked done but has no .go files`) {
		t.Fatalf("want missing done example, got %v", rep.Problems)
	}
}

func TestSymbolIn(t *testing.T) {
	set := symsetFromSource(t, `package p
type Foo struct{ Field int }
func (f *Foo) Bar() {}
type Gen[S any] struct{}
func (g *Gen[S]) Get() {}
type Iface interface{ Name() string }
func NewFoo() *Foo { return nil }
const Limit = 3
`)
	tests := map[string]bool{
		"Foo":           true,
		"NewFoo":        true,
		"Limit":         true,
		"(Foo).Bar":     true,
		"(*Foo).Bar":    true,
		"(Gen[S]).Get":  true,
		"Foo.Bar":       true,
		"Foo.Field":     true,
		"Iface.Name":    true,
		"Foo.Missing":   false,
		"Missing":       false,
		"-":             false,
		"":              false,
		"(Foo).Missing": false,
		"`Foo`":         true,
	}
	for sym, want := range tests {
		if got := symbolIn(set, sym); got != want {
			t.Errorf("symbolIn(%q) = %v, want %v", sym, got, want)
		}
	}
}
