package vsx

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// The members of the virtual repositories of these tests: a local one, and two remotes after it.
var (
	vLocal  = vsxMember(11, "vsx-local", formats.Local)
	vRemote = vsxMember(12, "vsx-remote", formats.Remote)
	vMirror = vsxMember(13, "vsx-mirror", formats.Remote)
)

func vsxMember(id int64, key string, class formats.Class) formats.RepoRef {
	return formats.RepoRef{ID: id, Name: qname.Repo{Project: "it", Key: key}, Class: class, Format: ID}
}

func vsxRepo(m formats.RepoRef) repository.Repository {
	return repository.Repository{ID: strconv.FormatInt(m.ID, 10), Name: m.Name, Class: m.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1}
}

// engineOf marks what a member says of the kit's extension: the VS Code engine of every version it lists.
func engineOf(m formats.RepoRef) string { return "^1." + strconv.FormatInt(m.ID, 10) + ".0" }

// memberObjects are the objects of the versions a remote member's upstream lists of the kit's extension, each "<version>" universal or
// "<version>@<platform>", with the member's mark.
func memberObjects(m formats.RepoRef, published string, versions ...string) []map[string]any {
	var out []map[string]any
	for _, v := range versions {
		version, tp, _ := strings.Cut(v, "@")
		o := vsxtest.Object(kitUpstream, kitSpec(version, tp), nil, published)
		o["engines"], o["displayName"] = map[string]any{"vscode": engineOf(m)}, "Core of "+m.Name.Key
		out = append(out, o)
	}
	return out
}

// memberDocument is a remote member's stored document of the kit's extension: the object of the version it lists last, with Open VSX's
// allVersions, by which the kit reads what the member holds.
func memberDocument(m formats.RepoRef, versions ...string) []byte {
	objects := memberObjects(m, kitPublished, versions...)
	doc := objects[len(objects)-1]
	all := map[string]any{"latest": kitUpstream}
	for _, v := range versions {
		version, _, _ := strings.Cut(v, "@")
		all[version] = kitUpstream
	}
	doc["allVersions"] = all
	return vsxtest.Document(doc)
}

// memberRows is a local member's part of the kit's extension as LocalDocument renders it.
func memberRows(m formats.RepoRef, versions ...string) []byte {
	var l rows.Listed
	for _, v := range versions {
		l.Versions = append(l.Versions, rows.Version{
			Version: v, Platform: "universal", Engine: engineOf(m), Assets: []string{rows.AssetVSIXManifest},
			PublishedAt: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
		})
	}
	l.Extension = rows.Extension{Folded: "kit.core", Namespace: kitNamespace, Name: kitName, DisplayName: "Core of " + m.Name.Key, Facts: []byte(`{}`)}
	var x vdoc
	x.add(ventry{Member: m.Name.String(), Tier: formats.TierLocal}, l, func(rows.Version) bool { return false })
	doc, err := x.encode()
	if err != nil {
		panic(err)
	}
	return doc
}

// docVersions are the versions a member's part or a merged document holds: the entries of the adapter's JSON, or Open VSX's allVersions.
func docVersions(doc []byte) []string {
	var x struct {
		vdoc
		AllVersions map[string]string `json:"allVersions"`
	}
	if json.Unmarshal(doc, &x) != nil {
		return nil
	}
	var out []string
	for _, e := range x.Entries {
		if !slices.Contains(out, e.Row.Version) {
			out = append(out, e.Row.Version)
		}
	}
	for v := range x.AllVersions {
		if v != aliasLatest {
			out = append(out, v)
		}
	}
	slices.Sort(out)
	return out
}

// memberUpstreams answers a virtual repository's remote members, each from the upstream of its key, and writes what a page lists into the
// member's rows as the engine's fill does; every other repository is answered by the kit's upstream.
type memberUpstreams struct {
	*formattest.MemRemote
	members map[string]*formattest.MemRemote
	fail    map[string]error
	full    bool // the object store takes none of their documents, so that none writes a row
}

