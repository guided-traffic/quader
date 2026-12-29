package proxy

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/uploads"
)

// oneStage is a stager that holds one stage: found answers FindStages, a call each, the last one again and again.
type oneStage struct {
	Stager
	found             []uploads.Stage
	dropped, released int
	asked             atomic.Int64
}

func (*oneStage) PartSize() int64            { return minPart }
func (*oneStage) StageMaxAge() time.Duration { return 20 * time.Hour }

func (s *oneStage) FindStages(context.Context, int64, string) ([]uploads.Stage, error) {
	s.asked.Add(1)
	st := s.found[0]
	if len(s.found) > 1 {
		s.found = s.found[1:]
	}
	return []uploads.Stage{st}, nil
}

func (s *oneStage) ClaimStage(_ context.Context, st uploads.Stage) (uploads.Stage, bool, error) {
	return st, st.Age < s.StageMaxAge(), nil
}
func (s *oneStage) DropStage(context.Context, uploads.Stage)    { s.dropped++ }
func (s *oneStage) ReleaseStage(context.Context, uploads.Stage) { s.released++ }

const (
	stagedPart  = int64(2 * minPart)
	stagedWhole = int64(3 * minPart)
)

func stageURL() *url.URL { return &url.URL{Scheme: "https", Host: "up.example", Path: "/f"} }

func aStage() uploads.Stage {
	return uploads.Stage{Received: stagedPart, Facts: uploads.StageFacts{
		Source: sourceKey(testRemote().Settings, stageURL()), ETag: `"v1"`, LastModified: "Mon, 01 Jun 2026 10:00:00 GMT", Length: stagedWhole,
	}}
}

// resumed runs the look-up of the stage for a fetch and returns its request.
func resumed(t *testing.T, s *oneStage, edit func(*Request)) (*fetcher, *http.Request) {
	t.Helper()
	f := boundFetcher(boundEngine(t, 1<<40, 100, s), "a", false)
	if edit != nil {
		edit(&f.rq)
	}
	req := &http.Request{Method: http.MethodGet, URL: stageURL(), Header: http.Header{}}
	if err := f.resume(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	return f, req
}

// TestR_STOR_118_AStageIsJudgedBeforeTheUpstreamIsAsked: a stage past its age, of another address or account, or of a file whose known
// digest is another one is dropped with its reason and no range is asked; one another fill renews is left alone; one whose claim runs
// out is continued then.
func TestR_STOR_118_AStageIsJudgedBeforeTheUpstreamIsAsked(t *testing.T) {
	known := func(rq *Request) {
		rq.Remote.Settings.Integrity.ChecksumPolicy = repository.ChecksumVerifyIfAvailable
		rq.Expected.SHA256 = make([]byte, 32)
	}
	cases := map[string]struct {
		stages  []func(*uploads.Stage)
		edit    func(*Request)
		reason  string
		goesOn  bool
		dropped int
	}{
		"continued":           {goesOn: true},
		"past its age":        {stages: []func(*uploads.Stage){func(s *uploads.Stage) { s.Age = 20 * time.Hour }}, reason: RestartTooOld, dropped: 1},
		"another account":     {edit: func(rq *Request) { rq.Remote.Settings.Username = "other" }, reason: RestartSourceChanged, dropped: 1},
		"another digest":      {stages: []func(*uploads.Stage){func(s *uploads.Stage) { s.Facts.Digest = "sha256:00" }}, edit: known, reason: RestartChanged, dropped: 1},
		"a filler that died":  {stages: []func(*uploads.Stage){func(s *uploads.Stage) { s.Claimed = 2 * time.Millisecond }, func(*uploads.Stage) {}}, goesOn: true},
		"a filler that lives": {stages: []func(*uploads.Stage){func(s *uploads.Stage) { s.Claimed = 2 * time.Millisecond }, func(s *uploads.Stage) { s.Claimed = time.Minute }}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := &oneStage{found: []uploads.Stage{aStage()}}
			if c.stages != nil {
				s.found = nil
			}
			for _, edit := range c.stages {
				st := aStage()
				edit(&st)
				s.found = append(s.found, st)
			}
			f, req := resumed(t, s, c.edit)
			if got := req.Header.Get("Range"); (got == "bytes=10485760-") != c.goesOn || (req.Header.Get("If-Range") == `"v1"`) != c.goesOn {
				t.Errorf("Range %q, If-Range %q, want the rest asked: %v", got, req.Header.Get("If-Range"), c.goesOn)
			}
			if f.res.restarted != c.reason || s.dropped != c.dropped {
				t.Errorf("restarted %q with %d stages dropped, want %q and %d", f.res.restarted, s.dropped, c.reason, c.dropped)
			}
			f.leaveStage(context.Background())
			if (s.released == 1) != c.goesOn {
				t.Errorf("%d claims given back", s.released)
			}
		})
	}
}

