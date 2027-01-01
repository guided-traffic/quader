package conan

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// cannedUpstream answers the recipe search by the URL the format sends and counts the requests; every other address is 404.
type cannedUpstream struct {
	base    *url.URL
	answers map[string]*discover.Response
	asked   []string
}

var _ discover.Upstream = (*cannedUpstream)(nil)

func (u *cannedUpstream) Base() *url.URL            { return u.base }
func (u *cannedUpstream) Settings() json.RawMessage { return nil }

func (u *cannedUpstream) Get(_ context.Context, target *url.URL, _ string, _ int64) (*discover.Response, error) {
	u.asked = append(u.asked, target.String())
	if a, ok := u.answers[target.String()]; ok {
		return a, nil
	}
	return &discover.Response{Status: http.StatusNotFound, Header: http.Header{}}, nil
}

func (u *cannedUpstream) Document(context.Context, string, string) ([]byte, bool, error) {
	return nil, false, nil
}

func (u *cannedUpstream) Artifact(context.Context, string, int64) ([]byte, bool, error) {
	return nil, false, nil
}

// TestR_CONAN_020_TheSearchNamesEachPackageOnceTheExactNameFirst: the search of a part of a name asks the recipe search for *<text>* once,
// in lower case, and answers each name once with its newest version by Conan's order, the name the text spells first and then by name,
// the total known; a text with a character no name has finds nothing and asks nobody; a remote without the search is unavailable
// (Q-CONAN-59). Unit, a fake upstream, answers of a few hundred bytes.
func TestR_CONAN_020_TheSearchNamesEachPackageOnceTheExactNameFirst(t *testing.T) {
	base, _ := url.Parse("https://conan.example.com/")
	ok := func(refs ...string) *discover.Response {
		return &discover.Response{Status: http.StatusOK, Header: http.Header{"Content-Type": {mediaJSON}}, Body: conantest.ResultsJSON(refs...)}
	}
	// ConanCenter answers the references of every name that holds the text, zlib-ng before zlib [V-live 2026-12-20].
	u := &cannedUpstream{base: base, answers: map[string]*discover.Response{
		"https://conan.example.com/v2/conans/search?q=%2Azlib%2A": ok("minizip-ng/4.0.7", "zlib-ng/2.2.4", "zlib/1.2.13", "zlib/1.3.1",
			"zlib/1.3", "zlib-ng/2.1.6"),
	}}
	page, err := (remoteAdapter{}).Search(context.Background(), u, discover.SearchQuery{Text: " ZLib ", Limit: 10})
	want := []discover.Hit{{Name: "zlib", Latest: "1.3.1"}, {Name: "minizip-ng", Latest: "4.0.7"}, {Name: "zlib-ng", Latest: "2.2.4"}}
	if err != nil || !page.Done || page.Truncated || page.Total != 3 || len(page.Hits) != len(want) {
		t.Fatalf("the search of zlib: %+v %v", page, err)
	}
	for i, h := range want {
		if page.Hits[i].Name != h.Name || page.Hits[i].Latest != h.Latest {
			t.Errorf("hit %d: %+v, want %+v", i, page.Hits[i], h)
		}
	}
	if len(u.asked) != 1 {
		t.Errorf("the search asked %v, want one request", u.asked)
	}
	for _, text := range []string{"zlib/1.3.1", "z*", "zlib?", ""} {
		u.asked = nil
		if page, err := (remoteAdapter{}).Search(context.Background(), u, discover.SearchQuery{Text: text, Limit: 10}); err != nil || !page.Done || len(page.Hits) != 0 || len(u.asked) != 0 {
			t.Errorf("the search of %q: %+v %v, asked %v; want no hit and no request", text, page, err, u.asked)
		}
	}
	var unavailable *discover.UnavailableError
	if _, err := (remoteAdapter{}).Search(context.Background(), u, discover.SearchQuery{Text: "boost", Limit: 10}); !errors.As(err, &unavailable) {
		t.Errorf("a remote whose search answers 404: %v, want the search unavailable", err)
	}
}

