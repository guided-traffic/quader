package oci

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// noTarget is the resolution of a virtual repository that has no deployment target (R-REPO-021).
type noTarget struct{ proceedResolver }

func (noTarget) DeployTarget(context.Context, *formats.Request) (*repository.Repository, error) {
	return nil, errs.E(errs.MethodNotAllowed, errs.CodeNoDeployTarget, "The virtual repository has no deployment target, so it takes no deploys.")
}

func memberOf(key string) vmember {
	return vmember{pm: formats.PlannedMember{Member: formats.RepoRef{Name: qname.Repo{Project: "it", Key: key}}}}
}

func rqWith(rules bool) *formats.Request {
	rq := &formats.Request{}
	rq.Endpoint.Rules = rules
	return rq
}

// ok writes a 200 with a body, as a member that has the item does.
func ok(w http.ResponseWriter) error {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("x"))
	return nil
}

func TestAWalkServesTheFirstMemberThatHasTheItemAndNamesIt(t *testing.T) {
	calls := 0
	steps := []step{
		{memberOf("first"), func(http.ResponseWriter) error { calls++; return errManifestUnknown() }},
		{memberOf("second"), func(w http.ResponseWriter) error { calls++; return ok(w) }},
		{memberOf("third"), func(w http.ResponseWriter) error { calls++; return ok(w) }},
	}
	rec := httptest.NewRecorder()
	if err := walk(context.Background(), rqWith(false), rec, steps, errManifestUnknown); err != nil {
		t.Fatal(err)
	}
	if calls != 2 || rec.Header().Get("Quader-Resolved-From") != "second" {
		t.Fatalf("calls %d, resolved from %q", calls, rec.Header().Get("Quader-Resolved-From"))
	}
}

// countingResolver records the resolutions a walk counts.
type countingResolver struct {
	formats.Resolver
	got *[]formats.ResolutionSource
}

func (r countingResolver) Resolved(_ *formats.Request, s formats.ResolutionSource) {
	*r.got = append(*r.got, s)
}

// resolverHost is a Host whose only service is the resolver.
type resolverHost struct {
	formats.Host
	r formats.Resolver
}

func (h resolverHost) Resolver() formats.Resolver { return h.r }

// TestR_REPO_047_APullThroughAVirtualRepositoryIsCountedByTheTierThatServed: the walk counts local for a local member, upstream for a
// remote member whose answer was forwarded, cache for one served from its cache, none when nothing serves, and nothing when a member's
// refusal ends it. Unit, microseconds.
func TestR_REPO_047_APullThroughAVirtualRepositoryIsCountedByTheTierThatServed(t *testing.T) {
	var got []formats.ResolutionSource
	rq := rqWith(false)
	rq.Host = resolverHost{r: countingResolver{got: &got}}
	local := memberOf("local")
	local.pm.Tier = formats.TierLocal
	remote := memberOf("hub")
	remote.pm.Tier = formats.TierRemote
	served := func(cs string) func(w http.ResponseWriter) error {
		return func(w http.ResponseWriter) error {
			if cs != "" {
				w.Header().Set("Cache-Status", cs)
			}
			return ok(w)
		}
	}
	miss := func(http.ResponseWriter) error { return errManifestUnknown() }
	for _, steps := range [][]step{
		{{local, served("")}},
		{{local, miss}, {remote, served("quader; fwd=uri-miss; fwd-status=200; stored")}},
		{{remote, served("quader; hit; ttl=300")}},
		{{remote, served("")}},
		{{local, miss}},
		{{local, func(http.ResponseWriter) error { return errs.E(errs.Conflict, errs.CodeConflict, "blocked") }}},
	} {
		_ = walk(context.Background(), rq, httptest.NewRecorder(), steps, errManifestUnknown)
	}
	want := []formats.ResolutionSource{formats.ResolvedLocal, formats.ResolvedUpstream, formats.ResolvedCache, formats.ResolvedCache, formats.ResolvedNone}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("counted %v, want %v", got, want)
	}
}

func TestAWalkNamesNoMemberOnAnEndpointWithRules(t *testing.T) {
	rec := httptest.NewRecorder()
	if err := walk(context.Background(), rqWith(true), rec, []step{{memberOf("a"), ok}}, errManifestUnknown); err != nil {
		t.Fatal(err)
	}
	if got := rec.Header().Get("Quader-Resolved-From"); got != "" {
		t.Fatalf("Quader-Resolved-From = %q on an endpoint with exposure rules", got)
	}
}

