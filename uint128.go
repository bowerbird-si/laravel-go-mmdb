package mmdb

import (
	"encoding/binary"
	"math/big"
	"strconv"
)

// Uint128 represents an unsigned 128-bit integer decoded from a MaxMind DB
// uint128 data field (MMDB extended type 10; PHP represents values above
// PHP_INT_MAX as decimal strings via gmp/bcmath).
//
// Uint128 values are comparable with == and safe for use as map keys.
type Uint128 struct {
	hi uint64
	lo uint64
}

// Uint128FromParts constructs a [Uint128] from its high and low 64-bit halves.
func Uint128FromParts(hi, lo uint64) Uint128 {
	return Uint128{hi: hi, lo: lo}
}

// Uint128FromBytes decodes a big-endian unsigned integer of 0 to 16 bytes into
// a [Uint128], left-padding shorter inputs with zero bytes. Inputs longer than
// 16 bytes return [ErrInvalidDatabase].
func Uint128FromBytes(b []byte) (Uint128, error) {
	if len(b) > 16 {
		return Uint128{}, invalidDB("uint128 length %d exceeds 16 bytes", len(b))
	}
	var buf [16]byte
	copy(buf[16-len(b):], b)
	return Uint128{
		hi: binary.BigEndian.Uint64(buf[0:8]),
		lo: binary.BigEndian.Uint64(buf[8:16]),
	}, nil
}

// High returns the upper 64 bits of u.
func (u Uint128) High() uint64 { return u.hi }

// Low returns the lower 64 bits of u.
func (u Uint128) Low() uint64 { return u.lo }

// Bytes returns the 16-byte big-endian representation of u.
func (u Uint128) Bytes() [16]byte {
	var buf [16]byte
	binary.BigEndian.PutUint64(buf[0:8], u.hi)
	binary.BigEndian.PutUint64(buf[8:16], u.lo)
	return buf
}

// IsZero reports whether u equals zero.
func (u Uint128) IsZero() bool {
	return u.hi == 0 && u.lo == 0
}

// Cmp compares u and other, returning -1 if u < other, 0 if u == other, and +1
// if u > other.
func (u Uint128) Cmp(other Uint128) int {
	if u.hi < other.hi {
		return -1
	}
	if u.hi > other.hi {
		return 1
	}
	if u.lo < other.lo {
		return -1
	}
	if u.lo > other.lo {
		return 1
	}
	return 0
}

// BigInt returns u as a freshly allocated non-negative [*big.Int].
func (u Uint128) BigInt() *big.Int {
	b := u.Bytes()
	return new(big.Int).SetBytes(b[:])
}

// String returns the base-10 decimal representation of u.
func (u Uint128) String() string {
	if u.hi == 0 {
		return strconv.FormatUint(u.lo, 10)
	}
	return u.BigInt().String()
}

// Hex returns the lowercase base-16 representation of u without a "0x" prefix.
func (u Uint128) Hex() string {
	if u.hi == 0 {
		return strconv.FormatUint(u.lo, 16)
	}
	return u.BigInt().Text(16)
}

// MarshalText encodes u as its base-10 decimal representation.
func (u Uint128) MarshalText() ([]byte, error) {
	return []byte(u.String()), nil
}