func (u *memberUpstreams) of(rq *formats.Request) (*formattest.MemRemote, error) {
	key := rq.Repo.Name.Key
	if m := u.members[key]; m != nil || u.fail[key] != nil {
		return m, u.fail[key]
	}
	return u.MemRemote, nil
}

func (u *memberUpstreams) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	m, err := u.of(rq)
	if err != nil {
		return nil, err
	}
	doc, err := m.Metadata(ctx, rq, p, variant)
	if u.full && err == nil && !doc.Status.Negative {
		doc.NotStored = errs.E(errs.InsufficientStorage, errs.CodeQuotaExceeded, "the object store is full", errs.WithMemberFailure())
		return doc, nil
	}
	if e, offset, ok := parsePage(p.Path); ok && err == nil && m != u.MemRemote && !doc.Status.Negative {
		prep, perr := preparePage(ctx, e, offset, p.Path, m.Docs[p.Path])
		if perr != nil {
			return nil, perr
		}
		st, perr := portOf(rq.Host.FormatData(ID))
		if fill, ok := prep.Data.(*pageFill); ok && perr == nil {
			perr = st.MirrorPage(ctx, nil, rq.RepoRef().ID, fill.row, fill.path, fill.versions)
		}
		if perr != nil {
			return nil, perr
		}
	}
	return doc, err
}

func (u *memberUpstreams) Query(ctx context.Context, rq *formats.Request, q formats.Query) (*formats.QueryResult, error) {
	m, err := u.of(rq)
	if err != nil {
		return nil, err
	}
	return m.Query(ctx, rq, q)
}

// memberUpstream is the upstream of a remote member that lists the versions given of the kit's extension.
func memberUpstream(m formats.RepoRef, published string, versions ...string) *formattest.MemRemote {
	e := extension{ns: kitNamespace, name: kitName}
	objects := memberObjects(m, published, versions...)
	return &formattest.MemRemote{NegativeMisses: true, Docs: map[string][]byte{
		e.document(): memberDocument(m, versions...), e.page(0): vsxtest.Page(0, len(objects), objects...),
	}}
}

// kitMembers are the upstreams of the merge cases' remote members.
func kitMembers() *memberUpstreams {
	return &memberUpstreams{MemRemote: kitRemote(kitKept, kitRefused), members: map[string]*formattest.MemRemote{
		vRemote.Name.Key: memberUpstream(vRemote, kitPublished, "1.0.0", "1.1.0", "1.1.0@linux-x64", "2.0.0"),
		vMirror.Name.Key: memberUpstream(vMirror, kitPublished, "1.1.0", "3.0.0"),
	}}
}

// virtualMerge are the merge cases of kit check 5: a local member before one remote and two, and two remotes alone.
func virtualMerge() *formattest.MergeFixture {
	e := extension{ns: kitNamespace, name: kitName}
	local := formats.MemberDocument{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: memberRows(vLocal, "0.9.0", "1.0.0")}
	remote := formats.MemberDocument{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: memberDocument(vRemote, "1.0.0", "1.1.0", "1.1.0@linux-x64", "2.0.0")}
	mirror := formats.MemberDocument{Member: vMirror, Tier: formats.TierRemote, Position: 2, Doc: memberDocument(vMirror, "1.1.0", "3.0.0")}
	merged := func(name string, parts ...formats.MemberDocument) formattest.MergeCase {
		c := formattest.MergeCase{Name: name, Path: e.document(), Parts: parts}
		for _, p := range parts {
			c.Sources = append(c.Sources, engineOf(p.Member))
		}
		return c
	}
	return &formattest.MergeFixture{
		Cases: []formattest.MergeCase{
			merged("a local and a remote", local, remote),
			merged("a local and two remotes", local, remote, mirror),
			merged("two remotes", mirror, remote),
		},
		Versions: docVersions,
		VersionSource: func(doc []byte, version string) string {
			x, err := decodeVirtual(doc)
			if err != nil {
				return ""
			}
			for _, e := range x.Entries {
				if e.Row.Version == version {
					return e.Row.Engine
				}
			}
			return ""
		},
		Hold: func(h *formattest.Host, m formats.RepoRef, versions []string) error {
			return holdMember(h, m, versions...)
		},
	}
}

