# Troubleshooting

Diagnose common errors from `mmdb` and `laravelmmdb`, understand what triggers each sentinel error, and fix configuration or input mistakes quickly.

## Sentinel error guide

### `mmdb.ErrInvalidDatabase`

- **Symptom:** `Open`, `OpenBytes`, or a lookup returns `ErrInvalidDatabase`.
- **Cause:** One of:
  - The path points to a directory, FIFO, or non-regular file instead of a `.mmdb` file.
  - The trailing 128 KiB does not contain the `\xAB\xCD\xEFMaxMind.com` metadata marker.
  - Required metadata fields are missing, have wrong types, contain duplicate keys, or declare `ip_version` outside `{4, 6}` or `record_size` outside `{24, 28, 32}`.
  - The declared search tree (`node_count * node_byte_size + 16`) extends past the metadata marker, a node pointer lands in the 16-byte separator or cycles through all bits, or the data section contains truncated payloads, pointer-to-pointer chains, invalid UTF-8 strings, non-string map keys, or unsupported type tags.
- **Fix:** Verify the file downloaded completely (check checksums before swapping it into place) and confirm it is an uncompressed `.mmdb` file, not a `.tar.gz` archive or directory. On Unix a named pipe is refused at once and never waits for a writer.

A database PHP opens can still be refused here, on open or on the first lookup: the port is stricter than PHP on malformed files (metadata field types and repeated keys, a search tree that runs past the metadata marker, invalid UTF-8 in a `utf8_string`, a map key that is not a `utf8_string`, an integer or boolean wider than its type, a record or pointer that leaves the data section). Each rule is listed in [Differences from PHP](migrating-from-php.md#deliberate-differences-from-php) with a fixture that shows what PHP does; rewrite the database with a conforming writer.

### `mmdb.ErrLimitExceeded`

- **Symptom:** Opening or querying a database fails with `ErrLimitExceeded` (inspect `*mmdb.LimitError` via `errors.As` to read `Kind` and `Limit`).
- **Cause:** The file exceeds `MaxFileSize` (default 512 MiB), or decoding a record or metadata exceeded `MaxDepth` (default 512), `MaxValues` (default 65,536), or `MaxPayloadBytes` (default 2 MiB).
- **Fix:** For unusually large legitimate databases, raise the specific bound with `mmdb.WithMaxFileSize`, `mmdb.WithMaxDepth`, `mmdb.WithMaxValues`, or `mmdb.WithMaxPayloadBytes` (or the corresponding `MMDB_*` env vars). For untrusted inputs, treat the error as a rejected payload.

### `mmdb.ErrInvalidIP`

- **Symptom:** `Get`, `GetAddr`, `GetWithPrefixLen`, or `GetAddrWithPrefixLen` returns `ErrInvalidIP`.
- **Cause:** The IP string is empty, contains whitespace, includes a CIDR suffix (`192.0.2.1/24`), a port (`192.0.2.1:80`), brackets (`[2001:db8::1]`), or an IPv6 zone identifier (`fe80::1%eth0`), or a zero `netip.Addr{}` was passed.
- **Fix:** Strip ports with `net.SplitHostPort`, remove zone identifiers with `addr.WithZone("")`, or parse with `netip.ParseAddr` before calling `GetAddr`.

### `mmdb.ErrIPv6InIPv4Database`

- **Symptom:** Looking up an IPv6 address or `::ffff:192.0.2.1` returns `ErrIPv6InIPv4Database`.
- **Cause:** The database metadata has `IPVersion == 4`, which only holds a 32-bit IPv4 search tree.
- **Fix:** Open an IPv6 dual-stack database (`IPVersion == 6`), or call `addr.Unmap()` when you intentionally want IPv4-mapped IPv6 addresses treated as IPv4.

### `mmdb.ErrClosed`

- **Symptom:** `Get`, `Metadata`, `Close`, or `Service.Reload` returns `ErrClosed`.
- **Cause:** The reader or service was already closed, or a `nil` `*mmdb.Reader` / `*laravelmmdb.Service` receiver was used.
- **Fix:** Keep one shared reader open for the lifetime of the application and close it only during graceful shutdown.

### `mmdb.ErrIO`

- **Symptom:** `Open` returns an error matching `ErrIO` (and `os.ErrNotExist` or `os.ErrPermission`).
- **Cause:** The file path does not exist or the process lacks read permission.
- **Fix:** Check `MMDB_DATABASE_PATH` (relative paths in `laravelmmdb` resolve against `app.Config().App.BasePath`) and file permissions.

### `laravelmmdb.ErrNoDatabase`

- **Symptom:** Calling `laravelmmdb.Get` or `svc.Metadata()` returns `ErrNoDatabase`.
- **Cause:** `MMDB_DATABASE_PATH` / `Config.DatabasePath` was left empty at boot.
- **Fix:** Set `MMDB_DATABASE_PATH` (or configure `cfg.DatabasePath` in `laravelmmdb.New`), or use `svc.OpenPath(path)` when opening per-request or multi-file databases explicitly.

## Frequently asked questions

**Why does `GetWithPrefixLen` return a non-zero prefix length when `found` is `false`?**
MaxMind DB search trees store empty leaves for unmapped subnets. The prefix length reports how many leading bits were traversed to reach that empty leaf — i.e., the largest enclosing unmapped network.

**Is it safe to share one `*mmdb.Reader` across all HTTP handlers?**
Yes. After `Open` or `OpenBytes` succeeds, the backing buffer and search tree are immutable and every lookup allocates its own local decoder state.
