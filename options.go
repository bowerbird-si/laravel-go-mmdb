package mmdb

import "fmt"

// Default security limits applied by [Open] and [OpenBytes].
const (
	// DefaultMaxFileSize is the default maximum database size (512 MiB).
	DefaultMaxFileSize int64 = 512 * 1024 * 1024

	// DefaultMaxDepth is the default maximum nesting depth across maps,
	// arrays, and pointer hops (MaxMind DB Spec v2.0).
	DefaultMaxDepth = 512

	// DefaultMaxValues is the default maximum number of decoded values per
	// lookup or metadata decode under the flat accounting rule (MaxMind DB Spec v2.0).
	DefaultMaxValues = 65536

	// DefaultMaxPayloadBytes is the default maximum cumulative materialized
	// UTF-8 string and raw bytes payload per lookup or metadata decode (2 MiB).
	DefaultMaxPayloadBytes = 2 * 1024 * 1024
)

// Config holds the resource bounds enforced when opening and reading a MaxMind
// DB file. Construct one with [DefaultConfig] and adjust fields as needed.
type Config struct {
	// MaxFileSize bounds the maximum byte length accepted by [Open] and
	// [OpenBytes]. Must be positive. Defaults to [DefaultMaxFileSize].
	MaxFileSize int64

	// MaxDepth bounds container and pointer nesting depth during metadata and
	// data-section decoding. Must be non-negative. Defaults to [DefaultMaxDepth].
	//
	// The decoder recurses once per nested map, array or pointer, so MaxDepth is
	// also its recursion limit. A goroutine stack grows as needed and cannot
	// overflow at the default; a MaxDepth in the millions together with a large
	// MaxValues lets one record exhaust the stack.
	MaxDepth int

	// MaxValues bounds the maximum number of decoded values per lookup or
	// metadata decode under the flat accounting rule. Must be positive.
	// Defaults to [DefaultMaxValues].
	MaxValues int

	// MaxPayloadBytes bounds the cumulative byte length of all UTF-8 strings
	// and raw bytes values materialized in a single lookup or metadata decode.
	// Must be non-negative. Defaults to [DefaultMaxPayloadBytes].
	MaxPayloadBytes int
}

// DefaultConfig returns a [Config] populated with the default security limits.
func DefaultConfig() Config {
	return Config{
		MaxFileSize:     DefaultMaxFileSize,
		MaxDepth:        DefaultMaxDepth,
		MaxValues:       DefaultMaxValues,
		MaxPayloadBytes: DefaultMaxPayloadBytes,
	}
}

// Validate checks that every configured limit is within valid bounds.
func (c Config) Validate() error {
	if c.MaxFileSize <= 0 {
		return fmt.Errorf("%w: max file size must be positive, got %d", ErrInvalidOption, c.MaxFileSize)
	}
	if c.MaxDepth < 0 {
		return fmt.Errorf("%w: max depth must be non-negative, got %d", ErrInvalidOption, c.MaxDepth)
	}
	if c.MaxValues <= 0 {
		return fmt.Errorf("%w: max values must be positive, got %d", ErrInvalidOption, c.MaxValues)
	}
	if c.MaxPayloadBytes < 0 {
		return fmt.Errorf("%w: max payload bytes must be non-negative, got %d", ErrInvalidOption, c.MaxPayloadBytes)
	}
	return nil
}

// Option configures a [Reader] opened with [Open] or [OpenBytes].
type Option func(*Config)

// WithConfig replaces the reader's [Config]. Subsequent options override
// individual fields.
func WithConfig(cfg Config) Option {
	return func(c *Config) {
		*c = cfg
	}
}

// WithMaxFileSize sets the maximum accepted database size in bytes.
func WithMaxFileSize(bytes int64) Option {
	return func(c *Config) {
		c.MaxFileSize = bytes
	}
}

// WithMaxDepth sets the maximum nesting depth across maps, arrays, and pointer hops.
func WithMaxDepth(depth int) Option {
	return func(c *Config) {
		c.MaxDepth = depth
	}
}

// WithMaxValues sets the maximum number of decoded values per lookup or metadata decode.
func WithMaxValues(count int) Option {
	return func(c *Config) {
		c.MaxValues = count
	}
}

// WithMaxPayloadBytes sets the maximum cumulative UTF-8 string and bytes payload
// size per lookup or metadata decode.
func WithMaxPayloadBytes(bytes int) Option {
	return func(c *Config) {
		c.MaxPayloadBytes = bytes
	}
}

func applyOptions(opts []Option) (Config, error) {
	cfg := DefaultConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
