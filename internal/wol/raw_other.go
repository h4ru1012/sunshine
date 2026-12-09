//go:build !linux

package wol

import "errors"

// SendRaw is Linux-only (AF_PACKET).
func SendRaw(mac, iface string) error { return errors.New("raw WoL frames need Linux") }
