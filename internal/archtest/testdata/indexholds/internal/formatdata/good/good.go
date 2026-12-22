// Package good withholds the units a file left.
package good

import "example.test/fix/internal/formatdata/indexjob"

func raiser(replay bool) indexjob.Raiser[int64] {
	return indexjob.Raiser[int64]{Slot: "good", Replay: replay}
}

// Removed names the units a removed file left.
func Removed(units []string) { raiser(true).Left(units) }

// HoldPendingIndexes withholds the units a restore finds without their build.
func HoldPendingIndexes(units []string) { indexjob.HoldPending(units) }
