// Command winverify runs the Windows 11 real-host verification suite: automated
// native `go test` checks (including GPUI_TEST_DISPLAY=1) followed by guided
// interactive hardware checks for DPI awareness (D-WINMANIFEST), toast banners,
// IME composition, clipboard, Narrator, modal loops (D-WINMODALLOOP), and frame
// pacing (D-WINIDLE / D-WINCLOAK).
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

type checkStatus string

const (
	statusPass checkStatus = "PASS"
	statusFail checkStatus = "FAIL"
	statusSkip checkStatus = "SKIP"
)

type commandSpec struct {
	Name string
	Args []string
	Env  []string
}

func (c commandSpec) String() string {
	var parts []string
	parts = append(parts, c.Env...)
	parts = append(parts, c.Name)
	parts = append(parts, c.Args...)
	return strings.Join(parts, " ")
}

type autoCheck struct {
	ID          string
	Title       string
	Description string
	Command     commandSpec
}

type manualCheck struct {
	ID           string
	Title        string
	Tags         []string
	Instructions []string
	Commands     []commandSpec
}

type checkResult struct {
	ID       string
	Kind     string
	Title    string
	Status   checkStatus
	Duration time.Duration
	Notes    string
}

type commandRunner func(spec commandSpec, stdout, stderr io.Writer) error

type options struct {
	autoOnly   bool
	manualOnly bool
	listOnly   bool
	noLaunch   bool
	only       map[string]bool
	reportPath string
}

func defaultAutoChecks() []autoCheck {
	return []autoCheck{
		{
			ID:          "tests-windows",
			Title:       "Windows native packages (platform/windows, a11y/windows, internal/win, urlcheck)",
			Description: "Runs native Windows tests including DirectWrite, UIA, WinRT, DirectX headless renderer, and security checks.",
			Command: commandSpec{
				Name: "go",
				Args: []string{"test", "./platform/windows", "./a11y/windows", "./internal/win/...", "./internal/urlcheck"},
			},
		},
		{
			ID:          "tests-display",
			Title:       "Windows display & GPU tests (GPUI_TEST_DISPLAY=1)",
			Description: "Runs real-display window, DirectX/HLSL, and screen-capture tests.",
			Command: commandSpec{
				Name: "go",
				Args: []string{"test", "./platform/windows", "./internal/win/..."},
				Env:  []string{"GPUI_TEST_DISPLAY=1"},
			},
		},
		{
			ID:          "tests-core",
			Title:       "Core & stylegen tests (., internal/cmd/stylegen)",
			Description: "Verifies core gpui tests (including TestEntityMap_LeakBacktraceFormat) and stylegen contract type-checking.",
			Command: commandSpec{
				Name: "go",
				Args: []string{"test", ".", "./internal/cmd/stylegen"},
			},
		},
	}
}