// TestR_STOR_118_OnlyTheRestOfTheSameFileIsContinued: a 206 of the asked offset with the same validators and length becomes the answer of
// the whole file; a 200 is read from its first byte; every other success and a 416 are asked again without a range; an upstream's
// failure keeps the stage.
func TestR_STOR_118_OnlyTheRestOfTheSameFileIsContinued(t *testing.T) {
	const rest = "bytes 10485760-15728639/15728640"
	cases := map[string]struct {
		status      int
		header      []string
		length      int64
		from        int64
		again, held bool
		reason      string
		dropped     int
	}{
		"the rest":            {status: 206, header: []string{"Content-Range", rest, "ETag", `"v1"`}, from: stagedPart, held: true},
		"another ETag":        {status: 206, header: []string{"Content-Range", rest, "ETag", `"v2"`}, again: true, reason: RestartChanged, dropped: 1},
		"another date":        {status: 206, header: []string{"Content-Range", rest, "Last-Modified", "Tue, 02 Jun 2026 10:00:00 GMT"}, again: true, reason: RestartChanged, dropped: 1},
		"another offset":      {status: 206, header: []string{"Content-Range", "bytes 0-15728639/15728640"}, again: true, reason: RestartRangeRefused, dropped: 1},
		"another length":      {status: 206, header: []string{"Content-Range", "bytes 10485760-15728640/15728641"}, again: true, reason: RestartRangeRefused, dropped: 1},
		"no Content-Range":    {status: 206, again: true, reason: RestartRangeRefused, dropped: 1},
		"the whole file":      {status: 200, header: []string{"ETag", `"v1"`}, length: stagedWhole, reason: RestartRangeIgnored, dropped: 1},
		"another whole file":  {status: 200, header: []string{"ETag", `"v2"`}, length: stagedWhole, reason: RestartChanged, dropped: 1},
		"range not satisfied": {status: 416, again: true, reason: RestartRangeRefused, dropped: 1},
		"gone":                {status: 404, dropped: 1},
		"failed":              {status: 503, held: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := &oneStage{found: []uploads.Stage{aStage()}}
			f, _ := resumed(t, s, nil)
			h := http.Header{}
			for i := 0; i+1 < len(c.header); i += 2 {
				h.Set(c.header[i], c.header[i+1])
			}
			resp := &http.Response{StatusCode: c.status, Header: h, ContentLength: c.length, Body: io.NopCloser(strings.NewReader(""))}
			if again := f.ranged(context.Background(), resp); again != c.again || f.res.from != c.from || f.res.held != c.held || f.res.restarted != c.reason || s.dropped != c.dropped {
				t.Fatalf("again %v, from %d, held %v, restarted %q, %d dropped; want %+v", again, f.res.from, f.res.held, f.res.restarted, s.dropped, c)
			}
			if c.from > 0 && (resp.StatusCode != 200 || resp.ContentLength != stagedWhole || resp.Header.Get("Content-Length") != "15728640" || !f.stages(resp.ContentLength)) {
				t.Fatalf("the pipeline sees %d of %d bytes", resp.StatusCode, resp.ContentLength)
			}
		})
	}
}

// TestR_STOR_118_WhatHoldsAFileTogether: a fill is recorded for a continuation when a strong ETag, a strong date of an answer without an
// ETag or the file's own bound digest fixes the bytes, and not otherwise.
func TestR_STOR_118_WhatHoldsAFileTogether(t *testing.T) {
	const day, later = "Mon, 01 Jun 2026 10:00:00 GMT", "Mon, 01 Jun 2026 10:00:01 GMT"
	cases := map[string]struct {
		header   []string
		length   int64
		digest   bool
		kept     bool
		ifRanged string
	}{
		"a strong ETag":              {header: []string{"ETag", `"v1"`}, length: 9, kept: true, ifRanged: `"v1"`},
		"a weak ETag":                {header: []string{"ETag", `W/"v1"`, "Last-Modified", day, "Date", later}, length: 9},
		"a weak ETag and the digest": {header: []string{"ETag", `W/"v1"`}, length: 9, digest: true, kept: true},
		"a strong date":              {header: []string{"Last-Modified", day, "Date", later}, length: 9, kept: true, ifRanged: day},
		"a date of this second":      {header: []string{"Last-Modified", day, "Date", day}, length: 9},
		"the digest alone":           {length: 9, digest: true, kept: true},
		"no length":                  {header: []string{"ETag", `"v1"`}, length: -1},
		"no ranges":                  {header: []string{"ETag", `"v1"`, "Accept-Ranges", "none"}, length: 9},
		"encoded":                    {header: []string{"ETag", `"v1"`, "Content-Encoding", "gzip"}, length: 9},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := boundFetcher(boundEngine(t, 1<<40, 100, &oneStage{}), "a", false)
			f.plain = &http.Request{URL: stageURL()}
			f.target = stageURL()
			f.rq.AlwaysVerify = c.digest
			if c.digest {
				f.rq.Expected.SHA256 = make([]byte, 32)
			}
			h := http.Header{}
			for i := 0; i+1 < len(c.header); i += 2 {
				h.Set(c.header[i], c.header[i+1])
			}
			facts := f.stageFacts(&http.Response{Header: h, ContentLength: c.length})
			if (facts != nil) != c.kept || (facts != nil && ifRange(*facts) != c.ifRanged) {
				t.Fatalf("facts %+v, want kept %v with If-Range %q", facts, c.kept, c.ifRanged)
			}
		})
	}
}
