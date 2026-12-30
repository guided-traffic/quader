package rpm

import (
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
)

// The bounds of a revision that is a time: Unix seconds from 2000 to 2100. A shorter number, such as 20261224, is a name of the
// upstream's own.
const (
	firstRevisionTime = 946684800
	lastRevisionTime  = 4102444800
)

// maxMadeAhead is how far after a pair's fetch the time it names may lie, for an upstream whose clock runs ahead. A later one counts as
// none named: every pair after it would read as older until that time comes (Q-RPM-60590).
const maxMadeAhead = 24 * time.Hour

// RevisionTime is the time a repomd.xml's revision names: createrepo_c writes the seconds since 1970 there unless it is told another
// revision ("10-stream", "10.3"). RPM metadata carry no expiry, so that time says how old a remote's root is (R-RPM-017, Q-RPM-27610).
func RevisionTime(revision string) (time.Time, bool) {
	n, err := strconv.ParseInt(revision, 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	return indexSeconds(n)
}

// indexSeconds is the time of Unix seconds an upstream's metadata name, none outside the bounds.
func indexSeconds(n int64) (time.Time, bool) {
	if n < firstRevisionTime || n > lastRevisionTime {
		return time.Time{}, false
	}
	return time.Unix(n, 0).UTC(), true
}

// IndexTime is when the upstream made a root's metadata: the time of the revision, or, where the revision is a name, the newest timestamp
// of the files, if every one of them has one (Q-RPM-60590). ok is false for a repomd.xml that names no time.
func IndexTime(md *repodata.UpstreamRepoMD) (at time.Time, ok bool) {
	if at, ok = RevisionTime(md.Revision); ok {
		return at, true
	}
	for _, d := range md.Data {
		t, ok := indexSeconds(d.Timestamp)
		if !ok {
			return time.Time{}, false
		}
		if t.After(at) {
			at = t
		}
	}
	return at, len(md.Data) > 0
}
