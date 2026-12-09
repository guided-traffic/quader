package ci

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/jws"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/profile"
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/ci/subject"
	"github.com/guided-traffic/quader/test/oidcstub"
)

// The guard of R-CI-012 (Q-CI-9, the owner's option (c)): no fork pipeline gets a token, whatever the mappings say. The
// tokens are the ones GitLab 19.0.1 issued (test/oidcstub/testdata, a few kilobytes each) and the fixtures of the GitHub and
// Forgejo profiles; every test runs in milliseconds.

// recordedClaims are the claims of a recorded GitLab ID token of test/oidcstub/testdata.
func recordedClaims(t *testing.T, name string) claims.Claims {
	t.Helper()
	raw, err := os.ReadFile("../../test/oidcstub/testdata/id-token-" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var fx struct {
		Claims map[string]any `json:"claims"`
	}
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatal(err)
	}
	return claims.Claims(fx.Claims)
}

// everythingMatches is a mapping set in which every tier matches any job of the recorded pipelines: the every-job mapping,
// a system mapping and a project's mapping, each on the event the fork's merge request pipeline carries too.
func everythingMatches() MappingSet {
	sys := mappingOf(TierSystem, 10, "mr-read", onClaim("pipeline_source", "merge_request_event"), readGrant("web/npm-internal"))
	push := mappingOf(TierSystem, 20, "push-read", onClaim("pipeline_source", "push"), readGrant("web/npm-internal"))
	web := mappingOf(ProjectTier("web"), 10, "web-mr", onClaim("pipeline_source", "merge_request_event"), readGrant("web-npm"))
	return newMappingSet("iid", 1, 1, []Mapping{sys, push, web, everyJobMapping()})
}

func TestR_CI_012_AForkPipelineIsRefusedBeforeAnyMapping(t *testing.T) {
	set := everythingMatches()
	for _, name := range []string{"merge-request-fork-in-parent", "merge-request-fork-by-parent-member"} {
		c := recordedClaims(t, name)
		for kind, sel := range map[string]Selection{"exchange": Select(set, gitlabRoles(), c), "dry run": SelectTraced(set, gitlabRoles(), c)} {
			if sel.Failure != reason.ForkPipelineRefused || len(sel.Contributions) != 0 || len(sel.Trace) != 0 || len(sel.Dropped) != 0 {
				t.Errorf("%s, %s: failure %q, selected %v, %d trace entries", name, kind, sel.Failure, names(sel.Mappings()), len(sel.Trace))
			}
		}
	}
	// The other recorded pipelines run in the project that owns the code (a fork's own pipeline runs in the fork): each
	// passes the guard and gets what the set gives it.
	for _, name := range []string{"merge-request-same-project", "merge-request-fork-in-fork", "push-protected-branch", "schedule"} {
		if sel := Select(set, gitlabRoles(), recordedClaims(t, name)); sel.Failure == reason.ForkPipelineRefused || len(sel.Contributions) == 0 {
			t.Errorf("%s: failure %q, selected %v", name, sel.Failure, names(sel.Mappings()))
		}
	}
	if s, ok := reason.ForkPipelineRefused.OAuth(); s != 400 || ok != "invalid_request" {
		t.Errorf("fork_pipeline_refused answers %d %s", s, ok)
	}
}

func TestR_CI_012_PullRequestTargetIsRefusedOnGitHubAndForgejo(t *testing.T) {
	for _, id := range []string{KindGitHub, "forgejo"} {
		p, _ := profile.ByID(id)
		events := mappingOf(TierSystem, 10, "events", claims.Node{Claim: "event_name", Glob: new("*")}, readGrant("web/npm-internal"))
		set := newMappingSet("iid", 1, 1, []Mapping{events, everyJobMapping()})
		for event, refused := range map[string]bool{"pull_request_target": true, "pull_request": false, "push": false} {
			c := maps.Clone(p.Fixture.Claims)
			c["event_name"] = event
			sel := SelectTraced(set, p.Roles, claims.Claims(c))
			if got := sel.Failure == reason.ForkPipelineRefused; got != refused || (refused && (len(sel.Contributions) != 0 || len(sel.Trace) != 0)) {
				t.Errorf("%s, %s: failure %q, selected %v", id, event, sel.Failure, names(sel.Mappings()))
			}
		}
	}
}

// A GitLab before 18.4 sends no job_project_id, so its fork pipeline in the parent could not be told apart (Q-CI-109): the
// profile requires the claim, the subject validation refuses a token without it, and no issuer configuration drops it.
func TestR_CI_012_AGitLabTokenWithoutJobProjectIDIsRefused(t *testing.T) {
	is, fields := buildIssuer(base(), limits())
	if len(fields) > 0 || !slices.Contains(is.RequiredClaims, "job_project_id") {
		t.Fatalf("the GitLab issuer requires %v (%v)", is.RequiredClaims, codes(fields))
	}
	now := time.Now()
	stub, err := oidcstub.New(oidcstub.Config{PublicURL: is.Issuer, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	recorded := recordedClaims(t, "merge-request-fork-in-parent")
	verify := func(remove ...string) error {
		raw, err := stub.Mint(oidcstub.MintOptions{Base: recorded, Remove: remove})
		if err != nil {
			t.Fatal(err)
		}
		u, err := subject.Parse(raw, 16384)
		if err != nil {
			t.Fatal(err)
		}
		_, err = u.Verify(context.Background(), is.Settings(), stubKeys(t, stub), now)
		return err
	}
	if err := verify(); err != nil {
		t.Fatalf("the recorded token with job_project_id: %v", err)
	}
	var f *subject.Failure
	if err := verify("job_project_id"); !errors.As(err, &f) || f.Reason != reason.RequiredClaimMissing {
		t.Fatalf("a token without job_project_id: %v", err)
	}
	in := base()
	in.RequiredClaims = []string{"iss", "aud", "exp", "sub", "project_id"}
	if _, fields := buildIssuer(in, limits()); !slices.Contains(codes(fields), "/requiredClaims invalid_claims") {
		t.Errorf("an issuer that does not require job_project_id is saved: %v", codes(fields))
	}
}

// stubKeys is the double's published key set as the key store holds it.
func stubKeys(t *testing.T, stub *oidcstub.Server) subject.KeySource {
	t.Helper()
	rec := httptest.NewRecorder()
	stub.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, oidcstub.JWKSPath, nil))
	set, err := jws.ParseJWKS(rec.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	var keys staticKeys
	for _, k := range set.Keys {
		keys = append(keys, subject.Key{KID: k.KID, KTY: k.KTY, Alg: k.Alg, Public: k.Public})
	}
	return keys
}

type staticKeys []subject.Key

func (s staticKeys) Keys(_ context.Context, kid, _ string) ([]subject.Key, error) {
	for _, k := range s {
		if k.KID == kid {
			return []subject.Key{k}, nil
		}
	}
	return nil, subject.ErrUnknownKey
}
