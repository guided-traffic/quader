package formathost

import (
	"context"
	"io"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/proxy"
)

// arriving answers rq from the file at path while the remote repository repoID receives it (repositories-and-proxy.md R-REPO-026), with
// the limits of a download (R-LIM-021) and none of what needs the stored item: no signed link, no handover, no digests of the item. The
// checks of the serve point that need no stored item ran before the fetch; where one needs it, the fill is held and nothing is answered
// early (proxy.Request.HoldFill). A client whose own fetch paid for the file was admitted at step 9a. It is nil for a request that only
// the stored file answers, and for the image scanning's pull, which is no delivery (system_read.go).
func (h *Host) arriving(rq *formats.Request, path string, repoID int64) *proxy.ArrivingAnswer {
	ask, ok := edge.AsksArriving(rq.Request)
	if !ok || systemRead(rq) {
		return nil
	}
	return &proxy.ArrivingAnswer{
		Tagged: ask.Tagged, Suffix: ask.Suffix,
		Serve: func(ctx context.Context, w http.ResponseWriter, f proxy.ArrivingFile) error {
			charge := limits.FromContext(ctx)
			charge.Served(repoID)
			o := edge.ServeOptions{Served: f.Served}
			if rq.Route != nil && rq.Route.Kind == formats.Download && !f.Counted {
				o.Admit = func() error { return charge.Admit(ctx) }
			}
			return edge.ServeArriving(w, rq.Request, edge.ArrivingFile{Path: path, MediaType: f.MediaType, Size: f.Size, SHA256: f.SHA256},
				func(rng *items.Range) (io.ReadCloser, error) {
					if rng == nil {
						return f.Open(0, f.Size)
					}
					return f.Open(rng.Offset, rng.Length)
				}, o)
		},
	}
}
