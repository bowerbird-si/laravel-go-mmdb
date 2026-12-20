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
| `ValueError` from `inet_pton()` (a NUL byte in the address) | `mmdb.ErrInvalidIP`, like any other malformed address |

## Deliberate differences from PHP

Every deliberate difference is a `diverged` row in [`parity.toml`](../parity.toml). The [troubleshooting page](troubleshooting.md) names the error you get for each. Code that relied on PHP being lenient needs a change; code that reads a well-formed database, such as one written by the official writer, behaves the same.

1. **Concurrent and reentrant lookups (`reader.reentrancy`):** PHP shares one mutable file stream handle on a `Reader` and throws `\BadMethodCallException` on nested or concurrent lookups. In Go, `mmdb.Reader` keeps an immutable in-memory copy of the database with stack-local per-call decode budgets, so concurrent and reentrant lookups succeed safely across goroutines.
2. **File size cap (`reader.max_file_size`):** `mmdb.Open` refuses a file larger than `MaxFileSize` (512 MiB by default, set with `mmdb.WithMaxFileSize` or `MMDB_MAX_FILE_SIZE`) with `ErrLimitExceeded`. PHP opens a file of any size.
3. **Metadata field types (`metadata.field_types`):** `Open` and `OpenBytes` return `ErrInvalidDatabase` when a format version does not fit 16 bits, `node_count` 32 bits or `build_epoch` 64 bits, when `database_type` or a `description` value is not a `utf8_string`, when `languages` is not an array or when `description` is not a map. PHP accepts all of these.
4. **Search tree checked on open (`metadata.layout_check`):** a database whose search tree and separator run past the metadata marker is refused on open. PHP opens it and every lookup throws `InvalidDatabaseException`.
5. **Repeated metadata keys (`metadata.duplicate_keys`):** refused on open. PHP keeps the last value.
6. **String types (`decoder.string_types`):** a `utf8_string` that is not valid UTF-8, or a map key that is not a `utf8_string` (including `bytes`), fails the lookup with `ErrInvalidDatabase`. PHP returns the bytes unchanged and accepts the key.
7. **Integer and boolean widths (`decoder.scalar_widths`):** an integer wider than its type (`uint16` up to 2 bytes, `uint32` 4, `int32` 4, `uint64` 8, `uint128` 16) or a boolean of a size other than 0 or 1 fails the lookup. PHP decodes the integer from up to 16 bytes and reads the boolean as true.
8. **Data section bounds (`decoder.section_bounds`):** a record cut off at the end of the data section, or a pointer aiming past it, fails the lookup. PHP reads on into the separator and the metadata.
9. **Native 64-bit and 128-bit unsigned integers:** PHP falls back to decimal strings for `uint64` values above `PHP_INT_MAX` and for `uint128` via `gmp` or `bcmath`. Go stores `uint64` natively and represents `uint128` with `mmdb.Uint128` (providing `.String()`, `.Hex()`, `.Bytes()`, and `.BigInt()`).

## Migration traps

- **Empty records vs. errors:** In PHP, `$reader->get($ip)` returns `null` when an address is absent. In Go, `Get` returns `(Value{}, false, nil)` — always check `found` rather than assuming `err == nil` means a record matched.
- **IPv4-mapped IPv6 addresses:** `netip.MustParseAddr("::ffff:192.0.2.1")` is an IPv6 address (`addr.Is6() == true`), so passing it to an IPv4-only database returns `mmdb.ErrIPv6InIPv4Database`, matching PHP. Call `addr.Unmap()` first only if you explicitly want to convert IPv4-mapped IPv6 addresses into IPv4 lookups.
- **Duplicate `Close()` calls:** Calling `Close()` twice returns `mmdb.ErrClosed`, matching PHP's `Reader::close()`. Ignore `ErrClosed` if your shutdown path may close a reader more than once.
