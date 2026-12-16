package mmdb_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"math/big"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/bowerbird-si/laravel-go-mmdb"
)

// Minimal MaxMind DB v2 synthetic builder for unit/security tests derived from
// the public MaxMind DB File Format Specification v2.0.
type synthEnc struct {
	buf []byte
}

func (e *synthEnc) header(typeNum int, size int) {
	if typeNum <= 7 {
		e.ctrlAndSize(byte(typeNum<<5), size)
		return
	}
	e.ctrlAndSize(0, size)
	// Extended type byte sits immediately after the control byte, BEFORE extended size bytes.
	// Insert it right after the control byte.
	ctrlIdx := len(e.buf) - 1
	switch {
	case size >= 65821:
		ctrlIdx -= 3
	case size >= 285:
		ctrlIdx -= 2
	case size >= 29:
		ctrlIdx--
	}
	e.buf = slices.Insert(e.buf, ctrlIdx+1, byte(typeNum-7))
}

func (e *synthEnc) ctrlAndSize(top byte, size int) {
	switch {
	case size < 29:
		e.buf = append(e.buf, top|byte(size))
	case size < 285:
		e.buf = append(e.buf, top|29, byte(size-29))
	case size < 65821:
		v := uint16(size - 285)
		e.buf = append(e.buf, top|30, byte(v>>8), byte(v))
	default:
		v := uint32(size - 65821)
		e.buf = append(e.buf, top|31, byte(v>>16), byte(v>>8), byte(v))
	}
}

func (e *synthEnc) str(s string) {
	e.header(2, len(s))
	e.buf = append(e.buf, s...)
}

func (e *synthEnc) rawStr(b []byte) {
	e.header(2, len(b))
	e.buf = append(e.buf, b...)
}

func (e *synthEnc) rawBytes(b []byte) {
	e.header(4, len(b))
	e.buf = append(e.buf, b...)
}

func (e *synthEnc) uint16Val(v uint16) {
	if v == 0 {
		e.header(5, 0)
		return
	}
	if v <= 0xFF {
		e.header(5, 1)
		e.buf = append(e.buf, byte(v))
		return
	}
	e.header(5, 2)
	e.buf = append(e.buf, byte(v>>8), byte(v))
}

func (e *synthEnc) uint32Val(v uint32) {
	if v == 0 {
		e.header(6, 0)
		return
	}
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], v)
	i := 0
	for i < 4 && b[i] == 0 {
		i++
	}
	e.header(6, 4-i)
	e.buf = append(e.buf, b[i:]...)
}

func (e *synthEnc) uint64Val(v uint64) {
	if v == 0 {
		e.header(9, 0)
		return
	}
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], v)
	i := 0
	for i < 8 && b[i] == 0 {
		i++
	}
	e.header(9, 8-i)
	e.buf = append(e.buf, b[i:]...)
}

func (e *synthEnc) doubleBits(bits uint64) {
	e.header(3, 8)
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], bits)
	e.buf = append(e.buf, b[:]...)
}

func (e *synthEnc) floatBits(bits uint32) {
	e.header(15, 4)
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], bits)
	e.buf = append(e.buf, b[:]...)
}

func (e *synthEnc) mapHeader(pairs int) {
	e.header(7, pairs)
}

func (e *synthEnc) arrayHeader(elems int) {
	e.header(11, elems)
}

func buildSingleRecordIPv4DB(dataSection []byte, metaOverride []byte) []byte {
	// 1 node (24-bit = 6 bytes): both bit 0 and bit 1 point to data offset 0 (record = nodeCount + 16 = 17).
	tree := []byte{0, 0, 17, 0, 0, 17}
	sep := make([]byte, 16)
	marker := []byte("\xab\xcd\xefMaxMind.com")

	var meta []byte
	if metaOverride != nil {
		meta = metaOverride
	} else {
		var enc synthEnc
		enc.mapHeader(7)
		enc.str("binary_format_major_version")
		enc.uint16Val(2)
		enc.str("binary_format_minor_version")
		enc.uint16Val(0)
		enc.str("build_epoch")
		enc.uint64Val(1765843200)
		enc.str("database_type")
		enc.str("Synthetic-Unit")
		enc.str("ip_version")
		enc.uint16Val(4)
		enc.str("node_count")
		enc.uint32Val(1)
		enc.str("record_size")
		enc.uint16Val(24)
		meta = enc.buf
	}

	var out bytes.Buffer
	out.Write(tree)
	out.Write(sep)
	out.Write(dataSection)
	out.Write(marker)
	out.Write(meta)
	return out.Bytes()
}

