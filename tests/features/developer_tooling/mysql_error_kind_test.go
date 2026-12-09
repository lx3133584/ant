package developer_tooling

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/internal/testdb"
)

// MySQL and MariaDB report data exceptions with driver numbers whose SQLSTATE
// ant's number table did not map, so KindOf called them KindInternal and a
// handler answered 500 for the caller's own bad value (#449). The driver's
// class-22 codes are the same PostgreSQL gives, so they classify KindInvalid.
func TestMySQLDataExceptionKind(t *testing.T) {
	testdb.ForOnly(t, []string{"mysql", "mariadb"}, func(t *testing.T, target testdb.Target) {
		ctx := t.Context()

		// Strict mode makes an out-of-range or malformed value an error rather
		// than a warning plus a truncated/zero value, on either server default.
		_, err := target.DB.ExecContext(ctx,
			`SET SESSION sql_mode = 'STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION'`)
		require.NoError(t, err)

		_, err = target.DB.ExecContext(ctx, `
CREATE TABLE mysql_kind_codes (
	id INT PRIMARY KEY,
	code VARCHAR(3) NOT NULL,
	n TINYINT NOT NULL,
	d DATE NOT NULL
)`)
		require.NoError(t, err)

		db, err := ant.Open[mysqlKindDB](ctx, target.Dialect, target.DSN)
		require.NoError(t, err)
		t.Cleanup(func() { db.Close() })

		cases := []struct {
			name  string
			sql   string
			state string
		}{
			{
				name:  "data too long",
				sql:   `INSERT INTO mysql_kind_codes (id, code, n, d) VALUES (1, 'abcdef', 1, '2020-01-01')`,
				state: "22001",
			},
			{
				name:  "out of range",
				sql:   `INSERT INTO mysql_kind_codes (id, code, n, d) VALUES (2, 'ab', 999, '2020-01-01')`,
				state: "22003",
			},
			{
				name:  "invalid date",
				sql:   `INSERT INTO mysql_kind_codes (id, code, n, d) VALUES (3, 'ab', 1, 'not-a-date')`,
				state: "22007",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, execErr := ant.Raw[any](db, tc.sql).Exec(ctx)
				require.Error(t, execErr)
				require.Equal(t, tc.state, ant.SQLState(execErr))
				require.Equal(t, ant.KindInvalid, ant.KindOf(execErr))
			})
		}
	})
}

type mysqlKindDB struct {
	ant.Context
}