func TestAMemberThatFailsDoesNotMakeTheItemUnknown(t *testing.T) {
	down := errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "docker-hub did not answer.")
	steps := []step{
		{memberOf("a"), func(http.ResponseWriter) error { return errManifestUnknown() }},
		{memberOf("hub"), func(http.ResponseWriter) error { return down }},
		{memberOf("c"), func(http.ResponseWriter) error { return errManifestUnknown() }},
	}
	err := walk(context.Background(), rqWith(false), httptest.NewRecorder(), steps, errManifestUnknown)
	if errs.KindOf(err) != errs.UpstreamFailed {
		t.Fatalf("err = %v, want the failure of the member that could not be asked", err)
	}
	// With every member answering "not found", the item is unknown.
	steps[1].run = func(http.ResponseWriter) error { return errManifestUnknown() }
	if err := walk(context.Background(), rqWith(false), httptest.NewRecorder(), steps, errManifestUnknown); errs.KindOf(err) != errs.NotFound {
		t.Fatalf("err = %v, want 404", err)
	}
	// A member the caller may not fill counts as a miss, not as a refusal of the request.
	steps[1].run = func(http.ResponseWriter) error {
		return errs.E(errs.Forbidden, errs.CodePopulateNotPermitted, "not permitted")
	}
	if err := walk(context.Background(), rqWith(false), httptest.NewRecorder(), steps, errManifestUnknown); errs.KindOf(err) != errs.NotFound {
		t.Fatalf("err = %v, want 404", err)
	}
}

// TestR_EP_018_AWalkOnAnEndpointWithRulesWordsAMembersAnswerAsItsOwn: a member's failure and a member's refusal by its delivery rules name
// the virtual repository, and keep the code and what the refusal's record reads; on any other endpoint both name the member. Unit tier,
// microseconds.
func TestR_EP_018_AWalkOnAnEndpointWithRulesWordsAMembersAnswerAsItsOwn(t *testing.T) {
	refused := &rules.Refusal{RepoID: 2, Repo: qname.Repo{Project: "it", Key: "hub"}, Name: "library/app", Version: "1", Reason: rc.ReasonBlocked, Kind: rules.KindArtifact}
	for _, c := range []struct {
		member error
		code   string
	}{
		{errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The upstream of it/hub did not answer."), errs.CodeUpstreamFailed},
		{refused.Err(nil), errs.CodeNotAllowedInRepository},
	} {
		for _, onRules := range []bool{true, false} {
			rq := rqWith(onRules)
			rq.Repo = &repository.Repository{Name: qname.Repo{Project: "it", Key: "virtual"}}
			steps := []step{{memberOf("hub"), func(http.ResponseWriter) error { return c.member }}}
			e, ok := errs.As(walk(context.Background(), rq, httptest.NewRecorder(), steps, errManifestUnknown))
			if !ok || e.Code != c.code || strings.Contains(e.Detail, "it/hub") == onRules || strings.Contains(e.Detail, "it/virtual") != onRules {
				t.Errorf("%s on an endpoint with rules %v: %v", c.code, onRules, e)
			}
			if rf, _ := rules.RefusalOf(e); c.code == errs.CodeNotAllowedInRepository && rf != refused {
				t.Errorf("the refusal's record is lost: %v", rf)
			}
		}
	}
}

func TestAnAnswerThatHasStartedEndsTheWalk(t *testing.T) {
	later := false
	steps := []step{
		{memberOf("a"), func(w http.ResponseWriter) error {
			w.WriteHeader(http.StatusOK)
			return errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "cut")
		}},
		{memberOf("b"), func(w http.ResponseWriter) error { later = true; return ok(w) }},
	}
	if err := walk(context.Background(), rqWith(false), httptest.NewRecorder(), steps, errManifestUnknown); err == nil || later {
		t.Fatalf("err = %v, later member asked = %v", err, later)
	}
}

