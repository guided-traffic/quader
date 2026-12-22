// Package good refuses a withheld unit.
package good

import "example.test/fix/internal/formats/indexhold"

// ServeCheck is the format's serve check.
func ServeCheck(unit string) error { return indexhold.Check(unit) }
