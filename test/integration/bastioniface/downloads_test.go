//go:build integration

package bastioniface

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/limits/usage"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/qname"
)

func downloadEvent(i int, at time.Time) iface.DownloadEvent {
	return iface.DownloadEvent{
		At: at, TokenID: "0192f1c4-0000-7000-8000-0000000000e1", PrincipalID: "0192f1c4-0000-7000-8000-0000000000e2",
		ClientAddress: "203.0.113." + strconv.Itoa(10+i%5), Repository: "it/npm-all",
		Path:   "/api/npm/it/npm-all/pkg-" + strconv.Itoa(i) + "/-/pkg-" + strconv.Itoa(i) + "-1.0.0.tgz",
		SHA256: strings.Repeat("9f", 31) + strconv.Itoa(10+i), UserAgent: "npm/11.20.0 node/v24.0.0", Replica: "quader-bastion-7d9c-x2k4q",
	}
}

// numbered gives a batch the number n of one replica's stream (Q-BAS-30161).
func numbered(n int64, req iface.DownloadsRequest) iface.DownloadsRequest {
	req.Stream, req.Sequence = "0193a0c4-0000-4000-8000-000000000001", n
	return req
}

func downloadsFixture(t *testing.T, o siteOpts) (*site, *env, string) {
	e := newEnv(t)
	s := e.newSite(o)
	return s, e, s.registered("partners", e.registration("partners"))
}

// TestR_BAS_016_AWarmInstallIsTwentyArtifactDownloadedEventsOfTheBastionOrigin is the first acceptance criterion
// of R-BAS-016, as far as it needs no Bastion: twenty events in one batch become twenty artifact.downloaded rows
// with origin bastion, the callers' token ID and client address, the repository, the path and the time the
// Bastion reports.
func TestR_BAS_016_AWarmInstallIsTwentyArtifactDownloadedEventsOfTheBastionOrigin(t *testing.T) {
	s, e, bst := downloadsFixture(t, siteOpts{recordDownloads: true})
	at := time.Now().Add(-5 * time.Second).UTC().Truncate(time.Millisecond)
	events := make([]iface.DownloadEvent, 20)
	for i := range events {
		events[i] = downloadEvent(i, at)
	}
	rp := s.iface(bst, http.MethodPost, iface.PathDownloads, numbered(1, iface.DownloadsRequest{Events: events}))
	if rp.Status != http.StatusNoContent || len(rp.Body) != 0 || rp.Header.Get(iface.HeaderInterface) != strconv.Itoa(iface.InterfaceVersion) {
		t.Fatalf("%d %s %v", rp.Status, rp.Body, rp.Header)
	}
	waitFor(t, "twenty artifact.downloaded events", 10*time.Second, func() bool {
		return e.number("SELECT count(*) FROM audit_event WHERE action = 'artifact.downloaded' AND details->>'origin' = 'bastion'") == 20
	})
	if n := e.number(`SELECT count(*) FROM audit_event WHERE action = 'artifact.downloaded' AND details->>'bastion' = 'partners'
		AND details->>'replica' = 'quader-bastion-7d9c-x2k4q' AND token_id = '0192f1c4-0000-7000-8000-0000000000e1'::uuid
		AND actor_id = '0192f1c4-0000-7000-8000-0000000000e2'::uuid AND repository = 'it/npm-all' AND user_agent = 'npm/11.20.0 node/v24.0.0'
		AND host(source_ip) LIKE '203.0.113.%' AND path LIKE '/api/npm/it/npm-all/pkg-%' AND details->>'sha256' ~ '^[0-9a-f]{64}$'
		AND details->>'path' = path`); n != 20 {
		t.Errorf("%d of 20 events have the fields of R-BAS-016", n)
	}
	if n := e.number("SELECT count(*) FROM audit_event WHERE action = 'artifact.downloaded' AND abs(extract(epoch FROM occurred_at) - $1) < 0.01", float64(at.UnixMilli())/1000); n != 20 {
		t.Errorf("%d of 20 events carry the time the Bastion reported", n)
	}
	if n := e.number("SELECT count(*) FROM audit_event WHERE action = 'bastion.downloads.dropped'"); n != 0 {
		t.Errorf("%d bastion.downloads.dropped events for a batch that lost nothing", n)
	}
}

