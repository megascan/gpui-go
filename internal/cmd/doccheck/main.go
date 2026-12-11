// Command doccheck validates documentation, guide snippets, API contracts, and agent skills against Go source code.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const usage = `usage: doccheck [-root dir] [-checks guides,snippets,contracts,skills]

Validates docs/guide/ indexing, guide snippet parity, docs/api-contracts.md symbols, and skills/gpui-go/ coverage.`

var allCheckNames = []string{"guides", "snippets", "contracts", "skills"}

// Diagnostic represents a single documentation check violation.
type Diagnostic struct {
	File    string
	Line    int
	Check   string
	Message string
	Hint    string
}

// String formats a diagnostic with file path, line number, check name, message, and remediation hint.
func (d Diagnostic) String() string {
	line := d.Line
	if line < 1 {
		line = 1
	}
	if d.Hint != "" {
		return fmt.Sprintf("%s:%d: [%s] %s (hint: %s)", d.File, line, d.Check, d.Message, d.Hint)
	}
	return fmt.Sprintf("%s:%d: [%s] %s", d.File, line, d.Check, d.Message)
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("doccheck", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "repository root")
	checksFlag := fs.String("checks", strings.Join(allCheckNames, ","), "comma-separated checks to run (guides,snippets,contracts,skills)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, usage)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	selected, err := parseChecks(*checksFlag)
	if err != nil {
		fmt.Fprintln(stderr, "doccheck:", err)
		return 2
	}
	absRoot, err := filepath.Abs(*root)
	if err != nil {
		fmt.Fprintln(stderr, "doccheck:", err)
		return 2
	}
	var diags []Diagnostic
	for _, name := range selected {
		var d []Diagnostic
		switch name {
		case "guides":
			d, err = checkGuides(absRoot)
		case "snippets":
			d, err = checkSnippets(absRoot)
		case "contracts":
			d, err = checkContracts(absRoot)
		case "skills":
			d, err = checkSkills(absRoot)
		}
		if err != nil {
			fmt.Fprintf(stderr, "doccheck: %s: %v\n", name, err)
			return 2
		}
		diags = append(diags, d...)
	}
	sort.SliceStable(diags, func(i, j int) bool {
		if diags[i].File != diags[j].File {
			return diags[i].File < diags[j].File
		}
		if diags[i].Line != diags[j].Line {
			return diags[i].Line < diags[j].Line
		}
		if diags[i].Check != diags[j].Check {
			return diags[i].Check < diags[j].Check
		}
		return diags[i].Message < diags[j].Message
	})
	for _, d := range diags {
		fmt.Fprintln(stderr, d.String())
	}
	if len(diags) > 0 {
		return 1
	}
	fmt.Fprintf(stdout, "doccheck: ok (%s)\n", strings.Join(selected, ","))
	return 0
}

func parseChecks(raw string) ([]string, error) {
	valid := make(map[string]bool, len(allCheckNames))
	for _, name := range allCheckNames {
		valid[name] = true
	}
	seen := make(map[string]bool)
	var out []string
	for _, part := range strings.Split(raw, ",") {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		if !valid[name] {
			return nil, fmt.Errorf("unknown check %q (valid: %s)", name, strings.Join(allCheckNames, ", "))
		}
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no checks selected (valid: %s)", strings.Join(allCheckNames, ", "))
	}
	return out, nil
}

func readLines(path string) ([]string, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	return strings.Split(text, "\n"), text, nil
}