func defaultManualChecks() []manualCheck {
	return []manualCheck{
		{
			ID:    "dpi",
			Title: "DPI scaling & manifest awareness (D-WINMANIFEST)",
			Tags:  []string{"D-WINMANIFEST"},
			Commands: []commandSpec{
				{Name: "go", Args: []string{"run", "./examples/hello_world"}},
			},
			Instructions: []string{
				"Confirm Task Manager > Details > DPI awareness column reads \"Per-monitor (v2)\".",
				"Move the window between monitors with different scale factors (e.g. 100% and 125%/150%) or change display scaling in Settings.",
				"Verify text remains crisp (no bitmap blur) and window size updates cleanly on WM_DPICHANGED.",
				"Confirm file dialogs / prompts render properly with Common Controls v6.",
			},
		},
		{
			ID:    "toast",
			Title: "Windows 11 toast notifications & action callbacks",
			Tags:  []string{"WIN-REAL", "AUMID"},
			Commands: []commandSpec{
				{Name: "go", Args: []string{"run", "./examples/system_notifications"}},
			},
			Instructions: []string{
				"Click \"Show or replace\" and verify a visible Windows 11 toast banner appears (notifications enabled, DND off).",
				"Verify the notification appears in Action Center and \"GPUI Notifications\" is listed under Settings > System > Notifications.",
				"Click an action button (\"Open\" or \"Snooze\") and confirm the app displays the action callback status.",
				"Post again, click the notification body, and confirm the body click callback is received.",
			},
		},
		{
			ID:    "ime",
			Title: "IME composition & candidate window",
			Tags:  []string{"WIN-REAL", "IME"},
			Commands: []commandSpec{
				{Name: "go", Args: []string{"run", "./examples/input"}},
			},
			Instructions: []string{
				"Switch to a Japanese or Pinyin IME and type into the text input.",
				"Verify composition (preedit/marked) text renders inline and the candidate window tracks near the caret.",
				"Commit a candidate and verify the committed text replaces the composition cleanly.",
			},
		},
		{
			ID:    "clipboard",
			Title: "Windows clipboard copy, cut, and paste",
			Tags:  []string{"WIN-REAL", "Clipboard"},
			Commands: []commandSpec{
				{Name: "go", Args: []string{"run", "./examples/input"}},
			},
			Instructions: []string{
				"Type text, select it, and test Ctrl+C / Ctrl+X / Ctrl+V inside the GPUI input.",
				"Copy text from GPUI and paste into Notepad (and vice versa) to verify cross-application Unicode clipboard transfer.",
			},
		},
		{
			ID:    "narrator",
			Title: "Narrator & UI Automation speech/focus reporting",
			Tags:  []string{"WIN-REAL", "UIA", "Narrator"},
			Commands: []commandSpec{
				{Name: "go", Args: []string{"run", "./examples/a11y"}},
			},
			Instructions: []string{
				"Enable Windows Narrator (Win+Ctrl+Enter).",
				"Tab through controls in examples/a11y and confirm Narrator reads the window title, buttons, labels, and focus changes.",
				"Confirm text input caret movement and selection changes are spoken accurately.",
			},
		},
		{
			ID:    "modal-loop",
			Title: "Nested modal loop drag/resize & dialogs (D-WINMODALLOOP)",
			Tags:  []string{"D-WINMODALLOOP"},
			Commands: []commandSpec{
				{Name: "go", Args: []string{"run", "./examples/image_loading"}},
			},
			Instructions: []string{
				"While async work/loading is active, continuously drag the title bar and live-resize the window.",
				"Verify there is no crash or coroutine fatal, non-coroutine callbacks drain cleanly, and pending tasks resume immediately after releasing the mouse.",
			},
		},
		{
			ID:    "frame-pacing",
			Title: "VSync frame pacing, invisible pause & idle wakeups (D-WINIDLE / D-WINCLOAK)",
			Tags:  []string{"D-WINIDLE", "D-WINCLOAK"},
			Commands: []commandSpec{
				{Name: "go", Args: []string{"run", "./examples/frame_pacing"}, Env: []string{"FRAME_PACING_SECONDS=5"}},
				{Name: "go", Args: []string{"run", "./examples/frame_pacing"}, Env: []string{"FRAME_PACING_SECONDS=20"}},
				{Name: "go", Args: []string{"run", "./examples/frame_pacing"}, Env: []string{"FRAME_PACING_IDLE=1", "FRAME_PACING_SECONDS=30"}},
			},
			Instructions: []string{
				"Run 1 (5s active): verify logged FPS matches monitor refresh rate with no tearing.",
				"Run 2 (20s invisible pause / D-WINCLOAK): minimize for 5s, restore, switch to another virtual desktop (Win+Ctrl+Left/Right) for 5s, return; verify per-second logs stop while hidden/cloaked and resume smoothly.",
				"Run 3 (30s idle / D-WINIDLE): verify Task Manager / Process Explorer shows near-zero CPU and context switches while idle, and immediate repaint on hover/input.",
			},
		},
	}
}

