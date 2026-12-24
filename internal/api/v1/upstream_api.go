package v1

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
)

// The upstream-test operations of R-REPO-024. The saved test needs repositories:write-config or, for an
// Owner of the project, the project; the unsaved test of a project needs the same. The egress rules of the
// installation apply to a probe whoever sends it: they are checked when the connection is made. The
// handlers are thin: the repository service validates the section, a refusal of it answers as a problem, and the prober in
// internal/proxy/upstream runs the test's stages, answered as they are decided (api-and-ui.md R-UI-288, streamConnectionTest); a
// stage that fails is a result, not an error, so the stream is 200 whatever the upstream does and its stages say what happened.
//
// Both tests take a unit of the caller's budget of upstream tests first (LimiterUpstreamTests, 60 an hour per principal, R-REPO-024):
// a test tells its caller whether the upstream accepts a credential, from Quader's address, so the budget bounds how fast anyone can
// guess a credential through Quader. Above it the answer is 429 with Retry-After and no probe is sent.

// LimiterUpstreamTests names the cluster limiter of the upstream tests, a bucket per principal.
const LimiterUpstreamTests = "api.upstream_tests"

// The budget of upstream tests per principal: 60 at once, refilled at 60 an hour, generous for an administrator who tests the
// repositories of a project in a row and orders of magnitude below the write class's 10 a second.
const (
	UpstreamTestsBurst   = 60
	UpstreamTestsPerHour = 60
)

// UpstreamTestLimiter decides a take of a principal's budget of upstream tests; *kv.Limiter is one.
type UpstreamTestLimiter interface {
	Take(ctx context.Context, bucket string) kv.Verdict
}

// mayTestUpstream takes a unit of the caller's budget of upstream tests; nil admits (a replica without the limiter set).
func (s *Server) mayTestUpstream(r *http.Request) error {
	lim := s.o.UpstreamTests
	if lim == nil {
		return nil
	}
	if v := lim.Take(r.Context(), httpcaller.PrincipalFrom(r.Context()).ID); !v.Allowed {
		return errs.E(errs.RateLimited, errs.CodeRateLimited,
			"Too many upstream tests; retry after the period in the Retry-After header.", errs.WithRetryAfter(v.RetryAfter))
	}
	return nil
}

// TestRepositoryUpstream implements POST /api/v1/projects/{projectKey}/repositories/{repoKey}/upstream-test.
func (s *Server) TestRepositoryUpstream(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string) {
	key := qname.Repo{Project: projectKey, Key: repoKeyText}
	svc, err := s.repositoryService()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	// The optional body names a file to ask in place of the format's probe resource (Q-REPO-546).
	var in gen.UpstreamTestOptions
	body, err := readOptionalBody(w, r, int64(s.o.API.Config.MaxConfigurationBodyBytes))
	if err == nil && body != nil {
		if err = requireJSON(r, MediaJSON); err == nil {
			err = StrictUnmarshal(body, &in)
		}
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if err := s.mayTestUpstream(r); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	run, err := svc.UpstreamTest(r.Context(), key, strOf(in.Path))
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	streamConnectionTest(w, r, run)
}

// TestUpstream implements POST /api/v1/projects/{projectKey}/upstream-tests.
func (s *Server) TestUpstream(w http.ResponseWriter, r *http.Request, _ string) {
	svc, err := s.repositoryService()
	var body []byte
	if err == nil {
		body, err = ReadBody(w, r, MediaJSON, int64(s.o.API.Config.MaxConfigurationBodyBytes))
	}
	if err == nil {
		err = checkSyntax(body) // the service decodes the document itself
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	caller, err := s.writeCaller(r)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if err := s.mayTestUpstream(r); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	run, err := svc.UpstreamTestUnsaved(r.Context(), caller, body)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	streamConnectionTest(w, r, run)
}
