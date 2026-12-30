package laravelmmdb_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-mmdb"
	"github.com/bowerbird-si/laravel-go-mmdb/laravelmmdb"
)

func sampleDBPath(t *testing.T, name string) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("..", "testdata", "conformance", "dbs", name))
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func TestLaravelPackageIntegration(t *testing.T) {
	dbPath := sampleDBPath(t, "synth_ipv4_24.mmdb")

	app, err := laravel.New(laravel.Options{
		Config: laraveltest.Config(),
		Packages: []laravel.Package{
			laravelmmdb.New(func(cfg *laravelmmdb.Config) {
				cfg.DatabasePath = dbPath
				cfg.MaxFileSize = 16 * 1024 * 1024
			}),
		},
		Routes: laravel.Routes{
			Bare: func(router *routing.Router, _ *config.Config) {
				router.Get("/city", func(r *web.Request) *web.Response {
					val, found, prefixLen, err := laravelmmdb.GetWithPrefixLen(r.Context(), "192.0.2.10")
					if err != nil {
						return web.Text(err.Error()).WithStatus(http.StatusInternalServerError)
					}
					if !found || prefixLen != 25 {
						return web.Text("unexpected miss").WithStatus(http.StatusNotFound)
					}
					city, _ := val.Path("city", "names", "en")
					name, _ := city.AsString()
					return web.Text(name)
				})
				router.Get("/client", func(r *web.Request) *web.Response {
					val, found, err := laravelmmdb.LookupForRequest(r)
					if err != nil {
						return web.Text(err.Error()).WithStatus(http.StatusBadRequest)
					}
					if !found {
						return web.Text("none").WithStatus(http.StatusNotFound)
					}
					city, _ := val.Path("city", "names", "en")
					name, _ := city.AsString()
					return web.Text(name)
				})
				router.Get("/config", func(r *web.Request) *web.Response {
					cfg := laravelmmdb.ConfigFrom(r.Context())
					if cfg.MaxFileSize != 16*1024*1024 {
						return web.Text("bad config").WithStatus(http.StatusInternalServerError)
					}
					return web.Text("ok")
				})
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Error(err)
		}
	})

	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/city", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "Aurelia" {
		t.Fatalf("/city: status=%d body=%q", rec.Code, rec.Body.String())
	}

	req := httptest.NewRequest(http.MethodGet, "/client", nil)
	req.RemoteAddr = "192.0.2.129:54321"
	rec = httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "Aurelia Harbor" {
		t.Fatalf("/client: status=%d body=%q", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/config", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Fatalf("/config: status=%d body=%q", rec.Code, rec.Body.String())
	}
}

func TestLaravelPackageEnvConfigAndOptionalPath(t *testing.T) {
	dbPath := sampleDBPath(t, "synth_ipv6_24.mmdb")

	// Load DatabasePath and limits from MMDB_* environment variables.
	app, err := laravel.New(laravel.Options{
		Config: laraveltest.Config(),
		Env: config.NewEnv(map[string]string{
			"MMDB_DATABASE_PATH":     dbPath,
			"MMDB_MAX_FILE_SIZE":     "8388608",
			"MMDB_MAX_DEPTH":         "256",
			"MMDB_MAX_VALUES":        "10000",
			"MMDB_MAX_PAYLOAD_BYTES": "1048576",
		}),
		Packages: []laravel.Package{laravelmmdb.New()},
		Routes: laravel.Routes{
			Bare: func(router *routing.Router, _ *config.Config) {
				router.Get("/check", func(r *web.Request) *web.Response {
					cfg := laravelmmdb.ConfigFrom(r.Context())
					if cfg.MaxFileSize != 8388608 || cfg.MaxDepth != 256 || cfg.MaxValues != 10000 || cfg.MaxPayloadBytes != 1048576 {
						return web.Text("mismatch").WithStatus(http.StatusInternalServerError)
					}
					val, found, err := laravelmmdb.Get(r.Context(), "2001:db8:1:2::42")
					if err != nil || !found {
						return web.Text("lookup failed").WithStatus(http.StatusInternalServerError)
					}
					zone, _ := val.Get("zone")
					s, _ := zone.AsString()
					return web.Text(s)
				})
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })

	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/check", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "doc-v6-host" {
		t.Fatalf("/check: status=%d body=%q", rec.Code, rec.Body.String())
	}

	// Empty DatabasePath boots cleanly and returns ErrNoDatabase on default lookups.
	appNoDB, err := laravel.New(laravel.Options{
		Config:   laraveltest.Config(),
		Packages: []laravel.Package{laravelmmdb.New()},
		Routes: laravel.Routes{
			Bare: func(router *routing.Router, _ *config.Config) {
				router.Get("/open", func(r *web.Request) *web.Response {
					svc := laravelmmdb.From(r.Context())
					if _, _, err := svc.Get("192.0.2.1"); !errors.Is(err, laravelmmdb.ErrNoDatabase) {
						return web.Text("expected ErrNoDatabase").WithStatus(http.StatusInternalServerError)
					}
					reader, err := svc.OpenPath(dbPath)
					if err != nil {
						return web.Text(err.Error()).WithStatus(http.StatusInternalServerError)
					}
					defer func() { _ = reader.Close() }()
					meta, err := reader.Metadata()
					if err != nil {
						return web.Text(err.Error()).WithStatus(http.StatusInternalServerError)
					}
					return web.Text(meta.DatabaseType)
				})
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = appNoDB.Close() })

	rec = httptest.NewRecorder()
	appNoDB.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/open", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "Synthetic-DualStack" {
		t.Fatalf("/open: status=%d body=%q", rec.Code, rec.Body.String())
	}
}

func TestServiceReloadOpenBytesAndErrors(t *testing.T) {
	tmp := t.TempDir()
	dbFile := filepath.Join(tmp, "active.mmdb")

	v4Bytes, err := os.ReadFile(sampleDBPath(t, "synth_ipv4_24.mmdb"))
	if err != nil {
		t.Fatal(err)
	}
	v6Bytes, err := os.ReadFile(sampleDBPath(t, "synth_ipv6_24.mmdb"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dbFile, v4Bytes, 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := laravelmmdb.DefaultConfig()
	cfg.DatabasePath = dbFile
	svc, err := laravelmmdb.NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}

	meta, err := svc.Metadata()
	if err != nil || meta.IPVersion != 4 {
		t.Fatalf("expected IPv4 metadata, got %+v err=%v", meta, err)
	}

	// Exercise GetAddr, GetAddrWithPrefixLen, Lookup, LookupAddr, OpenBytes.
	if _, found, err := svc.GetAddr(netip.MustParseAddr("192.0.2.10")); err != nil || !found {
		t.Fatalf("GetAddr: found=%v err=%v", found, err)
	}
	if _, found, plen, err := svc.GetAddrWithPrefixLen(netip.MustParseAddr("192.0.2.10")); err != nil || !found || plen != 25 {
		t.Fatalf("GetAddrWithPrefixLen: found=%v plen=%d err=%v", found, plen, err)
	}
	var dst map[string]any
	if found, err := svc.Lookup("192.0.2.10", &dst); err != nil || !found || dst["network_label"] != "192.0.2.0/24" {
		t.Fatalf("Lookup: found=%v dst=%v err=%v", found, dst, err)
	}
	var dst2 map[string]any
	if found, err := svc.LookupAddr(netip.MustParseAddr("192.0.2.10"), &dst2); err != nil || !found {
		t.Fatalf("LookupAddr: found=%v err=%v", found, err)
	}
	memReader, err := svc.OpenBytes(v6Bytes)
	if err != nil {
		t.Fatal(err)
	}
	_ = memReader.Close()

	// Replace file on disk with IPv6 DB and reload atomically.
	if err := os.WriteFile(dbFile, v6Bytes, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := svc.Reload(); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	meta, err = svc.Metadata()
	if err != nil || meta.IPVersion != 6 {
		t.Fatalf("expected IPv6 metadata after Reload, got %+v err=%v", meta, err)
	}

	// Corrupt replacement file leaves previous reader active on failed Reload.
	if err := os.WriteFile(dbFile, []byte("not-an-mmdb"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := svc.Reload(); !errors.Is(err, mmdb.ErrInvalidDatabase) {
		t.Fatalf("expected ErrInvalidDatabase on corrupt Reload, got %v", err)
	}
	if meta, err = svc.Metadata(); err != nil || meta.IPVersion != 6 {
		t.Fatalf("previous reader should remain active after failed Reload: %+v err=%v", meta, err)
	}

	if err := svc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := svc.Close(); !errors.Is(err, mmdb.ErrClosed) {
		t.Fatalf("second Close: expected ErrClosed, got %v", err)
	}
	if _, _, err := svc.Get("192.0.2.10"); !errors.Is(err, mmdb.ErrClosed) {
		t.Fatalf("Get after Close: expected ErrClosed, got %v", err)
	}
	if err := svc.Reload(); !errors.Is(err, mmdb.ErrClosed) {
		t.Fatalf("Reload after Close: expected ErrClosed, got %v", err)
	}

	// Nil package Register fails cleanly.
	var nilPkg *laravelmmdb.Package
	if err := nilPkg.Register(nil); !errors.Is(err, mmdb.ErrInvalidOption) {
		t.Fatalf("nil Package.Register: expected ErrInvalidOption, got %v", err)
	}

	// Invalid config fails app boot cleanly.
	if _, err := laravel.New(laravel.Options{
		Config: laraveltest.Config(),
		Packages: []laravel.Package{
			laravelmmdb.New(func(cfg *laravelmmdb.Config) {
				cfg.MaxDepth = -1
			}),
		},
	}); !errors.Is(err, mmdb.ErrInvalidOption) {
		t.Fatalf("negative MaxDepth: expected ErrInvalidOption, got %v", err)
	}
}

func TestLazyOpenRetriesAndReusesReader(t *testing.T) {
	cfg := laravelmmdb.DefaultConfig()
	cfg.DatabasePath = filepath.Join(t.TempDir(), "local.mmdb")
	cfg.LazyLoad = true
	svc, err := laravelmmdb.NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Reader(); err == nil {
		t.Fatal("opened missing file")
	}
	data, err := os.ReadFile(sampleDBPath(t, "synth_ipv4_24.mmdb"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg.DatabasePath, data, 0600); err != nil {
		t.Fatal(err)
	}
	first, err := svc.Reader()
	if err != nil {
		t.Fatal(err)
	}
	if next, err := svc.Reader(); err != nil || next != first {
		t.Fatal("expected same reader", err)
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Reader(); !errors.Is(err, mmdb.ErrClosed) {
		t.Fatal(err)
	}
}
