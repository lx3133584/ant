package developer_tooling

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/internal/testdb"
	"github.com/skudra-go/ant/tests/features/fixture"
)

// A unique-violation driver message quotes the conflicting value on MySQL,
// MariaDB and SQL Server. The default logger must keep that value out even
// though the statement failed (#424).
//
// The conflict is raised by an UPDATE rather than an INSERT: on MariaDB and SQL
// Server an INSERT ... RETURNING/OUTPUT duplicate can surface while rows are
// read, which #423 covers and which the logging interceptor does not yet see as
// a failed statement on main. An UPDATE fails at Exec on every dialect, so this
// test is valid across the whole dialect matrix. PostgreSQL and SQLite keep the
// value out of the one-line error anyway.
func TestFailedStatementErrorTextDoesNotLeakValues(t *testing.T) {
	testdb.ForEach(t, func(t *testing.T, target testdb.Target) {
		ctx := t.Context()
		secret := "dup-secret@example.com"

		var logs bytes.Buffer

		logger := slog.New(slog.NewTextHandler(&logs, nil))
		db := fixture.Open[fixture.AppDB](t, target, ant.WithLogger(logger))

		first := &fixture.User{Name: "a", Email: secret, Age: 1}
		second := &fixture.User{Name: "b", Email: "other@example.com", Age: 2}

		require.NoError(t, db.Users.Insert(ctx, first))
		require.NoError(t, db.Users.Insert(ctx, second))

		_, err := db.Users.Where(ant.Eq(&Users.ID, second.ID)).
			Update(ctx, ant.Set(&Users.Email, secret))
		require.Error(t, err)

		out := logs.String()
		require.Contains(t, out, "level=ERROR")

		require.NotContains(
			t,
			out,
			secret,
			"the driver error text must not carry the bound value to the log",
		)
	})
}
