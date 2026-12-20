# Changelog

All notable changes to this package. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow the package standards'
versioning rules: while the version is `0.x`, a minor release may break, a patch never does.

## [Unreleased]

## [0.1.0] - 2026-12-20

### Added

- Root package `mmdb`, an independent Go implementation of the behaviour of `maxmind-db/reader` that imports only the standard library: it reads MaxMind DB (`.mmdb`) v2 files into an immutable in-memory buffer, traverses 24-, 28- and 32-bit IPv4 and IPv6 search trees, reports prefix lengths and decodes all 12 data types, with typed `Value` accessors, `Value.Decode` into Go structs and a native `Uint128`.
- Typed errors for callers of `errors.Is` and `errors.As`: `ErrInvalidDatabase`, `ErrLimitExceeded` with a `LimitError` naming the limit, `ErrInvalidIP`, `ErrIPv6InIPv4Database`, `ErrClosed`, `ErrInvalidOption` and `ErrIO`.
- Resource limits on every open and lookup: `MaxFileSize` (512 MiB), `MaxDepth` (512), `MaxValues` (65,536) and `MaxPayloadBytes` (2 MiB), each settable with an `Option`.
- `laravelmmdb` subpackage for Laravel for Go v0.4.0: a `Package` that reads the `MMDB_*` environment settings and a goroutine-safe `Service` with `Reload`, `OpenPath` and `OpenBytes`.
- 146 black-box PHP fixtures shared with the Rust owner, three fuzz targets (`FuzzOpenAndLookup`, `FuzzDecoder`, `FuzzIPParsing`) with seed corpora, and user documentation under `docs/`.
- Eight documented differences from PHP, each a `diverged` row: concurrent lookups succeed, and seven rules where the reader is stricter than PHP on malformed databases (file size, metadata field types, search tree checked on open, repeated metadata keys, string types, integer and boolean widths, data section bounds).
