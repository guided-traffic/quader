package proxy

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/workmem"
)

// TestR_CUR_034_ALimitOnTheSizeOfAFileSaysWhoRaisesIt: the engine's limits on the size of one file end at the body, after an answer too,
// and name the setting an operator raises. Unit, no data, milliseconds.
func TestR_CUR_034_ALimitOnTheSizeOfAFileSaysWhoRaisesIt(t *testing.T) {
	srv := serve(t, http.StatusOK, "application/octet-stream", "a file")
	ctx := WithAttemptLog(context.Background())
	if err := fetchRecorded(ctx, t, srv.URL+"/a.bin"); err != nil {
		t.Fatal(err)
	}
	staged := func(pct int, r stagedRefusal) error {
		return boundFetcher(boundEngine(t, 4*minPart, pct, partStager{part: minPart}), "ada", false).stagedRefused(ctx, &r).err
	}
	past := errs.E(errs.TooLarge, errs.CodeUploadTooLarge, "The upload is larger than its parts hold.")
	for _, c := range []struct {
		name    string
		err     error
		key     string
		limit   int64
		value   int64
		setting string
	}{
		{"the spool", beyondSpool(&blob.BeyondSpoolError{Size: 300, Budget: 200}), "spool_bytes", 200, 300, "storage.spool.max_bytes"},
		{"the spool, of unknown size", beyondSpool(&blob.BeyondSpoolError{Size: -1, Budget: 200}), "spool_bytes", 200, 201, "storage.spool.max_bytes"},
		{
			"the staged fills", staged(100, stagedRefusal{reason: stagedTooLarge, size: 5 * minPart, announced: true}), "staged_fill_bytes",
			4 * minPart, 5 * minPart, "proxy.staged_fills.max_bytes",
		},
		{
			"a caller's share of them", staged(50, stagedRefusal{reason: stagedTooLarge, size: 5 * minPart, announced: true}), "staged_fill_bytes",
			2 * minPart, 5 * minPart, "proxy.staged_fills.max_caller_percent",
		},
		{
			"the parts of a staged fill", boundFetcher(boundEngine(t, 4*minPart, 100, partStager{part: minPart}), "ada", false).stagedFailure(past),
			"staged_fill_parts_bytes", stagedMaxParts * minPart, stagedMaxParts*minPart + 1, "storage.uploads.part_size",
		},
	} {
		got := Describe(ctx, c.err)
		if got.Class != remotecuration.ClassBound || got.Side != remotecuration.SideQuader || got.Step != remotecuration.StepBody ||
			got.Recourse(false) != remotecuration.RetryRepeats {
			t.Errorf("%s: class %s side %s step %s", c.name, got.Class, got.Side, got.Step)
		}
		want := remotecuration.FailureBound{Key: c.key, Limit: c.limit, Value: c.value, RaisedBy: errs.RaisedByOperator, Setting: c.setting}
		if got.Bound == nil || *got.Bound != want {
			t.Errorf("%s: %+v, want %+v", c.name, got.Bound, want)
		}
		if !strings.Contains(got.Detail, "An operator can raise the limit as "+c.setting+".") {
			t.Errorf("%s: %q does not say who raises it", c.name, got.Detail)
		}
	}
}

// TestR_CUR_034_ARefusalOfContentIsMadeWhileQuaderReads: content_refused is Quader's refusal at the parse, with the answer it read.
func TestR_CUR_034_ARefusalOfContentIsMadeWhileQuaderReads(t *testing.T) {
	const body = "an archive"
	srv := serve(t, http.StatusOK, "application/octet-stream", body)
	ctx := WithAttemptLog(context.Background())
	if err := fetchRecorded(ctx, t, srv.URL+"/a.tar.gz"); err != nil {
		t.Fatal(err)
	}
	got := Describe(ctx, errRefusedContent)
	if got.Class != remotecuration.ClassContentRefused || got.Step != remotecuration.StepParse || got.Status != http.StatusOK ||
		got.Received != int64(len(body)) || got.Address != srv.URL+"/a.tar.gz" || got.Bound != nil {
		t.Errorf("%+v", got)
	}
}

