# Migrating from PHP

Map calls, metadata properties, and exceptions from PHP's `maxmind-db/reader` v1.15.0 to `laravel-go-mmdb`, and review deliberate differences.

## Side-by-side example

PHP (`maxmind-db/reader` v1.15.0):

```php
use MaxMind\Db\Reader;

$reader = new Reader('/path/to/database.mmdb');
[$record, $prefixLen] = $reader->getWithPrefixLen('192.0.2.10');
$meta = $reader->metadata();
$reader->close();
```

Go (`laravel-go-mmdb`):

```go
reader, err := mmdb.Open("/path/to/database.mmdb")
if err != nil {
	return err
}
defer reader.Close()

record, found, prefixLen, err := reader.GetWithPrefixLen("192.0.2.10")
if err != nil {
	return err
}
meta, err := reader.Metadata()
```

## API mapping

| PHP (`maxmind-db/reader` v1.15.0) | Go (`github.com/bowerbird-si/laravel-go-mmdb`) |
| --- | --- |
| `new Reader($path)` | `mmdb.Open(path, opts...)` |
| In-memory buffer open | `mmdb.OpenBytes(data, opts...)` |
| `$reader->get($ip)` | `reader.Get(ip)` / `reader.GetAddr(addr)` |
| `$reader->getWithPrefixLen($ip)` | `reader.GetWithPrefixLen(ip)` / `reader.GetAddrWithPrefixLen(addr)` |
| `$reader->metadata()` | `reader.Metadata()` |
| `$reader->close()` | `reader.Close()` |
| `$meta->binaryFormatMajorVersion` | `meta.BinaryFormatMajorVersion` (`uint16`) |
| `$meta->binaryFormatMinorVersion` | `meta.BinaryFormatMinorVersion` (`uint16`) |
| `$meta->buildEpoch` | `meta.BuildEpoch` (`uint64`) |
| `$meta->databaseType` | `meta.DatabaseType` (`string`) |
| `$meta->description` | `meta.Description` (`map[string]string`) |
| `$meta->ipVersion` | `meta.IPVersion` (`uint16`) |
| `$meta->languages` | `meta.Languages` (`[]string`) |
| `$meta->nodeByteSize` | `meta.NodeByteSize` (`uint32`) |
| `$meta->nodeCount` | `meta.NodeCount` (`uint32`) |
| `$meta->recordSize` | `meta.RecordSize` (`uint16`) |
| `$meta->searchTreeSize` | `meta.SearchTreeSize` (`uint64`) |

## Error mapping

| PHP exception | Go sentinel (`errors.Is`) |
| --- | --- |
| `\InvalidArgumentException` (missing or unreadable file) | `mmdb.ErrIO` (also matches `os.ErrNotExist` / `os.ErrPermission`) |
| `\InvalidArgumentException` (invalid IP string) | `mmdb.ErrInvalidIP` |
| `\InvalidArgumentException` (IPv6 address on IPv4 DB) | `mmdb.ErrIPv6InIPv4Database` |
| `\BadMethodCallException` (read or close after close) | `mmdb.ErrClosed` |
| `MaxMind\Db\Reader\InvalidDatabaseException` (corrupt DB) | `mmdb.ErrInvalidDatabase` |
| `MaxMind\Db\Reader\InvalidDatabaseException` (depth/value/payload limit) | `mmdb.ErrLimitExceeded` and `mmdb.ErrInvalidDatabase` |
| File exceeds configured `MaxFileSize` cap | `mmdb.ErrLimitExceeded` |

## Deliberate differences from PHP

- **Concurrent and reentrant lookups (`reader.reentrancy`):** PHP shares one mutable file stream handle on a `Reader` and throws `\BadMethodCallException` on nested or concurrent lookups. In Go, `mmdb.Reader` keeps an immutable in-memory copy of the database with stack-local per-call decode budgets, so concurrent and reentrant lookups succeed safely across goroutines.
- **Native 64-bit and 128-bit unsigned integers:** PHP falls back to decimal strings for `uint64` values above `PHP_INT_MAX` and for `uint128` via `gmp` or `bcmath`. Go stores `uint64` natively and represents `uint128` with `mmdb.Uint128` (providing `.String()`, `.Hex()`, `.Bytes()`, and `.BigInt()`).
- **Strict MaxMind DB v2 spec validation:** Duplicate keys in the metadata map or `description` map, invalid UTF-8 sequences in UTF-8 string fields, non-string map keys (including `bytes` type 4), boolean control sizes above `1`, and integers exceeding their declared type byte width are rejected with `mmdb.ErrInvalidDatabase`.
- **Bounded file size on open:** `mmdb.Open` and `mmdb.OpenBytes` enforce a default `MaxFileSize` of 512 MiB (configurable with `mmdb.WithMaxFileSize`) and reject non-regular files such as directories or FIFOs.

## Migration traps

- **Empty records vs. errors:** In PHP, `$reader->get($ip)` returns `null` when an address is absent. In Go, `Get` returns `(Value{}, false, nil)` — always check `found` rather than assuming `err == nil` means a record matched.
- **IPv4-mapped IPv6 addresses:** `netip.MustParseAddr("::ffff:192.0.2.1")` is an IPv6 address (`addr.Is6() == true`), so passing it to an IPv4-only database returns `mmdb.ErrIPv6InIPv4Database`, matching PHP. Call `addr.Unmap()` first only if you explicitly want to convert IPv4-mapped IPv6 addresses into IPv4 lookups.
- **Duplicate `Close()` calls:** Calling `Close()` twice returns `mmdb.ErrClosed`, matching PHP's `Reader::close()`. Ignore `ErrClosed` if your shutdown path may close a reader more than once.
