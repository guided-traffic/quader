package repository

import (
	"log/slog"
	"strings"
	"testing"
)

// R-REPO-023 "Remote refusal", Q-OCI-279: a global claim of one spelling of an official image refuses the image at a Docker Hub remote in
// both, since `busybox` and `library/busybox` are one image there; a remote whose names have one spelling refuses only the claimed one.
// Milliseconds, no data.
func TestR_REPO_023_AClaimOfEitherSpellingRefusesAnOfficialImage(t *testing.T) {
	f := newRouteFixture(t)
	f.repo("team", Local, "npm")
	plain := f.repo("plain", Remote, "npm")
	hub := plain
	hub.Name = rn("hub")
	hub.spell = func(name string) (string, string) {
		if rest, ok := strings.CutPrefix(name, "library/"); ok {
			return name, rest
		}
		return "library/" + name, name
	}
	f.claim("team", "busybox", ScopeGlobal)
	f.claim("team", "library/alpine", ScopeGlobal)
	idx := buildClaimIndex(f.rows, slog.New(slog.DiscardHandler))
	for _, c := range []struct {
		remote Repository
		name   string
		want   bool
	}{
		{hub, "busybox", true},
		{hub, "library/busybox", true},
		{hub, "alpine", true},
		{hub, "library/alpine", true},
		{hub, "library/nginx", false},
		{plain, "busybox", true},
		{plain, "library/busybox", false},
	} {
		if got := remoteRefused(f.cat, idx, c.remote, c.name, nil); got != c.want {
			t.Errorf("%s at %s: refused %v, want %v", c.name, c.remote.Name, got, c.want)
		}
	}
}
