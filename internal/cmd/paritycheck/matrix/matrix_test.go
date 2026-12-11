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
	if len(rep.Problems) != 0 || !hasProblem(rep.Warnings, "blocked:owner") {
		t.Fatalf("want blocked:owner warning, got problems=%v warnings=%v", rep.Problems, rep.Warnings)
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

func TestCheck_Section2FilesAndCountGrowth(t *testing.T) {
	growth := strings.Replace(fixtureParity, "| 1 | 2 | 1 |", "| 2 | 1 | 0 |", 1)
	m := mustLoadRoot(t, newFixture(t, map[string]string{"docs/port/PARITY.md": growth}))

	rep, err := Check(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Problems) != 0 {
		t.Fatalf("default mode must warn on growth/files mismatch, got problems=%v", rep.Problems)
	}
	for _, want := range []string{"has 1 files, PARITY.md section 2 has 2", "has 2 item rows, PARITY.md section 2 has 1", "has 1 test rows, PARITY.md section 2 has 0"} {
		if !hasProblem(rep.Warnings, want) {
			t.Fatalf("want warning %q, got %v", want, rep.Warnings)
		}
	}

	strictRep, err := Check(m, Options{StrictMatrix: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"has 1 files, PARITY.md section 2 has 2", "has 2 item rows, PARITY.md section 2 has 1", "has 1 test rows, PARITY.md section 2 has 0"} {
		if !hasProblem(strictRep.Problems, want) {
			t.Fatalf("strict mode want problem %q, got %v", want, strictRep.Problems)
		}
	}
}

func TestCheck_Section4FileMap(t *testing.T) {
	parityWithSec4 := `# Parity

## 2. Totals

| Area file | Upstream scope | Milestone | Go paths owned | Files | Public items | Tests |
|---|---|---|---|---|---|---|
| [parity/a.md](parity/a.md) | a | M0 | root | 2 | 2 | 1 |

## 4. File map

### a

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| ` + "`src/a.rs`" + ` | 10 | ` + "`wrong.go`" + ` | 1 | 0 |
| ` + "`src/missing.rs`" + ` | 5 | ` + "`missing.go`" + ` | 1 | 0 |

## 5. Deviations and limits

| Id | Limit | Upstream | Source |
|---|---|---|---|
| L-GLYPH | x | y | z |
`
	areaWithExtra := fixtureArea + "\n## src/extra.rs\n\nGo target: `extra.go` (package `gpui`)\n\n## Notes (M0)\n\nSome prose note.\n"
	m := mustLoadRoot(t, newFixture(t, map[string]string{
		"docs/port/PARITY.md":   parityWithSec4,
		"docs/port/parity/a.md": areaWithExtra,
	}))

	rep, err := Check(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Problems) != 0 {
		t.Fatalf("default mode must warn on section 4 drift, got problems=%v", rep.Problems)
	}
	strictRep, err := Check(m, Options{StrictMatrix: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"section 4 file src/a.rs (a) has 2 item rows",
		"section 4 file src/a.rs (a) has 1 test rows",
		`section 4 file src/a.rs (a) Go file "wrong.go" does not match`,
		"section 4 file src/missing.rs (a) has no heading",
		`heading "src/extra.rs" in docs/port/parity/a.md is not listed in docs/port/PARITY.md section 4`,
	} {
		if !hasProblem(strictRep.Problems, want) {
			t.Fatalf("strict mode want problem %q, got %v", want, strictRep.Problems)
		}
	}
	if hasProblem(strictRep.Problems, "Notes (M0)") {
		t.Fatalf("prose Notes heading must not be flagged as missing from section 4: %v", strictRep.Problems)
	}
}

func TestCheck_DeviationsMalformedDuplicateAndUnfolded(t *testing.T) {
	parityWithDup := strings.Replace(fixtureParity, "| L-GLYPH | x | y | z |", "| L-GLYPH | x | y | z |\n| D-FOLDED | a | b | c |\n| D-FOLDED | dup | b | c |\n| BAD-SEC5 | a | b | c |", 1)
	areaWithDevs := strings.Replace(fixtureArea, "| D-NAME | x | y | z |", "| D-NAME | x | y | z |\n| D-FOLDED | dup-in-area | y | z |\n| BAD-AREA | x | y | z |", 1)

	m := mustLoadRoot(t, newFixture(t, map[string]string{
		"docs/port/PARITY.md":   parityWithDup,
		"docs/port/parity/a.md": areaWithDevs,
	}))

	rep, err := Check(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Problems) != 0 {
		t.Fatalf("default mode must warn on deviation issues, got problems=%v", rep.Problems)
	}
	for _, want := range []string{
		`unfolded area-level deviation "D-NAME"`,
		`malformed deviation id "BAD-SEC5"`,
		`malformed deviation id "BAD-AREA"`,
		`duplicate deviation id "D-FOLDED"`,
	} {
		if !hasProblem(rep.Warnings, want) {
			t.Fatalf("default mode want warning %q, got %v", want, rep.Warnings)
		}
	}

	strictRep, err := Check(m, Options{StrictMatrix: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`unfolded area-level deviation "D-NAME"`,
		`malformed deviation id "BAD-SEC5"`,
		`malformed deviation id "BAD-AREA"`,
		`duplicate deviation id "D-FOLDED"`,
	} {
		if !hasProblem(strictRep.Problems, want) {
			t.Fatalf("strict mode want problem %q, got %v", want, strictRep.Problems)
		}
	}
}

func TestCheck_Section6Examples(t *testing.T) {
	parityWithExamples := fixtureParity + `
| Upstream | LOC | Go package | Notes | Status |
|---|---|---|---|---|
| ` + "`gpui/examples/ok.rs`" + ` | 10 | ` + "`examples/ok`" + ` |  | done |
| ` + "`gpui/examples/todo.rs`" + ` | 10 | ` + "`examples/ok`" + ` |  | todo |
| ` + "`gpui/examples/missing.rs`" + ` | 10 | ` + "`examples/missing`" + ` |  | done |
| ` + "`gpui/examples/bad.rs`" + ` | 10 | ` + "`examples/ok`" + ` |  | bogus |
`
	m := mustLoadRoot(t, newFixture(t, map[string]string{
		"docs/port/PARITY.md":   parityWithExamples,
		"docs/port/parity/a.md": withStatus("(Foo).Bar", "done"),
		"examples/ok/main.go":   "package main\n\nfunc main() {}\n",
	}))

	rep, err := Check(m, Options{AllDone: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Problems) != 0 {
		t.Fatalf("default mode must warn on section 6 issues, got problems=%v", rep.Problems)
	}

	strictRep, err := Check(m, Options{AllDone: true, StrictMatrix: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"section 6 example gpui/examples/todo.rs (examples/ok) is still todo under -all-done",
		"section 6 example gpui/examples/missing.rs Go package directory examples/missing does not exist",
		`section 6 example gpui/examples/bad.rs has bad status "bogus"`,
	} {
		if !hasProblem(strictRep.Problems, want) {
			t.Fatalf("strict mode want problem %q, got %v", want, strictRep.Problems)
		}
	}
}

func TestCheck_Section7ExternalCoverage(t *testing.T) {
	parityWithSec7 := fixtureParity + `
## 7. External code ported in-repo, and assets

| Dependency | Version | Go package | Tests to port | Area file to create |
|---|---|---|---|---|
| taffy | 0.15.0 | ` + "`internal/taffy`" + ` | tests | ` + "`parity/ext-taffy.md`" + ` |
| missing | 0.1.0 | ` + "`internal/missing`" + ` | tests | ` + "`parity/ext-missing.md`" + ` |
`
	extArea := "# Parity: ext\n\n## src/lib.rs\n\nGo target: `a.go` (package `gpui`)\n\n| Upstream item | Kind | Line | Cfg | Go symbol | Status |\n|---|---|---|---|---|---|\n| `Foo` | struct | 1 |  | `Foo` | done |\n"
	m := mustLoadRoot(t, newFixture(t, map[string]string{
		"docs/port/PARITY.md":           parityWithSec7,
		"docs/port/parity/ext-taffy.md": extArea,
		"docs/port/parity/ext-extra.md": extArea,
	}))

	rep, err := Check(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Problems) != 0 {
		t.Fatalf("default mode must warn on section 7 issues, got problems=%v", rep.Problems)
	}

	strictRep, err := Check(m, Options{StrictMatrix: true})
	if err != nil {
		t.Fatal(err)
	}
	if !hasProblem(strictRep.Problems, `area "ext-extra" is not listed in docs/port/PARITY.md section 2 or section 7`) {
		t.Fatalf("want unlisted ext-extra error, got %v", strictRep.Problems)
	}
	if !hasProblem(strictRep.Problems, `section 7 lists area "ext-missing" but docs/port/parity/ext-missing.md does not exist`) {
		t.Fatalf("want missing ext-missing error, got %v", strictRep.Problems)
	}
	if hasProblem(strictRep.Problems, "ext-taffy") {
		t.Fatalf("listed ext-taffy must not fail: %v", strictRep.Problems)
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
