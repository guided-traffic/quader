package hex

import (
	"cmp"
	"context"
	"crypto/sha256"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// A virtual repository in process (R-HEX-019, R-HEX-020): members whose rows the twin holds, upstreams that fill them, and a plan like the
// core's. The engine itself, the members' own permissions and a publish through the virtual are the integration area hexvirtual's.

var (
	vLocal  = formats.RepoRef{ID: 21, Name: qname.Repo{Project: "it", Key: "hex-local"}, Class: formats.Local, Format: ID}
	vRemote = formats.RepoRef{ID: 22, Name: qname.Repo{Project: "it", Key: "hex-remote"}, Class: formats.Remote, Format: ID}
	vMirror = formats.RepoRef{ID: 23, Name: qname.Repo{Project: "it", Key: "hex-mirror"}, Class: formats.Remote, Format: ID}
)

const vPackage = "acme_core"

// memberRow is a member as the virtual repository names it, a remote with the delivery rules given.
func memberRow(t *testing.T, m formats.RepoRef, list ...rules.Rule) repository.Repository {
	t.Helper()
	r := repository.Repository{
		ID: strconv.FormatInt(m.ID, 10), Name: m.Name, Class: m.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1,
	}
	if len(list) == 0 {
		return r
	}
	r, err := repository.WithRules(r, rc.AllExceptBlocked, list, rules.Canon{})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// memberTarball is the tarball a member holds of a release: other bytes than another member's of the same version.
func memberTarball(m formats.RepoRef, version string) []byte {
	return hextest.Build(hextest.Spec{Name: vPackage, Version: version, Note: m.Name.Key})
}

// vplan plans every member of the repository but those a claim keeps the name from (away), as the core's engine does over R-REPO-019.
type vplan struct {
	proceedResolver
	away   string
	noFill bool
	from   *[]formats.ResolutionSource
}

func (v vplan) Plan(_ context.Context, rq *formats.Request, _ formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	plan := &formats.VirtualPlan{Admitted: true}
	for i, m := range rq.Repo.Members() {
		if info.Package != "" && m.Name.Key == v.away {
			continue
		}
		tier := formats.TierRemote
		if m.Class == formats.Local {
			tier = formats.TierLocal
		}
		plan.Members = append(plan.Members, formats.PlannedMember{
			Member: formats.RepoRef{ID: m.NumericID(), Name: m.Name, Class: m.Class, Format: ID}, Tier: tier, Position: i,
			MayFill: tier == formats.TierRemote && !v.noFill,
		})
	}
	return plan, nil
}

func (v vplan) KeepsAway(_ context.Context, _ *formats.Request, m formats.RepoRef, _ string) (bool, error) {
	return m.Name.Key == v.away, nil
}

func (vplan) DeployTarget(context.Context, *formats.Request) (*repository.Repository, error) {
	return nil, repository.NoDeployTarget()
}

func (v vplan) Resolved(_ *formats.Request, s formats.ResolutionSource) {
	if v.from != nil {
		*v.from = append(*v.from, s)
	}
}

// memberUpstreams are the upstreams of the remote members: each writes the versions it lists into the member's rows when its Package is
// read, as the engine's fill does, and serves their tarballs. fail is a member's failure; asked counts the Packages read.
type memberUpstreams struct {
	*formattest.MemRemote
	tw    *twin
	lists map[int64][]string
	fail  map[int64]error
	asked int
}

func (u *memberUpstreams) Metadata(ctx context.Context, rq *formats.Request, _ formats.Path, _ string) (*formats.RemoteDocument, error) {
	m := rq.RepoRef()
	u.asked++
	if err := u.fail[m.ID]; err != nil {
		return nil, err
	}
	if u.lists[m.ID] == nil {
		return &formats.RemoteDocument{Status: formats.CacheStatus{Negative: true}}, nil
	}
	pkg := &registry.Package{Name: vPackage, Repository: repoName}
	for _, v := range u.lists[m.ID] {
		pkg.Releases = append(pkg.Releases, hextest.ReleaseOf(memberTarball(m, v), time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)))
	}
	up, err := upstreamRows(pkg)
	if err != nil {
		return nil, err
	}
	up.RepoID = m.ID
	_, err = u.tw.PutUpstream(ctx, nil, *up)
	return &formats.RemoteDocument{}, err
}

func (u *memberUpstreams) Artifact(_ context.Context, rq *formats.Request, p formats.Path, _ formats.Digests, w http.ResponseWriter) error {
	_, err := w.Write(memberTarball(rq.RepoRef(), parsePath(p.Path).version))
	return err
}

func (u *memberUpstreams) Cached(ctx context.Context, rq *formats.Request, p formats.Path) (formats.Item, bool, error) {
	l := parsePath(p.Path)
	r, _, err := u.tw.Release(ctx, nil, rq.RepoRef().ID, l.name, l.version)
	return formats.Item{}, r.Stored, err
}

// hold writes the rows of releases a member stores.
func hold(t *testing.T, tw *twin, m formats.RepoRef, versions ...string) {
	t.Helper()
	for i, s := range versions {
		v, err := hexver.Parse(s)
		if err != nil {
			t.Fatal(err)
		}
		if err := tw.PutRelease(context.Background(), nil, rows.Release{
			RepoID: m.ID, Name: vPackage, Version: s, Precedence: hexver.Precedence(v), ItemID: m.ID<<20 + int64(i) + 1,
			OuterChecksum: sha256.Sum256(memberTarball(m, s)), Meta: rows.Meta{Description: "from " + m.Name.Key},
		}); err != nil {
			t.Fatal(err)
		}
	}
}

// vhost is a virtual repository over a local member and two remotes, answered by plan; the local holds 1.0.0, the remote lists 1.0.0,
// 1.1.0 and 2.0.0 and the mirror 1.1.0 and 3.0.0.
func vhost(t *testing.T, plan vplan, members ...repository.Repository) (*formattest.Host, *memberUpstreams) {
	t.Helper()
	tw := newTwin()
	up := &memberUpstreams{
		MemRemote: &formattest.MemRemote{}, tw: tw, fail: map[int64]error{},
		lists: map[int64][]string{vRemote.ID: {"1.0.0", "1.1.0", "2.0.0"}, vMirror.ID: {"1.1.0", "3.0.0"}},
	}
	if members == nil {
		members = []repository.Repository{memberRow(t, vRemote), memberRow(t, vMirror), memberRow(t, vLocal)}
	}
	o := hostOptions()
	o.Data, o.Class, o.RepoKey, o.RepoID, o.Members, o.Resolver, o.Remote = tw, formats.Virtual, "hex-all", 10, members, plan, up
	h := formattest.NewHost(New(), o)
	hold(t, tw, vLocal, "1.0.0")
	return h, up
}

// origins reads packages/<name> of a virtual repository, checks its signature with the repository's key, and returns each release as
// "<version> <the member whose tarball its outer checksum is of>".
func origins(t *testing.T, r *formattest.Response) []string {
	t.Helper()
	payload, err := registry.OpenRSA(r.Body.Bytes(), &testKey().PublicKey, registry.DefaultLimits())
	if r.Code != http.StatusOK || err != nil {
		t.Fatalf("%d, %v: %s", r.Code, err, r.Body.String())
	}
	pkg, err := registry.DecodePackage(payload, registry.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, rel := range pkg.Releases {
		from := "nobody"
		for _, m := range []formats.RepoRef{vLocal, vRemote, vMirror} {
			if rel.OuterChecksum != nil && [32]byte(rel.OuterChecksum) == sha256.Sum256(memberTarball(m, rel.Version)) {
				from = m.Name.Key
			}
		}
		out = append(out, rel.Version+" "+from)
	}
	return out
}

func mustGet(t *testing.T, h *formattest.Host, p string) *formattest.Response {
	t.Helper()
	r, err := get(h, p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestR_HEX_019_EachReleaseComesFromTheFirstMemberThatHasIt: packages/<name> of a virtual repository is the union by version of its
// members, each release from the first by R-REPO-019's tiers (a local, what a remote stores, what a remote lists) and then by position;
// a claim, a member's delivery rules, the malware gate and a caller who may not fill a remote each take away what they take away from
// packages/<name> of that member, and the tarball of a release is its member's. Under 0.1 s, tarballs of a few hundred bytes.
func TestR_HEX_019_EachReleaseComesFromTheFirstMemberThatHasIt(t *testing.T) {
	infect := func(tw *twin, m formats.RepoRef, version string) {
		tw.releases[tw.find(m.ID, vPackage, version)].infected = true
	}
	for name, c := range map[string]struct {
		plan  vplan
		rules []rules.Rule
		seed  func(t *testing.T, u *memberUpstreams)
		want  []string
	}{
		"the local before the remotes, the remotes by position": {
			want: []string{"1.0.0 hex-local", "1.1.0 hex-remote", "2.0.0 hex-remote", "3.0.0 hex-mirror"},
		},
		"what a remote stores before what another lists": {
			seed: func(t *testing.T, u *memberUpstreams) { hold(t, u.tw, vMirror, "1.1.0") },
			want: []string{"1.0.0 hex-local", "1.1.0 hex-mirror", "2.0.0 hex-remote", "3.0.0 hex-mirror"},
		},
		"a name the claims keep from a remote": {
			plan: vplan{away: vRemote.Name.Key},
			want: []string{"1.0.0 hex-local", "1.1.0 hex-mirror", "3.0.0 hex-mirror"},
		},
		"a version one remote's rules hold back": {
			rules: []rules.Rule{{Kind: rc.KindVersion, Name: vPackage, Version: "1.1.0", Effect: rc.Block}},
			want:  []string{"1.0.0 hex-local", "1.1.0 hex-mirror", "2.0.0 hex-remote", "3.0.0 hex-mirror"},
		},
		"a release found infected comes from no other member": {
			seed: func(_ *testing.T, u *memberUpstreams) { infect(u.tw, vLocal, "1.0.0") },
			want: []string{"1.1.0 hex-remote", "2.0.0 hex-remote", "3.0.0 hex-mirror"},
		},
		"a caller who may not fill the remotes": {
			plan: vplan{noFill: true},
			seed: func(t *testing.T, u *memberUpstreams) { hold(t, u.tw, vRemote, "2.0.0") },
			want: []string{"1.0.0 hex-local", "2.0.0 hex-remote"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, up := vhost(t, c.plan, memberRow(t, vRemote, c.rules...), memberRow(t, vMirror), memberRow(t, vLocal))
			if c.seed != nil {
				c.seed(t, up)
			}
			got := origins(t, mustGet(t, h, PackagePath(vPackage)))
			if !slices.Equal(got, c.want) {
				t.Fatalf("the package lists %q, want %q", got, c.want)
			}
			for _, w := range c.want {
				version, from, _ := strings.Cut(w, " ")
				if from == vLocal.Name.Key {
					continue // the local's bytes are the integration tier's
				}
				r := mustGet(t, h, TarballPath(vPackage, version))
				m := vRemote
				if from == vMirror.Name.Key {
					m = vMirror
				}
				if r.Code != http.StatusOK || !slices.Equal(r.Body.Bytes(), memberTarball(m, version)) || r.Header().Get(resolvedFromHeader) != m.Name.String() {
					t.Errorf("%s: %d from %q, want the tarball of %s", version, r.Code, r.Header().Get(resolvedFromHeader), from)
				}
			}
		})
	}
}

// TestR_HEX_019_AMemberThatFailsIsLeftOut: a remote that cannot be reached is left out with what it stores still listed and Cache-Status
// saying so; a release only it could have is its failure and not a 404, and an endpoint with exposure rules names no member (R-EP-018).
func TestR_HEX_019_AMemberThatFailsIsLeftOut(t *testing.T) {
	var from []formats.ResolutionSource
	h, up := vhost(t, vplan{from: &from})
	up.fail[vRemote.ID] = errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The upstream of it/hex-remote did not answer.")
	hold(t, up.tw, vRemote, "2.0.0")
	r := mustGet(t, h, PackagePath(vPackage))
	if got, want := origins(t, r), []string{"1.0.0 hex-local", "1.1.0 hex-mirror", "2.0.0 hex-remote", "3.0.0 hex-mirror"}; !slices.Equal(got, want) {
		t.Errorf("the package lists %q, want %q", got, want)
	}
	if cs := r.Header().Get("Cache-Status"); cs != statusPartial {
		t.Errorf("Cache-Status %q", cs)
	}
	asked := up.asked
	if r := mustGet(t, h, TarballPath(vPackage, "2.0.0")); r.Code != http.StatusOK || up.asked != asked {
		t.Errorf("a stored tarball: %d, %d upstream reads", r.Code, up.asked-asked)
	}
	if r := mustGet(t, h, TarballPath(vPackage, "4.0.0")); r.Code != http.StatusBadGateway {
		t.Errorf("a release only the failed remote could have: %d", r.Code)
	}
	if want := []formats.ResolutionSource{formats.ResolvedCache, formats.ResolvedNone}; !slices.Equal(from, want) {
		t.Errorf("resolved from %v, want %v", from, want)
	}
	h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true}, authz.ExposureRuleInput{
		Enabled: true, Packages: authz.PatternLists{Include: []string{vPackage}},
	})
	for _, p := range []string{TarballPath(vPackage, "4.0.0"), TarballPath(vPackage, "2.0.0")} {
		if r := mustGet(t, h, p); strings.Contains(r.Body.String(), "hex-remote") || r.Header().Get(resolvedFromHeader) != "" {
			t.Errorf("%s on an endpoint names the member: %d %q", p, r.Code, r.Header().Get(resolvedFromHeader))
		}
	}
}

// TestR_HEX_019_TheListsAndTheInformationAreOfWhatTheMembersHold: names, versions and the package's information of a virtual repository
// name what the members store and ask no upstream (Q-HEX-24); each release is described by the member it comes from, and a package no
// member holds is 404, which Mix reads as a new package.
func TestR_HEX_019_TheListsAndTheInformationAreOfWhatTheMembersHold(t *testing.T) {
	h, up := vhost(t, vplan{})
	hold(t, up.tw, vMirror, "1.0.0", "3.0.0")
	for p, want := range map[string][]string{
		pathNames: {vPackage}, pathVersions: {"1.0.0", "3.0.0"}, "api/packages/" + vPackage: {"1.0.0", "3.0.0", "from hex-mirror"},
	} {
		d := document(t, h, p)
		for _, w := range want {
			if !strings.Contains(d, w) {
				t.Errorf("%s does not name %q: %q", p, w, d)
			}
		}
		if strings.Contains(d, "2.0.0") {
			t.Errorf("%s names a release no member stores: %q", p, d)
		}
	}
	if r := mustGet(t, h, "api/packages/acme_new"); r.Code != http.StatusNotFound || up.asked != 0 {
		t.Errorf("a package no member holds: %d, %d upstream reads", r.Code, up.asked)
	}
}

// TestR_REPO_005_TheListsOfAVirtualRepositoryFollowItsPatterns: names and versions of a virtual repository name no package its own exclude
// pattern refuses or its include list leaves out. In-memory host, two rows.
func TestR_REPO_005_TheListsOfAVirtualRepositoryFollowItsPatterns(t *testing.T) {
	h, up := vhost(t, vplan{})
	hold(t, up.tw, vMirror, "1.0.0")
	if err := up.tw.PutRelease(t.Context(), nil, rows.Release{RepoID: vLocal.ID, Name: "corp_core", Version: "1.0.0", ItemID: 1 << 40}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		include, exclude []string
		corp, other      bool
	}{{nil, nil, true, true}, {nil, []string{"corp_*"}, false, true}, {[]string{"corp_*"}, nil, true, false}} {
		h.SetPatterns(t, c.include, c.exclude)
		for _, p := range []string{pathNames, pathVersions} {
			d := document(t, h, p)
			if corp, other := strings.Contains(d, "corp_core"), strings.Contains(d, vPackage); corp != c.corp || other != c.other {
				t.Errorf("include %q, exclude %q: %s names corp_core %v and %s %v, want %v and %v", c.include, c.exclude, p, corp, vPackage, other, c.corp, c.other)
			}
		}
	}
}

// TestR_REPO_065_WhatAProbeOfHexIsThroughAVirtualRepository: a HEAD of a remote's tarball through a virtual repository tells the host of
// one probe of the release, of the member that serves it; a GET, and a HEAD of a release the local holds, tell none (R-HEX-019).
func TestR_REPO_065_WhatAProbeOfHexIsThroughAVirtualRepository(t *testing.T) {
	h, up := vhost(t, vplan{})
	path := TarballPath(vPackage, "2.0.0")
	for _, c := range [][2]string{{http.MethodGet, path}, {http.MethodHead, TarballPath(vPackage, "1.0.0")}, {http.MethodHead, path}} {
		if _, err := h.Serve(context.Background(), c[0], c[1], nil, false); err != nil {
			t.Fatal(err)
		}
	}
	want := formats.Probe{Name: vPackage, Version: "2.0.0", Files: []formats.Path{{Path: path}}}
	if got := up.ProbesSeen(); len(got) != 1 || !reflect.DeepEqual(got[0], want) {
		t.Fatalf("told %+v, want %+v", got, want)
	}
	if on := up.ProbedOnSeen(); len(on) != 1 || on[0].Name != vRemote.Name {
		t.Errorf("told of %+v, want the member %s", on, vRemote.Name)
	}
}

// TestR_HEX_020_WithoutADeployTargetEveryWriteNamesTheSetting: a publish, a revert, a retirement and a documentation through a virtual
// repository without a deploy target are 405 with a sentence that names the setting.
func TestR_HEX_020_WithoutADeployTargetEveryWriteNamesTheSetting(t *testing.T) {
	h, _ := vhost(t, vplan{})
	release := "api/packages/" + vPackage + "/releases/1.0.0"
	for _, c := range [][2]string{
		{http.MethodPost, "api/packages/" + vPackage + "/releases"},
		{http.MethodDelete, release},
		{http.MethodPost, release + "/retire"},
		{http.MethodDelete, release + "/retire"},
		{http.MethodPost, release + "/docs"},
		{http.MethodDelete, release + "/docs"},
	} {
		body := memberTarball(vLocal, "1.0.0")
		r, err := h.Serve(context.Background(), c[0], c[1], strings.NewReader(string(body)), false, asAPI(h))
		if err != nil {
			t.Fatal(err)
		}
		if r.Code != http.StatusMethodNotAllowed || !strings.Contains(r.Body.String(), "Deployment target (virtual.deployTarget)") {
			t.Errorf("%s %s: %d %q", c[0], c[1], r.Code, r.Body.String())
		}
	}
}

// exposedVirtual is check 35's virtual case (R-HEX-019, R-HEX-025): the documents of a virtual repository over a local member that holds
// the View fixture's versions, one of them hidden by the endpoint's rule.
func exposedVirtual() *formattest.ExposedVirtual {
	versions := []string{"1.0.2", "2.0.0"}
	member := repository.Repository{
		ID: "21", Name: vLocal.Name, Class: formats.Local, Format: string(ID), Lifecycle: repository.Active, Version: 1,
	}
	return &formattest.ExposedVirtual{
		Edit: func(o *formattest.HostOptions) { o.Resolver, o.Members = vplan{}, []repository.Repository{member} },
		Seed: func(h *formattest.Host) error {
			for i, s := range versions {
				v, err := hexver.Parse(s)
				err = cmp.Or(err, h.FormatData(ID).(*twin).PutRelease(context.Background(), nil, rows.Release{
					RepoID: vLocal.ID, Name: vPackage, Version: s, Precedence: hexver.Precedence(v), ItemID: 1<<41 + int64(i),
				}))
				if err != nil {
					return err
				}
			}
			return nil
		},
		Package: vPackage, Versions: versions, Hidden: "2.0.0",
		Documents: []string{PackagePath(vPackage), pathVersions, "api/packages/" + vPackage},
	}
}

// TestR_HEX_019_APackageBesideAProtectedPrefixIsListed: with a claim of acme_* the lists of a virtual repository name the package acme a
// remote member stores and none below the prefix. Unit, two rows.
func TestR_HEX_019_APackageBesideAProtectedPrefixIsListed(t *testing.T) {
	tw := newTwin()
	o := hostOptions()
	o.Data, o.Class, o.RepoKey, o.RepoID, o.Members = tw, formats.Virtual, "hex-all", 10, []repository.Repository{memberRow(t, vRemote)}
	o.Resolver = formattest.Claimed{Prefix: "acme_", Planned: []formats.PlannedMember{{Member: vRemote, Tier: formats.TierRemote, MayFill: true}}}
	h := formattest.NewHost(New(), o)
	v, err := hexver.Parse("1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"acme", "acme_core"} {
		if err := tw.PutRelease(t.Context(), nil, rows.Release{RepoID: vRemote.ID, Name: name, Version: "1.0.0", Precedence: hexver.Precedence(v), ItemID: int64(i) + 1}); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{pathNames, pathVersions} {
		if d := document(t, h, p); !strings.Contains(d, "acme") || strings.Contains(d, "acme_core") {
			t.Errorf("%s: %q, want acme alone", p, d)
		}
	}
}
