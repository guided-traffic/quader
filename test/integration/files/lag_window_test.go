//go:build integration

package files

import (
	"bytes"
	"context"
	"encoding/hex"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_HA_026_ADatabaseAheadOfItsBucketAnswers503NeverNotFound is the lag window of a cross-site failover (ha-and-helm.md
// R-HA-026, R-HA-024) in process: the recovery site's database holds the rows of files whose objects its bucket has not received
// yet, here a row whose object is deleted behind the replica's back. A local repository's download answers 503
// content_unavailable for them, through a format's route and through /files/, the first read (which asks the store and marks the
// blob missing) and every read after it (answered from PostgreSQL alone); never the 404 of a file that does not exist, which a
// client would take for good. Once the object arrives, the next read after the mark's recheck interval serves it (Q-STOR-153).
// A remote repository's cached item is filled again from its upstream instead (R-STOR-027); the npm and NuGet areas hold that
// (remote_lost_test.go of each).
func TestR_HA_026_ADatabaseAheadOfItsBucketAnswers503NeverNotFound(t *testing.T) {
	f := newFormatsFixture(t)
	const (
		probePath = "lagged/-/lagged-1.0.0.tgz"
		genPath   = "lagged.bin"
		genBody   = "lagged generic bytes"
	)
	if res := f.publish("writer", "lagged", "1.0.0"); res.status/100 != 2 {
		t.Fatalf("publish: %d %s", res.status, res.body)
	}
	if res := f.r.put("writer", "/files/it/gen-local/"+genPath, genBody); res.status/100 != 2 {
		t.Fatalf("deploy: %d %s", res.status, res.body)
	}
	probeDigest, genDigest := f.lagDigest("probe-local", probePath), f.lagDigest("gen-local", genPath)
	stored := f.lagTake(probeDigest)
	f.lagTake(genDigest)

	routes := []struct{ name, path string }{
		{"the format's route", "/api/probe/it/probe-local/" + probePath},
		{"/files/ of the format's repository", "/files/it/probe-local/" + probePath},
		{"/files/ of a generic repository", "/files/it/gen-local/" + genPath},
	}
	// A HEAD is answered from the row alone (R-STOR-012): 200 while the blob is not marked, the 503 once a read marked it.
	for _, rt := range routes {
		if st := f.r.do("writer", http.MethodHead, rt.path, nil).status; st != http.StatusOK {
			t.Fatalf("HEAD before any read, %s: %d, want 200 from the row", rt.name, st)
		}
	}
	for _, read := range []string{"the first read asks the store", "a read of the marked blob"} {
		for _, rt := range routes {
			lagRefused(t, read+", "+rt.name, f.r.get("writer", rt.path))
		}
	}
	for _, rt := range routes {
		if st := f.r.do("writer", http.MethodHead, rt.path, nil).status; st != http.StatusServiceUnavailable {
			t.Fatalf("HEAD of the marked blob, %s: %d, want 503", rt.name, st)
		}
	}
	for _, d := range []blob.Digest{probeDigest, genDigest} {
		if st := f.e.text(`SELECT content_status FROM blobs WHERE sha256 = decode($1, 'hex')`, d.String()); st != "missing" {
			t.Fatalf("blob %s: content_status %q after the reads, want missing", d, st)
		}
	}

	// The object arrives: inside the recheck interval the answer stays the 503 from PostgreSQL, after it the file is served.
	f.lagPut(probeDigest, stored)
	lagRefused(t, "inside the recheck interval", f.r.get("writer", routes[0].path))
	f.e.exec(`UPDATE blobs SET checked_at = now() - interval '1 minute' WHERE sha256 = decode($1, 'hex')`, probeDigest.String())
	if res := f.r.get("writer", routes[0].path); res.status != http.StatusOK || string(res.body) != "content of lagged@1.0.0" {
		t.Fatalf("after the object arrived: %d %q", res.status, res.body)
	}
}

// lagRefused checks the answer of a download whose object is missing: 503 content_unavailable, and on /files/ (a problem
// document) with Retry-After; the probe protocol writes its own error shape and header.
func lagRefused(t *testing.T, what string, res response) {
	t.Helper()
	if res.status != http.StatusServiceUnavailable {
		t.Fatalf("%s: %d %s, want 503 (never 404)", what, res.status, res.body)
	}
	if code := res.header.Get("X-Probe-Error"); code != "" {
		if code != errs.CodeContentUnavailable {
			t.Fatalf("%s: probe error %q, want %s", what, code, errs.CodeContentUnavailable)
		}
		return
	}
	if res.json(t)["code"] != errs.CodeContentUnavailable || res.header.Get("Retry-After") == "" {
		t.Fatalf("%s: %s (Retry-After %q), want content_unavailable with Retry-After", what, res.body, res.header.Get("Retry-After"))
	}
}

// lagDigest is the blob digest of the item of a repository at a path.
func (f *formatsFixture) lagDigest(repo, path string) blob.Digest {
	f.e.t.Helper()
	b, err := hex.DecodeString(f.e.text(`SELECT encode(i.blob_sha256, 'hex') FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2`, repo, path))
	if err != nil || len(b) != 32 {
		f.e.t.Fatalf("digest of %s/%s: %v", repo, path, err)
	}
	return blob.Digest(b)
}

// lagTake removes the object of a blob from the store behind the replica's back, as a bucket that has not received it yet, and
// returns its stored bytes (as stored, sealed where the store seals) for lagPut.
func (f *formatsFixture) lagTake(d blob.Digest) []byte {
	f.e.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	key := blob.Key(f.e.s3.cfg.Connections[0].KeyPrefix(), d)
	body, _, err := f.e.s3.raw.Get(ctx, key, nil)
	if err != nil {
		f.e.t.Fatalf("read the object: %v", err)
	}
	data, err := io.ReadAll(body)
	_ = body.Close()
	if err != nil {
		f.e.t.Fatalf("read the object: %v", err)
	}
	if err := f.e.s3.raw.Delete(ctx, key); err != nil {
		f.e.t.Fatalf("delete the object: %v", err)
	}
	return data
}

// lagPut writes the object of a blob into the store, as the replication that delivers it late.
func (f *formatsFixture) lagPut(d blob.Digest, data []byte) {
	f.e.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := f.e.s3.raw.Put(ctx, blob.Key(f.e.s3.cfg.Connections[0].KeyPrefix(), d), bytes.NewReader(data), int64(len(data)), object.Checksum{}, nil); err != nil {
		f.e.t.Fatalf("put the object: %v", err)
	}
}
