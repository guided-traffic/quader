package indexjob

import (
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/jobs"
)

// The reasons of a build the object store is at fault for (storage.md R-STOR-036): it is full or over its quota, or it did not answer. A
// job that waits for the store names the same two.
const (
	ReasonStoreFull        = "store_full"
	ReasonStoreUnavailable = "store_unavailable"
)

// failedCallsWait is how long a job waits for a store whose circuit is closed and whose calls for this job fail all the same: an outage
// opens the circuit, so what fails for longer is likely the job's own.
const failedCallsWait = time.Hour

// storeReason is the reason of an error the object store is at fault for, "" for any other.
func storeReason(err error) string {
	switch blob.TroubleOf(err) {
	case blob.TroubleFull:
		return ReasonStoreFull
	case blob.TroubleCircuitOpen, blob.TroubleCallFailed:
		return ReasonStoreUnavailable
	}
	return ""
}

// WaitsForStore is jobs.KindSpec.Waits of a kind that nothing starts again when its attempts are used up (Q-STOR-15330): the job waits for
// room in a full store and for a store that is down as long as that lasts, and an hour at the most for one whose calls fail while its
// circuit is closed. What no wait changes counts as ever: a rejected credential, a missing bucket, a project's quota, a full spool.
func WaitsForStore(err error) jobs.Wait {
	w := jobs.Wait{Reason: storeReason(err)}
	if blob.TroubleOf(err) == blob.TroubleCallFailed {
		w.AtMost = failedCallsWait
	}
	return w
}

// FirstFailure is the failure a run over several units ends with, given the one it kept so far and the next unit's, nil for none: the
// first one, unless the store is more surely at fault for a later one, so that the job waits for the store whichever unit met it.
func FirstFailure(kept, err error) error {
	if kept == nil || blob.TroubleOf(err) > blob.TroubleOf(kept) {
		return err
	}
	return kept
}
