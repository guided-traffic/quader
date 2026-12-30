package npm

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/npm/document"
	"github.com/guided-traffic/quader/internal/formats/npm/merge"
	"github.com/guided-traffic/quader/internal/formats/npm/name"
	"github.com/guided-traffic/quader/internal/formats/npm/npmtest"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// asked answers a request whose caller is told who uploaded, or is not (formats.Request.Uploaders).
func asked(t *testing.T, h *formattest.Host, uploaders bool, path string, hdr ...string) *formattest.Response {
	t.Helper()
	rq, err := h.NewRequest(context.Background(), http.MethodGet, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	rq.Uploaders = uploaders
	for i := 0; i+1 < len(hdr); i += 2 {
		rq.Header.Set(hdr[i], hdr[i+1])
	}
	return h.ServeRequest(rq, false)
}

// TestR_NPM_010_ALocalVersionsPublisherIsForInternalCallersOnly: `_npmUser` of a version and `maintainers` of the package name the
// account that published to a local repository, so they stand in the full document, the version's document and the document read for a
// write only for a caller who is told who uploaded (signatures.md Q-SIG-2240, Q-NPM-1830). The rest of the document is the same, and the
// validator and the rendition carry the answer (R-NPM-013); the abbreviated document carries neither member and is one for everybody.
// Unit, milliseconds, one tarball of bytes.
func TestR_NPM_010_ALocalVersionsPublisherIsForInternalCallersOnly(t *testing.T) {
	rf := newRepo(t)
	rf.publish("@acme/ui", "1.0.0", map[string]any{"description": "Acme UI kit"})
	manifestOf := func(doc map[string]any) map[string]any {
		if vs, ok := doc["versions"].(map[string]any); ok {
			return vs["1.0.0"].(map[string]any)
		}
		return doc
	}
	for _, path := range []string{"@acme%2fui", "@acme/ui/1.0.0", "@acme%2fui?write=true"} {
		// The inside answer is rendered first, so that a shared rendition would show in the outside one, and is asked for once more after.
		inside, outside, again := asked(t, rf.h, true, path), asked(t, rf.h, false, path), asked(t, rf.h, true, path)
		in, out := jsonOf(t, inside), jsonOf(t, outside)
		if manifestOf(in)["_npmUser"] == nil || manifestOf(jsonOf(t, again))["_npmUser"] == nil {
			t.Errorf("%s: a caller of the company is not told who published: %v", path, in)
		}
		if strings.Contains(outside.Body.String(), "alice") || manifestOf(out)["_npmUser"] != nil || out["maintainers"] != nil {
			t.Errorf("%s: a caller from outside reads the publisher: %s", path, outside.Body.String())
		}
		if manifestOf(out)["description"] != "Acme UI kit" || manifestOf(out)["dist"] == nil {
			t.Errorf("%s: the rest of the manifest changed: %v", path, out)
		}
		etag := inside.Header().Get("ETag")
		if strings.HasSuffix(path, "write=true") {
			continue // never validated
		}
		if etag == "" || outside.Header().Get("ETag") == etag {
			t.Errorf("%s: the validator does not carry the answer: %q", path, etag)
		}
		if r := asked(t, rf.h, false, path, "If-None-Match", etag); r.Code != http.StatusOK {
			t.Errorf("%s: the validator of the document with the names answers %d to a caller from outside", path, r.Code)
		}
	}
	accept := []string{"Accept", document.Abbreviated.ContentType()}
	in, out := asked(t, rf.h, true, "@acme%2fui", accept...), asked(t, rf.h, false, "@acme%2fui", accept...)
	if in.Body.String() != out.Body.String() || in.Header().Get("ETag") != out.Header().Get("ETag") || strings.Contains(in.Body.String(), "alice") {
		t.Errorf("the abbreviated document differs or names the publisher: %s and %s", in.Body, out.Body)
	}
}

// mergedOf merges a local member's document, whose 1.0.0 alice published, with a remote member's, whose 2.0.0 the upstream says lea
// published. latest is the version the remote's or the local member's tag names.
func mergedOf(t *testing.T, latest string) []byte {
	t.Helper()
	entry := func(v, by string) map[string]any {
		return map[string]any{"name": "left-pad", "version": v, "_npmUser": map[string]any{"name": by}, "dist": map[string]any{"integrity": "sha512-" + v}}
	}
	doc := func(v, by string) []byte {
		d := map[string]any{
			"_id": "left-pad", "name": "left-pad", "versions": map[string]any{v: entry(v, by)}, "maintainers": []any{map[string]any{"name": by}},
			"dist-tags": map[string]any{"rel-" + v: v}, "time": map[string]any{v: "2026-12-01T00:00:00.000Z"},
		}
		if v == latest {
			d["dist-tags"].(map[string]any)["latest"] = v
		}
		b, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	res, err := merge.Do([]merge.Part{
		{Member: "acme/npm-local", Tier: merge.TierLocal, Position: 0, Doc: doc("1.0.0", "alice")},
		{Member: "acme/npm-remote", Tier: merge.TierRemote, Position: 1, Doc: doc("2.0.0", "lea")},
	}, merge.Options{Name: "left-pad"})
	if err != nil {
		t.Fatal(err)
	}
	return res.Doc
}

// TestR_NPM_030_AMergedDocumentNamesNoPublisherOfALocalMemberOutside: the merged document is cached once for every caller, so the names
// of a local member's versions are taken out of the answer (Q-NPM-1832): of the versions it supplies, and `maintainers` where it supplies
// latest. A remote member's version keeps the upstream's publisher (R-NPM-027), what the merge notes about its members is in no answer,
// and a filter of the endpoint counts the publishers of what is left. A merged document without the note names no publisher outside.
// Unit, microseconds.
func TestR_NPM_030_AMergedDocumentNamesNoPublisherOfALocalMemberOutside(t *testing.T) {
	n, err := name.Parse("left-pad")
	if err != nil {
		t.Fatal(err)
	}
	noted := func(latest string) []byte { return mergedOf(t, latest) }
	bare := func(latest string) []byte {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(mergedOf(t, latest), &m); err != nil {
			t.Fatal(err)
		}
		delete(m, merge.LocalNamesKey)
		b, _ := json.Marshal(m)
		return b
	}
	for _, c := range []struct {
		what      string
		doc       []byte
		uploaders bool
		view      formats.ExposureView
		names     string // the names the answer holds, of the version 1.0.0, the version 2.0.0 and the maintainers
	}{
		{"inside, latest is the remote's", noted("2.0.0"), true, nil, "alice lea lea"},
		{"outside, latest is the remote's", noted("2.0.0"), false, nil, "- lea lea"},
		{"inside, latest is the local member's", noted("1.0.0"), true, nil, "alice lea alice"},
		{"outside, latest is the local member's", noted("1.0.0"), false, nil, "- lea -"},
		{"inside, through an endpoint that filters", noted("2.0.0"), true, allowsAll{}, "alice lea alice,lea"},
		{"outside, through an endpoint that filters", noted("2.0.0"), false, allowsAll{}, "- lea lea"},
		{"outside, a merge without the note", bare("2.0.0"), false, nil, "- - -"},
	} {
		r := builtRepo(t, "npm-all", repository.Virtual, "npm", `{}`)
		rq := &formats.Request{Repo: &r, Uploaders: c.uploaders, Endpoint: formats.EndpointFacts{Rules: c.view != nil, Exposure: c.view}}
		p, err := New().exposedDocument(context.Background(), rq, n, c.doc, "https://quader.example.com/left-pad/-/", "")
		if err != nil {
			t.Fatalf("%s: %v", c.what, err)
		}
		body, err := p.Full("left-pad", "https://quader.example.com/left-pad/-/", "")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(body), merge.LocalNamesKey) {
			t.Errorf("%s: the answer holds the merge's own note: %s", c.what, body)
		}
		if got := namesIn(t, body); got != c.names {
			t.Errorf("%s: the document names %q, want %q", c.what, got, c.names)
		}
	}
}

// allowsAll is an endpoint's view that hides nothing, so that the document is filtered and rendered again.
type allowsAll struct{}

func (allowsAll) Package(string) bool             { return true }
func (allowsAll) Version(string, string) bool     { return true }
func (allowsAll) Tag(string, string, string) bool { return true }

// namesIn lists the publishers of 1.0.0 and 2.0.0 and the maintainers a document names, "-" for none.
func namesIn(t *testing.T, body []byte) string {
	t.Helper()
	type user struct{ Name string }
	var d struct {
		Versions map[string]struct {
			User user `json:"_npmUser"`
		}
		Maintainers []user
	}
	if err := json.Unmarshal(body, &d); err != nil {
		t.Fatal(err)
	}
	or := func(s string) string {
		if s == "" {
			return "-"
		}
		return s
	}
	var ms []string
	for _, m := range d.Maintainers {
		ms = append(ms, m.Name)
	}
	return or(d.Versions["1.0.0"].User.Name) + " " + or(d.Versions["2.0.0"].User.Name) + " " + or(strings.Join(ms, ","))
}

// TestR_NPM_037_ALocalHitNamesItsPublisherToInternalCallersOnly: a hit from a local repository carries no publisher and no maintainers for
// a caller who is not told who uploaded (Q-NPM-1830), `maintainers` staying a list, which npm reads on every hit; a remote's hit keeps the
// upstream's. Unit, microseconds.
func TestR_NPM_037_ALocalHitNamesItsPublisherToInternalCallersOnly(t *testing.T) {
	hit := func(name, by string) rows.SearchHit {
		return rows.SearchHit{Name: name, Version: "1.0.0", Publisher: by, Maintainers: []string{by}}
	}
	st := hitsStore{Store: npmtest.New(), local: hit("ui", "alice"), remote: hit("left-pad", "lea")}
	for _, c := range []struct {
		uploaders bool
		want      string
	}{{true, "alice [alice] | bob [bob] | lea [lea]"}, {false, " [] |  [] | lea [lea]"}} {
		moved := hit("kit", "bob")
		s := &searchRun{rq: &formats.Request{Uploaders: c.uploaders}, st: st, members: []searchMember{
			{ref: formats.RepoRef{ID: 1, Class: formats.Local}}, {ref: formats.RepoRef{ID: 2, Class: formats.Remote}, remote: true},
		}}
		got, err := s.hits(context.Background(), []candidate{{name: "ui", version: "1.0.0"}, {name: "kit", version: "1.0.0", moved: &moved}, {member: 1, name: "left-pad", version: "1.0.0"}})
		if err != nil || len(got) != 3 {
			t.Fatalf("%v, %v", got, err)
		}
		var said []string
		for _, h := range got {
			said = append(said, h.Publisher+" ["+strings.Join(h.Maintainers, ",")+"]")
		}
		if s := strings.Join(said, " | "); s != c.want {
			t.Errorf("told who uploaded: %v: %q, want %q", c.uploaders, s, c.want)
		}
		b, _ := json.Marshal(renderSearch(func(string) string { return "" }, got, 3, time.Now())) //nolint:errcheck // a struct of plain values
		if !c.uploaders && strings.Count(string(b), `"maintainers":[]`) != 2 {
			t.Errorf("npm reads maintainers on every hit: %s", b)
		}
	}
}

// TestR_EP_018_ASearchLinksNoProjectOfAMemberOnAnEndpointWithRules: on an endpoint with rules every hit of a search links its page in the
// project of the addressed repository, whichever member supplied it, so no link tells which hit came from a member of another project; on
// any other endpoint the link is the page in the member's project (Q-NPM-116). Unit, two hits in memory, microseconds.
func TestR_EP_018_ASearchLinksNoProjectOfAMemberOnAnEndpointWithRules(t *testing.T) {
	st := hitsStore{Store: npmtest.New(), local: rows.SearchHit{Name: "ui", Version: "1.0.0"}, remote: rows.SearchHit{Name: "left-pad", Version: "1.3.0"}}
	for ruled, want := range map[bool][]string{
		true:  {"projects/web/packages/npm/ui", "projects/web/packages/npm/left-pad"},
		false: {"projects/web/packages/npm/ui", "projects/mirrors/packages/npm/left-pad"},
	} {
		rq := &formats.Request{Repo: &repository.Repository{Name: qname.Repo{Project: "web", Key: "npm-all"}, Class: formats.Virtual}, Endpoint: formats.EndpointFacts{Rules: ruled}}
		s := &searchRun{rq: rq, st: st, members: []searchMember{
			{ref: formats.RepoRef{ID: 1, Class: formats.Local, Name: qname.Repo{Project: "web", Key: "npm-local"}}},
			{ref: formats.RepoRef{ID: 2, Class: formats.Remote, Name: qname.Repo{Project: "mirrors", Key: "npmjs"}}, remote: true},
		}}
		hits, err := s.hits(t.Context(), []candidate{{name: "ui", version: "1.0.0"}, {member: 1, name: "left-pad", version: "1.3.0"}})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, o := range renderSearch(func(route string) string { return route }, hits, len(hits), time.Now()).Objects {
			got = append(got, o.Package.Links["npm"])
		}
		if !slices.Equal(got, want) {
			t.Errorf("with rules %v: the hits link %q, want %q", ruled, got, want)
		}
	}
}

// TestR_EP_018_ASearchOrdersEqualHitsByNameOnAnEndpointWithRules: on an endpoint with rules the names of one score stand from A to Z,
// whichever member supplied them; on any other endpoint they stand in the order of the members (Q-NPM-100). Unit, three names in memory,
// microseconds.
func TestR_EP_018_ASearchOrdersEqualHitsByNameOnAnEndpointWithRules(t *testing.T) {
	for ruled, want := range map[bool]string{true: "best alpha zeta", false: "best zeta alpha"} {
		s := &searchRun{rq: &formats.Request{Endpoint: formats.EndpointFacts{Rules: ruled}}}
		kept := []candidate{{name: "zeta", score: 1}, {member: 1, name: "alpha", score: 1}, {member: 1, name: "best", score: 2}}
		s.order(kept)
		var got []string
		for _, c := range kept {
			got = append(got, c.name)
		}
		if g := strings.Join(got, " "); g != want {
			t.Errorf("with rules %v: %q, want %q", ruled, g, want)
		}
	}
}

// hitsStore answers the hits of one local and one remote repository.
type hitsStore struct {
	Store
	local, remote rows.SearchHit
}

func (s hitsStore) SearchHits(_ context.Context, _ int64, remote bool, _ []string) ([]rows.SearchHit, error) {
	if remote {
		return []rows.SearchHit{s.remote}, nil
	}
	return []rows.SearchHit{s.local}, nil
}

// TestR_NPM_039_TheLookupNamesALocalPublisherToInternalCallersOnly: publishedBy of a version a local repository stores is empty for a
// caller who is not told who uploaded (Q-NPM-1830); a cached version's is the upstream's and stays. Unit, microseconds.
func TestR_NPM_039_TheLookupNamesALocalPublisherToInternalCallersOnly(t *testing.T) {
	for _, c := range []struct {
		class     formats.Class
		uploaders bool
		want      string
	}{{formats.Local, true, "alice"}, {formats.Local, false, ""}, {formats.Remote, true, "alice"}, {formats.Remote, false, "alice"}} {
		twin := npmtest.New()
		twin.SetStored("ui", "1.2.0", storedOf(7, "bytes", "alice"))
		h := formattest.NewHost(New(), formattest.HostOptions{Class: c.class, RepoID: 7, Data: twin, Resolver: &lookupResolver{scope: lookupScope{}}})
		rq, err := h.NewRequest(context.Background(), http.MethodGet, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		rq.Uploaders = c.uploaders
		got, err := LookupVersion(context.Background(), rq, "ui", "1.2.0")
		if err != nil || got.PublishedBy != c.want || got.Size != 5 {
			t.Errorf("%s, told who uploaded: %v: %+v, %v, want the publisher %q", c.class, c.uploaders, got, err, c.want)
		}
	}
}

// TestR_API_058_ALocalVersionsPublisherIsLeftOutForAnOutsideCaller: `publisher` of a version's metadata is a name of the company for a
// version of a local repository, so its form for a caller who is not told who uploaded is none (Q-NPM-1830); a remote's is the upstream's.
// Unit, microseconds.
func TestR_API_058_ALocalVersionsPublisherIsLeftOutForAnOutsideCaller(t *testing.T) {
	for _, c := range []struct {
		class formats.Class
		out   bool
	}{{formats.Local, true}, {formats.Remote, false}} {
		data, err := describeDetail(detail(`{"name":"ui","version":"1.0.0","_npmUser":{"name":"alice"}}`, "", nil), c.class, nil)
		if err != nil {
			t.Fatal(err)
		}
		outside, replaced := data.OutsideMetadata["publisher"]
		if data.Metadata["publisher"] != "alice" || replaced != c.out || outside != nil {
			t.Errorf("%s: %v, outside %v", c.class, data.Metadata, data.OutsideMetadata)
		}
	}
}
