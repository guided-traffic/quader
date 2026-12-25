package store

import (
	"testing"

	"github.com/guided-traffic/quader/internal/signatures/shipped"
)

// TestR_SIG_066_AnUpgradeNarrowsWhatItsSnapshotTakesAway: quader migrate records the release's snapshot of the public Sigstore root and
// npm's keys when it is newer than every stored document, and narrows what the documents in use lose by it, as a refresh does (R-SIG-017,
// R-SIG-066, Q-SIG-433). A release no newer than a stored refresh or the release before changes nothing; a first record has nothing to
// compare with. Unit, microseconds, documents of a few bytes.
func TestR_SIG_066_AnUpgradeNarrowsWhatItsSnapshotTakesAway(t *testing.T) {
	const (
		twoLogs = `{"mediaType":"m","tlogs":[{"id":"a"},{"id":"b"}]}`
		oneLog  = `{"mediaType":"m","tlogs":[{"id":"a"}]}`
		twoKeys = `{"keys":[{"keyId":"x"},{"keyId":"y"}]}`
		oneKey  = `{"keys":[{"keyId":"x"}]}`
	)
	stored := func(v int64, root, keys string) map[string]StoredRoot {
		return map[string]StoredRoot{
			shipped.TargetTrustedRoot: {Document: []byte(root), TUFVersion: v},
			shipped.TargetNPMKeys:     {Document: []byte(keys), TUFVersion: v},
		}
	}
	release := func(v int64, root, keys string) shipped.Snapshot {
		return shipped.Snapshot{TrustedRoot: []byte(root), NPMKeys: []byte(keys), TUFVersion: v}
	}
	for _, c := range []struct {
		name string
		have map[string]StoredRoot
		rel  shipped.Snapshot
		want releaseStep
	}{
		{"nothing stored: recorded, nothing to compare", nil, release(10, oneLog, oneKey), releaseStep{record: true}},
		{"the same release again", stored(10, twoLogs, twoKeys), release(10, oneLog, oneKey), releaseStep{}},
		{"an older release than a stored refresh", stored(12, twoLogs, twoKeys), release(11, oneLog, oneKey), releaseStep{}},
		{"the same documents, newer", stored(10, twoLogs, twoKeys), release(11, twoLogs, twoKeys), releaseStep{record: true}},
		{"a log added", stored(10, oneLog, twoKeys), release(11, twoLogs, twoKeys), releaseStep{record: true, changed: true}},
		{"a log taken away", stored(10, twoLogs, twoKeys), release(11, oneLog, twoKeys), releaseStep{record: true, changed: true, root: true}},
		{"an npm key taken away", stored(10, twoLogs, twoKeys), release(11, twoLogs, oneKey), releaseStep{record: true, changed: true, npm: true}},
		{"both taken away", stored(10, twoLogs, twoKeys), release(11, oneLog, oneKey), releaseStep{record: true, changed: true, root: true, npm: true}},
	} {
		if got := releaseStepOf(c.have, c.rel); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// TestR_SIG_017_WhichRefreshBringsNewTargets: a refresh no floor refuses stores its targets when its snapshot is newer than the stored one
// and the release's. Once the release's own snapshot does not verify any more, a lower version is stored too, and the same one only once
// (R-SIG-017). Unit, microseconds, numbers only.
func TestR_SIG_017_WhichRefreshBringsNewTargets(t *testing.T) {
	for _, c := range []struct {
		name                           string
		stored, got, release, relFloor int64
		want                           bool
	}{
		{"nothing stored, the release's version", 0, 10, 10, 10, false},
		{"nothing stored, newer than the release", 0, 11, 10, 10, true},
		{"the stored version", 12, 12, 10, 10, false},
		{"newer than the stored version", 12, 13, 10, 10, true},
		{"stored without its snapshot, the release's version", 12, 10, 10, 10, true},
		{"the release does not count, a lower version", 0, 5, 10, 0, true},
		{"the release does not count, the lower version stored before", 5, 5, 10, 0, false},
		{"the release does not count, newer than the stored version", 5, 6, 10, 0, true},
		{"the release does not count, its own version over a lower one", 5, 10, 10, 0, true},
	} {
		if got := newTargets(c.stored, c.got, c.release, c.relFloor); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
