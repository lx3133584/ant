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
// only then is NOT NULL enforced and the unique constraint added.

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

// deferredShape pins the dialect-specific SQL the deferred unique-column shape
// takes. add is the nullable ADD COLUMN statement (without its terminating
// semicolon); enforce is the statement that makes the column NOT NULL; unique
// is a substring of the unique constraint/index; unfilledError is a stable
// fragment of the error the unfilled skeleton raises.
type deferredShape struct {
	add           string
	enforce       string
	unique        string
	unfilledError string
}

func nickDeferredShape(dialect string) deferredShape {
	switch dialect {
	case "postgres":
		return deferredShape{
			add:           `ALTER TABLE "unique_nicks" ADD COLUMN "nick" text`,
			enforce:       `ALTER TABLE "unique_nicks" ALTER COLUMN "nick" SET NOT NULL`,
			unique:        `UNIQUE ("nick")`,
			unfilledError: "contains null values",
		}
	case "sqlite":
		// SQLite cannot alter a column to NOT NULL: the nullable ADD runs in
		// place, then the table is rebuilt with the final NOT NULL column and
		// its unique constraint.
		return deferredShape{
			add:           `ALTER TABLE "unique_nicks" ADD COLUMN "nick" text`,
			enforce:       `"nick" text NOT NULL`,
			unique:        `CONSTRAINT "unique_nicks_nick_key" UNIQUE ("nick")`,
			unfilledError: "NOT NULL constraint failed",
		}
	case "mysql":
		return deferredShape{
			add:           "ALTER TABLE `unique_nicks` ADD COLUMN `nick` varchar(255)",
			enforce:       "ALTER TABLE `unique_nicks` MODIFY COLUMN `nick` varchar(255) NOT NULL",
			unique:        "UNIQUE KEY `unique_nicks_nick_key` (`nick`)",
			unfilledError: "Invalid use of NULL value",
		}
	case "mariadb":
		// MariaDB 11.8 reports the strict-mode rejection of the NULLs as a
		// data-truncation error instead of MySQL's "Invalid use of NULL value".
		return deferredShape{
			add:           "ALTER TABLE `unique_nicks` ADD COLUMN `nick` varchar(255)",
			enforce:       "ALTER TABLE `unique_nicks` MODIFY COLUMN `nick` varchar(255) NOT NULL",
			unique:        "UNIQUE KEY `unique_nicks_nick_key` (`nick`)",
			unfilledError: "data truncated",
		}
	case "sqlserver":
		return deferredShape{
			add:           "ALTER TABLE [unique_nicks] ADD [nick] nvarchar(255)",
			enforce:       "ALTER TABLE [unique_nicks] ALTER COLUMN [nick] nvarchar(255) NOT NULL",
			unique:        "UNIQUE ([nick])",
			unfilledError: "NULL",
		}
	default:
		return deferredShape{}
	}
}

// prepareUniqueNickProject builds the two-version project with two existing
// rows and returns the generated add_nick migration text.
func prepareUniqueNickProject(t *testing.T, p *project) string {
	t.Helper()

	must[UniqueNickV1DB](p, "diff", "start")
	must[UniqueNickV1DB](p, "up")
	p.sql("INSERT INTO unique_nicks (name) VALUES ('alice'), ('bob')")

	must[UniqueNickV2DB](p, "diff", "add_nick")

	return p.read("versions/0002_add_nick.up.sql")
}

// assertDeferredWarning pins the warning comment line itself: loose substrings
// like "UPDATE" or "unique" also match the SQL statements (#369 review).
func assertDeferredWarning(t *testing.T, text string) {
	t.Helper()

	var warningLine string

	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "need distinct values for the unique column") {
			warningLine = line
		}
	}

	require.NotEmpty(
		t,
		warningLine,
		"the deferred-unique warning must be emitted as a comment line",
	)

	require.Contains(t, warningLine, "-- WARNING:")
	require.Contains(t, warningLine, "UPDATE unique_nicks SET nick = ...")
}

// insertFillAfterAdd puts the distinct-value UPDATE immediately after the
// nullable ADD COLUMN statement, which is the fill point every dialect's
// deferred shape leaves.
func insertFillAfterAdd(t *testing.T, text, addStatement string) string {
	t.Helper()

	idx := strings.Index(text, addStatement)
	require.GreaterOrEqual(t, idx, 0, "nullable ADD COLUMN statement missing")

	semi := strings.Index(text[idx:], ";")
	require.GreaterOrEqual(t, semi, 0)

	pos := idx + semi + 1

	return text[:pos] + "\nUPDATE unique_nicks SET nick = name;" + text[pos:]
}

