package v1

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/authz"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
)

// TestR_CUR_012_WhatTheUpstreamWroteGoesToWhoManagesOrStartedIt: the excerpt, the limit's headers and the address the upstream named
// reach a holder of manage and the person who started the row or the bulk; another reader gets them null with upstreamWithheld, and
// keeps what Quader knows (class, code, status, Retry-After, detail; the address only where it reads the configuration, Q-CUR-325, which
// no caller of this test does). The limit has no starter: only manage reads its answer. Unit, microseconds, a failure of a few hundred
// bytes.
func TestR_CUR_012_WhatTheUpstreamWroteGoesToWhoManagesOrStartedIt(t *testing.T) {
	const me, other = "0190c3e2-7a1b-7c3d-8e4f-5a6b7c8d9e01", "0190c3e2-7a1b-7c3d-8e4f-5a6b7c8d9e02"
	s := New(Options{RemoteDownloads: RemoteDownloadsServices{Decider: deliversOnly{}}})
	ctx := httpcaller.WithPrincipal(context.Background(), httpcaller.Principal{ID: me, Name: "mia"})
	target := downloadTarget{ID: 7, Key: qname.Repo{Project: "p", Key: "r"}, Format: "npm", Upstream: "https://registry.internal.example/"}
	failure := func() *remotecuration.Failure {
		return &remotecuration.Failure{
			Class: remotecuration.ClassUpstreamAuth, Step: remotecuration.StepStatus, Code: "upstream_auth_failed",
			Address: "https://registry.internal.example/left-pad/-/left-pad-1.3.0.tgz", Target: "https://mirror.internal.example/left-pad",
			Status: 403, Excerpt: "<html><body>403 Forbidden: account svc-build on proxy-7.corp</body></html>", RetryAfter: 30,
			Headers: map[string]string{"RateLimit-Remaining": "0"}, Detail: "registry.internal.example refused the repository's credentials.",
			Attempt: 1, At: time.Date(2026, 12, 2, 20, 0, 0, 0, time.UTC),
		}
	}
	cases := []struct {
		name     string
		manage   bool
		by       string
		upstream bool
	}{
		{"a reader, another person's row", false, other, false},
		{"a reader, a client's row no person started", false, "", false},
		{"the reader who started the row", false, me, true},
		{"a holder of manage, another person's row", true, other, true},
		{"a holder of manage, a client's row", true, "", true},
	}
	for _, tc := range cases {
		t.Run("R-CUR-012 "+tc.name, func(t *testing.T) {
			acc, err := edge.Begin(ctx, rowRights{manage: tc.manage}, authz.Subject{Name: "mia"})
			if err != nil {
				t.Fatal(err)
			}
			row := queue.Row{ID: "row", Name: "left-pad", Version: "1.3.0", StartedBy: tc.by, Origin: remotecuration.OriginPerson, Failure: failure()}
			checkFailure(t, "row", s.downloadView(ctx, acc, target, row)["failure"], tc.upstream, tc.upstream)
			bulk := queue.Bulk{ID: "bulk", Level: "package", Subject: "left-pad", StartedBy: tc.by, Failure: failure()}
			checkFailure(t, "bulk", s.bulkView(ctx, acc, target, bulk, nil)["failure"], tc.upstream, tc.upstream)
			lim, _ := limitView(target, queue.Limit{Failure: *failure()}, true, s.failureReader(ctx, target, downloadManager(ctx, acc, target.Key)), time.Now()).(map[string]any)
			checkFailure(t, "limit", lim["failure"], tc.manage, tc.manage)
		})
	}

	t.Run("R-CUR-012 a failure without the upstream's words withholds nothing", func(t *testing.T) {
		got := failureView(&remotecuration.Failure{Class: remotecuration.ClassNetwork, Step: remotecuration.StepConnect, Code: "upstream_unreachable"}, failureReader{}, true)
		if got["upstreamWithheld"] != false {
			t.Errorf("upstreamWithheld %v, want false where no excerpt, header or target existed", got["upstreamWithheld"])
		}
	})
}

// checkFailure asserts a failure's view for a reader who reads the upstream's words (upstream) or not, and the addresses asked or not.
func checkFailure(t *testing.T, what string, v any, upstream, addresses bool) {
	t.Helper()
	f, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("%s: failure %T, want an object", what, v)
	}
	for _, k := range []string{"excerpt", "headers", "target"} {
		if (f[k] != nil) != upstream {
			t.Errorf("%s: %s = %v, want present %v", what, k, f[k], upstream)
		}
	}
	if f["upstreamWithheld"] != !upstream {
		t.Errorf("%s: upstreamWithheld %v, want %v", what, f["upstreamWithheld"], !upstream)
	}
	for _, k := range []string{"class", "step", "code", "status", "retryAfter", "detail", "attempt", "at"} {
		if f[k] == nil {
			t.Errorf("%s: %s is null, every reader reads what Quader knows", what, k)
		}
	}
	if (f["address"] != nil) != addresses || f["addressWithheld"] != !addresses {
		t.Errorf("%s: address %v, addressWithheld %v, want the address present %v", what, f["address"], f["addressWithheld"], addresses)
	}
	if detail, _ := f["detail"].(string); !addresses && strings.Contains(detail, "internal.example") {
		t.Errorf("%s: detail %q names a host the reader does not read", what, detail)
	}
}
