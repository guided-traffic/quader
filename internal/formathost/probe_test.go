package formathost

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/formats/oci"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
	"github.com/guided-traffic/quader/internal/repository"
	vt "github.com/guided-traffic/quader/internal/virtual/virtualtest"
)

// storeFake is a remote repository's cache by path.
type storeFake map[string][]byte

func (s storeFake) isStored(_ context.Context, f formats.Path) (bool, error) {
	_, ok := s[f.Path]
	return ok, nil
}

func (s storeFake) readStored(_ context.Context, f formats.Path, _ int64) ([]byte, bool, error) {
	b, ok := s[f.Path]
	return b, ok, nil
}

func (storeFake) settings() json.RawMessage { return nil }

// storedImage is an index of one platform, the files the probe of its tag names (oci's probeTag), its parts by their paths, and the path
// of the platform's layer, which parts lacks.
func storedImage() (probe formats.Probe, parts storeFake, manifest, layer string) {
	digest := func(b []byte) string { s := sha256.Sum256(b); return "sha256:" + hex.EncodeToString(s[:]) }
	cfg, content := []byte(`{}`), []byte("layer")
	image := fmt.Appendf(nil, `{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json",`+
		`"config":{"mediaType":"application/vnd.oci.image.config.v1+json","digest":%q,"size":%d},`+
		`"layers":[{"mediaType":"application/vnd.oci.image.layer.v1.tar+gzip","digest":%q,"size":%d}]}`,
		digest(cfg), len(cfg), digest(content), len(content))
	index := fmt.Appendf(nil, `{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[`+
		`{"mediaType":"application/vnd.oci.image.manifest.v1+json","digest":%q,"size":%d,"platform":{"os":"linux","architecture":"amd64"}}]}`,
		digest(image), len(image))
	top, manifest := oci.ManifestPath("app", digest(index)), oci.ManifestPath("app", digest(image))
	parts = storeFake{top: index, manifest: image, oci.BlobPath("app", digest(cfg)): cfg}
	return formats.Probe{Name: "app", Version: "1", Files: []formats.Path{{Path: top}, {Path: manifest}}}, parts, manifest, oci.BlobPath("app", digest(content))
}

// TestR_REPO_065_AProbeOfAStoredIndexWhosePlatformLacksALayerStartsTheDownload: the decision counts what the stored platform manifests
// name, not only the files the probe's answer names (Q-REPO-364): an index whose manifest of linux/amd64 is stored and one of whose
// layers is not is content not stored, so the probe starts the background download; with the layer stored it starts nothing.
func TestR_REPO_065_AProbeOfAStoredIndexWhosePlatformLacksALayerStartsTheDownload(t *testing.T) {
	probe, st, _, layer := storedImage()
	for _, stored := range []bool{false, true} {
		if stored {
			st[layer] = []byte("layer")
		}
		if got, err := probeContentStored(t.Context(), st, oci.New().Remote(), probe); err != nil || got != stored {
			t.Errorf("the layer stored %v: stored = %v, %v", stored, got, err)
		}
	}
}

// storedCache is a remote engine whose cache holds the files of a storeFake.
type storedCache struct {
	RemoteEngine
	files storeFake
}

func (c storedCache) Cached(_ context.Context, rq proxy.Request) (items.Item, bool, error) {
	b, ok := c.files[rq.Path]
	return items.Item{RepoID: 42, Path: rq.Path, Kind: items.KindFile, Size: int64(len(b)), ContentStatus: blob.StatusOK}, ok, nil
}

// storedItems is the item store behind it; it counts what is recorded as served.
type storedItems struct {
	ItemOps
	files  storeFake
	served int
}

func (s *storedItems) Open(_ context.Context, it items.Item, _ *items.Range) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(s.files[it.Path])), nil
}

func (s *storedItems) Served(context.Context, items.ServedEvent) { s.served++ }

