package oci

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// heldRemote is the upstream and the cache of one remote repository: stored are the paths its cache holds, fails is what the engine
// answers while the upstream cannot be asked.
type heldRemote struct {
	*formattest.MemRemote
	stored map[string]bool
	lost   bool
	fails  error
	asked  []string // the artifact requests: "<method> <path>" for the client's response, "own <path>" for the format itself
}

func newHeldRemote(artifacts map[string][]byte) *heldRemote {
	return &heldRemote{MemRemote: &formattest.MemRemote{Artifacts: artifacts}, stored: map[string]bool{}}
}

func (r *heldRemote) Artifact(ctx context.Context, rq *formats.Request, p formats.Path, d formats.Digests, w http.ResponseWriter) error {
	r.asked = append(r.asked, rq.Method+" "+p.Path)
	if r.fails != nil {
		return r.fails
	}
	return r.MemRemote.Artifact(ctx, rq, p, d, w)
}

func (r *heldRemote) FetchOwn(ctx context.Context, rq *formats.Request, p formats.Path, d formats.Digests, keep int64) ([]byte, error) {
	r.asked = append(r.asked, "own "+p.Path)
	if r.fails != nil {
		return nil, r.fails
	}
	return r.MemRemote.FetchOwn(ctx, rq, p, d, keep)
}

func (r *heldRemote) Cached(_ context.Context, _ *formats.Request, p formats.Path) (formats.Item, bool, error) {
	if r.lost {
		return formats.Item{}, false, errs.E(errs.Unavailable, errs.CodeContentUnavailable, "lost")
	}
	return formats.Item{}, r.stored[p.Path], nil
}

// memberRemotes answers each remote member from its own upstream.
type memberRemotes struct {
	formats.RemoteFetcher
	by map[string]*heldRemote
}

func (m memberRemotes) Artifact(ctx context.Context, rq *formats.Request, p formats.Path, d formats.Digests, w http.ResponseWriter) error {
	return m.by[rq.Repo.Name.Key].Artifact(ctx, rq, p, d, w)
}

func (m memberRemotes) FetchOwn(ctx context.Context, rq *formats.Request, p formats.Path, d formats.Digests, keep int64) ([]byte, error) {
	return m.by[rq.Repo.Name.Key].FetchOwn(ctx, rq, p, d, keep)
}

func (m memberRemotes) Cached(context.Context, *formats.Request, formats.Path) (formats.Item, bool, error) {
	return formats.Item{}, false, nil
}

func (m memberRemotes) Probed(ctx context.Context, rq *formats.Request, p formats.Probe) {
	m.by[rq.Repo.Name.Key].Probed(ctx, rq, p)
}

// held counts the downloads handed over for a refused read; the HEAD of a manifest that is served is a probe of its own (Q-OCI-224).
func (r *heldRemote) held() int {
	n := 0
	for _, p := range r.ProbesSeen() {
		if p.Held {
			n++
		}
	}
	return n
}

// heldGate blocks what the repository of the key remote serves: every image, or with noImage only the first time it is asked, since what the
// manifest is, is known once it is stored. Without a row of the manifest it leaves the record to who lets the refusal stand.
type heldGate struct {
	refusingScan
	key      string
	noImage  bool
	row      bool
	asked    int
	recorded int // the blocks counted and recorded
}

func (g *heldGate) RefuseImage(_ context.Context, rq *formats.Request, _ formats.RepoRef, _ string, _ [32]byte) error {
	if rq.Repo.Name.Key != g.key {
		return nil
	}
	g.asked++
	switch {
	case g.noImage && g.asked > 1:
		return nil
	case !g.row:
		return errs.E(errs.Forbidden, errs.CodeVulnerabilityDataMissing, "", errs.WithCause(g.err), errs.WithAwaitsScan(), errs.WithUnrecorded(func() { g.recorded++ }))
	}
	g.recorded++
	return g.err
}

// twoRemotesResolver plans the members in their order, each a remote the caller may fill.
type twoRemotesResolver struct {
	proceedResolver
	members []repository.Repository
}

