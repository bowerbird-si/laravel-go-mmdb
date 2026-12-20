package mmdb

import (
	"bytes"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
)

func seedMMDBFiles(f *testing.F) {
	f.Helper()
	entries, err := os.ReadDir(filepath.Join("testdata", "conformance", "dbs"))
	if err != nil {
		f.Fatalf("read seed dbs: %v", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".mmdb" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join("testdata", "conformance", "dbs", entry.Name()))
		if err != nil {
			f.Fatalf("read seed %s: %v", entry.Name(), err)
		}
		// Skip very large seed files in fuzz corpus initialization to keep runs fast.
		if len(raw) <= 64*1024 {
			f.Add(raw)
		}
	}
}

// probeIPs are looked up in every database FuzzOpenAndLookup opens: IPv4 hosts, the IPv4
// hosts in their IPv6 forms, and an IPv6 host.
var probeIPs = []string{
	"192.0.2.1",
	"0.0.0.0",
	"255.255.255.255",
	"2001:db8::1",
	"::192.0.2.1",
	"::ffff:192.0.2.1",
	"::",
}

// FuzzOpenAndLookup feeds arbitrary bytes into the reader under a tight file-size limit and
// exercises the metadata and lookups on any database that opens. Besides the probe addresses
// it looks up the addresses formed from the first 4 and the first 16 input bytes, so the
// fuzzer chooses the path it walks through the search tree.
//
// The public entry points turn a panic into an error. This target calls the internals
// instead, so that a panic on a hostile database fails the run instead of being hidden.
func FuzzOpenAndLookup(f *testing.F) {
	seedMMDBFiles(f)
	f.Add([]byte{})
	f.Add([]byte("\xab\xcd\xefMaxMind.com"))

	cfg, err := applyOptions([]Option{WithMaxFileSize(4 * 1024 * 1024)})
	if err != nil {
		f.Fatal(err)
	}
	var probeAddrs []netip.Addr
	for _, ip := range probeIPs {
		addr, err := parseIPAddress(ip)
		if err != nil {
			f.Fatal(err)
		}
		probeAddrs = append(probeAddrs, addr)
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		r, err := openOwnedBytes(bytes.Clone(data), cfg)
		if err != nil {
			return
		}
		st := r.loadState()
		_ = st.meta.clone()
		addrs := probeAddrs
		if len(data) >= 16 {
			addrs = append(addrs, netip.AddrFrom16([16]byte(data[:16])), netip.AddrFrom4([4]byte(data[:4])))
		}
		for _, addr := range addrs {
			_, _, _, _ = st.lookupAddr(addr)
		}
	})
}

// FuzzDecoder feeds arbitrary byte slices directly into the data-section decoder
// at offset 0 with default security limits.
func FuzzDecoder(f *testing.F) {
	f.Add([]byte{0x40})                   // empty string
	f.Add([]byte{0xe0})                   // empty map
	f.Add([]byte{0x00, 0x04})             // empty array
	f.Add([]byte{0x20, 0x00})             // self pointer
	f.Add([]byte{0x00, 0x00})             // extended type 0
	f.Add([]byte{0x01, 0x04, 0x20, 0x00}) // array containing self pointer
	f.Add([]byte{0x00, 0x07})             // boolean false
	f.Add([]byte{0x01, 0x07})             // boolean true
	f.Add([]byte{0x02, 0x07})             // invalid boolean size
	f.Add([]byte{0x5f, 0xff, 0xff, 0xff}) // huge string header without payload

	cfg := DefaultConfig()
	f.Fuzz(func(t *testing.T, data []byte) {
		dec := newDecoder(data, cfg, false)
		_, _ = dec.decodeRoot(0)
	})
}

// FuzzIPParsing feeds arbitrary strings into Get and GetWithPrefixLen against
// valid synthetic IPv4 and IPv6 databases.
func FuzzIPParsing(f *testing.F) {
	r4, err := Open(filepath.Join("testdata", "conformance", "dbs", "synth_ipv4_24.mmdb"))
	if err != nil {
		f.Fatalf("open ipv4 db: %v", err)
	}
	defer func() { _ = r4.Close() }()

	r6, err := Open(filepath.Join("testdata", "conformance", "dbs", "synth_ipv6_24.mmdb"))
	if err != nil {
		f.Fatalf("open ipv6 db: %v", err)
	}
	defer func() { _ = r6.Close() }()

	seeds := []string{
		"",
		"192.0.2.10",
		"192.0.2.1/24",
		" 192.0.2.1 ",
		"192.0.2.1:80",
		"2001:db8::1",
		"[2001:db8::1]",
		"::ffff:192.0.2.55",
		"::192.0.2.55",
		"fe80::1%eth0",
		"not-an-ip",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	st4, st6 := r4.loadState(), r6.loadState()

	// The internals again: Get would turn a panic into an invalid-database error.
	f.Fuzz(func(t *testing.T, ip string) {
		addr, err := parseIPAddress(ip)
		if err != nil {
			return
		}
		_, _, _, _ = st4.lookupAddr(addr)
		_, _, _, _ = st6.lookupAddr(addr)
	})
}
