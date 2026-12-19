package pub

import (
	"encoding/json"

	"github.com/guided-traffic/quader/internal/errs"
)

// versionEntry is the object of one version in a rendered listing (R-PUB-008, Q-PUB-16): the answer of the deprecated
// api/packages/<name>/versions/<version>, which the repository specification keeps for older clients. It is cut from the listing the
// same caller reads, so it lists what the listing lists and its bytes are the listing's; found is false for a version the listing does
// not hold.
func versionEntry(listing []byte, version string) (entry []byte, found bool, err error) {
	var l struct {
		Versions []json.RawMessage `json:"versions"`
	}
	if err := json.Unmarshal(listing, &l); err != nil {
		return nil, false, errs.E(errs.Internal, errs.CodeInternal, "pub: a rendered listing does not read", errs.WithCause(err))
	}
	for _, raw := range l.Versions {
		var e struct {
			Version string `json:"version"`
		}
		if err := json.Unmarshal(raw, &e); err != nil {
			return nil, false, errs.E(errs.Internal, errs.CodeInternal, "pub: a version of a rendered listing does not read", errs.WithCause(err))
		}
		if e.Version == version {
			return raw, true, nil
		}
	}
	return nil, false, nil
}
