package cache

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/metrics"
)

func testKey() []byte { return bytes.Repeat([]byte{7}, MinKeyBytes) }

func TestR_BAS_032_ASignedEntryVerifiesUnderItsKeyOnly(t *testing.T) {
	s, err := NewSigner(testKey())
	if err != nil {
		t.Fatal(err)
	}
	e := Entry{
		Kind: EntryArtifact, SHA256: "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08", Size: 12,
		Header: http.Header{"Etag": {`"9f86"`}}, Repository: "web/npm-all", Status: 200, ValidatedAt: time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC),
	}
	rec, err := s.SignEntry("/api/npm/web/npm-all/lodash/-/lodash-4.17.21.tgz", e)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.VerifyEntry("/api/npm/web/npm-all/lodash/-/lodash-4.17.21.tgz", rec)
	if err != nil || got.SHA256 != e.SHA256 || got.Repository != "web/npm-all" || !got.ValidatedAt.Equal(e.ValidatedAt) {
		t.Fatalf("round trip: %+v %v", got, err)
	}
	// Moved to another cache key, signed by another key, altered by one byte: all refused.
	if _, err := s.VerifyEntry("/api/npm/web/npm-all/other", rec); !errors.Is(err, ErrBadSignature) {
		t.Errorf("an entry under another cache key: %v", err)
	}
	other, _ := NewSigner(bytes.Repeat([]byte{8}, MinKeyBytes))
	if _, err := other.VerifyEntry("/api/npm/web/npm-all/lodash/-/lodash-4.17.21.tgz", rec); !errors.Is(err, ErrBadSignature) {
		t.Errorf("an entry under another key: %v", err)
	}
	tampered := bytes.Replace(rec, []byte("web/npm-all"), []byte("npm-evi"), 1)
	if _, err := s.VerifyEntry("/api/npm/web/npm-all/lodash/-/lodash-4.17.21.tgz", tampered); !errors.Is(err, ErrBadSignature) {
		t.Errorf("an altered entry: %v", err)
	}
	if _, err := s.Verify(DomainAnswer, "/x", s.Sign(DomainEntry, "/x", []byte("{}"))); !errors.Is(err, ErrBadSignature) {
		t.Errorf("a record of one domain accepted as another: %v", err)
	}
	if _, err := s.VerifyEntry("/x", []byte("no separator")); !errors.Is(err, ErrBadSignature) {
		t.Errorf("a record without a signature: %v", err)
	}
}

func TestR_BAS_032_AShortKeyIsRefused(t *testing.T) {
	if _, err := NewSigner([]byte("short")); err == nil {
		t.Fatal("a 5-byte key was accepted")
	}
}

func TestR_BAS_030_KeyHashIsTheSHA256OfTheCacheKey(t *testing.T) {
	if got := KeyHash(""); got != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
		t.Fatalf("KeyHash(\"\") = %s", got)
	}
}

// TestR_BAS_032_TheCacheIsNotOpenedWithoutASigner: no cache serves from unsigned records, whatever its backend (Q-BAS-98).
func TestR_BAS_032_TheCacheIsNotOpenedWithoutASigner(t *testing.T) {
	for _, backend := range []string{"volume", "bucket"} {
		cfg := testConfig(filepath.Join(t.TempDir(), "volume"))
		cfg.Backend = backend
		if _, err := New(context.Background(), cfg, nil, Options{}); !errors.Is(err, ErrNoSigner) {
			t.Errorf("%s: %v, want ErrNoSigner", backend, err)
		}
	}
}

// TestR_BAS_032_AnUnsignedRecordIsNeverUsed: an entry, the stored configuration and the catalogue's state record that carry no
// signature are refused as they lie on the volume; the entry is a miss, counted as stale and deleted.
func TestR_BAS_032_AnUnsignedRecordIsNeverUsed(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	data := payload(11, 400)
	r.fillObject(EntryArtifact, data)
	plain, err := json.Marshal(r.entry(EntryArtifact, data))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Backend().PutEntry(ctx, KeyHash("/k"), plain); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.LookupEntry(ctx, "/k"); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unsigned entry: %v, want a miss", err)
	}
	if evictions(t, r.m, metrics.EvictStale) != 1 {
		t.Error("the unsigned entry was not counted as stale")
	}
	if _, err := r.Backend().GetEntry(ctx, KeyHash("/k")); !errors.Is(err, ErrNotFound) {
		t.Errorf("the unsigned entry was kept: %v", err)
	}
	if err := r.back.putConfiguration(ctx, []byte(`{"revision":17}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.LoadConfiguration(ctx); !errors.Is(err, ErrBadSignature) {
		t.Errorf("an unsigned configuration: %v, want ErrBadSignature", err)
	}
	if err := r.back.s.putBytes(ctx, r.back.catalogueState(), []byte(`{"cursor":17}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.LoadCatalogueState(ctx); !errors.Is(err, ErrBadSignature) {
		t.Errorf("an unsigned state record: %v, want ErrBadSignature", err)
	}
}
