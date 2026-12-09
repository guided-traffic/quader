//go:build integration

package oci

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// replay applies one oci.manifest.deleted entry to the database the way the replayer does, in a transaction of its own, without a
// change log: the entries here change nothing.
func (e *env) replay(entry any) journal.Result {
	e.t.Helper()
	h, ok := journal.HandlerFor(audit.EventOCIManifestDeleted)
	if !ok {
		e.t.Fatal("no replay handler for oci.manifest.deleted")
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		e.t.Fatal(err)
	}
	h32 := testenv.RandHex(16)
	id := h32[:8] + "-" + h32[8:12] + "-4" + h32[13:16] + "-8" + h32[17:20] + "-" + h32[20:]
	at := time.Now().Add(-time.Minute)
	o := journal.Object{V: journal.Version, ID: id, At: at.UTC(), Event: audit.EventOCIManifestDeleted, Entry: raw}
	if _, err := o.Encode(); err != nil {
		e.t.Fatalf("object: %v", err)
	}
	var res journal.Result
	err = e.db.InTx(context.Background(), func(tx meta.Tx) error {
		var err error
		res, err = h.Apply(context.Background(), tx, journal.Env{Now: time.Now(), RestoredTo: at.Add(-time.Hour)}, o)
		return err
	})
	if err != nil {
		e.t.Fatalf("replay: %v", err)
	}
	return res
}

// TestReplayReportsWhatTheRestoredRepositoryDoesNotHold: an entry about a manifest the repository does not hold, in a repository
// that is not a local OCI repository, or with other bytes is "subject unknown" and changes nothing; an entry that is no entry is skipped.
//
// Mechanism of R-OCI-033, not a proof of its criteria: it checks a data-port read; the criteria are the restore drill and the
// refusals for a withheld image.
func TestReplayReportsWhatTheRestoredRepositoryDoesNotHold(t *testing.T) {
	e := newEnv(t)
	other := e.repository("oci-other", "local", "oci")
	cache := e.repository("oci-remote", "remote", "oci")
	npm := e.repository("npm-local", "local", "npm")
	held := e.manifestIn(e.repoID, "app", `{"image":"held"}`, nil, "")
	rowOnly := sum(`{"image":"row without item"}`)
	e.put(rows.ManifestInput{Manifest: rows.Manifest{Name: "app", Digest: rowOnly, MediaType: manifestType, Size: 1}})
	text := func(d [32]byte) string { return "sha256:" + hex.EncodeToString(d[:]) }
	const actor = "5b2a0c0e-0000-4000-8000-000000000001"
	entry := func(repo int64, name string, d [32]byte) map[string]any {
		return map[string]any{"repository": repo, "name": name, "digest": text(d), "actorId": actor}
	}
	unknown := map[string]map[string]any{
		"a manifest the repository never held":           entry(e.repoID, "app", sum(`{"image":"never stored"}`)),
		"a row whose item is not stored":                 entry(e.repoID, "app", rowOnly),
		"the digest under another image name":            entry(e.repoID, "other", held),
		"the digest in another repository":               entry(other, "app", held),
		"a remote repository":                            entry(cache, "app", held),
		"a repository of another format":                 entry(npm, "app", held),
		"a repository that does not exist":               entry(987654321, "app", held),
		"a digest whose item holds other bytes (forged)": entry(e.repoID, "app", sum("other bytes")),
	}
	for what, en := range unknown {
		if res := e.replay(en); res.Outcome != journal.SubjectUnknown {
			t.Errorf("%s: outcome %q", what, res.Outcome)
		}
	}
	skipped := map[string]any{
		"no repository":    map[string]any{"name": "app", "digest": text(held)},
		"no name":          map[string]any{"repository": e.repoID, "digest": text(held)},
		"a name too long":  map[string]any{"repository": e.repoID, "name": strings.Repeat("a", 256), "digest": text(held)},
		"no digest":        map[string]any{"repository": e.repoID, "name": "app"},
		"a digest of md5":  map[string]any{"repository": e.repoID, "name": "app", "digest": "md5:abc"},
		"an upper-case id": map[string]any{"repository": e.repoID, "name": "app", "digest": strings.ToUpper(text(held))},
	}
	for what, en := range skipped {
		if res := e.replay(en); res.Outcome != journal.Skipped {
			t.Errorf("%s: outcome %q", what, res.Outcome)
		}
	}
	if n := e.st.Number(`SELECT count(*) FROM oci_tombstones`); n != 0 {
		t.Errorf("%d marks after entries that name nothing a repository holds", n)
	}
	// A route serves the manifest while its item is live and unmarked; that it refuses a marked one is ocilocal's replay test.
	if n := e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND path = $2 AND trashed_at IS NULL`, e.repoID, "app/_manifests/"+text(held)); n != 1 {
		t.Error("the manifest the entries named is no longer stored")
	}
}
