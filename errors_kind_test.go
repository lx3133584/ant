package ant_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/skudra-go/ant"
)

// KindOf places every sentinel ant returns, and leaves the rest internal.
func TestKindOfSentinels(t *testing.T) {
	require.Equal(t, ant.KindNotFound, ant.KindOf(ant.ErrNotFound))
	require.Equal(t, ant.KindInvalid, ant.KindOf(ant.ErrPaging))
	require.Equal(t, ant.KindInvalid, ant.KindOf(ant.ErrCursor))
	require.Equal(t, ant.KindConflict, ant.KindOf(ant.ErrConcurrency))
	require.Equal(t, ant.KindConflict, ant.KindOf(&ant.ConcurrencyError{Model: "User", Key: 1}))

	require.Equal(t, ant.KindInvalid, ant.KindOf(
		&ant.ValidationError{Model: "User", Field: "Name", Err: errors.New("too short")},
	))

	// A sentinel wrapped in a message is still that sentinel.
	require.Equal(t, ant.KindNotFound, ant.KindOf(fmt.Errorf("load user: %w", ant.ErrNotFound)))

	// Two failed fields are one invalid request.
	require.Equal(t, ant.KindInvalid, ant.KindOf(errors.Join(
		&ant.ValidationError{Model: "User", Field: "Name", Err: errors.New("too short")},
		&ant.ValidationError{Model: "User", Field: "Email", Err: errors.New("not an address")},
	)))
}

// KindOf places the errors a caller can cause.
func TestKindOfTheRestInternal(t *testing.T) {
	require.Equal(t, ant.KindInternal, ant.KindOf(nil))
	require.Equal(t, ant.KindInternal, ant.KindOf(ant.ErrZeroKey))
	require.Equal(t, ant.KindInternal, ant.KindOf(ant.ErrNoKey))
	require.Equal(t, ant.KindInternal, ant.KindOf(ant.ErrNotOpen))
	require.Equal(t, ant.KindInternal, ant.KindOf(errors.New("boom")))
}

// KindOf sends a canceled request to KindCanceled.
func TestKindOfCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	require.Equal(t, ant.KindCanceled, ant.KindOf(ctx.Err()))

	deadline, stop := context.WithTimeout(t.Context(), 0)
	defer stop()

	require.Equal(t, ant.KindCanceled, ant.KindOf(deadline.Err()))
}

// fakeState is a driver error carrying a SQLSTATE code.
type fakeState struct {
	state string
}

func (e fakeState) Error() string    { return "fake: " + e.state }
func (e fakeState) SQLState() string { return e.state }

// KindOf places a SQLSTATE code, class first and then the code itself.
func TestKindOfSQLState(t *testing.T) {
	for _, test := range []struct {
		state string
		want  ant.ErrorKind
	}{
		{"23505", ant.KindConflict},
		{"23502", ant.KindInvalid},
		{"23514", ant.KindInvalid},
		{"22P02", ant.KindInvalid},
		{"40001", ant.KindRetry},
		{"40P01", ant.KindRetry},
		{"53300", ant.KindUnavailable},
		{"55P03", ant.KindRetry},
		{"08006", ant.KindUnavailable},
		{"42P01", ant.KindInternal},
	} {
		wrapped := fmt.Errorf("run: %w", fakeState{test.state})

		require.Equal(t, test.want, ant.KindOf(fakeState{test.state}), test.state)
		require.Equal(t, test.want, ant.KindOf(wrapped), test.state)
	}
}

// A foreign key failure is the request's fault twice over: a write names a row
// that is not there, and a delete removes a row still referred to. Without a
// statement it cannot be told which, so it is a conflict.
func TestKindOfForeignKeyWithoutStatement(t *testing.T) {
	require.Equal(t, ant.KindConflict, ant.KindOf(fakeState{"23503"}))
}
