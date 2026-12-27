package formathost

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// R-STOR-004, H-14: a caller's fetches count under the key of its uploads, an anonymous caller's under its address prefix, and the
// installation's own work, a pass's fetch included, under none. A pass-through query counts on its caller's part of the fetch slots under
// the same key (R-REPO-040).
func TestR_STOR_004_ACallersFetchesCountUnderTheKeyOfItsUploads(t *testing.T) {
	const token = "0192f1c4-0000-7000-8000-0000000000c1"
	charged := func(kind limits.SubjectKind, ref string) *limits.Charge {
		return &limits.Charge{Subject: limits.Subject{Kind: kind, Ref: ref}}
	}
	job := authz.Subject{ID: "mapping", TokenID: token, CI: &claims.Frozen{}}
	for _, c := range []struct {
		name   string
		sub    authz.Subject
		charge *limits.Charge
		want   string
	}{
		{"a person", authz.Subject{ID: "u-1"}, charged(limits.KindUser, "u-1"), authz.Subject{ID: "u-1"}.UploaderKey()},
		{"a CI job", job, charged(limits.KindCI, "issuer:project"), token},
		{"an anonymous caller", authz.Subject{Anonymous: true}, charged(limits.KindAnonymous, "2001:db8::/64"), "anonymous:2001:db8::/64"},
		{"the image scanning's pull", authz.Subject{}, charged(limits.KindSystem, "system"), ""},
		{"a request nobody is charged for", authz.Subject{}, nil, ""},
	} {
		ctx := context.Background()
		if c.charge != nil {
			ctx = limits.WithCharge(ctx, c.charge)
		}
		if got := spoolKey(ctx, c.sub); got != c.want {
			t.Errorf("%s counts under %q, want %q", c.name, got, c.want)
		}
	}

	repo := repository.Repository{Name: qname.Repo{Project: "web", Key: "npm-remote"}, Class: repository.Remote, Format: "npm"}
	preq := proxy.Request{Caller: proxy.CallerFacts{Actor: audit.Actor{Kind: "user", ID: "u-1"}, SpoolKey: "u-1"}}
	(&backgroundFacts{fill: fillDownloadAhead, charge: charged(limits.KindUser, "u-1")}).apply(context.Background(), &preq, &formats.Request{Repo: &repo}, formats.PathInfo{}, formats.Path{Path: "a"})
	if preq.Caller.SpoolKey != "" {
		t.Errorf("a background download a person started counts under %q, want nobody", preq.Caller.SpoolKey)
	}

	alice := authz.Subject{ID: "u-1"}
	ctx := limits.WithCharge(context.Background(), charged(limits.KindUser, "u-1"))
	if got := queryCaller(ctx, alice); got != alice.UploaderKey() {
		t.Errorf("a person's query counts under %q", got)
	}
	if got := queryCaller(withBackground(ctx, &backgroundFacts{fill: fillDownloadAhead}), alice); got != "" {
		t.Errorf("a query made for a background download counts under %q, want nobody", got)
	}
}
