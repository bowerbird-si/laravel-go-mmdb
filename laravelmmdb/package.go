package laravelmmdb

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"

	laravel "go.laravel.com"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-mmdb"
)

// Package installs the MaxMind DB lookup service in a Laravel for Go
// application. Its zero value registers [DefaultConfig] amended by MMDB_*
// environment variables.
type Package struct {
	configure []func(*Config)
}

var _ laravel.Package = (*Package)(nil)

// New creates a Laravel package for MaxMind DB lookups. Callbacks amend the
// environment-loaded [Config] in order when the application boots.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: slices.Clone(configure)}
}

// Register loads MMDB_* environment settings, runs configuration callbacks,
// opens the configured database when DatabasePath is set, and installs the
// [*Service] on the Laravel application.
func (p *Package) Register(app *laravel.Registrar) error {
	if p == nil {
		return fmt.Errorf("laravelmmdb: %w: nil package", mmdb.ErrInvalidOption)
	}
	cfg := DefaultConfig()
	cfg.readFrom(app.Env())
	if err := app.Env().Err(); err != nil {
		return err
	}
	for _, change := range p.configure {
		if change != nil {
			change(&cfg)
		}
	}
	if cfg.DatabasePath != "" && !filepath.IsAbs(cfg.DatabasePath) {
		if base := app.Config().App.BasePath; base != "" {
			cfg.DatabasePath = filepath.Join(base, cfg.DatabasePath)
		}
	}
	svc, err := NewService(cfg)
	if err != nil {
		return fmt.Errorf("laravelmmdb: %w", err)
	}
	app.Services(svc)
	return nil
}

// From returns the [*Service] registered on ctx's Laravel application.
// Like [laravel.ServicesOf], it requires an application context.
func From(ctx context.Context) *Service {
	return laravel.ServicesOf[*Service](ctx)
}

// ConfigFrom returns a copy of the [Config] registered on ctx's Laravel
// application.
func ConfigFrom(ctx context.Context) Config {
	return From(ctx).Config()
}

// Get looks up ipAddress using the [*Service] registered on ctx
// (PHP: MaxMind\Db\Reader::get).
func Get(ctx context.Context, ipAddress string) (mmdb.Value, bool, error) {
	return From(ctx).Get(ipAddress)
}

// GetWithPrefixLen looks up ipAddress using the [*Service] registered on ctx
// and returns the matched network prefix length
// (PHP: MaxMind\Db\Reader::getWithPrefixLen).
func GetWithPrefixLen(ctx context.Context, ipAddress string) (mmdb.Value, bool, int, error) {
	return From(ctx).GetWithPrefixLen(ipAddress)
}

// LookupForRequest looks up the client IP from r.IP() using the [*Service]
// registered on r's application.
func LookupForRequest(r *web.Request) (mmdb.Value, bool, error) {
	return From(r.Context()).Get(r.IP())
}
