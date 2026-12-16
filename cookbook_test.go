package mmdb_test

import (
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/bowerbird-si/laravel-go-mmdb"
)

// Tests backing the recipes in docs/cookbook.md.

func TestCookbookTypedStructLookup(t *testing.T) {
	type geoRecord struct {
		City struct {
			Names map[string]string `mmdb:"names"`
		} `mmdb:"city"`
		Country struct {
			ISOCode string `mmdb:"iso_code"`
		} `mmdb:"country"`
		Location struct {
			Latitude  float64 `mmdb:"latitude"`
			Longitude float64 `mmdb:"longitude"`
			TimeZone  string  `mmdb:"time_zone"`
		} `mmdb:"location"`
	}

	reader, err := mmdb.Open(filepath.Join("testdata", "conformance", "dbs", "synth_ipv4_24.mmdb"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()

	var geo geoRecord
	found, err := reader.Lookup("192.0.2.10", &geo)
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("expected record for 192.0.2.10")
	}
	if geo.City.Names["en"] != "Aurelia" || geo.Country.ISOCode != "XA" || geo.Location.TimeZone != "Etc/UTC" {
		t.Fatalf("unexpected geo record: %+v", geo)
	}
}

func TestCookbookCIDRPrefix(t *testing.T) {
	reader, err := mmdb.Open(filepath.Join("testdata", "conformance", "dbs", "synth_ipv6_24.mmdb"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()

	addr := netip.MustParseAddr("192.0.2.55")
	_, found, prefixLen, err := reader.GetAddrWithPrefixLen(addr)
	if err != nil || !found {
		t.Fatalf("GetAddrWithPrefixLen: found=%v err=%v", found, err)
	}
	network := netip.PrefixFrom(addr, prefixLen).Masked()
	if network.String() != "192.0.2.0/24" {
		t.Fatalf("expected 192.0.2.0/24, got %s", network)
	}
}

func TestCookbookConcurrentInMemoryLookups(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "conformance", "dbs", "synth_ipv6_24.mmdb"))
	if err != nil {
		t.Fatal(err)
	}
	reader, err := mmdb.OpenBytes(raw, mmdb.WithMaxFileSize(32*1024*1024))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()

	addrs := []string{"192.0.2.55", "203.0.113.7", "2001:db8:1:2::42", "::ffff:192.0.2.55"}
	var wg sync.WaitGroup
	for _, ip := range addrs {
		wg.Add(1)
		go func(target string) {
			defer wg.Done()
			val, found, err := reader.Get(target)
			if err != nil || !found || !val.IsValid() {
				t.Errorf("lookup %s failed: found=%v err=%v", target, found, err)
			}
		}(ip)
	}
	wg.Wait()
}
