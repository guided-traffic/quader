package formathost

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/malware"
	"github.com/guided-traffic/quader/internal/malware/gate"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/enforce"
)

// fillingEngine is a remote engine that stores nothing yet: it answers body from the transfer as the engine does, or ends the begun
// answer (cut), and keeps the request it was given.
type fillingEngine struct {
	getEngine
	body   string
	status int
	cut    bool
	fail   error
	got    proxy.Request
	client *http.Request
}

func (e *fillingEngine) Cached(context.Context, proxy.Request) (items.Item, bool, error) {
	return items.Item{}, false, nil
}

func (e *fillingEngine) Artifact(ctx context.Context, rq proxy.Request, w http.ResponseWriter, r *http.Request) error {
	e.got, e.client = rq, r
	if e.fail != nil {
		return e.fail
	}
	w.WriteHeader(e.status)
	for _, part := range []string{e.body[:len(e.body)/2], e.body[len(e.body)/2:]} {
		_, _ = w.Write([]byte(part))
		if e.cut {
			panic(http.ErrAbortHandler)
		}
	}
	return nil
}

// TestR_STOR_015_AFileTheFormatFetchesForItselfIsNobodysDownload: Artifact hands the engine what records a download, FetchOwn does not, and
// asks with a plain GET of the whole file whatever the client asked; it returns the bytes up to what the format keeps, and an answer
// that is longer, is none or is cut is an error. A file the format only stores is not asked for while it arrives. On a route of metadata it
// is the fetch of an artifact too. Unit, microseconds, a body of ten bytes.
func TestR_STOR_015_AFileTheFormatFetchesForItselfIsNobodysDownload(t *testing.T) {
	const body = "ten bytes!"
	repo := backgroundTestRepo(t, "16", "4")
	setup := func(e *fillingEngine) (*remote, *formats.Request) {
		if e.status == 0 {
			e.status = http.StatusOK
		}
		e.body = body
		h := backgroundTestHost(t, e, byIDReader{repo: repo})
		h.o.Decider, h.o.Formats = &fakeDecider{}, func(string) (formats.Format, bool) { return testformat.New(), true }
		rq := testRequest(formats.Download)
		rq.Repo = &repo
		rq.Method = http.MethodHead
		for _, name := range []string{"Range", "If-Range", "If-None-Match", "If-Match", "If-Modified-Since", "If-Unmodified-Since", "X-Kept"} {
			rq.Header.Set(name, "a")
		}
		ctx, _ := bastionmain.WithAbsence(bastionmain.WithRecognition(rq.Context(), bastionmain.Recognition{Bastion: "partners"}))
		rq.Request = rq.WithContext(ctx)
		h.Begin(rq)
		return &remote{h: h, e: e}, rq
	}
	p := formats.Path{Path: ofFile}

	t.Run("Artifact records, FetchOwn asks the whole file and records nothing", func(t *testing.T) {
		e := &fillingEngine{}
		r, rq := setup(e)
		if err := r.Artifact(rq.Context(), rq, p, formats.Digests{}, &ownBody{h: http.Header{}}); err != nil {
			t.Fatal(err)
		}
		if e.got.Streamed == nil || e.got.Uncounted == nil || e.client != rq.Request {
			t.Fatalf("Artifact: streamed %v, uncounted %v, the client's own request %v; want all", e.got.Streamed != nil, e.got.Uncounted != nil, e.client == rq.Request)
		}
		got, err := r.FetchOwn(rq.Context(), rq, p, formats.Digests{}, int64(len(body)))
		if err != nil || string(got) != body {
			t.Fatalf("FetchOwn: %q %v", got, err)
		}
		if e.got.Streamed != nil || e.got.Uncounted != nil || e.got.Populate == nil || e.got.Serve == nil {
			t.Errorf("FetchOwn: streamed %v, uncounted %v, the populate check %v", e.got.Streamed != nil, e.got.Uncounted != nil, e.got.Populate != nil)
		}
		if h := e.client.Header; e.client.Method != http.MethodGet || len(h) != 1 || h.Get("X-Kept") != "a" {
			t.Errorf("the engine is asked %s with %v, want a GET without a range or a condition", e.client.Method, h)
		}
		if rq.Method != http.MethodHead || rq.Header.Get("Range") != "a" {
			t.Errorf("the client's request became %s %v", rq.Method, rq.Header)
		}
	})

	for _, c := range []struct {
		name   string
		engine *fillingEngine
		keep   int64
		is     error
	}{
		{"a file the format only stores", &fillingEngine{}, 0, nil},
		{"longer than the format keeps", &fillingEngine{}, int64(len(body)) - 1, formats.ErrOwnFetchTooLong},
		{"no file", &fillingEngine{status: http.StatusNoContent}, 100, formats.ErrOwnFetchCut},
		{"no file, only stored", &fillingEngine{status: http.StatusNoContent}, 0, formats.ErrOwnFetchCut},
		{"a cut answer", &fillingEngine{cut: true}, 100, formats.ErrOwnFetchCut},
		{"a cut answer, only stored", &fillingEngine{cut: true}, 0, formats.ErrOwnFetchCut},
	} {
		r, rq := setup(c.engine)
		got, err := r.FetchOwn(rq.Context(), rq, p, formats.Digests{}, c.keep)
		if len(got) != 0 || !errors.Is(err, c.is) || c.is != nil && errs.KindOf(err) != errs.UpstreamFailed {
			t.Errorf("%s: %q and %v, want no bytes and %v", c.name, got, err, c.is)
		}
	}

	t.Run("the kind of the route does not decide what is fetched", func(t *testing.T) { // step 9a decides by both (R-LIM-022)
		e := &fillingEngine{}
		r, rq := setup(e)
		rq.Route = &formats.Route{Name: "probe.member", Kind: formats.Metadata}
		if _, err := r.FetchOwn(rq.Context(), rq, p, formats.Digests{}, 0); err != nil || e.got.Kind != proxy.Artifact || e.client.Method != http.MethodGet {
			t.Errorf("the engine is asked %s for the kind %v (%v), want a GET of an artifact", e.client.Method, e.got.Kind, err)
		}
	})

	t.Run("a file the format only stores is not read while it arrives", func(t *testing.T) {
		e := &fillingEngine{}
		r, rq := setup(e)
		client := *rq
		client.Request = plainGet(rq.Context(), rq.Request)
		if err := r.Artifact(rq.Context(), &client, p, formats.Digests{}, &ownBody{h: http.Header{}}); err != nil || e.got.Arriving == nil {
			t.Errorf("a client's GET: arriving %v (%v), want it", e.got.Arriving != nil, err)
		}
		for _, keep := range []int64{0, int64(len(body))} {
			if _, err := r.FetchOwn(rq.Context(), rq, p, formats.Digests{}, keep); err != nil || (e.got.Arriving != nil) != (keep > 0) {
				t.Errorf("FetchOwn keeping %d: arriving %v (%v)", keep, e.got.Arriving != nil, err)
			}
		}
	})

	refusal := errs.E(errs.Forbidden, errs.CodePopulateNotPermitted, "no")
	r, rq := setup(&fillingEngine{fail: refusal})
	if _, err := r.FetchOwn(rq.Context(), rq, p, formats.Digests{}, 0); !errors.Is(err, refusal) {
		t.Errorf("the engine's refusal: %v, want it as it is", err)
	}
}

