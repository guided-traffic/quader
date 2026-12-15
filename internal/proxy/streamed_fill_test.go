package proxy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/http"
	"strconv"
	"testing"
	"time"

	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
)

// streamedHook is a format's fill hook that lets the artifact stream (StreamedFill, a Go module zip or a Debian package file) and
// answers with inspect once the body is spooled.
type streamedHook struct {
	sharingAdapter
	inspect func() error
}

func (streamedHook) InspectsFill(string) bool { return true }
func (streamedHook) StreamsFill(string) bool  { return true }

func (a streamedHook) InspectFill(context.Context, string, *items.Spooled) (any, error) {
	return nil, a.inspect()
}

// TestR_REPO_041_AFillTheFormatInspectsWhileItStreamsKeepsItsTailUntilTheHookAccepts: an artifact whose fill hook streams reaches the
// client that leads its fetch while it arrives, all but the withheld tail, and the hook runs on the spooled whole with that tail still
// held; a refusal (a Go zip whose h1: hash the checksum database contradicts, formats/go.md Q-GO-46) leaves the client without the last
// 64 KiB and stores nothing, an acceptance releases them and commits. The engine of the large-file tests; bodies of 80 KiB; about 0.1 s.
func TestR_REPO_041_AFillTheFormatInspectsWhileItStreamsKeepsItsTailUntilTheHookAccepts(t *testing.T) {
	const size = 80 << 10
	w := newLargeWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Length", strconv.Itoa(size))
		_, _ = rw.Write(bodyOf(size))
	})
	refusal := errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "The hook refuses the body.")
	for i, c := range []struct {
		name   string
		answer error
	}{
		{"refused", refusal},
		{"accepted", nil},
	} {
		t.Run("R-REPO-041 "+c.name, func(t *testing.T) {
			inspecting, decide := make(chan struct{}), make(chan struct{})
			rq := w.artifact("mod/" + strconv.Itoa(i) + ".zip")
			rq.Adapter = streamedHook{inspect: func() error {
				close(inspecting)
				<-decide
				return c.answer
			}}
			commits := w.items.commits.Load()
			cw, results := w.client(rq)
			within(t, "the hook", 2*time.Second, inspecting)
			if n, _ := cw.got(); n != size-withheldTail {
				t.Errorf("the client has %d bytes while the hook runs, want all but the withheld tail (%d)", n, size-withheldTail)
			}
			close(decide)
			res := within(t, "the flight's end", 2*time.Second, results)
			n, _ := cw.got()
			e, _ := errs.As(res.err)
			switch {
			case c.answer != nil && (res.stored || e == nil || e.Code != errs.CodeUpstreamIntegrityMismatch):
				t.Fatalf("a refused body: %+v, want upstream_integrity_mismatch", res)
			case c.answer != nil && (n != size-withheldTail || w.items.commits.Load() != commits):
				t.Fatalf("a refused body: the client has %d bytes and %d commits, want %d and none", n, w.items.commits.Load()-commits, size-withheldTail)
			case c.answer == nil && (!res.stored || n != size):
				t.Fatalf("an accepted body: %+v, the client has %d bytes, want it stored and %d", res, n, size)
			}
		})
	}
}

// TestR_REPO_041_AStoredArtifactTheFormatFindsContradictedWritesTheSecurityEvent: the event a format asks for when it refuses a stored
// artifact whose bytes are not those it knows of it (a Go version's file its checksum database contradicts, formats/go.md Q-GO-45) is the
// event of a refused fill: proxy.integrity_mismatch about the repository, with the caller as its actor, the path and the stored bytes'
// SHA-256, and the mismatch is counted. The engine of the large-file tests with a recording audit; no upstream request; well under 0.1 s.
func TestR_REPO_041_AStoredArtifactTheFormatFindsContradictedWritesTheSecurityEvent(t *testing.T) {
	w := newLargeWorld(t, func(http.ResponseWriter, *http.Request) { t.Error("the upstream was asked") })
	rec := &hsRecorder{}
	w.e.o.Audit = rec
	rq := w.artifact("mod/@v/v1.0.0.zip")
	rq.Caller = CallerFacts{Actor: audit.Actor{Kind: "user", ID: "u-1", Name: "alice"}, Source: audit.Source{ClientAddr: "198.51.100.7"}, Endpoint: "go"}
	sum := sha256.Sum256([]byte("stored"))
	w.e.IntegrityMismatch(t.Context(), rq, sum[:])

	rec.mu.Lock()
	defer rec.mu.Unlock()
	if len(rec.events) != 1 {
		t.Fatalf("%d events, want one", len(rec.events))
	}
	ev := rec.events[0]
	var details map[string]string
	if err := json.Unmarshal(ev.Details, &details); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"path": rq.Path, "computedSha256": hex.EncodeToString(sum[:])}
	if ev.Type != audit.EventProxyIntegrityMismatch || ev.Outcome != audit.Failure || ev.Actor != rq.Caller.Actor || ev.Source != rq.Caller.Source ||
		ev.Endpoint != "go" || ev.Repository != w.rem.Repo.Name.String() || ev.Path != rq.Path || !maps.Equal(details, want) {
		t.Errorf("the event is %+v with the details %v, want %s about %s with %v", ev, details, audit.EventProxyIntegrityMismatch, rq.Path, want)
	}
	var m dto.Metric
	if err := w.e.m.integrity.WithLabelValues(w.rem.Repo.Name.String(), "mismatch").Write(&m); err != nil || m.GetCounter().GetValue() != 1 {
		t.Errorf("the integrity metric counts %v mismatches (%v), want one", m.GetCounter().GetValue(), err)
	}
}