// holdMember stores versions of the kit's extension in a remote member of h, none of them listed by a page any more.
func holdMember(h *formattest.Host, m formats.RepoRef, versions ...string) error {
	st, err := portOf(h.FormatData(ID))
	if err != nil {
		return err
	}
	e := rows.Extension{Folded: "kit.core", Namespace: kitNamespace, Name: kitName}
	for _, v := range versions {
		row := rows.Version{Version: v, Platform: "universal", Engine: engineOf(m), PublishedAt: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
		f := rows.File{Version: v, Platform: "universal", Assets: []string{rows.AssetVSIXManifest}}
		if err := st.MirrorPage(context.Background(), nil, m.ID, e, "", []rows.Version{row}); err != nil {
			return err
		}
		if err := st.PutFile(context.Background(), nil, m.ID, "kit.core", f); err != nil {
			return err
		}
	}
	return nil
}

// vengine answers a virtual repository as the core's engine does, over the members of the request's repository: the members a claim, a pin
// rule or a pattern keeps a name from (away), those the caller may not fill, and a merge without the members that fail. The engine itself
// is held to the format by the integration area vsxvirtual.
type vengine struct {
	proceedResolver
	away   func(member, term string) bool
	stem   string // a name away keeps for a typed word alone: the stem of a protected prefix
	noFill map[string]bool
}

func (v vengine) keeps(member, term string) bool { return v.away != nil && v.away(member, term) }

func (v vengine) Plan(_ context.Context, rq *formats.Request, _ formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	plan := &formats.VirtualPlan{Admitted: true}
	for i, m := range rq.Repo.Members() {
		if name := cmp.Or(info.Package, info.RoutingName); name != "" && name != v.stem && v.keeps(m.Name.Key, name) {
			continue
		}
		tier := formats.TierRemote
		if m.Class == formats.Local {
			tier = formats.TierLocal
		}
		plan.Members = append(plan.Members, formats.PlannedMember{
			Member: formats.RepoRef{ID: m.NumericID(), Name: m.Name, Class: m.Class, Format: ID}, Tier: tier, Position: i,
			MayFill: m.Class == formats.Remote && !v.noFill[m.Name.Key],
		})
	}
	return plan, nil
}

// KeepsAway counts a member's delivery rules, as the engine does.
func (v vengine) KeepsAway(_ context.Context, rq *formats.Request, m formats.RepoRef, term string) (bool, error) {
	r := formats.MemberDelivery(rq, m)
	return v.keeps(m.Name.Key, term) || r != nil && r.Set.KeepsAway(term), nil
}

func (v vengine) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, info formats.PathInfo, variant string) (*formats.Merged, error) {
	plan, err := v.Plan(ctx, rq, p, info)
	if err != nil {
		return nil, err
	}
	var parts []formats.MemberDocument
	var failed error
	for _, m := range plan.Members {
		part := formats.MemberDocument{Member: m.Member, Tier: m.Tier, Position: m.Position, Restricted: m.Tier == formats.TierRemote && !m.MayFill}
		found := false
		if m.Tier == formats.TierLocal {
			part.Doc, _, found, err = virtualAdapter{}.LocalDocument(ctx, rq, m.Member, p, variant)
		} else {
			var mrq *formats.Request
			if mrq, err = memberRequest(rq, m.Member.Name.String()); err == nil {
				part.Doc, found, err = document(ctx, rq.Host, mrq, p.Path)
			}
			if errs.IsMemberFailure(err) {
				failed, err = cmp.Or(failed, err), nil
			}
		}
		if err != nil {
			return nil, err
		}
		if found {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return nil, cmp.Or(failed, notFound("it"))
	}
	res, err := virtualAdapter{}.Merge(ctx, rq, p, parts)
	if err != nil {
		return nil, err
	}
	out := &formats.Merged{Bytes: res.Doc, Partial: failed != nil || len(res.LeftOut) > 0}
	if out.Partial {
		out.CacheStatus = "quader; detail=partial"
	}
	return out, nil
}

// vhost is a virtual repository over the kit's local member and two remotes, answered by engine and up.
func vhost(t *testing.T, engine vengine, up *memberUpstreams, members ...repository.Repository) (*formattest.Host, *twin) {
	t.Helper()
	tw := newTwin()
	if members == nil {
		members = []repository.Repository{vsxRepo(vLocal), vsxRepo(vRemote), vsxRepo(vMirror)}
	}
	return formattest.NewHost(New(), formattest.HostOptions{
		Data: tw, Class: formats.Virtual, RepoKey: "vsx-all", RepoID: 10, Members: members, Resolver: engine, Remote: up,
	}), tw
}

// publishInto writes the rows of a universal version a local member holds, as a publish does.
func publishInto(t *testing.T, tw *twin, m formats.RepoRef, ns, name, version string, at time.Time) {
	t.Helper()
	folded := ns + "." + name
	c := rows.Contents{Namespace: ns, Name: name, DisplayName: name + " of " + m.Name.Key, Engine: engineOf(m)}
	v := rows.Version{Version: version, Platform: "universal", Engine: engineOf(m), PublishedAt: at}
	f := rows.File{Version: version, Platform: "universal", Contents: c, Assets: []string{rows.AssetVSIXManifest, rows.AssetReadme}}
	if err := tw.PutPublished(context.Background(), nil, m.ID, folded, v, f); err != nil {
		t.Fatal(err)
	}
}

// answer serves a GET of the host and reads its JSON into v.
func answer(t *testing.T, h *formattest.Host, path string, v any) *formattest.Response {
	t.Helper()
	resp, err := h.Serve(context.Background(), http.MethodGet, path, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if v != nil {
		if err := json.Unmarshal(resp.Body.Bytes(), v); err != nil || resp.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, resp.Code, resp.Body)
		}
	}
	return resp
}

