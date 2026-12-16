package mmdb

import (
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

// FuzzOpenAndLookup feeds arbitrary bytes into OpenBytes under tight limits and
// exercises Metadata, Get, GetWithPrefixLen, and Close on any database that opens.
func FuzzOpenAndLookup(f *testing.F) {
	seedMMDBFiles(f)
	f.Add([]byte{})
	f.Add([]byte("\xab\xcd\xefMaxMind.com"))

	probeIPs := []string{
		"192.0.2.1",
		"0.0.0.0",
		"255.255.255.255",
		"2001:db8::1",
		"::192.0.2.1",
		"::ffff:192.0.2.1",
		"::",
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		r, err := OpenBytes(data, WithMaxFileSize(4*1024*1024))
		if err != nil {
			return
		}
		defer func() { _ = r.Close() }()

		_, _ = r.Metadata()
		for _, ip := range probeIPs {
			_, _, _ = r.Get(ip)
			_, _, _, _ = r.GetWithPrefixLen(ip)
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

	f.Fuzz(func(t *testing.T, ip string) {
		_, _, _ = r4.Get(ip)
		_, _, _, _ = r4.GetWithPrefixLen(ip)
		_, _, _ = r6.Get(ip)
		_, _, _, _ = r6.GetWithPrefixLen(ip)
	})
}
