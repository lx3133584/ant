package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/skudra-go/ant"
)

// A new NOT NULL column that is also unique on a table with rows must not be
// added with the zero value as a blanket DEFAULT: every existing row gets the
// same zero (the empty string for a text column), so the unique constraint
// fails with 23505 on the duplicate the DEFAULT itself wrote (#304). Like a
// required foreign-key column (#186, decision 131), the column is added NULL,
// the file leaves the rows to be filled with distinct values in between, and
// only then SET NOT NULL and adds the unique constraint.
type UniqueNickV1 struct {
	ID   int64
	Name string
}

func (UniqueNickV1) Configure(b *ant.ModelBuilder[UniqueNickV1]) { b.Table("unique_nicks") }

type UniqueNickV1DB struct {
	ant.Context
	UniqueNicks ant.Table[UniqueNickV1]
}

type UniqueNickV2 struct {
	ID   int64
	Name string
	Nick string `ant:"unique"`
}

func (UniqueNickV2) Configure(b *ant.ModelBuilder[UniqueNickV2]) { b.Table("unique_nicks") }

type UniqueNickV2DB struct {
	ant.Context
	UniqueNicks ant.Table[UniqueNickV2]
}

func TestNewUniqueNotNullColumnOnRows(t *testing.T) {
	each(t, func(t *testing.T, p *project) {
		must[UniqueNickV1DB](p, "diff", "start")
		must[UniqueNickV1DB](p, "up")
		p.sql("INSERT INTO unique_nicks (name) VALUES ('alice'), ('bob')")

		must[UniqueNickV2DB](p, "diff", "add_nick")

		file := "versions/0002_add_nick.up.sql"
		text := p.read(file)

		// The column is added nullable with no blanket zero DEFAULT, so the
		// generator does not itself write duplicate '' values into existing rows.
		require.Contains(t, text, `ALTER TABLE "unique_nicks" ADD COLUMN "nick" text;`)
		require.NotContains(t, text, `ADD COLUMN "nick" text NOT NULL DEFAULT`)
		require.NotContains(t, text, "DEFAULT ''")

		// The NOT NULL step and the unique constraint come after the fill point.
		addCol := strings.Index(text, `ADD COLUMN "nick"`)

		setNotNull := strings.Index(
			text,
			`ALTER TABLE "unique_nicks" ALTER COLUMN "nick" SET NOT NULL`,
		)

		addUnique := strings.Index(text, `UNIQUE ("nick")`)

		require.GreaterOrEqual(t, addCol, 0)
		require.GreaterOrEqual(t, setNotNull, 0)
		require.GreaterOrEqual(t, addUnique, 0)
		require.Less(t, addCol, setNotNull, "ADD COLUMN must precede SET NOT NULL")
		require.Less(t, setNotNull, addUnique, "SET NOT NULL must precede the UNIQUE constraint")

		// The warning must tell the caller to fill distinct values before SET NOT NULL.
		require.Contains(t, text, "UPDATE")
		require.Contains(t, text, "unique")

		// Left unfilled, the skeleton fails on the two existing NULL rows with a
		// clear NOT NULL error rather than a duplicate-key error on the zero default.
		_, err := run[UniqueNickV2DB](p, "up")
		require.ErrorContains(t, err, "contains null values")

		// Fill the new column from the already-unique names, then apply: the file
		// reaches No drift and the stored nicks are the distinct fill values.
		p.write(file, strings.Replace(
			text,
			`ALTER TABLE "unique_nicks" ALTER COLUMN "nick" SET NOT NULL;`,
			"UPDATE unique_nicks SET nick = name;\n"+
				`ALTER TABLE "unique_nicks" ALTER COLUMN "nick" SET NOT NULL;`,
			1,
		))

		must[UniqueNickV2DB](p, "up")
		require.Contains(t, must[UniqueNickV2DB](p, "drift"), "No drift")

		rows, err := p.target.DB.QueryContext(t.Context(),
			`SELECT nick FROM unique_nicks ORDER BY name`)
		require.NoError(t, err)

		defer rows.Close()

		var nicks []string

		for rows.Next() {
			var nick string
			require.NoError(t, rows.Scan(&nick))
			nicks = append(nicks, nick)
		}

		require.NoError(t, rows.Err())
		require.Equal(t, []string{"alice", "bob"}, nicks)
	})
}
