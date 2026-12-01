package statusbadge

import (
	"strconv"
	"time"
)

// How long a badge's answer is fresh, at the main installation and at a Bastion alike (api-and-ui.md R-API-087, Q-API-484): a cache in
// between (an image proxy) may show a found state FoundFor, and the "not found" picture NotFoundFor, after which a package published under
// a name asked for before shows. A door that keeps a refusal keeps it NotFoundFor and no longer.
const (
	FoundFor    = 5 * time.Minute
	NotFoundFor = time.Minute
)

// CacheControl is the Cache-Control of an answer: public, max-age of FoundFor or NotFoundFor. It is the same for every refusal, so the
// header tells no unknown name from a private one.
func CacheControl(found bool) string {
	age := NotFoundFor
	if found {
		age = FoundFor
	}
	return "public, max-age=" + strconv.Itoa(int(age/time.Second))
}
