# Laravel integration

Register `laravelmmdb` in a Laravel for Go v0.7.0 application to load `MMDB_*` settings from the environment, share one reader across requests, and reload updated databases without downtime.

## Registering the package

Add `laravelmmdb.New(...)` to `laravel.Options.Packages`:

```go
app, err := laravel.New(laravel.Options{
	Packages: []laravel.Package{
		laravelmmdb.New(func(cfg *laravelmmdb.Config) {
			cfg.DatabasePath = "database/maxmind/city.mmdb"
			cfg.MaxFileSize = 128 * 1024 * 1024
		}),
	},
})
```

During `Register`, the package reads `MMDB_*` environment variables first, runs any callbacks passed to `New` in order, resolves relative `DatabasePath` values against `app.Config().App.BasePath`, and registers `*laravelmmdb.Service` with `app.Services`.

When `DatabasePath` is empty, the application still boots cleanly. Calling default lookup methods (`Get`, `GetAddr`, `GetWithPrefixLen`, `Lookup`, `Metadata`, `Reload`) then returns `laravelmmdb.ErrNoDatabase`, while `OpenPath` and `OpenBytes` remain available with the application's configured security limits.

## Configuration and environment variables

Use named fields in literals for both Config types and for mmdb.Metadata. Future releases may add fields.

| Config field | Environment variable | Default | Notes |
| --- | --- | --- | --- |
| `DatabasePath` | `MMDB_DATABASE_PATH` | `""` | Optional local `.mmdb` file path |
| `LazyLoad` | `MMDB_LAZY_LOAD` | `false` | Open on first use and retry on the next call if opening fails |
| `MaxFileSize` | `MMDB_MAX_FILE_SIZE` | `536870912` (512 MiB) | Must be positive |
| `MaxDepth` | `MMDB_MAX_DEPTH` | `512` | Must be non-negative |
| `MaxValues` | `MMDB_MAX_VALUES` | `65536` | Must be positive |
| `MaxPayloadBytes` | `MMDB_MAX_PAYLOAD_BYTES` | `2097152` (2 MiB) | Must be non-negative |

Invalid environment values (such as a non-integer `MMDB_MAX_DEPTH`) or invalid bounds (such as `MaxFileSize <= 0`) fail application boot immediately.

## Looking up addresses in handlers and jobs

Retrieve the service from any application context with `laravelmmdb.From(ctx)`, or use the package-level helpers:

```go
router.Get("/geo", func(r *web.Request) *web.Response {
	val, found, err := laravelmmdb.LookupForRequest(r)
	if err != nil {
		return web.Text("lookup error").WithStatus(http.StatusBadRequest)
	}
	if !found {
		return web.Text("unknown").WithStatus(http.StatusNotFound)
	}
	city, _ := val.Path("city", "names", "en")
	name, _ := city.AsString()
	return web.Text(name)
})
```

Available helpers:

- `laravelmmdb.From(ctx)` returns the registered `*laravelmmdb.Service`.
- `laravelmmdb.ConfigFrom(ctx)` returns a copy of the active `laravelmmdb.Config`.
- `laravelmmdb.Get(ctx, ip)` and `laravelmmdb.GetWithPrefixLen(ctx, ip)` query the configured database.
- `laravelmmdb.LookupForRequest(r)` queries `r.IP()` against the configured database.

## Opening alternate databases and reloading

`*laravelmmdb.Service` also provides:

- `OpenPath(path string, opts ...mmdb.Option) (*mmdb.Reader, error)` and `OpenBytes(data []byte, opts ...mmdb.Option) (*mmdb.Reader, error)`: open additional `.mmdb` databases (for example Country, City, and ASN databases in companion packages such as `laravel-go-location`) while inheriting the service's security limits. Callers own and close the returned `*mmdb.Reader`.
- `Reload() error`: re-opens `Config.DatabasePath` from disk and atomically swaps the active reader. If the replacement file is corrupt or unreadable, `Reload` returns the error and leaves the previous reader serving traffic.
- `Close() error`: closes the active reader and marks the service closed.
