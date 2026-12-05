package example

import "github.com/skudra-go/ant"

// The scalar expression functions judge their first argument as a field
// pointer, the same way ant.Lower does. A pointer to an ordinary local
// variable is not a probe from ant.Fields, so antvet has to report every one
// of these calls. Coalesce, CountDistinct, DatePart, Lag and Lead were
// missing from fieldFuncs and only covered by the unjudged list in api_test.
func ordinaryExprFields() {
	u := &User{}
	_ = ant.Lower(&u.Name)          // want `not of an ordinary variable`
	_ = ant.Coalesce(&u.Name, "")   // want `not of an ordinary variable`
	_ = ant.CountDistinct(&u.Name)  // want `not of an ordinary variable`
	_ = ant.DatePart(&u.At, "year") // want `not of an ordinary variable`
	_ = ant.Lag(&u.Name)            // want `not of an ordinary variable`
	_ = ant.Lead(&u.Name)           // want `not of an ordinary variable`
}
