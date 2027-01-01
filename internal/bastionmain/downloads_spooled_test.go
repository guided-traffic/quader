package bastionmain

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/errs"
)

// memLedger is [SpooledIDs] in memory, as the table keeps it.
type memLedger struct {
	mu    sync.Mutex
	until map[string]time.Time
	calls int
	fail  error
}

func (l *memLedger) Fresh(_ context.Context, ids []string, keepUntil []time.Time) (map[string]bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls++
	if l.fail != nil {
		return nil, l.fail
	}
	if l.until == nil {
		l.until = map[string]time.Time{}
	}
	fresh := map[string]bool{}
	for i, id := range ids {
		if _, held := l.until[id]; !held {
			l.until[id], fresh[id] = keepUntil[i], true
		}
	}
	return fresh, nil
}

func spooledEvent(id string, at time.Time) iface.DownloadEvent {
	e := oneEvent(at)
	e.ID = id
	return e
}

const (
	idA = "6f1c2a3b-4d5e-4f60-8a1b-2c3d4e5f6a7b"
	idB = "7a2b3c4d-5e6f-4a1b-9c2d-3e4f5a6b7c8d"
)

// TestR_BAS_016_ASpooledEventIsRecordedOnceHoweverOftenItArrives (Q-BAS-546): a batch delivered twice records its spooled events once;
// an ID twice in one batch counts once; a repeat is not counted as dropped and not for a link; the ID is kept until the event is older
// than max_age. A batch that mixes such events with others is refused: each event is taken once by its ID or by its batch's number.
func TestR_BAS_016_ASpooledEventIsRecordedOnceHoweverOftenItArrives(t *testing.T) {
	at := now.Add(-time.Hour)
	c, ledger := &capture{}, &memLedger{}
	in := NewIntake(IntakeOptions{Audit: c, MaxBatch: 3, MaxAge: 24 * time.Hour, Record: true, Now: func() time.Time { return now }, Spooled: ledger})
	batch := iface.DownloadsRequest{Events: []iface.DownloadEvent{spooledEvent(idA, at), spooledEvent(idA, at), spooledEvent(idB, at)}}
	for i, want := range []Outcome{{Recorded: 2, Repeated: 1}, {Repeated: 3}} {
		out, err := in.Accept(context.Background(), recogn, batch)
		if err != nil || out != want {
			t.Fatalf("delivery %d: %+v %v, want %+v", i+1, out, err, want)
		}
	}
	if n := len(c.named(audit.EventArtifactDownloaded)); n != 2 {
		t.Fatalf("%d events recorded, want each once", n)
	}
	mixed := iface.DownloadsRequest{Events: []iface.DownloadEvent{spooledEvent(idA, at), oneEvent(at)}}
	for _, req := range []iface.DownloadsRequest{mixed, numbered(mixed)} {
		if _, err := in.Accept(context.Background(), recogn, req); errs.KindOf(err) != errs.Invalid {
			t.Fatalf("a batch of both kinds: %v", err)
		}
	}
	if n := len(c.named(audit.EventBastionDownloadsDropped)); n != 0 {
		t.Fatalf("a repeat was counted as lost (%d events)", n)
	}
	if got := ledger.until[idA]; !got.Equal(at.Add(24 * time.Hour)) {
		t.Errorf("the ID is kept until %v, want the event's time plus max_age", got)
	}

	// A time ahead of the main installation's counts at most max_age ahead.
	if got := keepUntil(now.Add(100*time.Hour), now, 24*time.Hour); !got.Equal(now.Add(48 * time.Hour)) {
		t.Errorf("a far future event is kept until %v", got)
	}

	// A link's download counts for its publisher once, also with recording off.
	link := spooledEvent(idB, at)
	link.LinkID, link.TokenID, link.PrincipalID, link.Path = "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e12", "", "", "/files/-/x.msi"
	uses := &linkUses{}
	off := NewIntake(IntakeOptions{MaxBatch: 3, MaxAge: 24 * time.Hour, Now: func() time.Time { return now }, Links: uses, Spooled: &memLedger{}})
	for range 2 {
		if _, err := off.Accept(context.Background(), recogn, iface.DownloadsRequest{Events: []iface.DownloadEvent{link, spooledEvent(idA, at)}}); err != nil {
			t.Fatal(err)
		}
	}
	if len(uses.ids) != 1 {
		t.Fatalf("a spooled link download delivered twice counted %d uses", len(uses.ids))
	}
}

// TestR_BAS_016_ABatchThatIsRefusedOrFailsKeepsNoID (Q-BAS-546): an ID is kept only when nothing after it can fail, so a batch the
// budget refuses, or one whose ledger fails, is taken whole when it is sent again; an ID that is no canonical UUID breaks the
// contract of the event and is dropped and counted.
func TestR_BAS_016_ABatchThatIsRefusedOrFailsKeepsNoID(t *testing.T) {
	at := now.Add(-time.Hour)
	c, ledger := &capture{}, &memLedger{}
	budget := false
	in := NewIntake(IntakeOptions{
		Audit: c, MaxBatch: 3, MaxAge: 24 * time.Hour, Record: true, Now: func() time.Time { return now }, Spooled: ledger,
		Events: func(context.Context, string, int) (bool, time.Duration) { return budget, time.Second },
	})
	batch := iface.DownloadsRequest{Events: []iface.DownloadEvent{spooledEvent(idA, at)}}
	if _, err := in.Accept(context.Background(), recogn, batch); err == nil {
		t.Fatal("a batch beyond the budget was taken")
	}
	if ledger.calls != 0 {
		t.Fatal("a refused batch asked the ledger")
	}
	budget = true
	ledger.fail = errors.New("database down")
	if _, err := in.Accept(context.Background(), recogn, batch); err == nil {
		t.Fatal("a failed ledger was not reported")
	}
	ledger.fail = nil
	if out, err := in.Accept(context.Background(), recogn, batch); err != nil || out.Recorded != 1 {
		t.Fatalf("the batch sent again: %+v %v", out, err)
	}

	bad := spooledEvent("6F1C2A3B-4D5E-4F60-8A1B-2C3D4E5F6A7B", at)
	out, err := in.Accept(context.Background(), recogn, iface.DownloadsRequest{Events: []iface.DownloadEvent{bad}})
	if err != nil || out.Invalid != 1 || out.Recorded != 0 {
		t.Fatalf("an ID that is no canonical UUID: %+v %v", out, err)
	}
}