// TestR_CONAN_020_TheShadowingCheckReadsTheSearchOfTheName: the document that stands for a package is asked as the recipe search of its
// name; the name is served when the answer holds a reference of it, not served for an answer without one (ConanCenter's 200 for a name
// it does not have) and for 404, and undetermined for any other status, a cut body and an answer that is no search's (Q-CONAN-62). Unit,
// answers of a few dozen bytes.
func TestR_CONAN_020_TheShadowingCheckReadsTheSearchOfTheName(t *testing.T) {
	base, _ := url.Parse("https://conan.example.com/")
	rc := formats.RemoteContext{Upstream: base}
	doc, _ := (&Format{}).PackageDocumentPath("zlib")
	probe, maxBody, ok := (remoteAdapter{}).ShadowProbe(rc, doc)
	if !ok || probe != doc || maxBody != maxAnswerBytes {
		t.Fatalf("ShadowProbe(%s): %v %d %v", doc.Path, probe, maxBody, ok)
	}
	req, err := (remoteAdapter{}).UpstreamRequest(context.Background(), rc, probe, "")
	if err != nil || req.URL.String() != "https://conan.example.com/v2/conans/search?q=zlib%2F%2A" {
		t.Fatalf("the probe's request: %v %v", req, err)
	}
	if _, _, ok := (remoteAdapter{}).ShadowProbe(rc, formats.Path{Path: pathSearch}); ok {
		t.Error("the search of every name is a probe")
	}
	cases := []struct {
		name   string
		status int
		body   []byte
		cut    bool
		want   formats.ShadowVerdict
	}{
		{"a reference of the name", http.StatusOK, conantest.ResultsJSON("zlib-ng/2.2.4", "zlib/1.3.1"), false, formats.ShadowServed},
		{"no result", http.StatusOK, []byte(`{"results":[]}`), false, formats.ShadowNotServed},
		{"another name's references", http.StatusOK, conantest.ResultsJSON("zlib-ng/2.2.4"), false, formats.ShadowNotServed},
		{"a 404", http.StatusNotFound, nil, false, formats.ShadowNotServed},
		{"a cut answer", http.StatusOK, conantest.ResultsJSON("zlib/1.3.1"), true, formats.ShadowUndetermined},
		{"a web page", http.StatusOK, []byte("<!DOCTYPE html><html></html>"), false, formats.ShadowUndetermined},
		{"a refusal", http.StatusUnauthorized, nil, false, formats.ShadowUndetermined},
		{"a server's failure", http.StatusBadGateway, nil, false, formats.ShadowUndetermined},
	}
	for _, c := range cases {
		if got := (remoteAdapter{}).ReadShadowProbe(rc, probe, c.status, c.body, c.cut); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// TestR_CONAN_020_AShadowingCheckPastTheBoundIsServedOrUndetermined: of an answer that lists more references than Quader reads, a reference
// of the name among those read says that the name is served, and none among them leaves the check undetermined (Q-CONAN-34970). The bound
// is lowered to two references. Unit, answers of a few dozen bytes.
func TestR_CONAN_020_AShadowingCheckPastTheBoundIsServedOrUndetermined(t *testing.T) {
	lowered(t, &maxAnswerEntries, 2)
	doc, _ := (&Format{}).PackageDocumentPath("zlib")
	for _, c := range []struct {
		name string
		body []byte
		want formats.ShadowVerdict
	}{
		{"the name's reference past the bound", conantest.ResultsJSON("zlib-ng/2.2.4", "zlib-ng/2.2.5", "zlib/1.3.1"), formats.ShadowUndetermined},
		{"the name's reference among those read", conantest.ResultsJSON("zlib/1.3.1", "zstd/1.5.6", "zstd/1.5.7"), formats.ShadowServed},
		{"another name's references, at the bound", conantest.ResultsJSON("zlib-ng/2.2.4", "zlib-ng/2.2.5"), formats.ShadowNotServed},
	} {
		if got := (remoteAdapter{}).ReadShadowProbe(formats.RemoteContext{}, doc, http.StatusOK, c.body, false); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// planAsks records the documents a plan reads; the upstream has none.
type planAsks struct {
	*cannedUpstream
	docs []string
}

func (u *planAsks) Document(_ context.Context, path, _ string) ([]byte, bool, error) {
	u.docs = append(u.docs, path)
	return nil, false, nil
}

// TestR_CONAN_019_AMirrorPlanReadsEachVersionOnce: a version the upstream's search answers more than once is planned once, newest first,
// and the references of another name are left out. Unit, a fake upstream, bytes.
func TestR_CONAN_019_AMirrorPlanReadsEachVersionOnce(t *testing.T) {
	base, _ := url.Parse("https://conan.example.com/")
	u := &planAsks{cannedUpstream: &cannedUpstream{base: base, answers: map[string]*discover.Response{
		"https://conan.example.com/v2/conans/search?q=zlib%2F%2A": {
			Status: http.StatusOK, Header: http.Header{"Content-Type": {mediaJSON}},
			Body: conantest.ResultsJSON("zlib/1.2.13", "zlib/1.3.1", "zlib-ng/2.2.4", "zlib/1.2.13", "zlib/1.3.1"),
		},
	}}}
	plan, err := (remoteAdapter{}).MirrorPlan(context.Background(), u, "zlib")
	if err != nil || len(plan.Items) != 0 {
		t.Fatalf("%+v %v", plan, err)
	}
	if len(u.docs) != 2 || !strings.Contains(u.docs[0], "/1.3.1/") || !strings.Contains(u.docs[1], "/1.2.13/") {
		t.Errorf("read %v, want the latest revision of 1.3.1 and of 1.2.13, once each", u.docs)
	}
}
