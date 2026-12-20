package mmdb_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"testing"

	"github.com/bowerbird-si/laravel-go-mmdb"
)

// The README, the guide and the Rust twin name these numbers.
func TestDefaultLimitsMatchTheDocumentation(t *testing.T) {
	if mmdb.DefaultMaxFileSize != 512*1024*1024 || mmdb.DefaultMaxDepth != 512 ||
		mmdb.DefaultMaxValues != 65536 || mmdb.DefaultMaxPayloadBytes != 2*1024*1024 {
		t.Fatalf("exported defaults differ from the documentation: %d %d %d %d",
			mmdb.DefaultMaxFileSize, mmdb.DefaultMaxDepth, mmdb.DefaultMaxValues, mmdb.DefaultMaxPayloadBytes)
	}
	want := mmdb.Config{MaxFileSize: 512 * 1024 * 1024, MaxDepth: 512, MaxValues: 65536, MaxPayloadBytes: 2 * 1024 * 1024}
	if got := mmdb.DefaultConfig(); got != want {
		t.Fatalf("DefaultConfig(): got %+v, want %+v", got, want)
	}
}

// twoLeafDatabase is a one-node IPv4 database with records of recordSize bits whose two leaves
// point at two strings placed leftOffset bytes into the data section. The left record is
// 0x00234561 or 0x01234561 and the right one six more, so every byte of a node differs from its
// neighbours.
func twoLeafDatabase(t *testing.T, recordSize uint16, leftOffset uint32) []byte {
	t.Helper()
	left := 1 + 16 + leftOffset
	right := left + 6

	data := make([]byte, leftOffset)
	data = append(data, 0x45, 'l', 'e', 'f', 't', '!') // UTF-8 string "left!"
	data = append(data, 0x45, 'r', 'i', 'g', 'h', 't') // UTF-8 string "right", six bytes later

	var lb, rb [4]byte
	binary.BigEndian.PutUint32(lb[:], left)
	binary.BigEndian.PutUint32(rb[:], right)

	var meta synthEnc
	meta.mapHeader(7)
	meta.str("binary_format_major_version")
	meta.uint16Val(2)
	meta.str("binary_format_minor_version")
	meta.uint16Val(0)
	meta.str("build_epoch")
	meta.uint64Val(1)
	meta.str("database_type")
	meta.str("Synthetic-RecordBytes")
	meta.str("ip_version")
	meta.uint16Val(4)
	meta.str("node_count")
	meta.uint32Val(1)
	meta.str("record_size")
	meta.uint16Val(uint16(recordSize))

	var out bytes.Buffer
	switch recordSize {
	case 24:
		out.Write(lb[1:4])
		out.Write(rb[1:4])
	case 28:
		out.Write(lb[1:4])
		// The left record's high nibble sits in the top four bits of the middle byte, the right
		// record's in the bottom four.
		out.WriteByte(byte((left>>20)&0xF0) | byte((right>>24)&0x0F))
		out.Write(rb[1:4])
	default:
		out.Write(lb[:])
		out.Write(rb[:])
	}
	out.Write(make([]byte, 16))
	out.Write(data)
	out.WriteString("\xab\xcd\xefMaxMind.com")
	out.Write(meta.buf)
	return out.Bytes()
}

// 24-bit records hold three bytes each; 28-bit records add a high nibble per record in the middle
// byte; 32-bit records hold four bytes each. 0.0.0.1 takes the left branch and 192.0.2.1 the right.
func TestLookupReadsEveryByteOfARecord(t *testing.T) {
	for _, tc := range []struct {
		recordSize uint16
		leftOffset uint32
	}{{24, 0x0023_4550}, {28, 0x0123_4550}, {32, 0x0123_4550}} {
		r, err := mmdb.OpenBytes(twoLeafDatabase(t, tc.recordSize, tc.leftOffset))
		if err != nil {
			t.Fatalf("record size %d: OpenBytes: %v", tc.recordSize, err)
		}
		meta, err := r.Metadata()
		if err != nil || meta.RecordSize != tc.recordSize {
			t.Fatalf("record size %d: metadata says %d (%v)", tc.recordSize, meta.RecordSize, err)
		}
		for ip, want := range map[string]string{"0.0.0.1": "left!", "192.0.2.1": "right"} {
			val, found, err := r.Get(ip)
			if err != nil || !found {
				t.Fatalf("record size %d: Get(%s): found=%v err=%v", tc.recordSize, ip, found, err)
			}
			if got, _ := val.AsString(); got != want {
				t.Fatalf("record size %d: Get(%s): got %q, want %q", tc.recordSize, ip, got, want)
			}
		}
		_ = r.Close()
	}
}

