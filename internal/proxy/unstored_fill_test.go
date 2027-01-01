package proxy

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// endingTracker is a tracker of downloads that runs ends when a download ends, which is while its fetch still runs.
type endingTracker struct {
	ends func(outcome string, failure *remotecuration.Failure)
}

func (e endingTracker) Begin(DownloadStart) Download            { return e }
func (e endingTracker) Hold(DownloadStart) DownloadHold         { return nil }
func (e endingTracker) Waits(string, time.Time) func()          { return func() {} }
func (e endingTracker) Reader(src io.Reader) io.Reader          { return src }
func (e endingTracker) End(o string, f *remotecuration.Failure) { e.ends(o, f) }

// A background fill whose file the object store does not take says so (R-REPO-025): it neither ends as if nothing had failed, nor is its
// download recorded as cancelled (R-OPS-049). A fetch that gives its slot back before it has ended ends the context its request waits
// under; the end of the download then holds the fetch until Fill has returned, so that what Fill makes of that context shows every time.
func TestR_REPO_025_ABackgroundFillTheObjectStoreRefusesReturnsTheError(t *testing.T) {
	w := newLargeWorld(t, func(rw http.ResponseWriter, _ *http.Request) { _, _ = rw.Write([]byte("bytes")) })
	w.e.o.Items = downItems{w.items}
	var (
		outcome string
		failure *remotecuration.Failure
	)
	filled, ended := make(chan error, 1), make(chan struct{})
	returned := make(chan struct{})
	w.e.o.Downloads = endingTracker{func(o string, f *remotecuration.Failure) {
		defer close(ended)
		outcome, failure = o, f
		if w.e.slots.held() == 0 {
			<-returned
		}
	}}
	rq := w.artifact("pkg/a.bin")
	rq.Priority, rq.Ceiling = PriorityBackground, 1
	go func() {
		defer close(returned)
		_, err := w.e.Fill(context.Background(), rq)
		filled <- err
	}()
	err := within(t, "the fill", 5*time.Second, filled)
	within(t, "the end of the download", 5*time.Second, ended)
	if ee, ok := errs.As(err); !ok || ee.Code != errs.CodeObjectStoreUnavail {
		t.Errorf("the fill returned %v, want %s", err, errs.CodeObjectStoreUnavail)
	}
	if outcome != DownloadFailed || failure == nil || failure.Class != remotecuration.ClassStorage {
		t.Errorf("the download is recorded as %s with %+v, want %s with the class %s", outcome, failure, DownloadFailed, remotecuration.ClassStorage)
	}
}
