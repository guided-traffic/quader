package apk

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/dirindex"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// What a caller whose grants name packages gets of a virtual repository's package files (R-APK-019, R-REPO-019 steps 4 and 7): the plan is
// the test's, as the virtual engine decides it per member; internal/virtual and the area apkvirtual hold the engine to it.

// grantedMember is a member and the packages the caller's grants name in it, to read and to fill.
type grantedMember struct {
	ref          formats.RepoRef
	reads, fills []string
}

// grantPlan plans the members as the engine does for a caller whose grants name packages: a package in the members whose grant names it, a
// path of no package in none, a path decided anywhere in the member (PathInfo.NameFiltered) in every member with a grant. waiting is the
// sentence of a placeholder the caller would read the package in (VirtualPlan.NotFound).
type grantPlan struct {
	proceedResolver
	members []grantedMember
	waiting string
}

func (r grantPlan) Plan(_ context.Context, _ *formats.Request, _ formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	holds := func(names []string) bool {
		if info.Package == "" {
			return info.NameFiltered && len(names) > 0
		}
		return slices.Contains(names, info.Package)
	}
	out := &formats.VirtualPlan{Admitted: true}
	for _, m := range r.members {
		if !holds(m.reads) {
			continue
		}
		pm := formats.PlannedMember{Member: m.ref, Tier: formats.TierLocal, Position: len(out.Members)}
		if m.ref.Class == formats.Remote {
			pm.Tier, pm.MayFill = formats.TierRemote, holds(m.fills)
		}
		out.Members = append(out.Members, pm)
	}
	if info.Package != "" {
		out.NotFound = r.waiting
	}
	return out, nil
}

func (grantPlan) KeepsAway(context.Context, *formats.Request, formats.RepoRef, string) (bool, error) {
	return false, nil
}

// engineRemote answers as the remote engine does for a remote member that stored no package file: a stored index whatever the caller may
// do, one that is not stored only to a request that may go to the upstream (none of the cache view), and a package file to a caller who may
// fill it. It counts the indexes and files it fetched.
type engineRemote struct {
	*formattest.MemRemote
	indexStored, fills bool
	fetched            []string
}

func (r *engineRemote) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	if !r.indexStored {
		if rq.CacheView {
			return nil, errs.NotFoundBecause("not stored")
		}
		r.fetched = append(r.fetched, p.Path)
	}
	return r.MemRemote.Metadata(ctx, rq, p, variant)
}

func (r *engineRemote) Cached(context.Context, *formats.Request, formats.Path) (formats.Item, bool, error) {
	return formats.Item{}, false, nil
}

func (r *engineRemote) Artifact(ctx context.Context, rq *formats.Request, p formats.Path, d formats.Digests, w http.ResponseWriter) error {
	if !r.fills {
		return errs.E(errs.Forbidden, errs.CodePopulateNotPermitted, "The caller may not fill the cache.")
	}
	r.fetched = append(r.fetched, p.Path)
	return r.MemRemote.Artifact(ctx, rq, p, d, w)
}

// grantRef names a member of the tests' virtual repository.
func grantRef(id int64, key string, class formats.Class) formats.RepoRef {
	return formats.RepoRef{ID: id, Name: qname.Repo{Project: "it", Key: key}, Class: class, Format: ID}
}

// grantHost is a virtual repository over the plan's members; a remote one trusts the upstream's key and is reached through up.
func grantHost(t *testing.T, plan grantPlan, up formats.RemoteFetcher) *formattest.Host {
	t.Helper()
	config, err := json.Marshal(map[string]any{"apk": keyMember(upstreamKey())})
	if err != nil {
		t.Fatal(err)
	}
	o := hostOptions()
	o.Class, o.RepoKey, o.Remote, o.Resolver = formats.Virtual, "apk-all", up, plan
	for _, m := range plan.members {
		r := repository.Repository{
			ID: strconv.FormatInt(m.ref.ID, 10), Name: m.ref.Name, Class: m.ref.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1,
		}
		if m.ref.Class == formats.Remote {
			r.Config = config
		}
		o.Members = append(o.Members, r)
	}
	return formattest.NewHost(New(), o)
}

// upstreamOf is a remote whose upstream holds the packages in remoteDir, with both indexes.
func upstreamOf(pkgs ...remotePkg) *formattest.MemRemote {
	up := &formattest.MemRemote{Docs: map[string][]byte{
		remoteDir + "/" + IndexV2: indexV2("x86_64", upstreamKey(), pkgs...), remoteDir + "/" + IndexV3: indexV3(upstreamKey(), pkgs...),
	}, Artifacts: map[string][]byte{}}
	for _, p := range pkgs {
		up.Artifacts[remoteDir+"/"+FileName(p.info.Name, p.info.Version)] = p.body
	}
	return up
}

