package rubygems

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// What info/<name> answers for a gem that the stored versions still names and nobody serves any more (R-GEMS-020), in process: the build
// made by calls of the job over the twin, gems of one line. Milliseconds.

// indexBuilt runs the job rubygems-index for the Host's repository as it is now.
func indexBuilt(t *testing.T, h *formattest.Host) *twin {
	t.Helper()
	tw := h.FormatData(ID).(*twin)
	indexBuiltAs(t, h, hostSource{h})
	return tw
}

// indexBuiltAs is indexBuilt with the repository as src has it.
func indexBuiltAs(t *testing.T, h *formattest.Host, src BuildSource) {
	t.Helper()
	tw := h.FormatData(ID).(*twin)
	if err := RunIndex(context.Background(), tw, src, h.Ref().ID, false, tw.clock()); err != nil {
		t.Fatal(err)
	}
}

// yanked takes the one version of a gem out of the virtual repository's local member, as a yank does.
func yanked(t *testing.T, tw *twin, name string) {
	t.Helper()
	ctx, fold := context.Background(), names.Fold(name)
	c := rows.YankChange{RepoID: 7, Fold: fold, Version: "1.0.0", Files: []string{gemver.Ruby}, Yanked: true}
	if _, err := tw.SetYank(ctx, nil, c); err != nil {
		t.Fatal(err)
	}
	if err := refreshInfo(ctx, tw, nil, 7, fold); err != nil {
		t.Fatal(err)
	}
}

// goneHost is a virtual repository whose local member had acme and rack, both built, and lost acme: the build of the yank was made.
func goneHost(t *testing.T, edit func(*formattest.HostOptions)) (*formattest.Host, *twin) {
	t.Helper()
	o := hostOptions()
	withVirtual(&o)
	if edit != nil {
		edit(&o)
	}
	h := formattest.NewHost(New(), o)
	for _, g := range []string{"acme", "rack"} {
		if err := seedMemberGem(h, g, "1.0.0"); err != nil {
			t.Fatal(err)
		}
	}
	tw := indexBuilt(t, h)
	yanked(t, tw, "acme")
	indexBuilt(t, h)
	return h, tw
}

// wantEmptyInfo wants versions to end the gem with a line of the empty document's MD5, and its info to be that document.
func wantEmptyInfo(t *testing.T, h *formattest.Host, name string) {
	t.Helper()
	vs := string(served(t, h, pathVersions))
	if !strings.Contains(vs, "\n"+name+" -") || !strings.HasSuffix(vs, " "+index.MD5([]byte("---\n"))+"\n") {
		t.Errorf("versions does not remove %s with the MD5 of the empty document:\n%s", name, vs)
	}
	r := answered(t, h, "info/"+name, http.StatusOK)
	if got := r.Body.String(); got != "---\n" || r.Header().Get("ETag") != `"`+index.MD5([]byte("---\n"))+`"` {
		t.Errorf("info/%s: %q with the ETag %s", name, got, r.Header().Get("ETag"))
	}
}

// TestR_GEMS_020_AGemThatVersionsStillNamesHasTheEmptyInfo: after the yank of a gem's last version, versions names it in the line of its
// removal and info/<name> is the empty document, whose MD5 the line carries; a name versions never held is not found, and neither is a file
// of the gem. Published again, the gem has its own info before the next build. The month's first build drops the name, and its info with it.
func TestR_GEMS_020_AGemThatVersionsStillNamesHasTheEmptyInfo(t *testing.T) {
	h, _ := goneHost(t, nil)
	wantEmptyInfo(t, h, "acme")
	answered(t, h, "info/acme", http.StatusNotModified, with("If-None-Match", `"`+index.MD5([]byte("---\n"))+`"`))
	answered(t, h, "info/zeitwerk", http.StatusNotFound)
	answered(t, h, "gems/acme-1.0.0.gem", http.StatusNotFound)

	if err := seedMemberGem(h, "acme", "2.0.0"); err != nil {
		t.Fatal(err)
	}
	if got := string(served(t, h, "info/acme")); !strings.HasPrefix(got, "---\n2.0.0 ") {
		t.Errorf("the gem published again, before its build: %q", got)
	}

	h, tw := goneHost(t, nil)
	now := tw.clock()
	tw.clock = func() time.Time { return now.AddDate(0, 1, 0) }
	if err := seedMemberGem(h, "zeitwerk", "1.0.0"); err != nil {
		t.Fatal(err)
	}
	indexBuilt(t, h)
	if vs := string(served(t, h, pathVersions)); strings.Contains(vs, "acme") {
		t.Errorf("the month's first versions names the gem:\n%s", vs)
	}
	answered(t, h, "info/acme", http.StatusNotFound)
	if _, ok, _ := tw.BuildMember(context.Background(), h.Ref().ID, "acme"); ok {
		t.Error("the month's first build keeps the name's row")
	}
}

