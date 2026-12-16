# Cookbook

Task-oriented recipes for decoding typed Go structs, computing matched CIDR networks, reloading databases in Laravel for Go, and running concurrent in-memory lookups.

## Decode geolocation records into a typed struct

**Goal:** Map nested MaxMind DB fields into a strongly typed Go struct without manual map traversal.

**Setup:** Import `github.com/bowerbird-si/laravel-go-mmdb` and annotate struct fields with `mmdb:"..."` (or `maxminddb:"..."` / `json:"..."`).

```go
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

reader, err := mmdb.Open("testdata/conformance/dbs/synth_ipv4_24.mmdb")
if err != nil {
	return err
}
defer reader.Close()

var geo geoRecord
found, err := reader.Lookup("192.0.2.10", &geo)
if err != nil {
	return err
}
if found {
	fmt.Printf("%s (%s) %s\n", geo.City.Names["en"], geo.Country.ISOCode, geo.Location.TimeZone)
}
```

**How it works and pitfalls:** `Lookup` leaves struct fields unchanged when a key is absent in the database record, and returns an error on numeric overflow or incompatible types (for example, decoding a string into an integer field). Check `found` before trusting zero-valued fields.

## Compute the matched CIDR network prefix

**Goal:** Turn the prefix length returned by `GetAddrWithPrefixLen` into a canonical `netip.Prefix` for logging, caching, or rate limiting.

**Setup:** Import `net/netip` and `github.com/bowerbird-si/laravel-go-mmdb`.

```go
reader, err := mmdb.Open("testdata/conformance/dbs/synth_ipv6_24.mmdb")
if err != nil {
	return err
}
defer reader.Close()

addr := netip.MustParseAddr("192.0.2.55")
record, found, prefixLen, err := reader.GetAddrWithPrefixLen(addr)
if err != nil {
	return err
}
network := netip.PrefixFrom(addr, prefixLen).Masked()
fmt.Printf("network=%s found=%v valid=%v\n", network, found, record.IsValid())
// network=192.0.2.0/24 found=true valid=true
```

**How it works and pitfalls:** For IPv4 addresses looked up in an IPv6 database, `prefixLen` is already scaled to `0..=32` so `netip.PrefixFrom(addr, prefixLen)` matches `addr`'s 32-bit width. Even when `found` is `false`, `network` represents the largest empty prefix around `addr` in the search tree.

## Reload a replaced database without downtime in Laravel

**Goal:** Refresh a local `.mmdb` file after an out-of-band updater replaces it on disk while HTTP traffic continues to query the old reader.

**Setup:** Register `laravelmmdb.New` with `DatabasePath` pointing to the local `.mmdb` file.

```go
cfg := laravelmmdb.DefaultConfig()
cfg.DatabasePath = "/var/lib/mmdb/active.mmdb"

svc, err := laravelmmdb.NewService(cfg)
if err != nil {
	return err
}
defer svc.Close()

// After an updater atomically renames a new .mmdb file into place:
if err := svc.Reload(); err != nil {
	// Previous reader stays active if the new file is corrupt or unreadable.
	return err
}
```

**How it works and pitfalls:** Because `mmdb.Open` reads the file into an owned in-memory buffer rather than using `mmap`, replacing or truncating the file on disk never triggers `SIGBUS`. `Reload` opens and validates the replacement file completely before swapping it in atomically, then closes the previous reader.

## Run concurrent lookups from an in-memory buffer

**Goal:** Embed or fetch a database into memory once and serve parallel lookups from multiple goroutines under tight bounds.

**Setup:** Import `os`, `sync`, and `github.com/bowerbird-si/laravel-go-mmdb`.

```go
raw, err := os.ReadFile("testdata/conformance/dbs/synth_ipv6_24.mmdb")
if err != nil {
	return err
}
reader, err := mmdb.OpenBytes(raw, mmdb.WithMaxFileSize(32*1024*1024))
if err != nil {
	return err
}
defer reader.Close()

addrs := []string{"192.0.2.55", "203.0.113.7", "2001:db8:1:2::42", "::ffff:192.0.2.55"}
var wg sync.WaitGroup
for _, ip := range addrs {
	wg.Add(1)
	go func(target string) {
		defer wg.Done()
		val, found, err := reader.Get(target)
		if err != nil || !found {
			return
		}
		fmt.Println(target, val.Kind())
	}(ip)
}
wg.Wait()
```

**How it works and pitfalls:** Every `Get` call allocates its own stack-local decoder budget and reads from immutable slices, so concurrent calls never block each other or corrupt shared state. If another goroutine calls `Close()`, in-flight lookups finish cleanly and subsequent calls receive `mmdb.ErrClosed`.
