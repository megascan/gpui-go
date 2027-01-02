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
			wantMsg:  `missing custom build tag "custom_feature" (used in custom_tag.go)`,
		},
		{
			name: "missing runnable example fails",
			files: cleanTree(map[string]string{
				"examples/new_demo/main.go": "package main\n",
			}),
			wantFile: "docs/port/api-facts.md",
			wantMsg:  `missing runnable example "new_demo" from Examples section`,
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
