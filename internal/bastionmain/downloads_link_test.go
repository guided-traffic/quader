package bastionmain

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/bastion/iface"
)

type linkUses struct{ ids []string }

func (l *linkUses) NoteUse(id string) { l.ids = append(l.ids, id) }

// TestR_BAS_139_ADownloadThroughALinkCountsForItsPublisher: a download a Bastion served from its cache through a link counts for the
// link's publisher whether or not downloads are recorded, and where they are its actor is the link by its ID; an event older than
// max_age or without a link's ID counts for no link.
func TestR_BAS_139_ADownloadThroughALinkCountsForItsPublisher(t *testing.T) {
	const id = "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e12"
	ev := oneEvent(now)
	ev.TokenID, ev.PrincipalID, ev.LinkID, ev.Path = "", "", id, "/files/-/x.msi"
	old := ev
	old.At = now.Add(-48 * time.Hour)
	for _, record := range []bool{false, true} {
		c, uses := &capture{}, &linkUses{}
		in := NewIntake(IntakeOptions{Audit: c, MaxBatch: 3, MaxAge: 24 * time.Hour, Record: record, Now: func() time.Time { return now }, Links: uses})
		if _, err := in.Accept(context.Background(), recogn, numbered(iface.DownloadsRequest{Events: []iface.DownloadEvent{ev, old, oneEvent(now)}})); err != nil {
			t.Fatal(err)
		}
		if len(uses.ids) != 1 || uses.ids[0] != id {
			t.Fatalf("record %v: the links counted %v", record, uses.ids)
		}
		evs := c.named(audit.EventArtifactDownloaded)
		if !record {
			if len(evs) != 0 {
				t.Fatalf("recorded %d events with recording off", len(evs))
			}
			continue
		}
		if len(evs) != 2 || evs[0].Actor.Kind != "link" || evs[0].Actor.TokenID != id || evs[0].Path != "/files/-/x.msi" {
			t.Fatalf("the events %+v", evs)
		}
	}
}
