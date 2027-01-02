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

func TestLint_APIFacts(t *testing.T) {
	validAPIFacts := `# gpui-go API fact sheet (verified)

Build tags (2 custom tags)
- User-facing:
  - ` + "`gpui_release`" + `: disables debug assertions.
- Internal and test-only:
  - ` + "`deps`" + `: pins third-party dependencies.

Env vars read by the code
- ` + "`ZED_HEADLESS`" + `

## Examples (examples/, one line each)

- alpha: alpha example.
- beta: beta example.
`

	baseFiles := func(extra map[string]string) map[string]string {
		files := map[string]string{
			"docs/port/api-facts.md":               validAPIFacts,
			"release.go":                           "//go:build gpui_release\n\npackage m\n",
			"deps.go":                              "//go:build deps && linux && amd64 && cgo && unix && !race && go1.21\n\npackage m\n",
			"examples/alpha/main.go":               "package main\n\nfunc main() {}\n",
			"examples/beta/main.go":                "package main\n\nfunc main() {}\n",
			"examples/internal/support/support.go": "package support\n",
		}
		for k, v := range extra {
			if v == "" {
				delete(files, k)
			} else {
				files[k] = v
			}
		}
		return files
	}

	tests := []struct {
		name    string
		files   map[string]string
		wantMsg string
	}{
		{
			name:  "valid api-facts passes with standard tags ignored",
			files: baseFiles(nil),
		},
		{
			name: "references nonexistent internal/jsonschema",
			files: baseFiles(map[string]string{
				"docs/port/api-facts.md": validAPIFacts + "\n- imports `internal/jsonschema`\n",
			}),
			wantMsg: "references internal/jsonschema, which does not exist",
		},
		{
			name: "undocumented custom build tag",
			files: baseFiles(map[string]string{
				"extra_tag.go": "//go:build custom_flag && !windows\n\npackage m\n",
			}),
			wantMsg: `missing custom build tag "custom_flag"`,
		},
		{
			name: "missing runnable example",
			files: baseFiles(map[string]string{
				"examples/gamma/main.go": "package main\n\nfunc main() {}\n",
			}),
			wantMsg: `missing runnable example "gamma"`,
		},
		{
			name: "stale example entry",
			files: baseFiles(map[string]string{
				"docs/port/api-facts.md": validAPIFacts + "- ghost: removed example.\n",
			}),
			wantMsg: `stale example "ghost"`,
		},
		{
			name: "duplicate example entry",
			files: baseFiles(map[string]string{
				"docs/port/api-facts.md": validAPIFacts + "- alpha: duplicate entry.\n",
			}),
			wantMsg: `duplicate example "alpha"`,
		},
		{
			name: "implemented example marked todo",
			files: baseFiles(map[string]string{
				"docs/port/api-facts.md": `# gpui-go API fact sheet (verified)

Build tags
- ` + "`gpui_release`" + `
- ` + "`deps`" + `

## Examples (examples/, one line each)

- alpha: alpha example; still todo.
- beta: beta example.
`,
			}),
			wantMsg: `example "alpha" is marked todo but examples/alpha already has a Go implementation`,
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