// TestR_BAS_016_ADroppedCountIsOneEventAndTimesAreChecked: "dropped": 7 yields one bastion.downloads.dropped with
// count 7 and the period; an event in the future is recorded at the time of receipt, one older than max_age is
// dropped and counted in the same event.
func TestR_BAS_016_ADroppedCountIsOneEventAndTimesAreChecked(t *testing.T) {
	s, e, bst := downloadsFixture(t, siteOpts{recordDownloads: true, maxAge: time.Hour})
	since := time.Now().Add(-10 * time.Minute).UTC().Truncate(time.Second)
	future := time.Now().Add(3 * time.Hour)
	rp := s.iface(bst, http.MethodPost, iface.PathDownloads, numbered(1, iface.DownloadsRequest{
		Events:  []iface.DownloadEvent{downloadEvent(1, future), downloadEvent(2, time.Now().Add(-2*time.Hour))},
		Dropped: 7, DroppedSince: &since,
	}))
	if rp.Status != http.StatusNoContent {
		t.Fatalf("%d %s", rp.Status, rp.Body)
	}
	waitFor(t, "the events", 10*time.Second, func() bool {
		return e.number("SELECT count(*) FROM audit_event WHERE action IN ('artifact.downloaded', 'bastion.downloads.dropped')") == 2
	})
	if d := e.text("SELECT extract(epoch FROM now() - occurred_at)::text FROM audit_event WHERE action = 'artifact.downloaded'"); !strings.HasPrefix(d, "0.") && !strings.HasPrefix(d, "1.") && !strings.HasPrefix(d, "2.") {
		t.Errorf("an event from the future was recorded %s s ago, want the time of receipt", d)
	}
	if n := e.number(`SELECT count(*) FROM audit_event WHERE action = 'bastion.downloads.dropped' AND actor_type = 'bastion' AND actor_name = 'partners'
		AND (details->>'count')::int = 8 AND (details->>'reported')::int = 7 AND (details->>'expired')::int = 1 AND details->>'since' = $1`, since.Format(time.RFC3339)); n != 1 {
		t.Errorf("the dropped event: %d rows match", n)
	}
}

// TestR_BAS_016_WithoutRecordDownloadsTheOperationAnswers204AndRecordsNothing.
func TestR_BAS_016_WithoutRecordDownloadsTheOperationAnswers204AndRecordsNothing(t *testing.T) {
	s, e, bst := downloadsFixture(t, siteOpts{recordDownloads: false})
	since := time.Now().Add(-time.Minute).UTC()
	rp := s.iface(bst, http.MethodPost, iface.PathDownloads, numbered(1, iface.DownloadsRequest{Events: []iface.DownloadEvent{downloadEvent(1, time.Now())}, Dropped: 3, DroppedSince: &since}))
	if rp.Status != http.StatusNoContent {
		t.Fatalf("%d %s", rp.Status, rp.Body)
	}
	time.Sleep(2500 * time.Millisecond) // the writer flushes every second
	if n := e.number("SELECT count(*) FROM audit_event WHERE action IN ('artifact.downloaded', 'bastion.downloads.dropped')"); n != 0 {
		t.Errorf("%d events recorded with audit.record_downloads off", n)
	}
}

// TestR_BAS_016_ABatchAboveMaxBatchIsRefused: 422, nothing recorded; a body that does not read is 400.
func TestR_BAS_016_ABatchAboveMaxBatchIsRefused(t *testing.T) {
	s, e, bst := downloadsFixture(t, siteOpts{recordDownloads: true, maxBatch: 3})
	events := make([]iface.DownloadEvent, 4)
	for i := range events {
		events[i] = downloadEvent(i, time.Now())
	}
	if rp := s.iface(bst, http.MethodPost, iface.PathDownloads, numbered(1, iface.DownloadsRequest{Events: events})); rp.Status != http.StatusUnprocessableEntity {
		t.Errorf("four events with max_batch 3: %d %s", rp.Status, rp.Body)
	}
	if rp := s.iface(bst, http.MethodPost, iface.PathDownloads, numbered(1, iface.DownloadsRequest{Events: events[:3]})); rp.Status != http.StatusNoContent {
		t.Errorf("three events: %d %s", rp.Status, rp.Body)
	}
	if rp := s.iface(bst, http.MethodPost, iface.PathDownloads, `{"events":[],"dropped":0,"surprise":true}`); rp.Status != http.StatusBadRequest {
		t.Errorf("an unknown member: %d %s", rp.Status, rp.Body)
	}
	waitFor(t, "the three events", 10*time.Second, func() bool {
		return e.number("SELECT count(*) FROM audit_event WHERE action = 'artifact.downloaded'") == 3
	})
}

