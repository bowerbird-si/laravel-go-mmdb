package laravelmmdb

import (
	"errors"
	"net/netip"
	"sync"
	"sync/atomic"

	"github.com/bowerbird-si/laravel-go-mmdb"
)

// ErrNoDatabase indicates that a default lookup or reload was requested on a
// [Service] configured without a [Config.DatabasePath].
var ErrNoDatabase = errors.New("laravelmmdb: no database path configured")

// Service manages a configured [*mmdb.Reader] and opens additional databases
// under shared security limits for Laravel for Go applications and companion
// packages such as laravel-go-location.
//
// Service is safe for concurrent use from multiple goroutines.
type Service struct {
	config Config

	mu     sync.Mutex
	closed bool
	reader atomic.Pointer[mmdb.Reader]
}

// NewService validates cfg and, when cfg.DatabasePath is non-empty, opens the
// configured MaxMind DB file immediately unless LazyLoad is enabled.
func NewService(cfg Config) (*Service, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	svc := &Service{config: cfg}
	if cfg.DatabasePath != "" && !cfg.LazyLoad {
		r, err := mmdb.Open(cfg.DatabasePath, cfg.Options()...)
		if err != nil {
			return nil, err
		}
		svc.reader.Store(r)
	}
	return svc, nil
}

// Config returns a copy of the service's [Config].
func (s *Service) Config() Config {
	return s.config
}

// Reader returns the service's active [*mmdb.Reader], or [ErrNoDatabase] when
// no default database path was configured, or [mmdb.ErrClosed] after [Service.Close].
func (s *Service) Reader() (*mmdb.Reader, error) {
	if s == nil {
		return nil, mmdb.ErrClosed
	}
	r := s.reader.Load()
	if r != nil {
		return r, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, mmdb.ErrClosed
	}
	if r := s.reader.Load(); r != nil {
		return r, nil
	}
	if s.config.DatabasePath == "" {
		return nil, ErrNoDatabase
	}
	r, err := mmdb.Open(s.config.DatabasePath, s.config.Options()...)
	if err != nil {
		return nil, err
	}
	s.reader.Store(r)
	return r, nil
}

// Get looks up ipAddress in the service's configured database
// (PHP: MaxMind\Db\Reader::get).
func (s *Service) Get(ipAddress string) (mmdb.Value, bool, error) {
	r, err := s.Reader()
	if err != nil {
		return mmdb.Value{}, false, err
	}
	return r.Get(ipAddress)
}

// GetAddr looks up addr in the service's configured database
// (PHP: MaxMind\Db\Reader::get).
func (s *Service) GetAddr(addr netip.Addr) (mmdb.Value, bool, error) {
	r, err := s.Reader()
	if err != nil {
		return mmdb.Value{}, false, err
	}
	return r.GetAddr(addr)
}

// GetWithPrefixLen looks up ipAddress in the service's configured database and
// returns the matched network prefix length
// (PHP: MaxMind\Db\Reader::getWithPrefixLen).
func (s *Service) GetWithPrefixLen(ipAddress string) (mmdb.Value, bool, int, error) {
	r, err := s.Reader()
	if err != nil {
		return mmdb.Value{}, false, 0, err
	}
	return r.GetWithPrefixLen(ipAddress)
}

// GetAddrWithPrefixLen looks up addr in the service's configured database and
// returns the matched network prefix length
// (PHP: MaxMind\Db\Reader::getWithPrefixLen).
func (s *Service) GetAddrWithPrefixLen(addr netip.Addr) (mmdb.Value, bool, int, error) {
	r, err := s.Reader()
	if err != nil {
		return mmdb.Value{}, false, 0, err
	}
	return r.GetAddrWithPrefixLen(addr)
}

// Lookup looks up ipAddress in the service's configured database and decodes
// any matching record into dst.
func (s *Service) Lookup(ipAddress string, dst any) (bool, error) {
	r, err := s.Reader()
	if err != nil {
		return false, err
	}
	return r.Lookup(ipAddress, dst)
}

// LookupAddr looks up addr in the service's configured database and decodes
// any matching record into dst.
func (s *Service) LookupAddr(addr netip.Addr, dst any) (bool, error) {
	r, err := s.Reader()
	if err != nil {
		return false, err
	}
	return r.LookupAddr(addr, dst)
}

// Metadata returns the metadata of the service's configured database
// (PHP: MaxMind\Db\Reader::metadata).
func (s *Service) Metadata() (mmdb.Metadata, error) {
	r, err := s.Reader()
	if err != nil {
		return mmdb.Metadata{}, err
	}
	return r.Metadata()
}

// OpenPath opens an arbitrary MaxMind DB file path using the service's
// configured security limits plus any per-call option overrides. Callers are
// responsible for validating untrusted paths and closing the returned reader.
func (s *Service) OpenPath(path string, opts ...mmdb.Option) (*mmdb.Reader, error) {
	if s == nil {
		return nil, mmdb.ErrClosed
	}
	return mmdb.Open(path, s.config.mergedOptions(opts)...)
}

// OpenBytes opens an in-memory MaxMind DB buffer using the service's configured
// security limits plus any per-call option overrides.
func (s *Service) OpenBytes(data []byte, opts ...mmdb.Option) (*mmdb.Reader, error) {
	if s == nil {
		return nil, mmdb.ErrClosed
	}
	return mmdb.OpenBytes(data, s.config.mergedOptions(opts)...)
}

// Reload re-opens [Config.DatabasePath] from disk and atomically replaces the
// active reader so concurrent lookups continue without downtime. If the new
// file fails to open, the previously loaded reader remains active.
func (s *Service) Reload() error {
	if s == nil {
		return mmdb.ErrClosed
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return mmdb.ErrClosed
	}
	if s.config.DatabasePath == "" {
		return ErrNoDatabase
	}
	fresh, err := mmdb.Open(s.config.DatabasePath, s.config.Options()...)
	if err != nil {
		return err
	}
	prev := s.reader.Swap(fresh)
	if prev != nil {
		_ = prev.Close()
	}
	return nil
}

// Close closes the service's active reader if one is loaded and marks the
// service closed. Subsequent calls to [Service.Close] return [mmdb.ErrClosed].
func (s *Service) Close() error {
	if s == nil {
		return mmdb.ErrClosed
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return mmdb.ErrClosed
	}
	s.closed = true
	prev := s.reader.Swap(nil)
	if prev != nil {
		return prev.Close()
	}
	return nil
}
