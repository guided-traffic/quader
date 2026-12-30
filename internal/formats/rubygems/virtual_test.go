package rubygems

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// A virtual repository in process (R-GEMS-019 to R-GEMS-021): one local member whose rows the twin holds, a plan that names it, and the
// build made at once when a request asks for it (twin.buildsFor). Milliseconds, no gem's bytes.

// virtualMember is the local member of the kit's virtual repository.
var virtualMember = repository.Repository{
	ID: "7", Name: qname.Repo{Project: "it", Key: "gems-local"}, Class: formats.Local, Format: string(ID), Lifecycle: repository.Active, Version: 1,
}

// memberPlan plans the one local member for every path, keeps no name away from it and names it the deploy target (R-REPO-019 to
// R-REPO-023).
type memberPlan struct{ proceedResolver }

func (memberPlan) Plan(context.Context, *formats.Request, formats.Path, formats.PathInfo) (*formats.VirtualPlan, error) {
	ref := formats.RepoRef{ID: 7, Name: virtualMember.Name, Class: formats.Local, Format: ID}
	return &formats.VirtualPlan{Admitted: true, Members: []formats.PlannedMember{{Member: ref, Tier: formats.TierLocal}}}, nil
}

func (memberPlan) KeepsAway(context.Context, *formats.Request, formats.RepoRef, string) (bool, error) {
	return false, nil
}

func (memberPlan) DeployTarget(context.Context, *formats.Request) (*repository.Repository, error) {
	return nil, repository.NoDeployTarget()
}

func (memberPlan) Resolved(*formats.Request, formats.ResolutionSource) {}

// withVirtual makes the Host's repository a virtual repository over virtualMember.
func withVirtual(o *formattest.HostOptions) {
	o.Class, o.Members, o.Resolver = formats.Virtual, []repository.Repository{virtualMember}, memberPlan{}
}

// seedMemberGem stores live files of a gem in the virtual repository's local member, as a push does, and its info MD5.
func seedMemberGem(h *formattest.Host, name string, versions ...string) error {
	return seedGem(h, 7, name, versions...)
}

// seedGem is seedMemberGem of the local member of the id.
func seedGem(h *formattest.Host, repoID int64, name string, versions ...string) error {
	ctx := context.Background()
	t := h.FormatData(ID).(*twin)
	fold := names.Fold(name)
	if _, err := t.LockGem(ctx, nil, repoID, fold, name); err != nil {
		return err
	}
	for _, v := range versions {
		f := rows.File{
			RepoID: repoID, Fold: fold, Name: name, Version: v, Platform: gemver.Ruby,
			Line: v + " |checksum:" + strings.Repeat("ab", 32),
		}
		if err := t.PutFile(ctx, nil, f); err != nil {
			return err
		}
	}
	return refreshInfo(ctx, t, nil, repoID, fold)
}

// exposedVirtual is check 35's virtual case (R-GEMS-026): versions and the info of Acme_Tools 1.0.0 and 2.0.0 through a virtual
// repository, 2.0.0 hidden by the endpoint's rule.
func exposedVirtual() *formattest.ExposedVirtual {
	return &formattest.ExposedVirtual{
		Edit: withVirtual,
		Seed: func(h *formattest.Host) error {
			h.FormatData(ID).(*twin).buildsFor(h)
			return seedMemberGem(h, "Acme_Tools", "1.0.0", "2.0.0")
		},
		Package: "Acme_Tools", Versions: []string{"1.0.0", "2.0.0"}, Hidden: "2.0.0", Documents: []string{pathVersions, "info/Acme_Tools"},
	}
}

