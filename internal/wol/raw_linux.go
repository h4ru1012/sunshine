//go:build linux

package wol

import (
	"fmt"
	"net"
	"syscall"
)

const etherTypeWOL = 0x0842

func htons(v uint16) uint16 { return v<<8 | v>>8 }

// SendRaw sends the magic packet as a bare Ethernet frame (EtherType 0x0842) out of iface,
// once to the target MAC and once to broadcast — the way routers' WoL pages do it.
// Needs CAP_NET_RAW.
func SendRaw(mac, iface string) error {
	pkt, err := MagicPacket(mac)
	if err != nil {
		return err
	}
	ifi, err := net.InterfaceByName(iface)
	if err != nil {
		return err
	}
	target, _ := net.ParseMAC(mac)
	fd, err := syscall.Socket(syscall.AF_PACKET, syscall.SOCK_RAW, int(htons(etherTypeWOL)))
	if err != nil {
		return fmt.Errorf("raw socket: %w", err)
	}
	defer syscall.Close(fd)
	var lastErr error
	sent := 0
	for _, dst := range []net.HardwareAddr{target, {0xff, 0xff, 0xff, 0xff, 0xff, 0xff}} {
		frame := make([]byte, 0, 14+len(pkt))
		frame = append(frame, dst...)
		frame = append(frame, ifi.HardwareAddr...)
		frame = append(frame, byte(etherTypeWOL>>8), byte(etherTypeWOL&0xff))
		frame = append(frame, pkt...)
		sa := &syscall.SockaddrLinklayer{Protocol: htons(etherTypeWOL), Ifindex: ifi.Index, Halen: 6}
		copy(sa.Addr[:], dst)
		if err := syscall.Sendto(fd, frame, 0, sa); err != nil {
			lastErr = err
		} else {
			sent++
		}
	}
	if sent == 0 {
		return lastErr
	}
	return nil
}
