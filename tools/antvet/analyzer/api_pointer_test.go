package analyzer

import "testing"

// TestTakesPointerStructural pins the structural matching the review of #358
// asked for: a pointer to one of the function's own declared type parameters
// is recognized whatever the parameter is named, while the receiver's own
// type parameters are excluded.
func TestTakesPointerStructural(t *testing.T) {
	cases := []struct {
		name string
		line string // one docs/api.txt entry without the "ant: " prefix
		want bool
	}{
		{
			"Query JoinMany J",
			"func (q *Query[T]) JoinMany[J any](rel *[]J) *Join2[T, J]",
			true,
		},
		{
			"Table JoinMany J",
			"func (t *Table[T]) JoinMany[J any](rel *[]J) *Join2[T, J]",
			true,
		},
		{
			"Join2 JoinMany C",
			"func (j *Join2[A, B]) JoinMany[C any](rel *[]C) *Join3[A, B, C]",
			true,
		},
		{
			"Join3 JoinMany D",
			"func (j *Join3[A, B, C]) JoinMany[D any](rel *[]D) *Join4[A, B, C, D]",
			true,
		},
		{
			"Join2 LeftJoinMany C",
			"func (j *Join2[A, B]) LeftJoinMany[C any](rel *[]C) *Join3[A, B, C]",
			true,
		},
		{
			"Coalesce field V",
			"func Coalesce[V any](field *V, fallback V) Expr[V]",
			true,
		},
		{
			"CountDistinct field V",
			"func CountDistinct[V any](field *V) Expr[int64]",
			true,
		},
		{
			"DatePart field V",
			"func DatePart[V any](field *V, part string) Expr[float64]",
			true,
		},
		{
			"Lag field V",
			"func Lag[V any](field *V) Expr[sql.Null[V]]",
			true,
		},
		{
			"Lead field V",
			"func Lead[V any](field *V) Expr[sql.Null[V]]",
			true,
		},
		{
			"Lower field V",
			"func Lower[V any](field *V) Expr[V]",
			true,
		},
		{
			"ModelBuilder HasMany relation R",
			"func (b *ModelBuilder[E]) HasMany[R any](rel *[]R) *RelationBuilder",
			true,
		},
		{
			"ModelBuilder HasOne relation R",
			"func (b *ModelBuilder[E]) HasOne[R any](rel **R) *RelationBuilder",
			true,
		},
		{
			"AllOf variadic field pointers",
			"func AllOf[V comparable](v V, fields ...*V) Cond",
			true,
		},
		{
			"Insert entities use receiver T",
			"func (t *Table[T]) Insert(ctx context.Context, entities ...*T) error",
			false,
		},
		{
			"Recursive relation slice uses receiver T",
			"func (q *Query[T]) Recursive(rel *[]T) *Query[T]",
			false,
		},
		{
			"RecursiveOne double pointer uses receiver T",
			"func (q *Query[T]) RecursiveOne(rel **T) *Query[T]",
			false,
		},
		{
			"variadic conditions are not pointers",
			"func (q *Query[T]) Where(c ...Cond) *Query[T]",
			false,
		},
		{
			"concrete pointer target is not a type parameter",
			"func Past(field *time.Time) Cond",
			false,
		},
		{
			"compound pointer target is not a bare type parameter",
			"func Custom[V any](field *Field[V]) Cond",
			false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sig := parseSignature(tc.line)

			if sig.name == "" {
				t.Fatalf("parseSignature returned empty signature for %q", tc.line)
			}

			if got := takesPointer(sig); got != tc.want {
				t.Fatalf(
					"takesPointer(%q) = %v, want %v (typeParams=%v kinds=%v receiver=%q)",
					tc.line,
					got,
					tc.want,
					sig.typeParams,
					sig.kinds,
					sig.receiver,
				)
			}
		})
	}
}

// TestParseSignatureTypeParams checks the declaration-list parsing the
// structural matcher relies on, including the multi-name list
// "[R, A, C any]".
func TestParseSignatureTypeParams(t *testing.T) {
	cases := []struct {
		line string
		want []string
	}{
		{"func JoinMany[J any](rel *[]J) *Join2[T, J]", []string{"J"}},
		{
			"func (b *ModelBuilder[E]) HasManyThrough[R, A, C any](rel *[]R) *RelationBuilder",
			[]string{"R", "A", "C"},
		},
		{"func Eq[V comparable](field *V, v V) Cond", []string{"V"}},
		{"func (t *Table[T]) Insert(ctx context.Context, entities ...*T) error", nil},
	}

	for _, tc := range cases {
		sig := parseSignature(tc.line)

		if len(sig.typeParams) != len(tc.want) {
			t.Fatalf(
				"parseSignature(%q) typeParams = %v, want %v",
				tc.line,
				sig.typeParams,
				tc.want,
			)
		}

		for i := range tc.want {
			if sig.typeParams[i] != tc.want[i] {
				t.Fatalf(
					"parseSignature(%q) typeParams = %v, want %v",
					tc.line,
					sig.typeParams,
					tc.want,
				)
			}
		}
	}
}
