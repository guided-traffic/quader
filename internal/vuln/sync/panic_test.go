package sync

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"path"
	"strings"
	stdsync "sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// panickingSource answers the record GHSA-BODY with a body whose read panics, GHSA-NAME with a record whose package name the adapter
// panics on, and any other with 404.
type panickingSource struct{}

func (panickingSource) RoundTrip(r *http.Request) (*http.Response, error) {
	resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Request: r}
	switch strings.TrimSuffix(path.Base(r.URL.Path), ".json") {
	case "GHSA-BODY":
		resp.ContentLength, resp.Body = 100, io.NopCloser(panickingBody{})
	case "GHSA-NAME":
		doc := panickingRecord
		resp.ContentLength, resp.Body = int64(len(doc)), io.NopCloser(strings.NewReader(doc))
	default:
		resp.StatusCode, resp.Body = http.StatusNotFound, io.NopCloser(strings.NewReader(""))
	}
	return resp, nil
}

// panickingRecord is a record that names a package, which panickingAdapter panics on.
const panickingRecord = `{"id":"GHSA-NAME","modified":"2026-10-01T00:00:00Z","affected":[{"package":{"ecosystem":"npm","name":"boom"},"versions":["1"]}]}`

type panickingBody struct{}

func (panickingBody) Read([]byte) (int, error) { panic("a defect of the read") }

type panickingAdapter struct{ testAdapter }

func (panickingAdapter) AdvisoryName(string) (string, bool) { panic("a defect of the adapter") }

func panickingSync() *Service {
	var cfg config.Vulnerabilities
	cfg.Sources.OSV.BaseURL = "http://osv.test/"
	cfg.Sources.OSV.MaxRecordSize = config.MiB
	return &Service{o: Options{HTTP: &http.Client{Transport: panickingSource{}}, Config: cfg}, log: slog.New(slog.DiscardHandler)}
}

// R-ARCH-028, R-VULN-004: a panic in the fetch or in the decoding of one advisory is a rejected record of that identifier, as one that
// fails a rule; the sync goes on, and the byte gate gets back what the record held. Unit tier, under 0.01 s, no data.
func TestR_ARCH_028_APanicInOneAdvisoryIsARejectedRecord(t *testing.T) {
	s := panickingSync()
	ids := []string{"GHSA-BODY", "GHSA-NAME", "GHSA-GONE"}
	rl := s.newRejectLog("npm")
	written, skipped, rejected, err := s.fetchApply(t.Context(), "npm", panickingAdapter{}, ids, rl)
	if err != nil || written != 0 || skipped != 1 || rejected != 2 || rl.invalid != 2 {
		t.Fatalf("written %d, skipped %d, rejected %d (%d by a rule), err %v; want two rejected and one skipped", written, skipped, rejected, rl.invalid, err)
	}
	stream := s.fetchStream(t.Context(), "npm", panickingAdapter{}, []string{"GHSA-BODY", "GHSA-BODY", "GHSA-GONE"}, 1<<10)
	n := 0
	for f := range stream.ch {
		n++
		if f.err != nil || f.held != 0 {
			t.Errorf("%s: err %v, %d bytes held", f.id, f.err, f.held)
		}
	}
	if n != 3 || stream.gate.used != 0 {
		t.Fatalf("%d records arrived, the gate counts %d bytes; want 3 and 0", n, stream.gate.used)
	}
}

// R-ARCH-028, R-VULN-004: a panic in the read of one entry of the archive is that entry's rejection as well, and the scan goes on. Unit
// tier, under 0.01 s, 200 entries of bytes (the guard of 1 % ends the scan of a smaller archive).
func TestR_ARCH_028_APanicInOneEntryOfTheArchiveIsItsRejection(t *testing.T) {
	data := buildArchive(t, append([]zipEntry{{name: "GHSA-NAME.json", body: []byte(panickingRecord)}}, normalEntries(199)...)...)
	s := newScanner(config.MiB).s
	z, err := untrusted.NewZipDeclared(t.Context(), bytes.NewReader(data), int64(len(data)), s.zipLimits())
	if err != nil {
		t.Fatal(err)
	}
	res, err := s.scanArchive(t.Context(), z, "npm", panickingAdapter{})
	if err != nil || res.rejected != 1 || len(res.metas) != 199 {
		t.Fatalf("%+v, %v; want one entry rejected and the others read", res, err)
	}
}

// R-ARCH-028, R-VULN-027: a panic in the refill of an ecosystem's state is a failed read: every caller that waits for it answers with the
// last known state, and after the pause a new read starts. Unit tier, under 0.1 s, no data.
func TestR_ARCH_028_APanicInTheRefillReleasesItsCallers(t *testing.T) {
	s, _, _ := testStates(t)
	now := time.Now()
	s.now = func() time.Time { return now }
	entered, let := make(chan struct{}), make(chan struct{})
	s.list = func(context.Context) ([]store.StateSummary, error) {
		close(entered)
		<-let
		panic("a defect of the read")
	}
	var wg stdsync.WaitGroup
	started := time.Now()
	wg.Go(func() { s.State("npm") })
	<-entered
	wg.Go(func() { s.State("npm") })
	close(let)
	wg.Wait()
	if waited := time.Since(started); waited >= loadTimeout {
		t.Fatalf("the callers waited %s, the whole bound of a read", waited)
	}
	s.list = func(context.Context) ([]store.StateSummary, error) {
		return []store.StateSummary{{Ecosystem: "npm", Complete: true, SyncedAt: now}}, nil
	}
	if s.State("npm").Complete {
		t.Fatal("a new read started within the pause after the failed one")
	}
	now = now.Add(retryAfter)
	if !s.State("npm").Complete {
		t.Fatal("no new read started after the pause")
	}
}
