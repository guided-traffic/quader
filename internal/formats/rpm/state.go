package rpm

import (
	"strconv"
	"time"
)

// The bounds of a revision that is a time: Unix seconds from 2000 to 2100. A shorter number, such as 20261224, is a name of the
// upstream's own.
const (
	firstRevisionTime = 946684800
	lastRevisionTime  = 4102444800
)

// RevisionTime is the time a repomd.xml's revision names: createrepo_c writes the seconds since 1970 there unless it is told another
// revision ("10-stream", "10.3"). RPM metadata carry no expiry, so that time says how old a remote's root is (R-RPM-017, Q-RPM-27610).
func RevisionTime(revision string) (time.Time, bool) {
	n, err := strconv.ParseInt(revision, 10, 64)
	if err != nil || n < firstRevisionTime || n > lastRevisionTime {
		return time.Time{}, false
	}
	return time.Unix(n, 0).UTC(), true
}