// extensionAnswer is what these tests read of Open VSX's document of an extension.
type extensionAnswer struct {
	Version     string            `json:"version"`
	DisplayName string            `json:"displayName"`
	AllVersions map[string]string `json:"allVersions"`
	Engines     map[string]string `json:"engines"`
}

func memberDocs(up map[formats.RepoRef]*formattest.MemRemote) *memberUpstreams {
	out := &memberUpstreams{MemRemote: &formattest.MemRemote{NegativeMisses: true}, members: map[string]*formattest.MemRemote{}, fail: map[string]error{}}
	for m, r := range up {
		out.members[m.Name.Key] = r
	}
	return out
}

var longAgo = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// TestR_VSX_031_TheNewestVersionsMemberGivesTheFacts: an extension of a local member at 1.5.0 and of two remotes at 2.0.0 and 1.1.0 has the
// union of the versions; its document is the newest's, of the remote that holds it, and the pinned local version keeps the local's
// (Q-VSX-30). Without the newest, the local is the newest's member. Unit, rows of three versions.
func TestR_VSX_031_TheNewestVersionsMemberGivesTheFacts(t *testing.T) {
	up := memberDocs(map[formats.RepoRef]*formattest.MemRemote{
		vRemote: memberUpstream(vRemote, kitPublished, "1.1.0", "2.0.0"), vMirror: memberUpstream(vMirror, kitPublished, "1.1.0"),
	})
	h, tw := vhost(t, vengine{}, up)
	publishInto(t, tw, vLocal, "kit", "core", "1.5.0", longAgo)
	var a extensionAnswer
	answer(t, h, "api/kit/core", &a)
	if a.Version != "2.0.0" || a.DisplayName != "Core of vsx-remote" || a.Engines["vscode"] != engineOf(vRemote) {
		t.Errorf("the newest: %+v", a)
	}
	for _, v := range []string{"1.1.0", "1.5.0", "2.0.0"} {
		if !strings.Contains(a.AllVersions[v], "/vsx-all/api/kit/core/"+v) {
			t.Errorf("version %s is not listed: %v", v, a.AllVersions)
		}
	}
	answer(t, h, "api/kit/core/1.5.0", &a)
	if a.Version != "1.5.0" || a.Engines["vscode"] != engineOf(vLocal) {
		t.Errorf("the pinned local version: %+v", a)
	}
	up.members[vRemote.Name.Key] = memberUpstream(vRemote, kitPublished, "1.1.0")
	answer(t, h, "api/kit/core", &a)
	if a.Version != "1.5.0" || a.DisplayName != "core of vsx-local" {
		t.Errorf("the newest of the local member: %+v", a)
	}
}

