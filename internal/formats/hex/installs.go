package hex

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// handleInstalls is GET and HEAD of installs/hex-1.x.csv (R-HEX-009, Q-HEX-19): an empty list with the ETag of every rendered document, which Mix reads as "no newer Hex
// version". Quader stores no such file and fetches none. The route follows the repository's read rule like every other (Q-HEX-56): an
// anonymous caller of a repository it may not read is challenged, as for a key that does not exist, so that the file tells nobody
// which private repositories exist.
func (f *Format) handleInstalls(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if _, err := readAccess(ctx, rq); err != nil {
		return err
	}
	return writeDoc(w, rq, "text/csv; charset=utf-8", []byte{})
}
