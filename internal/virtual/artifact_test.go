package virtual_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
	vt "github.com/guided-traffic/quader/internal/virtual/virtualtest"
)

// TestR_REPO_047_AResolutionAFormatWalkedItselfIsCounted: Resolved counts a format's own walk (OCI's) under the virtual repository and
// the source; a source that is not one of the four counts nothing. Unit, microseconds.
func TestR_REPO_047_AResolutionAFormatWalkedItselfIsCounted(t *testing.T) {
	w := newWorld(t)
	all := qname.Repo{Project: "it", Key: "npm-all"}
	w.r.Resolved(all, "cache")
	w.r.Resolved(all, "elsewhere")
	if n := counter(t, w.reg, "quader_virtual_resolutions_total", map[string]string{"repo": "it/npm-all", "source": "cache"}); n != 1 {
		t.Fatalf("quader_virtual_resolutions_total{cache} = %v", n)
	}
	if n := counter(t, w.reg, "quader_virtual_resolutions_total", map[string]string{"repo": "it/npm-all", "source": "elsewhere"}); n != 0 {
		t.Fatalf("an unknown source was counted: %v", n)
	}
}

const tgz = "left-pad/-/1.0.0.tgz"

func TestR_REPO_019_ArtifactTiers(t *testing.T) {
	t.Run("R-REPO-019 local members form the first tier, whatever the order of the member list", func(t *testing.T) {
		w := newWorld(t, func(o *worldOpts) { o.members = []repository.Repository{remote, local} })
		vt.Put(w.arts.LocalItems, "npm-local", tgz, "local-bytes")
		vt.Put(w.arts.UpstreamItems, "npm-remote", tgz, "remote-bytes")
		rec, err := w.artifact(alice, "left-pad", "1.0.0")
		if err != nil || rec.Body.String() != "local-bytes" {
			t.Fatalf("body %q err %v", rec.Body.String(), err)
		}
		if got := rec.Header().Get(virtual.ResolvedFromHeader); got != "npm-local" {
			t.Fatalf("Quader-Resolved-From = %q", got)
		}
		if slices.Contains(w.arts.Calls(), "fetch:npm-remote") || slices.Contains(w.arts.Calls(), "cached:npm-remote") {
			t.Fatalf("a lower tier was asked: %v", w.arts.Calls())
		}
		if n := counter(t, w.reg, "quader_virtual_resolutions_total", map[string]string{"repo": "it/npm-all", "source": "local"}); n != 1 {
			t.Fatalf("quader_virtual_resolutions_total{local} = %v", n)
		}
	})

	t.Run("R-REPO-019 the cache of a remote member is the second tier and is served without its upstream", func(t *testing.T) {
		w := newWorld(t)
		vt.Put(w.arts.CachedItems, "npm-remote", tgz, "cached-bytes")
		vt.Put(w.arts.UpstreamItems, "npm-remote", tgz, "upstream-bytes")
		rec, err := w.artifact(alice, "left-pad", "1.0.0")
		if err != nil || rec.Body.String() != "cached-bytes" || rec.Header().Get(virtual.ResolvedFromHeader) != "npm-remote" {
			t.Fatalf("body %q err %v headers %v", rec.Body.String(), err, rec.Header())
		}
		if slices.Contains(w.arts.Calls(), "fetch:npm-remote") {
			t.Fatalf("the upstream was asked: %v", w.arts.Calls())
		}
	})

	t.Run("R-REPO-019 the upstream of a remote member is the third tier", func(t *testing.T) {
		w := newWorld(t)
		vt.Put(w.arts.UpstreamItems, "npm-remote", tgz, "upstream-bytes")
		rec, err := w.artifact(alice, "left-pad", "1.0.0")
		if err != nil || rec.Body.String() != "upstream-bytes" || rec.Header().Get(virtual.ResolvedFromHeader) != "npm-remote" {
			t.Fatalf("body %q err %v", rec.Body.String(), err)
		}
		if n := counter(t, w.reg, "quader_virtual_resolutions_total", map[string]string{"source": "upstream"}); n != 1 {
			t.Fatalf("source upstream = %v", n)
		}
	})

	t.Run("R-REPO-025 a cached copy whose object is lost is a miss of the cache tier: the member's fetch tier fills it again", func(t *testing.T) {
		w := newWorld(t)
		vt.Put(w.arts.CachedItems, "npm-remote", tgz, "cached-bytes")
		vt.Put(w.arts.UpstreamItems, "npm-remote", tgz, "upstream-bytes")
		w.arts.HitErr["npm-remote"] = errs.E(errs.Unavailable, errs.CodeContentUnavailable, "missing")
		rec, err := w.artifact(alice, "left-pad", "1.0.0")
		if err != nil || rec.Body.String() != "upstream-bytes" || rec.Header().Get(virtual.ResolvedFromHeader) != "npm-remote" {
			t.Fatalf("body %q err %v headers %v", rec.Body.String(), err, rec.Header())
		}
		if got := w.arts.Calls(); !slices.Equal(got, []string{"local:npm-local", "cached:npm-remote", "fetch:npm-remote"}) {
			t.Fatalf("calls %v", got)
		}
		if n := counter(t, w.reg, "quader_virtual_resolutions_total", map[string]string{"source": "cache"}); n != 0 {
			t.Fatalf("source cache = %v: the cache tier did not serve", n)
		}
	})

	t.Run("a lost cached copy of a member the caller may not fill is 503 content_unavailable, never 404", func(t *testing.T) {
		lost := errs.E(errs.Unavailable, errs.CodeContentUnavailable, "lost", errs.WithRetryAfter(30*time.Second))
		for name, arrange := range map[string]func(w *world){
			// The first request: the cache tier serves, and the read finds the object gone.
			"found at the read": func(w *world) {
				vt.Put(w.arts.CachedItems, "npm-remote", tgz, "cached-bytes")
				w.arts.HitErr["npm-remote"] = lost
			},
			// Every later request: the engine's cache tier answers the loss (proxy.IsLost).
			"marked before": func(w *world) { w.arts.CachedErr["npm-remote"] = lost },
		} {
			t.Run(name, func(t *testing.T) {
				w := newWorld(t, func(o *worldOpts) { o.fill = "deploy" })
				arrange(w)
				vt.Put(w.arts.UpstreamItems, "npm-remote", tgz, "upstream-bytes")
				_, err := w.artifact(alice, "left-pad", "1.0.0") // read only: may not fill
				if k, code := kind(err); k != errs.Unavailable || code != errs.CodeContentUnavailable {
					t.Fatalf("err = %v, want the member's 503", err)
				}
				if slices.Contains(w.arts.Calls(), "fetch:npm-remote") {
					t.Fatalf("a caller who may not fill reached the upstream: %v", w.arts.Calls())
				}
			})
		}
	})

	t.Run("a lost cached copy is no answer while another member's cache serves the item", func(t *testing.T) {
		w := newWorld(t, func(o *worldOpts) {
			o.fill = "deploy"
			o.members = []repository.Repository{local, remote, remote2}
		})
		w.arts.CachedErr["npm-remote"] = errs.E(errs.Unavailable, errs.CodeContentUnavailable, "lost")
		vt.Put(w.arts.CachedItems, "npm-remote2", tgz, "second-bytes")
		rec, err := w.artifact(alice, "left-pad", "1.0.0")
		if err != nil || rec.Body.String() != "second-bytes" || rec.Header().Get(virtual.ResolvedFromHeader) != "npm-remote2" {
			t.Fatalf("body %q err %v headers %v", rec.Body.String(), err, rec.Header())
		}
	})

	t.Run("R-HA-024 a local member's lost object is its answer: data loss is not hidden behind another member", func(t *testing.T) {
		w := newWorld(t)
		vt.Put(w.arts.LocalItems, "npm-local", tgz, "local-bytes")
		vt.Put(w.arts.UpstreamItems, "npm-remote", tgz, "upstream-bytes")
		w.arts.HitErr["npm-local"] = errs.E(errs.Unavailable, errs.CodeContentUnavailable, "missing")
		_, err := w.artifact(alice, "left-pad", "1.0.0")
		if k, code := kind(err); k != errs.Unavailable || code != errs.CodeContentUnavailable {
			t.Fatalf("err = %v", err)
		}
		if slices.Contains(w.arts.Calls(), "fetch:npm-remote") {
			t.Fatalf("another member was asked: %v", w.arts.Calls())
		}
	})

	t.Run("R-REPO-019 a cached copy that fails for another reason ends the walk", func(t *testing.T) {
		w := newWorld(t)
		vt.Put(w.arts.CachedItems, "npm-remote", tgz, "cached-bytes")
		vt.Put(w.arts.UpstreamItems, "npm-remote", tgz, "upstream-bytes")
		w.arts.HitErr["npm-remote"] = errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail, "outage")
		_, err := w.artifact(alice, "left-pad", "1.0.0")
		if k, code := kind(err); k != errs.Unavailable || code != errs.CodeObjectStoreUnavail {
			t.Fatalf("err = %v", err)
		}
		if slices.Contains(w.arts.Calls(), "fetch:npm-remote") {
			t.Fatalf("the upstream was asked: %v", w.arts.Calls())
		}
	})

	t.Run("R-REPO-019 no Quader-Resolved-From on an endpoint with exposure rules", func(t *testing.T) {
		w := newWorld(t)
		vt.Put(w.arts.LocalItems, "npm-local", tgz, "x")
		vt.Put(w.arts.UpstreamItems, "npm-remote", "right-pad/-/1.0.0.tgz", "y")
		c, p := w.plan(alice, artifactOf("left-pad", "1.0.0"))
		c.Subject.ExposureRules = true
		rec := httptest.NewRecorder()
		if err := w.r.Artifact(context.Background(), c, p, w.arts, rec); err != nil {
			t.Fatal(err)
		}
		c, p = w.plan(alice, artifactOf("right-pad", "1.0.0"))
		c.Subject.ExposureRules = true
		rec2 := httptest.NewRecorder()
		if err := w.r.Artifact(context.Background(), c, p, w.arts, rec2); err != nil {
			t.Fatal(err)
		}
		if rec.Header().Get(virtual.ResolvedFromHeader) != "" || rec2.Header().Get(virtual.ResolvedFromHeader) != "" {
			t.Fatalf("member named: %v %v", rec.Header(), rec2.Header())
		}
	})
}

