package repository

import (
	"encoding/json"
	"time"

	"github.com/guided-traffic/quader/internal/openpgp"
)

// UpstreamKeysEnd is when the last valid key ends of the OpenPGP keys a remote Debian or RPM repository verifies its upstream with; false
// for one whose keys have no end, for one without keys, and for one that accepts expired keys, whose refreshes no end stops. It reads the
// keys as they are stored, not the list beside them.
func (r Repository) UpstreamKeysEnd(now time.Time) (time.Time, bool) {
	if r.Class != Remote || (r.Format != debFormat && r.Format != rpmFormat) {
		return time.Time{}, false
	}
	var doc map[string]json.RawMessage
	if json.Unmarshal(r.Config, &doc) != nil {
		return time.Time{}, false
	}
	m := debMemberMap(doc[r.Format])
	keys := debKeysOf(m)
	if keys == "" || acceptsExpiredKeys(m) {
		return time.Time{}, false
	}
	certs, err := openpgp.ParseStoredArchiveKeys([]byte(keys), openpgp.Limits{}, openpgp.KeyPolicy{})
	if err != nil {
		return time.Time{}, false
	}
	return openpgp.LastEnd(certs, now)
}
