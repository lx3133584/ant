package model_definition

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/skudra-go/ant"
)

// Hook methods that exist but do not match the signature ant calls. They used
// to fail the interface assertion in hooksOf and be silently treated as absent.
type SigValidateMissingError struct{ ID int64 }

func (SigValidateMissingError) Validate(context.Context) {}

type SigValidateMissingCtx struct{ ID int64 }

func (SigValidateMissingCtx) Validate() error { return nil }

type SigBeforeInsertMissingReturn struct{ ID int64 }

func (SigBeforeInsertMissingReturn) BeforeInsert(context.Context) {}

type SigBeforeDeleteExtraArg struct{ ID int64 }

func (SigBeforeDeleteExtraArg) BeforeDelete(context.Context, int) error { return nil }

type SigAfterUpdateMissingCtx struct{ ID int64 }

func (SigAfterUpdateMissingCtx) AfterUpdate() error { return nil }

type SigAfterLoadMissingReturn struct{ ID int64 }

func (SigAfterLoadMissingReturn) AfterLoad(context.Context) {}

type SigAfterIncludeMissingCtx struct{ ID int64 }

func (SigAfterIncludeMissingCtx) AfterInclude() error { return nil }

// All nine lifecycle hooks with the correct pointer-receiver shape.
type SigGoodHooks struct{ ID int64 }

func (*SigGoodHooks) Validate(context.Context) error     { return nil }
func (*SigGoodHooks) BeforeInsert(context.Context) error { return nil }
func (*SigGoodHooks) AfterInsert(context.Context) error  { return nil }
func (*SigGoodHooks) BeforeUpdate(context.Context) error { return nil }
func (*SigGoodHooks) AfterUpdate(context.Context) error  { return nil }
func (*SigGoodHooks) BeforeDelete(context.Context) error { return nil }
func (*SigGoodHooks) AfterDelete(context.Context) error  { return nil }
func (*SigGoodHooks) AfterLoad(context.Context) error    { return nil }
func (*SigGoodHooks) AfterInclude(context.Context) error { return nil }

// A correct hook promoted from an embedded base must not be reported.
type SigEmbeddedBase struct{}

func (SigEmbeddedBase) Validate(context.Context) error { return nil }

type SigEmbeddedGood struct {
	ID int64
	SigEmbeddedBase
}

func TestWrongHookSignatureReportedAtConfiguration(t *testing.T) {
	cases := []struct {
		name   string
		method string
		err    error
	}{
		{
			name:   "Validate without error return",
			method: "Validate",
			err: func() error {
				_, _, e := ant.TableOf[SigValidateMissingError]()

				return e
			}(),
		},
		{
			name:   "Validate without ctx",
			method: "Validate",
			err: func() error {
				_, _, e := ant.TableOf[SigValidateMissingCtx]()

				return e
			}(),
		},
		{
			name:   "BeforeInsert without error return",
			method: "BeforeInsert",
			err: func() error {
				_, _, e := ant.TableOf[SigBeforeInsertMissingReturn]()

				return e
			}(),
		},
		{
			name:   "BeforeDelete with extra argument",
			method: "BeforeDelete",
			err: func() error {
				_, _, e := ant.TableOf[SigBeforeDeleteExtraArg]()

				return e
			}(),
		},
		{
			name:   "AfterUpdate without ctx",
			method: "AfterUpdate",
			err: func() error {
				_, _, e := ant.TableOf[SigAfterUpdateMissingCtx]()

				return e
			}(),
		},
		{
			name:   "AfterLoad without error return",
			method: "AfterLoad",
			err: func() error {
				_, _, e := ant.TableOf[SigAfterLoadMissingReturn]()

				return e
			}(),
		},
		{
			name:   "AfterInclude without ctx",
			method: "AfterInclude",
			err: func() error {
				_, _, e := ant.TableOf[SigAfterIncludeMissingCtx]()

				return e
			}(),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Error(t, tc.err)
			require.ErrorContains(t, tc.err, tc.method+" is never called")
			require.ErrorContains(t, tc.err, tc.method+"(ctx context.Context) error")
		})
	}
}

func TestCorrectHookSignatureNotReported(t *testing.T) {
	_, _, err := ant.TableOf[SigGoodHooks]()
	require.NoError(t, err)

	_, _, err = ant.TableOf[SigEmbeddedGood]()
	require.NoError(t, err)
}
