package proxy

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/uploads"
)

// readingStager stages nothing and reads the body as a staged fill does: what breaks it ends the fill. It closes read once it has the
// first sent bytes. A read returns only after the fetch has written its bytes to the client and has timed that write.
type readingStager struct {
	partStager
	sent int64
	read chan struct{}
}

func (readingStager) FindStages(context.Context, int64, string) ([]uploads.Stage, error) {
	return nil, nil
}

func (s readingStager) StageFill(_ context.Context, _ int64, body io.Reader, _ uploads.FillOptions) (*uploads.Fill, error) {
	if _, err := io.CopyN(io.Discard, body, s.sent); err != nil {
		return nil, err
	}
	close(s.read)
	_, err := io.Copy(io.Discard, body)
	return nil, err
}

// standingClient lets the engine's clock run on by stands in every write.
type standingClient struct {
	*clientWriter
	clk    *fakeClock
	stands time.Duration
}

func (c standingClient) Write(p []byte) (int, error) {
	c.clk.advance(c.stands)
	return c.clientWriter.Write(p)
}

// A staged file whose first client has no window goes to it at its pace; staged_leader_test.go has the one that has. An upstream that ends a transfer which mostly waited for that
// client did not fail: its answer stays the failure's, and the remote's circuit does not count it.
func TestR_REPO_025_ATransferItsOwnClientSlowedIsNoFailureOfTheUpstream(t *testing.T) {
	const size, sent = 256 << 10, 160 << 10
	for _, c := range []struct {
		name          string
		stands, sends time.Duration
		counted       bool
	}{
		{"the client took most of the time", 3 * time.Second, 2 * time.Second, false},
		{"the upstream took most of the time", 2 * time.Second, 300 * time.Second, true},
		{"the client took its bytes at once", 0, 0, true},
	} {
		t.Run("R-REPO-025 "+c.name, func(t *testing.T) {
			clk := newFakeClock()
			cw := standingClient{&clientWriter{header: http.Header{}}, clk, c.stands}
			read := make(chan struct{})
			w := newLargeWorld(t, func(rw http.ResponseWriter, up *http.Request) {
				rw.Header().Set("Content-Length", strconv.Itoa(size))
				_, _ = rw.Write(bodyOf(sent))
				rw.(http.Flusher).Flush()
				// The upstream's time begins when no write to the client is being timed any more and none can follow.
				select {
				case <-read:
				case <-up.Context().Done():
				}
				clk.advance(c.sends)
				panic(http.ErrAbortHandler)
			})
			w.e.o.Now, w.e.o.Stager = clk.now, readingStager{partStager{part: withheldTail}, sent, read}
			rq := w.artifact("file")
			r := httptest.NewRequest(http.MethodGet, "/file", nil)
			rq.Arriving = arrivingAnswer(r)
			before := w.runner.n.Load()
			cut := false
			func() {
				defer func() { cut = recover() != nil }()
				_ = w.e.fetchArtifact(context.Background(), rq, cw, r, false)
			}()
			w.e.bg.Wait()
			if n, _ := cw.got(); !cut || n != sent-withheldTail {
				t.Fatalf("the client has %d bytes, cut %v; want it cut after the %d before the withheld tail", n, cut, sent-withheldTail)
			}
			// The reads of the entry and of the address open two transactions, a failure that counts two more.
			if n := w.runner.n.Load() - before; n != map[bool]int64{true: 4, false: 2}[c.counted] {
				t.Fatalf("%d transactions, want the failure counted: %v", n, c.counted)
			}
		})
	}
}
