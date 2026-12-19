package formattest

import (
	"context"
	"net/http"
	"sync"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/repository"
)

// storedPlans is check 3's part of every format with the class virtual (repositories-and-proxy.md R-REPO-019, Q-REPO-689, Q-REPO-690):
// every GET route example the virtual class serves is sent to a virtual repository whose resolver records each path the handler asks it
// about (Plan, Metadata, Artifact or Check) and answers that nothing holds it; a path Classify places in a package must be in the package
// of the example's stored path, the format's StoredPath of it (formats.StoredPather) or, for a format without one, the example itself.
// The explanation of a virtual repository reads a client's path the same way, and a request goes through the handler: the two decide
// claims and pin rules on the same package. A new format with the class virtual is held to it without being named. A path of no package
// that the handler asks first (an index it merges) decides no name and is not compared; an example whose handler asks nothing (it refuses
// the request before) has nothing to compare. In process, no member, microseconds per example.
func (r *run) storedPlans() {
	if !r.supports(formats.Virtual) {
		return
	}
	for _, rt := range r.f.Routes() {
		if rt.Method != http.MethodGet || rt.Identity || !rt.ServesClass(formats.Virtual) {
			continue
		}
		for _, ex := range rt.Examples {
			stored, ok, mapped := r.storedPath(ex)
			if !mapped {
				stored, ok = ex, true
			}
			if !ok {
				continue
			}
			clean, err := repository.CleanPath(stored)
			if err != nil {
				continue // classify reports a stored path that is not clean
			}
			rec := &recordingResolver{}
			h := r.hostWith(formats.Virtual, func(o *HostOptions) { o.Resolver = rec })
			_, _ = h.Serve(context.Background(), http.MethodGet, ex, nil, false)
			want := r.f.Classify(clean).Package
			for _, asked := range rec.asked() {
				if got := r.f.Classify(asked).Package; got != "" && got != want {
					r.failf("route %q: through a virtual repository the handler of %q plans the path %q of the package %q, and StoredPath "+
						"reads it as %q of the package %q: the explanation of the path would decide claims and pin rules on another package "+
						"than the request (R-REPO-019)", rt.Name, ex, asked.Path, got, clean.Path, want)
				}
			}
		}
	}
}

// recordingResolver records the paths a handler asks the virtual engine about and answers that nothing holds them.
type recordingResolver struct {
	Resolver
	mu    sync.Mutex
	paths []formats.Path
}

func (rr *recordingResolver) note(p formats.Path) error {
	rr.mu.Lock()
	rr.paths = append(rr.paths, p)
	rr.mu.Unlock()
	return errs.E(errs.NotFound, errs.CodeNotFound, "nothing holds it")
}

func (rr *recordingResolver) asked() []formats.Path {
	rr.mu.Lock()
	defer rr.mu.Unlock()
	return append([]formats.Path(nil), rr.paths...)
}

// Plan implements formats.Resolver.
func (rr *recordingResolver) Plan(_ context.Context, _ *formats.Request, p formats.Path, _ formats.PathInfo) (*formats.VirtualPlan, error) {
	return nil, rr.note(p)
}

// Metadata implements formats.Resolver.
func (rr *recordingResolver) Metadata(_ context.Context, _ *formats.Request, p formats.Path, _ formats.PathInfo, _ string) (*formats.Merged, error) {
	return nil, rr.note(p)
}

// Artifact implements formats.Resolver.
func (rr *recordingResolver) Artifact(_ context.Context, _ *formats.Request, p formats.Path, _ formats.PathInfo, _ http.ResponseWriter) error {
	return rr.note(p)
}

// Check implements formats.Resolver.
func (rr *recordingResolver) Check(_ context.Context, _ *formats.Request, p formats.Path, _ formats.PathInfo) error {
	return rr.note(p)
}
