//go:build linux

package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// osSystem on Linux is meant for a Synology NAS (deploy/nas). DSM runs packages without root,
// so power commands go through sudo, which allow-power.sh permits for exactly these two.
const (
	poweroffCmd = "/sbin/poweroff"
	rebootCmd   = "/sbin/reboot"
)

type osSystem struct {
	mu    sync.Mutex
	timer *time.Timer
	ready bool
}

func newSystem() system { return &osSystem{} }

func asRoot(args ...string) *exec.Cmd {
	if os.Geteuid() == 0 {
		return exec.Command(args[0], args[1:]...)
	}
	return exec.Command("sudo", append([]string{"-n"}, args...)...)
}

// canPower reports whether we may power off. Once allowed it is not asked again.
func (s *osSystem) canPower() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ready {
		s.ready = os.Geteuid() == 0 ||
			exec.Command("sudo", "-n", "-l", poweroffCmd).Run() == nil && exec.Command("sudo", "-n", "-l", rebootCmd).Run() == nil
	}
	return s.ready
}

// Shutdown counts down here: DSM has no countdown of its own that can be cancelled.
func (s *osSystem) Shutdown(delay time.Duration, restart bool) error {
	if !s.canPower() {
		return errNotAllowed
	}
	cmd := poweroffCmd
	if restart {
		cmd = rebootCmd
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.timer != nil {
		s.timer.Stop()
	}
	s.timer = time.AfterFunc(delay, func() {
		log.Printf("running %s", cmd)
		if err := asRoot(cmd).Run(); err != nil {
			log.Printf("%s: %v", cmd, err)
		}
	})
	return nil
}

func (s *osSystem) Abort() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.timer == nil {
		return errors.New("nothing to cancel")
	}
	s.timer.Stop()
	s.timer = nil
	return nil
}

func (s *osSystem) Sleep() error { return errors.New("sleep is not supported here") }

func (s *osSystem) Uptime() time.Duration {
	b, _ := os.ReadFile("/proc/uptime")
	first, _, _ := strings.Cut(string(b), " ")
	secs, _ := strconv.ParseFloat(first, 64)
	return time.Duration(secs * float64(time.Second))
}

// Resume restarts our own countdown after the agent was restarted.
func (s *osSystem) Resume(delay time.Duration, restart bool) error { return s.Shutdown(delay, restart) }

// Notes adds what the phone should know before powering off.
func (s *osSystem) Notes() map[string]any {
	out := map[string]any{}
	if !s.canPower() {
		out["not_allowed"] = true
	}
	if b, err := os.ReadFile("/proc/mdstat"); err == nil && raidBusy(string(b)) {
		out["raid_busy"] = true
	}
	return out
}

var errNotAllowed = fmt.Errorf("the agent may not power off yet: run allow-power.sh as root")