// TestR_APK_019_APackageIsServedFromAMemberTheCallerMayReadItIn: of two local members that hold a package the first is passed over where
// the caller's grant in it names another package (R-REPO-019 step 4). In-memory host, two packages of about 600 bytes.
func TestR_APK_019_APackageIsServedFromAMemberTheCallerMayReadItIn(t *testing.T) {
	first, second := grantRef(21, "apk-first", formats.Local), grantRef(22, "apk-second", formats.Local)
	h := grantHost(t, grantPlan{members: []grantedMember{{ref: first, reads: []string{"tool"}}, {ref: second, reads: []string{"libfoo"}}}}, nil)
	foo, tool := newRemotePkg("libfoo", "1.0-r0", "x86_64"), newRemotePkg("tool", "3.0-r0", "x86_64")
	h.PutItem(testDir+"/"+IndexV2, dirindex.MediaV2, indexV2("x86_64", upstreamKey(), foo, tool))
	h.PutItem(testDir+"/"+IndexV3, dirindex.MediaV3, indexV3(upstreamKey(), foo, tool))
	for name, want := range map[string]struct{ version, from string }{"libfoo": {"1.0-r0", "it/apk-second"}, "tool": {"3.0-r0", "it/apk-first"}} {
		file := testDir + "/" + FileName(name, want.version)
		h.PutItem(file, "", []byte("package"))
		r := must(get(h, file))
		if from := r.Header().Get(resolvedFromHeader); r.Code != http.StatusOK || from != want.from {
			t.Errorf("%s: %d from %q, want it from %s: %s", name, r.Code, from, want.from, r.Body.String())
		}
	}
}

// TestR_APK_019_APackageTheCallerMayNotReadAnswersAsOneThatIsMissing: a version a member holds of a package the caller's grant does not
// name, and one no member holds, get the same status, code and sentence, the placeholder's the caller would read the package in
// (R-AUTHZ-009 rule 8, R-REPO-072). In-memory host, one package of about 600 bytes.
func TestR_APK_019_APackageTheCallerMayNotReadAnswersAsOneThatIsMissing(t *testing.T) {
	const waiting = "upstream/alpine is not switched on."
	h := grantHost(t, grantPlan{waiting: waiting, members: []grantedMember{{ref: grantRef(21, "apk-first", formats.Local), reads: []string{"tool"}}}}, nil)
	h.PutItem(testDir+"/"+IndexV2, dirindex.MediaV2, indexV2("x86_64", upstreamKey(), newRemotePkg("libfoo", "1.0-r0", "x86_64")))
	h.PutItem(testDir+"/"+IndexV3, dirindex.MediaV3, indexV3(upstreamKey(), newRemotePkg("libfoo", "1.0-r0", "x86_64")))
	answer := func(version string) (int, string, string) {
		t.Helper()
		file := testDir + "/" + FileName("libfoo", version)
		h.PutItem(testDir+"/"+FileName("libfoo", "1.0-r0"), "", []byte("package"))
		r := must(get(h, file))
		var p struct{ Code, Detail string }
		if err := json.Unmarshal(r.Body.Bytes(), &p); err != nil {
			t.Fatalf("%s: %v: %s", version, err, r.Body.String())
		}
		return r.Code, p.Code, p.Detail
	}
	status, code, detail := answer("1.0-r0")
	if s, c, d := answer("9.0-r0"); status != http.StatusNotFound || s != status || c != code || d != detail || d != waiting {
		t.Errorf("a held version answers %d %s %q, a missing one %d %s %q, want one 404 with the placeholder's sentence", status, code, detail, s, c, d)
	}
}

// TestR_APK_019_AVersionTheCallerMayNotFetchAnswersAsMissing: a version a remote member's stored index lists and the member did not store is
// not found for a caller who may read the package and fill another one alone (R-REPO-019 step 7). In-memory host, two packages of about
// 600 bytes.
func TestR_APK_019_AVersionTheCallerMayNotFetchAnswersAsMissing(t *testing.T) {
	up := &engineRemote{MemRemote: upstreamOf(newRemotePkg("libfoo", "1.0-r0", "x86_64"), newRemotePkg("tool", "3.0-r0", "x86_64")), indexStored: true}
	h := grantHost(t, grantPlan{members: []grantedMember{
		{ref: grantRef(23, "apk-remote", formats.Remote), reads: []string{"libfoo", "tool"}, fills: []string{"tool"}},
	}}, up)
	if r := must(get(h, remoteDir+"/"+FileName("libfoo", "1.0-r0"))); r.Code != http.StatusNotFound || len(up.fetched) != 0 {
		t.Errorf("an unstored version: %d %s after fetching %q, want 404 and no fetch", r.Code, r.Body.String(), up.fetched)
	}
}

// TestR_APK_019_ACallerWhoMayNotReadTheIndexMakesNoMemberFetchIt: a remote member's index is looked up as it is stored for a caller whose
// grants name packages: while it is not stored the package is not found and nothing is asked of the upstream; once it is, the package is
// fetched for a caller who may fill it, and no index with it (Q-APK-29940). In-memory host, one package of about 600 bytes.
func TestR_APK_019_ACallerWhoMayNotReadTheIndexMakesNoMemberFetchIt(t *testing.T) {
	up := &engineRemote{MemRemote: upstreamOf(newRemotePkg("libfoo", "1.0-r0", "x86_64")), fills: true}
	h := grantHost(t, grantPlan{members: []grantedMember{
		{ref: grantRef(23, "apk-remote", formats.Remote), reads: []string{"libfoo"}, fills: []string{"libfoo"}},
	}}, up)
	file := remoteDir + "/" + FileName("libfoo", "1.0-r0")
	if r := must(get(h, file)); r.Code != http.StatusNotFound || len(up.fetched) != 0 {
		t.Errorf("with no stored index: %d after fetching %q, want 404 and no fetch", r.Code, up.fetched)
	}
	up.indexStored, up.fetched = true, nil
	if r := must(get(h, file)); r.Code != http.StatusOK || !slices.Equal(up.fetched, []string{file}) {
		t.Errorf("with the index stored: %d after fetching %q, want the file, fetched alone", r.Code, up.fetched)
	}
}
