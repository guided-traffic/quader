package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	npmformat "github.com/guided-traffic/quader/internal/formats/npm"
	"github.com/guided-traffic/quader/internal/qname"
)

// refusingExchanger is a CI exchange that refuses every exchange with one error and records the requests.
type refusingExchanger struct {
	err  error
	seen []ci.ExchangeRequest
}

func (x *refusingExchanger) CheckAddress(context.Context, audit.Source) error         { return x.err }
func (x *refusingExchanger) Refused(context.Context, audit.Source, *ci.ExchangeError) {}
func (x *refusingExchanger) Exchange(_ context.Context, req ci.ExchangeRequest) (ci.ExchangeResult, error) {
	x.seen = append(x.seen, req)
	if x.err != nil {
		return ci.ExchangeResult{}, x.err
	}
	return ci.ExchangeResult{AccessToken: "qdr_cit_x"}, nil
}

func TestR_NPM_022_TheExchangeRefusalsAnswerAsTheRoutesPromise(t *testing.T) {
	ctx := context.Background()
	exchange := formats.TrustedExchange{Format: npmformat.ID, Package: "@acme/ui", IDToken: "id", TTL: 15 * time.Minute}
	t.Run("the request is the generic exchange's, bound to the package and naming npm's audit event", func(t *testing.T) {
		x := &refusingExchanger{}
		tok, err := trustedPublishing{x: x, cfg: config.CIExchange{Enabled: true}}.Exchange(ctx, nil, exchange)
		if err != nil || tok.Token != "qdr_cit_x" || len(x.seen) != 1 {
			t.Fatal(tok, err, x.seen)
		}
		r := x.seen[0]
		if r.GrantType != ci.GrantTypeTokenExchange || r.SubjectTokenType != ci.TokenTypeIDToken || r.SubjectToken != "id" || r.Scope != "" ||
			r.TTLSeconds == nil || *r.TTLSeconds != 900 || r.Package == nil ||
			*r.Package != (ci.PackageBinding{Format: "npm", Name: "@acme/ui", Event: audit.EventNPMTrustedExchange}) {
			t.Fatalf("%+v %+v", r, r.Package)
		}
	})
	for _, c := range []struct {
		reason reason.Reason
		kind   errs.Kind
	}{
		{reason.AudienceInvalid, errs.Unauthenticated},
		{reason.SignatureInvalid, errs.Unauthenticated},
		{reason.UnknownIssuer, errs.Unauthenticated},
		{reason.SubjectTokenReplayed, errs.Unauthenticated},
		{reason.NoMatchingMapping, errs.Forbidden},
		{reason.ScopeNotGranted, errs.Forbidden},
		{reason.MalformedRequest, errs.Invalid},
		{reason.RateLimited, errs.RateLimited},
		{reason.DatabaseUnavailable, errs.Unavailable},
		{reason.Internal, errs.Internal},
	} {
		t.Run(string(c.reason), func(t *testing.T) {
			x := &refusingExchanger{err: &ci.ExchangeError{Reason: c.reason, Description: "the description", RetryAfter: time.Second}}
			_, err := trustedPublishing{x: x, cfg: config.CIExchange{Enabled: true, ExposeReason: true}}.Exchange(ctx, nil, exchange)
			var e *errs.Error
			if !errors.As(err, &e) || e.Kind != c.kind || !strings.Contains(e.Detail, string(c.reason)) {
				t.Fatalf("%v", err)
			}
			if retry := c.kind == errs.RateLimited || c.kind == errs.Unavailable; retry != (e.RetryAfter > 0) {
				t.Fatalf("retry after %v", e.RetryAfter)
			}
		})
	}
	t.Run("expose_reason false keeps the reason out of a refusal of the request or the token", func(t *testing.T) {
		x := &refusingExchanger{err: &ci.ExchangeError{Reason: reason.AudienceInvalid, Description: "the aud claim does not name this installation"}}
		_, err := trustedPublishing{x: x, cfg: config.CIExchange{Enabled: true}}.Exchange(ctx, nil, exchange)
		var e *errs.Error
		if !errors.As(err, &e) || e.Kind != errs.Unauthenticated || strings.Contains(e.Detail, "audience_invalid") || strings.Contains(e.Detail, "does not name") {
			t.Fatalf("%v", err)
		}
	})
	t.Run("the address limiter refuses before the exchange, and a switched-off exchange is not found", func(t *testing.T) {
		x := &refusingExchanger{err: &ci.ExchangeError{Reason: reason.RateLimited, Description: "slow down", RetryAfter: time.Second}}
		if err := (trustedPublishing{x: x, cfg: config.CIExchange{Enabled: true}}).Admit(ctx, nil); errs.KindOf(err) != errs.RateLimited {
			t.Fatalf("%v", err)
		}
		off := trustedPublishing{x: x}
		if err := off.Admit(ctx, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := off.Exchange(ctx, nil, exchange); errs.KindOf(err) != errs.NotFound || len(x.seen) != 0 {
			t.Fatalf("%v %v", err, x.seen)
		}
	})
}

func TestR_VSX_027_TheExchangeOfOvsxBindsTheExtensionToTheRepository(t *testing.T) {
	ctx := context.Background()
	repo, err := qname.ParseRepo("it/vsx-own")
	if err != nil {
		t.Fatal(err)
	}
	x := &refusingExchanger{}
	tp := trustedPublishing{x: x, cfg: config.CIExchange{Enabled: true}, baseURL: "https://quader.example.com"}
	tok, err := tp.Exchange(ctx, nil, formats.TrustedExchange{Format: "vsx", Package: "acme.hello", Repository: repo, IDToken: "id"})
	if err != nil || tok.Token != "qdr_cit_x" || len(x.seen) != 1 {
		t.Fatal(tok, err, x.seen)
	}
	r := x.seen[0]
	if r.TTLSeconds != nil || r.Package == nil || *r.Package != (ci.PackageBinding{Format: "vsx", Name: "acme.hello", Repository: "it/vsx-own"}) {
		t.Fatalf("the request asks the default lifetime and binds the repository, no event of npm's: %+v %+v", r, r.Package)
	}
	if got := tp.Audience(); got != "https://quader.example.com" {
		t.Fatalf("audience %q", got)
	}
	if got := (trustedPublishing{x: x, baseURL: "https://quader.example.com"}).Audience(); got != "" {
		t.Fatalf("a switched-off exchange names no audience: %q", got)
	}
}
