package apk

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// An upstream that refuses one index of a directory and serves another (Q-APK-61900), over the in-memory remote: one package of about
// 600 bytes.

// The paths of remoteDir's indexes.
const (
	v2Path  = remoteDir + "/" + IndexV2
	v3Path  = remoteDir + "/" + IndexV3
	wrtPath = remoteDir + "/" + IndexOpenWrt
)

// refusals are the paths an upstream answers 403 without Retry-After, as the engine hands it on.
func refusals(paths ...string) map[string]error {
	out := map[string]error{}
	for _, p := range paths {
		out[p] = errs.E(errs.UpstreamFailed, errs.CodeUpstreamAuthFailed, "The upstream refused.", errs.WithCause(errs.ErrUpstreamForbidden))
	}
	return out
}

// fillingRemote writes the rows of an index it answers, as the engine's fill does.
type fillingRemote struct {
	*formattest.MemRemote
	t  *testing.T
	tw *twin
}

func (r *fillingRemote) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, v string) (*formats.RemoteDocument, error) {
	doc, err := r.MemRemote.Metadata(ctx, rq, p, v)
	if err != nil || doc.Status.Negative {
		return doc, err
	}
	fill, err := prepare(r.t, p.Path, r.Docs[p.Path], keyMember(upstreamKey()))
	if err != nil {
		return nil, err
	}
	return doc, r.tw.PutRemoteIndex(ctx, nil, 1, fill.record, fill.entries)
}

// refusingUpstream is a remote whose upstream has the indexes at paths, each listing libfoo 1.0-r0, and refuses those of refused.
func refusingUpstream(t *testing.T, refused map[string]error, paths ...string) (*formattest.Host, *fillingRemote) {
	t.Helper()
	pkg := newRemotePkg("libfoo", "1.0-r0", "x86_64")
	up := &fillingRemote{t: t, tw: newTwin(), MemRemote: &formattest.MemRemote{Docs: map[string][]byte{}, NegativeMisses: true, Refused: refused}}
	for _, p := range paths {
		if p == v2Path {
			up.Docs[p] = indexV2("x86_64", upstreamKey(), pkg)
		} else {
			up.Docs[p] = indexV3(upstreamKey(), pkg)
		}
	}
	o := remoteHost()
	o.Class, o.RemoteURL, o.Data, o.Remote = formats.Remote, "https://apk.upstream.test/", up.tw, up
	o.Document["cache"] = map[string]any{"notFoundTtlSeconds": 300}
	return formattest.NewHost(New(), o), up
}

// TestR_APK_015_AFileIsReadFromTheIndexTheUpstreamServes: a package file is let through when the one index of its directory the upstream
// serves lists it, whichever of the others it refuses; the refusal is the answer only when it serves none, and a refusal of another kind
// is the answer as it is. A second file asks for no refused index again. Unit tier, milliseconds.
func TestR_APK_015_AFileIsReadFromTheIndexTheUpstreamServes(t *testing.T) {
	for _, c := range []struct {
		name    string
		has     string
		refused map[string]error
		listed  string
		code    string
	}{
		{"packages.adb alone", wrtPath, refusals(v2Path, v3Path), "libfoo", ""},
		{"APKINDEX.tar.gz refused", v3Path, refusals(v2Path), "libfoo", ""},
		{"a file no index lists", v2Path, refusals(v3Path, wrtPath), "libbar", errs.CodeNotFound},
		{"every index refused", v2Path, refusals(v2Path, v3Path, wrtPath), "libfoo", errs.CodeUpstreamAuthFailed},
		{"a 401, or a 403 with Retry-After", wrtPath, map[string]error{v2Path: errs.E(errs.UpstreamFailed, errs.CodeUpstreamAuthFailed, "refused")}, "libfoo", errs.CodeUpstreamAuthFailed},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, up := refusingUpstream(t, c.refused, c.has)
			a := h.Format().(*Format).Remote()
			gate := func(name string) error {
				file := formats.Path{Path: remoteDir + "/" + FileName(name, "1.0-r0")}
				rq, err := h.NewRequest(t.Context(), http.MethodGet, file.Path, nil)
				if err != nil {
					t.Fatal(err)
				}
				_, err = a.BeforeArtifact(t.Context(), h, rq, file)
				return err
			}
			err := gate(c.listed)
			if e, _ := errs.As(err); c.code == "" && err != nil || c.code != "" && (e == nil || e.Code != c.code) {
				t.Fatalf("%v, want %q (asked %v)", err, c.code, up.Asked())
			}
			if c.code == "" {
				before := len(up.Asked())
				if e, ok := errs.As(gate("libbar")); !ok || e.Code != errs.CodeNotFound {
					t.Errorf("a file no index lists: %v, want 404", e)
				}
				for _, a := range up.Asked()[before:] {
					if c.refused[a[len("metadata "):]] != nil {
						t.Errorf("the second file asked for a refused index again: %s", a)
					}
				}
			}
		})
	}
}

