package composer

import (
	"encoding/json"

	"github.com/guided-traffic/quader/internal/formats"
)

// filterMember is the member filter of packages.json (R-COMPOSER-022): the filter lists a remote's upstream announces, passed through,
// and on a virtual repository those of its remote members. A local repository announces none; the remote's discovery document, which
// says what its upstream announces, comes with package COMPOSER-4.
func filterMember(*formats.Request) json.RawMessage { return nil }
