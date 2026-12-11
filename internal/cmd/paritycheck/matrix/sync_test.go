package matrix

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSync_UpdatesCountsFoldsDeviationsAndIsIdempotent(t *testing.T) {
	staleParity := `# Parity

## 2. Totals

| Area file | Upstream scope | Milestone | Go paths owned | Files | Public items | Tests |
|---|---|---|---|---|---|---|
| [parity/a.md](parity/a.md) | a | M0 | root | 9 | 99 | 99 |

## 5. Deviations and limits

| Id | Limit | Upstream | Source |
|---|---|---|---|
| L-GLYPH | x | y | z |

Owner decisions: no other L- id may be added without the owner.

## 6. Examples

## 7. External code ported in-repo, and assets

| Dependency | Version | Go package | Tests to port | Area file to create |
|---|---|---|---|---|
| extlib | 1.0 | ` + "`internal/extlib`" + ` | unit tests | ` + "`parity/ext-lib.md`" + ` |
`
	extArea := `# Parity: ext-lib

Scope: extlib 1.0. Milestone: M0.

## extlib/src/lib.rs

Go target: ` + "`a.go`" + `

| Upstream item | Kind | Line | Cfg | Go symbol | Status |
|---|---|---|---|---|---|
| ` + "`Foo`" + ` | struct | 1 |  | ` + "`Foo`" + ` | done |

## Deviations registered here

| Id | Item | Difference |
|---|---|---|
| D-EXT-ONE | ` + "`Foo`" + ` | extlib deviation |
`
	root := newFixture(t, map[string]string{
		"docs/port/PARITY.md":         staleParity,
		"docs/port/parity/ext-lib.md": extArea,
	})

	if err := Sync(root); err != nil {
		t.Fatalf("first Sync failed: %v", err)
	}
	parityPath := filepath.Join(root, ParityFile)
	afterFirst, err := os.ReadFile(parityPath)
	if err != nil {
		t.Fatal(err)
	}

	if err := Sync(root); err != nil {
		t.Fatalf("second Sync failed: %v", err)
	}
	afterSecond, err := os.ReadFile(parityPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(afterFirst, afterSecond) {
		t.Fatalf("Sync is not idempotent:\n--- first ---\n%s\n--- second ---\n%s", afterFirst, afterSecond)
	}

	text := string(afterFirst)
	if !strings.Contains(text, "| [parity/a.md](parity/a.md) | a | M0 | root | 1 | 2 | 1 |") {
		t.Errorf("section 2 did not update area a counts:\n%s", text)
	}
	if !strings.Contains(text, "| [parity/ext-lib.md](parity/ext-lib.md) | extlib | M0 | `internal/extlib` | 1 | 1 | 0 |") {
		t.Errorf("section 2 did not append ext-lib row:\n%s", text)
	}
	if !strings.Contains(text, "| D-EXT-ONE | `ext-lib` | extlib deviation | `Foo` |  |") {
		t.Errorf("section 5 did not fold D-EXT-ONE:\n%s", text)
	}
	if !strings.Contains(text, "| D-NAME | `a` | x | y | z |") {
		t.Errorf("section 5 did not fold D-NAME:\n%s", text)
	}
	if !strings.Contains(text, "Owner decisions: no other L- id may be added without the owner.") {
		t.Errorf("section 5 lost Owner decisions paragraph:\n%s", text)
	}

	m := mustLoadRoot(t, root)
	rep, err := Check(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Problems) != 0 {
		t.Fatalf("Check after Sync reported problems: %v", rep.Problems)
	}
}

func TestSync_RejectsInvalidAndDuplicateAreaDeviations(t *testing.T) {
	badPrefix := strings.Replace(fixtureArea, "| D-NAME | x | y | z |", "| S-BAD | x | y | z |", 1)
	root := newFixture(t, map[string]string{"docs/port/parity/a.md": badPrefix})
	if err := Sync(root); err == nil || !strings.Contains(err.Error(), "invalid deviation id") {
		t.Fatalf("want invalid deviation id error, got %v", err)
	}

	dupArea := "# Parity: b\n\n## Deviations registered here\n\n| Id | Deviation | Upstream | Reason |\n|---|---|---|---|\n| D-NAME | dup | u | r |\n"
	root = newFixture(t, map[string]string{"docs/port/parity/b.md": dupArea})
	if err := Sync(root); err == nil || !strings.Contains(err.Error(), "duplicate deviation id") {
		t.Fatalf("want duplicate deviation id error, got %v", err)
	}
}