func TestDuplicateMetadataKeysRejected(t *testing.T) {
	var meta synthEnc
	meta.mapHeader(8)
	meta.str("binary_format_major_version")
	meta.uint16Val(2)
	meta.str("binary_format_minor_version")
	meta.uint16Val(0)
	meta.str("build_epoch")
	meta.uint64Val(1765843200)
	meta.str("database_type")
	meta.str("First")
	meta.str("database_type") // duplicate key!
	meta.str("Second")
	meta.str("ip_version")
	meta.uint16Val(4)
	meta.str("node_count")
	meta.uint32Val(1)
	meta.str("record_size")
	meta.uint16Val(24)

	db := buildSingleRecordIPv4DB([]byte{0x40}, meta.buf)
	if _, err := mmdb.OpenBytes(db); !errors.Is(err, mmdb.ErrInvalidDatabase) {
		t.Fatalf("expected ErrInvalidDatabase for duplicate metadata key, got %v", err)
	}
}

func TestDuplicateDescriptionKeysRejected(t *testing.T) {
	var meta synthEnc
	meta.mapHeader(8)
	meta.str("binary_format_major_version")
	meta.uint16Val(2)
	meta.str("binary_format_minor_version")
	meta.uint16Val(0)
	meta.str("build_epoch")
	meta.uint64Val(1765843200)
	meta.str("database_type")
	meta.str("Synthetic-DupDesc")
	meta.str("ip_version")
	meta.uint16Val(4)
	meta.str("node_count")
	meta.uint32Val(1)
	meta.str("record_size")
	meta.uint16Val(24)
	meta.str("description")
	meta.mapHeader(2)
	meta.str("en")
	meta.str("First")
	meta.str("en") // duplicate locale!
	meta.str("Second")

	db := buildSingleRecordIPv4DB([]byte{0x40}, meta.buf)
	if _, err := mmdb.OpenBytes(db); !errors.Is(err, mmdb.ErrInvalidDatabase) {
		t.Fatalf("expected ErrInvalidDatabase for duplicate description key, got %v", err)
	}
}

func TestDuplicateDataMapKeysLastWins(t *testing.T) {
	var data synthEnc
	data.mapHeader(2)
	data.str("k")
	data.str("first")
	data.str("k")
	data.str("second")

	r, err := mmdb.OpenBytes(buildSingleRecordIPv4DB(data.buf, nil))
	if err != nil {
		t.Fatalf("OpenBytes: %v", err)
	}
	defer func() { _ = r.Close() }()

	val, found, err := r.Get("192.0.2.1")
	if err != nil || !found {
		t.Fatalf("Get: found=%v err=%v", found, err)
	}
	got, _ := val.Get("k")
	if s, ok := got.AsString(); !ok || s != "second" {
		t.Fatalf("expected last key value %q, got %q (ok=%v)", "second", s, ok)
	}
}

func TestInvalidUTF8StringRejected(t *testing.T) {
	var data synthEnc
	data.rawStr([]byte{0xFF, 0xFE, 0xFD})

	r, err := mmdb.OpenBytes(buildSingleRecordIPv4DB(data.buf, nil))
	if err != nil {
		t.Fatalf("OpenBytes: %v", err)
	}
	defer func() { _ = r.Close() }()

	if _, _, err := r.Get("192.0.2.1"); !errors.Is(err, mmdb.ErrInvalidDatabase) {
		t.Fatalf("expected ErrInvalidDatabase for invalid UTF-8 string, got %v", err)
	}
}

func TestBytesAsMapKeyRejected(t *testing.T) {
	var data synthEnc
	data.mapHeader(1)
	data.rawBytes([]byte("key"))
	data.str("val")

	r, err := mmdb.OpenBytes(buildSingleRecordIPv4DB(data.buf, nil))
	if err != nil {
		t.Fatalf("OpenBytes: %v", err)
	}
	defer func() { _ = r.Close() }()

	if _, _, err := r.Get("192.0.2.1"); !errors.Is(err, mmdb.ErrInvalidDatabase) {
		t.Fatalf("expected ErrInvalidDatabase for bytes map key, got %v", err)
	}
}

