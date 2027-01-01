package conda

import (
	"bytes"
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// An upstream that refuses one form of a subdir's index and serves another (Q-CONDA-69390), over the in-memory remote. Every document is
// of a few hundred bytes.

// The paths of noarch's indexes.
const (
	shardsPath = noarch + "/" + FileShardIndex
	zstPath    = noarch + "/" + FileRepodataZst
	jsonPath   = noarch + "/" + FileRepodata
)

// upstreamForbids is what the engine answers for an upstream's 403 without Retry-After.
func upstreamForbids() error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamAuthFailed, "The upstream refused.", errs.WithCause(errs.ErrUpstreamForbidden))
}

// refusals are the paths an upstream forbids.
func refusals(paths ...string) map[string]error {
	out := map[string]error{}
	for _, p := range paths {
		out[p] = upstreamForbids()
	}
	return out
}

func marked(paths ...string) map[string]bool {
	out := map[string]bool{}
	for _, p := range paths {
		out[p] = true
	}
	return out
}

// times counts how often the upstream was asked for a document.
func times(up *formattest.MemRemote, path string) (n int) {
	for _, a := range up.Asked() {
		if a == "metadata "+path {
			n++
		}
	}
	return n
}

// channelRemote is a remote over up that remembers an absence for ttl seconds.
func channelRemote(f *Format, up formats.RemoteFetcher, ttl int) *formattest.Host {
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
	o.Document = map[string]any{"cache": map[string]any{"notFoundTtlSeconds": ttl}}
	return formattest.NewHost(f, o)
}

// gateOf asks the gate of f for a file of noarch: whether its record names a digest.
func gateOf(t *testing.T, f *Format, h *formattest.Host, file string) (listed bool, err error) {
	t.Helper()
	p := formats.Path{Path: noarch + "/" + file}
	rq, err := h.NewRequest(t.Context(), http.MethodGet, p.Path, nil)
	if err != nil {
		t.Fatal(err)
	}
	d, err := f.Remote().BeforeArtifact(t.Context(), h, rq, p)
	return len(d.SHA256) != 0, err
}

// TestR_CONDA_012_AFileIsReadFromTheIndexTheUpstreamServes: a package file is held to the record of the first index of its subdir the
// upstream serves, a stale copy included, whichever form it refuses; the refusal is the answer only when it serves none, and any other
// failure of a form is the answer as it is. Unit tier, milliseconds.
func TestR_CONDA_012_AFileIsReadFromTheIndexTheUpstreamServes(t *testing.T) {
	unmarked := errs.E(errs.UpstreamFailed, errs.CodeUpstreamAuthFailed, "The upstream refused.")
	down := errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream answered 500.")
	for _, c := range []struct {
		name    string
		refused map[string]error
		stale   map[string]bool
		code    string // "" for a file that is found
	}{
		{"shard index refused", refusals(shardsPath), nil, ""},
		{"compressed index refused", refusals(zstPath), nil, ""},
		{"both refused", refusals(shardsPath, zstPath), nil, ""},
		{"both refused, the plain index stale", refusals(shardsPath, zstPath), marked(jsonPath), ""},
		{"every form refused", refusals(shardsPath, zstPath, jsonPath), nil, errs.CodeUpstreamAuthFailed},
		{"a 401, or a 403 with Retry-After", map[string]error{shardsPath: unmarked}, nil, errs.CodeUpstreamAuthFailed},
		{"the plain index fails", map[string]error{shardsPath: upstreamForbids(), jsonPath: down}, nil, errs.CodeUpstreamError},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, up := New(), newClassicHost(classicOf("a-1-0.conda")).MemRemote
			up.Refused, up.Stale = c.refused, c.stale
			listed, err := gateOf(t, f, channelRemote(f, up, 600), "a-1-0.conda")
			if e, _ := errs.As(err); c.code == "" && (err != nil || !listed) || c.code != "" && (e == nil || e.Code != c.code) {
				t.Errorf("listed %t, %v; want %q (asked %v)", listed, err, c.code, up.Asked())
			}
		})
	}
}

// ownFails is an upstream whose files the format cannot read for itself.
type ownFails struct {
	*formattest.MemRemote
	err error
}

func (r ownFails) FetchOwn(context.Context, *formats.Request, formats.Path, formats.Digests, int64) ([]byte, error) {
	return nil, r.err
}