func runCommandExec(spec commandSpec, stdout, stderr io.Writer) error {
	cmd := exec.Command(spec.Name, spec.Args...)
	cmd.Env = append(os.Environ(), spec.Env...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return cmd.Run()
}

func parseOnlyList(raw string) map[string]bool {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	m := make(map[string]bool)
	for _, part := range strings.Split(raw, ",") {
		if id := strings.TrimSpace(part); id != "" {
			m[id] = true
		}
	}
	return m
}

func (o options) selected(id string) bool {
	if len(o.only) == 0 {
		return true
	}
	return o.only[id]
}

func runHarness(opts options, autoChecks []autoCheck, manualChecks []manualCheck, in io.Reader, out io.Writer, runner commandRunner) ([]checkResult, error) {
	if opts.listOnly {
		fmt.Fprintln(out, "Automated checks:")
		for _, c := range autoChecks {
			fmt.Fprintf(out, "  %-16s %s\n", c.ID, c.Title)
		}
		fmt.Fprintln(out, "\nManual hardware checks:")
		for _, c := range manualChecks {
			fmt.Fprintf(out, "  %-16s %s\n", c.ID, c.Title)
		}
		return nil, nil
	}

	var results []checkResult

	if !opts.manualOnly {
		for _, c := range autoChecks {
			if !opts.selected(c.ID) {
				continue
			}
			fmt.Fprintf(out, "\n=== [AUTO] %s: %s ===\n", c.ID, c.Title)
			fmt.Fprintf(out, "Command: %s\n", c.Command.String())
			start := time.Now()
			err := runner(c.Command, out, out)
			dur := time.Since(start)
			res := checkResult{
				ID:       c.ID,
				Kind:     "auto",
				Title:    c.Title,
				Duration: dur,
			}
			if err != nil {
				res.Status = statusFail
				res.Notes = err.Error()
				fmt.Fprintf(out, "Result: FAIL (%v)\n", err)
			} else {
				res.Status = statusPass
				fmt.Fprintf(out, "Result: PASS (%s)\n", dur.Round(time.Millisecond))
			}
			results = append(results, res)
		}
	}

	if !opts.autoOnly {
		reader := bufio.NewReader(in)
		for _, c := range manualChecks {
			if !opts.selected(c.ID) {
				continue
			}
			fmt.Fprintf(out, "\n=== [MANUAL] %s: %s ===\n", c.ID, c.Title)
			for i, step := range c.Instructions {
				fmt.Fprintf(out, "  %d. %s\n", i+1, step)
			}
			if len(c.Commands) > 0 {
				fmt.Fprintln(out, "Commands:")
				for _, cmd := range c.Commands {
					fmt.Fprintf(out, "  %s\n", cmd.String())
				}
			}

			start := time.Now()
			if !opts.noLaunch && len(c.Commands) > 0 {
				fmt.Fprint(out, "Launch example command(s) now? [y/N]: ")
				line, err := readLine(reader)
				if err != nil && !errors.Is(err, io.EOF) {
					return results, err
				}
				if strings.EqualFold(strings.TrimSpace(line), "y") || strings.EqualFold(strings.TrimSpace(line), "yes") {
					for _, cmd := range c.Commands {
						fmt.Fprintf(out, "Running: %s\n", cmd.String())
						if runErr := runner(cmd, out, out); runErr != nil {
							fmt.Fprintf(out, "Command exited with error: %v\n", runErr)
						}
					}
				}
			}

			status, notes, err := promptResult(reader, out, c.ID)
			if err != nil {
				return results, err
			}
			results = append(results, checkResult{
				ID:       c.ID,
				Kind:     "manual",
				Title:    c.Title,
				Status:   status,
				Duration: time.Since(start),
				Notes:    notes,
			})
		}
	}

	report := formatReport(results, runtime.GOOS, runtime.GOARCH)
	fmt.Fprintln(out, "")
	fmt.Fprint(out, report)

	if opts.reportPath != "" {
		if err := os.WriteFile(opts.reportPath, []byte(report), 0o644); err != nil {
			return results, fmt.Errorf("write report %q: %w", opts.reportPath, err)
		}
		fmt.Fprintf(out, "\nSaved report to %s\n", opts.reportPath)
	}

	return results, nil
}

func readLine(r *bufio.Reader) (string, error) {
	line, err := r.ReadString('\n')
	if err != nil && len(line) > 0 && errors.Is(err, io.EOF) {
		return line, nil
	}
	return line, err
}

func promptResult(r *bufio.Reader, out io.Writer, id string) (checkStatus, string, error) {
	for {
		fmt.Fprintf(out, "Record result for %s ([p]ass / [f]ail / [s]kip): ", id)
		line, err := readLine(r)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return statusSkip, "EOF on stdin", nil
			}
			return statusFail, "", err
		}
		answer := strings.ToLower(strings.TrimSpace(line))
		var status checkStatus
		switch answer {
		case "p", "pass":
			status = statusPass
		case "f", "fail":
			status = statusFail
		case "s", "skip":
			status = statusSkip
		default:
			fmt.Fprintln(out, "Please enter p (pass), f (fail), or s (skip).")
			continue
		}
		fmt.Fprintf(out, "Optional notes for %s (press Enter to leave blank): ", id)
		notesLine, err := readLine(r)
		if err != nil && !errors.Is(err, io.EOF) {
			return status, "", err
		}
		return status, strings.TrimSpace(notesLine), nil
	}
}

