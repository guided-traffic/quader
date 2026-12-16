//go:build integration

package files

import (
	"context"
	"crypto/md5"  //nolint:gosec // the checksum files of R-STOR-010 name MD5 and SHA-1 digests
	"crypto/sha1" //nolint:gosec // see above
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/sidecar"
)

// sums are the four digests of a body in hex, by algorithm.
func sums(body string) map[sidecar.Algorithm]string {
	b := []byte(body)
	s256, s512, s1, m5 := sha256.Sum256(b), sha512.Sum512(b), sha1.Sum(b), md5.Sum(b) //nolint:gosec // see the imports
	return map[sidecar.Algorithm]string{
		sidecar.SHA256: hex.EncodeToString(s256[:]), sidecar.SHA512: hex.EncodeToString(s512[:]),
		sidecar.SHA1: hex.EncodeToString(s1[:]), sidecar.MD5: hex.EncodeToString(m5[:]),
	}
}

// TestR_STOR_010_ChecksumFiles: the checksum files of a generic repository's file against PostgreSQL and the object store, on one
// replica: read from the blob's digests, an upload after the file checked and recorded, one before it checked in the file's commit,
// per uploader, bounded, and swept. Bytes; about 2 s, most of it the replica's start.
func TestR_STOR_010_ChecksumFiles(t *testing.T) {
	e := newEnv(t)
	e.breakGlass()
	e.user("bob")
	r := e.newReplica("a", replicaOpts{})
	r.createRepository("generic-sums", nil)
	e.grant(r, "sums-bob", []string{"generic-sums"}, authz.PatternLists{}, map[string][]string{"user:bob": {"read", "deploy"}})
	const base = "/files/it/generic-sums/"
	declared := func(path, column string) string {
		return e.text("SELECT COALESCE(encode("+column+", 'hex'), '') FROM items WHERE path = $1 AND trashed_at IS NULL", path)
	}

	body := "the bytes of w.bin"
	want := sums(body)
	if res := r.put("admin", base+"tools/w.bin", body); res.status != 201 {
		t.Fatalf("%d %s", res.status, res.body)
	}

	t.Run("R-STOR-010 each checksum file answers the file's digest in lowercase hex, text/plain, HEAD without a body", func(t *testing.T) {
		r := r.at(t)
		for _, alg := range sidecar.Algorithms {
			res := r.get("admin", base+"tools/w.bin"+alg.Suffix())
			if res.status != 200 || res.text() != want[alg] || !strings.HasPrefix(res.hdr("Content-Type"), "text/plain") || res.hdr("X-Content-Type-Options") != "nosniff" {
				t.Errorf("%s: %d %q %q", alg, res.status, res.hdr("Content-Type"), res.body)
			}
		}
		if res := r.do("admin", "HEAD", base+"tools/w.bin.sha1", nil); res.status != 200 || len(res.body) != 0 || res.hdr("Content-Length") != "40" {
			t.Errorf("HEAD: %d %q %q", res.status, res.hdr("Content-Length"), res.body)
		}
		if res := r.get("admin", base+"tools/none.bin.sha1"); res.status != 404 {
			t.Errorf("a checksum file of no file: %d", res.status)
		}
	})

	t.Run("R-STOR-010 an upload after the file is checked: equal is recorded and stores no item, different is 409", func(t *testing.T) {
		r := r.at(t)
		e := e.at(t)
		if res := r.put("admin", base+"tools/w.bin.sha1", strings.ToUpper(want[sidecar.SHA1])+"  w.bin\n"); res.status != 201 {
			t.Fatalf("%d %s", res.status, res.body)
		}
		if got := declared("tools/w.bin", "declared_sha1"); got != want[sidecar.SHA1] {
			t.Errorf("declared sha1 = %q", got)
		}
		res := r.put("admin", base+"tools/w.bin.md5", strings.Repeat("0", 32))
		m := problemOf(t, res, 409, "checksum_mismatch")
		if m["declared"] != strings.Repeat("0", 32) || m["computed"] != want[sidecar.MD5] || m["path"] != "tools/w.bin" || m["algorithm"] != "md5" {
			t.Errorf("problem = %v", m)
		}
		problemOf(t, r.put("admin", base+"tools/w.bin.sha256", "zz"), 400, "checksum_invalid")
		if n := e.number("SELECT count(*) FROM items WHERE path LIKE 'tools/w.bin.%'"); n != 0 || declared("tools/w.bin", "declared_md5") != "" {
			t.Errorf("%d items stored for checksum files", n)
		}
	})

	t.Run("R-STOR-010 an upload before the file waits for it; a differing one refuses the file, an equal one is recorded", func(t *testing.T) {
		r := r.at(t)
		e := e.at(t)
		late := "the bytes of late.bin"
		if res := r.put("admin", base+"late.bin.sha256", strings.Repeat("ab", 32)); res.status != 202 || res.json(t)["state"] != "pending" {
			t.Fatalf("%d %s", res.status, res.body)
		}
		problemOf(t, r.put("admin", base+"late.bin", late), 409, "checksum_mismatch")
		if n := e.number("SELECT count(*) FROM items WHERE path = 'late.bin'"); n != 0 {
			t.Fatal("the refused file was stored")
		}
		// The corrected checksum replaces the pending one; the file is then taken and the declaration recorded and gone.
		if res := r.put("admin", base+"late.bin.sha256", sums(late)[sidecar.SHA256]); res.status != 202 {
			t.Fatalf("%d %s", res.status, res.body)
		}
		if res := r.put("admin", base+"late.bin", late); res.status != 201 {
			t.Fatalf("%d %s", res.status, res.body)
		}
		if got := declared("late.bin", "declared_sha256"); got != sums(late)[sidecar.SHA256] {
			t.Errorf("declared sha256 = %q", got)
		}
		if n := e.number("SELECT count(*) FROM pending_sidecars WHERE path = 'late.bin'"); n != 0 {
			t.Errorf("%d pending rows left", n)
		}
	})

	t.Run("R-STOR-010 another uploader's pending checksum does not refuse a file", func(t *testing.T) {
		r := r.at(t)
		if res := r.put("bob", base+"shared.bin.sha1", strings.Repeat("cd", 20)); res.status != 202 {
			t.Fatalf("%d %s", res.status, res.body)
		}
		if res := r.put("admin", base+"shared.bin", "the bytes of shared.bin"); res.status != 201 {
			t.Fatalf("%d %s", res.status, res.body)
		}
	})

	t.Run("R-STOR-010 at most 10,000 pending checksum files per uploader and repository, 429 with Retry-After", func(t *testing.T) {
		e := e.at(t)
		r := r.at(t)
		uploader := e.text("SELECT uploader FROM pending_sidecars WHERE path = 'shared.bin'")
		e.exec(`INSERT INTO pending_sidecars (repo_id, path, uploader, algorithm, digest)
		        SELECT (SELECT id FROM repositories WHERE key = 'generic-sums'), 'bulk/' || g, $1, 'md5', decode(repeat('00', 16), 'hex')
		          FROM generate_series(1, $2::int - 1) AS g`, uploader, sidecar.MaxPending)
		res := r.put("bob", base+"over.bin.sha1", strings.Repeat("cd", 20))
		problemOf(t, res, 429, "pending_checksums_limit")
		if res.hdr("Retry-After") == "" {
			t.Error("no Retry-After")
		}
	})

	t.Run("R-STOR-010 the sweep removes what waited longer than storage.sidecars.pending_ttl, in batches", func(t *testing.T) {
		e := e.at(t)
		e.exec("UPDATE pending_sidecars SET created_at = now() - interval '2 hours' WHERE path LIKE 'bulk/%'")
		n, err := r.items.SweepPendingSidecars(context.Background(), time.Hour)
		if err != nil || n != int64(sidecar.MaxPending-1) {
			t.Fatalf("swept %d, %v", n, err)
		}
		if left := e.number("SELECT count(*) FROM pending_sidecars"); left != 1 {
			t.Errorf("%d rows left, want bob's fresh one", left)
		}
	})
}
