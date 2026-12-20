# laravel-go-mmdb

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-mmdb/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-mmdb/actions/workflows/ci.yml) [![status: alpha](https://img.shields.io/badge/status-alpha-orange?style=flat)](#status-and-licence) [![Go reference](https://img.shields.io/badge/pkg.go.dev-reference-blue?style=flat&logo=go)](https://pkg.go.dev/github.com/bowerbird-si/laravel-go-mmdb) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://oss.bowerbird.si/go-mmdb/) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%20146%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue?style=flat)](LICENSE) [![Discord](https://img.shields.io/badge/community-Discord-5865F2?style=flat&logo=discord)](https://bowerbird.si/community)
<!-- /kit:badges -->

Independent Go implementation of the behaviour of [`maxmind-db/reader`](https://github.com/maxmind/MaxMind-DB-Reader-php): MaxMind DB (.mmdb) binary database reader for Laravel for Go.

The root `mmdb` package imports only the Go standard library, reads `.mmdb` v2 databases into an immutable in-memory buffer (no `mmap`, safe for concurrent goroutine lookups), traverses 24-, 28-, and 32-bit IPv4 and IPv6 search trees, decodes all 12 MMDB data types including native `Uint128`, and enforces bounded default security limits. The `laravelmmdb` subpackage integrates with Laravel for Go (`go.laravel.com` v0.4.0) for environment configuration, shared lookup services, and atomic reloads. Behaviour is verified against fixtures recorded by running the PHP package.

## Quick start

```sh
go get github.com/bowerbird-si/laravel-go-mmdb
```

```go
package mmdb_test

import (
	"fmt"
	"path/filepath"

	"github.com/bowerbird-si/laravel-go-mmdb"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	reader, err := mmdb.Open(filepath.Join("testdata", "conformance", "dbs", "synth_ipv4_24.mmdb"))
	if err != nil {
		panic(err)
	}
	defer func() { _ = reader.Close() }()

	record, found, prefixLen, err := reader.GetWithPrefixLen("192.0.2.10")
	if err != nil {
		panic(err)
	}
	if !found {
		fmt.Println("not found")
		return
	}

	city, _ := record.Path("city", "names", "en")
	cityName, _ := city.AsString()
	country, _ := record.Path("country", "iso_code")
	isoCode, _ := country.AsString()

	fmt.Printf("%s, %s (/%d)\n", cityName, isoCode, prefixLen)
	// Output: Aurelia, XA (/25)
}
```

The same code is in [`example_test.go`](example_test.go); CI compiles and runs it.

## PHP parity

<!-- kit:parity -->
Follows [maxmind-db/reader](https://github.com/maxmind/MaxMind-DB-Reader-php) 1.15.0 (commit `135915ad1ce9`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 52 | 44 | 8 | 0 | 146 | 2026-12-20 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-mmdb/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

Every deliberate difference is a `diverged` row in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-mmdb/blob/main/parity.toml). All but the first have a case in the shared `conformance/cases/differences.json` (in the Rust repository that owns the fixtures) whose fixture records what PHP does with the same input.

- **Concurrent and reentrant lookups (`reader.reentrancy`):** PHP shares one mutable file stream cursor per `Reader` and throws `\BadMethodCallException` on nested or concurrent lookups. This package keeps an immutable in-memory copy of the database with stack-local per-call decoder budgets, so concurrent and reentrant lookups succeed safely across goroutines.
- **File size cap (`reader.max_file_size`):** the reader loads the whole file into memory, so `Open` refuses a file larger than `MaxFileSize` (512 MiB by default) with `ErrLimitExceeded`. PHP opens a file of any size.
- **Metadata field types (`metadata.field_types`):** the format versions must fit 16 bits, `node_count` 32 bits and `build_epoch` 64 bits; `database_type` and every `description` value must be a `utf8_string`; `languages` must be an array and `description` a map. Anything else is `ErrInvalidDatabase`. PHP accepts any non-negative integer for the versions and `build_epoch`, a `bytes` value where a string is expected, a map as `languages` and an array as `description`.
- **Search tree checked on open (`metadata.layout_check`):** the search tree and the 16-byte separator must end at or before the metadata marker, or the database is refused when it is opened. PHP opens such a file and every lookup then fails.
- **Repeated metadata keys (`metadata.duplicate_keys`):** a key that appears twice in the metadata map or in `description` makes the database invalid. PHP keeps the last value.
- **String types (`decoder.string_types`):** a `utf8_string` must hold valid UTF-8 and a map key must be a `utf8_string`. PHP returns invalid UTF-8 unchanged and accepts a `bytes` key, because both types decode to `string`.
- **Integer and boolean widths (`decoder.scalar_widths`):** each type allows only its own width (`uint16` up to 2 bytes, `uint32` 4, and so on) and a boolean is 0 or 1. PHP decodes an unsigned integer from any width up to 16 bytes and reads any boolean size above 0 as true. Both reject an `int32` wider than 4 bytes and any integer wider than 16 bytes.
- **Data section bounds (`decoder.section_bounds`):** a record cut off at the end of the data section, or a pointer aiming past it, is `ErrInvalidDatabase`. PHP keeps reading into the separator and the metadata and returns what it finds there.
- **Native 64-bit and 128-bit unsigned integers:** `uint64` is returned natively as Go `uint64` and `uint128` as `mmdb.Uint128` rather than falling back to decimal strings above `PHP_INT_MAX`.

## Provenance

This package is an independent implementation of the behaviour of
[maxmind-db/reader](https://github.com/maxmind/MaxMind-DB-Reader-php), which is licensed under Apache-2.0. It was written from
public specifications and from the observed behaviour of the PHP package, and contains no code from it.
The parity fixtures are outputs recorded by running the PHP package.

**Nobody who writes code for this package reads, copies, translates or adapts the PHP package's source
files or its tests.** The specification (`design/SPEC.md`) was written by a separate session; the Go
implementation was written exclusively from `design/SPEC.md`, `design/threat-model.md`,
`design/decisions/`, the public MaxMind DB File Format Specification v2.0, RFC 791/3629/4291/5952,
IEEE 754-2008, and the recorded black-box parity fixtures generated from synthetic databases.

## Installation and configuration

```sh
go get github.com/bowerbird-si/laravel-go-mmdb
```

Use `mmdb.Open` or `mmdb.OpenBytes` with functional options (`WithMaxFileSize`, `WithMaxDepth`, `WithMaxValues`, `WithMaxPayloadBytes`) directly in any Go program. For Laravel for Go applications, register `laravelmmdb.New(...)` in `laravel.Options.Packages` and look up addresses with `laravelmmdb.From(ctx)` or `laravelmmdb.LookupForRequest(r)`. See the [guide](docs/index.md).

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-mmdb` | `go.laravel.com` v0.4.0 | v0.4.0 | v0.4.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
40 tests · 146 PHP fixtures · 3 fuzz targets (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`laravel-rust-mmdb`](https://github.com/bowerbird-si/laravel-rust-mmdb): the Rust version of this package.
<!-- /kit:related -->

## Contributing

Issues and pull requests are welcome, of any size: bug reports, failing test cases, docs fixes, new
features. Contributions written with AI coding agents are welcome too; please say what you checked. Run
`scripts/kit ci` before opening a pull request, and see [CONTRIBUTING.md](CONTRIBUTING.md). If you aren't
sure, open an issue first.

## Credits

Follows the behaviour of [maxmind-db/reader](https://github.com/maxmind/MaxMind-DB-Reader-php); see [Provenance](#provenance).

## Status and licence

Maintenance status: active.

<!-- kit:licence -->
Licence: [MIT](LICENSE).
<!-- /kit:licence -->

Community package, not affiliated with Laravel.