func TestATagsListUnionIsSortedWithoutRepeatsAndNamesTheMemberOfEachTag(t *testing.T) {
	a := formats.MemberDocument{Member: formats.RepoRef{Name: qname.Repo{Project: "it", Key: "hub"}}, Tier: formats.TierRemote, Position: 0, Doc: taglistDoc("app", "latest", "2", "10")}
	b := formats.MemberDocument{Member: formats.RepoRef{Name: qname.Repo{Project: "it", Key: "mine"}}, Tier: formats.TierLocal, Position: 1, Doc: taglistDoc("app", "latest", "1")}
	out, err := virtualAdapter{}.Merge(context.Background(), nil, formats.Path{Path: "app/_taglist"}, []formats.MemberDocument{a, b})
	if err != nil {
		t.Fatal(err)
	}
	var got mergedTaglist
	if err := json.Unmarshal(out.Doc, &got); err != nil {
		t.Fatal(err)
	}
	if want := []string{"1", "10", "2", "latest"}; !reflect.DeepEqual(got.Tags, want) {
		t.Fatalf("tags = %v, want %v", got.Tags, want)
	}
	source := map[string]string{}
	for i, tag := range got.Tags {
		source[tag] = got.Members[got.From[i]]
	}
	if source["latest"] != "mine" || source["2"] != "hub" || source["1"] != "mine" {
		t.Fatalf("sources = %v: a local member's tag is not preferred over a remote member's that comes first", source)
	}
}

// TestR_AUTHZ_008_ARemoteMemberTheCallerMayNotFillListsOnlyTheTagsWhoseManifestItStored: a tag of a remote member the caller may not
// fill that the member has not stored is left out, and a tag another member holds comes from that member (Q-EP-97).
func TestR_AUTHZ_008_ARemoteMemberTheCallerMayNotFillListsOnlyTheTagsWhoseManifestItStored(t *testing.T) {
	hub := formats.MemberDocument{
		Member: formats.RepoRef{Name: qname.Repo{Project: "it", Key: "hub"}}, Tier: formats.TierRemote, Position: 0,
		Doc: taglistDoc("app", "1", "2", "latest"), Restricted: true, CachedVersions: map[string]bool{"2": true},
	}
	mirror := formats.MemberDocument{Member: formats.RepoRef{Name: qname.Repo{Project: "it", Key: "mirror"}}, Tier: formats.TierRemote, Position: 1, Doc: taglistDoc("app", "1")}
	out, err := virtualAdapter{}.Merge(context.Background(), nil, formats.Path{Path: "app/_taglist"}, []formats.MemberDocument{hub, mirror})
	if err != nil {
		t.Fatal(err)
	}
	var got mergedTaglist
	if err := json.Unmarshal(out.Doc, &got); err != nil {
		t.Fatal(err)
	}
	source := map[string]string{}
	for i, tag := range got.Tags {
		source[tag] = got.Members[got.From[i]]
	}
	if want := map[string]string{"1": "mirror", "2": "hub"}; !reflect.DeepEqual(source, want) {
		t.Fatalf("tags and their members = %v, want %v: latest is not stored by the member the caller may not fill", source, want)
	}
}

func TestOnlyTheTagsListIsAMergedDocument(t *testing.T) {
	va := virtualAdapter{}
	for _, p := range []string{"app/_manifests/" + digestZero, "app/_blobs/" + digestZero, "app/_tags/1", "team/app/_manifests/" + digestZero} {
		if va.Strategy(formats.Path{Path: p}) != formats.FirstMatch {
			t.Errorf("%s is merged", p)
		}
	}
	if va.Strategy(formats.Path{Path: "team/app/_taglist"}) != formats.Merge {
		t.Error("the tags list is not merged")
	}
}

