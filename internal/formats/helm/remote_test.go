package helm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/helm/chart"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
)

// remoteHost is a remote repository of the kit over the fake upstream up, its rows in a twin of their own.
func remoteHost(up *formattest.MemRemote) *formattest.Host {
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
	return formattest.NewHost(New(), o)
}

// fill runs the fill of an upstream index as the engine runs it: PrepareFill, then OnFill in a transaction of h.
func fill(t *testing.T, h *formattest.Host, doc []byte, fetched time.Time, stored time.Time) formats.Prepared {
	t.Helper()
	ctx := context.Background()
	ra := h.Format().Remote()
	base, _ := url.Parse(kitUpstream)
	prep, err := ra.PrepareFill(ctx, formats.RemoteContext{Repo: h.Repo(), Upstream: base, Data: h.FormatData(ID)}, remoteIndexPath(), "",
		bytes.NewReader(doc), int64(len(doc)))
	if err != nil {
		t.Fatalf("PrepareFill: %v", err)
	}
	err = h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
		_, err := ra.OnFill(ctx, tx, formats.FillEvent{
			Repo: h.Ref(), Path: remoteIndexPath(), Prepared: prep, StoredAt: stored, FetchedAt: fetched, Packages: w, Data: h.FormatData(ID),
		})
		return err
	})
	if err != nil {
		t.Fatalf("OnFill: %v", err)
	}
	return prep
}

// mapped is what a fill recorded in the URL map, "<path> <address>", sorted.
func mapped(p formats.Prepared) []string {
	out := make([]string, 0, len(p.Mappings))
	for _, m := range p.Mappings {
		out = append(out, m.Path.Path+" "+m.Upstream)
	}
	slices.Sort(out)
	return out
}

