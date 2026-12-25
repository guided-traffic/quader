package rawfiles

import (
	"net/http"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/sidecar"
)

// serveSidecar answers GET and HEAD of a checksum file Stat resolved (storage.md R-STOR-010): 200 text/plain with the file's digest
// in lowercase hex and nothing else. Quader renders it from the blob row, so it is written through the document header set and
// carries no content address of its own: a Bastion passes it through (R-BAS-058), and no download counts (R-STOR-015).
func serveSidecar(w http.ResponseWriter, r *http.Request, res files.Resolved) {
	body := files.SidecarBody(res)
	cw := caller.ContentWriterFor(w, r, httpserver.ContentDocument, "")
	cw.Header().Set("Content-Type", sidecar.ContentType)
	cw.Header().Set("Content-Length", strconv.Itoa(len(body)))
	cw.Header().Set("Cache-Control", edge.CacheControl(r))
	cw.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = cw.Write(body) //nolint:gosec // G705: the body is the hex of a digest Quader computed, written as text/plain with nosniff
	}
}

// pendingSidecar is the answer to a checksum file uploaded before its file: what waits, and until when.
type pendingSidecar struct {
	Path      string    `json:"path"`
	Algorithm string    `json:"algorithm"`
	State     string    `json:"state"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// writeSidecar answers the upload of a checksum file (R-STOR-010): 201 with the description of the file it was checked against and
// recorded with, or 202 when no file lives at its path yet, with the file's path and the time the declaration expires. Location is
// the checksum file's own address, which a read answers from now on.
func writeSidecar(w http.ResponseWriter, r *http.Request, l edge.Links, types *items.ContentTypes, key qname.Repo, p repository.Cleaned, res files.DeployResult) {
	w.Header().Set("Location", l.File(key, p.Path, false))
	sc := res.Sidecar
	if sc.Pending {
		edge.WriteJSON(w, r, http.StatusAccepted, pendingSidecar{
			Path: sc.File, Algorithm: string(sc.Algorithm), State: "pending", ExpiresAt: time.Now().Add(sc.TTL).UTC().Truncate(time.Second),
		})
		return
	}
	edge.WriteJSON(w, r, http.StatusCreated, edge.DescribeItem(res.Item, l, types, edge.ItemAudience{Names: edge.InternalCaller(r.Context())}))
}