func TestR_REPO_019_NotFoundAndFailure(t *testing.T) {
	t.Run("R-REPO-019 every consulted member said not found: 404", func(t *testing.T) {
		w := newWorld(t)
		_, err := w.artifact(alice, "left-pad", "1.0.0")
		if k, code := kind(err); k != errs.NotFound || code != errs.CodeNotFound {
			t.Fatalf("err = %v", err)
		}
		if n := counter(t, w.reg, "quader_virtual_resolutions_total", map[string]string{"source": "none"}); n != 1 {
			t.Fatalf("source none = %v", n)
		}
	})

	t.Run("R-REPO-019 the upstream is down and nothing is cached: 502, not 404", func(t *testing.T) {
		w := newWorld(t)
		w.arts.FetchErr["npm-remote"] = errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "down")
		_, err := w.artifact(alice, "left-pad", "1.0.0")
		if k, code := kind(err); k != errs.UpstreamFailed || code != errs.CodeUpstreamFailed {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("R-REPO-019 a timeout answers 504 and an unavailable member 503: the failure of the first member that failed", func(t *testing.T) {
		w := newWorld(t, func(o *worldOpts) { o.members = []repository.Repository{local, remote, remote2} })
		w.arts.FetchErr["npm-remote"] = errs.E(errs.UpstreamTimeout, errs.CodeUpstreamTimeout, "slow")
		w.arts.FetchErr["npm-remote2"] = errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "down")
		_, err := w.artifact(alice, "left-pad", "1.0.0")
		if k, _ := kind(err); k != errs.UpstreamTimeout {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("R-REPO-019 a later member still serves after an earlier one failed", func(t *testing.T) {
		w := newWorld(t, func(o *worldOpts) { o.members = []repository.Repository{local, remote, remote2} })
		w.arts.FetchErr["npm-remote"] = errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "down")
		vt.Put(w.arts.UpstreamItems, "npm-remote2", tgz, "second")
		rec, err := w.artifact(alice, "left-pad", "1.0.0")
		if err != nil || rec.Body.String() != "second" || rec.Header().Get(virtual.ResolvedFromHeader) != "npm-remote2" {
			t.Fatalf("body %q err %v headers %v", rec.Body.String(), err, rec.Header())
		}
	})

	t.Run("R-REPO-019 a failure after the first byte ends the request and names no other member", func(t *testing.T) {
		w := newWorld(t, func(o *worldOpts) { o.members = []repository.Repository{local, remote, remote2} })
		w.arts.FailAfterBytes["npm-remote"] = errors.New("connection reset")
		vt.Put(w.arts.UpstreamItems, "npm-remote2", tgz, "second")
		rec, err := w.artifact(alice, "left-pad", "1.0.0")
		if err == nil || rec.Body.String() != "par" {
			t.Fatalf("body %q err %v", rec.Body.String(), err)
		}
		if slices.Contains(w.arts.Calls(), "fetch:npm-remote2") {
			t.Fatalf("a second member continued the response: %v", w.arts.Calls())
		}
	})

	t.Run("R-REPO-019 a stored item a member may not check for the caller is a miss, and the answer when no member serves", func(t *testing.T) {
		for _, held := range []error{
			errs.E(errs.Forbidden, errs.CodePopulateNotPermitted, "stored, and not checked"),
			errs.E(errs.Forbidden, errs.CodeGoNotVerified, "stored, and not checked", errs.WithHeldBack()), // a format's serve check (Q-GO-17100)
		} {
			w := newWorld(t, func(o *worldOpts) { o.members = []repository.Repository{local, remote, remote2} })
			w.arts.CachedErr["npm-remote"], w.arts.FetchErr["npm-remote"] = held, errs.E(errs.Forbidden, errs.CodePopulateNotPermitted, "no")
			if _, err := w.artifact(alice, "left-pad", "1.0.0"); !errors.Is(err, held) {
				t.Fatalf("err = %v, want the member's refusal %v", err, held)
			}
			vt.Put(w.arts.CachedItems, "npm-remote2", tgz, "second")
			if rec, err := w.artifact(alice, "left-pad", "1.0.0"); err != nil || rec.Body.String() != "second" {
				t.Fatalf("body %q err %v, want the next member's item after %v", rec.Body.String(), err, held)
			}
		}
	})

	t.Run("R-REPO-019 a refusal to populate counts as a miss", func(t *testing.T) {
		w := newWorld(t)
		w.arts.FetchErr["npm-remote"] = errs.E(errs.Forbidden, errs.CodePopulateNotPermitted, "no")
		_, err := w.artifact(alice, "left-pad", "1.0.0")
		if k, _ := kind(err); k != errs.NotFound {
			t.Fatalf("err = %v", err)
		}
	})
}

// TestR_REPO_019_AMemberThatCouldNotStoreIsAFailureOfTheWalk (Q-REPO-15560): a remote member that refuses an item because the object store
// did not take the document that names it is treated as one whose upstream fails: another member's stored item is served, the next member
// is asked, the refusal is the answer when nobody serves, and a document is merged without the member, as a partial one. Unit,
// milliseconds, a few bytes.
func TestR_REPO_019_AMemberThatCouldNotStoreIsAFailureOfTheWalk(t *testing.T) {
	unstored := errs.E(errs.InsufficientStorage, errs.CodeQuotaExceeded, "not stored", errs.WithMemberFailure())
	three := func(o *worldOpts) { o.members = []repository.Repository{local, remote, remote2} }
	for name, c := range map[string]struct {
		put  func(*world)
		want string
	}{
		"a stored item of a later member": {func(w *world) { vt.Put(w.arts.CachedItems, "npm-remote2", tgz, "stored") }, "stored"},
		"a later member's upstream":       {func(w *world) { vt.Put(w.arts.UpstreamItems, "npm-remote2", tgz, "second") }, "second"},
		"nobody":                          {func(*world) {}, ""},
	} {
		w := newWorld(t, three)
		w.arts.FetchErr["npm-remote"] = unstored
		c.put(w)
		rec, err := w.artifact(alice, "left-pad", "1.0.0")
		if c.want == "" {
			if !errors.Is(err, unstored) {
				t.Errorf("%s: %v, want the member's refusal", name, err)
			}
			continue
		}
		if err != nil || rec.Body.String() != c.want {
			t.Errorf("%s: %q %v, want %q", name, rec.Body.String(), err, c.want)
		}
	}
	w := newWorld(t)
	w.rows.Publish(idLocal, "lodash", "1.0.0")
	w.remote.MetadataErr["npm-remote"] = unstored
	m, err := w.metadata(alice, "lodash")
	if v := versionsOf(t, m, err); len(v) != 1 || !m.Partial || entries(w) != 0 {
		t.Errorf("merged %v, partial %v, %d cached", v, m.Partial, entries(w))
	}
}

// TestR_REPO_019_AFailedCheckOfAStoredItemLetsTheWalkGoOn (Q-REPO-24640): a remote member that holds the item and whose check of it
// fails (a 502 or 504 of its gate) is treated as one whose fetch fails. The next member serves, from its cache or its upstream; the first
// failure is the answer when none does; and the member is asked once, so its check and its security event run once. An answer the walk
// does not name ends it (TestR_REPO_019_ArtifactTiers). Unit, milliseconds, a few bytes.
func TestR_REPO_019_AFailedCheckOfAStoredItemLetsTheWalkGoOn(t *testing.T) {
	refused := errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "the stored file is contradicted")
	three := func(o *worldOpts) { o.members = []repository.Repository{local, remote, remote2} }
	failing := map[string]func(w *world, err error){
		"at the lookup": func(w *world, err error) { w.arts.CachedErr["npm-remote"] = err },
		"before the first byte": func(w *world, err error) {
			vt.Put(w.arts.CachedItems, "npm-remote", tgz, "refused-bytes")
			w.arts.HitErr["npm-remote"] = err
		},
	}
	for name, fail := range failing {
		t.Run("the next member's cache serves, failed "+name, func(t *testing.T) {
			w := newWorld(t, three)
			fail(w, refused)
			vt.Put(w.arts.CachedItems, "npm-remote2", tgz, "second")
			rec, err := w.artifact(alice, "left-pad", "1.0.0")
			if err != nil || rec.Body.String() != "second" || rec.Header().Get(virtual.ResolvedFromHeader) != "npm-remote2" {
				t.Fatalf("body %q err %v headers %v", rec.Body.String(), err, rec.Header())
			}
		})
		t.Run("the next member's upstream serves and the member is asked once, failed "+name, func(t *testing.T) {
			w := newWorld(t, three)
			fail(w, refused)
			vt.Put(w.arts.UpstreamItems, "npm-remote", tgz, "never")
			vt.Put(w.arts.UpstreamItems, "npm-remote2", tgz, "second")
			rec, err := w.artifact(alice, "left-pad", "1.0.0")
			if err != nil || rec.Body.String() != "second" || rec.Header().Get(virtual.ResolvedFromHeader) != "npm-remote2" {
				t.Fatalf("body %q err %v headers %v", rec.Body.String(), err, rec.Header())
			}
			want := []string{"local:npm-local", "cached:npm-remote", "cached:npm-remote2", "fetch:npm-remote2"}
			if got := w.arts.Calls(); !slices.Equal(got, want) {
				t.Fatalf("calls %v, want %v", got, want)
			}
		})
		t.Run("the first failure is the answer when no member serves, failed "+name, func(t *testing.T) {
			w := newWorld(t, three)
			fail(w, errs.E(errs.UpstreamTimeout, errs.CodeUpstreamTimeout, "the check had no answer in time"))
			w.arts.FetchErr["npm-remote2"] = errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "down")
			rec, err := w.artifact(alice, "left-pad", "1.0.0")
			if k, code := kind(err); k != errs.UpstreamTimeout || code != errs.CodeUpstreamTimeout || rec.Header().Get(virtual.ResolvedFromHeader) != "" {
				t.Fatalf("err = %v headers %v, want the first member's 504", err, rec.Header())
			}
			if n := counter(t, w.reg, "quader_virtual_resolutions_total", map[string]string{"source": "none"}); n != 1 {
				t.Fatalf("source none = %v", n)
			}
		})
	}
	t.Run("a request that ended asks no further member", func(t *testing.T) {
		w := newWorld(t, three)
		w.arts.CachedErr["npm-remote"] = refused
		c, p := w.plan(alice, artifactOf("left-pad", "1.0.0"))
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := w.r.Artifact(ctx, c, p, w.arts, httptest.NewRecorder()); !errors.Is(err, refused) || slices.Contains(w.arts.Calls(), "cached:npm-remote2") {
			t.Fatalf("err %v calls %v", err, w.arts.Calls())
		}
	})
}

func TestR_REPO_019_StepsOneToFive(t *testing.T) {
	t.Run("R-REPO-019 step 1 the patterns of the virtual repository refuse: 404 and no member is asked", func(t *testing.T) {
		w := newWorld(t)
		w.router.NotAdmitted = true
		vt.Put(w.arts.LocalItems, "npm-local", tgz, "x")
		_, err := w.artifact(alice, "left-pad", "1.0.0")
		if k, _ := kind(err); k != errs.NotFound || len(w.arts.Calls()) != 0 {
			t.Fatalf("err = %v calls %v", err, w.arts.Calls())
		}
		if _, err := w.metadata(alice, "left-pad"); err == nil {
			t.Fatal("metadata answered")
		}
	})

	t.Run("R-REPO-019 step 1 a disabled virtual repository answers 404", func(t *testing.T) {
		w := newWorld(t)
		w.v.Disabled = true
		_, err := w.artifact(alice, "left-pad", "1.0.0")
		if k, _ := kind(err); k != errs.NotFound {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("R-REPO-019 step 3 a claim that leaves no member answers 404 without asking a remote member", func(t *testing.T) {
		w := newWorld(t)
		w.router.Dropped = map[string]string{"npm-local": repository.DropClaimedElsewhere, "npm-remote": repository.DropClaimedElsewhere}
		vt.Put(w.arts.UpstreamItems, "npm-remote", tgz, "x")
		_, err := w.artifact(alice, "left-pad", "1.0.0")
		if k, _ := kind(err); k != errs.NotFound || len(w.arts.Calls()) != 0 || w.remote.Count("") != 0 {
			t.Fatalf("err = %v arts %v remote %v", err, w.arts.Calls(), w.remote.Calls())
		}
	})

	t.Run("R-REPO-019 step 4 a member the caller cannot read is skipped silently and counted", func(t *testing.T) {
		w := newWorld(t)
		vt.Put(w.arts.LocalItems, "npm-local", tgz, "internal")
		// Bob reads npm-all and npm-local only: the remote member is unreadable for him.
		vt.Put(w.arts.UpstreamItems, "npm-remote", "only-upstream/-/1.0.0.tgz", "public")
		c, p := w.plan(bob, artifactOf("only-upstream", "1.0.0"))
		if p.Unreadable != 1 || len(p.Members) != 1 || p.Members[0].Repo.Name.Key != "npm-local" {
			t.Fatalf("plan: unreadable %d members %v", p.Unreadable, p.Members)
		}
		rec := httptest.NewRecorder()
		err := w.r.Artifact(context.Background(), c, p, w.arts, rec)
		if k, _ := kind(err); k != errs.NotFound {
			t.Fatalf("err = %v, want 404 and not 403", err)
		}
		if slices.Contains(w.arts.Calls(), "cached:npm-remote") || slices.Contains(w.arts.Calls(), "fetch:npm-remote") {
			t.Fatalf("the unreadable member was consulted: %v", w.arts.Calls())
		}
	})

	t.Run("R-REPO-019 step 5 the order of the plan is the order of the route", func(t *testing.T) {
		w := newWorld(t, func(o *worldOpts) { o.members = []repository.Repository{remote, local} })
		_, p := w.plan(alice, artifactOf("left-pad", "1.0.0"))
		if len(p.Members) != 2 || p.Members[0].Repo.Name.Key != "npm-remote" || p.Members[0].Position != 0 || p.Members[1].Position != 1 {
			t.Fatalf("members %+v", p.Members)
		}
	})
}

func TestR_AUTHZ_009_PerMemberDecisions(t *testing.T) {
	t.Run("R-AUTHZ-009 rule 3 a remote member the caller may not fill is a miss for a package that is not cached", func(t *testing.T) {
		w := newWorld(t, func(o *worldOpts) { o.fill = "deploy" })
		vt.Put(w.arts.UpstreamItems, "npm-remote", tgz, "x")
		_, err := w.artifact(alice, "left-pad", "1.0.0") // read only: may not fill a frozen mirror
		if k, _ := kind(err); k != errs.NotFound {
			t.Fatalf("err = %v", err)
		}
		if slices.Contains(w.arts.Calls(), "fetch:npm-remote") {
			t.Fatalf("a caller without the cache-fill right reached the upstream: %v", w.arts.Calls())
		}
		_, p := w.plan(alice, artifactOf("left-pad", "1.0.0"))
		if p.Members[1].MayFill {
			t.Fatal("MayFill for a caller with read only")
		}
	})

	t.Run("R-AUTHZ-009 rule 3 the cache-fill right is checked on the remote member with its cacheFillAction", func(t *testing.T) {
		w := newWorld(t, func(o *worldOpts) { o.fill = "deploy" })
		vt.Put(w.arts.UpstreamItems, "npm-remote", tgz, "fetched")
		rec, err := w.artifact(carol, "left-pad", "1.0.0") // carol holds deploy on the mirror
		if err != nil || rec.Body.String() != "fetched" {
			t.Fatalf("body %q err %v", rec.Body.String(), err)
		}
	})

	t.Run("R-AUTHZ-009 rule 3 an endpoint that does not fill caches makes every member a miss", func(t *testing.T) {
		w := newWorld(t)
		sub := alice
		sub.Endpoint, sub.CacheFill = "customers", false
		vt.Put(w.arts.UpstreamItems, "npm-remote", tgz, "x")
		_, err := w.artifact(sub, "left-pad", "1.0.0")
		if k, _ := kind(err); k != errs.NotFound || slices.Contains(w.arts.Calls(), "fetch:npm-remote") {
			t.Fatalf("err = %v calls %v", err, w.arts.Calls())
		}
	})

	t.Run("R-AUTHZ-009 rule 5 a write is decided on the deploy target and the deploy target is the one of the repository", func(t *testing.T) {
		w := newWorld(t)
		tgt, err := w.r.DeployTarget(w.v)
		if err != nil || tgt.Name.Key != "npm-local" {
			t.Fatalf("target %v err %v", tgt.Name, err)
		}
		// Alice may deploy into npm-local and read npm-all: the write through npm-all is allowed;
		// a grant of deploy on npm-all itself would not matter (checked in the decision point).
		e := vt.NewDecider(t, specs("read"), append(grants(), vt.Grant{Repos: []string{"npm-local"}, Principal: vt.Alice, Actions: []string{"deploy"}},
			vt.Grant{Repos: []string{"it/npm-all"}, Principal: vt.Bob, Actions: []string{"deploy"}}))
		write := authz.Coordinate{Repository: qr("npm-all"), Class: repository.Virtual, Format: vt.Format, Kind: "write", Package: "p", Actions: []authz.Action{authz.Deploy}}
		aIdx, _ := e.Begin(context.Background(), alice, qr("npm-all"))
		if d := e.DecideOn(context.Background(), aIdx, alice, write); d.Outcome != authz.Allow {
			t.Fatalf("alice: %+v", d)
		}
		bIdx, _ := e.Begin(context.Background(), bob, qr("npm-all"))
		if d := e.DecideOn(context.Background(), bIdx, bob, write); d.Outcome == authz.Allow {
			t.Fatalf("bob holds deploy on the virtual repository only, which has no effect: %+v", d)
		}
	})

	t.Run("R-AUTHZ-009 rule 5 a virtual repository without a deploy target is read-only", func(t *testing.T) {
		w := newWorld(t)
		v := vt.VirtualRepo(5, "npm-all", 7200, nil, local, remote)
		_, err := w.r.DeployTarget(v)
		e, ok := errs.As(err)
		if !ok || e.Kind != errs.MethodNotAllowed || e.Code != errs.CodeNoDeployTarget || !slices.Equal(e.Allow, []string{"GET", "HEAD"}) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("R-AUTHZ-009 rule 5 a disabled deploy target answers 404", func(t *testing.T) {
		w := newWorld(t)
		off := local
		off.Disabled = true
		v := vt.VirtualRepo(5, "npm-all", 7200, &off, local, remote)
		if _, err := w.r.DeployTarget(v); err == nil {
			t.Fatal("a disabled target took a deploy")
		}
	})

	t.Run("R-AUTHZ-009 rule 7 a virtual repository is listed only for a subject that holds read on it", func(t *testing.T) {
		w := newWorld(t)
		e := vt.NewDecider(t, specs("read"), []vt.Grant{
			{Repos: []string{"npm-all", "npm-local"}, Principal: vt.Alice, Actions: []string{"read"}},
			{Repos: []string{"npm-local", "npm-remote"}, Principal: vt.Bob, Actions: []string{"read"}},
		})
		keys := []string{"npm-all", "npm-local", "npm-remote"}
		for sub, want := range map[string][]string{vt.Alice: {"npm-all", "npm-local"}, vt.Bob: {"npm-local", "npm-remote"}} {
			s := subjectFor(sub)
			idx, _ := e.Begin(context.Background(), s, qrs(keys)...)
			got, err := e.ReadableOn(context.Background(), idx, s, qrs(keys))
			if err != nil || !slices.Equal(qkeys(got), want) {
				t.Errorf("%s lists %v (%v), want %v", sub, got, err, want)
			}
		}
		_ = w
	})

	t.Run("R-AUTHZ-009 rule 8 content that exists only in an unreadable member answers exactly like a missing package", func(t *testing.T) {
		w := newWorld(t)
		// npm-remote holds the package; bob cannot read npm-remote.
		vt.Put(w.arts.CachedItems, "npm-remote", tgz, "secret")
		w.remote.SetDoc("npm-remote", "left-pad", []string{"1.0.0"}, future(w, 1e9), false)
		_, hiddenErr := w.artifact(bob, "left-pad", "1.0.0")
		_, missingErr := w.artifact(bob, "no-such", "1.0.0")
		he, _ := errs.As(hiddenErr)
		me, _ := errs.As(missingErr)
		if he == nil || me == nil || he.Kind != me.Kind || he.Code != me.Code || he.Detail != me.Detail {
			t.Fatalf("hidden %v, missing %v", hiddenErr, missingErr)
		}
		_, hiddenMeta := w.metadata(bob, "left-pad")
		_, missingMeta := w.metadata(bob, "no-such")
		he, _ = errs.As(hiddenMeta)
		me, _ = errs.As(missingMeta)
		if he == nil || me == nil || he.Kind != errs.NotFound || he.Kind != me.Kind || he.Code != me.Code || he.Detail != me.Detail {
			t.Fatalf("metadata: hidden %v, missing %v", hiddenMeta, missingMeta)
		}
	})
}

func TestDeployTargetOfTheResolver(t *testing.T) {
	w := newWorld(t)
	tgt, err := w.r.DeployTarget(w.v)
	if err != nil || tgt.Class != repository.Local {
		t.Fatalf("target %+v err %v", tgt, err)
	}
	_ = http.StatusOK
}

func TestNewRefusesAnEngineWithoutItsParts(t *testing.T) {
	for name, o := range map[string]virtual.Options{
		"no router":  {Decider: vt.NewDecider(t, specs("read"), nil), Locals: vt.NewRows()},
		"no decider": {Router: &vt.Router{}, Locals: vt.NewRows()},
		"no locals":  {Router: &vt.Router{}, Decider: vt.NewDecider(t, specs("read"), nil)},
	} {
		if _, err := virtual.New(o); err == nil {
			t.Errorf("%s: New accepted it", name)
		}
	}
}

// TestR_SIG_068_StoredAnswersTheFirstStoredHitWithoutServingIt: the walk a check at a document asks (signatures.md Q-SIG-241) takes
// the hit Artifact would serve first from the local members and the remote members' caches, never asks an upstream, passes over a
// cache whose object is lost, serves nothing and counts no resolution. Unit, milliseconds, a few bytes.
func TestR_SIG_068_StoredAnswersTheFirstStoredHitWithoutServingIt(t *testing.T) {
	stored := func(w *world, sub authz.Subject) (string, bool, error) {
		_, p := w.plan(sub, artifactOf("left-pad", "1.0.0"))
		hit, ok, err := w.r.Stored(context.Background(), p, w.arts)
		if err != nil || !ok {
			return "", ok, err
		}
		rec := httptest.NewRecorder()
		if err := hit(rec); err != nil {
			t.Fatal(err)
		}
		return rec.Body.String(), true, nil
	}
	t.Run("the local member first, the cache second, and never the upstream", func(t *testing.T) {
		w := newWorld(t, func(o *worldOpts) { o.members = []repository.Repository{remote, local} })
		vt.Put(w.arts.CachedItems, "npm-remote", tgz, "cached-bytes")
		vt.Put(w.arts.UpstreamItems, "npm-remote", tgz, "upstream-bytes")
		if body, ok, err := stored(w, alice); err != nil || !ok || body != "cached-bytes" {
			t.Fatalf("the cache: %q %v %v", body, ok, err)
		}
		vt.Put(w.arts.LocalItems, "npm-local", tgz, "local-bytes")
		if body, ok, err := stored(w, alice); err != nil || !ok || body != "local-bytes" {
			t.Fatalf("the local member: %q %v %v", body, ok, err)
		}
		if slices.Contains(w.arts.Calls(), "fetch:npm-remote") {
			t.Fatalf("the upstream was asked: %v", w.arts.Calls())
		}
		if n := counter(t, w.reg, "quader_virtual_resolutions_total", map[string]string{"repo": "it/npm-all", "source": "local"}); n != 0 {
			t.Fatalf("a resolution was counted: %v", n)
		}
	})
	t.Run("nothing stored, and a lost cache, are no hit and no error", func(t *testing.T) {
		w := newWorld(t)
		vt.Put(w.arts.UpstreamItems, "npm-remote", tgz, "upstream-bytes")
		w.arts.CachedErr["npm-remote"] = errs.E(errs.Unavailable, errs.CodeContentUnavailable, "lost")
		if _, ok, err := stored(w, alice); ok || err != nil {
			t.Fatalf("ok %v err %v", ok, err)
		}
	})
	t.Run("a failed check of a cached item goes on to the next cache, and is the answer when no member is left to serve it", func(t *testing.T) {
		refused := errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "the stored file is contradicted")
		w := newWorld(t, func(o *worldOpts) { o.members = []repository.Repository{local, remote, remote2} })
		w.arts.CachedErr["npm-remote"] = refused
		if _, ok, err := stored(w, alice); ok || err != nil {
			t.Fatalf("the next member's upstream may serve it: ok %v err %v, want no hit and no error", ok, err)
		}
		vt.Put(w.arts.CachedItems, "npm-remote2", tgz, "second")
		if body, ok, err := stored(w, alice); err != nil || !ok || body != "second" {
			t.Fatalf("the next member's cache: %q %v %v", body, ok, err)
		}
		w = newWorld(t)
		w.arts.CachedErr["npm-remote"] = refused
		if _, ok, err := stored(w, alice); ok || !errors.Is(err, refused) {
			t.Fatalf("the only member that holds it: ok %v err %v, want its failure", ok, err)
		}
	})
	t.Run("another failure of a cache ends the walk", func(t *testing.T) {
		w := newWorld(t)
		w.arts.CachedErr["npm-remote"] = errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail, "outage")
		if _, _, err := stored(w, alice); errs.KindOf(err) != errs.Unavailable {
			t.Fatalf("err %v", err)
		}
	})
}
