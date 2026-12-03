package engine

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
)

// TestR_BAS_020_ARefusedRenewalEndsTheAnswers: the main installation refuses to renew the answers of a subject that is blocked or
// at its request figures (R-LIM-025, Q-BAS-554), and the Bastion then serves it no more hits once its answers end. A full reader's
// shape answer is renewed by the check in the background: a check answered throttled renews nothing, so after the period the read
// is the conditional request and the caller gets the main installation's 429. A narrowed reader's package answer is renewed by the
// conditional request: a 429 renews nothing, so every later read asks again. A 429 is followed by no check (Q-BAS-544). Over the
// engine's double of the main installation; milliseconds, blobs of 64 bytes.
func TestR_BAS_020_ARefusedRenewalEndsTheAnswers(t *testing.T) {
	longEntries := options{cfg: []func(*configT){func(c *configT) { c.Bastion.Cache.ArtifactRevalidateAfter = time.Hour }}}
	limitedBy := func(p *pkgHarness, tok string) {
		viaDo, viaCheck := p.main.doFn, p.main.checkFn
		p.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
			if tokenOf(f.Request.Header) == tok {
				sub, _, _ := p.site.subject(tok)
				return resp(http.StatusTooManyRequests, marking(iface.ClassPass, "", pkgRepo, sub), http.Header{"Retry-After": {"60"}}, ""), nil
			}
			return viaDo(f)
		}
		p.main.checkFn = func(req iface.CheckRequest) (iface.CheckAnswer, error) {
			if req.Credential != nil && *req.Credential == tok {
				secs := 60
				return iface.CheckAnswer{Subject: iface.Subject{Kind: iface.SubjectThrottled, RetryAfterSeconds: &secs}, Repositories: map[string]iface.RepositoryRead{}}, nil
			}
			return viaCheck(req)
		}
	}
	refused := func(t *testing.T, p *pkgHarness, path, tok, what string) {
		t.Helper()
		m := p.mark()
		if w := p.get(path, "Authorization", bearer(tok)); w.Code != http.StatusTooManyRequests {
			t.Fatalf("%s: %d, want the main installation's 429", what, w.Code)
		}
		p.e.wg.Wait()
		p.wantCost(t, what, m, 0, 1, 0)
	}

	t.Run("a full reader whose renewing check is refused", func(t *testing.T) {
		p := newPkgHarness(t, longEntries)
		path := p.site.blob("app", "f", 64)
		p.read(t, path, p.full)
		period := p.cfg.Bastion.Answers.Period
		p.clock.advance(period/5*4 + time.Second)
		limitedBy(p, p.full)
		m := p.mark()
		p.read(t, path, p.full) // still a hit: the answer is usable, and in its last fifth the check renews it
		p.e.wg.Wait()
		p.wantCost(t, "the hit in the last fifth", m, 1, 0, 0)
		if sa := p.e.answers.shape(context.Background(), credentialKey(p.full), pkgRepo); sa == nil || sa.ObtainedAt.Equal(p.clock.now()) {
			t.Fatalf("a refused check renewed the shape answer: %+v", sa)
		}
		p.clock.advance(period/5 + time.Second)
		refused(t, p, path, p.full, "the read after the period")
	})

	t.Run("a narrowed reader whose renewing conditional request is refused", func(t *testing.T) {
		p := newPkgHarness(t, longEntries)
		path := p.site.blob("app", "n", 64)
		tok := p.narrowed(t, "narrowed", "app")
		p.viaSibling(t, path, tok)
		m := p.mark()
		p.read(t, path, tok)
		p.wantCost(t, "the hit on the package answer", m, 0, 0, 0)
		p.clock.advance(p.cfg.Bastion.Answers.Period + time.Second)
		limitedBy(p, tok)
		refused(t, p, path, tok, "the read after the period")
		refused(t, p, path, tok, "the next read")
		if pa := p.e.answers.pkg(context.Background(), credentialKey(tok), pkgRepo, "app"); pa != nil {
			t.Fatalf("a refused conditional request renewed the package answer: %+v", pa)
		}
	})
}
