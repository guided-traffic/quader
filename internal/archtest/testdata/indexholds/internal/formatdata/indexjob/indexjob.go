// Package indexjob is the fixture's index frame.
package indexjob

// Raiser raises the units of a format.
type Raiser[S any] struct {
	Slot   string
	Replay bool
}

// Left names the units a file left.
func (Raiser[S]) Left(units []string) {}