// TestR_VSX_031_AMemberThatCannotBeReadLeavesTheMergePartial: a remote that fails is left out with Cache-Status detail=partial, a version it
// may hold is 502 and not 404, and an extension no other member holds is 502.
func TestR_VSX_031_AMemberThatCannotBeReadLeavesTheMergePartial(t *testing.T) {
	up := memberDocs(map[formats.RepoRef]*formattest.MemRemote{vRemote: memberUpstream(vRemote, kitPublished, "1.1.0")})
	up.fail[vMirror.Name.Key] = errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The upstream is down.")
	h, _ := vhost(t, vengine{}, up)
	var a extensionAnswer
	if r := answer(t, h, "api/kit/core", &a); a.Version != "1.1.0" || r.Header().Get("Cache-Status") != "quader; detail=partial" {
		t.Errorf("a partial merge: %+v, Cache-Status %q", a, r.Header().Get("Cache-Status"))
	}
	if r := answer(t, h, "api/kit/core/9.9.9", nil); r.Code != http.StatusBadGateway {
		t.Errorf("a version the failed member may hold: %d %s", r.Code, r.Body)
	}
	up.members[vRemote.Name.Key] = &formattest.MemRemote{NegativeMisses: true}
	if r := answer(t, h, "api/kit/core", nil); r.Code != http.StatusBadGateway {
		t.Errorf("an extension no member that answered holds: %d %s", r.Code, r.Body)
	}
}

// TestR_VSX_031_AMemberWhoseListCouldNotBeStoredIsLeftOut: a remote whose documents the object store did not take, and of which no row
// names a version, is left out as one that could not be asked: an extension no other member holds is that failure and not 404. Unit,
// documents of under a kilobyte.
func TestR_VSX_031_AMemberWhoseListCouldNotBeStoredIsLeftOut(t *testing.T) {
	up := memberDocs(map[formats.RepoRef]*formattest.MemRemote{vRemote: memberUpstream(vRemote, kitPublished, "1.1.0")})
	up.members[vMirror.Name.Key] = &formattest.MemRemote{NegativeMisses: true}
	h, _ := vhost(t, vengine{}, up)
	up.full = true
	if r := answer(t, h, "api/kit/core", nil); r.Code < http.StatusInternalServerError {
		t.Errorf("an extension only that member may hold: %d %s, want its failure", r.Code, r.Body)
	}
}

// ruled is a remote member with delivery rules and a minimum release age in days.
func ruled(t *testing.T, m formats.RepoRef, age int, list ...rules.Rule) repository.Repository {
	t.Helper()
	r, err := repository.WithRules(vsxRepo(m), rc.AllExceptBlocked, list, rules.Canon{Name: vsxNames{}.Normalize})
	if err != nil {
		t.Fatal(err)
	}
	r.Config = []byte(`{"vsx":{"minimumReleaseAge":` + strconv.Itoa(age) + `}}`)
	return r
}

func blockVersion(name, version string) rules.Rule {
	return rules.Rule{Kind: rc.KindVersion, Name: name, Version: version, Effect: rc.Block}
}

