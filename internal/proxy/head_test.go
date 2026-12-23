package proxy

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/uploads"
)

// TestR_REPO_025_WhatIsKeptOfAnUpstreamsHeadIsBounded: the entity tag, the media type and the address of an answer as every writer reads
// them (the writers themselves run against the database in test/integration/proxy). Microseconds, a few KiB.
func TestR_REPO_025_WhatIsKeptOfAnUpstreamsHeadIsBounded(t *testing.T) {
	x := func(n int) string { return strings.Repeat("x", n) }
	for name, c := range map[string]struct {
		tag, typ         string
		keptTag, keptTyp string
	}{
		"as sent":                     {`W/"v1"`, "text/html; charset=utf-8", `W/"v1"`, "text/html; charset=utf-8"},
		"a tag of 1 KiB":              {x(1024), "", x(1024), ""},
		"a tag above 1 KiB":           {x(1025), "", "", ""},
		"a tag with a latin-1 byte":   {"\"\xe9\"", "", "", ""},
		"a tag with a blank":          {`"a b"`, "", "", ""},
		"a type of 255 bytes":         {"", "a/" + x(253), "", "a/" + x(253)},
		"a type above 255 bytes":      {"", "a/" + x(254), "", ""},
		"a parameter above 255 bytes": {"", "Text/HTML; a=" + x(300), "", "text/html"},
		"a latin-1 parameter":         {"", "text/html; a=\xe9", "", "text/html"},
		"a latin-1 type":              {"", "text/\xe9", "", ""},
	} {
		h := http.Header{}
		if c.tag != "" {
			h.Set("ETag", c.tag)
		}
		if c.typ != "" {
			h.Set("Content-Type", c.typ)
		}
		dropped := keepHead(&http.Response{Header: h})
		if h.Get("ETag") != c.keptTag || h.Get("Content-Type") != c.keptTyp || dropped != (c.tag != c.keptTag) {
			t.Errorf("%s: kept %.40q and %.40q, dropped %t", name, h.Get("ETag"), h.Get("Content-Type"), dropped)
		}
	}

	f := &fetcher{}
	at := func(path string) string {
		u := &url.URL{Scheme: "https", Host: "cdn.example.com", Path: path}
		return f.finalAddress(&http.Response{Request: &http.Request{URL: u}})
	}
	const host = "https://cdn.example.com"
	if got, whole := at("/"+x(maxKeptAddress-len(host)-1)), host+"/"+x(maxKeptAddress-len(host)-1); got != whole {
		t.Errorf("an address of 8 KiB is kept as %d bytes", len(got))
	}
	if got := at("/" + x(9<<10)); got != host {
		t.Errorf("an address of 9 KiB is kept as %.60q (%d bytes)", got, len(got))
	}
	u := &url.URL{Scheme: "https", Host: "cdn.example.com"}
	for _, s := range []string{host + "/a?\xe9", host + "/\xe9"} {
		if got := keptAddress(s, u); got != host {
			t.Errorf("the address %q is kept as %q", s, got)
		}
	}
	if got := keptAddress("https://bücher.example.com/a?b", u); got != "https://bücher.example.com/a?b" {
		t.Errorf("an address of an international host is kept as %q", got)
	}
}

// TestR_REPO_042_AMalformedParameterDoesNotHideTheMediaType: the type counts whatever its parameters are, so an HTML page in place of a
// tarball is refused and an excerpt is taken of a text. Microseconds.
func TestR_REPO_042_AMalformedParameterDoesNotHideTheMediaType(t *testing.T) {
	rem := testRemote()
	rem.Settings.Integrity = repository.RemoteIntegrity{BlockUnexpectedContentTypes: true}
	f := &fetcher{e: &Engine{o: Options{Config: hsProxyConfig(t)}}, rq: Request{Kind: Artifact, Remote: rem, Path: "a/-/a-1.tgz", Adapter: acceptingAdapter{}}}
	for ct, blocked := range map[string]bool{
		"text/html": true, "text/html; charset": true, "TEXT/HTML;;": true, "text/html; a=1; a=2": true, "text/html; charset=\"utf-8": true,
		"application/octet-stream; charset": false, "": false, "; charset=utf-8": false,
	} {
		if got := f.contentTypeBlocked(&http.Response{Header: http.Header{"Content-Type": {ct}}}); got != blocked {
			t.Errorf("%q: blocked %t, want %t", ct, got, blocked)
		}
	}
	if !binaryMedia("application/gzip; name") || binaryMedia("text/html; charset") || binaryMedia("") {
		t.Error("a malformed parameter decides whether an excerpt is taken")
	}
}

// TestR_STOR_118_AStageIsNotContinuedPastATagThatWasDropped: an answer whose entity tag is above what is kept names no validator, so a
// stage of the file is not continued by it and none is recorded on its date alone. Microseconds.
func TestR_STOR_118_AStageIsNotContinuedPastATagThatWasDropped(t *testing.T) {
	kept := uploads.StageFacts{ETag: `"v1"`}
	f := &fetcher{plain: &http.Request{URL: &url.URL{Scheme: "https", Host: "r.example.com", Path: "/a"}}, rq: Request{Remote: testRemote(), Kind: Artifact}}
	if !f.sameFile(kept, http.Header{}) {
		t.Error("an answer without a tag says that the file changed")
	}
	answer := &http.Response{ContentLength: 5, Request: f.plain, Header: http.Header{
		"Etag": {strings.Repeat("x", 2<<10)}, "Last-Modified": {"Fri, 18 Dec 2026 22:56:06 GMT"}, "Date": {"Sat, 19 Dec 2026 22:56:06 GMT"},
	}}
	f.tagDropped = keepHead(answer)
	if f.sameFile(kept, answer.Header) {
		t.Error("an answer whose tag was dropped is taken for the staged file's")
	}
	if facts := f.stageFacts(answer); facts != nil {
		t.Errorf("a stage would be continued on %+v", facts)
	}
}

