// Package ids makes unique keys in Go, for use with ant.GenerateKey:
//
//	func (Order) Configure(b *ant.ModelBuilder[Order]) {
//		ant.GenerateKey(b, &Orders.ID, ids.UUID)
//	}
//
// UUID, UUIDv7 and ULID sort by creation time, even within one millisecond,
// unlike a random UUID, so new rows land at the end of an index instead of
// scattering across it.
//
// UUID fills a string key, which is a text column. For a native uuid column, give
// the key a 16-byte type such as github.com/google/uuid's, and fill it with
// UUIDv7:
//
//	ant.GenerateKey(b, &Orders.ID, ids.UUIDv7[uuid.UUID])
package ids

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

// UUID returns a version 7 UUID in its usual text form. It has UUIDv7's layout
// and strictly increasing order, for a string key.
func UUID() string {
	b := UUIDv7[[16]byte]()

	var out [36]byte
	hex.Encode(out[0:8], b[0:4])
	out[8] = '-'
	hex.Encode(out[9:13], b[4:6])
	out[13] = '-'
	hex.Encode(out[14:18], b[6:8])
	out[18] = '-'
	hex.Encode(out[19:23], b[8:10])
	out[23] = '-'
	hex.Encode(out[24:36], b[10:16])

	return string(out[:])
}

// UUIDv7 returns a version 7 UUID as any 16-byte type: a millisecond timestamp,
// a 12-bit sub-millisecond sequence, and random bits. Values made by one process
// strictly increase. With a UUID type such as github.com/google/uuid's, the key
// is a native uuid column, where UUID's string is a text one:
//
//	ant.GenerateKey(b, &Orders.ID, ids.UUIDv7[uuid.UUID])
func UUIDv7[T ~[16]byte]() T {
	var b [16]byte
	rand.Read(b[6:])

	ms, sequence := nextTime()
	fillTime(b[:6], ms)
	b[6] = 0x70 | byte(sequence>>8)&0x0f
	b[7] = byte(sequence)
	b[8] = b[8]&0x3f | 0x80

	return T(b)
}

var (
	timeMu   sync.Mutex
	lastTime int64
)

// nextTime returns a millisecond and a 12-bit fraction of it, in units of 256
// nanoseconds. The pair strictly increases, even when the clock does not.
func nextTime() (millisecond, sequence int64) {
	timeMu.Lock()
	defer timeMu.Unlock()

	nano := time.Now().UnixNano()
	millisecond = nano / int64(time.Millisecond)
	sequence = (nano - millisecond*int64(time.Millisecond)) >> 8
	now := millisecond<<12 | sequence

	if now <= lastTime {
		now = lastTime + 1
		millisecond = now >> 12
		sequence = now & 0xfff
	}

	lastTime = now

	return millisecond, sequence
}

func fillTime(b []byte, ms int64) {
	for i := len(b) - 1; i >= 0; i-- {
		b[i] = byte(ms)
		ms >>= 8
	}
}

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// ULID returns a 26-character ULID: a millisecond timestamp, a 12-bit
// sub-millisecond sequence, and random bits in Crockford base 32. Values made by
// one process strictly increase, including as text.
func ULID() string {
	var b [16]byte
	rand.Read(b[6:])

	ms, sequence := nextTime()
	fillTime(b[:6], ms)
	b[6] = byte(sequence >> 4)
	b[7] = b[7]&0x0f | byte(sequence<<4)

	var out [26]byte
	// 128 bits in 26 characters of 5 bits each, with 2 spare bits at the top.
	var acc uint32

	bits := 2
	i := 0

	for _, c := range b {
		acc = acc<<8 | uint32(c)

		bits += 8
		for bits >= 5 {
			bits -= 5
			out[i] = crockford[(acc>>bits)&31]
			i++
		}
	}

	return string(out[:])
}

// Snowflake makes 63-bit integer keys that sort by time: 41 bits of milliseconds
// since an epoch, 10 bits of node, and 12 bits of sequence. Run one per node. It is
// safe for concurrent use, and makes up to 4096 keys per millisecond per node.
type Snowflake struct {
	mu       sync.Mutex
	node     int64
	epoch    int64
	last     int64
	sequence int64
}

// NewSnowflake returns a generator for a node from 0 to 1023. Times count from
// 2024, which leaves about 69 years.
func NewSnowflake(node int64) (*Snowflake, error) {
	if node < 0 || node > 1023 {
		return nil, errors.New("ant: snowflake node must be from 0 to 1023")
	}

	return &Snowflake{
		node:  node,
		epoch: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli(),
	}, nil
}

// Next returns the next key. If the clock went backwards, it waits to catch up.
func (s *Snowflake) Next() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	for now < s.last {
		time.Sleep(time.Duration(s.last-now) * time.Millisecond)
		now = time.Now().UnixMilli()
	}

	if now == s.last {
		s.sequence = (s.sequence + 1) & 4095

		if s.sequence == 0 {
			for now <= s.last {
				now = time.Now().UnixMilli()
			}
		}
	} else {
		s.sequence = 0
	}

	s.last = now

	return (now-s.epoch)<<22 | s.node<<12 | s.sequence
}