func (r twoRemotesResolver) Plan(context.Context, *formats.Request, formats.Path, formats.PathInfo) (*formats.VirtualPlan, error) {
	plan := &formats.VirtualPlan{Admitted: true}
	for i := range r.members {
		ref := formats.RepoRef{ID: int64(i + 2), Name: r.members[i].Name, Class: formats.Remote, Format: ID}
		plan.Members = append(plan.Members, formats.PlannedMember{Member: ref, Tier: formats.TierRemote, MayFill: true})
	}
	return plan, nil
}

func awaitsScan() error {
	return errs.E(errs.Forbidden, errs.CodeVulnerabilityDataMissing, "not scanned yet", errs.WithAwaitsScan())
}

func upstreamDown() error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamUnreachable, "no answer")
}

// TestR_OCI_027_ADigestAMemberDoesNotHaveIsServedByTheNext: a remote member that refuses images until they are scanned says so of a digest
// only when its upstream has it (Q-OCI-70660): one the upstream lacks is a miss and the next member serves it, an image it has ends the walk
// and starts one held download, what it has and is no image the member serves itself, and a member that cannot be asked is a failure, the
// answer when no other member serves. Unit, milliseconds, bytes.
func TestR_OCI_027_ADigestAMemberDoesNotHaveIsServedByTheNext(t *testing.T) {
	image := imageManifestBytes(sha([]byte("cfg")), sha([]byte("layer")))
	path := ManifestPath("app", sha(image))
	has := map[string][]byte{path: image}
	for _, tc := range []struct {
		what          string
		first, second map[string][]byte
		fails         error
		status        int
		code, from    string
		held          int
		asksSecond    bool
		noImage       bool
	}{
		{what: "only the second has it", second: has, status: http.StatusOK, from: "second", asksSecond: true},
		{what: "both have it", first: has, second: has, status: http.StatusForbidden, code: "DENIED", held: 1},
		{what: "both have it and it is no image", first: has, second: has, status: http.StatusOK, from: "first", noImage: true},
		{what: "neither has it", status: http.StatusNotFound, code: "MANIFEST_UNKNOWN", asksSecond: true},
		{what: "the first cannot be asked, the second has it", second: has, fails: upstreamDown(), status: http.StatusOK, from: "second", asksSecond: true},
		{what: "the first cannot be asked, the second lacks it", fails: upstreamDown(), status: http.StatusBadGateway, asksSecond: true},
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			first, second := newHeldRemote(tc.first), newHeldRemote(tc.second)
			first.fails = tc.fails
			members := []repository.Repository{
				{ID: "2", Name: qname.Repo{Project: "it", Key: "first"}, Class: repository.Remote, Format: string(ID), Lifecycle: "active"},
				{ID: "3", Name: qname.Repo{Project: "it", Key: "second"}, Class: repository.Remote, Format: string(ID), Lifecycle: "active"},
			}
			gate := &heldGate{refusingScan: refusingScan{formats.NoVulnerabilityData(), awaitsScan()}, key: "first", noImage: tc.noImage}
			fx := newFixture(t, formattest.HostOptions{
				Class: formats.Virtual, RepoKey: "all", Remote: memberRemotes{by: map[string]*heldRemote{"first": first, "second": second}},
				Resolver:        twoRemotesResolver{members: members},
				Vulnerabilities: gate,
			})
			*fx.h.Repo() = repository.Assemble(*fx.h.Repo(), members, nil, 60)
			resp := fx.request(method, "app/manifests/"+sha(image), nil, "")
			if resp.Code != tc.status || resp.Header().Get(resolvedFromHeader) != tc.from {
				t.Errorf("%s %s: %d from %q, want %d from %q: %s", method, tc.what, resp.Code, resp.Header().Get(resolvedFromHeader), tc.status, tc.from, resp.Body)
			}
			if tc.code != "" && method == http.MethodGet {
				fx.wantStatus(resp, tc.status, tc.code)
			}
			if got := first.held(); got != tc.held || gate.recorded != tc.held {
				t.Errorf("%s %s: %d downloads handed over and %d blocks recorded, want %d of each", method, tc.what, got, gate.recorded, tc.held)
			}
			want := []string{"own " + path}
			if tc.noImage {
				want = append(want, method+" "+path)
			}
			if !reflect.DeepEqual(first.asked, want) {
				t.Errorf("%s %s: the first member asked %v, want %v", method, tc.what, first.asked, want)
			}
			if (len(second.asked) > 0) != tc.asksSecond {
				t.Errorf("%s %s: the second member asked %v, want a request: %v", method, tc.what, second.asked, tc.asksSecond)
			}
		}
	}
}

