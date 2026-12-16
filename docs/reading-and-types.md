# Reading databases and data types

Open MaxMind DB files from disk or memory, inspect metadata, run IPv4 and IPv6 lookups with prefix lengths, and extract typed Go values including `Uint128`.

## Opening and closing a reader

Use `mmdb.Open(path, opts...)` to read a regular `.mmdb` file into an immutable in-memory buffer, or `mmdb.OpenBytes(data, opts...)` to open an existing byte slice without touching the filesystem. `OpenBytes` copies its input so mutating the caller's slice afterwards cannot affect the reader.

```go
reader, err := mmdb.Open(
	"database.mmdb",
	mmdb.WithMaxFileSize(128*1024*1024),
	mmdb.WithMaxDepth(512),
	mmdb.WithMaxValues(65536),
	mmdb.WithMaxPayloadBytes(2*1024*1024),
)
if err != nil {
	return err
}
defer reader.Close()
```

A `Reader` has no mutable file cursor and is safe for concurrent and reentrant lookups from multiple goroutines. Calling `Close()` releases the backing buffer; any later call to `Get`, `GetAddr`, `GetWithPrefixLen`, `GetAddrWithPrefixLen`, `Metadata`, or `Close` returns `mmdb.ErrClosed`. Use `reader.IsClosed()` to inspect reader state.

## Inspecting metadata

`reader.Metadata()` returns a defensive copy of `mmdb.Metadata`:

| Field | Go type | Meaning |
| --- | --- | --- |
| `BinaryFormatMajorVersion` | `uint16` | MMDB binary format major version (typically `2`) |
| `BinaryFormatMinorVersion` | `uint16` | MMDB binary format minor version |
| `BuildEpoch` | `uint64` | Unix build timestamp in seconds |
| `DatabaseType` | `string` | Database schema name (for example `Synthetic-City`) |
| `Description` | `map[string]string` | Locale-keyed descriptions (empty map when omitted) |
| `IPVersion` | `uint16` | `4` for IPv4-only databases or `6` for IPv6 dual-stack databases |
| `Languages` | `[]string` | Locale tags present in records (empty slice when omitted) |
| `NodeByteSize` | `uint32` | Byte width of one search tree node (`6`, `7`, or `8`) |
| `NodeCount` | `uint32` | Number of nodes in the binary search tree (`0` for an empty tree) |
| `RecordSize` | `uint16` | Bit width of a single search tree record (`24`, `28`, or `32`) |
| `SearchTreeSize` | `uint64` | Total search tree byte length (`NodeCount * NodeByteSize`) |

## IPv4, IPv6, and prefix lengths

All four lookup methods traverse 24-bit, 28-bit, and 32-bit search trees:

- `Get(ip string) (Value, bool, error)` and `GetAddr(addr netip.Addr) (Value, bool, error)` return the decoded value and whether a record matched.
- `GetWithPrefixLen(ip string) (Value, bool, int, error)` and `GetAddrWithPrefixLen(addr netip.Addr) (Value, bool, int, error)` also return the number of search-tree bits matched (`0..=32` for IPv4 addresses, `0..=128` for IPv6 addresses), even when `found` is `false`.
- `Lookup(ip string, dst any) (bool, error)` and `LookupAddr(addr netip.Addr, dst any) (bool, error)` decode matching records directly into a Go struct, map, slice, or scalar pointer.

Address handling rules:

- **IPv4 in an IPv6 database:** IPv4 addresses walk from the precomputed `::/96` subtree root and report an IPv4 prefix length (`0..=32`). If the IPv6 tree terminates before 96 leading zero bits, lookups return that covering record (or not found) with `prefixLen = 0`.
- **IPv6 in an IPv4 database:** Any IPv6 address — including IPv4-mapped IPv6 addresses such as `::ffff:192.0.2.1` — fails with `mmdb.ErrIPv6InIPv4Database`.
- **Strict IP parsing:** Empty strings, CIDR ranges (`192.0.2.1/24`), ports (`192.0.2.1:80`), bracketed addresses (`[2001:db8::1]`), leading or trailing whitespace, and IPv6 zone IDs (`fe80::1%eth0`) fail with `mmdb.ErrInvalidIP`.

## Inspecting decoded values

Every decoded record is a tagged `mmdb.Value`. Check `val.Kind()` or call typed accessors:

| MMDB type | `mmdb.Kind` | Accessor | Go type |
| --- | --- | --- | --- |
| UTF-8 string (2) | `KindUTF8String` | `AsString()` | `string` |
| Double (3) | `KindDouble` | `AsFloat64()` | `float64` |
| Bytes (4) | `KindBytes` | `AsBytes()` | `[]byte` (copied) |
| Uint16 (5) | `KindUint16` | `AsUint16()` | `uint16` |
| Uint32 (6) | `KindUint32` | `AsUint32()` | `uint32` |
| Map (7) | `KindMap` | `AsMap()`, `Get(k)`, `Path(ks...)` | `map[string]Value` |
| Int32 (8) | `KindInt32` | `AsInt32()` | `int32` |
| Uint64 (9) | `KindUint64` | `AsUint64()` | `uint64` |
| Uint128 (10) | `KindUint128` | `AsUint128()` | `mmdb.Uint128` |
| Array (11) | `KindArray` | `AsArray()` | `[]Value` |
| Boolean (14) | `KindBool` | `AsBool()` | `bool` |
| Float (15) | `KindFloat` | `AsFloat32()` | `float32` |

`Value.Any()` converts a `Value` tree recursively to plain Go types (`map[string]any`, `[]any`, scalars, and `Uint128`). `Value.Decode(&dst)` populates Go structs using `mmdb`, `maxminddb`, or `json` struct tags (in that precedence order, with `"-"` skipping a field).

## Working with `Uint128`

`mmdb.Uint128` stores unsigned 128-bit integers losslessly without external dependencies. It is comparable with `==` and provides:

- `High() uint64` and `Low() uint64`
- `Bytes() [16]byte` (big-endian)
- `String() string` (base-10 decimal) and `Hex() string` (lowercase base-16)
- `BigInt() *big.Int`
- `Cmp(other Uint128) int` and `IsZero() bool`
- `MarshalText() ([]byte, error)` for JSON and text encoding
