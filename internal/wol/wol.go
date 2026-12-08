// Package wol builds and sends Wake-on-LAN magic packets.
package wol

import (
	"bytes"
	"fmt"
	"net"
)

// MagicPacket returns 6 x 0xFF followed by the MAC address repeated 16 times.
func MagicPacket(mac string) ([]byte, error) {
	hw, err := net.ParseMAC(mac)
	if err != nil {
		return nil, fmt.Errorf("bad MAC %q: %w", mac, err)
	}
	if len(hw) != 6 {
		return nil, fmt.Errorf("MAC must be 6 bytes, got %d", len(hw))
	}
	var b bytes.Buffer
	b.Write(bytes.Repeat([]byte{0xFF}, 6))
	for i := 0; i < 16; i++ {
		b.Write(hw)
	}
	return b.Bytes(), nil
}

// Send sends the magic packet for mac to each broadcast address (host or host:port, default port 9).
// It returns an error only if every send failed.
func Send(mac string, broadcasts []string) error {
	pkt, err := MagicPacket(mac)
	if err != nil {
		return err
	}
	var lastErr error
	sent := 0
	for _, addr := range broadcasts {
		if _, _, err := net.SplitHostPort(addr); err != nil {
			addr = net.JoinHostPort(addr, "9")
		}
		ua, err := net.ResolveUDPAddr("udp4", addr)
		if err != nil {
			lastErr = err
			continue
		}
		conn, err := net.DialUDP("udp4", nil, ua)
		if err != nil {
			lastErr = err
			continue
		}
		// Send a few times: UDP can drop and the NIC only needs one.
		for i := 0; i < 3; i++ {
			if _, err := conn.Write(pkt); err == nil {
				sent++
			} else {
				lastErr = err
			}
		}
		conn.Close()
	}
	if sent == 0 {
		if lastErr == nil {
			lastErr = fmt.Errorf("no broadcast address configured")
		}
		return lastErr
	}
	return nil
}
