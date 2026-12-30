# Changelog

All notable changes to this package. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow the package standards'
versioning rules: while the version is `0.x`, a minor release may break, a patch never does.

## [Unreleased]

### Deprecated

- `Version` retains its current value. Read the module version from `runtime/debug.ReadBuildInfo` instead.

## [0.3.0] - 2026-12-30

- **Breaking:** the exported `Version` constant now reports `0.3.0`. Use named fields for configuration literals.

### Migration from 0.2

Replace positional configuration literals with named fields. For example, start with `cfg := laravelmmdb.DefaultConfig()` and set `cfg.DatabasePath = path`. Update any checks for the old `Version` value of `0.1.0`.

### Added

- Call `Reader.Verify()` to check a database before installation.
- Set `MMDB_LAZY_LOAD=true` to open the configured file on first use. Startup still opens it by default.

### Changed

- Decode containers iteratively and size the read buffer from the file.

## [0.2.0] - 2026-12-28

Requires `go.laravel.com` v0.7.0 (was v0.4.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.7.0 (was v0.4.0).

### Migration from 0.1

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-mmdb v0.1.0
    go.laravel.com v0.4.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.7.0 github.com/bowerbird-si/laravel-go-mmdb@v0.2.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-mmdb v0.2.0
    go.laravel.com v0.7.0
)
```

No package API changes are needed.

## [0.1.0] - 2026-12-20

### Added

- Root package `mmdb`, an independent Go implementation of the behaviour of `maxmind-db/reader` that imports only the standard library: it reads MaxMind DB (`.mmdb`) v2 files into an immutable in-memory buffer, traverses 24-, 28- and 32-bit IPv4 and IPv6 search trees, reports prefix lengths and decodes all 12 data types, with typed `Value` accessors, `Value.Decode` into Go structs and a native `Uint128`.
- Typed errors for callers of `errors.Is` and `errors.As`: `ErrInvalidDatabase`, `ErrLimitExceeded` with a `LimitError` naming the limit, `ErrInvalidIP`, `ErrIPv6InIPv4Database`, `ErrClosed`, `ErrInvalidOption` and `ErrIO`.
- Resource limits on every open and lookup: `MaxFileSize` (512 MiB), `MaxDepth` (512), `MaxValues` (65,536) and `MaxPayloadBytes` (2 MiB), each settable with an `Option`.
- `laravelmmdb` subpackage for Laravel for Go v0.4.0: a `Package` that reads the `MMDB_*` environment settings and a goroutine-safe `Service` with `Reload`, `OpenPath` and `OpenBytes`.
- 146 black-box PHP fixtures shared with the Rust owner, three fuzz targets (`FuzzOpenAndLookup`, `FuzzDecoder`, `FuzzIPParsing`) with seed corpora, and user documentation under `docs/`.
- Eight documented differences from PHP, each a `diverged` row: concurrent lookups succeed, and seven rules where the reader is stricter than PHP on malformed databases (file size, metadata field types, search tree checked on open, repeated metadata keys, string types, integer and boolean widths, data section bounds).