func TestBooleanInvalidSizeRejected(t *testing.T) {
	for _, size := range []byte{2, 3, 28, 29} {
		// Extended type 14 -> ctrl = size, ext = 7
		data := []byte{size, 7, 0, 0, 0}
		r, err := mmdb.OpenBytes(buildSingleRecordIPv4DB(data, nil))
		if err != nil {
			t.Fatalf("OpenBytes (size=%d): %v", size, err)
		}
		_, _, err = r.Get("192.0.2.1")
		_ = r.Close()
		if !errors.Is(err, mmdb.ErrInvalidDatabase) {
			t.Fatalf("boolean size=%d: expected ErrInvalidDatabase, got %v", size, err)
		}
	}
}

func TestOversizedIntegerWidthsRejected(t *testing.T) {
	cases := []struct {
		name    string
		typeNum int
		badSize int
	}{
		{"uint16_3b", 5, 3},
		{"uint32_5b", 6, 5},
		{"int32_5b", 8, 5},
		{"uint64_9b", 9, 9},
		{"uint128_17b", 10, 17},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var data synthEnc
			data.header(tc.typeNum, tc.badSize)
			data.buf = append(data.buf, make([]byte, tc.badSize)...)
			r, err := mmdb.OpenBytes(buildSingleRecordIPv4DB(data.buf, nil))
			if err != nil {
				t.Fatalf("OpenBytes: %v", err)
			}
			defer func() { _ = r.Close() }()
			if _, _, err := r.Get("192.0.2.1"); !errors.Is(err, mmdb.ErrInvalidDatabase) {
				t.Fatalf("expected ErrInvalidDatabase for %s, got %v", tc.name, err)
			}
		})
	}
}

func TestTruncatedSearchTreeRejectedOnOpen(t *testing.T) {
	var meta synthEnc
	meta.mapHeader(7)
	meta.str("binary_format_major_version")
	meta.uint16Val(2)
	meta.str("binary_format_minor_version")
	meta.uint16Val(0)
	meta.str("build_epoch")
	meta.uint64Val(1765843200)
	meta.str("database_type")
	meta.str("Truncated-Tree")
	meta.str("ip_version")
	meta.uint16Val(4)
	meta.str("node_count")
	meta.uint32Val(1000) // claims 6000-byte tree, but file only has 22 bytes before marker
	meta.str("record_size")
	meta.uint16Val(24)

	db := buildSingleRecordIPv4DB([]byte{0x40}, meta.buf)
	if _, err := mmdb.OpenBytes(db); !errors.Is(err, mmdb.ErrInvalidDatabase) {
		t.Fatalf("expected ErrInvalidDatabase for truncated search tree, got %v", err)
	}
}

