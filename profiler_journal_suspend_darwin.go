//go:build darwin || ios

package gpui

import (
	"time"

	"golang.org/x/sys/unix"
)

func init() {
	systemSuspendedTime = darwinSuspendedTime
}

func darwinSuspendedTime() (time.Duration, bool) {
	var uptime, monotonic unix.Timespec
	if unix.ClockGettime(unix.CLOCK_UPTIME_RAW, &uptime) != nil {
		return 0, false
	}
	if unix.ClockGettime(unix.CLOCK_MONOTONIC_RAW, &monotonic) != nil {
		return 0, false
	}
	suspended := time.Duration(monotonic.Nano() - uptime.Nano())
	if suspended < 0 {
		return 0, true
	}
	return suspended, true
}
