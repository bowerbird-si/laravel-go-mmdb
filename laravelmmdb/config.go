package laravelmmdb

import (
	"strconv"

	"go.laravel.com/config"

	"github.com/bowerbird-si/laravel-go-mmdb"
)

// Config holds Laravel for Go configuration for MaxMind DB reading.
// Start from [DefaultConfig] and adjust the fields your application needs.
// Use named fields in literals so new fields remain compatible.
type Config struct {
	// DatabasePath is the optional path to a local .mmdb database file
	// (MMDB_DATABASE_PATH). When empty, the application boots without opening
	// a default database; callers may still use [Service.OpenPath] and
	// [Service.OpenBytes] with the configured security limits.
	DatabasePath string

	// LazyLoad delays opening DatabasePath until first use (MMDB_LAZY_LOAD).
	LazyLoad bool

	// MaxFileSize is the maximum database file or buffer size in bytes
	// (MMDB_MAX_FILE_SIZE). Defaults to [mmdb.DefaultMaxFileSize] (512 MiB).
	MaxFileSize int64

	// MaxDepth is the maximum decoder nesting depth across maps, arrays, and
	// pointer hops (MMDB_MAX_DEPTH). Defaults to [mmdb.DefaultMaxDepth] (512).
	MaxDepth int

	// MaxValues is the maximum number of decoded values per lookup or metadata
	// decode (MMDB_MAX_VALUES). Defaults to [mmdb.DefaultMaxValues] (65,536).
	MaxValues int

	// MaxPayloadBytes is the maximum cumulative materialized UTF-8 string and
	// bytes payload per lookup or metadata decode (MMDB_MAX_PAYLOAD_BYTES).
	// Defaults to [mmdb.DefaultMaxPayloadBytes] (2 MiB).
	MaxPayloadBytes int
}

// DefaultConfig returns a [Config] populated with safe defaults matching
// [mmdb.DefaultConfig] and no default database path.
func DefaultConfig() Config {
	base := mmdb.DefaultConfig()
	return Config{
		MaxFileSize:     base.MaxFileSize,
		MaxDepth:        base.MaxDepth,
		MaxValues:       base.MaxValues,
		MaxPayloadBytes: base.MaxPayloadBytes,
	}
}

// Validate checks that every configured security limit is valid.
func (c Config) Validate() error {
	return c.mmdbConfig().Validate()
}

// Options returns [mmdb.Option] values representing c's configured limits.
func (c Config) Options() []mmdb.Option {
	return []mmdb.Option{mmdb.WithConfig(c.mmdbConfig())}
}

func (c Config) mmdbConfig() mmdb.Config {
	return mmdb.Config{
		MaxFileSize:     c.MaxFileSize,
		MaxDepth:        c.MaxDepth,
		MaxValues:       c.MaxValues,
		MaxPayloadBytes: c.MaxPayloadBytes,
	}
}

func (c Config) mergedOptions(extra []mmdb.Option) []mmdb.Option {
	all := make([]mmdb.Option, 0, 1+len(extra))
	all = append(all, mmdb.WithConfig(c.mmdbConfig()))
	all = append(all, extra...)
	return all
}

func (c *Config) readFrom(env *config.Env) {
	if env == nil {
		return
	}
	c.LazyLoad = env.Bool("MMDB_LAZY_LOAD", c.LazyLoad)
	c.DatabasePath = env.String("MMDB_DATABASE_PATH", c.DatabasePath)
	c.MaxFileSize = parseEnvInt64(env, "MMDB_MAX_FILE_SIZE", c.MaxFileSize)
	c.MaxDepth = env.Int("MMDB_MAX_DEPTH", c.MaxDepth)
	c.MaxValues = env.Int("MMDB_MAX_VALUES", c.MaxValues)
	c.MaxPayloadBytes = env.Int("MMDB_MAX_PAYLOAD_BYTES", c.MaxPayloadBytes)
}

func parseEnvInt64(env *config.Env, name string, fallback int64) int64 {
	return env.Value(name, fallback, func(raw string) (int64, error) {
		return strconv.ParseInt(raw, 10, 64)
	})
}
