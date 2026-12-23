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
