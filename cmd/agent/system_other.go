//go:build !windows

package main

import (
	"errors"
	"time"
)

// The agent only does real work on Windows; this keeps the package building elsewhere.
type osSystem struct{}

var errUnsupported = errors.New("only supported on Windows")

func (osSystem) Shutdown(time.Duration, bool) error { return errUnsupported }
func (osSystem) Abort() error                       { return errUnsupported }
func (osSystem) Sleep() error                       { return errUnsupported }
func (osSystem) Uptime() time.Duration              { return 0 }
