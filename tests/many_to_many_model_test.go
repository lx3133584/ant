package tests

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/internal/testdb"
)

// #296: the many-to-many guide tells users to model the join table once it
// carries data ("Keep data on the join table"). When that join model is
// registered like any other table, ant.Link must still work: it has to write
// the join model's columns that an Insert fills (the ant.Base timestamps and
// key), and repeating the same Link must stay idempotent because the pair is
// unique on the modelled join table, as it is on a model-less pivot table.

type pivotModelGrade struct {
	ant.Base
	StudentID int64
	CourseID  int64
	Mark      int
}

func (pivotModelGrade) Configure(b *ant.ModelBuilder[pivotModelGrade]) {
	b.Table("pivot_model_grades")
}

type pivotModelStudent struct {
	ant.Base
	Name   string
	Grades []pivotModelCourse
}

func (pivotModelStudent) Configure(b *ant.ModelBuilder[pivotModelStudent]) {
	b.Table("pivot_model_students")

	b.ManyToMany(&PivotModelStudents.Grades).
		Through("pivot_model_grades").
		PivotColumns("student_id", "course_id")
}

type pivotModelCourse struct {
	ant.Base
	Title string
}

func (pivotModelCourse) Configure(b *ant.ModelBuilder[pivotModelCourse]) {
	b.Table("pivot_model_courses")
}

var (
	PivotModelStudents = ant.Fields[pivotModelStudent]()
	PivotModelCourses  = ant.Fields[pivotModelCourse]()
	PivotModelGrades   = ant.Fields[pivotModelGrade]()
)

type pivotModelDB struct {
	ant.Context
	Students ant.Table[pivotModelStudent]
	Courses  ant.Table[pivotModelCourse]
	Grades   ant.Table[pivotModelGrade]
}

func TestConformanceManyToManyThroughModel(t *testing.T) {
	// EnsureCreated builds the modelled join table from its struct, which is
	// the path under fix; the database-backed EnsureCreated suite runs on
	// PostgreSQL (the migration engine is PostgreSQL-only).
	testdb.ForOnly(t, []string{"postgres"}, func(t *testing.T, target testdb.Target) {
		ctx := t.Context()

		db, err := ant.Open[pivotModelDB](ctx, target.Dialect, target.DSN, ant.WithTracking(false))
		require.NoError(t, err)
		t.Cleanup(func() { db.Close() })

		require.NoError(t, db.EnsureCreated(ctx))

		ann := &pivotModelStudent{Name: "Ann"}
		math := &pivotModelCourse{Title: "Math"}
		require.NoError(t, db.Students.Insert(ctx, ann))
		require.NoError(t, db.Courses.Insert(ctx, math))
		require.NotZero(t, ann.ID)
		require.NotZero(t, math.ID)

		// The first Link writes the pair together with the join model's
		// NOT NULL timestamp and key columns.
		require.NoError(t, ant.Link(ctx, db, ann, &PivotModelStudents.Grades, math))

		grades, err := db.Grades.NoTracking().All(ctx)
		require.NoError(t, err)
		require.Len(t, grades, 1)
		require.Equal(t, ann.ID, grades[0].StudentID)
		require.Equal(t, math.ID, grades[0].CourseID)
		require.NotZero(t, grades[0].ID, "Link must assign the join model's key")
		require.False(t, grades[0].CreatedAt.IsZero(), "Link must stamp CreatedAt like an Insert")
		require.False(t, grades[0].UpdatedAt.IsZero(), "Link must stamp UpdatedAt like an Insert")

		// Repeating the same Link is harmless: the pair carries a unique key.
		for range 3 {
			require.NoError(t, ant.Link(ctx, db, ann, &PivotModelStudents.Grades, math))
		}

		pairCount, err := db.Grades.Where(
			ant.Eq(&PivotModelGrades.StudentID, ann.ID),
			ant.Eq(&PivotModelGrades.CourseID, math.ID),
		).Count(ctx)
		require.NoError(t, err)
		require.EqualValues(t, 1, pairCount, "a repeated Link must not duplicate the pair")

		// A second target gets its own join row, and repeating that Link is
		// idempotent too.
		art := &pivotModelCourse{Title: "Art"}
		require.NoError(t, db.Courses.Insert(ctx, art))
		require.NoError(t, ant.Link(ctx, db, ann, &PivotModelStudents.Grades, art))
		require.NoError(t, ant.Link(ctx, db, ann, &PivotModelStudents.Grades, art))

		studentCount, err := db.Grades.Where(
			ant.Eq(&PivotModelGrades.StudentID, ann.ID),
		).Count(ctx)
		require.NoError(t, err)
		require.EqualValues(t, 2, studentCount, "each distinct pair gets exactly one join row")
	})
}
