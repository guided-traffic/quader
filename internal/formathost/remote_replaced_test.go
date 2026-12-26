package formathost

import (
	"context"
	"encoding/json"
	"maps"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_041_AReplacedFileIsRecordedWithBothSides: the event of a fill names the path, the removed digest and what each side states,
// and leaves out what one does not; a host without a recorder offers none. Unit tier, no I/O.
func TestR_REPO_041_AReplacedFileIsRecordedWithBothSides(t *testing.T) {
	trail := &traceTrail{}
	repo := &repository.Repository{Name: qname.Repo{Project: "p", Key: "files"}}
	a := newAdapter(capsFormat{}, repo, formats.RepoRef{ID: 1}, Deps{Bindings: NewBindings(), Audit: trail})
	held := formats.HeldFile{Path: "x", Size: 4, ETag: `"a"`, LastModified: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}
	if err := a.recordReplaced(nil)(context.Background(), formats.ReplacedFile{Held: held, Size: -1, ETag: `"b"`}); err != nil {
		t.Fatal(err)
	}
	if len(trail.events) != 1 {
		t.Fatalf("%d events, want 1", len(trail.events))
	}
	ev := trail.events[0]
	if ev.Type != audit.EventProxyUpstreamReplaced || ev.Actor.Kind != "system" || ev.Actor.Name != "proxy" || ev.Repository != "p/files" || ev.Path != "x" {
		t.Errorf("the event is %+v", ev)
	}
	var got map[string]any
	if err := json.Unmarshal(ev.Details, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"path": "x", "cachedSha256": "0000000000000000000000000000000000000000000000000000000000000000", "cachedSize": 4.0,
		"cachedEtag": `"a"`, "upstreamEtag": `"b"`, "cachedLastModified": "2026-12-01T12:00:00Z",
	}
	if !maps.Equal(got, want) {
		t.Errorf("the details are %v, want %v", got, want)
	}
	if newAdapter(capsFormat{}, repo, formats.RepoRef{ID: 1}, Deps{Bindings: NewBindings()}).recordReplaced(nil) != nil {
		t.Error("a host without a recorder offers to record")
	}
}