// TestR_HELM_013_AFillWritesTheEntriesThatChanged: the first fill of an index records every entry's archive and `.prov` in the URL map,
// relative URLs resolved against the repository's URL and an absolute one on another host kept, and writes every row; a refresh of the
// same index records and writes nothing and leaves the revision; a refresh that changes one entry and drops another records the changed
// one's addresses alone, writes its row, deletes the dropped one's and raises the revision; a fetch older than the stored index records
// nothing. Unit, indexes of about 1 KB.
func TestR_HELM_013_AFillWritesTheEntriesThatChanged(t *testing.T) {
	h := remoteHost(&formattest.MemRemote{})
	tw := twinOf(h)
	a, b, c := chartOf(kitChart, kitRefused, "a"), chartOf(kitChart, kitKept, "b"), chartOf(kitOther, "0.1.0", "c")
	first := []byte(strings.Replace(string(upstreamIndex(
		upstreamEntry{kitChart, kitRefused, a}, upstreamEntry{kitChart, kitKept, b}, upstreamEntry{kitOther, "0.1.0", c})),
		"- "+kitChart+"-"+kitKept+".tgz", "- https://cdn.kit.test/releases/"+kitChart+"-"+kitKept+".tgz", 1))
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	p := fill(t, h, first, now, time.Time{})
	want := []string{
		"charts/podinfo/podinfo-1.2.0.tgz https://cdn.kit.test/releases/podinfo-1.2.0.tgz",
		"charts/podinfo/podinfo-1.2.0.tgz.prov https://cdn.kit.test/releases/podinfo-1.2.0.tgz.prov",
		"charts/podinfo/podinfo-1.9.7.tgz https://charts.kit.test/podinfo-1.9.7.tgz",
		"charts/podinfo/podinfo-1.9.7.tgz.prov https://charts.kit.test/podinfo-1.9.7.tgz.prov",
		"charts/redis/redis-0.1.0.tgz https://charts.kit.test/redis-0.1.0.tgz",
		"charts/redis/redis-0.1.0.tgz.prov https://charts.kit.test/redis-0.1.0.tgz.prov",
	}
	if got := mapped(p); !slices.Equal(got, want) {
		t.Errorf("the first fill maps\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if tw.puts != 3 || tw.revision != 1 {
		t.Fatalf("the first fill wrote %d rows at revision %d, want 3 at 1", tw.puts, tw.revision)
	}
	if p := fill(t, h, first, now.Add(time.Minute), now); len(p.Mappings) != 0 || tw.puts != 3 || tw.revision != 1 {
		t.Errorf("a refresh of the same index maps %v and wrote %d rows at revision %d, want nothing at 1", mapped(p), tw.puts, tw.revision)
	}
	changed := upstreamIndex(upstreamEntry{kitChart, kitRefused, a}, upstreamEntry{kitChart, kitKept, chartOf(kitChart, kitKept, "rebuilt")})
	p = fill(t, h, changed, now.Add(2*time.Minute), now.Add(time.Minute))
	want = []string{
		"charts/podinfo/podinfo-1.2.0.tgz https://charts.kit.test/podinfo-1.2.0.tgz",
		"charts/podinfo/podinfo-1.2.0.tgz.prov https://charts.kit.test/podinfo-1.2.0.tgz.prov",
	}
	if got := mapped(p); !slices.Equal(got, want) {
		t.Errorf("a refresh that changed one entry maps %v, want %v", got, want)
	}
	_, redis := tw.entries[rows.EntryKey{Name: kitOther, Version: "0.1.0"}]
	if tw.puts != 4 || tw.revision != 2 || redis || len(tw.entries) != 2 {
		t.Errorf("the refresh wrote %d rows at revision %d, %d left (redis %v), want 4 at 2, two left without redis", tw.puts, tw.revision,
			len(tw.entries), redis)
	}
	fill(t, h, first, now, now.Add(2*time.Minute))
	if tw.puts != 4 || tw.revision != 2 {
		t.Errorf("a fetch older than the stored index wrote %d rows at revision %d, want none", tw.puts, tw.revision)
	}
}

// countingReader is a body of a size that holds no bytes and counts its reads.
type countingReader struct{ reads atomic.Int64 }

func (c *countingReader) ReadAt(p []byte, _ int64) (int, error) {
	c.reads.Add(1)
	return len(p), nil
}

// TestR_HELM_013_AnIndexAboveTheBoundIsRefusedUnread: an index that announces 128 MiB and one byte is refused before a byte is read
// (AcceptResponse) and so is a body of that size (PrepareFill), 502 upstream_item_too_large, the body never read; 128 MiB is accepted; an
// index Helm does not read is 502 upstream_error. Unit; the body of 128 MiB and one byte is a counter, no buffer.
func TestR_HELM_013_AnIndexAboveTheBoundIsRefusedUnread(t *testing.T) {
	ra := New().Remote()
	resp := &http.Response{StatusCode: http.StatusOK, ContentLength: MaxDocumentBytes + 1}
	if e, ok := errs.As(ra.AcceptResponse(remoteIndexPath(), resp)); !ok || e.Code != errs.CodeUpstreamItemTooLarge || e.Kind != errs.UpstreamFailed {
		t.Errorf("AcceptResponse of 128 MiB + 1 = %v, want 502 upstream_item_too_large", e)
	}
	resp.ContentLength = MaxDocumentBytes
	if err := ra.AcceptResponse(remoteIndexPath(), resp); err != nil {
		t.Errorf("AcceptResponse of 128 MiB = %v, want nil", err)
	}
	h := remoteHost(&formattest.MemRemote{})
	base, _ := url.Parse(kitUpstream)
	rc := formats.RemoteContext{Repo: h.Repo(), Upstream: base, Data: h.FormatData(ID)}
	body := &countingReader{}
	_, err := ra.PrepareFill(context.Background(), rc, remoteIndexPath(), "", body, MaxDocumentBytes+1)
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeUpstreamItemTooLarge || body.reads.Load() != 0 {
		t.Errorf("PrepareFill of 128 MiB + 1 = %v after %d reads, want 502 upstream_item_too_large unread", err, body.reads.Load())
	}
	if b, ok := errs.BoundOf(err); !ok || b.Limit != MaxDocumentBytes || b.Value != MaxDocumentBytes+1 {
		t.Errorf("PrepareFill of 128 MiB + 1 carries the bound %+v (%t), want its size over %d (R-CUR-034)", b, ok, MaxDocumentBytes)
	}
	doc := []byte("entries: {}\n")
	_, err = ra.PrepareFill(context.Background(), rc, remoteIndexPath(), "", bytes.NewReader(doc), int64(len(doc)))
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeUpstreamError {
		t.Errorf("PrepareFill of an index without apiVersion = %v, want 502 upstream_error", err)
	}
}

// TestR_HELM_013_TheIndexOfARemote: Quader's index of a remote lists the upstream's versions with relative URLs and their digests,
// without serverInfo; an archive filled from the upstream becomes the chart's version (its package row and the archive's properties)
// and the index states the stored archive's digest; a version the upstream dropped stays listed while the remote holds it (R-REPO-029);
// an entry without a digest states none. Unit, archives of a few hundred bytes.
func TestR_HELM_013_TheIndexOfARemote(t *testing.T) {
	ctx := context.Background()
	es := kitEntries()
	up := kitRemote(es)
	h := remoteHost(up)
	if err := h.FillUpstream(ctx, fileIndex); err != nil {
		t.Fatal(err)
	}
	r, doc := getIndex(t, h)
	if r.Code != http.StatusOK || doc.ServerInfo.ContextPath != "" || !slices.Equal(entryVersions(doc, kitChart), []string{kitRefused, kitKept}) {
		t.Fatalf("the index answered %d with %v, want both versions of %s and no serverInfo:\n%s", r.Code, doc.Entries, kitChart, r.Body)
	}
	e := doc.Entries[kitChart][0]
	if want := hex.EncodeToString(sumOf(es[0].archive)); e.Digest != want || !slices.Equal(e.URLs, []string{ArchivePath(kitChart, kitRefused)}) {
		t.Errorf("the entry of %s is %+v, want the relative URL and the upstream's digest", kitRefused, e)
	}
	// The archive is fetched and stored: its version joins the chart's.
	if _, err := h.Fill(ctx, formats.Path{Path: ArchivePath(kitChart, kitRefused)}, mediaArchive, es[0].archive, nil); err != nil {
		t.Fatalf("the fill of an archive: %v", err)
	}
	vs, _, err := h.Packages().Versions(ctx, h.Ref(), kitChart)
	if err != nil || len(vs) != 1 || vs[0].Version != kitRefused {
		t.Fatalf("the chart's versions after the fill: %+v %v, want %s", vs, err, kitRefused)
	}
	// The upstream drops the version the remote holds, and lists one without a digest.
	nodigest := upstreamIndex(es[1:]...)
	nodigest = []byte(strings.Replace(string(nodigest), "    digest: "+hex.EncodeToString(sumOf(es[2].archive))+"\n", "", 1))
	fill(t, h, nodigest, time.Now(), time.Time{})
	_, doc = getIndex(t, h)
	if got := entryVersions(doc, kitChart); !slices.Equal(got, []string{kitRefused, kitKept}) {
		t.Errorf("the index after the upstream dropped %s lists %v, want it still while the remote holds it", kitRefused, got)
	}
	if d := doc.Entries[kitOther][0].Digest; d != "" {
		t.Errorf("an entry without a digest states %q, want none", d)
	}
}

// fillNoting is a remote engine that records, for each fetch of the index, whether it decides the populate check anywhere in the
// repository (formats.Request.WithRepositoryFill).
type fillNoting struct {
	formats.RemoteFetcher
	anywhere []bool
}

func (f *fillNoting) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	f.anywhere = append(f.anywhere, rq.RepositoryFill())
	return f.RemoteFetcher.Metadata(ctx, rq, p, variant)
}