// TestR_VSX_033_EachMembersRulesDecideItsOwnVersions: a version blocked in one remote comes from the other that lists it, a version
// blocked in the only one that lists it is that member's refusal, a version younger than one remote's release age comes from the remote
// without one (Q-VSX-33), and a local member's version of today is served.
func TestR_VSX_033_EachMembersRulesDecideItsOwnVersions(t *testing.T) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	up := memberDocs(map[formats.RepoRef]*formattest.MemRemote{
		vRemote: memberUpstream(vRemote, now, "1.1.0", "1.2.0", "1.3.0"), vMirror: memberUpstream(vMirror, now, "1.1.0", "1.2.0"),
	})
	h, tw := vhost(t, vengine{}, up, vsxRepo(vLocal), ruled(t, vRemote, 0, blockVersion("kit.core", "1.1.0"), blockVersion("kit.core", "1.3.0")), ruled(t, vMirror, 0))
	publishInto(t, tw, vLocal, "kit", "core", "1.0.0", time.Now())
	var a extensionAnswer
	for v, m := range map[string]formats.RepoRef{"1.0.0": vLocal, "1.1.0": vMirror, "1.2.0": vRemote} {
		if answer(t, h, "api/kit/core/"+v, &a); a.Engines["vscode"] != engineOf(m) {
			t.Errorf("version %s comes from %v, want %s", v, a.Engines, m.Name)
		}
	}
	if r := answer(t, h, "api/kit/core/1.3.0", nil); r.Code != http.StatusForbidden || !strings.Contains(r.Body.String(), errs.CodeNotAllowedInRepository) {
		t.Errorf("a version its only member blocks: %d %s", r.Code, r.Body)
	}
	h, tw = vhost(t, vengine{}, up, vsxRepo(vLocal), ruled(t, vRemote, 7), ruled(t, vMirror, 0))
	publishInto(t, tw, vLocal, "kit", "core", "1.0.0", time.Now())
	if answer(t, h, "api/kit/core", &a); a.Version != "1.2.0" || a.Engines["vscode"] != engineOf(vMirror) {
		t.Errorf("a version one remote holds back: %+v", a)
	}
	if r := answer(t, h, "api/kit/core/1.3.0", nil); r.Code != http.StatusNotFound {
		t.Errorf("a version every remote holds back: %d %s", r.Code, r.Body)
	}
}

// TestR_VSX_033_AReadmeIsShownByTheWikiOfItsMember: the files of a version name its readme only where the caller may read the wiki of the
// member the version comes from (R-AUTHZ-034).
func TestR_VSX_033_AReadmeIsShownByTheWikiOfItsMember(t *testing.T) {
	st := newTwin()
	publishInto(t, st, vLocal, "kit", "core", "1.0.0", longAgo)
	for _, denied := range []bool{false, true} {
		h := formattest.NewHost(New(), formattest.HostOptions{
			Data: st, Class: formats.Virtual, RepoKey: "vsx-all", RepoID: 10, Members: []repository.Repository{vsxRepo(vLocal)}, Resolver: vengine{},
			WikiDenied: denied,
		})
		r := answer(t, h, "api/kit/core", nil)
		if named := strings.Contains(r.Body.String(), `"readme"`); r.Code != http.StatusOK || named == denied {
			t.Errorf("wiki denied %v: %d, the readme named %v", denied, r.Code, named)
		}
	}
}

