package mmdb

import (
	"errors"
	"net/netip"
	"testing"
)

// An IPv6 walk stops after 128 bits. This IPv6 tree loops forever and never reaches a leaf, so the
// walk has to end with an error. The internals are called directly, without the recovery of the
// public functions, to show that it ends cleanly and not with a panic.
func TestIPv6WalkStopsAfterOneHundredTwentyEightBits(t *testing.T) {
	// Both records of node 0 lead to node 1, and both records of node 1 lead back to node 1.
	tree := []byte{0, 0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1}
	str := func(s string) []byte { return append([]byte{byte(2<<5) | byte(len(s))}, s...) }
	u16 := func(v uint16) []byte {
		return []byte{byte(5<<5) | 2, byte(v >> 8), byte(v)}
	}
	pairs := [][2][]byte{
		{str("binary_format_major_version"), u16(2)},
		{str("binary_format_minor_version"), u16(0)},
		{str("build_epoch"), {0x01, 0x02, 0x01}}, // uint64 of one byte
		{str("database_type"), str("Synthetic-Depth128")},
		{str("ip_version"), u16(6)},
		{str("node_count"), {byte(6<<5) | 1, 2}},
		{str("record_size"), u16(24)},
	}
	metadata := []byte{byte(7<<5) | byte(len(pairs))}
	for _, pair := range pairs {
		metadata = append(metadata, pair[0]...)
		metadata = append(metadata, pair[1]...)
	}

	separator := make([]byte, 16)
	db := append(append(append(append([]byte{}, tree...), separator...), []byte("\xab\xcd\xefMaxMind.com")...), metadata...)
	r, err := openOwnedBytes(db, DefaultConfig())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	_, _, _, err = r.loadState().lookupAddr(netip.MustParseAddr("2001:db8::1"))
	if !errors.Is(err, ErrInvalidDatabase) {
		t.Fatalf("expected ErrInvalidDatabase for a tree without leaves, got %v", err)
	}
}