// TestR_REPO_040_ARememberedRefusalKeepsItsBound: the answer of a refusal the replica remembers, for which nothing is asked, still names
// the archive's bound, who raises it and the step. Unit, one file of the world, about 0.1 s.
func TestR_REPO_040_ARememberedRefusalKeepsItsBound(t *testing.T) {
	w := newRefusedWorld(t)
	refusal := errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch, "The archive is not read.",
		errs.WithCause(untrusted.TooLarge("the archive unpacks to more than 100 times its packed bytes and 64 MiB", untrusted.PastRatio(100, 1000, 1))))
	rq := w.refusing(refusal)
	if got, _ := w.ask(t, http.MethodGet, rq); got == nil {
		t.Fatal("the file was served")
	}
	got, _ := w.ask(t, http.MethodGet, rq)
	w.wantGets(t, 1, "two requests")
	f := Describe(WithAttemptLog(context.Background()), got)
	want := remotecuration.FailureBound{Key: "archive_ratio", Limit: 100, Value: 1000, RaisedBy: errs.RaisedByNobody}
	if f.Class != remotecuration.ClassBound || f.Step != remotecuration.StepParse || f.Bound == nil || *f.Bound != want {
		t.Errorf("%+v, bound %+v", f, f.Bound)
	}
}

// TestR_CUR_034_AFileThatIsNotReadInTimeIsQuadersRefusal: a read that its own time ended (R-ARCH-028) is a bound of Quader's, whatever
// code the format's answer has, and another attempt may pass. Unit, about a millisecond.
func TestR_CUR_034_AFileThatIsNotReadInTimeIsQuadersRefusal(t *testing.T) {
	srv := serve(t, http.StatusOK, "application/octet-stream", "a package")
	ctx := WithAttemptLog(context.Background())
	if err := fetchRecorded(ctx, t, srv.URL+"/a.tar.gz"); err != nil {
		t.Fatal(err)
	}
	read, cancel := untrusted.Limits{Deadline: time.Nanosecond}.Context(ctx)
	defer cancel()
	<-read.Done()
	got := Describe(ctx, errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch, "The package is not read.", errs.WithCause(untrusted.Ended(read))))
	if got.Class != remotecuration.ClassBound || got.Side != remotecuration.SideQuader || got.Step != remotecuration.StepParse ||
		got.Recourse(false) != remotecuration.RetryMayPass {
		t.Errorf("class %s side %s step %s recourse %s, want bound, quader, parse, may_pass", got.Class, got.Side, got.Step, got.Recourse(false))
	}
	if b := got.Bound; b == nil || b.Key != "read_seconds" || b.RaisedBy != errs.RaisedByNobody {
		t.Errorf("bound %+v, want read_seconds that nobody raises", b)
	}
}

// lateRoom is a memory guard whose room comes after d.
type lateRoom struct{ d time.Duration }

func (l lateRoom) ChargeWork(context.Context, int64) (func(), error) {
	time.Sleep(l.d)
	return func() {}, nil
}

// R-REPO-040, R-ARCH-028: a fill whose room in the replica's memory came after the time of its read says nothing of the file: the client
// reads the guard's refusal, no failed download blames the file, nothing is remembered, and the next request asks the upstream again.
// Unit, about 50 ms.
func TestR_REPO_040_AFillWhoseRoomCameLateIsNotRemembered(t *testing.T) {
	w := newRefusedWorld(t)
	rq := w.artifact("pkg/a.tgz")
	rq.Adapter = refusingAdapter{hook: func() error {
		ctx, cancel := untrusted.Limits{Deadline: time.Millisecond}.Context(workmem.With(context.Background(), lateRoom{25 * time.Millisecond}))
		defer cancel()
		if _, err := workmem.Charge(ctx, 1); err != nil {
			return err
		}
		return untrusted.Ended(ctx)
	}}
	for range 2 {
		got, _ := w.ask(t, http.MethodGet, rq)
		if got == nil || got.Code != errs.CodeServerBusy {
			t.Fatalf("the client reads %v, want %s", got, errs.CodeServerBusy)
		}
		if f := Describe(WithAttemptLog(context.Background()), got); f.Recourse(false) != remotecuration.RetryMayPass {
			t.Errorf("another attempt: %s, want %s", f.Recourse(false), remotecuration.RetryMayPass)
		}
	}
	w.wantGets(t, 2, "two requests")
	if len(w.rec.got) != 0 {
		t.Errorf("the failed downloads are %+v", w.rec.got)
	}
}