// searchUpstream is an upstream that finds total extensions "<ns>.e<i>" and answers the window it is asked for; asks takes the windows.
func searchUpstream(ns string, total int, asks *[]string) *formattest.MemRemote {
	m := &formattest.MemRemote{NegativeMisses: true, Docs: map[string][]byte{}}
	for i := range total {
		e := extension{ns: ns, name: "e" + strconv.Itoa(i)}
		o := vsxtest.Object(kitUpstream, vsxtest.Spec{Namespace: e.ns, Name: e.name, Version: "1.0.0"}, nil, kitPublished)
		m.Docs[e.document()], m.Docs[e.page(0)] = vsxtest.Document(o), vsxtest.Page(0, 1, o)
	}
	m.Queries = func(_ context.Context, _ *formats.Request, q formats.Query) (*formats.QueryResult, error) {
		offset, _ := strconv.Atoi(q.Params.Get("offset"))
		size, _ := strconv.Atoi(q.Params.Get("size"))
		*asks = append(*asks, ns+" "+q.Params.Get("offset")+"+"+q.Params.Get("size"))
		a := searchAnswer{Offset: offset, TotalSize: total}
		for i := offset; i < min(offset+size, total); i++ {
			a.Extensions = append(a.Extensions, searchHit{Namespace: ns, Name: "e" + strconv.Itoa(i)})
		}
		body, err := json.Marshal(a)
		return &formats.QueryResult{ContentType: mediaJSON, Body: body}, err
	}
	return m
}

// TestR_VSX_031_ASearchIsOneWindowOverTheMembers: the local members' hits stand before the remotes', each remote is asked from the offset
// past the hits before its own, a hit kept away from its member is left out, the count is the sum, less what a window that reaches the end
// leaves out (Q-VSX-2800), and a text kept away from a remote is not sent to it (Q-VSX-31). Unit, seven extensions.
func TestR_VSX_031_ASearchIsOneWindowOverTheMembers(t *testing.T) {
	var asks []string
	up := memberDocs(map[formats.RepoRef]*formattest.MemRemote{vRemote: searchUpstream("one", 3, &asks), vMirror: searchUpstream("two", 2, &asks)})
	claimed := func(member, term string) bool {
		return member == vRemote.Name.Key && (term == "one.e1" || term == "acme.secret") || member == vMirror.Name.Key && term == "acme.secret"
	}
	h, tw := vhost(t, vengine{away: claimed}, up)
	publishInto(t, tw, vLocal, "acme", "base", "1.0.0", longAgo)
	publishInto(t, tw, vLocal, "acme", "tool", "1.0.0", longAgo)
	for _, c := range []struct {
		window string
		total  int
		want   []string
		asks   []string
	}{
		{"offset=0&size=2", 7, []string{"acme.base", "acme.tool"}, []string{"one 0+1", "two 0+1"}},
		{"offset=0&size=4", 7, []string{"acme.base", "acme.tool", "one.e0"}, []string{"one 0+2", "two 0+1"}},
		{"offset=4&size=10", 7, []string{"one.e2", "two.e0", "two.e1"}, []string{"one 2+10", "two 0+9"}},
		{"offset=0&size=10", 6, []string{"acme.base", "acme.tool", "one.e0", "one.e2", "two.e0", "two.e1"}, []string{"one 0+8", "two 0+5"}},
		{"offset=3&size=1", 7, nil, []string{"one 1+1", "two 0+1"}},
	} {
		asks = nil
		var a restPage[searchHit]
		answer(t, h, "api/-/search?"+c.window, &a)
		var ids []string
		for _, e := range a.Extensions {
			ids = append(ids, e.Namespace+"."+e.Name)
		}
		if !slices.Equal(ids, c.want) || a.TotalSize != c.total || !slices.Equal(asks, c.asks) {
			t.Errorf("%s: %v of %d, asked %v; want %v of %d, asked %v", c.window, ids, a.TotalSize, asks, c.want, c.total, c.asks)
		}
	}
	asks = nil
	for _, text := range []string{"acme.secret", "python acme.secret, tools"} {
		if answer(t, h, "api/-/search?"+url.Values{"query": {text}}.Encode(), nil); len(asks) != 0 {
			t.Errorf("a claimed name was sent to an upstream for %q: %v", text, asks)
		}
	}
}

