package querying

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/internal/testdb"
)

// nullZeroAddr uses the address column itself as the optimistic token, as the
// #634 probe does: the rows with a zero address store NULL, and every path that
// compares the value (Eq/Ne/In, the keyset cursor and the save token) must see
// that NULL rather than bind the zero value as an ordinary address.
type nullZeroAddr struct {
	ID   int64
	Name string
	IP   netip.Addr `ant:"token"`
}

func (nullZeroAddr) Configure(b *ant.ModelBuilder[nullZeroAddr]) {
	b.Table("null_zero_addr")
}

type nullZeroAddrDB struct {
	ant.Context
	Devices ant.Table[nullZeroAddr]
}

var nullZeroAddrs = ant.Fields[nullZeroAddr]()

func TestConformanceZeroNetipMatchesNull(t *testing.T) {
	testdb.ForEach(t, func(t *testing.T, target testdb.Target) {
		ctx := t.Context()
		db, err := ant.Open[nullZeroAddrDB](ctx, target.Dialect, target.DSN)
		require.NoError(t, err)
		t.Cleanup(func() { _ = db.Close() })
		require.NoError(t, db.EnsureCreated(ctx))

		var none netip.Addr

		valid := netip.MustParseAddr("10.0.0.1")

		require.NoError(t, db.Devices.Insert(ctx,
			&nullZeroAddr{Name: "a"},
			&nullZeroAddr{Name: "b", IP: valid},
			&nullZeroAddr{Name: "c"},
		))

		n, err := db.Devices.Where(ant.Eq(&nullZeroAddrs.IP, none)).Count(ctx)
		require.NoError(t, err)
		assert.EqualValues(t, 2, n, "Eq zero Addr matches the two NULL rows")

		n, err = db.Devices.Where(ant.Ne(&nullZeroAddrs.IP, none)).Count(ctx)
		require.NoError(t, err)
		assert.EqualValues(t, 1, n, "Ne zero Addr matches only the valued row")

		n, err = db.Devices.Where(ant.In(&nullZeroAddrs.IP, none)).Count(ctx)
		require.NoError(t, err)
		assert.EqualValues(t, 2, n, "In zero Addr matches NULL rows")

		n, err = db.Devices.Where(ant.In(&nullZeroAddrs.IP, none, valid)).Count(ctx)
		require.NoError(t, err)
		assert.EqualValues(t, 3, n)

		// Keyset paging with NullsLast: the valued row first, then the two NULL
		// rows in ID order. A zero cursor value must take the IS NULL branch.
		var names []string

		cursor := ""

		for range 6 {
			page, err := db.Devices.Order(
				ant.Col(&nullZeroAddrs.IP).Asc().NullsLast(),
				ant.Col(&nullZeroAddrs.ID).Asc(),
			).After(ctx, cursor, 1)
			require.NoError(t, err)

			for _, d := range page.Items {
				names = append(names, d.Name)
			}

			if cursor = page.Next; cursor == "" {
				break
			}
		}

		assert.Equal(t, []string{"b", "a", "c"}, names)

		// Saving the NULL-token row must succeed: the token predicate is IS NULL.
		session := ant.Session(db)
		row, err := session.Devices.Find(ctx, int64(1))
		require.NoError(t, err)

		row.Name = "renamed"

		assert.NoError(t, session.SaveChanges(ctx))
	})
}

// nullZeroBytes covers a bare nil []byte (and a type based on it), which is
// stored as NULL while an empty non-nil slice is a real (empty) value.
type nullZeroBytes struct {
	ID    int64
	Label string
	Data  []byte
}

func (nullZeroBytes) Configure(b *ant.ModelBuilder[nullZeroBytes]) {
	b.Table("null_zero_bytes")
}

type nullZeroBytesDB struct {
	ant.Context
	Rows ant.Table[nullZeroBytes]
}

var nullZeroBytesFields = ant.Fields[nullZeroBytes]()

func TestConformanceNilByteSliceMatchesNull(t *testing.T) {
	testdb.ForEach(t, func(t *testing.T, target testdb.Target) {
		ctx := t.Context()
		db, err := ant.Open[nullZeroBytesDB](ctx, target.Dialect, target.DSN)
		require.NoError(t, err)
		t.Cleanup(func() { _ = db.Close() })
		require.NoError(t, db.EnsureCreated(ctx))

		require.NoError(t, db.Rows.Insert(ctx,
			&nullZeroBytes{Label: "nil"},
			&nullZeroBytes{Label: "bytes", Data: []byte("abc")},
		))

		var none []byte

		n, err := db.Rows.Where(ant.Col(&nullZeroBytesFields.Data).Eq(none)).Count(ctx)
		require.NoError(t, err)
		assert.EqualValues(t, 1, n, "Eq nil []byte matches the NULL row")

		n, err = db.Rows.Where(ant.Col(&nullZeroBytesFields.Data).Ne(none)).Count(ctx)
		require.NoError(t, err)
		assert.EqualValues(t, 1, n, "Ne nil []byte matches the valued row")
	})
}
