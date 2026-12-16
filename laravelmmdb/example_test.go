package laravelmmdb_test

import (
	"fmt"
	"path/filepath"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-mmdb/laravelmmdb"
)

func ExampleNew() {
	dbPath := filepath.Join("..", "testdata", "conformance", "dbs", "synth_ipv4_24.mmdb")

	pkg := laravelmmdb.New(func(cfg *laravelmmdb.Config) {
		cfg.DatabasePath = dbPath
	})

	_ = laravel.Options{
		Packages: []laravel.Package{pkg},
		Routes: laravel.Routes{
			Bare: func(router *routing.Router, _ *config.Config) {
				router.Get("/geo", func(r *web.Request) *web.Response {
					val, found, err := laravelmmdb.LookupForRequest(r)
					if err != nil || !found {
						return web.Text("unknown")
					}
					city, _ := val.Path("city", "names", "en")
					name, _ := city.AsString()
					return web.Text(name)
				})
			},
		},
	}

	fmt.Println("laravelmmdb package configured")
	// Output: laravelmmdb package configured
}