// TestR_OCI_022_ADigestTheUpstreamLacksIsUnknownAndNotUnscanned: of a remote addressed directly, a digest the repository does not hold is fetched
// for nobody and judged again before it is called not scanned yet: one the upstream lacks is 404 and hands no download over, one that is no
// image is served, and while the upstream cannot be asked its failure is the answer. What the cache holds by then, also with its object lost,
// is judged again without a request, and a refusal of a manifest the gate knows, or one no scan ends, is not asked twice. Each refusal that
// stands is recorded once, also where the gate still knows no row of the manifest, and nothing of a digest the upstream lacks. Unit,
// milliseconds, bytes.
func TestR_OCI_022_ADigestTheUpstreamLacksIsUnknownAndNotUnscanned(t *testing.T) {
	image := imageManifestBytes(sha([]byte("cfg")), sha([]byte("layer")))
	path := ManifestPath("app", sha(image))
	holds := func(r *heldRemote) { r.stored[path] = true }
	blocked := errs.E(errs.Forbidden, errs.CodeVulnerabilityBlocked, "a finding")
	for _, tc := range []struct {
		what     string
		upstream map[string][]byte
		refusal  error
		set      func(*heldRemote)
		status   int
		held     int
		asked    bool
		noImage  bool
		row      bool // the repository has the manifest's row when the gate is asked first
		judged   int  // how often the gate is asked
		recorded int
	}{
		{what: "the upstream has it", upstream: map[string][]byte{path: image}, refusal: awaitsScan(), status: http.StatusForbidden, held: 1, asked: true, judged: 2, recorded: 1},
		{what: "the upstream has it and it is no image", upstream: map[string][]byte{path: image}, refusal: awaitsScan(), status: http.StatusOK, asked: true, noImage: true, judged: 2},
		{what: "the upstream lacks it", refusal: awaitsScan(), status: http.StatusNotFound, asked: true, judged: 1},
		{what: "the upstream cannot be asked", refusal: awaitsScan(), set: func(r *heldRemote) { r.fails = upstreamDown() }, status: http.StatusBadGateway, asked: true, judged: 1},
		{what: "the repository holds it", refusal: awaitsScan(), row: true, set: holds, status: http.StatusForbidden, held: 1, judged: 1, recorded: 1},
		{what: "the cache holds it by then", refusal: awaitsScan(), set: holds, status: http.StatusForbidden, held: 1, judged: 2, recorded: 1},
		{what: "the cache holds it by then and it is no image", upstream: map[string][]byte{path: image}, refusal: awaitsScan(), set: holds, status: http.StatusOK, noImage: true, judged: 2},
		{what: "the cache lost its object", refusal: awaitsScan(), set: func(r *heldRemote) { r.lost = true }, status: http.StatusForbidden, held: 1, judged: 2, recorded: 1},
		{what: "a finding blocks it", refusal: blocked, row: true, status: http.StatusForbidden, judged: 1, recorded: 1},
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			r := newHeldRemote(tc.upstream)
			if tc.set != nil {
				tc.set(r)
			}
			gate := &heldGate{refusingScan: refusingScan{formats.NoVulnerabilityData(), tc.refusal}, noImage: tc.noImage, row: tc.row}
			fx := newFixture(t, formattest.HostOptions{Class: formats.Remote, Remote: r, Vulnerabilities: gate})
			gate.key = fx.h.Repo().Name.Key
			resp := fx.request(method, "app/manifests/"+sha(image), nil, "")
			if resp.Code != tc.status || r.held() != tc.held {
				t.Errorf("%s %s: %d with %d downloads handed over, want %d with %d", method, tc.what, resp.Code, r.held(), tc.status, tc.held)
			}
			var want []string
			if tc.asked {
				want = []string{"own " + path}
			}
			if tc.noImage {
				want = append(want, method+" "+path)
			}
			if !reflect.DeepEqual(r.asked, want) || gate.asked != tc.judged || gate.recorded != tc.recorded {
				t.Errorf("%s %s: asked %v, the gate %d times, %d blocks recorded, want %v, %d and %d", method, tc.what, r.asked, gate.asked, gate.recorded, want, tc.judged, tc.recorded)
			}
		}
	}
}
