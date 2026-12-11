package sync

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// grypeListing is a listing as the publisher writes it (grype.anchore.io/databases/v6/latest.json on 2026-12-11), for the archive body.
func grypeListing(name string, body []byte) []byte {
	sum := sha256.Sum256(body)
	return fmt.Appendf(nil, `{"status":"active","schemaVersion":"v6.1.10","built":"2026-12-11T04:31:12Z","path":%q,"checksum":"sha256:%s"}`,
		name, hex.EncodeToString(sum[:]))
}

// R-VULN-058: the listing is untrusted (the publisher's, or an operator's upload), so the run reads it only for the schema it knows, an
// archive name of one segment ending in .tar.zst beside the listing, a SHA-256 and a build time; anything else is refused.
func TestR_VULN_058_TheListingNamesOneArchiveBesideItWithItsChecksum(t *testing.T) {
	body := []byte("archive")
	l, err := ParseGrypeListing(grypeListing("vulnerability-db_v6.1.10_2026-12-11T04:31:12Z_1765427472.tar.zst", body))
	sum := sha256.Sum256(body)
	if err != nil || l.Digest() != "sha256:"+hex.EncodeToString(sum[:]) || l.Built.IsZero() || l.SchemaVersion != "v6.1.10" {
		t.Fatalf("%+v %v", l, err)
	}
	upper, err := ParseGrypeListing([]byte(strings.Replace(string(grypeListing("a.tar.zst", body)), hex.EncodeToString(sum[:]), strings.ToUpper(hex.EncodeToString(sum[:])), 1)))
	if err != nil || upper.Checksum != l.Checksum {
		t.Errorf("an upper-case checksum: %q %v", upper.Checksum, err)
	}
	valid := string(grypeListing("a.tar.zst", body))
	for name, listing := range map[string]string{
		"the schema v5":                strings.Replace(valid, `"v6.1.10"`, `"v5.0.2"`, 1),
		"the schema v7":                strings.Replace(valid, `"v6.1.10"`, `"v7.0.0"`, 1),
		"an archive in another folder": strings.Replace(valid, `"a.tar.zst"`, `"../a.tar.zst"`, 1),
		"an archive in a subfolder":    strings.Replace(valid, `"a.tar.zst"`, `"x/a.tar.zst"`, 1),
		"an address as the archive":    strings.Replace(valid, `"a.tar.zst"`, `"https://evil.example/a.tar.zst"`, 1),
		"an archive of another kind":   strings.Replace(valid, `"a.tar.zst"`, `"a.tar.gz"`, 1),
		"a checksum of another kind":   strings.Replace(valid, `"sha256:`, `"sha512:`, 1),
		"a short checksum":             strings.Replace(valid, hex.EncodeToString(sum[:]), "abc", 1),
		"no build time":                strings.Replace(valid, `"built":"2026-12-11T04:31:12Z",`, "", 1),
		"no JSON":                      "<html>",
		"a listing of 64 KiB and more": valid + strings.Repeat(" ", maxGrypeListing),
	} {
		if _, err := ParseGrypeListing([]byte(listing)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if u, err := archiveURL("https://grype.anchore.io/databases/v6/latest.json?x=1#y", "a.tar.zst"); err != nil || u != "https://grype.anchore.io/databases/v6/a.tar.zst" {
		t.Errorf("the archive's address %q %v", u, err)
	}
}

// grypeFiles is a database repository in memory that checks what it is given against the SHA-256 it is told, as the item store's Put does.
type grypeFiles struct {
	files map[string][]byte
	puts  []string
}

func (r *grypeFiles) Stat(_ context.Context, path string) (*MirrorItem, error) {
	b, ok := r.files[path]
	if !ok {
		return nil, nil
	}
	return &MirrorItem{Size: int64(len(b)), SHA256: sha256.Sum256(b), Open: func(context.Context) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(b)), nil
	}}, nil
}

func (r *grypeFiles) Put(_ context.Context, path string, body io.Reader, _, limit int64, want [32]byte) error {
	b, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return err
	}
	if int64(len(b)) > limit {
		return errs.E(errs.TooLarge, errs.CodeArchiveTooLarge, "the body is larger than the limit")
	}
	if sha256.Sum256(b) != want {
		return ErrGrypeDigestMismatch
	}
	r.files[path] = b
	r.puts = append(r.puts, path)
	return nil
}

func (r *grypeFiles) Prune(context.Context, string, []string) (int, error) { return 0, nil }

// R-VULN-058, ADR-372: the task writes the publisher's archive before the listing that names it, so that the repository never holds a
// listing of an archive it does not hold; an archive the repository holds with the listing's checksum is not fetched again, and a
// listing it holds is not written again. An archive that is not the listing's checksum, and one larger than the limit, are not stored
// and fail the run with their codes; the repository then still holds the listing before.
func TestR_VULN_058_TheFetchWritesTheArchiveThenTheListingAndNothingTwice(t *testing.T) {
	archive := []byte("zstd archive of a SQLite file")
	listing := grypeListing("db.tar.zst", archive)
	served := archive
	var archiveGets atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/databases/v6/latest.json":
			_, _ = w.Write(listing)
		case "/databases/v6/db.tar.zst":
			archiveGets.Add(1)
			_, _ = w.Write(served)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	s := &Service{o: Options{HTTP: srv.Client()}, log: slog.New(slog.DiscardHandler)}
	listingURL := srv.URL + "/databases/v6/latest.json"

	repo := &grypeFiles{files: map[string][]byte{}}
	fetched, err := s.fetchGrype(t.Context(), repo, listingURL, 1<<20)
	if err != nil || !fetched || strings.Join(repo.puts, " ") != "v6/db.tar.zst v6/latest.json" {
		t.Fatalf("the first fetch: %v %v, writes %v", fetched, err, repo.puts)
	}
	l, err := s.storedGrypeListing(t.Context(), repo, "upstream/scanner-grype v6/latest.json")
	if err != nil || l.Path != "db.tar.zst" {
		t.Fatalf("the stored listing %+v %v", l, err)
	}
	if _, err := s.fetchGrype(t.Context(), repo, listingURL, 1<<20); err != nil || len(repo.puts) != 2 || archiveGets.Load() != 1 {
		t.Fatalf("the second fetch: %v, writes %v, %d archive requests", err, repo.puts, archiveGets.Load())
	}

	served = []byte("another archive")
	empty := &grypeFiles{files: map[string][]byte{}}
	_, err = s.fetchGrype(t.Context(), empty, listingURL, 1<<20)
	if e := asError(err); e.Code != errs.CodeArchiveDigestMismatch || len(empty.files) != 0 {
		t.Fatalf("an archive that is not the checksum: %v, stored %v", err, empty.puts)
	}
	served = archive
	_, err = s.fetchGrype(t.Context(), empty, listingURL, 4)
	if e := asError(err); e.Code != errs.CodeArchiveTooLarge || len(empty.files) != 0 {
		t.Fatalf("an archive over the limit: %v, stored %v", err, empty.puts)
	}

	// Without a listing in the repository (an operator who has not uploaded one) the run fails with database_missing and says what to upload.
	_, err = s.storedGrypeListing(t.Context(), empty, "ops/grype v6/latest.json")
	if e := asError(err); e.Code != errs.CodeDatabaseMissing || !strings.Contains(e.Detail, "upload v6/latest.json") {
		t.Fatalf("no listing: %v", err)
	}
}
