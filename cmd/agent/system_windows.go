//go:build windows

package main

import (
	"fmt"
	"os/exec"
	"strconv"
	"syscall"
	"time"
)

var (
	powrprof            = syscall.NewLazyDLL("powrprof.dll")
	procSetSuspendState = powrprof.NewProc("SetSuspendState")
	kernel32            = syscall.NewLazyDLL("kernel32.dll")
	procGetTickCount64  = kernel32.NewProc("GetTickCount64")
)

type osSystem struct{}

func newSystem() system { return osSystem{} }

func runShutdown(args ...string) error {
	// Its messages come in the PC's code page, not UTF-8, so report only the exit code.
	if err := exec.Command("shutdown.exe", args...).Run(); err != nil {
		return fmt.Errorf("shutdown.exe: %w", err)
	}
	return nil
}

// Shutdown schedules a forced power-off or restart after delay. Windows shows its own warning.
func (osSystem) Shutdown(delay time.Duration, restart bool) error {
	mode := "/s"
	if restart {
		mode = "/r"
	}
	secs := int(delay.Seconds())
	if secs < 0 {
		secs = 0
	}
	// /f: do not wait for apps asking "save changes?" — nobody is at the PC to answer.
	// /d p:0:0: planned, "other" reason, so the event log does not call it unexpected.
	return runShutdown(mode, "/f", "/t", strconv.Itoa(secs), "/d", "p:0:0", "/c", "Sunshine: 폰에서 요청한 전원 명령이에요.")
}

func (osSystem) Abort() error { return runShutdown("/a") }

// Sleep suspends to RAM (S3). bHibernate=FALSE, bForce ignored on modern Windows, bWakeupEventsDisabled=FALSE
// so Wake-on-LAN can still wake it.
func (osSystem) Sleep() error {
	r, _, err := procSetSuspendState.Call(0, 0, 0)
	if r == 0 {
		return fmt.Errorf("SetSuspendState: %v", err)
	}
	return nil
}

func (osSystem) Uptime() time.Duration {
	r, _, _ := procGetTickCount64.Call()
	return time.Duration(r) * time.Millisecond
}