// TestR_GENERIC_013_TheAnswerPastAnotherOriginIsBoundedAsAnyOther: what the answer at the other origin says of the file passes keepHead
// before the format reads it. Two loopback listeners, no body; milliseconds.
func TestR_GENERIC_013_TheAnswerPastAnotherOriginIsBoundedAsAnyOther(t *testing.T) {
	there := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header()["Etag"] = []string{"\"\xe9\""}
	}))
	t.Cleanup(there.Close)
	w := newLargeWorld(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, there.URL+"/x", http.StatusFound) })
	cl, err := w.e.o.Clients.For(context.Background(), w.rem.Repo, w.rem.Settings)
	if err != nil {
		t.Fatal(err)
	}
	f := &fetcher{e: w.e, cl: cl, rq: w.artifact("x"), st: &reqState{role: roleLeader}, fl: &flight{done: make(chan struct{})}}
	req, err := http.NewRequestWithContext(outbound.WithRedirectsWithinOrigin(context.Background()), http.MethodHead, cl.Origin().String()+"x", nil)
	if err != nil {
		t.Fatal(err)
	}
	stopped, err := cl.HTTP().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = stopped.Body.Close()
	resp := f.pastOrigin(context.Background(), stopped) //nolint:bodyclose // pastOrigin closed it
	if resp == stopped || resp.StatusCode != http.StatusOK {
		t.Fatalf("the redirect was not followed: %d", resp.StatusCode)
	}
	if tag := resp.Header.Get("ETag"); tag != "" {
		t.Errorf("the answer keeps the tag %q", tag)
	}
}

// TestR_REPO_029_AHeadAboveTheBoundIsQuadersRefusal: an answer whose head is above what the outbound client reads is 502
// upstream_item_too_large, a bound of Quader's own at the step of the request; it is not sent again and does not count toward the
// circuit, as a broken connection does. One loopback listener, 300 KiB of header; milliseconds.
func TestR_REPO_029_AHeadAboveTheBoundIsQuadersRefusal(t *testing.T) {
	asked := 0
	w := newLargeWorld(t, func(w http.ResponseWriter, _ *http.Request) {
		asked++
		w.Header().Set("X-Pad", strings.Repeat("x", 300<<10))
	})
	ctx := WithAttemptLog(context.Background())
	// A document the attempt read before is no answer of this request.
	doc := &url.URL{Scheme: "https", Host: "r.example.com", Path: "/doc"}
	seen := recordAnswer(ctx, http.MethodGet, doc,
		&http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}")), ContentLength: 2}, w.e.now())
	_, _ = io.Copy(io.Discard, seen)
	res, _ := w.e.collapse(ctx, w.artifact("padded"), &reqState{role: roleLeader})
	err := res.err
	ee, ok := errs.As(err)
	if !ok || ee.Code != errs.CodeUpstreamItemTooLarge || ee.Status() != http.StatusBadGateway || !strings.Contains(ee.Detail, "262144 bytes") {
		t.Fatalf("the answer: %v", err)
	}
	if asked != 1 {
		t.Errorf("the upstream was asked %d times", asked)
	}
	f := Describe(ctx, err)
	if f.Class != remotecuration.ClassBound || f.Side != remotecuration.SideQuader || f.Step != remotecuration.StepRequest || f.Status != 0 || f.Received != 0 {
		t.Errorf("the failure: %+v", f)
	}
	if f.Bound == nil || f.Bound.Key != "upstream_head_bytes" || f.Bound.Limit != outbound.MaxResponseHeadBytes || f.Bound.Value <= f.Bound.Limit {
		t.Errorf("the bound: %+v", f.Bound)
	}
	if f.Recourse(false) != remotecuration.RetryRepeats {
		t.Errorf("another attempt %v", f.Recourse(false))
	}
	head, broken := errors.Join(outbound.ErrResponseHeadTooLarge), errors.New("connection error: PROTOCOL_ERROR")
	if retryable(head) || w.e.classifyTransport(w.rem, doc, head, false).count {
		t.Error("the request is sent again, or the circuit counts it")
	}
	if !w.e.classifyTransport(w.rem, doc, broken, false).count {
		t.Error("a broken connection does not count toward the circuit")
	}
}

// TestR_REPO_025_ADocumentAboveTheCachesShareIsNotReadForIt: a document the bytes cache would not take is not read into memory again
// after its fill. A cache of 8 KiB, documents of 1 KiB and 1 KiB and a byte; microseconds.
func TestR_REPO_025_ADocumentAboveTheCachesShareIsNotReadForIt(t *testing.T) {
	w := newLargeWorld(t, func(http.ResponseWriter, *http.Request) {})
	w.e.o.Config.MetadataCacheBytes = config.ByteSize(8 << 10)
	for size, want := range map[int64]int{1 << 10: 1, 1<<10 + 1: 0} {
		opened := 0
		w.e.keepSpooled([32]byte{byte(want)}, size, func() io.ReadSeeker { opened++; return bytes.NewReader(make([]byte, size)) })
		if opened != want {
			t.Errorf("a document of %d bytes was read %d times, want %d", size, opened, want)
		}
		if _, kept := w.e.mdBytes.Get([32]byte{byte(want)}); kept != (want == 1) {
			t.Errorf("a document of %d bytes is kept: %t", size, kept)
		}
	}
}