func TestNewUniqueNotNullColumnOnRows(t *testing.T) {
	each(t, func(t *testing.T, p *project) {
		shape := nickDeferredShape(p.target.Name)
		require.NotEmpty(t, shape.add, "unknown dialect %q", p.target.Name)

		text := prepareUniqueNickProject(t, p)

		// The column is added nullable with no blanket zero DEFAULT, so the
		// generator does not itself write duplicate '' values into existing rows.
		require.Contains(t, text, shape.add)
		require.NotContains(t, text, "DEFAULT ''")

		addCol := strings.Index(text, shape.add)
		enforce := strings.Index(text, shape.enforce)
		addUnique := strings.Index(text, shape.unique)

		require.GreaterOrEqual(t, addCol, 0)
		require.GreaterOrEqual(t, enforce, 0, "NOT NULL enforcement missing")
		require.GreaterOrEqual(t, addUnique, 0, "unique constraint missing")
		require.Less(t, addCol, enforce, "ADD COLUMN must precede NOT NULL enforcement")

		require.Less(
			t,
			enforce,
			addUnique,
			"NOT NULL enforcement must precede the UNIQUE constraint",
		)

		assertDeferredWarning(t, text)

		// Fill the new column from the already-unique names before the NOT NULL
		// enforcement, then apply: the file reaches No drift and the stored
		// nicks are the distinct fill values.
		filled := insertFillAfterAdd(t, text, shape.add)
		p.write("versions/0002_add_nick.up.sql", filled)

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

// The unfilled skeleton must fail loudly at NOT NULL enforcement rather than
// silently writing duplicate zeros. Dialects that commit DDL outside a
// transaction leave the first statements applied, so this test only asserts
// the error and does not re-run the same project.
func TestNewUniqueNotNullColumnUnfilledFails(t *testing.T) {
	each(t, func(t *testing.T, p *project) {
		shape := nickDeferredShape(p.target.Name)
		require.NotEmpty(t, shape.add, "unknown dialect %q", p.target.Name)

		prepareUniqueNickProject(t, p)

		_, err := run[UniqueNickV2DB](p, "up")
		require.Error(t, err)
		require.Contains(t, strings.ToLower(err.Error()), strings.ToLower(shape.unfilledError))
	})
}

// A unique uuid NOT NULL column added to a table with rows keeps the dialect's
// per-row generator as its backfill: gen_random_uuid() gives every existing
// row a distinct value, so the constant-zero deferral built for text-like
// columns must not apply to generator zero values (#369 review). This generator
// is PostgreSQL's; the constant-zero classifier itself is pinned in
// schema/script_304_test.go.
type UniqueUUIDV1 struct {
	ID   int64
	Name string
}

func (UniqueUUIDV1) Configure(b *ant.ModelBuilder[UniqueUUIDV1]) { b.Table("unique_uuids") }

type UniqueUUIDV1DB struct {
	ant.Context
	UniqueUuids ant.Table[UniqueUUIDV1]
}

type UniqueUUIDV2 struct {
	ID   int64
	Name string
	UUID string `ant:"unique"`
}

var uniqueUUIDV2Fields = ant.Fields[UniqueUUIDV2]()

func (UniqueUUIDV2) Configure(b *ant.ModelBuilder[UniqueUUIDV2]) {
	b.Table("unique_uuids")
	b.Column(&uniqueUUIDV2Fields.UUID).Type("uuid")
}

type UniqueUUIDV2DB struct {
	ant.Context
	UniqueUuids ant.Table[UniqueUUIDV2]
}

func TestNewUniqueUUIDNotNullColumnOnRows(t *testing.T) {
	eachOf(t, []string{"postgres"}, func(t *testing.T, p *project) {
		must[UniqueUUIDV1DB](p, "diff", "start")
		must[UniqueUUIDV1DB](p, "up")
		p.sql("INSERT INTO unique_uuids (name) VALUES ('alice'), ('bob')")

		must[UniqueUUIDV2DB](p, "diff", "add_uuid")

		file := "versions/0002_add_uuid.up.sql"
		text := p.read(file)

		// The uuid column keeps its per-row generator backfill instead of the
		// nullable-defer shape, so existing rows receive distinct UUIDs.
		require.Contains(
			t,
			text,
			`ALTER TABLE "unique_uuids" ADD COLUMN "uuid" uuid NOT NULL DEFAULT gen_random_uuid()`,
		)

		require.NotContains(t, text, "need distinct values for the unique column")

		// The generated migration applies to the two existing rows and the
		// unique constraint is satisfied by the distinct generated values.
		must[UniqueUUIDV2DB](p, "up")
		require.Contains(t, must[UniqueUUIDV2DB](p, "drift"), "No drift")

		rows, err := p.target.DB.QueryContext(t.Context(),
			`SELECT uuid FROM unique_uuids ORDER BY name`)
		require.NoError(t, err)

		defer rows.Close()

		var uuids []string

		for rows.Next() {
			var u string
			require.NoError(t, rows.Scan(&u))
			uuids = append(uuids, u)
		}

		require.NoError(t, rows.Err())
		require.Len(t, uuids, 2)
		require.NotEqual(t, uuids[0], uuids[1])
	})
}
