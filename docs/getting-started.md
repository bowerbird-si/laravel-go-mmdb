# Getting started

Install `laravel-go-mmdb`, open a MaxMind DB file from disk or memory, run your first IP lookup, and register the optional Laravel for Go adapter.

## Prerequisites

- Go 1.27 or newer
- A MaxMind DB (`.mmdb`) v2 binary database file
- Laravel for Go (`go.laravel.com` v0.3.0) only if you use the `laravelmmdb` subpackage

## Install

```shellscript
go get github.com/bowerbird-si/laravel-go-mmdb
```

The root `mmdb` package depends only on the Go standard library.

## Your first lookup

Open a `.mmdb` file with `mmdb.Open` and query an address with `Get` or `GetWithPrefixLen`:

```go
package main

import (
	"fmt"
	"log"

	"github.com/bowerbird-si/laravel-go-mmdb"
)

func main() {
	reader, err := mmdb.Open("path/to/database.mmdb")
	if err != nil {
		log.Fatal(err)
	}
	defer reader.Close()

	record, found, prefixLen, err := reader.GetWithPrefixLen("192.0.2.10")
	if err != nil {
		log.Fatal(err)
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
}
```

## Laravel for Go setup

Register `laravelmmdb.New` in `laravel.Options.Packages` to load `MMDB_*` environment settings and share a single goroutine-safe `*laravelmmdb.Service` across routes and background jobs:

```go
app, err := laravel.New(laravel.Options{
	Packages: []laravel.Package{
		laravelmmdb.New(func(cfg *laravelmmdb.Config) {
			cfg.DatabasePath = "database/maxmind/city.mmdb"
		}),
	},
})
```

Inside a route handler, look up the client IP with `laravelmmdb.LookupForRequest(r)` or an explicit address with `laravelmmdb.Get(r.Context(), ip)`.

## Next steps

- Learn all decoded value types and `Metadata` fields in [Reading databases and data types](reading-and-types.md).
- Configure `MMDB_*` environment variables and atomic reloads in [Laravel integration](laravel.md).
- Copy working recipes in the [Cookbook](cookbook.md).
