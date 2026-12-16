//go:build integration

package bastion

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// gzipReadsAreHitsAfterTheirRevalidation is the case of R-BAS-018, which TestR_BAS_021_R_BAS_022_R_BAS_023_ColdAndWarmCache runs
// in each of its variants: three npm tarballs, filled by a client that asks for no compression (Accept-Encoding: identity), are read
// after artifact_revalidate_after by Go's default client, which sends Accept-Encoding: gzip. The first read of each costs one
// conditional request that the main installation answers 304; the second is a hit that costs the main installation nothing
// (R-BAS-022), and so is a read without compression after it. An artifact's answer names no Vary, so Accept-Encoding is no part of
// its cache key (R-BAS-018) and both clients share one entry. It fails against a key that splits an artifact by Accept-Encoding
// (the first gzip read is a miss) and against a 304 whose renewal never reaches the key the next read loads (the second read is a
// conditional request again). Three tarballs of bytes, twelve reads, milliseconds.
func gzipReadsAreHitsAfterTheirRevalidation(t *testing.T, w *world, b *bastion) {
	t.Helper()
	r := b.reps[0]
	gzip := callOpts{token: w.full.token, addr: "203.0.113.11"} // the transport of clientHTTP adds Accept-Encoding: gzip
	identity := gzip
	identity.header = []string{"Accept-Encoding", "identity"}
	paths := []string{tarballPath(npmAll, "@acme/sdk", "1.0.0"), tarballPath(npmAll, "@acme/sdk", "2.0.0"), tarballPath(npmAll, "plain-lib", "1.0.0")}

	m := w.front.Mark()
	for _, p := range paths {
		if got := r.do(t, "GET", p, identity); got.Status != http.StatusOK || len(got.Body) == 0 {
			t.Fatalf("the fill of %s: %d", p, got.Status)
		}
	}
	for _, f := range w.front.Forwards(m, "/api/") {
		if f.Header.Get("Accept-Encoding") != "identity" || f.Answer.Get("Vary") != "" {
			t.Fatalf("the fill of %s: sent Accept-Encoding %q, the main installation's %d names Vary %q", f.Path, f.Header.Get("Accept-Encoding"), f.Status, f.Answer.Get("Vary"))
		}
	}

	b.clk.Advance(10*time.Minute + time.Second) // past artifact_revalidate_after (its default)
	hits := func() float64 {
		return sumMetric(r.metrics(t), "quader_bastion_requests_total", `class="artifact"`, `result="hit"`)
	}
	for _, p := range paths {
		m := w.front.Mark()
		first := r.do(t, "GET", p, gzip)
		fw := w.front.Forwards(m, "/api/")
		if first.Status != http.StatusOK || len(fw) != 1 || fw[0].Header.Get("If-None-Match") == "" || fw[0].Status != http.StatusNotModified {
			t.Fatalf("%s, the first read with gzip after the period: %d, want one conditional request answered 304: %s", p, first.Status, sent(fw))
		}
		t.Logf("%s: the conditional request sent Accept-Encoding %q and If-None-Match %s; the main installation's 304 names Vary %q",
			p, fw[0].Header.Get("Accept-Encoding"), fw[0].Header.Get("If-None-Match"), fw[0].Answer.Get("Vary"))
		if fw[0].Header.Get("Accept-Encoding") != "gzip" || fw[0].Answer.Get("Vary") != "" {
			t.Fatalf("%s: the conditional request is not the case of R-BAS-018 (Accept-Encoding %q, Vary %q)", p, fw[0].Header.Get("Accept-Encoding"), fw[0].Answer.Get("Vary"))
		}

		before := hits()
		m = w.front.Mark()
		second := r.do(t, "GET", p, gzip)
		if second.Status != http.StatusOK || !bytes.Equal(second.Body, first.Body) {
			t.Fatalf("%s, the second read with gzip: %d, %d bytes of %d", p, second.Status, len(second.Body), len(first.Body))
		}
		if n := w.front.Cost(m); n != 0 {
			t.Fatalf("%s: the second read with gzip after its revalidation cost the main installation %d requests: %s", p, n, sent(w.front.Since(m)))
		}
		if d := hits() - before; d != 1 {
			t.Fatalf("%s: the second read with gzip counted %v artifact hits, want 1", p, d)
		}
		m = w.front.Mark()
		if got := r.do(t, "GET", p, identity); got.Status != http.StatusOK || w.front.Cost(m) != 0 {
			t.Fatalf("%s: a read without compression after the gzip reads: %d, %d requests at the main installation", p, got.Status, w.front.Cost(m))
		}
	}
}

// sent describes what the Bastion sent to the main installation by the headers R-BAS-018 is about, without the caller's credential.
func sent(recs []rec) string {
	var b strings.Builder
	for _, r := range recs {
		fmt.Fprintf(&b, "\n  %s %s %s (Accept-Encoding %q, If-None-Match %q) -> %d, Vary %q",
			r.Kind, r.Method, r.Path, r.Header.Get("Accept-Encoding"), r.Header.Get("If-None-Match"), r.Status, r.Answer.Get("Vary"))
	}
	return b.String()
}
