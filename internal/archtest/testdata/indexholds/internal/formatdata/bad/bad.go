// Package bad builds an index and withholds nothing.
package bad

import "example.test/fix/internal/formatdata/indexjob"

// Raiser is the format's raiser.
var Raiser = indexjob.Raiser[int64]{Slot: "bad"}
