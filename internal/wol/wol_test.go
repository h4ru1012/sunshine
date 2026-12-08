package wol

import (
	"bytes"
	"testing"
)

func TestMagicPacket(t *testing.T) {
	p, err := MagicPacket("02-00-5E-10-00-01")
	if err != nil {
		t.Fatal(err)
	}
	if len(p) != 102 {
		t.Fatalf("len = %d, want 102", len(p))
	}
	if !bytes.Equal(p[:6], bytes.Repeat([]byte{0xFF}, 6)) {
		t.Fatal("bad header")
	}
	mac := []byte{0x02, 0x00, 0x5E, 0x10, 0x00, 0x01}
	for i := 0; i < 16; i++ {
		if !bytes.Equal(p[6+i*6:12+i*6], mac) {
			t.Fatalf("repeat %d wrong", i)
		}
	}
	if _, err := MagicPacket("nope"); err == nil {
		t.Fatal("want error for bad MAC")
	}
}
