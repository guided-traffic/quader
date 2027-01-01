package apk

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/dirindex"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// What a caller whose grants name packages gets of a virtual repository's package files (R-APK-019, R-REPO-019 steps 4 and 7): the plan is
// the test's, as the virtual engine decides it per member; internal/virtual and the area apkvirtual hold the engine to it.

// grantedMember is a member and the packages the caller's grants name in it, to read and to fill; index is a caller who reads the whole
// member and may make it fetch its index, unruled a remote member the test's delivery rules are not of.
type grantedMember struct {
	ref            formats.RepoRef
	reads, fills   []string
	index, unruled bool
}

// grantPlan plans the members as the engine does for a caller whose grants name packages: a package in the members whose grant names it, a
// path of no package in none, a path decided anywhere in the member (PathInfo.NameFiltered) in every member with a grant. waiting is the
// sentence of a placeholder the caller would read the package in (VirtualPlan.NotFound), and claimed says that claims keep every name from
// every remote member.
type grantPlan struct {
	proceedResolver
	members []grantedMember
	waiting string
	claimed bool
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
		index := m.index && info.Package == ""
		if !index && !holds(m.reads) || r.claimed && m.ref.Class == formats.Remote && cmp.Or(info.Package, info.RoutingName) != "" {
			continue
		}
		pm := formats.PlannedMember{Member: m.ref, Tier: formats.TierLocal, Position: len(out.Members)}
		if m.ref.Class == formats.Remote {
			pm.Tier, pm.MayFill = formats.TierRemote, index || holds(m.fills)
		}
		out.Members = append(out.Members, pm)
	}
	if info.Package != "" {
		out.NotFound = r.waiting
	}
	return out, nil
}

// KeepsAway may keep every name from every member: the plan and the delivery rules decide then, as the engine's quick answer leaves it to them.
func (grantPlan) KeepsAway(context.Context, *formats.Request, formats.RepoRef, string) (bool, error) {
	return true, nil
}