func TestMaxFileSizeAndOptionsValidation(t *testing.T) {
	dbPath := conformanceDBPath("synth_ipv4_24.mmdb")
	raw, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	// File exceeds tight MaxFileSize.
	_, err = mmdb.Open(dbPath, mmdb.WithMaxFileSize(64))
	if !errors.Is(err, mmdb.ErrLimitExceeded) {
		t.Fatalf("Open: expected ErrLimitExceeded, got %v", err)
	}
	var le *mmdb.LimitError
	if !errors.As(err, &le) || le.Kind != mmdb.LimitFileSize || le.Limit != 64 {
		t.Fatalf("Open: unexpected LimitError %#v", le)
	}

	// OpenBytes exceeds tight MaxFileSize.
	_, err = mmdb.OpenBytes(raw, mmdb.WithMaxFileSize(int64(len(raw)-1)))
	if !errors.Is(err, mmdb.ErrLimitExceeded) {
		t.Fatalf("OpenBytes: expected ErrLimitExceeded, got %v", err)
	}

	// Exact MaxFileSize succeeds.
	r, err := mmdb.OpenBytes(raw, mmdb.WithMaxFileSize(int64(len(raw))))
	if err != nil {
		t.Fatalf("OpenBytes at exact limit failed: %v", err)
	}
	_ = r.Close()

	// Invalid options return ErrInvalidOption.
	invalidOpts := [][]mmdb.Option{
		{mmdb.WithMaxFileSize(0)},
		{mmdb.WithMaxFileSize(-1)},
		{mmdb.WithMaxDepth(-1)},
		{mmdb.WithMaxValues(0)},
		{mmdb.WithMaxValues(-5)},
		{mmdb.WithMaxPayloadBytes(-1)},
	}
	for i, opts := range invalidOpts {
		if _, err := mmdb.OpenBytes(raw, opts...); !errors.Is(err, mmdb.ErrInvalidOption) {
			t.Fatalf("case %d: expected ErrInvalidOption, got %v", i, err)
		}
	}

	// Tight custom depth/values/payload limits fail on valid DB.
	if _, err := mmdb.OpenBytes(raw, mmdb.WithMaxDepth(0)); !errors.Is(err, mmdb.ErrLimitExceeded) {
		t.Fatalf("WithMaxDepth(0): expected ErrLimitExceeded on metadata map, got %v", err)
	}
	if _, err := mmdb.OpenBytes(raw, mmdb.WithMaxValues(1)); !errors.Is(err, mmdb.ErrLimitExceeded) {
		t.Fatalf("WithMaxValues(1): expected ErrLimitExceeded on metadata map, got %v", err)
	}
	if _, err := mmdb.OpenBytes(raw, mmdb.WithMaxPayloadBytes(4)); !errors.Is(err, mmdb.ErrLimitExceeded) {
		t.Fatalf("WithMaxPayloadBytes(4): expected ErrLimitExceeded on metadata strings, got %v", err)
	}
}

func TestConcurrentLookupsAndClose(t *testing.T) {
	r, err := mmdb.Open(conformanceDBPath("synth_ipv6_24.mmdb"))
	if err != nil {
		t.Fatal(err)
	}

	ips := []string{
		"192.0.2.55",
		"203.0.113.7",
		"2001:db8:abcd::1",
		"2001:db8:1:2::42",
		"::ffff:192.0.2.55",
		"2001:db9::1",
	}

	var wg sync.WaitGroup
	for g := range 16 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := range 200 {
				ip := ips[(id+i)%len(ips)]
				if _, _, _, err := r.GetWithPrefixLen(ip); err != nil {
					t.Errorf("concurrent GetWithPrefixLen(%s): %v", ip, err)
					return
				}
				if _, err := r.Metadata(); err != nil {
					t.Errorf("concurrent Metadata(): %v", err)
					return
				}
			}
		}(g)
	}
	wg.Wait()

	// Concurrent lookups racing with Close must either succeed or return ErrClosed (no panics/races).
	var closeWG sync.WaitGroup
	for g := range 8 {
		closeWG.Add(1)
		go func(id int) {
			defer closeWG.Done()
			for i := range 100 {
				_, _, err := r.Get(ips[(id+i)%len(ips)])
				if err != nil && !errors.Is(err, mmdb.ErrClosed) {
					t.Errorf("unexpected error during concurrent close: %v", err)
					return
				}
			}
		}(g)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close(): %v", err)
	}
	closeWG.Wait()
	if !r.IsClosed() {
		t.Fatal("expected IsClosed() == true after Close")
	}
}

func TestOpenBytesAndMetadataImmutability(t *testing.T) {
	raw, err := os.ReadFile(conformanceDBPath("synth_ipv4_24.mmdb"))
	if err != nil {
		t.Fatal(err)
	}
	cp := bytes.Clone(raw)
	r, err := mmdb.OpenBytes(cp)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()

	// Wipe caller's buffer; reader must remain unaffected.
	clear(cp)

	m1, err := r.Metadata()
	if err != nil {
		t.Fatal(err)
	}
	m1.Languages[0] = "MUTATED"
	m1.Description["en"] = "MUTATED"

	m2, err := r.Metadata()
	if err != nil {
		t.Fatal(err)
	}
	if m2.Languages[0] != "en" || m2.Description["en"] == "MUTATED" {
		t.Fatalf("Metadata() returned aliased slices/maps: %+v", m2)
	}
}

