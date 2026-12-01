package mirror

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// R-ARCH-028: the workers of a pass run on goroutines of their own, outside the recovery of the job's handler. A panic in the fill of
// one package, the format's code under the engine included, is that package's failed attempt; the worker goes on with the next name and
// the replica runs on. Unit tier, milliseconds, no data: a fill that panics for one package.
func TestR_ARCH_028_APanicInAMirroredPackagesFillIsItsFailedAttempt(t *testing.T) {
	g := newRig(t, nil, "")
	g.names("a", "b")
	g.plan("a", "1.0.0")
	g.plan("b", "1.0.0")
	g.host.fill = func(item discover.Item, _ int) (FillResult, error) {
		if strings.HasPrefix(item.Path, "a/") {
			panic("a format's code panicked on an upstream's document")
		}
		return FillResult{Bytes: 100}, nil
	}
	if _, err := g.run(); err != nil {
		t.Fatal(err)
	}
	mustContain(t, "the other package", g.host.stored(), "b/-/1.0.0.tgz")
	if n := g.item(ResultFailed); n < 1 {
		t.Fatalf("failed items %v, want the panicking package's attempt counted failed", n)
	}
}