// TestR_CONDA_012_TheGateReadsAShardForItself: a shard the remote does not store is fetched for the format, and never as an answer to the
// client (R-STOR-015); one that is too long or does not arrive whole refuses the file and names the shard's name. Unit tier, a channel of
// one package in memory.
func TestR_CONDA_012_TheGateReadsAShardForItself(t *testing.T) {
	spec := condatest.Spec{Name: "acme-hello", Version: "1.0", Build: "py_0", Noarch: "python"}
	c := condatest.NewChannel([]condatest.Spec{spec}, condatest.ChannelOptions{})
	up := &formattest.MemRemote{Docs: c.Docs, Artifacts: c.Shards}
	f := New()
	if listed, err := gateOf(t, f, channelRemote(f, up, 600), condatest.FileName(spec)); err != nil || !listed {
		t.Fatalf("listed %t, %v", listed, err)
	}
	if want := []string{"metadata " + shardsPath, "own " + c.ShardPath(noarch, spec.Name)}; !slices.Equal(up.Asked(), want) {
		t.Errorf("asked %q, want %q", up.Asked(), want)
	}
	for _, e := range []struct {
		cause error
		code  string
	}{{formats.ErrOwnFetchTooLong, errs.CodeUpstreamItemTooLarge}, {formats.ErrOwnFetchCut, errs.CodeUpstreamError}} {
		_, err := gateOf(t, f, channelRemote(f, ownFails{up, e.cause}, 600), condatest.FileName(spec))
		if got, _ := errs.As(err); got == nil || got.Code != e.code || !strings.Contains(got.Detail, "shard of "+spec.Name) {
			t.Errorf("%v: %v, want %s that names the shard", e.cause, err, e.code)
		}
	}
}

// TestR_CONDA_013_ARefusedIndexIsAskedForOncePerPeriod: the files after the first ask the upstream for no form it refused, until the
// period of an absence ends, which 0 seconds never begin, or the configuration changes. Unit tier, milliseconds.
func TestR_CONDA_013_ARefusedIndexIsAskedForOncePerPeriod(t *testing.T) {
	for _, c := range []struct {
		name    string
		ttl     int
		changed bool
		want    int
	}{
		{"within the period", 600, false, 1},
		{"no period", 0, false, 2},
		{"another configuration", 600, true, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, up := New(), newClassicHost(classicOf("a-1-0.conda", "b-1-0.conda")).MemRemote
			up.Refused = refusals(shardsPath)
			h := channelRemote(f, up, c.ttl)
			for _, file := range []string{"a-1-0.conda", "b-1-0.conda"} {
				if listed, err := gateOf(t, f, h, file); err != nil || !listed {
					t.Fatalf("%s: listed %t, %v", file, listed, err)
				}
				if c.changed {
					h.Repo().Serving++
				}
			}
			if got := times(up, shardsPath); got != c.want {
				t.Errorf("the shard index was asked for %d times, want %d", got, c.want)
			}
		})
	}
}

// TestR_CONDA_013_ARefusedIndexIsMissingOnlyWhileAnotherIsCurrent: a client's request for the shard index, a shard or repodata.json.zst
// the upstream refuses is 404 while another index of the subdir is current, with delivery rules and without; the refusal stays the answer
// where the other one is stale or refused too, and for repodata.json always. Asked twice, the second answer from the note. Unit tier,
// milliseconds.
func TestR_CONDA_013_ARefusedIndexIsMissingOnlyWhileAnotherIsCurrent(t *testing.T) {
	var sum [32]byte
	shard := shardPath(noarch, sum)
	for _, c := range []struct {
		name, path string
		refused    []string
		stale      []string
		gone       []string
		ruled      bool
		want       int
	}{
		{"shard index", shardsPath, []string{shardsPath}, nil, nil, false, http.StatusNotFound},
		{"shard index under rules", shardsPath, []string{shardsPath}, nil, nil, true, http.StatusNotFound},
		{"shard index, the compressed one refused too", shardsPath, []string{shardsPath, zstPath}, nil, nil, false, http.StatusNotFound},
		{"shard index, the others stale", shardsPath, []string{shardsPath}, []string{zstPath, jsonPath}, nil, false, http.StatusBadGateway},
		{"shard index, every form refused", shardsPath, []string{shardsPath, zstPath, jsonPath}, nil, nil, false, http.StatusBadGateway},
		{"shard", shard, []string{shardsPath}, nil, nil, false, http.StatusNotFound},
		{"shard under rules", shard, []string{shardsPath}, nil, nil, true, http.StatusNotFound},
		{"shard, the others stale", shard, []string{shardsPath}, []string{zstPath, jsonPath}, nil, false, http.StatusBadGateway},
		{"compressed index", zstPath, []string{zstPath}, nil, nil, false, http.StatusNotFound},
		{"compressed index, the shards alone", zstPath, []string{zstPath}, nil, []string{jsonPath}, false, http.StatusNotFound},
		{"compressed index, the others stale", zstPath, []string{zstPath}, []string{shardsPath, jsonPath}, nil, false, http.StatusBadGateway},
		{"compressed index, every form refused", zstPath, []string{shardsPath, zstPath, jsonPath}, nil, nil, false, http.StatusBadGateway},
		{"plain index", jsonPath, []string{zstPath, jsonPath}, nil, nil, false, http.StatusBadGateway},
		{"plain index, the compressed one refused", jsonPath, []string{zstPath}, nil, nil, false, http.StatusOK},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, up := viewHost(t, c.ruled, heldIndexBytes, &formattest.Reader{})
			up.NegativeMisses, up.Refused, up.Stale = true, refusals(c.refused...), marked(c.stale...)
			for _, p := range c.gone {
				delete(up.Docs, p)
			}
			for range 2 {
				if c.path != shard || c.ruled {
					r, err := get(h, c.path)
					must(t, r, err, c.want)
					continue
				}
				// The engine asks the gate before it fetches a shard; the fake's fetch does not.
				rq, err := h.NewRequest(t.Context(), http.MethodGet, shard, nil)
				if err != nil {
					t.Fatal(err)
				}
				_, err = h.Format().(*Format).Remote().BeforeArtifact(t.Context(), h, rq, formats.Path{Path: shard})
				if e, ok := errs.As(err); !ok || e.Status() != c.want {
					t.Errorf("the gate answers %v, want %d", err, c.want)
				}
			}
		})
	}
}

