package mmdb

import (
	"errors"
	"fmt"
)

// Sentinel errors returned by the mmdb package. Callers should inspect errors
// with [errors.Is] and [errors.As].
var (
	// ErrInvalidDatabase indicates a malformed, truncated, or structurally
	// invalid MaxMind DB file (PHP: MaxMind\Db\Reader\InvalidDatabaseException).
	ErrInvalidDatabase = errors.New("mmdb: invalid database")

	// ErrLimitExceeded indicates that a database or lookup exceeded a
	// configured security bound such as MaxFileSize, MaxDepth, MaxValues, or
	// MaxPayloadBytes. Decoder limit errors also match [ErrInvalidDatabase]
	// via [errors.Is].
	ErrLimitExceeded = errors.New("mmdb: resource limit exceeded")

	// ErrInvalidIP indicates that an IP address argument is malformed, empty,
	// contains a CIDR prefix, port, brackets, whitespace, or an IPv6 zone
	// identifier (PHP: \InvalidArgumentException).
	ErrInvalidIP = errors.New("mmdb: invalid IP address")

	// ErrIPv6InIPv4Database indicates an attempt to look up an IPv6 address
	// (including IPv4-mapped IPv6 addresses such as ::ffff:192.0.2.1) in an
	// IPv4-only database (PHP: \InvalidArgumentException).
	ErrIPv6InIPv4Database = errors.New("mmdb: IPv6 address lookup in IPv4-only database")

	// ErrClosed indicates an attempt to read from or close a [Reader] that has
	// already been closed (PHP: \BadMethodCallException).
	ErrClosed = errors.New("mmdb: reader is closed")

	// ErrInvalidOption indicates an invalid [Option] or [Config] value.
	ErrInvalidOption = errors.New("mmdb: invalid option")

	// ErrIO wraps filesystem I/O failures returned by [Open] while preserving
	// underlying OS errors such as [os.ErrNotExist] and [os.ErrPermission]
	// (PHP: \InvalidArgumentException for unreadable or missing files).
	ErrIO = errors.New("mmdb: I/O error")
)

// LimitKind identifies which security bound triggered a [LimitError].
type LimitKind string

const (
	// LimitFileSize is the maximum database file or buffer size in bytes.
	LimitFileSize LimitKind = "max_file_size"
	// LimitDepth is the maximum nesting depth across maps, arrays, and pointers.
	LimitDepth LimitKind = "max_depth"
	// LimitValues is the maximum number of decoded values per operation.
	LimitValues LimitKind = "max_values"
	// LimitPayloadBytes is the maximum cumulative UTF-8 string and bytes
	// payload size per operation.
	LimitPayloadBytes LimitKind = "max_payload_bytes"
)

// LimitError describes a security limit violation. It always matches
// [ErrLimitExceeded] via [errors.Is], and for decoder limits (depth, values,
// payload bytes) it also matches [ErrInvalidDatabase].
type LimitError struct {
	Kind       LimitKind
	Limit      int64
	isDatabase bool
	detail     string
}

// Error returns a concise description of the limit violation.
func (e *LimitError) Error() string {
	if e.detail != "" {
		return fmt.Sprintf("mmdb: %s limit (%d) exceeded: %s", e.Kind, e.Limit, e.detail)
	}
	return fmt.Sprintf("mmdb: %s limit (%d) exceeded", e.Kind, e.Limit)
}

// Unwrap returns the matching sentinel errors for [errors.Is].
func (e *LimitError) Unwrap() []error {
	if e.isDatabase {
		return []error{ErrLimitExceeded, ErrInvalidDatabase}
	}
	return []error{ErrLimitExceeded}
}

func fileSizeLimitError(limit int64, detail string) error {
	return &LimitError{
		Kind:       LimitFileSize,
		Limit:      limit,
		isDatabase: false,
		detail:     detail,
	}
}

func decoderLimitError(kind LimitKind, limit int, detail string) error {
	return &LimitError{
		Kind:       kind,
		Limit:      int64(limit),
		isDatabase: true,
		detail:     detail,
	}
}

type ioError struct {
	op   string
	path string
	err  error
}

func (e *ioError) Error() string {
	if e.path != "" {
		return fmt.Sprintf("mmdb: %s %q: %v", e.op, e.path, e.err)
	}
	return fmt.Sprintf("mmdb: %s: %v", e.op, e.err)
}

func (e *ioError) Unwrap() []error {
	return []error{ErrIO, e.err}
}

func invalidDB(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidDatabase}, args...)...)
}
