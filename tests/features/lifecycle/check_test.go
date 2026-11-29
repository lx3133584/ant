package lifecycle

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/tests/features/fixture"
	"github.com/skudra-go/ant/validate"
)

// SignupKey has fields whose JSON names differ from their columns.
type SignupKey struct {
	ID      int64
	Full    string `json:"full_name" ant:"column=full_name"`
	Mail    string `json:"email"`
	Years   int    `json:"years"`
	Ignored string `json:"-"`
}

func (SignupKey) Configure(b *ant.ModelBuilder[SignupKey]) {
	b.Table("signupkeys")
	b.Validate(&SignupKeys.Full, validate.Required[string]())
	b.Validate(&SignupKeys.Mail, validate.Email)
	b.Validate(&SignupKeys.Ignored, validate.Required[string]())
}

// SignupKeys is SignupKey's probe.
var SignupKeys = ant.Fields[SignupKey]()

// SignupKeyDB holds it.
type SignupKeyDB struct {
	ant.Context
	SignupKeys ant.Table[SignupKey]
}

const signupKeyDDL = `CREATE TABLE signupkeys (
	id BIGSERIAL PRIMARY KEY,
	full_name TEXT NOT NULL,
	mail TEXT NOT NULL,
	years INT NOT NULL,
	ignored TEXT NOT NULL
)`

// A ValidationError names a field the way the client does, by its JSON name,
// and by the Go name where there is no json tag or it is "-".
func TestValidationErrorNamesTheJSONField(t *testing.T) {
	fixture.RunWith(t, signupKeyDDL, func(t *testing.T, db *SignupKeyDB) {
		err := db.SignupKeys.Insert(t.Context(), &SignupKey{Mail: "a@example.com", Ignored: "x"})

		var invalid *ant.ValidationError
		require.ErrorAs(t, err, &invalid)
		require.Equal(t, "full_name", invalid.Field)
		require.ErrorIs(t, err, validate.ErrRequired)

		err = db.SignupKeys.Insert(t.Context(), &SignupKey{Full: "Ada", Mail: "a@example.com"})
		require.ErrorAs(t, err, &invalid)
		require.Equal(t, "Ignored", invalid.Field)
	})
}

// Check runs the rules before a write, over every matching row.
func TestCheckNamesEveryFailingRow(t *testing.T) {
	fixture.RunWith(t, signupKeyDDL, func(t *testing.T, db *SignupKeyDB) {
		ctx := t.Context()
		require.NoError(t, db.SignupKeys.Insert(ant.WithoutHooks(ctx),
			&SignupKey{Full: "", Mail: "a@example.com", Ignored: "x"},
			&SignupKey{Full: "Ada", Mail: "not-an-address", Ignored: "x"},
			&SignupKey{Full: "Grace", Mail: "g@example.com", Ignored: "x"},
		))

		err := db.SignupKeys.Query().Check(ctx)
		require.EqualError(t, err, `ant: SignupKey.full_name: is required
ant: SignupKey.email: must be an email address`)

		// Nothing was written, so fixing the rows makes the check pass.
		_, err = db.SignupKeys.Unfiltered().Update(
			ant.WithoutHooks(ctx),
			ant.Set(&SignupKeys.Full, "Someone"),
			ant.Set(&SignupKeys.Mail, "s@example.com"),
		)
		require.NoError(t, err)
		require.NoError(t, db.SignupKeys.Query().Check(ctx))
	})
}

// Wrapped holds a tagged anonymous struct, as an API with a nested object does.
type Wrapped struct {
	ant.Base
	Profile `json:"profile"`
}

// Profile is Wrapped's nested part.
type Profile struct {
	City string `json:"city" ant:"column=city"`
}

func (Wrapped) Configure(b *ant.ModelBuilder[Wrapped]) {
	b.Table("wrapped")
	b.Validate(&Wrappeds.City, validate.Required[string]())
}

// Wrappeds is Wrapped's probe.
var Wrappeds = ant.Fields[Wrapped]()

// WrappedDB holds it.
type WrappedDB struct {
	ant.Context
	Wrappeds ant.Table[Wrapped]
}

const wrappedDDL = `CREATE TABLE wrapped (id BIGSERIAL PRIMARY KEY, city TEXT NOT NULL)`

// A field of a tagged anonymous struct is named the way encoding/json names it,
// with the wrapper in front.
func TestValidationErrorNamesANestedField(t *testing.T) {
	fixture.RunWith(t, wrappedDDL, func(t *testing.T, db *WrappedDB) {
		err := db.Wrappeds.Insert(t.Context(), &Wrapped{})

		var invalid *ant.ValidationError
		require.ErrorAs(t, err, &invalid)
		require.Equal(t, "profile.city", invalid.Field)
	})
}