// TestR_VSX_031_AnExtensionBesideAProtectedPrefixIsListed: with a claim of tools.py-* and a block of tools.go-*, a search lists the
// extensions tools.py of a second local member and tools.go of the upstream, whose own requests those members serve, and none below the
// prefixes; a text that names the prefix's stem or a name below it is still not sent. Unit, four extensions.
func TestR_VSX_031_AnExtensionBesideAProtectedPrefixIsListed(t *testing.T) {
	second := vsxMember(14, "vsx-second", formats.Local)
	asks := 0
	remote := &formattest.MemRemote{NegativeMisses: true, Docs: map[string][]byte{}, Queries: func(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
		asks++
		return &formats.QueryResult{ContentType: mediaJSON, Body: []byte(`{"offset":0,"totalSize":2,"extensions":[{"namespace":"tools","name":"go"},{"namespace":"tools","name":"go-core"}]}`)}, nil
	}}
	for _, name := range []string{"go", "go-core"} {
		e, o := extension{ns: "tools", name: name}, vsxtest.Object(kitUpstream, vsxtest.Spec{Namespace: "tools", Name: name, Version: "1.0.0"}, nil, kitPublished)
		remote.Docs[e.document()], remote.Docs[e.page(0)] = vsxtest.Document(o), vsxtest.Page(0, 1, o)
	}
	up := memberDocs(map[formats.RepoRef]*formattest.MemRemote{vRemote: remote})
	away := func(member, term string) bool {
		return member != vLocal.Name.Key && (term == "tools.py" || strings.HasPrefix(term, "tools.py-"))
	}
	h, tw := vhost(t, vengine{away: away, stem: "tools.py"}, up, vsxRepo(vLocal), vsxRepo(second), ruled(t, vRemote, 0, blockSection("tools.go-*")))
	publishInto(t, tw, second, "tools", "py", "1.0.0", longAgo)
	publishInto(t, tw, second, "tools", "py-core", "1.0.0", longAgo)
	for _, c := range []struct {
		text string
		want []string
		asks int
	}{
		{"", []string{"tools.go", "tools.py"}, 1},
		{"tools.py", nil, 0},
		{"tools.py-core", nil, 0},
		{"tools.go-core", nil, 0},
	} {
		asks = 0
		var a restPage[searchHit]
		answer(t, h, "api/-/search?"+url.Values{"query": {c.text}, "size": {"10"}}.Encode(), &a)
		var ids []string
		for _, e := range a.Extensions {
			ids = append(ids, e.Namespace+"."+e.Name)
		}
		if slices.Sort(ids); c.text == "" && !slices.Equal(ids, c.want) || slices.Contains(ids, "tools.py-core") || asks != c.asks {
			t.Errorf("%q: %v after %d queries, want %v after %d", c.text, ids, asks, c.want, c.asks)
		}
	}
}

// TestR_VSX_009_AVirtualResolvesAUUIDThroughItsMembers: Quader's own UUID of an extension a member holds, and an upstream's UUID through the
// first remote member that knows it, a member that fails passed over.
func TestR_VSX_009_AVirtualResolvesAUUIDThroughItsMembers(t *testing.T) {
	known := memberUpstream(vMirror, kitPublished, "1.1.0")
	known.Docs[uuidPath(exKey)] = vsxtest.Page(0, 1, memberObjects(vMirror, kitPublished, "1.1.0")...)
	up := memberDocs(map[formats.RepoRef]*formattest.MemRemote{vMirror: known})
	up.fail[vRemote.Name.Key] = errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The upstream is down.")
	h, tw := vhost(t, vengine{}, up)
	publishInto(t, tw, vLocal, "acme", "base", "1.0.0", longAgo)
	own := names.ExtensionUUID(names.ID{Namespace: "acme", Name: "base"})
	for uuid, want := range map[string]string{own: "acme.base", exKey: "kit.core"} {
		var a restPage[searchHit]
		answer(t, h, "api/v2/-/query?extensionUuid="+uuid, &a)
		if len(a.Extensions) != 1 || a.Extensions[0].Namespace+"."+a.Extensions[0].Name != want {
			t.Errorf("%s: %+v, want %s", uuid, a, want)
		}
	}
}