// TestR_GEMS_020_AVirtualServesItsBuildWithRanges: a virtual repository's versions is its build as stored, with its ETag, Repr-Digest and
// a range of it; a caller whose names are filtered gets the names it may read, without a validator, and no specs file.
func TestR_GEMS_020_AVirtualServesItsBuildWithRanges(t *testing.T) {
	o := hostOptions()
	withVirtual(&o)
	h := formattest.NewHost(New(), o)
	h.FormatData(ID).(*twin).buildsFor(h)
	if err := seedMemberGem(h, "acme", "1.0.0"); err != nil {
		t.Fatal(err)
	}
	if err := seedMemberGem(h, "secret", "2.0.0"); err != nil {
		t.Fatal(err)
	}
	whole := served(t, h, pathVersions)
	r, err := send(h, http.MethodGet, pathVersions, nil)
	if err != nil || r.Header().Get("ETag") == "" || r.Header().Get("Repr-Digest") == "" {
		t.Fatalf("versions: %v %v", r, err)
	}
	r, err = send(h, http.MethodGet, pathVersions, nil, func(rq *http.Request) { rq.Header.Set("Range", "bytes=-6") })
	if err != nil || r.Code != http.StatusPartialContent || r.Body.String() != string(whole[len(whole)-6:]) {
		t.Fatalf("a range of versions: %v %v", r, err)
	}
	if !strings.Contains(string(served(t, h, pathNames)), "secret\n") {
		t.Errorf("names without the filter lack a name")
	}
	if r, _ := send(h, http.MethodGet, fileSpecs, nil); r.Code != http.StatusOK {
		t.Errorf("specs: %d", r.Code)
	}

	o = hostOptions()
	withVirtual(&o)
	o.Allow = func(t formats.Target) error {
		if t.Package == "secret" {
			return authz.NotFound()
		}
		return nil
	}
	f := formattest.NewHost(New(), o)
	f.FormatData(ID).(*twin).buildsFor(f)
	for _, g := range []string{"acme", "secret"} {
		if err := seedMemberGem(f, g, "1.0.0"); err != nil {
			t.Fatal(err)
		}
	}
	r, err = send(f, http.MethodGet, pathVersions, nil)
	if err != nil || r.Code != http.StatusOK || strings.Contains(r.Body.String(), "secret") || !strings.Contains(r.Body.String(), "\nacme 1.0.0 ") ||
		r.Header().Get("ETag") != "" {
		t.Errorf("a filtered caller's versions: %v %v", r, err)
	}
	if r, _ := send(f, http.MethodGet, fileSpecs, nil); r.Code != http.StatusNotFound {
		t.Errorf("a filtered caller's specs: %d", r.Code)
	}
}

// TestR_GEMS_020_AFirstRequestWithoutABuildAnswers503: a virtual repository's first request asks for the build and waits for it; without
// one in time it answers 503 with Retry-After, and a build that failed for the same state answers 503 with its reason at once.
func TestR_GEMS_020_AFirstRequestWithoutABuildAnswers503(t *testing.T) {
	wait := buildWait
	buildWait = 300 * time.Millisecond
	t.Cleanup(func() { buildWait = wait })
	o := hostOptions()
	withVirtual(&o)
	h := formattest.NewHost(New(), o)
	tw := h.FormatData(ID).(*twin)
	if err := seedMemberGem(h, "acme", "1.0.0"); err != nil {
		t.Fatal(err)
	}
	r, err := send(h, http.MethodGet, pathVersions, nil)
	if err != nil || r.Code != http.StatusServiceUnavailable || r.Header().Get("Retry-After") != "60" ||
		!strings.Contains(r.Body.String(), "is being built; try again in a minute.") || tw.requested == 0 {
		t.Fatalf("without a build: %v %v, %d asked", r, err, tw.requested)
	}

	tw.putErr = errs.E(errs.Unavailable, errs.CodeInternal, "the blob store is away")
	tw.buildsFor(h)
	start := time.Now()
	r, err = send(h, http.MethodGet, pathNames, nil)
	if err != nil || r.Code != http.StatusServiceUnavailable || r.Header().Get("Retry-After") != "60" ||
		!strings.Contains(r.Body.String(), "could not be built: the blob store is away") || time.Since(start) >= buildWait {
		t.Fatalf("a failed build: %d %v %s %v after %s", r.Code, r.Header(), r.Body, err, time.Since(start))
	}
}

// remotePlan plans one remote member for every path; the rest is memberPlan's.
type remotePlan struct {
	memberPlan
	member formats.RepoRef
}