// TestR_APK_015_ARefusedIndexIsMissingOnlyWhileAnotherIsCurrent: a client's request for an index the upstream refuses is 404 while
// another index of the directory is current, and the refusal where the others are stale or refused too. Asked twice, the second answer
// from the note. Unit tier, milliseconds.
func TestR_APK_015_ARefusedIndexIsMissingOnlyWhileAnotherIsCurrent(t *testing.T) {
	for _, c := range []struct {
		name, path string
		refused    []string
		stale      bool
		want       int
	}{
		{"Packages.adb", v3Path, []string{v3Path}, false, http.StatusNotFound},
		{"packages.adb", wrtPath, []string{wrtPath, v3Path}, false, http.StatusNotFound},
		{"Packages.adb, the other stale", v3Path, []string{v3Path}, true, http.StatusBadGateway},
		{"every index refused", v3Path, []string{v2Path, v3Path, wrtPath}, false, http.StatusBadGateway},
		{"the index that is served", v2Path, []string{v3Path, wrtPath}, false, http.StatusOK},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, up := refusingUpstream(t, refusals(c.refused...), v2Path)
			up.Stale = map[string]bool{v2Path: c.stale}
			for range 2 {
				if r := must(get(h, c.path)); r.Code != c.want {
					t.Errorf("%d %s, want %d", r.Code, r.Body.String(), c.want)
				}
			}
		})
	}
	t.Run("APKINDEX.tar.gz of a tree that has packages.adb", func(t *testing.T) {
		h, _ := refusingUpstream(t, refusals(v2Path, v3Path), wrtPath)
		if r := must(get(h, v2Path)); r.Code != http.StatusNotFound {
			t.Errorf("%d %s, want 404", r.Code, r.Body.String())
		}
	})
}

// TestR_APK_018_AMemberKeepsItsPackagesWhenAnIndexIsRefused: a remote member whose upstream refuses one index stays in the merge of the
// other. In-memory host, two packages of about 600 bytes.
func TestR_APK_018_AMemberKeepsItsPackagesWhenAnIndexIsRefused(t *testing.T) {
	o, _, _ := storedOptions(t)
	up := o.Remote.(*formattest.MemRemote)
	up.Refused, up.NegativeMisses = refusals(wrtPath, v3Path), true
	o.Resolver = storedPlan{member: o.Resolver.(storedPlan).member, mayFill: true}
	h := formattest.NewHost(New(), o)
	for path, want := range map[string]int{v2Path: http.StatusOK, v3Path: http.StatusNotFound} {
		if r := must(get(h, path)); r.Code != want {
			t.Errorf("%s: %d %s, want %d", path, r.Code, r.Body.String(), want)
		}
	}
}

// TestR_APK_017_TheCatalogueReadsTheIndexTheUpstreamServes: the read of a directory for the catalogue and the read an administrator
// starts go on past a refused index; the refusal is the answer for a directory without another. Unit tier, microseconds.
func TestR_APK_017_TheCatalogueReadsTheIndexTheUpstreamServes(t *testing.T) {
	f := New()
	f.Bind(formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: newTwin()}), nil, nil)
	doc := map[string][]byte{wrtPath: indexV3(upstreamKey(), newRemotePkg("libfoo", "1.0-r0", "x86_64"))}
	for _, c := range []struct {
		name    string
		docs    map[string][]byte
		refused map[string]error
		fails   bool
	}{
		{"packages.adb alone", doc, refusals(v2Path, v3Path), false},
		{"every index refused", nil, refusals(v2Path, v3Path, wrtPath), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			settings := json.RawMessage(`{"directories":["` + remoteDir + `"]}`)
			u, _, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: "https://apk.upstream.test/", Settings: settings, Documents: c.docs, Refused: c.refused})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.Remote().(formats.Catalogue).Package(t.Context(), u, "curl", discover.VersionsRequest{}); errs.IsUpstreamForbidden(err) != c.fails || !c.fails && err != nil {
				t.Errorf("the catalogue: %v", err)
			}
			files, _, _, err := f.Remote().(formats.IndexReader).ReadIndex(t.Context(), u, remoteDir)
			if errs.IsUpstreamForbidden(err) != c.fails || !c.fails && (err != nil || files != 1) {
				t.Errorf("the read of the index: %d files, %v", files, err)
			}
		})
	}
}