// TestR_STOR_015_AnOwnFetchOfAStoredFileMeetsEveryCheckAndRecordsNothing: at the serve point an own fetch is refused as a download is (an
// infected file, a blocked version, the caller's used-up hour), and otherwise reads the bytes from the store, never by a signed link,
// and records no download; where the format keeps none of them, the object is not opened. The same item served to a client by a stream
// records one. Unit, milliseconds, a file of a few bytes in memory.
func TestR_STOR_015_AnOwnFetchOfAStoredFileMeetsEveryCheckAndRecordsNothing(t *testing.T) {
	for to, name := range map[audience]string{toClient: "a client", toFormat: "the format", toStore: "only stored"} {
		for _, c := range []struct {
			name, code string
			mod        func(*linkServe)
		}{
			{"clean", "", func(*linkServe) {}},
			{"infected", errs.CodeMalwareFound, func(l *linkServe) {
				l.malw = gate.New(gate.Options{Enabled: true})
				l.row.Malware = malware.Verdict{Known: true, State: malware.StateInfected}
			}},
			{"blocked", errs.CodeVulnerabilityDataMissing, func(l *linkServe) {
				l.enf = enforce.New(enforce.Options{Enabled: true, States: fakeStates{st: advisory.DataState{}}})
				l.row.VersionID, l.row.Policy = 7, vuln.Policy{Enabled: true, Covered: true, OnMissingData: vuln.MissingBlock}
			}},
			{"the hour used up", limits.CodeDownloadLimitReached, func(l *linkServe) { l.figs[limits.CachedBytesPerHour], l.used = 1_000, true }},
		} {
			l := newLinkServe(t)
			l.format, l.route, l.to = testformat.New(), formats.Route{Name: "probe.tarball", Kind: formats.Download}, to
			if to != toClient { // every condition of a signed link is met (R-STOR-070)
				l.format, l.route = nil, newLinkServe(t).route
			}
			c.mod(l)
			rec := l.serve()
			served, opened := 0, 0
			if c.code == "" && to == toClient {
				served = 1
			}
			if c.code == "" && to != toStore {
				opened = 1
			}
			if got := rec.Header().Get("X-Code"); got != c.code || len(l.items.served) != served || l.items.opened != opened {
				t.Errorf("%s, %s: %d %q with %d downloads recorded and %d opened, want %q, %d and %d", name, c.name, rec.Code, got, len(l.items.served), l.items.opened, c.code, served, opened)
			}
			if whole := rec.Code == http.StatusOK && slices.Equal(rec.Body.Bytes(), l.items.body); whole != (opened == 1) || opened == 0 && rec.Body.Len() != 0 {
				t.Errorf("%s, %s: %d with %q", name, c.name, rec.Code, strings.ToValidUTF8(rec.Body.String(), "?"))
			}
		}
	}
}
