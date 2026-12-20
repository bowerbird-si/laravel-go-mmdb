# Security

How `laravel-go-mmdb` bounds memory, CPU, and pointer traversal on untrusted `.mmdb` files, and what host applications must still enforce.

## Trust boundaries

- **Untrusted binary input:** `.mmdb` files opened from disk (`Open`) or memory (`OpenBytes`), including search tree nodes, the 16-byte separator, data-section records, internal pointers, and trailing metadata.
- **Untrusted per-request input:** IP address strings arriving from HTTP requests, headers, or external APIs.
- **Trusted configuration:** Reader limits (`MaxFileSize`, `MaxDepth`, `MaxValues`, `MaxPayloadBytes`) and database file paths supplied by the application.

## Defences enforced by this package

1. **In-memory reading without `mmap`:** `Open` opens the file non-blocking on Unix (`O_NONBLOCK`), verifies `info.Mode().IsRegular()` (a directory, device or named pipe is `ErrInvalidDatabase` and a pipe never waits for a writer), checks `info.Size() <= MaxFileSize` before allocating, and reads through `io.LimitReader(f, MaxFileSize+1)` into an immutable owned `[]byte`. Concurrent file truncation or replacement by external updaters cannot cause `SIGBUS` crashes, and the package uses zero `unsafe` code.
2. **Eager section isolation:** On open, the reader locates the last `\xAB\xCD\xEFMaxMind.com` marker within the trailing 128 KiB (`131,072` bytes), verifies `node_count * node_byte_size + 16 <= metadata_marker_offset` using overflow-safe arithmetic, and slices the search tree, data section, and metadata section into disjoint subslices. The data-section decoder cannot read across the 16-byte separator or into metadata.
3. **Search-tree cycle and separator guards:** Tree traversal executes at most 32 bits (IPv4) or 128 bits (IPv6) — and at most 96 bits when precomputing the IPv4 start node — so cycles terminate in bounded time and return `ErrInvalidDatabase`. Records landing in `[node_count + 1, node_count + 15]` (the separator range) are explicitly rejected.
4. **Decoder anti-amplification limits:**
   - `MaxDepth` (default `512`): incremented on entering a map, entering an array, or following a pointer; stops deep nesting and container-pointer cycles. It is also the decoder's recursion limit: a goroutine stack grows as needed and cannot overflow at the default. Raise `MaxDepth` into the millions only together with a large `MaxValues`, never for a file you do not trust.
   - Direct pointer-to-pointer ban: a pointer whose target byte is another pointer (including self-pointers) fails immediately with `ErrInvalidDatabase`.
   - `MaxValues` (default `65,536`): charges `1` for the root, `N` for an array before allocating, and `2 * N` for a map before allocating, recharging pointed-to containers on every visit to stop exponential pointer DAG fan-out. Initial slice/map pre-allocation is capped at 1,024 entries to defeat header-only allocation bombs.
   - `MaxPayloadBytes` (default `2 MiB`): charges every UTF-8 string and `bytes` payload before reading or allocating, recharging shared pointer targets on every visit to stop payload amplification.
5. **Strict MaxMind DB v2 format validation:** Validates UTF-8 on all type-2 strings, requires UTF-8 string map keys (rejecting `bytes` and numeric keys), rejects duplicate keys in metadata and `description` maps, enforces exact byte widths (`double == 8`, `float == 4`, `uint16 <= 2`, `uint32 <= 4`, `int32 <= 4`, `uint64 <= 8`, `uint128 <= 16`, `boolean <= 1`), and rejects deprecated/unknown type tags (`0`, `12`, `13`, `>= 16`).
6. **Panic-free malformed input handling and fuzzing:** All slice indices and integer calculations are bounds- and overflow-checked (tested on 32-bit `GOARCH=386`). Should the reader still panic, `Open`, `OpenBytes`, `GetWithPrefixLen` and `GetAddrWithPrefixLen` return that panic as an `ErrInvalidDatabase` whose message says so, instead of ending the process; the tests fail on such an error. Three Go native fuzz targets (`FuzzOpenAndLookup`, `FuzzDecoder`, `FuzzIPParsing`) ship with committed seed corpora derived exclusively from synthetic databases. They call the internals directly, so a panic fails the fuzz run rather than being turned into an error.

## Application responsibilities

- **Validate untrusted file paths:** Never pass user-controlled paths directly to `mmdb.Open` or `laravelmmdb.Service.OpenPath` without constraining them to an allowed directory.
- **Verify downloaded databases:** When fetching `.mmdb` updates from external mirrors, download over TLS, verify archive sizes and checksums, and replace files atomically before calling `Service.Reload()`.
- **Trust proxy headers deliberately:** When using `laravelmmdb.LookupForRequest(r)`, configure trusted proxies in Laravel for Go so spoofed `X-Forwarded-For` headers cannot forge the client IP returned by `r.IP()`.

## Reporting vulnerabilities

Report security issues privately according to the [Security policy](../SECURITY.md). See also the full [threat model](../design/threat-model.md).
