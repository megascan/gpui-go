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

func TestLint_DocsGuardrails(t *testing.T) {
	baseAgent := `# gpui-go

## Go-only packages
- ` + "`textinput/`" + `: text input widget.
- ` + "`slider/`" + `, ` + "`sticky/`" + `: slider and sticky headers.
- ` + "`ui/`" + `: form primitives.
`

	baseAPIFacts := `# gpui-go API fact sheet (verified)

Build tags (custom non-OS/non-toolchain tags)
- ` + "`gpui_release`" + `: disables debug assertions.
- ` + "`gpui_no_manifest`" + `: disables Windows manifest.

Env vars read by the code
- ` + "`ZED_HEADLESS`" + `

## Go-only packages

- ` + "`textinput/`" + `: text input.
- ` + "`slider/`" + `: slider.
- ` + "`sticky/`" + `: sticky.
- ` + "`ui/`" + `: primitives.

## Examples (examples/, one line each)

- counter: counter example.
- hello_world: minimal window.
`

	cleanTree := func(overrides map[string]string) map[string]string {
		files := map[string]string{
			"AGENT.md":                           baseAgent,
			"docs/port/api-facts.md":             baseAPIFacts,
			"docs/api-contracts.md":              "# Root API contracts\n",
			"release.go":                         "//go:build gpui_release\n\npackage m\n",
			"manifest_windows.go":                "//go:build windows && !gpui_no_manifest\n\npackage m\n",
			"platform_standard_tags.go":          "//go:build (linux || darwin || ios || js || wasm || unix) && (amd64 || arm64) && !cgo && !race && go1.27\n\npackage m\n",
			"examples/hello_world/main.go":       "package main\n",
			"examples/counter/main.go":           "package main\n",
			"examples/internal/support/fonts.go": "package support\n",
		}
		for k, v := range overrides {
			files[k] = v
		}
		return files
	}

	tests := []struct {
		name     string
		files    map[string]string
		wantFile string
		wantMsg  string
	}{
		{
			name:  "clean tree passes all doc guardrails",
			files: cleanTree(nil),
		},
		{
			name: "AGENT.md references absent stubs.go",
			files: cleanTree(map[string]string{
				"AGENT.md": baseAgent + "\n- forward refs in `stubs.go`.\n",
			}),
			wantFile: "AGENT.md",
			wantMsg:  "references stubs.go, which does not exist",
		},
		{
			name: "api-facts references absent stubs.go",
			files: cleanTree(map[string]string{
				"docs/port/api-facts.md": baseAPIFacts + "\nSee `stubs.go`.\n",
			}),
			wantFile: "docs/port/api-facts.md",
			wantMsg:  "references stubs.go, which does not exist",
		},
		{
			name: "AGENT.md references stubs.go when stubs.go exists",
			files: cleanTree(map[string]string{
				"stubs.go": "package m\n",
				"AGENT.md": baseAgent + "\n- forward refs in `stubs.go`.\n",
			}),
		},
		{
			name: "api-facts references absent internal/jsonschema",
			files: cleanTree(map[string]string{
				"docs/port/api-facts.md": baseAPIFacts + "\nImports `internal/jsonschema`.\n",
			}),
			wantFile: "docs/port/api-facts.md",
			wantMsg:  "references internal/jsonschema, which does not exist",
		},
		{
			name: "AGENT.md references absent internal/jsonschema",
			files: cleanTree(map[string]string{
				"AGENT.md": baseAgent + "\nUses `internal/jsonschema`.\n",
			}),
			wantFile: "AGENT.md",
			wantMsg:  "references internal/jsonschema, which does not exist",
		},
		{
			name: "api-contracts references absent internal/jsonschema",
			files: cleanTree(map[string]string{
				"docs/api-contracts.md": "# Contracts\n\nUses `internal/jsonschema`.\n",
			}),
			wantFile: "docs/api-contracts.md",
			wantMsg:  "references internal/jsonschema, which does not exist",
		},
		{
			name: "internal/jsonschema reference allowed when directory exists",
			files: cleanTree(map[string]string{
				"internal/jsonschema/schema.go": "package jsonschema\n",
				"docs/port/api-facts.md":        baseAPIFacts + "\nUses `internal/jsonschema`.\n",
			}),
		},
		{
			name: "undocumented custom build tag fails",
			files: cleanTree(map[string]string{
				"custom_tag.go": "//go:build linux && custom_feature\n\npackage m\n",
			}),
			wantFile: "docs/port/api-facts.md",
			wantMsg:  `missing custom build tag "custom_feature" in Build tags section`,
		},
		{
			name: "missing runnable example fails",
			files: cleanTree(map[string]string{
				"examples/new_demo/main.go": "package main\n",
			}),
			wantFile: "docs/port/api-facts.md",
			wantMsg:  `missing runnable example "new_demo" in ## Examples section`,
		},
		{
			name: "missing Go-only package fails",
			files: cleanTree(map[string]string{
				"AGENT.md": baseAgent + "- `extra/` : extra Go-only package.\n",
			}),
			wantFile: "docs/port/api-facts.md",
			wantMsg:  `missing Go-only package "extra/" from AGENT.md`,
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
			found := false
			for _, p := range probs {
				if p.File == tt.wantFile && p.Line > 0 {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("want problem on %q with positive line number, got %v", tt.wantFile, probs)
			}
		})
	}
}