func (p remotePlan) Plan(context.Context, *formats.Request, formats.Path, formats.PathInfo) (*formats.VirtualPlan, error) {
	return &formats.VirtualPlan{Admitted: true, Members: []formats.PlannedMember{{Member: p.member, Tier: formats.TierRemote}}}, nil
}

// remoteMember is the remote member of the virtual repository of throughRemote.
var remoteMember = formats.RepoRef{ID: 12, Name: qname.Repo{Project: "it", Key: "gems-remote"}, Class: formats.Remote, Format: ID}

// throughRemote are the options of a Host whose repository is the virtual it/gems-all over remoteMember, whose upstream is up.
func throughRemote(up *formattest.MemRemote) formattest.HostOptions {
	o := hostOptions()
	o.Class, o.RepoKey, o.RemoteURL, o.Remote, o.Resolver = formats.Virtual, "gems-all", kitUpstream, up, remotePlan{member: remoteMember}
	o.Members = []repository.Repository{{
		ID: "12", Name: remoteMember.Name, Class: remoteMember.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1,
	}}
	return o
}

// TestR_REPO_065_WhatAProbeOfRubyGemsIsThroughAVirtualRepository: a HEAD of a .gem through a virtual repository is the probe of the
// remote member whose info answered the name, told on that member, with the file (Q-REPO-367, R-GEMS-019); a GET tells nothing. In-memory
// host, gems of a few hundred bytes.
func TestR_REPO_065_WhatAProbeOfRubyGemsIsThroughAVirtualRepository(t *testing.T) {
	up := kitRemote(kitKept, kitRefused)
	h := formattest.NewHost(New(), throughRemote(up))
	member := remoteMember
	ctx := context.Background()
	gem := gemtest.Path(kitSpec(kitKept))
	for _, method := range []string{http.MethodHead, http.MethodGet} {
		r, err := h.Serve(ctx, method, gem, nil, false)
		if err != nil || r.Code != http.StatusOK || r.Header().Get(resolvedFromHeader) != member.Name.String() {
			t.Fatalf("%s: %v %v from %q", method, r, err, r.Header().Get(resolvedFromHeader))
		}
	}
	got := up.ProbesSeen()
	if len(got) != 1 || got[0].Name != kitGem || got[0].Version != kitKept || !reflect.DeepEqual(got[0].Files, []formats.Path{{Path: gem}}) {
		t.Fatalf("probes %+v, want one of %s %s with its file", got, kitGem, kitKept)
	}
	if on := up.ProbedOnSeen(); len(on) != 1 || on[0].Name != member.Name {
		t.Errorf("the probe was told on %+v, want the remote member", on)
	}
}

// TestR_EP_018_AGemsInfoNamesNoMemberOnAnEndpointWithRules: info/<name> through a virtual repository whose only member's upstream does
// not answer names the addressed repository on an endpoint with rules and the member on any other, as RubyGems reads it (WriteError).
// Unit, two requests; milliseconds.
func TestR_EP_018_AGemsInfoNamesNoMemberOnAnEndpointWithRules(t *testing.T) {
	const member, info = "it/gems-remote", "info/" + kitGem
	for _, onRules := range []bool{true, false} {
		up := kitRemote(kitKept)
		up.Refused = map[string]error{info: errs.E(errs.UpstreamTimeout, errs.CodeUpstreamTimeout, "The upstream of "+member+" did not answer in time.")}
		h := formattest.NewHost(New(), throughRemote(up))
		if onRules {
			h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true}, authz.ExposureRuleInput{Packages: authz.PatternLists{Include: []string{kitGem}}, Enabled: true})
		}
		r, err := h.Serve(context.Background(), http.MethodGet, info, nil, false)
		if err != nil || r.Code != http.StatusGatewayTimeout {
			t.Fatalf("rules %v: %v %v", onRules, r, err)
		}
		if body := r.Body.String(); strings.Contains(body, member) == onRules || strings.Contains(body, "it/gems-all") != onRules {
			t.Errorf("rules %v: %s", onRules, body)
		}
	}
}