// TestR_HELM_013_AReaderOfSomeChartsReadsTheRemotesIndexOfThose: a caller whose grants name podinfo reads the remote's index with
// podinfo's versions and nothing of redis, and its fetch of the upstream's index asks the populate check anywhere in the remote, since its
// grants name no index; a reader of the whole remote fetches as before, at the index's path (Q-HELM-43). Unit, indexes of about 1 KB.
func TestR_HELM_013_AReaderOfSomeChartsReadsTheRemotesIndexOfThose(t *testing.T) {
	es := kitEntries()
	up := &fillNoting{RemoteFetcher: kitRemote(es)}
	shape, onlyChart := formats.ReadAll, false
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote, o.Resolver = formats.Remote, kitUpstream, up, shapeResolver{shape: &shape}
	o.Allow = func(tg formats.Target) error {
		if onlyChart && tg.Package != kitChart && (tg.Package != "" || tg.Path != "") && slices.Contains(tg.Actions, formats.ActionRead) {
			return errs.E(errs.NotFound, errs.CodeNotFound, "The caller may not read the chart.")
		}
		return nil
	}
	h := formattest.NewHost(New(), o)
	fill(t, h, upstreamIndex(es...), time.Now(), time.Time{})
	if r, doc := getIndex(t, h); r.Code != http.StatusOK || len(doc.Entries[kitOther]) == 0 {
		t.Fatalf("the whole index: %d %s", r.Code, r.Body)
	}
	shape, onlyChart = formats.ReadRows, true
	r, doc := getIndex(t, h)
	if r.Code != http.StatusOK || len(doc.Entries) != 1 || len(doc.Entries[kitChart]) != 2 || strings.Contains(r.Body.String(), kitOther) {
		t.Fatalf("the index of a reader of %s: %d %s", kitChart, r.Code, r.Body)
	}
	if !slices.Equal(up.anywhere, []bool{false, true}) {
		t.Errorf("the fetches of the index decided the populate check anywhere: %v, want [false true]", up.anywhere)
	}
}

