// Package laravelmmdb integrates [github.com/bowerbird-si/laravel-go-mmdb]
// with Laravel for Go (go.laravel.com v0.4.0).
//
// Register [New] in laravel.Options.Packages to load MMDB_* environment
// settings, open an optional configured database at application boot, and
// expose a goroutine-safe [*Service] via [From].
package laravelmmdb
