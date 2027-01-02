package gpui

import (
	"math"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	suspendKernel32DLL               = windows.NewLazySystemDLL("kernel32.dll")
	suspendKernelbaseDLL             = windows.NewLazySystemDLL("kernelbase.dll")
	procQueryUnbiasedInterruptTime   = suspendKernel32DLL.NewProc("QueryUnbiasedInterruptTime")
	procQueryInterruptTimeKernelbase = suspendKernelbaseDLL.NewProc("QueryInterruptTime")
	procQueryInterruptTimeKernel32   = suspendKernel32DLL.NewProc("QueryInterruptTime")
)

func init() {
	systemSuspendedTime = windowsSuspendedTime
}

func windowsSuspendedTime() (time.Duration, bool) {
	if procQueryUnbiasedInterruptTime.Find() != nil {
		return 0, false
	}
	queryInterrupt := procQueryInterruptTimeKernelbase
	if queryInterrupt.Find() != nil {
		queryInterrupt = procQueryInterruptTimeKernel32
		if queryInterrupt.Find() != nil {
			return 0, false
		}
	}
	var unbiased, interrupt uint64
	r1, _, _ := procQueryUnbiasedInterruptTime.Call(uintptr(unsafe.Pointer(&unbiased)))
	if r1 == 0 {
		return 0, false
	}
	_, _, _ = queryInterrupt.Call(uintptr(unsafe.Pointer(&interrupt)))
	if interrupt <= unbiased {
		return 0, true
	}
	diff := interrupt - unbiased
	const maxTicks = uint64(math.MaxInt64) / 100
	if diff > maxTicks {
		return time.Duration(math.MaxInt64), true
	}
	return time.Duration(diff * 100), true
}