func sumOf(b []byte) []byte {
	s := sha256.Sum256(b)
	return s[:]
}

// TestR_HELM_013_AnArchiveIsHeldToItsEntry: before an archive is fetched the engine is handed its entry's digest, a `.prov` none; a
// version the index does not list, or lists under another spelling, is 404; an archive the remote holds is served as stored. Unit.
func TestR_HELM_013_AnArchiveIsHeldToItsEntry(t *testing.T) {
	ctx := context.Background()
	es := kitEntries()
	h := remoteHost(kitRemote(es))
	if err := h.FillUpstream(ctx, fileIndex); err != nil {
		t.Fatal(err)
	}
	ra := h.Format().Remote()
	before := func(p string) (formats.Digests, error) {
		rq, err := h.NewRequest(ctx, http.MethodGet, p, nil)
		if err != nil {
			t.Fatal(err)
		}
		return ra.BeforeArtifact(ctx, h, rq, formats.Path{Path: p})
	}
	if d, err := before(ArchivePath(kitChart, kitKept)); err != nil || !bytes.Equal(d.SHA256, sumOf(es[1].archive)) {
		t.Errorf("BeforeArtifact of a listed archive = %x %v, want its entry's digest", d.SHA256, err)
	}
	if d, err := before(ArchivePath(kitChart, kitKept) + suffixProvenance); err != nil || d.SHA256 != nil {
		t.Errorf("BeforeArtifact of a listed .prov = %x %v, want no digest", d.SHA256, err)
	}
	for _, p := range []string{ArchivePath(kitChart, "3.0.0"), ArchivePath(kitChart, "v1.2.0")} {
		if _, err := before(p); errs.KindOf(err) != errs.NotFound {
			t.Errorf("BeforeArtifact of %s = %v, want 404", p, err)
		}
	}
}

