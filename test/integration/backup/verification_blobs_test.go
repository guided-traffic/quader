//go:build integration

package backup

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/backup"
)

// TestR_UI_283_AVerificationsBlobsAreNamedByTheFilesThatHoldThem: the list of verifications reads the blobs its findings name as the
// installation holds them now, so the screen names a missing pool object by its file and keeps the digest a detail: a stored blob with
// its size, the first item outside the trash and how many hold it; a digest the installation does not store with no size and no item.
// Two items of 13 bytes, one row, about a second.
func TestR_UI_283_AVerificationsBlobsAreNamedByTheFilesThatHoldThem(t *testing.T) {
	ctx := context.Background()
	in := newInstall(t)
	d := in.mustUpload(in.repo, "docs/a-old.txt", "alpha-content")
	in.mustUpload(in.repo, "docs/notes.txt", "alpha-content")
	in.exec(`UPDATE quader.items SET trashed_at = now() WHERE path = 'docs/a-old.txt'`)
	gone := strings.Repeat("0b", 32)
	result, _ := json.Marshal(map[string]any{"findings": []map[string]string{
		{"kind": "missing", "object": d.Hex()}, {"kind": "missing", "object": gone + ".k-2026"}, {"kind": "missing", "object": "quader/marker.json"},
	}})
	store := backup.NewPGStore(in.web)
	if err := store.Record(ctx, backup.NewVerification{
		ID: "0193a000-0000-7000-8000-0000000000b1", Trigger: backup.TriggerManual, Scope: backup.ScopeAll, Target: "s3://it/x", Pod: "it",
		QuaderVersion: "0.1.0", State: backup.StateCompleted, FindingsCount: 3, Result: result,
	}); err != nil {
		t.Fatal(err)
	}
	rows, err := store.ListVerifications(ctx, backup.VerificationFilter{Limit: 10})
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows = %+v, %v", rows, err)
	}
	b := rows[0].Blobs
	if len(b) != 2 || b[0].SHA256 != d.Hex() || b[0].Size != 13 || b[0].Items != 2 || b[0].First == nil ||
		b[0].First.Path != "docs/notes.txt" || b[0].First.Trashed || b[0].First.Project != "it" || b[0].First.Repository != "generic-local" {
		t.Fatalf("the held blob = %+v (first %+v)", b, firstOf(b))
	}
	if b[1].SHA256 != gone || b[1].Size != -1 || b[1].Items != 0 || b[1].First != nil {
		t.Errorf("the blob the installation does not store = %+v", b[1])
	}
}

func firstOf(b []backup.HeldBlob) *backup.BlobItem {
	if len(b) == 0 {
		return nil
	}
	return b[0].First
}
