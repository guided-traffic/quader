package archtest

import (
	"slices"
	"strings"
	"testing"
)

// R-ARCH-028: a panic in a format's code or in the request path is the request's failure, one in an item's work of a job that item's,
// never the end of the process. A goroutine in the trees that serve requests, run a format's code or hold a job of the worker is started
// through panics.Go, and a callback of time.AfterFunc or context.AfterFunc runs its work through that package, or each is allowed bare with
// its reason; an allowance that names nothing any more fails as well. Source parse of the trees, under a second.
func TestR_ARCH_028_NoBareGoroutineServesARequest(t *testing.T) {
	t.Run("R-ARCH-028 the fixture: a bare go statement and a timer's or a context's callback are named per function, the contained, the allowed, the exempt and the outside ones are not", func(t *testing.T) {
		allowed := map[string]string{
			"internal/proxy/engine.go Start":           "a loop",
			"internal/proxy/engine.go Bound AfterFunc": "cancels",
			"internal/proxy/gone.go Start":             "names nothing any more",
			"internal/jobs/worker.go Run":              "outside the trees: not judged",
		}
		vs, err := CheckBareGoroutines(fixtureDir(t, "goroutines"), []string{"internal/formats", "internal/proxy"},
			[]string{"internal/formats/formattest"}, allowed)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, v := range vs {
			got = append(got, v.From)
		}
		want := []string{
			"internal/formats/bad/bad.go", "internal/formats/bad/bad.go Fan", "internal/formats/bad/bad.go Group",
			"internal/formats/bad/timers.go Ended AfterFunc", "internal/formats/bad/timers.go Later AfterFunc",
			"internal/formats/bad/timers.go Named", "internal/formats/bad/timers.go Passed AfterFunc",
			"internal/proxy/engine.go Bound", "internal/proxy/gone.go Start",
		}
		if !slices.Equal(got, want) {
			t.Fatalf("violations:\n%s\nwant %v", strings.Join(Strings(vs), "\n"), want)
		}
	})
	t.Run("R-ARCH-028 the current tree", func(t *testing.T) {
		root, _, _ := realTree(t)
		vs, err := CheckBareGoroutines(root, GoroutineTrees, GoroutineExempt, GoroutineAllowed)
		if err != nil {
			t.Fatal(err)
		}
		wantClean(t, vs)
	})
}