func formatReport(results []checkResult, goos, goarch string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Windows Host Verification Report (%s/%s)\n\n", goos, goarch)
	fmt.Fprintln(&b, "| Check | Kind | Status | Notes |")
	fmt.Fprintln(&b, "| --- | --- | --- | --- |")
	var passed, failed, skipped int
	for _, r := range results {
		switch r.Status {
		case statusPass:
			passed++
		case statusFail:
			failed++
		case statusSkip:
			skipped++
		}
		notes := strings.ReplaceAll(r.Notes, "|", `\|`)
		fmt.Fprintf(&b, "| `%s` | %s | **%s** | %s |\n", r.ID, r.Kind, r.Status, notes)
	}
	fmt.Fprintf(&b, "\nSummary: %d passed, %d failed, %d skipped (%d total)\n", passed, failed, skipped, len(results))
	return b.String()
}

func hasFailures(results []checkResult) bool {
	for _, r := range results {
		if r.Status == statusFail {
			return true
		}
	}
	return false
}

func main() {
	var (
		autoOnly   = flag.Bool("auto-only", false, "run only automated go test suites")
		manualOnly = flag.Bool("manual-only", false, "run only interactive manual hardware checks")
		listOnly   = flag.Bool("list", false, "list all automated and manual check IDs and exit")
		noLaunch   = flag.Bool("no-launch", false, "do not prompt to launch example commands during manual checks")
		only       = flag.String("only", "", "comma-separated list of check IDs to run")
		reportPath = flag.String("report", "", "optional file path to write the Markdown pass/fail report")
	)
	flag.Parse()

	if runtime.GOOS != "windows" && !*listOnly {
		fmt.Fprintf(os.Stderr, "warning: winverify is intended for native Windows 11 hosts (current GOOS=%s)\n", runtime.GOOS)
	}

	opts := options{
		autoOnly:   *autoOnly,
		manualOnly: *manualOnly,
		listOnly:   *listOnly,
		noLaunch:   *noLaunch,
		only:       parseOnlyList(*only),
		reportPath: *reportPath,
	}

	results, err := runHarness(opts, defaultAutoChecks(), defaultManualChecks(), os.Stdin, os.Stdout, runCommandExec)
	if err != nil {
		fmt.Fprintf(os.Stderr, "winverify: %v\n", err)
		os.Exit(1)
	}
	if hasFailures(results) {
		os.Exit(1)
	}
}