// TestR_REPO_065_TheDecisionReadsAStoredManifestAndHandsNothingOut: the decision on a probe runs with the context of a request that was
// allowed a tag's document alone. It reads the stored platform manifest from the item store and answers whether the content is stored;
// the formats' door keeps refusing that manifest on the same context, no download is counted and nothing more is decided (Q-REPO-364,
// Q-ARCH-149870). Unit, under a millisecond, four documents below 1 KB.
func TestR_REPO_065_TheDecisionReadsAStoredManifestAndHandsNothingOut(t *testing.T) {
	probe, files, manifest, layer := storedImage()
	repo, err := repository.Build(42, 1, qr("hub"), repository.Remote, "oci", []byte(`{"remote":{"url":"https://registry.example.org/"}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	d, store := &fakeDecider{}, &storedItems{files: files}
	h := newTestHost(t, d)
	h.o.Formats = func(string) (formats.Format, bool) { return oci.New(), true }
	h.o.Items, h.o.Refusal = store, &refuser{}
	rq := testRequest(formats.Metadata)
	rq.Repo = &repo
	h.Begin(rq)
	if err := h.Authorize(rq.Context(), rq, formats.Target{Package: "app", Version: "1", Actions: []formats.Action{formats.ActionRead}}); err != nil {
		t.Fatal(err)
	}
	d.got = authz.Coordinate{}
	ctx, st := context.WithoutCancel(rq.Context()), remoteStore{r: &remote{h: h, e: storedCache{files: files}}, rq: rq}

	if b, found, err := st.readStored(ctx, formats.Path{Path: manifest}, 1<<20); err != nil || !found || !bytes.Equal(b, files[manifest]) {
		t.Errorf("the decision's read of the stored manifest: %d bytes, found %v, %v", len(b), found, err)
	}
	for _, stored := range []bool{false, true} {
		if stored {
			files[layer] = []byte("layer")
		}
		if got, err := probeContentStored(ctx, st, oci.New().Remote(), probe); err != nil || got != stored {
			t.Errorf("the layer stored %v: stored = %v, %v", stored, got, err)
		}
	}
	it, _, _ := st.r.Cached(ctx, rq, formats.Path{Path: manifest})
	if _, err := h.Items().Open(ctx, it); errs.KindOf(err) != errs.Internal {
		t.Errorf("the formats' door on the same context: %v, want its refusal", err)
	}
	if store.served != 0 || !reflect.DeepEqual(d.got, authz.Coordinate{}) || len(d.asked)+len(d.recorded) != 0 {
		t.Errorf("%d downloads counted, decided %+v, asked %+v, recorded %+v, want none", store.served, d.got, d.asked, d.recorded)
	}
}

// tiersFake answers servingMember's questions per member key.
type tiersFake struct {
	plan     *formats.VirtualPlan
	local    map[string]bool
	cached   map[string]bool
	gate     map[string]error
	announce map[string]bool
	gated    []string
}

func (f *tiersFake) planFor(context.Context, *formats.Request, formats.Path) (*formats.VirtualPlan, error) {
	return f.plan, nil
}

func (f *tiersFake) heldLocally(_ context.Context, m formats.RepoRef, _ formats.Path) (bool, error) {
	return f.local[m.Name.Key], nil
}

func (f *tiersFake) cachedAt(_ context.Context, mrq *formats.Request, _ formats.Path) (bool, error) {
	return f.cached[mrq.Repo.Name.Key], nil
}

func (f *tiersFake) gateAt(_ context.Context, mrq *formats.Request, _ formats.Path) (formats.Digests, error) {
	k := mrq.Repo.Name.Key
	f.gated = append(f.gated, k)
	if err := f.gate[k]; err != nil {
		return formats.Digests{}, err
	}
	if f.announce[k] {
		return formats.Digests{SHA512: []byte{1}}, nil
	}
	return formats.Digests{}, nil
}

// TestR_REPO_065_AProbeThroughAVirtualRepositoryIsTheProbeOfTheMemberThatServesIt: the member is found by the tiers of R-REPO-019
// step 6 for the probe's file, without an upstream: a local member that holds it starts nothing; the first remote member whose cache
// holds it is the one; then the first remote member the caller may fill whose gate announces the file, else the first whose gate does
// not refuse it; a member the caller may not fill, and one whose gate says the version is not there, are passed over.
func TestR_REPO_065_AProbeThroughAVirtualRepositoryIsTheProbeOfTheMemberThatServesIt(t *testing.T) {
	v := vt.VirtualRepo(9, "all", 0, nil, vt.LocalRepo(1, "team"), vt.RemoteRepo(2, "vendor"), vt.RemoteRepo(3, "public"), vt.RemoteRepo(4, "mirror"))
	rq := &formats.Request{Request: httptest.NewRequest(http.MethodHead, "/x", nil), Repo: &v}
	member := func(id int64, key string, tier formats.Tier, fill bool) formats.PlannedMember {
		return formats.PlannedMember{Member: formats.RepoRef{ID: id, Name: qr(key)}, Tier: tier, MayFill: fill}
	}
	plan := &formats.VirtualPlan{Admitted: true, Members: []formats.PlannedMember{
		member(1, "team", formats.TierLocal, false),
		member(2, "vendor", formats.TierRemote, false),
		member(3, "public", formats.TierRemote, true),
		member(4, "mirror", formats.TierRemote, true),
	}}
	probe := formats.Probe{Name: "left-pad", Version: "1.0.0", Files: []formats.Path{{Path: "left-pad/-/left-pad-1.0.0.tgz"}}}
	missing := errs.E(errs.NotFound, errs.CodeNotFound, "no")
	for _, tc := range []struct {
		name string
		f    tiersFake
		want string // the member's key, or the outcome
	}{
		{"a local member holds it", tiersFake{local: map[string]bool{"team": true}, cached: map[string]bool{"public": true}}, ProbeLocal},
		{"a remote member's cache holds it, also one the caller may not fill", tiersFake{cached: map[string]bool{"vendor": true}}, "vendor"},
		{"the first fillable member whose gate announces it", tiersFake{announce: map[string]bool{"mirror": true}}, "mirror"},
		{"the first fillable member when no gate can tell", tiersFake{}, "public"},
		{"a member whose gate says the version is not there is passed over", tiersFake{gate: map[string]error{"public": missing}}, "mirror"},
		{"no member serves it", tiersFake{gate: map[string]error{"public": missing, "mirror": missing}}, ProbeNotAdmitted},
		{"the virtual repository's patterns refuse it", tiersFake{plan: &formats.VirtualPlan{}}, ProbeNotAdmitted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := tc.f
			if f.plan == nil {
				f.plan = plan
			}
			mrq, out, err := servingMember(t.Context(), &f, rq, probe)
			if err != nil {
				t.Fatal(err)
			}
			got := out
			if mrq != nil {
				got = mrq.Repo.Name.Key
				if mrq.Addressed() != v.Name || mrq.Repo.Class != "remote" {
					t.Errorf("the member's request is addressed to %s, class %s; want the virtual repository's address", mrq.Addressed(), mrq.Repo.Class)
				}
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
			for _, k := range f.gated {
				if k == "vendor" {
					t.Error("the gate was asked for a member the caller may not fill")
				}
			}
		})
	}
}

// TestR_REPO_065_ADownloadStartsItsBackgroundDownloadWhereDownloadOnProbeIsOff: with the switch remote.downloadOnProbe off, a probe starts
// nothing, while a request that downloads the file (formats.Probe.Download: a Hugging Face Xet reconstruction and its links, Q-HF-123)
// goes on to the decision, as a read refused until its image is scanned does (formats.Probe.Held, Q-REPO-8570), and the queue's run skips
// the probe's row but runs theirs; a remote that passes artifacts through starts none (Q-REPO-596). Unit tier, milliseconds, no data.
func TestR_REPO_065_ADownloadStartsItsBackgroundDownloadWhereDownloadOnProbeIsOff(t *testing.T) {
	for _, tc := range []struct {
		what     string
		remote   string
		download bool
		held     bool
		starts   bool
	}{
		{"a probe, the switch on", `"downloadOnProbe":true`, false, false, true},
		{"a probe, the switch off", `"downloadOnProbe":false`, false, false, false},
		{"a download, the switch off", `"downloadOnProbe":false`, true, false, true},
		{"a download, pass-through", `"downloadOnProbe":true,"cache":{"storeArtifacts":false}`, true, false, false},
		{"a held read, the switch off", `"downloadOnProbe":false`, false, true, true},
		{"a held read, pass-through", `"downloadOnProbe":true,"cache":{"storeArtifacts":false}`, false, true, false},
	} {
		doc := `{"remote":{"url":"https://upstream.example.org/",` + tc.remote + `}}`
		repo, err := repository.Build(7, 1, qr("hf-remote"), repository.Remote, "huggingface", []byte(doc), nil)
		if err != nil {
			t.Fatal(err)
		}
		rq := &formats.Request{Repo: &repo, Request: httptest.NewRequest(http.MethodGet, "/", nil)}
		p := formats.Probe{Name: "acme/model", Version: "1", Files: []formats.Path{{Path: "models/acme/model/1/model.gguf"}}, Download: tc.download, Held: tc.held}
		if out := (&remote{}).precheck(rq, p); (out == "") != tc.starts {
			t.Errorf("%s: the decision's outcome %q", tc.what, out)
		}
		h := &Host{o: Options{Repos: byIDReader{repo: repo}, Formats: func(string) (formats.Format, bool) { return testformat.New(), true }}}
		row := queue.Row{
			RepoID: 7, Name: p.Name, Version: p.Version, Origin: remotecuration.OriginProbe,
			Probe: &queue.Probe{Files: []string{p.Files[0].Path}, Download: unswitched(p)},
		}
		if _, _, _, runs, err := (&MirrorHost{h: h}).downloadable(t.Context(), row); err != nil || runs != tc.starts {
			t.Errorf("%s: the row runs %v, %v", tc.what, runs, err)
		}
	}
}

// emptyCache is a remote engine whose cache holds nothing.
type emptyCache struct{ RemoteEngine }

func (emptyCache) Cached(context.Context, proxy.Request) (items.Item, bool, error) {
	return items.Item{}, false, nil
}

// queueFake records the rows a decision adds.
type queueFake struct{ rows []ProbeDownload }

func (*queueFake) Queued(context.Context, int64, string, string) (active, full bool, err error) {
	return false, false, nil
}

func (q *queueFake) AddProbe(_ context.Context, d ProbeDownload) (created, full bool, err error) {
	q.rows = append(q.rows, d)
	return true, false, nil
}

// TestR_REPO_065_AHeldReadStartsNothingForACallerWhoMayNotFill: the decision on a read refused until its image is scanned keeps the
// populate check of a probe's (R-AUTHZ-008): the caller who may fill the remote queues one row, whose run ignores the switch
// remote.downloadOnProbe, any other none. Unit tier, milliseconds, no data.
func TestR_REPO_065_AHeldReadStartsNothingForACallerWhoMayNotFill(t *testing.T) {
	repo, err := repository.Build(7, 1, qr("hub"), repository.Remote, "oci", []byte(`{"remote":{"url":"https://registry.example.org/","downloadOnProbe":false}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	digest := "sha256:" + hex.EncodeToString(make([]byte, sha256.Size))
	p := formats.Probe{Name: "acme/app", Version: digest, Files: []formats.Path{{Path: oci.ManifestPath("acme/app", digest)}}, Held: true}
	for _, tc := range []struct {
		d    authz.Decider
		out  string
		rows int
	}{
		{&populateDecider{}, ProbeStarted, 1},
		{&noFill{}, ProbeNotAdmitted, 0},
	} {
		q := &queueFake{}
		h := &Host{o: Options{
			Decider: tc.d, Downloads: q, Refusal: &refuser{}, Bindings: NewBindings(),
			Formats: func(string) (formats.Format, bool) { return oci.New(), true },
		}}
		rq := testRequest(formats.Volatile)
		rq.Repo = &repo
		out, err := (&remote{h: h, e: emptyCache{}}).decide(t.Context(), rq, p, nil)
		if err != nil || out != tc.out || len(q.rows) != tc.rows || tc.rows == 1 && !q.rows[0].Download {
			t.Errorf("%T: the outcome %q (%v), rows %+v; want %q and %d rows", tc.d, out, err, q.rows, tc.out, tc.rows)
		}
	}
}

// noFill decides that the caller may not fill the remote.
type noFill struct{ populateDecider }

func (*noFill) MayPopulateOn(context.Context, *authz.Index, authz.Subject, authz.Coordinate) authz.Decision {
	return authz.Decision{Outcome: authz.DenyVisible, Reason: authz.ReasonPopulate}
}
