package matrix

import "testing"

func TestLint_DebtLedger(t *testing.T) {
	baseTechDebt := `# Tech debt

## STAGE-DEBT

Folded from docs/port/debt/<stage>.md. Later exits fold only files not listed here: M0-a, M1-exit.

### M0-a

- item a

### M1-exit

- exit item
`

	tests := []struct {
		name    string
		files   map[string]string
		wantMsg string
	}{
		{
			name: "clean ledger with pending stage allowed",
			files: map[string]string{
				"TECH_DEBT.md":                  baseTechDebt,
				"docs/port/debt/M0-a.md":        "# M0-a debt\n",
				"docs/port/status/M0-a.done":    "done\n",
				"docs/port/debt/M4-pending.md":  "# pending\n",
				"docs/port/status/M1-exit.done": "done\n",
				"docs/api-contracts.md":         "# Root API contracts\n",
			},
		},
		{
			name: "completed stage missing from TECH_DEBT.md",
			files: map[string]string{
				"TECH_DEBT.md":                 baseTechDebt,
				"docs/port/debt/M0-a.md":       "# M0-a debt\n",
				"docs/port/status/M0-a.done":   "done\n",
				"docs/port/debt/M4-new.md":     "# M4-new debt\n",
				"docs/port/status/M4-new.done": "done\n",
			},
			wantMsg: "completed stage M4-new has docs/port/debt/M4-new.md and docs/port/status/M4-new.done but is missing from the folded list",
		},
		{
			name: "completed stage in folded list but missing heading",
			files: map[string]string{
				"TECH_DEBT.md": `# Tech debt

## STAGE-DEBT

Folded from docs/port/debt/<stage>.md. Later exits fold only files not listed here: M0-a, M4-new.

### M0-a

- item a
`,
				"docs/port/debt/M0-a.md":       "# M0-a debt\n",
				"docs/port/status/M0-a.done":   "done\n",
				"docs/port/debt/M4-new.md":     "# M4-new debt\n",
				"docs/port/status/M4-new.done": "done\n",
			},
			wantMsg: "completed stage M4-new has docs/port/debt/M4-new.md and docs/port/status/M4-new.done but is missing a ### M4-new heading",
		},
		{
			name: "heading missing from folded list",
			files: map[string]string{
				"TECH_DEBT.md": `# Tech debt

## STAGE-DEBT

Folded from docs/port/debt/<stage>.md. Later exits fold only files not listed here: M0-a.

### M0-a

- item a

### M1-exit

- exit item
`,
				"docs/port/debt/M0-a.md":     "# M0-a debt\n",
				"docs/port/status/M0-a.done": "done\n",
			},
			wantMsg: "### M1-exit heading in ## STAGE-DEBT is missing from the folded list",
		},
		{
			name: "folded stage missing heading",
			files: map[string]string{
				"TECH_DEBT.md": `# Tech debt

## STAGE-DEBT

Folded from docs/port/debt/<stage>.md. Later exits fold only files not listed here: M0-a, M1-exit.

### M0-a

- item a
`,
				"docs/port/debt/M0-a.md":     "# M0-a debt\n",
				"docs/port/status/M0-a.done": "done\n",
			},
			wantMsg: "folded stage M1-exit has no ### M1-exit heading in ## STAGE-DEBT",
		},
		{
			name: "api-contracts references stubs.go when stubs.go is absent",
			files: map[string]string{
				"TECH_DEBT.md":          baseTechDebt,
				"docs/api-contracts.md": "# Root API contracts\n\n- `stubs.go` holds forward declarations.\n",
			},
			wantMsg: "references stubs.go, which does not exist",
		},
		{
			name: "api-contracts references stubs.go when stubs.go exists",
			files: map[string]string{
				"TECH_DEBT.md":          baseTechDebt,
				"stubs.go":              "package m\n",
				"docs/api-contracts.md": "# Root API contracts\n\n- `stubs.go` holds forward declarations.\n",
			},
		},
		{
			name: "indexed ledger with parenthetical heading and matching ci runners",
			files: map[string]string{
				"TECH_DEBT.md": `# Tech debt

## Index

| Id | Area | Summary |
|---|---|---|
| CI-BILLING | .github | Actions blocked on macos-latest |
| STAGE-DEBT | all | per-stage debt |
| SEC-PLAUSIBLE | windows | needs host confirmation |

## CI-BILLING

Runs on ubuntu-latest, macos-latest, and windows-latest.

## STAGE-DEBT

Folded from docs/port/debt/<stage>.md. Later exits fold only files not listed here: M0-a.

### M0-a

- item a

## SEC-PLAUSIBLE (security sweep round 1, code fixes landed)

- host check pending
`,
				".github/workflows/ci.yml": "matrix:\n  os: [ubuntu-latest, macos-latest, windows-latest]\n",
				"docs/port/verify.sh":      "#!/bin/sh\n( sh docs/port/ios-vet.sh ./platform/ios/... ) || exit 1\n",
				"docs/port/STAGES.md":      "# Stages\n\nHistorical note: `GOOS=ios GOARCH=arm64 CGO_ENABLED=0 go vet` failed on Go 1.27.3.\n\n```sh\nsh docs/port/ios-vet.sh ./platform/ios/...\n```\n",
			},
		},
		{
			name: "heading missing from Index",
			files: map[string]string{
				"TECH_DEBT.md": `# Tech debt

## Index

| Id | Area | Summary |
|---|---|---|
| STAGE-DEBT | all | per-stage debt |

## STAGE-DEBT

Folded from docs/port/debt/<stage>.md. Later exits fold only files not listed here: M0-a.

### M0-a

- item a

## PENDING-REAL-OS-TESTS

- pending
`,
			},
			wantMsg: "## PENDING-REAL-OS-TESTS heading is missing from ## Index",
		},
		{
			name: "Index entry without matching heading",
			files: map[string]string{
				"TECH_DEBT.md": `# Tech debt

## Index

| Id | Area | Summary |
|---|---|---|
| STAGE-DEBT | all | per-stage debt |
| ORPHAN-ID | root | removed section |

## STAGE-DEBT

Folded from docs/port/debt/<stage>.md. Later exits fold only files not listed here: M0-a.

### M0-a

- item a
`,
			},
			wantMsg: "## Index entry ORPHAN-ID has no matching ## ORPHAN-ID heading",
		},
		{
			name: "stale CI runner in CI-BILLING",
			files: map[string]string{
				"TECH_DEBT.md": `# Tech debt

## Index

| Id | Area | Summary |
|---|---|---|
| CI-BILLING | .github | macos-14 runner config |
| STAGE-DEBT | all | per-stage debt |

## CI-BILLING

macos-14 reports "The configuration 'macos-14-arm64-us-xl' is not supported".

## STAGE-DEBT

Folded from docs/port/debt/<stage>.md. Later exits fold only files not listed here: M0-a.

### M0-a

- item a
`,
				".github/workflows/ci.yml": "matrix:\n  os: [ubuntu-latest, macos-latest, windows-latest]\n",
			},
			wantMsg: `references CI runner "macos-14" not present in .github/workflows/ci.yml`,
		},
		{
			name: "direct GOOS=ios go vet in verify.sh",
			files: map[string]string{
				"TECH_DEBT.md":        baseTechDebt,
				"stubs.go":            "package m\n",
				"docs/port/verify.sh": "#!/bin/sh\n( GOOS=ios GOARCH=arm64 CGO_ENABLED=0 go vet ./platform/ios/... ) || exit 1\n",
			},
			wantMsg: "runs GOOS=ios with CGO_ENABLED=0 and go vet directly; use docs/port/ios-vet.sh instead",
		},
		{
			name: "direct GOOS=ios go vet in STAGES.md command block",
			files: map[string]string{
				"TECH_DEBT.md":        baseTechDebt,
				"docs/port/STAGES.md": "# Stages\n\n```sh\ncd /repo && GOOS=ios GOARCH=arm64 CGO_ENABLED=0 go vet ./platform/ios/...\n```\n",
			},
			wantMsg: "runs GOOS=ios with CGO_ENABLED=0 and go vet directly; use docs/port/ios-vet.sh instead",
		},
		{
			name: "prose GOOS=ios go vet outside command block in STAGES.md is ignored",
			files: map[string]string{
				"TECH_DEBT.md":        baseTechDebt,
				"docs/port/STAGES.md": "# Stages\n\nNote: GOOS=ios GOARCH=arm64 CGO_ENABLED=0 go vet fails on Go 1.27.3.\n",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			probs := lintTree(t, tt.files)
			if tt.wantMsg == "" {
				if len(probs) != 0 {
					t.Fatalf("unexpected problems: %v", probs)
				}
				return
			}
			if !hasProblem(probs, tt.wantMsg) {
				t.Fatalf("want problem containing %q, got %v", tt.wantMsg, probs)
			}
		})
	}
}