// TestR_GEMS_020_ACallerWithoutTheStoredVersionsGetsNoEmptyInfo: a caller whose names are filtered, and an endpoint that exposes a part, are
// sent a versions without the gem, so its info is not found there.
func TestR_GEMS_020_ACallerWithoutTheStoredVersionsGetsNoEmptyInfo(t *testing.T) {
	who := formattest.Reader{}
	h, _ := goneHost(t, func(o *formattest.HostOptions) { o.Reader = func() formattest.Reader { return who } })
	wantEmptyInfo(t, h, "acme")
	who = formattest.Reader{Reads: among("acme"), Set: "acme"}
	answered(t, h, "info/acme", http.StatusNotFound)
	who = formattest.Reader{}
	h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true}, authz.ExposureRuleInput{Packages: authz.PatternLists{Include: []string{"acme"}}, Enabled: true})
	answered(t, h, "info/acme", http.StatusNotFound)
}

// keptAway is a Host's repository for a build, with a name a claim keeps from every member.
type keptAway struct {
	hostSource
	name string
}

func (s keptAway) BuildRepository(ctx context.Context, id int64) (BuildRepo, bool, error) {
	b, ok, err := s.hostSource.BuildRepository(ctx, id)
	b.KeepsPackage = func(_ context.Context, _ formats.RepoRef, name string) (bool, error) { return name == s.name, nil }
	return b, ok, err
}

// claimPlan is memberPlan under a claim that keeps the name from every member.
type claimPlan struct {
	memberPlan
	name string
}

func (p claimPlan) Plan(ctx context.Context, rq *formats.Request, path formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	plan, err := p.memberPlan.Plan(ctx, rq, path, info)
	if err == nil && path.Path == names.InfoPath(p.name) {
		plan.Members = nil
	}
	return plan, err
}

// TestR_GEMS_020_AGemAClaimTookAwayHasTheEmptyInfo: a claim that keeps a gem from the member it was served from removes it in versions, and
// its info is the empty document, as after a yank.
func TestR_GEMS_020_AGemAClaimTookAwayHasTheEmptyInfo(t *testing.T) {
	o := hostOptions()
	withVirtual(&o)
	o.Resolver = claimPlan{name: "acme"}
	h := formattest.NewHost(New(), o)
	for _, g := range []string{"acme", "rack"} {
		if err := seedMemberGem(h, g, "1.0.0"); err != nil {
			t.Fatal(err)
		}
	}
	tw := indexBuilt(t, h)
	answered(t, h, "info/acme", http.StatusNotFound)
	tw.claims = "claim-1"
	indexBuiltAs(t, h, keptAway{hostSource: hostSource{h}, name: "acme"})
	wantEmptyInfo(t, h, "acme")
}

// beforeRule is a Host's repository for a build as it was before its delivery rules named another gem.
type beforeRule struct{ hostSource }

func (s beforeRule) BuildRepository(context.Context, int64) (BuildRepo, bool, error) {
	r, err := repository.WithRules(*s.h.Repo(), rc.AllExceptBlocked, []rules.Rule{{Kind: rc.KindPackage, Name: "other", Effect: rc.Block}}, rules.Canon{})
	r.Serving--
	return BuildRepoOf(&formats.Request{Repo: &r}), err == nil, err
}

// TestR_GEMS_020_AGemARuleTookAwayHasTheEmptyInfo: a remote with delivery rules keeps the names of its build too: a gem a new rule blocks is
// removed in versions, and its info is the empty document in place of the rule's refusal.
func TestR_GEMS_020_AGemARuleTookAwayHasTheEmptyInfo(t *testing.T) {
	up := kitRemote(kitKept)
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
	o.Delivery = &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: kitGem, Effect: rc.Block}}}
	h := formattest.NewHost(New(), o)
	tw := h.FormatData(ID).(*twin)
	tw.storeDocument(h.Ref().ID, pathVersions, up.Docs[pathVersions])
	indexBuiltAs(t, h, beforeRule{hostSource{h}})
	if r, err := send(h, http.MethodGet, "info/"+kitGem, nil); err != nil || r.Code == http.StatusOK {
		t.Fatalf("the blocked gem before the build: %v %v", r, err)
	}
	indexBuilt(t, h)
	wantEmptyInfo(t, h, kitGem)
}

// TestR_GEMS_020_AFailedUpstreamIsNotTheEmptyInfo: a gem whose versions the upstream removed has the empty info when the upstream has no
// info of it, and the upstream's failure when it does not answer.
func TestR_GEMS_020_AFailedUpstreamIsNotTheEmptyInfo(t *testing.T) {
	up := kitRemote(kitKept)
	h := formattest.NewHost(New(), throughRemote(up))
	tw := h.FormatData(ID).(*twin)
	info := names.InfoPath(kitGem)
	tw.storeDocument(remoteMember.ID, pathVersions, up.Docs[pathVersions])
	indexBuilt(t, h)
	up.Docs[pathVersions] = append(up.Docs[pathVersions], []byte(kitGem+" -"+kitKept+" "+upMD5+"\n")...)
	tw.storeDocument(remoteMember.ID, pathVersions, up.Docs[pathVersions])
	indexBuilt(t, h)
	up.Refused = map[string]error{info: errs.E(errs.UpstreamTimeout, errs.CodeUpstreamTimeout, "The upstream did not answer in time.")}
	answered(t, h, info, http.StatusGatewayTimeout)
	up.Refused = nil
	delete(up.Docs, info)
	wantEmptyInfo(t, h, kitGem)
}
