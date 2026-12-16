// Package mmdb is an independent Go implementation of the behaviour of
// maxmind-db/reader: a read-only MaxMind DB (.mmdb) v2 binary database reader
// for Go and Laravel for Go.
//
// The root package uses only the Go standard library, reads databases into an
// immutable in-memory buffer (no mmap, safe for concurrent goroutine lookups),
// and enforces configurable security limits for file size, nesting depth,
// decoded value count, and expanded payload bytes.
//
// For Laravel for Go applications, see the [github.com/bowerbird-si/laravel-go-mmdb/laravelmmdb]
// subpackage.
//
// Upstream behaviour reference: https://github.com/maxmind/MaxMind-DB-Reader-php
package mmdb
