//go:build !windows && !linux

package main

import (
	"errors"
	"time"
)

// The agent only does real work on Windows and Linux; this keeps the package building elsewhere.
type osSystem struct{}

func newSystem() system { return osSystem{} }

var errUnsupported = errors.New("not supported on this system")

func (osSystem) Shutdown(time.Duration, bool) error { return errUnsupported }
func (osSystem) Abort() error                       { return errUnsupported }
func (osSystem) Sleep() error                       { return errUnsupported }
func (osSystem) Uptime() time.Duration              { return 0 }