func TestInvalidIPVariantsAndNetipAddr(t *testing.T) {
	r4, err := mmdb.Open(conformanceDBPath("synth_ipv4_24.mmdb"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r4.Close() }()

	badIPs := []string{
		"",
		"example.com",
		"192.0.2.1/24",
		"[2001:db8::1]",
		"192.0.2.1:80",
		"fe80::1%eth0",
		" 192.0.2.1",
		"192.0.2.1\n",
		"0192.0.2.1",
		"192.0.2",
	}
	for _, ip := range badIPs {
		if _, _, err := r4.Get(ip); !errors.Is(err, mmdb.ErrInvalidIP) {
			t.Fatalf("Get(%q): expected ErrInvalidIP, got %v", ip, err)
		}
	}

	// Invalid netip.Addr and zoned netip.Addr.
	if _, _, err := r4.GetAddr(netip.Addr{}); !errors.Is(err, mmdb.ErrInvalidIP) {
		t.Fatalf("GetAddr(zero): expected ErrInvalidIP, got %v", err)
	}
	zoned := netip.MustParseAddr("fe80::1%eth0")
	if _, _, err := r4.GetAddr(zoned); !errors.Is(err, mmdb.ErrInvalidIP) {
		t.Fatalf("GetAddr(zoned): expected ErrInvalidIP, got %v", err)
	}

	// IPv4-mapped IPv6 netip.Addr on IPv4-only DB must return ErrIPv6InIPv4Database.
	v4in6 := netip.MustParseAddr("::ffff:192.0.2.10")
	if _, _, err := r4.GetAddr(v4in6); !errors.Is(err, mmdb.ErrIPv6InIPv4Database) {
		t.Fatalf("GetAddr(::ffff:192.0.2.10) on IPv4 DB: expected ErrIPv6InIPv4Database, got %v", err)
	}
}

func TestNaNAndNegativeZeroPreserved(t *testing.T) {
	var data synthEnc
	data.mapHeader(4)
	data.str("d_neg_zero")
	data.doubleBits(math.Float64bits(math.Copysign(0, -1)))
	data.str("d_nan")
	data.doubleBits(0x7ff8000000000001)
	data.str("f_neg_zero")
	data.floatBits(math.Float32bits(float32(math.Copysign(0, -1))))
	data.str("f_nan")
	data.floatBits(0x7fc00001)

	r, err := mmdb.OpenBytes(buildSingleRecordIPv4DB(data.buf, nil))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()

	val, found, err := r.Get("192.0.2.1")
	if err != nil || !found {
		t.Fatalf("Get: found=%v err=%v", found, err)
	}
	dnz, _ := val.Get("d_neg_zero")
	if f, ok := dnz.AsFloat64(); !ok || f != 0 || !math.Signbit(f) {
		t.Fatalf("expected double -0.0, got %v (signbit=%v)", f, math.Signbit(f))
	}
	dnan, _ := val.Get("d_nan")
	if f, ok := dnan.AsFloat64(); !ok || !math.IsNaN(f) {
		t.Fatalf("expected double NaN, got %v", f)
	}
	fnz, _ := val.Get("f_neg_zero")
	if f, ok := fnz.AsFloat32(); !ok || f != 0 || !math.Signbit(float64(f)) {
		t.Fatalf("expected float -0.0, got %v", f)
	}
	fnan, _ := val.Get("f_nan")
	if f, ok := fnan.AsFloat32(); !ok || !math.IsNaN(float64(f)) {
		t.Fatalf("expected float NaN, got %v", f)
	}
}

func TestMetadataValidationEdgeCases(t *testing.T) {
	// Unknown extra metadata keys must be accepted (forward compatibility).
	var extra synthEnc
	extra.mapHeader(8)
	extra.str("binary_format_major_version")
	extra.uint16Val(2)
	extra.str("binary_format_minor_version")
	extra.uint16Val(3)
	extra.str("build_epoch")
	extra.uint64Val(1765843200)
	extra.str("database_type")
	extra.str("Synthetic-Extra")
	extra.str("ip_version")
	extra.uint16Val(4)
	extra.str("node_count")
	extra.uint32Val(1)
	extra.str("record_size")
	extra.uint16Val(24)
	extra.str("future_extension_key")
	extra.str("ignored")

	r, err := mmdb.OpenBytes(buildSingleRecordIPv4DB([]byte{0x40}, extra.buf))
	if err != nil {
		t.Fatalf("expected extra metadata key to be accepted, got %v", err)
	}
	meta, _ := r.Metadata()
	if meta.BinaryFormatMinorVersion != 3 {
		t.Fatalf("expected minor version 3, got %d", meta.BinaryFormatMinorVersion)
	}
	_ = r.Close()

	// Non-string description value rejected.
	var badDesc synthEnc
	badDesc.mapHeader(8)
	badDesc.str("binary_format_major_version")
	badDesc.uint16Val(2)
	badDesc.str("binary_format_minor_version")
	badDesc.uint16Val(0)
	badDesc.str("build_epoch")
	badDesc.uint64Val(1765843200)
	badDesc.str("database_type")
	badDesc.str("Bad-Desc")
	badDesc.str("ip_version")
	badDesc.uint16Val(4)
	badDesc.str("node_count")
	badDesc.uint32Val(1)
	badDesc.str("record_size")
	badDesc.uint16Val(24)
	badDesc.str("description")
	badDesc.mapHeader(1)
	badDesc.str("en")
	badDesc.uint16Val(42)

	if _, err := mmdb.OpenBytes(buildSingleRecordIPv4DB([]byte{0x40}, badDesc.buf)); !errors.Is(err, mmdb.ErrInvalidDatabase) {
		t.Fatalf("expected ErrInvalidDatabase for non-string description value, got %v", err)
	}

	// Non-UTF-8 string inside languages array rejected.
	var badLang synthEnc
	badLang.mapHeader(8)
	badLang.str("binary_format_major_version")
	badLang.uint16Val(2)
	badLang.str("binary_format_minor_version")
	badLang.uint16Val(0)
	badLang.str("build_epoch")
	badLang.uint64Val(1765843200)
	badLang.str("database_type")
	badLang.str("Bad-Lang")
	badLang.str("ip_version")
	badLang.uint16Val(4)
	badLang.str("node_count")
	badLang.uint32Val(1)
	badLang.str("record_size")
	badLang.uint16Val(24)
	badLang.str("languages")
	badLang.arrayHeader(1)
	badLang.rawStr([]byte{0xFF, 0xFE})

	if _, err := mmdb.OpenBytes(buildSingleRecordIPv4DB([]byte{0x40}, badLang.buf)); !errors.Is(err, mmdb.ErrInvalidDatabase) {
		t.Fatalf("expected ErrInvalidDatabase for invalid UTF-8 language entry, got %v", err)
	}
}

func TestNilReaderReturnsClosed(t *testing.T) {
	var r *mmdb.Reader
	if !r.IsClosed() {
		t.Fatal("nil reader must report IsClosed() == true")
	}
	if _, err := r.Metadata(); !errors.Is(err, mmdb.ErrClosed) {
		t.Fatalf("nil Metadata: got %v", err)
	}
	if _, _, err := r.Get("192.0.2.1"); !errors.Is(err, mmdb.ErrClosed) {
		t.Fatalf("nil Get: got %v", err)
	}
	if err := r.Close(); !errors.Is(err, mmdb.ErrClosed) {
		t.Fatalf("nil Close: got %v", err)
	}
}

func TestUint128Operations(t *testing.T) {
	zero, err := mmdb.Uint128FromBytes(nil)
	if err != nil || !zero.IsZero() || zero.String() != "0" || zero.Hex() != "0" {
		t.Fatalf("unexpected zero Uint128: %v err=%v", zero, err)
	}
	maxU := mmdb.Uint128FromParts(math.MaxUint64, math.MaxUint64)
	if maxU.String() != "340282366920938463463374607431768211455" {
		t.Fatalf("unexpected max String: %s", maxU.String())
	}
	if maxU.Hex() != "ffffffffffffffffffffffffffffffff" {
		t.Fatalf("unexpected max Hex: %s", maxU.Hex())
	}
	if zero.Cmp(maxU) != -1 || maxU.Cmp(zero) != 1 || maxU.Cmp(maxU) != 0 {
		t.Fatal("unexpected Cmp result")
	}
	b := maxU.Bytes()
	roundTrip, err := mmdb.Uint128FromBytes(b[:])
	if err != nil || roundTrip != maxU {
		t.Fatalf("roundTrip mismatch: %v err=%v", roundTrip, err)
	}
	if txt, err := maxU.MarshalText(); err != nil || string(txt) != maxU.String() {
		t.Fatalf("MarshalText mismatch: %q err=%v", string(txt), err)
	}
	if _, err := mmdb.Uint128FromBytes(make([]byte, 17)); !errors.Is(err, mmdb.ErrInvalidDatabase) {
		t.Fatalf("expected ErrInvalidDatabase for 17-byte input, got %v", err)
	}
}

func TestValueDecodeAndLookup(t *testing.T) {
	r, err := mmdb.Open(conformanceDBPath("synth_ipv4_24.mmdb"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()

	type cityRecord struct {
		City struct {
			Names map[string]string `mmdb:"names"`
		} `mmdb:"city"`
		Country struct {
			ISOCode string `maxminddb:"iso_code"`
		} `mmdb:"country"`
		Location struct {
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
			MetroCode uint16  `mmdb:"metro_code"`
			TimeZone  string  `mmdb:"time_zone"`
		} `mmdb:"location"`
		Ignored string `mmdb:"-"`
	}

	var rec cityRecord
	found, err := r.Lookup("192.0.2.10", &rec)
	if err != nil || !found {
		t.Fatalf("Lookup: found=%v err=%v", found, err)
	}
	if rec.City.Names["en"] != "Aurelia" || rec.Country.ISOCode != "XA" || rec.Location.MetroCode != 701 || rec.Location.TimeZone != "Etc/UTC" {
		t.Fatalf("unexpected decoded struct: %+v", rec)
	}

	// Verify Path helper and Any()
	val, found, err := r.Get("192.0.2.10")
	if err != nil || !found {
		t.Fatalf("Get: found=%v err=%v", found, err)
	}
	cityEN, ok := val.Path("city", "names", "en")
	if !ok {
		t.Fatal("Path(city, names, en) failed")
	}
	if s, ok := cityEN.AsString(); !ok || s != "Aurelia" {
		t.Fatalf("unexpected cityEN %q", s)
	}

	// Test LookupAddr with all_types DB into Uint128 and *big.Int fields.
	rAll, err := mmdb.Open(conformanceDBPath("synth_all_types.mmdb"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rAll.Close() }()

	type allTypesSubset struct {
		U128  mmdb.Uint128 `mmdb:"uint128_max"`
		Big   *big.Int     `mmdb:"uint128_big"`
		Raw   []byte       `mmdb:"bytes"`
		I32   int32        `mmdb:"int32_min"`
		F32   float32      `mmdb:"float_exact"`
		Flag  bool         `mmdb:"bool_true"`
		Items []mmdb.Value `mmdb:"array"`
	}
	var sub allTypesSubset
	found, err = rAll.LookupAddr(netip.MustParseAddr("192.0.2.1"), &sub)
	if err != nil || !found {
		t.Fatalf("LookupAddr: found=%v err=%v", found, err)
	}
	if sub.U128.String() != "340282366920938463463374607431768211455" ||
		sub.Big.String() != "1329227995784915872903807060280344576" ||
		!bytes.Equal(sub.Raw, []byte{0x00, 0x01, 0x7f, 0x80, 0xfe, 0xff}) ||
		sub.I32 != math.MinInt32 ||
		sub.F32 != 3.25 ||
		!sub.Flag ||
		len(sub.Items) != 4 {
		t.Fatalf("unexpected decoded allTypesSubset: %+v", sub)
	}

	// Non-pointer destination fails cleanly.
	if err := val.Decode(rec); !errors.Is(err, mmdb.ErrInvalidOption) {
		t.Fatalf("expected ErrInvalidOption for non-pointer Decode, got %v", err)
	}

	// Non-existent path on disk for Open returns ErrIO + os.ErrNotExist.
	if _, err := mmdb.Open(filepath.Join(t.TempDir(), "missing.mmdb")); !errors.Is(err, mmdb.ErrIO) || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected ErrIO+os.ErrNotExist, got %v", err)
	}
}