// TestR_API_086_ARemotesFillWritesTheRowsOfWhoItDependsOn: the archive a remote stores gives its new version the runtime and the
// dependencies its index entry declares, handed to the port's PutVersionFacts in the fill's commit as an upload's are (R-HELM-022), so
// that "Used by" and the filter dependsOn read a remote's chart at once rather than after the task describe's next run. Unit, an index
// of one entry and an archive of a few hundred bytes.
func TestR_API_086_ARemotesFillWritesTheRowsOfWhoItDependsOn(t *testing.T) {
	ctx := context.Background()
	e := upstreamEntry{kitChart, kitKept, chartOf(kitChart, kitKept, "deps")}
	up := kitRemote([]upstreamEntry{e})
	up.Docs[fileIndex] = []byte(strings.Replace(string(upstreamIndex(e)), "    description: A chart of the kit\n",
		"    description: A chart of the kit\n    kubeVersion: \">=1.25.0-0\"\n    dependencies:\n    - name: redis\n      version: ^17.0.0\n"+
			"      repository: https://charts.kit.test/\n", 1))
	h := remoteHost(up)
	if err := h.FillUpstream(ctx, fileIndex); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Fill(ctx, formats.Path{Path: ArchivePath(kitChart, kitKept)}, mediaArchive, e.archive, nil); err != nil {
		t.Fatalf("the fill of an archive: %v", err)
	}
	vs, _, err := h.Packages().Versions(ctx, h.Ref(), kitChart)
	if err != nil || len(vs) != 1 {
		t.Fatalf("the chart's versions after the fill: %+v %v", vs, err)
	}
	tw := twinOf(h)
	tw.mu.Lock()
	facts, ok := tw.facts.charts[int64(vs[0].ID)]
	tw.mu.Unlock()
	var m chart.Metadata
	if !ok || json.Unmarshal(facts, &m) != nil {
		t.Fatalf("the fill handed no facts of version %d to PutVersionFacts", vs[0].ID)
	}
	if m.KubeVersion != ">=1.25.0-0" || len(m.Dependencies) != 1 || m.Dependencies[0].Name != "redis" || m.Dependencies[0].Version != "^17.0.0" {
		t.Errorf("PutVersionFacts got %s, want the entry's kubeVersion and its dependency redis ^17.0.0", facts)
	}
}

// readingHost is a Host that refuses to decide while the port hands over rows: the decision may read the claims from the database, and the
// rows' transaction holds a connection.
type readingHost struct {
	formats.Host
	st *vstore
}

var errDecidedWhileReading = errors.New("a decision was prepared while the rows are read")

func (h readingHost) PathsAllowed(ctx context.Context, rq *formats.Request, a formats.Action, paths []string) ([]bool, error) {
	if h.st.reading {
		return nil, errDecidedWhileReading
	}
	return h.Host.PathsAllowed(ctx, rq, a, paths)
}

func (h readingHost) PathsDecision(ctx context.Context, rq *formats.Request, a formats.Action) (func(paths []string) ([]bool, error), error) {
	if h.st.reading {
		return nil, errDecidedWhileReading
	}
	return h.Host.PathsDecision(ctx, rq, a)
}

// claimingHost is a Host of a remote whose charts named claimed a global claim keeps away, as the claims are at the call.
type claimingHost struct {
	formats.Host
	claimed *string
}

func (h claimingHost) PathsDecision(ctx context.Context, rq *formats.Request, a formats.Action) (func(paths []string) ([]bool, error), error) {
	decide, err := h.Host.PathsDecision(ctx, rq, a)
	if err != nil {
		return nil, err
	}
	name := *h.claimed
	return func(paths []string) ([]bool, error) {
		out, err := decide(paths)
		for i, p := range paths {
			out[i] = out[i] && New().Classify(formats.Path{Path: p}).Package != name
		}
		return out, err
	}, nil
}

func (h claimingHost) PathsAllowed(ctx context.Context, rq *formats.Request, a formats.Action, paths []string) ([]bool, error) {
	decide, err := h.PathsDecision(ctx, rq, a)
	if err != nil {
		return nil, err
	}
	return decide(paths)
}

