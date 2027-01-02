package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultChecks_CoverRequiredHostAreas(t *testing.T) {
	autos := defaultAutoChecks()
	if len(autos) < 3 {
		t.Fatalf("expected at least 3 automated checks, got %d", len(autos))
	}
	hasDisplay := false
	for _, c := range autos {
		for _, env := range c.Command.Env {
			if env == "GPUI_TEST_DISPLAY=1" {
				hasDisplay = true
			}
		}
	}
	if !hasDisplay {
		t.Fatal("automated checks must include a GPUI_TEST_DISPLAY=1 suite")
	}

	wantManual := map[string]bool{
		"dpi":          false,
		"toast":        false,
		"ime":          false,
		"clipboard":    false,
		"narrator":     false,
		"modal-loop":   false,
		"frame-pacing": false,
	}
	for _, m := range defaultManualChecks() {
		if _, ok := wantManual[m.ID]; ok {
			wantManual[m.ID] = true
		}
	}
	for id, found := range wantManual {
		if !found {
			t.Errorf("missing required manual check %q", id)
		}
	}
}

func TestRunHarness_AutoAndManualPassAndReport(t *testing.T) {
	reportPath := filepath.Join(t.TempDir(), "report.md")
	var out bytes.Buffer
	var ran []string

	runner := func(spec commandSpec, stdout, stderr io.Writer) error {
		ran = append(ran, spec.String())
		return nil
	}

	opts := options{
		only:       parseOnlyList("tests-display,dpi,toast"),
		noLaunch:   true,
		reportPath: reportPath,
	}
	stdin := strings.NewReader("p\ncrisp at 125%\nf\nno banner\n")

	results, err := runHarness(opts, defaultAutoChecks(), defaultManualChecks(), stdin, &out, runner)
	if err != nil {
		t.Fatalf("runHarness error: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("got %d results, want 3: %+v", len(results), results)
	}
	if results[0].ID != "tests-display" || results[0].Status != statusPass {
		t.Errorf("result[0] = %+v, want tests-display PASS", results[0])
	}
	if results[1].ID != "dpi" || results[1].Status != statusPass || results[1].Notes != "crisp at 125%" {
		t.Errorf("result[1] = %+v, want dpi PASS with note", results[1])
	}
	if results[2].ID != "toast" || results[2].Status != statusFail || results[2].Notes != "no banner" {
		t.Errorf("result[2] = %+v, want toast FAIL with note", results[2])
	}
	if !hasFailures(results) {
		t.Fatal("hasFailures = false, want true")
	}
	if len(ran) != 1 || !strings.Contains(ran[0], "GPUI_TEST_DISPLAY=1") {
		t.Errorf("unexpected commands run: %v", ran)
	}

	saved, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("ReadFile(%q): %v", reportPath, err)
	}
	reportStr := string(saved)
	for _, want := range []string{"`tests-display`", "`dpi`", "`toast`", "2 passed, 1 failed, 0 skipped"} {
		if !strings.Contains(reportStr, want) {
			t.Errorf("report missing %q:\n%s", want, reportStr)
		}
	}
}

func TestRunHarness_AutoFailureRecorded(t *testing.T) {
	var out bytes.Buffer
	runner := func(spec commandSpec, stdout, stderr io.Writer) error {
		return errors.New("exit status 1")
	}
	opts := options{
		autoOnly: true,
		only:     parseOnlyList("tests-core"),
	}
	results, err := runHarness(opts, defaultAutoChecks(), defaultManualChecks(), strings.NewReader(""), &out, runner)
	if err != nil {
		t.Fatalf("runHarness error: %v", err)
	}
	if len(results) != 1 || results[0].Status != statusFail {
		t.Fatalf("got %+v, want 1 FAIL result", results)
	}
	if !hasFailures(results) {
		t.Fatal("hasFailures = false, want true")
	}
}

func TestRunHarness_ListOnly(t *testing.T) {
	var out bytes.Buffer
	results, err := runHarness(options{listOnly: true}, defaultAutoChecks(), defaultManualChecks(), strings.NewReader(""), &out, nil)
	if err != nil {
		t.Fatalf("runHarness -list error: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("expected 0 results for -list, got %d", len(results))
	}
	for _, id := range []string{"tests-windows", "tests-display", "dpi", "toast", "ime", "clipboard", "narrator", "modal-loop", "frame-pacing"} {
		if !strings.Contains(out.String(), id) {
			t.Errorf("-list output missing %q:\n%s", id, out.String())
		}
	}
}
