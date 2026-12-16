# laravel-go-mmdb

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-mmdb/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-mmdb/actions/workflows/ci.yml) [![status: pre-release](https://img.shields.io/badge/status-pre--release-orange?style=flat)](#status-and-licence) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://github.com/bowerbird-si/laravel-go-mmdb/blob/main/docs/index.md) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%20103%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue?style=flat)](LICENSE)
<!-- /kit:badges -->

Independent Go implementation of the behaviour of [`maxmind-db/reader`](https://github.com/maxmind/MaxMind-DB-Reader-php): MaxMind DB (.mmdb) binary database reader for Laravel for Go.

It aims to produce the same output as the PHP package on Laravel for Go, and is tested against fixtures
that PHP itself generates.

**Status:** in development, not released yet.

## Quick start

```sh
go get github.com/bowerbird-si/laravel-go-mmdb
```

```go
package mmdb_test

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-mmdb"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	fmt.Println(mmdb.Version != "")
	// Output: true
}
```

The same code is in [`example_test.go`](example_test.go); CI compiles it, and runs it when it has an `// Output:` line.

## PHP parity

<!-- kit:parity -->
Follows [maxmind-db/reader](https://github.com/maxmind/MaxMind-DB-Reader-php) 1.15.0 (commit `135915ad1ce9`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 45 | 44 | 1 | 0 | 103 | 2026-12-16 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-mmdb/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

None yet. Every deliberate difference is listed here, with its reason.

## Provenance

This package is an independent implementation of the behaviour of
[maxmind-db/reader](https://github.com/maxmind/MaxMind-DB-Reader-php), which is licensed under Apache-2.0. It was written from
public specifications and from the observed behaviour of the PHP package, and contains no code from it.
The parity fixtures are outputs recorded by running the PHP package.

## Installation and configuration

See the [guide](https://github.com/bowerbird-si/laravel-go-mmdb/blob/main/docs/index.md).

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-mmdb` | `go.laravel.com` v0.3.0 | v0.3.0 | v0.3.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
26 tests · 103 PHP fixtures · 3 fuzz targets (counted by `kit readme`)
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