// TestR_CONDA_017_AMemberKeepsItsPackagesWhenAnIndexIsRefused: a remote member whose upstream refuses the shard index, or
// repodata.json.zst, gives a virtual repository's merge what its other index lists. Unit tier, milliseconds.
func TestR_CONDA_017_AMemberKeepsItsPackagesWhenAnIndexIsRefused(t *testing.T) {
	for _, refused := range [][]string{{shardsPath}, {zstPath}, {shardsPath, zstPath}} {
		x := newViewFixture(t, heldIndexBytes)
		x.caller.lacks, x.up.Refused = true, refusals(refused...)
		w := x.get(FileRepodata, "", http.StatusOK)
		if got := listed(t, FileRepodata, w.Body.Bytes()); !slices.Contains(got, "acme-other") {
			t.Errorf("%v refused: the merge lists %v, want the member's acme-other", refused, got)
		}
	}
}

// TestR_CONDA_016_TheCatalogueReadsTheIndexTheUpstreamServes: a subdir's forms are read in their order past a refusal; the refusal is the
// answer when the subdir has no other form. Unit tier, microseconds.
func TestR_CONDA_016_TheCatalogueReadsTheIndexTheUpstreamServes(t *testing.T) {
	plain := map[string][]byte{jsonPath: []byte(classicOf("a-1-0.conda"))}
	for _, c := range []struct {
		name    string
		docs    map[string][]byte
		refused []string
		fails   bool
	}{
		{"shard index refused", plain, []string{shardsPath}, false},
		{"both refused", plain, []string{shardsPath, zstPath}, false},
		{"every form refused", nil, []string{shardsPath, zstPath, jsonPath}, true},
		{"refused, and no other form", nil, []string{shardsPath}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			u, _, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: kitUpstream, Documents: c.docs, Refused: refusals(c.refused...)})
			if err != nil {
				t.Fatal(err)
			}
			names, err := catalogueNames(t.Context(), u)
			if errs.IsUpstreamForbidden(err) != c.fails || !c.fails && !slices.Equal(names, []string{"a"}) {
				t.Errorf("names %v, %v", names, err)
			}
			p, err := New().Remote().(formats.Catalogue).Package(t.Context(), u, "a", discover.VersionsRequest{})
			if errs.IsUpstreamForbidden(err) != c.fails || !c.fails && (len(p.Versions) != 1 || p.Versions[0].Version != "1") {
				t.Errorf("package %+v, %v", p, err)
			}
		})
	}
}

// TestR_CONDA_016_ARefusedSubdirIsReadBesideShardedOnes: in a channel that has shard indexes, a subdir whose shard index is refused or missing
// adds the names of its classic index. Unit tier, microseconds.
func TestR_CONDA_016_ARefusedSubdirIsReadBesideShardedOnes(t *testing.T) {
	docs := map[string][]byte{shardsPath: kitChannel(kitKept).Docs[shardsPath], "linux-64/" + FileRepodata: []byte(classicOf("b-1-0.conda"))}
	for name, refused := range map[string]map[string]error{"refused": refusals("linux-64/" + FileShardIndex), "no shard index": nil} {
		t.Run(name, func(t *testing.T) {
			u, _, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: kitUpstream, Documents: docs, Refused: refused})
			if err != nil {
				t.Fatal(err)
			}
			names, err := catalogueNames(t.Context(), u)
			if err != nil || !slices.Contains(names, "b") || !slices.Contains(names, kitPackage) {
				t.Errorf("names %v, %v; want those of both subdirs", names, err)
			}
		})
	}
}

