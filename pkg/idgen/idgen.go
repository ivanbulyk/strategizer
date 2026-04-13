// Package idgen produces sortable, URL-safe unique identifiers without
// pulling in an external ULID/UUID library. The format is:
//
//	<48-bit ms timestamp big-endian><80-bit crypto/rand>
//
// encoded with Crockford's base32 (no padding). The result is 26 chars,
// lexicographically sortable by creation time, and safe for use as an HTTP
// header, JSON field, or filesystem name.
package idgen

import (
	"crypto/rand"
	"encoding/binary"
	"sync"
	"time"
)

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

var entropyMu sync.Mutex

// New returns a new identifier. It is safe for concurrent use.
func New() string {
	var raw [16]byte
	ms := uint64(time.Now().UnixMilli())
	// 48-bit timestamp, big-endian, in raw[0:6]
	binary.BigEndian.PutUint64(raw[0:8], ms<<16)
	entropyMu.Lock()
	_, _ = rand.Read(raw[6:])
	entropyMu.Unlock()
	return encode(raw[:])
}

// encode performs base32-Crockford encoding without padding. The 16-byte
// input always produces a 26-char output (128 bits / 5 bits per char,
// rounded up).
func encode(b []byte) string {
	var out [26]byte
	// Treat the input as a 128-bit integer; we want 26 base32 digits.
	// We pull 5 bits at a time, MSB first.
	var bitBuf uint64
	bits := 0
	bi := 0
	for oi := 0; oi < 26; oi++ {
		for bits < 5 && bi < len(b) {
			bitBuf = (bitBuf << 8) | uint64(b[bi])
			bits += 8
			bi++
		}
		shift := bits - 5
		if shift < 0 {
			bitBuf <<= uint(-shift)
			shift = 0
			bits = 5
		}
		idx := byte((bitBuf >> uint(shift)) & 0x1f)
		out[oi] = crockford[idx]
		bitBuf &= (1 << uint(shift)) - 1
		bits -= 5
	}
	return string(out[:])
}