// A 27-bit pointer (size class 2) carries three value bits in its control byte and 24 more in
// the three bytes after it. Its target here needs all of them: it sits 2^24 + 66,051 bytes past
// the 526,336 base of that size class.
func TestPointer27BitUsesEveryValueBit(t *testing.T) {
	const valueBits = 1
	const low24 = 0x010203
	target := 526336 + valueBits<<24 + low24
	data := make([]byte, target)
	data[0] = 0xE1                               // map of one pair
	data[1], data[2] = 0x41, 'p'                 // key "p"
	data[3] = 0x20 | 2<<3 | valueBits            // pointer, size class 2, value bits
	data[4], data[5], data[6] = 0x01, 0x02, 0x03 // low 24 bits
	data = append(data, 0x43, 'f', 'a', 'r')     // UTF-8 string "far" at the target

	r, err := mmdb.OpenBytes(buildSingleRecordIPv4DB(data, nil))
	if err != nil {
		t.Fatalf("OpenBytes: %v", err)
	}
	defer func() { _ = r.Close() }()
	val, found, err := r.Get("192.0.2.1")
	if err != nil || !found {
		t.Fatalf("Get: found=%v err=%v", found, err)
	}
	place, ok := val.Get("p")
	if !ok {
		t.Fatalf("the pointer did not resolve to the map's value: %+v", val)
	}
	if got, _ := place.AsString(); got != "far" {
		t.Fatalf("pointer resolved to %q, want %q", got, "far")
	}
}

// Size bits 29, 30 and 31 add one, two and three bytes to 29, 285 and 65,821. Each byte of the
// three-byte form matters.
func TestExtendedSizeUsesEverySizeByte(t *testing.T) {
	for _, tc := range []struct{ size, headerLen int }{{29 + 0x7F, 2}, {285 + 0x0102, 3}, {65821 + 0x01_0203, 4}} {
		var data synthEnc
		data.header(2, tc.size)
		data.buf = append(data.buf, bytes.Repeat([]byte("x"), tc.size)...)
		r, err := mmdb.OpenBytes(buildSingleRecordIPv4DB(data.buf, nil))
		if err != nil {
			t.Fatalf("size %d: OpenBytes: %v", tc.size, err)
		}
		val, found, err := r.Get("192.0.2.1")
		_ = r.Close()
		if err != nil || !found {
			t.Fatalf("size %d: found=%v err=%v", tc.size, found, err)
		}
		if got, _ := val.AsString(); len(got) != tc.size || len(data.buf) != tc.headerLen+tc.size {
			t.Fatalf("size %d: decoded %d bytes from a %d-byte field", tc.size, len(got), len(data.buf))
		}
	}
}

