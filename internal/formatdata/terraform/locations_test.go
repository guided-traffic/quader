package terraform

import (
	"context"
	"strconv"
	"testing"
	"testing/synctest"
	"time"
)

// TestR_TF_017_ALocationIsHeldForItsFetchAlone: the location of a version is held until the download that read it ends, at most a minute; a
// later one replaces it with a minute of its own, and a full memory says that it keeps no further one (Q-TF-36010). Unit over a fake
// clock; milliseconds, no data.
func TestR_TF_017_ALocationIsHeldForItsFetchAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, ctx := &Store{}, context.Background()
		hold := func(ctx context.Context, repoID int64, ver, loc string) bool {
			return s.HoldLocation(ctx, repoID, "acme/network/aws", ver, loc)
		}
		want := func(after, loc string) {
			t.Helper()
			synctest.Wait()
			if got, ok := s.HeldLocation(1, "acme/network/aws", "1.0.0"); got != loc || ok != (loc != "") {
				t.Errorf("%s: %q %v, want %q", after, got, ok, loc)
			}
		}
		want("before any", "")
		first, endFirst := context.WithCancel(ctx)
		hold(first, 1, "1.0.0", "a")
		time.Sleep(40 * time.Second)
		want("40 s later", "a")
		hold(ctx, 1, "1.0.0", "b")
		endFirst()
		want("after the first one's download", "b")
		time.Sleep(40 * time.Second)
		want("after the first one's minute", "b")
		time.Sleep(20 * time.Second)
		want("after its own minute", "")

		for i := range 2 * maxLocations {
			fill, end := context.WithCancel(ctx)
			if !hold(fill, 1, strconv.Itoa(i), "x") {
				t.Fatalf("the location of download %d inside one minute is not held", i)
			}
			if loc, ok := s.HeldLocation(1, "acme/network/aws", strconv.Itoa(i)); !ok || loc != "x" {
				t.Fatalf("download %d finds %q %v", i, loc, ok)
			}
			end()
			synctest.Wait()
		}

		for i := range maxLocations {
			hold(ctx, 2, strconv.Itoa(i), "x")
		}
		if hold(ctx, 1, "1.0.0", "c") {
			t.Error("a full memory says that it keeps the location")
		}
		want("beside a full memory", "")
		if !hold(ctx, 2, "0", "y") {
			t.Error("a full memory does not replace the location it holds")
		}
		time.Sleep(locationKept)
	})
}