// engineRemote answers as the remote engine does for a remote member that stored no package file but holds: a stored index whatever the caller may
// do, one that is not stored only to a request that may go to the upstream (none of the cache view), and a package file to a caller who may
// fill it. It counts the indexes and files it fetched.
type engineRemote struct {
	*formattest.MemRemote
	indexStored, fills bool
	fetched            []string
	// holds is the one package file the member stored, "" for none.
	holds string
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

func (r *engineRemote) Cached(_ context.Context, _ *formats.Request, p formats.Path) (formats.Item, bool, error) {
	return formats.Item{}, r.holds != "" && p.Path == r.holds, nil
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

// blocks is the delivery rule that holds one version of a package back.
func blocks(name, version string) rules.Rule {
	return rules.Rule{Kind: rc.KindVersion, Name: name, Version: version, Effect: rc.Block}
}

// grantHost is a virtual repository over the plan's members; a remote one trusts the upstream's key, is reached through up and delivers
// everything but what the rules hold back.
func grantHost(t *testing.T, plan grantPlan, up formats.RemoteFetcher, held ...rules.Rule) *formattest.Host {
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
			if len(held) > 0 && !m.unruled {
				if r, err = repository.WithRules(r, rc.AllExceptBlocked, held, rules.Canon{Order: New().View()}); err != nil {
					t.Fatal(err)
				}
			}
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

// failing is a remote whose upstream answers neither index of remoteDir.
func failing(pkgs ...remotePkg) *formattest.MemRemote {
	up := upstreamOf(pkgs...)
	down := errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream of it/apk-remote answered 503.")
	up.Refused = map[string]error{remoteDir + "/" + IndexV2: down, remoteDir + "/" + IndexV3: down}
	return up
}

// localLists stores a local member's two indexes of remoteDir that list the packages, and their files.
func localLists(h *formattest.Host, pkgs ...remotePkg) {
	h.PutItem(remoteDir+"/"+IndexV2, dirindex.MediaV2, indexV2("x86_64", upstreamKey(), pkgs...))
	h.PutItem(remoteDir+"/"+IndexV3, dirindex.MediaV3, indexV3(upstreamKey(), pkgs...))
	for _, p := range pkgs {
		h.PutItem(remoteDir+"/"+FileName(p.info.Name, p.info.Version), "", p.body)
	}
}

// answerOf is the status, the code and the sentence of the answer to GET of a package file of remoteDir.
func answerOf(t *testing.T, h *formattest.Host, name, version string) string {
	t.Helper()
	r := must(get(h, remoteDir+"/"+FileName(name, version)))
	var p struct{ Code, Detail string }
	if r.Code != http.StatusOK {
		if err := json.Unmarshal(r.Body.Bytes(), &p); err != nil {
			t.Fatalf("%s %s: %v: %s", name, version, err, r.Body.String())
		}
	}
	return strings.Join(strings.Fields(strings.Join([]string{strconv.Itoa(r.Code), p.Code, p.Detail, r.Header().Get(resolvedFromHeader)}, " ")), " ")
}

// TestR_APK_019_AFailedMemberAnswersWhereNoOtherListsThePackage: while a remote member's upstream fails, a package no other member lists
// answers that failure and one the local member lists is served; so does one the caller may not fetch there and the member stored. A package
// the caller may not read in the failed member, and one it may not fetch there and the member did not store, answer as one no member holds;
// a version the member's delivery rules hold back answers their refusal (R-REPO-019 steps 4 and 7). In-memory host, two packages of about
// 600 bytes.
func TestR_APK_019_AFailedMemberAnswersWhereNoOtherListsThePackage(t *testing.T) {
	const waiting, failed = "upstream/alpine is not switched on.", "502 upstream_error The upstream of it/apk-remote answered 503."
	foo, tool := newRemotePkg("libfoo", "1.0-r0", "x86_64"), newRemotePkg("tool", "3.0-r0", "x86_64")
	plan := grantPlan{waiting: waiting, members: []grantedMember{
		{ref: grantRef(21, "apk-local", formats.Local), index: true, reads: []string{"tool", "libfoo", "unread", "unfilled", "kept"}},
		{ref: grantRef(23, "apk-remote", formats.Remote), index: true, reads: []string{"tool", "libfoo", "unfilled", "kept"}, fills: []string{"tool", "libfoo"}},
	}}
	h := grantHost(t, plan, &engineRemote{MemRemote: failing(foo), fills: true, holds: remoteDir + "/" + FileName("kept", "1.0-r0")})
	localLists(h, tool)
	for _, c := range []struct{ name, version, want string }{
		{"libfoo", "1.0-r0", failed},
		{"tool", "3.0-r0", "200 it/apk-local"},
		{"tool", "4.0-r0", failed},
		{"unread", "1.0-r0", "404 not_found " + waiting},
		{"unfilled", "1.0-r0", "404 not_found " + waiting},
		{"kept", "1.0-r0", failed},
		{"kept", "2.0-r0", "404 not_found " + waiting},
	} {
		if got := answerOf(t, h, c.name, c.version); got != c.want {
			t.Errorf("%s %s = %q, want %q", c.name, c.version, got, c.want)
		}
	}

	h = grantHost(t, plan, failing(foo), blocks("libfoo", "1.0-r0"))
	localLists(h, tool)
	if held, other := answerOf(t, h, "libfoo", "1.0-r0"), answerOf(t, h, "libfoo", "2.0-r0"); !strings.HasPrefix(held, heldBack) || other != failed {
		t.Errorf("a version the rules hold back = %q, another = %q, want the refusal and the failure", held, other)
	}
}

// heldBack begins the answer of a package the delivery rules of it/apk-remote hold back.
const heldBack = "403 not_allowed_in_repository "

// TestR_REPO_019_APackageTheRulesHoldBackAnswersTheirRefusal: a package no member serves and a remote member's delivery rules hold back
// answers that member's refusal, the same whether the upstream lists the version and whether the caller may fill it. A member that lists it
// serves it all the same, another member's failure comes before the refusal, and a name the caller may not read there, and one a claim keeps
// from the member, answer as one no member holds (R-REPO-019 step 7, R-CUR-004). In-memory host, two packages of about 600 bytes.
func TestR_REPO_019_APackageTheRulesHoldBackAnswersTheirRefusal(t *testing.T) {
	const none = "404 not_found "
	foo, tool := newRemotePkg("libfoo", "1.0-r0", "x86_64"), newRemotePkg("tool", "3.0-r0", "x86_64")
	held := []rules.Rule{
		blocks("libfoo", "1.0-r0"), blocks("libfoo", "9.0-r0"), blocks("tool", "3.0-r0"), blocks("unread", "1.0-r0"),
		{Kind: rc.KindPackage, Name: "whole", Effect: rc.Block},
	}
	local := grantedMember{ref: grantRef(21, "apk-local", formats.Local), index: true, reads: []string{"tool", "libfoo", "unread"}}
	names := []string{"tool", "libfoo", "whole"}
	remote := grantedMember{ref: grantRef(23, "apk-remote", formats.Remote), index: true, reads: names, fills: names}
	check := func(t *testing.T, h *formattest.Host, name, version, want string) {
		t.Helper()
		if got := answerOf(t, h, name, version); !strings.HasPrefix(got, want) || want == heldBack && !strings.Contains(got, "it/apk-remote") {
			t.Errorf("%s %s = %q, want %q", name, version, got, want)
		}
	}
	h := grantHost(t, grantPlan{members: []grantedMember{local, remote}}, upstreamOf(foo, tool), held...)
	localLists(h, tool)
	check(t, h, "libfoo", "1.0-r0", heldBack)
	check(t, h, "libfoo", "9.0-r0", heldBack)
	check(t, h, "whole", "1.0-r0", heldBack)
	check(t, h, "libfoo", "2.0-r0", none)
	check(t, h, "tool", "3.0-r0", "200 it/apk-local")
	check(t, h, "unread", "1.0-r0", none)

	reader := remote
	reader.index, reader.fills = false, nil
	check(t, grantHost(t, grantPlan{members: []grantedMember{local, reader}}, upstreamOf(foo), held...), "libfoo", "1.0-r0", heldBack)
	check(t, grantHost(t, grantPlan{members: []grantedMember{local, remote}, claimed: true}, upstreamOf(foo), held...), "libfoo", "1.0-r0", none)

	second := grantedMember{ref: grantRef(24, "apk-second", formats.Remote), index: true, reads: remote.reads, fills: remote.fills, unruled: true}
	both := grantPlan{members: []grantedMember{local, remote, second}}
	check(t, grantHost(t, both, upstreamOf(foo), held...), "libfoo", "1.0-r0", "200 it/apk-second")
	check(t, grantHost(t, both, upstreamOf(foo), held...), "libfoo", "9.0-r0", heldBack)
	check(t, grantHost(t, both, failing(foo), held...), "libfoo", "1.0-r0", "502 upstream_error ")
	check(t, grantHost(t, grantPlan{members: []grantedMember{remote}}, failing(foo), held...), "libfoo", "1.0-r0", heldBack)
}

// TestR_APK_019_AFailedIndexKeepsNoOtherMemberFromServing: the member whose index the caller reads fails, and a member whose grant names the
// package serves it; the failure is no answer about a package the caller may not read there (R-REPO-019 step 4). In-memory host, one
// package of about 600 bytes.
func TestR_APK_019_AFailedIndexKeepsNoOtherMemberFromServing(t *testing.T) {
	foo := newRemotePkg("libfoo", "1.0-r0", "x86_64")
	local := grantedMember{ref: grantRef(21, "apk-local", formats.Local), reads: []string{"libfoo", "unread"}}
	remote := grantedMember{ref: grantRef(23, "apk-remote", formats.Remote), index: true, reads: []string{"libfoo"}, fills: []string{"libfoo"}}
	h := grantHost(t, grantPlan{members: []grantedMember{remote, local}}, failing(foo))
	localLists(h, foo)
	if got := answerOf(t, h, "libfoo", "1.0-r0"); got != "200 it/apk-local" {
		t.Errorf("libfoo = %q, want it from the local member", got)
	}
	if got := answerOf(t, h, "libfoo", "9.0-r0"); !strings.HasPrefix(got, "502 ") {
		t.Errorf("a version no member lists = %q, want the failure", got)
	}
	missing := answerOf(t, grantHost(t, grantPlan{members: []grantedMember{remote, local}}, upstreamOf(foo)), "unread", "1.0-r0")
	if got := answerOf(t, h, "unread", "1.0-r0"); got != missing || !strings.HasPrefix(got, "404 ") {
		t.Errorf("a package the caller may not read in the failed member = %q, with the member up %q, want one 404", got, missing)
	}
}
