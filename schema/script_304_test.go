package schema

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestUniqueSingleColumnDetection pins the matching behind the deferred
// NOT NULL shape for #304: only a unique constraint/index whose sole column is
// the new column qualifies. Composite keys, non-unique indexes and other
// tables/columns keep the zero-value backfill path.
func TestUniqueSingleColumnDetection(t *testing.T) {
	column := &Column{Name: "nick"}
	table := Ref{Name: "users"}

	tests := []struct {
		name string
		add  AddColumn
		plan *Plan
		want bool
	}{
		{
			name: "single column AddUnique",
			add:  AddColumn{Table: table, Column: column},
			plan: &Plan{
				Changes: []Change{
					AddColumn{Table: table, Column: column},
					AddUnique{Table: table, Key: &Key{Columns: []string{"nick"}}},
				},
			},
			want: true,
		},
		{
			name: "single column unique CreateIndex",
			add:  AddColumn{Table: table, Column: column},
			plan: &Plan{
				Changes: []Change{
					AddColumn{Table: table, Column: column},
					CreateIndex{
						Table: table,
						Index: &Index{Unique: true, Parts: []IndexPart{{Column: "nick"}}},
					},
				},
			},
			want: true,
		},
		{
			name: "partial unique index keeps zero fill",
			add:  AddColumn{Table: table, Column: column},
			plan: &Plan{
				Changes: []Change{
					AddColumn{Table: table, Column: column},
					CreateIndex{
						Table: table,
						Index: &Index{
							Unique: true,
							Where:  "nick IS NOT NULL",
							Parts:  []IndexPart{{Column: "nick"}},
						},
					},
				},
			},
			want: false,
		},
		{
			name: "composite AddUnique keeps zero fill",
			add:  AddColumn{Table: table, Column: column},
			plan: &Plan{
				Changes: []Change{
					AddUnique{Table: table, Key: &Key{Columns: []string{"nick", "name"}}},
				},
			},
			want: false,
		},
		{
			name: "composite unique index keeps zero fill",
			add:  AddColumn{Table: table, Column: column},
			plan: &Plan{
				Changes: []Change{
					CreateIndex{
						Table: table,
						Index: &Index{
							Unique: true,
							Parts:  []IndexPart{{Column: "nick"}, {Column: "name"}},
						},
					},
				},
			},
			want: false,
		},
		{
			name: "non-unique index does not qualify",
			add:  AddColumn{Table: table, Column: column},
			plan: &Plan{
				Changes: []Change{
					CreateIndex{
						Table: table,
						Index: &Index{Unique: false, Parts: []IndexPart{{Column: "nick"}}},
					},
				},
			},
			want: false,
		},
		{
			name: "unique on another table",
			add:  AddColumn{Table: table, Column: column},
			plan: &Plan{
				Changes: []Change{
					AddUnique{Table: Ref{Name: "other"}, Key: &Key{Columns: []string{"nick"}}},
				},
			},
			want: false,
		},
		{
			name: "unique on another column",
			add:  AddColumn{Table: table, Column: column},
			plan: &Plan{
				Changes: []Change{
					AddUnique{Table: table, Key: &Key{Columns: []string{"other"}}},
				},
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, uniqueSingleColumn(tt.plan, tt.add))
		})
	}
}

// TestConstantZeroFill pins the #369 review boundary: literal zero fills are
// shared by every row and need the deferred unique shape, while function-call
// generators such as gen_random_uuid() produce per-row values and keep the
// normal backfill path.
func TestConstantZeroFill(t *testing.T) {
	tests := []struct {
		backfill string
		want     bool
	}{
		{"", true},
		{"''", true},
		{"'00:00:00'", true},
		{"'00:00:00+00'", true},
		{"'{}'", true},
		{"'null'", true},
		{"B'000'", true},
		{"0", true},
		{"false", true},
		{"gen_random_uuid()", false},
		{"now()", false},
	}

	for _, tt := range tests {
		t.Run(tt.backfill, func(t *testing.T) {
			require.Equal(t, tt.want, constantZeroFill(tt.backfill))
		})
	}
}
