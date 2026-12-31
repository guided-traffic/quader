package formathost

import (
	"context"
	"net/http"
	"time"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/repository"
)

// A Host built without the engines of the remote and the virtual class (the
// bridges are remote.go and virtual.go of this package; the composition root always
// provides them) answers every call with an error that says so: a format that
// registers the class gets the refusal in its own tests, not a silent miss, and
// no call answers as if the engine had found nothing.
func errNoRemote() error {
	return errs.E(errs.Internal, errs.CodeInternal, "The remote engine is not wired on this replica.")
}

func errNoResolver() error {
	return errs.E(errs.Internal, errs.CodeInternal, "Virtual resolution is not wired on this replica.")
}

type unsupportedRemote struct{}

func (unsupportedRemote) Metadata(context.Context, *formats.Request, formats.Path, string) (*formats.RemoteDocument, error) {
	return nil, errNoRemote()
}

func (unsupportedRemote) MetadataSince(context.Context, *formats.Request, formats.Path, string, time.Time) (*formats.RemoteDocument, error) {
	return nil, errNoRemote()
}

func (unsupportedRemote) Artifact(context.Context, *formats.Request, formats.Path, formats.Digests, http.ResponseWriter) error {
	return errNoRemote()
}

func (unsupportedRemote) FetchOwn(context.Context, *formats.Request, formats.Path, formats.Digests, int64) ([]byte, error) {
	return nil, errNoRemote()
}

func (unsupportedRemote) Cached(context.Context, *formats.Request, formats.Path) (formats.Item, bool, error) {
	return formats.Item{}, false, errNoRemote()
}

func (unsupportedRemote) EnsureCurrent(context.Context, *formats.Request, formats.Path, string) (*formats.RemoteDocument, formats.Currency, error) {
	return nil, 0, errNoRemote()
}

func (unsupportedRemote) EntryState(context.Context, *formats.Request, formats.Path) (formats.EntryState, error) {
	return formats.EntryState{}, errNoRemote()
}

func (unsupportedRemote) Exchange(context.Context, *formats.Request, formats.Exchange) (*http.Response, error) {
	return nil, errNoRemote()
}

func (unsupportedRemote) Query(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
	return nil, errNoRemote()
}

func (unsupportedRemote) Gate(context.Context, *formats.Request, formats.Path) error {
	return errNoRemote()
}

func (unsupportedRemote) GateWith(context.Context, *formats.Request, formats.Path, formats.ServeFacts) (formats.ServeFacts, error) {
	return formats.ServeFacts{}, errNoRemote()
}

// Probed starts nothing: there is no remote engine.
func (unsupportedRemote) Probed(context.Context, *formats.Request, formats.Probe) {}

// IntegrityMismatch records nothing: there is no remote engine.
func (unsupportedRemote) IntegrityMismatch(context.Context, *formats.Request, formats.Path, []byte) {}

// DownloadRefused records nothing: there is no remote engine.
func (unsupportedRemote) DownloadRefused(context.Context, *formats.Request, formats.Path, error) {}

// MayAsk is false: there is no remote engine to ask with.
func (unsupportedRemote) MayAsk(context.Context, *formats.Request, formats.Path) bool { return false }

type unsupportedResolver struct{}

// Resolved counts nothing: there is no virtual engine.
func (unsupportedResolver) Resolved(*formats.Request, formats.ResolutionSource) {}

func (unsupportedResolver) Plan(context.Context, *formats.Request, formats.Path, formats.PathInfo) (*formats.VirtualPlan, error) {
	return nil, errNoResolver()
}

func (unsupportedResolver) KeepsAway(context.Context, *formats.Request, formats.RepoRef, string) (bool, error) {
	return false, errNoResolver()
}

func (unsupportedResolver) ReadScope(context.Context, *formats.Request, []qname.Repo) (formats.ReadScope, error) {
	return nil, errNoResolver()
}

func (unsupportedResolver) Artifact(context.Context, *formats.Request, formats.Path, formats.PathInfo, http.ResponseWriter) error {
	return errNoResolver()
}

func (unsupportedResolver) Check(context.Context, *formats.Request, formats.Path, formats.PathInfo) error {
	return errNoResolver()
}

func (unsupportedResolver) Metadata(context.Context, *formats.Request, formats.Path, formats.PathInfo, string) (*formats.Merged, error) {
	return nil, errNoResolver()
}

// DeployTarget answers what R-REPO-021 says of a virtual repository without a
// deployment target, which is every one of a Host without the engine.
func (unsupportedResolver) DeployTarget(context.Context, *formats.Request) (*repository.Repository, error) {
	return nil, errs.E(errs.MethodNotAllowed, errs.CodeNoDeployTarget,
		"The virtual repository has no deployment target, so it takes no deploys.", errs.WithAllow("GET", "HEAD"))
}

// ShadowCheck refuses the publish: whether a remote member of a virtual repository serves
// the name cannot be known without the engine, and a check that cannot run must not let a
// first publish through (R-REPO-048, fail closed). The composition root always hands the
// Host the engine ([NewResolver]); this answer is for a Host built without one.
func (unsupportedResolver) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{}, errNoResolver()
}

// missCache is the rendition cache of a host that has none: it never hits, and Load still
// joins the renders of a key in flight (Q-ARCH-1360).
type missCache struct {
	flights[formats.RenditionKey, []byte]
}

func (*missCache) Get(formats.RenditionKey) ([]byte, bool) { return nil, false }
func (*missCache) Put(formats.RenditionKey, []byte)        {}

func (m *missCache) Load(ctx context.Context, k formats.RenditionKey, render func(context.Context) ([]byte, error)) ([]byte, error) {
	return m.load(ctx, "rendition "+k.Variant, k, m.Get, m.Put, render)
}