// A map charges two values per pair before anything decoded after it is charged.
func TestMapChargesTwoValuesPerPairBeforeItsSiblings(t *testing.T) {
	build := func(pairs int) []byte {
		var inner synthEnc
		inner.mapHeader(pairs)
		for i := range pairs {
			inner.str(fmt.Sprintf("k%05d", i))
			inner.uint16Val(1)
		}
		var root synthEnc
		root.mapHeader(2)
		root.str("m")
		root.buf = append(root.buf, inner.buf...)
		root.str("a")
		root.arrayHeader(2)
		root.uint16Val(1)
		root.uint16Val(1)
		return root.buf
	}
	// Seven values sit outside the inner map: the root, its two keys and two values, and the
	// array's two elements. 32,764 pairs make 65,535 with them; 32,765 make 65,537.
	for _, tc := range []struct {
		pairs int
		ok    bool
	}{{32764, true}, {32765, false}} {
		r, err := mmdb.OpenBytes(buildSingleRecordIPv4DB(build(tc.pairs), nil))
		if err != nil {
			t.Fatalf("%d pairs: OpenBytes: %v", tc.pairs, err)
		}
		_, found, err := r.Get("192.0.2.1")
		_ = r.Close()
		if tc.ok && (err != nil || !found) {
			t.Fatalf("%d pairs: expected a record, got found=%v err=%v", tc.pairs, found, err)
		}
		if !tc.ok && !errors.Is(err, mmdb.ErrLimitExceeded) {
			t.Fatalf("%d pairs: expected ErrLimitExceeded, got %v", tc.pairs, err)
		}
	}
}

// An IPv4 walk stops after 32 bits, even when the node it ends on has a leaf one step further.
func TestIPv4WalkStopsAfterThirtyTwoBits(t *testing.T) {
	// Node 0 has both records lead to node 1; in node 1 the left record is a leaf (record 18: two
	// nodes, the separator, data offset 0) and the right one loops back to node 1.
	tree := []byte{0, 0, 1, 0, 0, 1, 0, 0, 18, 0, 0, 1}
	var data synthEnc
	data.str("leaf")
	var meta synthEnc
	meta.mapHeader(7)
	meta.str("binary_format_major_version")
	meta.uint16Val(2)
	meta.str("binary_format_minor_version")
	meta.uint16Val(0)
	meta.str("build_epoch")
	meta.uint64Val(1)
	meta.str("database_type")
	meta.str("Synthetic-Depth32")
	meta.str("ip_version")
	meta.uint16Val(4)
	meta.str("node_count")
	meta.uint32Val(2)
	meta.str("record_size")
	meta.uint16Val(24)

	db := bytes.Join([][]byte{tree, make([]byte, 16), data.buf, []byte("\xab\xcd\xefMaxMind.com"), meta.buf}, nil)
	r, err := mmdb.OpenBytes(db)
	if err != nil {
		t.Fatalf("OpenBytes: %v", err)
	}
	defer func() { _ = r.Close() }()
	// 0.0.0.0 turns left twice and reaches the leaf; 255.255.255.255 never does.
	if val, found, prefix, err := r.GetWithPrefixLen("0.0.0.0"); err != nil || !found || prefix != 2 {
		t.Fatalf("0.0.0.0: found=%v prefix=%d err=%v", found, prefix, err)
	} else if got, _ := val.AsString(); got != "leaf" {
		t.Fatalf("0.0.0.0: got %q", got)
	}
	if _, _, prefix, err := r.GetWithPrefixLen("255.255.255.255"); !errors.Is(err, mmdb.ErrInvalidDatabase) {
		t.Fatalf("255.255.255.255: expected ErrInvalidDatabase, got prefix=%d err=%v", prefix, err)
	}
}

// Lookup and LookupAddr return the decode error of a record they found.
func TestLookupReportsDecodeErrors(t *testing.T) {
	r, err := mmdb.Open(conformanceDBPath("synth_ipv4_24.mmdb"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	addr := netip.MustParseAddr("192.0.2.10")

	var notAMap int
	for name, lookup := range map[string]func() (bool, error){
		"Lookup":     func() (bool, error) { return r.Lookup("192.0.2.10", &notAMap) },
		"LookupAddr": func() (bool, error) { return r.LookupAddr(addr, &notAMap) },
	} {
		found, err := lookup()
		if !found || err == nil {
			t.Fatalf("%s: a map record into an int must be found with a decode error, got found=%v err=%v", name, found, err)
		}
	}

	var label struct {
		Network string `mmdb:"network_label"`
	}
	if found, err := r.LookupAddr(addr, &label); !found || err != nil || label.Network != "192.0.2.0/24" {
		t.Fatalf("LookupAddr into a struct: found=%v err=%v network=%q", found, err, label.Network)
	}
}
