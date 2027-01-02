package formattest

import (
	"bytes"
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// CheckNeverStored is check 43 (repositories-and-proxy.md R-REPO-025, Q-REPO-15560), for a format with the class remote, over the Delivery
// fixture's upstream: the object store takes nothing, so the remote engine hands over every document marked as not stored
// (formats.RemoteDocument.NotStored), no row of one was written and no file is cached. Every document that lists versions answers 200 with
// the versions it lists once it is stored, or 507: never 404, and never a shorter list. Every file the fixture names is served after the
// format's gate and its fill check, with the upstream's bytes, or answered 507. A path answered in other words is an entry of DeliveryFixture.NeverStored with
// its gap. In process, the fixture's documents and files, milliseconds.
const CheckNeverStored Check = 43

// neverStoredRemote is the remote engine of check 43 over the fixture's upstream.
type neverStoredRemote struct {
	*MemRemote
	r  *run
	h  *Host
	rc formats.RemoteContext
}

// notStored is the engine's refusal of what an unstored document names.
func notStored() error {
	return errs.E(errs.InsufficientStorage, errs.CodeQuotaExceeded, "The document that names this could not be stored, because the object store is full.")
}

func (n *neverStoredRemote) unstored(ctx context.Context, p formats.Path) (*formats.RemoteDocument, error) {
	d, err := n.doc(p)
	if err != nil {
		return nil, err
	}
	if !d.Status.Negative {
		d.NotStored = notStored()
	}
	formats.NoteUnstored(ctx, d)
	return d, nil
}

func (n *neverStoredRemote) Metadata(ctx context.Context, _ *formats.Request, p formats.Path, _ string) (*formats.RemoteDocument, error) {
	return n.unstored(ctx, p)
}

func (n *neverStoredRemote) MetadataSince(ctx context.Context, _ *formats.Request, p formats.Path, _ string, _ time.Time) (*formats.RemoteDocument, error) {
	return n.unstored(ctx, p)
}

func (n *neverStoredRemote) EnsureCurrent(ctx context.Context, _ *formats.Request, p formats.Path, _ string) (*formats.RemoteDocument, formats.Currency, error) {
	d, err := n.unstored(ctx, p)
	return d, formats.Revalidated, err
}

// EntryState says that the cache has no entry of any document.
func (n *neverStoredRemote) EntryState(context.Context, *formats.Request, formats.Path) (formats.EntryState, error) {
	return formats.EntryState{}, nil
}

// Artifact runs the format's gate and its fill check as the engine runs them for a file that is not cached, and then answers the
// upstream's file.
func (n *neverStoredRemote) Artifact(ctx context.Context, rq *formats.Request, p formats.Path, d formats.Digests, w http.ResponseWriter) error {
	if d.SHA256 == nil && d.SHA512 == nil && d.SHA1 == nil && d.MD5 == nil {
		err := formats.GateOverUnstored(ctx, func(ctx context.Context) (err error) {
			if g := formats.CapabilitiesOf(n.r.f).Remote.Gate; g != nil {
				d, _, err = g.BeforeArtifactWith(ctx, rq.Host, rq, p, formats.ServeFacts{})
				return err
			}
			d, err = n.r.f.Remote().BeforeArtifact(ctx, rq.Host, rq, p)
			return err
		})
		if err != nil {
			return err
		}
	}
	if data, ok := n.Artifacts[p.Path]; ok && n.r.inspectsPassed(p, n.r.heldTo(n.h, p, d)) {
		if _, err := formats.CapabilitiesOf(n.r.f).Remote.Fill.InspectFill(ctx, n.rc, p, Spool(data)); err != nil {
			return err
		}
	}
	return n.file(p, w)
}

// FetchOwn is Artifact for the format itself.
func (n *neverStoredRemote) FetchOwn(ctx context.Context, rq *formats.Request, p formats.Path, d formats.Digests, keep int64) ([]byte, error) {
	return fetchOwn(ctx, n, rq, p, d, keep)
}

// neverStored is check 43.
func (r *run) neverStored() {
	fx := r.fx.Delivery
	if fx == nil || fx.Remote == nil || fx.Artifact == "" {
		r.failf("the format has the class remote and no Delivery fixture with Remote and Artifact: check 43 cannot hold what it answers of a document that was never stored")
		return
	}
	for p, gap := range fx.NeverStored {
		if !gapID.MatchString(gap) {
			r.failf("the Delivery fixture's NeverStored names %s without the H-<n> of the documented gap: %q", p, gap)
		}
	}
	met := map[string]bool{}
	judge := func(p string, judged func(resp *Response) string) {
		resp, ok := r.neverStoredRequest(fx, p)
		if !ok {
			return
		}
		met[p] = true
		problem := ""
		if resp.Code != http.StatusInsufficientStorage {
			problem = judged(resp)
		}
		switch gap, named := fx.NeverStored[p]; {
		case problem != "" && !named:
			r.failf("%s of a document the object store did not take answered %d, want %d or %s: %s", p, resp.Code, http.StatusInsufficientStorage, problem, snippet(documentText(resp)))
		case problem == "" && named:
			r.failf("the Delivery fixture's NeverStored names %s (%s), which is answered as the check wants: the entry goes", p, gap)
		}
	}
	for _, p := range slices.Concat(fx.Documents, fx.Listings, fx.Passthrough) {
		stored, ok := r.goneRequest(fx, p, nil)
		if !ok {
			continue
		}
		judge(p, func(resp *Response) string {
			for _, v := range []string{fx.Kept, fx.Refused} {
				if resp.Code != http.StatusOK || strings.Contains(documentText(stored), v) && !strings.Contains(documentText(resp), v) {
					return "200 with every version the stored document lists (" + v + ")"
				}
			}
			return ""
		})
	}
	files := slices.DeleteFunc(append([]string{fx.Artifact, fx.KeptArtifact}, r.fx.Download...), func(p string) bool { return p == "" })
	for _, p := range files {
		stored, ok := r.goneRequest(fx, p, nil)
		if !ok {
			continue
		}
		judge(p, func(resp *Response) string {
			if resp.Code != http.StatusOK || !bytes.Equal(resp.Body.Bytes(), stored.Body.Bytes()) {
				return "200 with the upstream's file"
			}
			return ""
		})
	}
	for _, p := range sortedKeys(fx.NeverStored) {
		if !met[p] {
			r.failf("the Delivery fixture's NeverStored names %s, which check 43 does not ask", p)
		}
	}
}

// neverStoredRequest sends a GET of the path to a remote repository that stores nothing.
func (r *run) neverStoredRequest(fx *DeliveryFixture, path string) (*Response, bool) {
	var o HostOptions
	if r.fx.Host != nil {
		o = r.fx.Host()
	}
	eng := &neverStoredRemote{MemRemote: fx.Remote(), r: r}
	o.Class, o.RemoteURL, o.Remote = formats.Remote, fx.Upstream, eng
	h := NewHost(r.f, o)
	eng.h = h
	var ok bool
	if eng.rc, ok = r.remoteContext(h, eng.MemRemote, o.Data); !ok {
		return nil, false
	}
	if fx.Bind != nil {
		if err := fx.Bind(h); err != nil {
			r.failf("the Delivery fixture's Bind fails: %v", err)
			return nil, false
		}
	}
	rq, err := h.NewRequest(context.Background(), http.MethodGet, path, nil)
	if err != nil {
		r.failf("the Delivery fixture's path %s matches no route: %v", path, err)
		return nil, false
	}
	return h.ServeRequest(rq, false), true
}