func TestAWriteThroughAVirtualRepositoryWithoutADeployTargetAnswers405(t *testing.T) {
	fx := newFixture(t, formattest.HostOptions{Class: formats.Virtual, Resolver: noTarget{}})
	manifest := imageManifestBytes(sha([]byte("{}")), sha([]byte("layer")))
	for _, tc := range []struct{ method, path, query string }{
		{http.MethodPut, "app/manifests/1", ""},
		{http.MethodPost, "app/blobs/uploads/", ""},
		{http.MethodPost, "app/blobs/uploads/", "digest=" + sha([]byte("x"))},
		{http.MethodPatch, "app/blobs/uploads/0e4b8d38-39a4-4d3e-9c1e-5a0d0f6c2a11", ""},
		{http.MethodPut, "app/blobs/uploads/0e4b8d38-39a4-4d3e-9c1e-5a0d0f6c2a11", "digest=" + sha([]byte("x"))},
		{http.MethodGet, "app/blobs/uploads/0e4b8d38-39a4-4d3e-9c1e-5a0d0f6c2a11", ""},
		{http.MethodDelete, "app/blobs/uploads/0e4b8d38-39a4-4d3e-9c1e-5a0d0f6c2a11", ""},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			resp := fx.request(tc.method, tc.path, manifest, ctImage, func(r *http.Request) { r.URL.RawQuery = tc.query })
			fx.wantStatus(resp, http.StatusMethodNotAllowed, "UNSUPPORTED")
		})
	}
}

// localTarget is the resolution of a virtual repository whose deployment target is the local repository it/target (R-REPO-021).
type localTarget struct{ proceedResolver }

// deployTarget is the local repository it/target, the virtual repository's member a write goes to.
func deployTarget() repository.Repository {
	return repository.Repository{ID: "9", Name: qname.Repo{Project: "it", Key: "target"}, Class: repository.Local, Format: "oci"}
}

func (localTarget) DeployTarget(context.Context, *formats.Request) (*repository.Repository, error) {
	r := deployTarget()
	return &r, nil
}

// R-OCI-006, R-OCI-028: a tag moved by a push through a virtual repository needs overwrite on the deployment target, as a push to the
// target itself does: without it the push answers 403 DENIED and the tag stays where it was; the decisions are the target's. Unit,
// the kit's host in memory, manifests of bytes, under a millisecond.
func TestR_OCI_006_ATagMovedThroughAVirtualRepositoryNeedsOverwriteOnTheTarget(t *testing.T) {
	overwrite := false
	fx := newFixture(t, formattest.HostOptions{Class: formats.Virtual, Resolver: localTarget{}, Members: []repository.Repository{deployTarget()}, Allow: func(tg formats.Target) error {
		if slices.Contains(tg.Actions, formats.ActionOverwrite) && !overwrite {
			return errs.E(errs.Forbidden, errs.CodeForbidden, "no overwrite")
		}
		return nil
	}})
	m1, d1 := fx.image("app", "1", "one")
	tag := TagPath("app", "1")
	if got := fx.h.LiveItems(tag); got[tag] != sha256.Sum256(m1) {
		t.Fatalf("the first push through the virtual repository left the tag %v", got)
	}
	m2 := imageManifestBytes(fx.blob("app", []byte("{}")), fx.blob("app", []byte("two")))
	fx.wantStatus(fx.put("app/manifests/1", m2, ctImage), http.StatusForbidden, "DENIED")
	if got := fx.h.LiveItems(tag); got[tag] != sha256.Sum256(m1) {
		t.Fatalf("the tag moved without overwrite: it holds %x, it held %s", got[tag], d1)
	}
	asked := false
	for _, c := range fx.h.Authorizations() {
		if slices.Contains(c.Target.Actions, formats.ActionOverwrite) {
			asked = true
			if c.Repo != "it/target" {
				t.Errorf("the overwrite was decided on %s, want the deployment target it/target", c.Repo)
			}
		}
	}
	if !asked {
		t.Fatal("the move was never decided as an overwrite")
	}
	overwrite = true
	fx.wantStatus(fx.put("app/manifests/1", m2, ctImage), http.StatusCreated, "")
	if got := fx.h.LiveItems(tag); got[tag] != sha256.Sum256(m2) {
		t.Fatal("the tag did not move with overwrite")
	}
}

func TestADeleteThroughAVirtualRepositoryAnswers405(t *testing.T) {
	fx := newFixture(t, formattest.HostOptions{Class: formats.Virtual})
	for _, path := range []string{"app/manifests/1", "app/manifests/" + digestZero, "app/blobs/" + digestZero} {
		resp := fx.request(http.MethodDelete, path, nil, "")
		fx.wantStatus(resp, http.StatusMethodNotAllowed, "UNSUPPORTED")
		if resp.Header().Get("Allow") == "" {
			t.Errorf("DELETE %s: no Allow header", path)
		}
	}
}