// TestR_BAS_016_ASpooledLineDeliveredTwiceIsRecordedOnce (Q-BAS-546): the same batch of spooled events, delivered twice (two replicas
// without Valkey on a shared bucket, or a crash between the rewrite of a spool file and the delete of the old one), gives one
// artifact.downloaded row per event.
func TestR_BAS_016_ASpooledLineDeliveredTwiceIsRecordedOnce(t *testing.T) {
	s, e, bst := downloadsFixture(t, siteOpts{recordDownloads: true})
	at := time.Now().Add(-5 * time.Second).UTC().Truncate(time.Millisecond)
	ids := []string{"6f1c2a3b-4d5e-4f60-8a1b-2c3d4e5f6a7b", "7a2b3c4d-5e6f-4a1b-9c2d-3e4f5a6b7c8d"}
	spooled := []iface.DownloadEvent{downloadEvent(1, at), downloadEvent(2, at)}
	spooled[0].ID, spooled[1].ID = ids[0], ids[1]
	batch := iface.DownloadsRequest{Events: spooled}
	for i := range 2 {
		if rp := s.iface(bst, http.MethodPost, iface.PathDownloads, batch); rp.Status != http.StatusNoContent {
			t.Fatalf("delivery %d: %d %s", i+1, rp.Status, rp.Body)
		}
	}
	// The writer keeps the order, so with the later event's row every row before it is there.
	if rp := s.iface(bst, http.MethodPost, iface.PathDownloads, numbered(1, iface.DownloadsRequest{Events: []iface.DownloadEvent{downloadEvent(3, at)}})); rp.Status != http.StatusNoContent {
		t.Fatalf("a later batch: %d %s", rp.Status, rp.Body)
	}
	waitFor(t, "the later event", 10*time.Second, func() bool {
		return e.number("SELECT count(*) FROM audit_event WHERE action = 'artifact.downloaded' AND path LIKE '%/pkg-3-%'") == 1
	})
	for _, pkg := range []string{"pkg-1", "pkg-2"} {
		if n := e.number("SELECT count(*) FROM audit_event WHERE action = 'artifact.downloaded' AND path LIKE '%/" + pkg + "-%'"); n != 1 {
			t.Errorf("the spooled event of %s has %d rows, want 1", pkg, n)
		}
	}
	if n := e.number("SELECT count(*) FROM bastion_spooled_event WHERE id = ANY($1::uuid[]) AND keep_until > now()", ids); n != 2 {
		t.Errorf("the ledger keeps %d of the two IDs", n)
	}
	if n := e.number("SELECT count(*) FROM audit_event WHERE action = 'bastion.downloads.dropped'"); n != 0 {
		t.Errorf("a repeat was counted as lost (%d events)", n)
	}
}

// linkCounts are the links whose downloads the intake counted.
type linkCounts []string

func (l *linkCounts) NoteUse(id string) { *l = append(*l, id) }

// TestR_BAS_016_ABatchSentAgainIsCountedOnce (Q-BAS-30161): a batch of one download through a link, one lost event and one usage row that
// arrives twice, the second time at another replica of the main installation, gives one audit event, one loss, one use of the link and
// one usage row; its state is taken each time. The next number counts.
func TestR_BAS_016_ABatchSentAgainIsCountedOnce(t *testing.T) {
	e := newEnv(t)
	s := e.newSite(siteOpts{})
	bid := e.registration("partners")
	links, rows := &linkCounts{}, usage.NewBuffer(usage.Options{Runner: s.db, Interval: time.Hour})
	rec := &capture{writer: s.writer}
	replica := func() *bastionmain.Intake {
		return bastionmain.NewIntake(bastionmain.IntakeOptions{
			DB: s.db, Audit: rec, MaxBatch: 10, MaxAge: time.Hour, Record: true, Links: links, Batches: s.db, Spooled: bastionmain.NewSpooledLedger(s.db),
			Usage: bastionmain.UsageOptions{Sink: rows, Writer: s.db},
		})
	}
	at := time.Now().UTC()
	ev := downloadEvent(1, at)
	ev.TokenID, ev.PrincipalID, ev.LinkID, ev.Path = "", "", "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e12", "/files/-/x.msi"
	batch := func(n int64) iface.DownloadsRequest {
		return numbered(n, iface.DownloadsRequest{
			Events: []iface.DownloadEvent{ev}, Dropped: 1, DroppedSince: &at,
			Usage: iface.UsageReport{BucketSeconds: 300, Rows: []iface.UsageRow{{BucketStart: at.Truncate(5 * time.Minute), Subject: "anonymous:203.0.113.7", Repository: "it/npm-all", Requests: 3}}},
		})
	}
	send := func(in *bastionmain.Intake, n int64, repeated bool) {
		t.Helper()
		out, err := in.Accept(context.Background(), bastionmain.Recognition{Bastion: "partners", BastionID: bid, Replica: "bastion-0", Interface: iface.InterfaceVersion}, batch(n))
		if err != nil || out.BatchRepeated != repeated || (out.Repeated == 1) != repeated || (out.Recorded == 1) == repeated {
			t.Fatalf("number %d: %+v %v", n, out, err)
		}
	}
	counted := func(want int64) {
		t.Helper()
		if err := rows.Flush(context.Background()); err != nil {
			t.Fatal(err)
		}
		downloaded, lost := len(rec.named(audit.EventArtifactDownloaded)), len(rec.named(audit.EventBastionDownloadsDropped))
		requests := e.number("SELECT coalesce(sum(requests), 0) FROM usage_bucket WHERE granularity = '5m'")
		if int64(downloaded) != want || int64(lost) != want || int64(len(*links)) != want || requests != 3*want {
			t.Errorf("%d downloads, %d losses, %d uses of the link, %d requests, want %d, %d, %d and %d", downloaded, lost, len(*links), requests, want, want, want, 3*want)
		}
	}
	one := replica()
	send(one, 1, false)
	send(replica(), 1, true)
	counted(1)
	send(one, 2, false)
	send(one, 1, true)
	counted(2)
}

