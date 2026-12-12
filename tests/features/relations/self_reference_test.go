package relations

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/tests/features/fixture"
)

// A model can relate to itself. The parent is found through ParentID, and the
// children through the matching back-reference.
type Folder struct {
	ID       int64
	ParentID *int64
	Name     string
	Parent   *Folder
	Children []Folder
}

type DriveDB struct {
	ant.Context
	Folders ant.Table[Folder]
}

var Folders = ant.Fields[Folder]()

func TestSelfReference(t *testing.T) {
	ddl := `CREATE TABLE folders (id BIGSERIAL PRIMARY KEY, parent_id BIGINT REFERENCES folders, name TEXT NOT NULL)`
	fixture.RunWith(t, ddl, func(t *testing.T, db *DriveDB) {
		ctx := t.Context()
		root := &Folder{Name: "root"}
		require.NoError(t, db.Folders.Insert(ctx, root))
		docs := &Folder{Name: "docs", ParentID: &root.ID}
		require.NoError(t, db.Folders.Insert(ctx, docs))
		require.NoError(t, db.Folders.Insert(ctx, &Folder{Name: "2026", ParentID: &docs.ID}))

		t.Run("children", func(t *testing.T) {
			found, err := db.Folders.Where(ant.Eq(&Folders.Name, "root")).
				Include(&Folders.Children).
				Single(ctx)
			require.NoError(t, err)
			require.Len(t, found.Children, 1)
			require.Equal(t, "docs", found.Children[0].Name)
		})

		t.Run("parent", func(t *testing.T) {
			found, err := db.Folders.Where(ant.Eq(&Folders.Name, "docs")).
				IncludeOne(&Folders.Parent).
				Single(ctx)
			require.NoError(t, err)
			require.Equal(t, "root", found.Parent.Name)
		})

		t.Run("a NULL foreign key has no parent", func(t *testing.T) {
			found, err := db.Folders.Where(ant.Eq(&Folders.Name, "root")).
				IncludeOne(&Folders.Parent).
				Single(ctx)
			require.NoError(t, err)
			require.Nil(t, found.Parent)
		})

		t.Run("levels nest", func(t *testing.T) {
			found, err := db.Folders.Where(ant.Eq(&Folders.Name, "root")).
				Include(&Folders.Children, func(q *ant.Query[Folder]) *ant.Query[Folder] {
					return q.Include(&Folders.Children)
				}).Single(ctx)
			require.NoError(t, err)
			require.Equal(t, "2026", found.Children[0].Children[0].Name)
		})

		t.Run("Has refers to the related row, not the outer row", func(t *testing.T) {
			got, err := db.Folders.Where(ant.Has(&Folders.Children, ant.Eq(&Folders.Name, "2026"))).
				Single(ctx)
			require.NoError(t, err)
			require.Equal(t, "docs", got.Name)
		})

		t.Run("a self-join gives each side its own row", func(t *testing.T) {
			type pair struct{ Child, Parent string }

			got, err := db.Folders.Join(&Folders.Parent).
				Where(ant.Eq(&Folders.Name, "docs")).
				Select(func(child, parent *Folder) pair { return pair{child.Name, parent.Name} }).
				All(ctx)
			require.NoError(t, err)
			require.Equal(t, []pair{{"docs", "root"}}, got)
		})
	})
}

type Invoice struct {
	ID         int64
	Number     string
	CorrectsID *int64
	Correction *Invoice
	Original   *Invoice
}

func (Invoice) Configure(b *ant.ModelBuilder[Invoice]) {
	b.HasOne(&Invoices.Correction).ForeignKey(&Invoices.CorrectsID)
	b.BelongsTo(&Invoices.Original).ForeignKey(&Invoices.CorrectsID)
}

var Invoices = ant.Fields[Invoice]()

type InvoiceDB struct {
	ant.Context
	Invoices ant.Table[Invoice]
}

func TestSelfReferenceHasOneUsesTheRelatedRowsForeignKey(t *testing.T) {
	ddl := `CREATE TABLE invoices (
		id BIGSERIAL PRIMARY KEY, number TEXT NOT NULL, corrects_id BIGINT REFERENCES invoices
	)`
	fixture.RunWith(t, ddl, func(t *testing.T, db *InvoiceDB) {
		ctx := t.Context()

		original := &Invoice{
			Number:     "INV-1",
			Correction: &Invoice{Number: "CN-1"},
		}
		require.NoError(t, db.Invoices.Insert(ctx, original))
		require.Nil(t, original.CorrectsID)
		require.NotNil(t, original.Correction.CorrectsID)
		require.Equal(t, original.ID, *original.Correction.CorrectsID)

		found, err := db.Invoices.Where(ant.Eq(&Invoices.ID, original.ID)).
			IncludeOne(&Invoices.Correction).Single(ctx)
		require.NoError(t, err)
		require.NotNil(t, found.Correction)
		require.Equal(t, "CN-1", found.Correction.Number)

		joined, err := db.Invoices.OrderBy(&Invoices.ID).
			IncludeJoined(&Invoices.Correction).All(ctx)
		require.NoError(t, err)
		require.Len(t, joined, 2)
		require.Equal(t, original.ID, joined[0].ID)
		require.NotNil(t, joined[0].Correction)
		require.Equal(t, original.Correction.ID, joined[0].Correction.ID)
		require.Equal(t, original.Correction.ID, joined[1].ID)
		require.Nil(t, joined[1].Correction)

		correction, err := db.Invoices.Where(ant.Eq(&Invoices.ID, original.Correction.ID)).
			IncludeOne(&Invoices.Original).Single(ctx)
		require.NoError(t, err)
		require.NotNil(t, correction.Original)
		require.Equal(t, "INV-1", correction.Original.Number)
	})
}
