//go:build integration

package bastioniface

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// TestR_BAS_140_ABastionsCacheHitsMoveTheDownloadStatisticsOfTheItemsItDistributes: a report of served downloads, taken while
// audit.record_downloads is off, adds its counts to every live item of the repositories the registration distributes that holds the
// content, through a virtual repository into the members the registration distributes and no other, and nothing for content no item
// holds (a fill whose commit failed at the main installation, Q-BAS-578), with the last download placed
// back from the time of receipt by its distance to the report's time of sending (the replica's clock is two hours off and moves
// nothing); the same report sent again counts nothing twice; every report notes the registration's time of report, and a loss its time.
// Integration with PostgreSQL and no Bastion, about 1 s, three items over two blobs of a few bytes.
func TestR_BAS_140_ABastionsCacheHitsMoveTheDownloadStatisticsOfTheItemsItDistributes(t *testing.T) {
	s, e, bst := downloadsFixture(t, siteOpts{})
	e.repository("it/npm-local", "local")
	e.repository("it/npm-other", "local")
	e.repository("it/npm-all", "virtual", "it/npm-local", "it/npm-other")
	file := func(repo, path, content string) {
		e.exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size)
			SELECT sha256(v), substring(sha512(v) FROM 1 FOR 20), decode(md5(v), 'hex'), sha512(v), octet_length(v) FROM (SELECT $1::text::bytea AS v) c
			ON CONFLICT DO NOTHING`, content)
		e.exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size)
			SELECT r.id, $2, '', 'file', sha256($3::text::bytea), octet_length($3::text::bytea) FROM repositories r WHERE r.key = $1`, repo, path, content)
	}
	file("npm-local", "a/-/a-1.0.0.tgz", "tarball a")
	file("npm-other", "a/-/a-1.0.0.tgz", "tarball a") // the same content in a member the registration does not distribute
	file("npm-local", "b/-/b-1.0.0.tgz", "tarball b")
	s.distribute()
	e.exec(`DELETE FROM repository_bastion rb USING repositories r WHERE r.id = rb.repository_id AND r.key = 'npm-other'`)
	digest := func(content string) string { h := sha256.Sum256([]byte(content)); return hex.EncodeToString(h[:]) }
	stats := func(repo, path string) (n int64, ago float64) {
		t.Helper()
		if e.number(`SELECT count(*) FROM item_download_stats s JOIN items i ON i.id = s.item_id JOIN repositories r ON r.id = i.repo_id
			WHERE r.key = $1 AND i.path = $2`, repo, path) == 0 {
			return 0, -1
		}
		n = e.number(`SELECT s.downloads FROM item_download_stats s JOIN items i ON i.id = s.item_id JOIN repositories r ON r.id = i.repo_id
			WHERE r.key = $1 AND i.path = $2`, repo, path)
		ago = float64(e.number(`SELECT (extract(epoch FROM now() - s.last_download_at) * 1000)::bigint FROM item_download_stats s
			JOIN items i ON i.id = s.item_id JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2`, repo, path)) / 1000
		return n, ago
	}

	replica := time.Now().Add(-2 * time.Hour) // the replica's clock
	report := iface.ServedReport{ID: "4b1f6c2e-8d3a-4e5f-9a1b-2c3d4e5f6a70", SentAt: replica, Rows: []iface.ServedRow{
		{Repository: "it/npm-all", SHA256: digest("tarball a"), Count: 3, Last: replica.Add(-90 * time.Second)},
		{Repository: "it/npm-local", SHA256: digest("tarball b"), Count: 2, Last: replica.Add(-30 * time.Second)},
		{Repository: "it/npm-other", SHA256: digest("tarball a"), Count: 5, Last: replica},
		{Repository: "it/unknown", SHA256: digest("tarball a"), Count: 7, Last: replica},
		{Repository: "it/npm-local", SHA256: digest("never stored"), Count: 11, Last: replica},
	}}
	for i := range 2 {
		if rp := s.iface(bst, http.MethodPost, iface.PathDownloads, iface.DownloadsRequest{Served: &report}); rp.Status != http.StatusNoContent {
			t.Fatalf("delivery %d: %d %s", i+1, rp.Status, rp.Body)
		}
	}
	if n, ago := stats("npm-local", "a/-/a-1.0.0.tgz"); n != 3 || ago < 85 || ago > 120 {
		t.Errorf("a through the virtual repository: %d downloads, last %.1f s ago; want 3, about 90 s", n, ago)
	}
	if n, ago := stats("npm-local", "b/-/b-1.0.0.tgz"); n != 2 || ago < 25 || ago > 60 {
		t.Errorf("b: %d downloads, last %.1f s ago; want 2, about 30 s", n, ago)
	}
	if n, _ := stats("npm-other", "a/-/a-1.0.0.tgz"); n != 0 {
		t.Errorf("a member the registration does not distribute took %d downloads", n)
	}
	if n := e.number(`SELECT coalesce(sum(s.downloads), 0) FROM item_download_stats s JOIN items i ON i.id = s.item_id
		JOIN repositories r ON r.id = i.repo_id WHERE r.key IN ('npm-local', 'npm-other')`); n != 5 {
		t.Errorf("the items took %d downloads in all, want 5: content no item holds moved one", n)
	}
	if n := e.number(`SELECT count(*) FROM bastion_served WHERE bastion_id = $1::uuid AND reported_at > now() - interval '1 minute' AND lost_at IS NULL`, partnersID(e)); n != 1 {
		t.Errorf("the registration's time of report: %d rows", n)
	}

	lostAt := replica.Add(-10 * time.Minute)
	loss := iface.ServedReport{ID: "4b1f6c2e-8d3a-4e5f-9a1b-2c3d4e5f6a71", SentAt: replica, Rows: []iface.ServedRow{}, Lost: 4, LostLast: &lostAt}
	beat := iface.ServedReport{SentAt: replica, Rows: []iface.ServedRow{}}
	for _, r := range []iface.ServedReport{loss, beat} {
		if rp := s.iface(bst, http.MethodPost, iface.PathDownloads, iface.DownloadsRequest{Served: &r}); rp.Status != http.StatusNoContent {
			t.Fatalf("%d %s", rp.Status, rp.Body)
		}
	}
	if n := e.number(`SELECT count(*) FROM bastion_served WHERE lost_at BETWEEN now() - interval '11 minutes' AND now() - interval '9 minutes'`); n != 1 {
		t.Errorf("the loss was not placed ten minutes before the receipt")
	}
}

// partnersID is the ID of the registration partners.
func partnersID(e *env) string {
	return e.text(`SELECT id::text FROM principal WHERE kind = 'bastion' AND name = 'partners'`)
}