// unsure is a runner whose transactions commit, and that does then what its function does: a request that ends, or an answer to the commit
// that is lost.
type unsure struct {
	meta.Runner
	then func() error
}

func (u *unsure) InTx(ctx context.Context, fn func(meta.Tx) error) error {
	if err := u.Runner.InTx(ctx, fn); err != nil {
		return err
	}
	return u.then()
}

// TestR_BAS_016_ABatchWhoseNumberIsStoredIsCountedWhole (Q-BAS-30161): once a batch's number is stored, the batch is counted with its
// package and its repository also when the request ends at that moment, and also when the database's answer to the commit is lost, and the
// batch sent again is a repeat. A number another delivery stored meanwhile is not this one's.
func TestR_BAS_016_ABatchWhoseNumberIsStoredIsCountedWhole(t *testing.T) {
	e := newEnv(t)
	s := e.newSite(siteOpts{})
	r := bastionmain.Recognition{Bastion: "partners", BastionID: e.registration("partners"), Replica: "bastion-0", Interface: iface.InterfaceVersion}
	at := time.Now().UTC()
	// send hands the batch n to an intake whose first transaction with the number is followed by then, and the batch again.
	send := func(n int64, then func(end func()) error) (events []audit.Event, rows deltas, again bastionmain.Outcome, first error) {
		t.Helper()
		ctx, end := context.WithCancel(context.Background())
		defer end()
		rec, calls := &capture{writer: s.writer}, 0
		in := bastionmain.NewIntake(bastionmain.IntakeOptions{
			DB: s.db, Audit: rec, MaxBatch: 10, MaxAge: time.Hour, Record: true,
			Batches: &unsure{Runner: s.db, then: func() error {
				if calls++; calls > 1 {
					return nil
				}
				return then(end)
			}},
			Unit: func(ctx context.Context, _, _ string) (string, string, string) {
				if ctx.Err() != nil {
					return "", "", ""
				}
				return "pkg-1", "1.0.0", "pkg-1@1.0.0"
			},
			Usage: bastionmain.UsageOptions{Sink: &rows, Writer: s.db, Repository: func(ctx context.Context, _ qname.Repo) (int64, bool) {
				if ctx.Err() != nil {
					return 0, false
				}
				return 7, true
			}},
		})
		req := numbered(n, iface.DownloadsRequest{
			Events: []iface.DownloadEvent{downloadEvent(1, at)},
			Usage:  iface.UsageReport{BucketSeconds: 300, Rows: []iface.UsageRow{{BucketStart: at.Truncate(5 * time.Minute), Subject: "anonymous:203.0.113.7", Repository: "it/npm-all", Requests: 3}}},
		})
		_, first = in.Accept(ctx, r, req)
		events = rec.named(audit.EventArtifactDownloaded)
		counted := slices.Clone(rows)
		again, err := in.Accept(context.Background(), r, req)
		if err != nil {
			t.Fatal(err)
		}
		return events, counted, again, first
	}
	lost := func(func()) error { return postgres.Unavailable(postgres.ErrOutcomeUnknown) }
	for i, then := range []func(func()) error{func(end func()) error { end(); return nil }, lost} {
		events, rows, again, err := send(int64(i+1), then)
		if err != nil || len(events) != 1 || !strings.Contains(string(events[0].Details), `"package":"pkg-1"`) || len(rows) != 1 || rows[0].RepoID != 7 {
			t.Errorf("case %d: counted %+v and %+v: %v", i+1, events, rows, err)
		}
		if !again.BatchRepeated {
			t.Errorf("case %d: sent again: %+v", i+1, again)
		}
	}
	events, rows, _, err := send(3, func(end func()) error {
		e.exec("UPDATE bastion_usage_report SET reported_at = now()")
		return lost(end)
	})
	if err == nil || len(events) != 0 || len(rows) != 0 {
		t.Errorf("the number is another delivery's, and %d events and %d rows were counted: %v", len(events), len(rows), err)
	}
}

// deltas are the usage rows the intake handed on.
type deltas []limits.UsageDelta

func (d *deltas) Add(u limits.UsageDelta) { *d = append(*d, u) }
