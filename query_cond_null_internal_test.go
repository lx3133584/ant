package ant

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsNull(t *testing.T) {
	var (
		nilBytes []byte
		addr     netip.Addr
		prefix   netip.Prefix
	)

	validAddr := netip.MustParseAddr("10.0.0.1")
	validPrefix := netip.MustParsePrefix("10.0.0.0/24")

	cases := []struct {
		name string
		v    any
		want bool
	}{
		{"nil interface", nil, true},
		{"nil pointer", (*int)(nil), true},
		{"nil byte slice", nilBytes, true},
		{"named nil byte slice", namedBytes(nil), true},
		{"empty non-nil byte slice is a value", []byte{}, false},
		{"non-nil byte slice", []byte("abc"), false},
		{"zero netip.Addr", addr, true},
		{"valid netip.Addr", validAddr, false},
		{"zero netip.Prefix", prefix, true},
		{"valid netip.Prefix", validPrefix, false},
		{"string is a value", "x", false},
		{"int is a value", 0, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, isNull(tc.v))
		})
	}
}

type namedBytes []byte