// TestR_REPO_023_ARemotesKeptIndexFollowsAClaimSetByHand: a claim set by hand raises no revision of the remote, and still a chart it covers
// is gone from the index at the next request and a validator from before it is answered with the new index; unchanged claims keep the 304,
// and the claim's end brings the chart and the first validator back. The validator of an index without a chart is one of the installation's
// key, so it tells nobody which chart that is. Unit, two rows.
func TestR_REPO_023_ARemotesKeptIndexFollowsAClaimSetByHand(t *testing.T) {
	st := &vstore{listed: map[int64][]rows.IndexRow{}, revs: map[int64]int64{}}
	o := hostOptions()
	key := &vresolver{}
	o.Class, o.RemoteURL, o.Data, o.Remote, o.Resolver = formats.Remote, kitUpstream, st, vfetcher{}, key
	h := formattest.NewHost(New(), o)
	st.listed[h.Ref().ID] = []rows.IndexRow{vrowOf("internal", "1.0.0", "c"), vrowOf("public", "1.0.0", "c")}
	claimed := ""
	get := func(validator string) *formattest.Response {
		t.Helper()
		rq, err := h.NewRequest(t.Context(), http.MethodGet, fileIndex, nil)
		if err != nil {
			t.Fatal(err)
		}
		if validator != "" {
			rq.Header.Set("If-None-Match", validator)
		}
		rq.Host = claimingHost{Host: h, claimed: &claimed}
		return h.ServeRequest(rq, false)
	}
	lists := func(r *formattest.Response, want ...string) {
		t.Helper()
		got, _ := indexVersions(t, r)
		if names := slices.Sorted(maps.Keys(got)); !slices.Equal(names, want) {
			t.Errorf("the index lists %q, want %q", names, want)
		}
	}
	first := get("")
	lists(first, "internal", "public")
	before := first.Header().Get("ETag")
	queries := st.queries
	if r := get(before); r.Code != http.StatusNotModified || st.queries != queries+1 {
		t.Errorf("unchanged: %d after %d queries, want 304 after the revision's alone", r.Code, st.queries-queries)
	}

	claimed = "internal"
	after := get(before)
	lists(after, "public")
	if r := get(after.Header().Get("ETag")); r.Code != http.StatusNotModified {
		t.Errorf("the index without the claimed chart, unchanged: %d, want 304", r.Code)
	}
	// The validator of an index that leaves charts out is made with the installation's key; without one the index is kept for no one.
	for _, other := range []vresolver{{seals: "another key"}, {unsealed: true}} {
		key.seals, key.unsealed = other.seals, other.unsealed
		r := get(after.Header().Get("ETag"))
		lists(r, "public")
		if again := get(r.Header().Get("ETag")); again.Code != http.StatusNotModified {
			t.Errorf("under the key %q, unsealed %v, unchanged: %d, want 304", other.seals, other.unsealed, again.Code)
		}
	}
	key.seals, key.unsealed = "", false

	claimed = ""
	lists(get(after.Header().Get("ETag")), "internal", "public")
	if r := get(before); r.Code != http.StatusNotModified {
		t.Errorf("after the claim's end the first validator: %d, want 304", r.Code)
	}
}

// TestR_HELM_006_TheIndexOfARemoteWaitsForNoSecondConnection: an index of more charts than one batch prepares its decision before it reads
// the rows, so the rendering waits for no second connection while it holds one. Unit, 513 rows of about 150 bytes; milliseconds.
func TestR_HELM_006_TheIndexOfARemoteWaitsForNoSecondConnection(t *testing.T) {
	const charts = filterBatch + 1
	st := &vstore{listed: map[int64][]rows.IndexRow{}, revs: map[int64]int64{}}
	o := hostOptions()
	o.Class, o.RemoteURL, o.Data, o.Remote, o.Resolver = formats.Remote, kitUpstream, st, vfetcher{}, &vresolver{}
	h := formattest.NewHost(New(), o)
	for i := range charts {
		st.listed[h.Ref().ID] = append(st.listed[h.Ref().ID], vrowOf(fmt.Sprintf("chart-%03d", i), "1.0.0", "c"))
	}
	rq, err := h.NewRequest(t.Context(), http.MethodGet, fileIndex, nil)
	if err != nil {
		t.Fatal(err)
	}
	rq.Host = readingHost{Host: h, st: st}
	r := h.ServeRequest(rq, false)
	if got, _ := indexVersions(t, r); len(got) != charts {
		t.Errorf("the index lists %d charts, want %d", len(got), charts)
	}
}