// TestR_CONDA_016_ARefusedSubdirShortensAnAnswerAndNeverEmptiesIt: beside a read subdir, a refused one is left out of the lookup of a name
// and of a download's plan of a version the read one lists; a name or a version it does not list is the refusal, never "not there". The
// search answers what it read. Unit tier, microseconds.
func TestR_CONDA_016_ARefusedSubdirShortensAnAnswerAndNeverEmptiesIt(t *testing.T) {
	for _, refused := range [][]string{{"linux-64/" + FileShardIndex, "linux-64/" + FileRepodataZst, "linux-64/" + FileRepodata}, nil} {
		u, _, err := formattest.CatalogueUpstream(formattest.CatalogueCase{
			Base: kitUpstream, Documents: map[string][]byte{jsonPath: []byte(classicOf("a-1-0.conda"))}, Refused: refusals(refused...),
		})
		if err != nil {
			t.Fatal(err)
		}
		cat := New().Remote().(formats.Catalogue)
		for name, there := range map[string]bool{"a": true, "b": false} {
			p, err := cat.Package(t.Context(), u, name, discover.VersionsRequest{})
			if fails := !there && refused != nil; errs.IsUpstreamForbidden(err) != fails || !fails && err != nil || p.Found != there {
				t.Errorf("refused %v, the lookup of %s: found %t, %v", refused, name, p.Found, err)
			}
			if _, err := cat.Search(t.Context(), u, discover.SearchQuery{Text: name}); err != nil {
				t.Errorf("refused %v, the search of %s: %v", refused, name, err)
			}
		}
		for v, there := range map[string]bool{"1": true, "2": false} {
			_, found, err := cat.VersionProbe(t.Context(), u, "a", v)
			if fails := !there && refused != nil; errs.IsUpstreamForbidden(err) != fails || !fails && err != nil || found != there {
				t.Errorf("refused %v, a download's plan of %s: found %t, %v", refused, v, found, err)
			}
		}
	}
}

// TestR_CONDA_017_AMemberStaysWithoutARefusedSubdir: a remote member whose upstream refuses every index of a platform or of noarch stays in
// the virtual repository with the other subdir, once that one is read within its period; else it is left out as before. Unit tier, three
// packages of a few hundred bytes, milliseconds.
func TestR_CONDA_017_AMemberStaysWithoutARefusedSubdir(t *testing.T) {
	const platform = "linux-64"
	all := func(subdir string) []string {
		return []string{subdir + "/" + FileShardIndex, subdir + "/" + FileRepodataZst, subdir + "/" + FileRepodata}
	}
	for _, c := range []struct {
		name    string
		in      string // the subdir whose classic index the upstream has, "" for none
		refused []string
		stale   bool
		left    bool
	}{
		{"the platform refused", noarch, all(platform), false, false},
		{"noarch refused", platform, all(noarch), false, false},
		{"noarch refused, the platform stale", platform, all(noarch), true, true},
		{"the platform refused, noarch stale", noarch, all(platform), true, true},
		{"both refused", "", append(all(platform), all(noarch)...), false, true},
		{"noarch refused, the platform missing", "", all(noarch), false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			x := newViewFixture(t, heldIndexBytes)
			index := x.up.Docs[jsonPath]
			x.caller.lacks = true
			x.up.Docs, x.up.NegativeMisses, x.up.Refused = map[string][]byte{}, true, refusals(c.refused...)
			if c.in != "" {
				x.up.Docs[c.in+"/"+FileRepodata] = bytes.ReplaceAll(index, []byte(`"subdir":"noarch"`), []byte(`"subdir":"`+c.in+`"`))
				x.up.Stale = map[string]bool{c.in + "/" + FileRepodata: c.stale}
			}
			rq, err := x.h.NewRequest(t.Context(), http.MethodGet, platform+"/"+FileRepodata, nil)
			if err != nil {
				t.Fatal(err)
			}
			rq.Host = viewHostOf{x.h, x}
			v, err := x.f.virtualView(t.Context(), rq, platform)
			if err != nil {
				t.Fatal(err)
			}
			if _, named := v.c.picks["acme-other"]; v.partial != c.left || named == c.left {
				t.Errorf("left out %t, acme-other chosen %t; want left out %t", v.partial, named, c.left)
			}
			if _, _, err := x.f.classicMembers(t.Context(), rq, v, vreads{}); err != nil {
				t.Errorf("the merge of the classic indexes: %v", err)
			}
			if c.in != platform || c.left {
				return
			}
			w, err := x.ask("", platform+"/"+FileRepodata, "")
			if err != nil || w.Code != http.StatusOK || !slices.Contains(listed(t, FileRepodata, w.Body.Bytes()), "acme-other") {
				t.Errorf("the platform's index: %d, %v: %s", w.Code, err, w.Body)
			}
		})
	}
}