// TestR_APK_017_ARefusedDirectoryIsSkippedBesideAReadOne: a named directory whose every index the upstream refuses is skipped by a lookup,
// a download's plan and a search that read another; the refusal is the answer when the others are refused or missing, when nothing of the
// package or its version was found, and of a mirror pass always, which would else keep less than the directories it keeps whole hold. Unit tier, microseconds.
func TestR_APK_017_ARefusedDirectoryIsSkippedBesideAReadOne(t *testing.T) {
	const other = "v3.25/community/x86_64"
	otherPaths := []string{other + "/" + IndexV2, other + "/" + IndexV3, other + "/" + IndexOpenWrt}
	doc := indexV3(upstreamKey(), newRemotePkg("libfoo", "1.0-r0", "x86_64"))
	for _, c := range []struct {
		name    string
		docs    map[string][]byte
		refused []string
		fails   bool
	}{
		{"refused after the read one", map[string][]byte{wrtPath: doc}, otherPaths, false},
		{"refused before the read one", map[string][]byte{other + "/" + IndexV3: doc}, []string{v2Path, v3Path, wrtPath}, false},
		{"both refused", nil, append([]string{v2Path, v3Path, wrtPath}, otherPaths...), true},
		{"one refused, the other missing", nil, otherPaths, true},
		{"both missing", nil, nil, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, tw := New(), newTwin()
			f.Bind(formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: tw}), nil, nil)
			for p, d := range c.docs { // the rows the fill of a read index writes
				fill, err := prepare(t, p, d, keyMember(upstreamKey()))
				if err != nil {
					t.Fatal(err)
				}
				if err := tw.PutRemoteIndex(t.Context(), nil, 1, fill.record, fill.entries); err != nil {
					t.Fatal(err)
				}
			}
			named := `{"directories":["` + remoteDir + `","` + other + `"]`
			settings := json.RawMessage(named + `,"mirror":` + named + `}}`)
			u, _, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: "https://apk.upstream.test/", Settings: settings, Documents: c.docs, Refused: refusals(c.refused...)})
			if err != nil {
				t.Fatal(err)
			}
			cat := f.Remote().(formats.Catalogue)
			if _, err := cat.Package(t.Context(), u, "libfoo", discover.VersionsRequest{}); errs.IsUpstreamForbidden(err) != c.fails || !c.fails && err != nil {
				t.Errorf("the lookup: %v", err)
			}
			if _, err := cat.Search(t.Context(), u, discover.SearchQuery{Text: "libfoo"}); errs.IsUpstreamForbidden(err) != c.fails || !c.fails && err != nil {
				t.Errorf("the search: %v", err)
			}
			refused := len(c.refused) > 0
			if _, err := cat.Package(t.Context(), u, "absent", discover.VersionsRequest{}); errs.IsUpstreamForbidden(err) != refused || !refused && err != nil {
				t.Errorf("the lookup of a name no read index lists: %v", err)
			}
			for v, fails := range map[string]bool{"1.0-r0": c.fails, "2.0-r0": refused} {
				if _, found, err := cat.VersionProbe(t.Context(), u, "libfoo", v); errs.IsUpstreamForbidden(err) != fails || !fails && (err != nil || found != (len(c.docs) > 0 && v == "1.0-r0")) {
					t.Errorf("a download's plan of %s: found %t, %v", v, found, err)
				}
			}
			pass := f.Remote().(discover.Lister)
			if _, err := pass.MirrorNames(t.Context(), u, discover.PageRequest{Method: discover.MethodListing}); errs.IsUpstreamForbidden(err) != refused || !refused && err != nil {
				t.Errorf("the names of a mirror pass: %v", err)
			}
			if _, err := pass.MirrorPlan(t.Context(), u, "libfoo"); errs.IsUpstreamForbidden(err) != refused || !refused && err != nil {
				t.Errorf("the plan of a mirror pass: %v", err)
			}
		})
	}
}
