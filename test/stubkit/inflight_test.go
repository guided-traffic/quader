package stubkit

import (
	"sync"
	"testing"
)

// The open-request counter serves the bound of R-REPO-055 (R-REPO-059's e2e set reads it).
func TestInflightCountsTheRequestsOpenAtOnce(t *testing.T) {
	var f InflightCounter
	hold, release := make(chan struct{}), make(chan struct{})
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			done := f.Enter()
			hold <- struct{}{}
			<-release
			done()
		}()
	}
	for range 4 {
		<-hold
	}
	if got := f.Read(); got.Open != 4 || got.Max != 4 || got.Requests != 4 {
		t.Fatalf("four requests held: %+v", got)
	}
	// A reset starts the maximum afresh from the requests open now.
	f.Reset()
	if got := f.Read(); got.Open != 4 || got.Max != 4 || got.Requests != 0 {
		t.Fatalf("after a reset while four are open: %+v", got)
	}
	close(release)
	wg.Wait()
	f.Reset()
	if got := f.Read(); got != (Inflight{}) {
		t.Fatalf("after the requests ended and a reset: %+v", got)
	}
}
