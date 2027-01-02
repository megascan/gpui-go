package main

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

const ownershipPostSubprocessEnv = "GPUI_OWNERSHIP_POST_SUBPROCESS"

func TestMain(m *testing.M) {
	if os.Getenv(ownershipPostSubprocessEnv) == "1" {
		runExample()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestOwnershipPostExitsCleanly(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("current test executable: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, executable)
	cmd.Env = append(os.Environ(), "ZED_HEADLESS=1", ownershipPostSubprocessEnv+"=1")
	output, err := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatalf("ownership_post timed out:\n%s", output)
	}
	if err != nil {
		t.Fatalf("ownership_post exited with error: %v\noutput:\n%s", err, output)
	}
}
