package sync

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
)

// largeRecord is a record of more than size bytes that names the package widget, below 2.0.0: a long text and many references.
func largeRecord(id string, size int) []byte {
	var b strings.Builder
	b.Grow(size + 1024)
	fmt.Fprintf(&b, `{"id":%q,"modified":"2026-10-01T00:00:00Z","details":%q,"references":[`, id, strings.Repeat("x", size/2))
	for i := 0; b.Len() < size; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"type":"WEB","url":"https://example.invalid/%064d"}`, i)
	}
	b.WriteString(`],"affected":[{"package":{"ecosystem":"npm","name":"widget"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"2.0.0"}]}]}]}`)
	return []byte(b.String())
}

// R-VULN-004: a record above max_record_size is read as a stream and passes the first pass of a full sync, so that the package it names is
// blocked.
func TestR_VULN_004_ARecordAboveTheRecordSizeIsReadAsAStream(t *testing.T) {
	sc := newScanner(64 * config.KiB)
	entries := append(normalEntries(3), zipEntry{name: "MAL-2026-1.json", body: largeRecord("MAL-2026-1", 100_000), deflate: true})
	res, err := sc.scan(t, buildArchive(t, entries...))
	if err != nil {
		t.Fatal(err)
	}
	if out := sc.buf.String(); strings.Contains(out, "WARN") || !strings.Contains(out, `"msg":"advisory records above the record size were read as a stream"`) || !strings.Contains(out, `"count":1`) {
		t.Errorf("log %s", out)
	}
	if res.records != 4 || res.rejected != 0 || len(res.metas) != 4 || res.metas[3].id != "MAL-2026-1" {
		t.Fatalf("records %d, rejected %d, metas %d: the record above the limit is not applied", res.records, res.rejected, len(res.metas))
	}
}

// listing is a record of n listed versions of the package widget.
func listing(id string, n int) []byte {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, `,"1.0.%06d"`, i)
	}
	return []byte(fmt.Sprintf(`{"id":%q,"modified":"2026-10-01T00:00:00Z","affected":[{"package":{"ecosystem":"npm","name":"widget"},"versions":[%s]}]}`, id, b.String()[1:]))
}

// R-VULN-004: a record that is applied without some of its listed versions counts as rejected, so that the alerts name it and a raised
// limit has it read again, and is one of the records that pass; its log line says what it is.
func TestR_VULN_004_ARecordAppliedWithoutSomeOfItsVersionsCountsAsRejected(t *testing.T) {
	sc := newScanner(4096)
	res, err := sc.scan(t, buildArchive(t, zipEntry{name: "MAL-2026-1.json", body: listing("MAL-2026-1", 1000)}))
	if err != nil {
		t.Fatal(err)
	}
	if res.rejected != 1 || res.invalid != 0 || len(res.metas) != 1 || len(res.kept) != 0 {
		t.Fatalf("rejected %d, invalid %d, metas %d, kept %v", res.rejected, res.invalid, len(res.metas), res.kept)
	}
	l := sc.lines(t)[0]
	if reason, _ := l["reason"].(string); l["msg"] != "an advisory record was applied without some of its listed versions" || l["id"] != "MAL-2026-1" ||
		l["limit"] != float64(4096) || !strings.HasPrefix(reason, "larger than 4096 bytes, and applied without ") {
		t.Errorf("log line %v", l)
	}
}

// fetchService is a service whose source answers every record with body.
func fetchService(t *testing.T, limit config.ByteSize, answer func(w http.ResponseWriter, id string)) *Service {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer(w, strings.TrimSuffix(r.URL.Path[strings.LastIndexByte(r.URL.Path, '/')+1:], ".json"))
	}))
	t.Cleanup(srv.Close)
	var cfg config.Vulnerabilities
	cfg.Sources.OSV.BaseURL, cfg.Sources.OSV.MaxRecordSize = srv.URL+"/", limit
	return &Service{o: Options{HTTP: srv.Client(), Config: cfg}, log: slog.New(slog.DiscardHandler)}
}

// R-VULN-004: an incremental run reads the records above max_record_size as a stream, one at a time, and gives back what the byte gate
// counted for them.
func TestR_VULN_004_FetchedRecordsAboveTheRecordSizeAreReadAsAStream(t *testing.T) {
	s := fetchService(t, 4096, func(w http.ResponseWriter, id string) { _, _ = w.Write(largeRecord(id, 20_000)) })
	ids := make([]string, 20)
	for i := range ids {
		ids[i] = "GHSA-" + strconv.Itoa(i)
	}
	stream := s.fetchStream(context.Background(), "npm", testAdapter{}, ids, 1<<20)
	n := 0
	for f := range stream.ch {
		if f.err != nil || !f.large || f.why != nil || f.rec.Advisory.ID != f.id || len(f.rec.Advisory.Affected) != 1 {
			t.Fatalf("record %s: %+v", f.id, f)
		}
		stream.gate.release(f.held)
		n++
	}
	if n != len(ids) || stream.gate.used != 0 || len(stream.gate.large) != 0 {
		t.Errorf("%d records, %d bytes and %d readers still held", n, stream.gate.used, len(stream.gate.large))
	}
}

// R-VULN-004: a record above max_record_size whose rest does not arrive, or that is another one than asked for, is rejected and does
// not end the run.
func TestR_VULN_004_ALargeRecordThatBreaksOffIsRejected(t *testing.T) {
	s := fetchService(t, 4096, func(w http.ResponseWriter, id string) {
		body := largeRecord("GHSA-OTHER", 20_000)
		if id == "GHSA-CUT" {
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			body = body[:15_000]
		}
		_, _ = w.Write(body)
	})
	written, skipped, rejected, err := s.fetchApply(context.Background(), "npm", testAdapter{}, []string{"GHSA-CUT", "GHSA-ASKED"}, s.newRejectLog("npm"))
	if err != nil || written != 0 || skipped != 0 || rejected != 2 {
		t.Fatalf("written %d, skipped %d, rejected %d, err %v", written, skipped, rejected, err)
	}
}
