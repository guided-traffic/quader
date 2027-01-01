package pypi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pypi/index"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The members of the virtual repository of these tests: a local one, and two remotes after it.
var (
	vLocal  = member(11, "py-local", formats.Local)
	vRemote = member(12, "py-remote", formats.Remote)
	vMirror = member(13, "py-mirror", formats.Remote)
)

func member(id int64, key string, class formats.Class) formats.RepoRef {
	return formats.RepoRef{ID: id, Name: qname.Repo{Project: "it", Key: key}, Class: class, Format: ID}
}

func repoOf(m formats.RepoRef) repository.Repository {
	return repository.Repository{ID: strconv.FormatInt(m.ID, 10), Name: m.Name, Class: m.Class, Format: string(ID), Lifecycle: repository.Active}
}

// digestOf is a file's digest in a member: the same name in two members is two files unless their seeds agree.
func digestOf(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return hex.EncodeToString(sum[:])
}

// localDoc is a local member's page as LocalDocument renders it.
func localDoc(files ...vfile) []byte {
	b, err := json.Marshal(vpage{Files: files})
	if err != nil {
		panic(err)
	}
	return b
}

// localEntry is a file of a local member, its version spelled as uploaded.
func localEntry(project, filename, version string) vfile {
	return vfile{File: index.File{Filename: filename, URL: index.FileURL(project, filename), SHA256: digestOf("local " + filename)}, Version: version}
}

// upstream is a remote member's stored page in the form an upstream sent it, its files at absolute addresses on a files host.
func upstream(form index.Form, project, seed string, files ...index.File) []byte {
	for i := range files {
		files[i].URL = "https://files.example/packages/ab/cd/" + files[i].Filename
		if files[i].SHA256 == "" {
			files[i].SHA256 = digestOf(seed + " " + files[i].Filename)
		}
	}
	return index.Page{Name: project, Files: files}.Render(form)
}

func entries(filenames ...string) []index.File {
	out := make([]index.File, len(filenames))
	for i, n := range filenames {
		out[i] = index.File{Filename: n}
	}
	return out
}

// mergedFiles reads a merged page.
func mergedFiles(t testing.TB, doc []byte) []vfile {
	t.Helper()
	var pg vpage
	if err := json.Unmarshal(doc, &pg); err != nil {
		t.Fatal(err)
	}
	return pg.Files
}

// docVersions are the canonical versions a member's page or a merged page lists.
func docVersions(doc []byte) []string {
	var files []string
	if pg, _, err := index.Parse(doc); err == nil {
		for _, f := range pg.Files {
			files = append(files, f.Filename)
		}
	} else {
		var vp vpage
		if json.Unmarshal(doc, &vp) != nil {
			return nil
		}
		for _, f := range vp.Files {
			files = append(files, f.Filename)
		}
	}
	var out []string
	for _, f := range files {
		if v := canonicalOf("six", f); v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// mergeFixture is check 5's fixture (R-PYPI-017): a page merged from a local member and a remote one, and from two remotes. No version is
// split over two members, so the per-version source rule of the kit is the per-file rule of Q-PYPI-18.
func mergeFixture() *formattest.MergeFixture {
	return &formattest.MergeFixture{
		Cases: []formattest.MergeCase{
			{
				Name: "a local and a remote member", Path: "simple/six/",
				Parts: []formats.MemberDocument{
					{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: localDoc(
						localEntry("six", "six-1.17.0-py3-none-any.whl", "1.17.0"), localEntry("six", "six-1.17.0.tar.gz", "1.17.0"))},
					{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: upstream(index.JSON, "six", "remote",
						entries("six-1.16.0-py3-none-any.whl", "six-1.17.0.tar.gz")...)},
				},
				Sources: []string{vLocal.Name.String(), vRemote.Name.String()},
			},
			{
				Name: "two remote members", Path: "simple/six/",
				Parts: []formats.MemberDocument{
					{Member: vRemote, Tier: formats.TierRemote, Position: 0, Doc: upstream(index.HTML, "six", "remote", entries("six-1.0.tar.gz")...)},
					{Member: vMirror, Tier: formats.TierRemote, Position: 1, Doc: upstream(index.JSON, "six", "mirror",
						entries("six-1.0.tar.gz", "six-2.0.tar.gz")...)},
				},
				Sources: []string{vRemote.Name.String(), vMirror.Name.String()},
			},
		},
		Versions: docVersions,
		VersionSource: func(merged []byte, version string) string {
			var pg vpage
			if json.Unmarshal(merged, &pg) != nil {
				return ""
			}
			for _, f := range pg.Files {
				if canonicalOf("six", f.Filename) == version {
					return f.Member
				}
			}
			return ""
		},
		// A remote member holds a cached sdist of each version: its pypi_files row.
		Hold: func(h *formattest.Host, m formats.RepoRef, versions []string) error {
			for _, v := range versions {
				f := rows.File{RepoID: m.ID, Project: "six", Filename: "six-" + v + ".tar.gz", Version: v, Kind: rows.KindSdist}
				if err := twinOf(h).PutFile(context.Background(), nil, f); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

// TestR_PYPI_017_APageTakesEachFileFromTheFirstMemberThatHasIt: the merge by file name (Q-PYPI-18). The parts come in any order and are
// taken by (tier, position): the local sdist of 1.0 wins over the remote's file of that name, with the local's digest and yank, and the
// remote's wheel of 1.0 completes the version; 2.0 comes from the first remote, 3.0 from the second; a remote whose rules or populate
// right keep a version back contributes none of its files. Unit, pages of a few hundred bytes.
func TestR_PYPI_017_APageTakesEachFileFromTheFirstMemberThatHasIt(t *testing.T) {
	h := newHost()
	local := localEntry("six", "six-1.0.tar.gz", "1.0")
	local.Yanked, local.YankReason = true, "broken build"
	wheel := index.File{Filename: "six-1.0-py3-none-any.whl", Yanked: true, YankReason: "upstream's yank", RequiresPython: ">=3.8"}
	parts := []formats.MemberDocument{
		{
			Member: vMirror, Tier: formats.TierRemote, Position: 2, Doc: upstream(index.JSON, "six", "mirror", entries("six-2.0.tar.gz", "six-3.0.tar.gz", "six-4.0.tar.gz")...),
			Restricted: true, CachedVersions: map[string]bool{"3": true},
		},
		{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: upstream(index.HTML, "six", "remote", append(entries("six-1.0.tar.gz", "six-2.0.tar.gz"), wheel)...)},
		{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: localDoc(local)},
	}
	rq, err := h.NewRequest(context.Background(), http.MethodGet, "simple/six/", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := New().Virtual().Merge(context.Background(), rq, formats.Path{Path: "simple/six", Folder: true}, parts)
	if err != nil || len(res.LeftOut) > 0 {
		t.Fatalf("Merge: %v, left out %v", err, res.LeftOut)
	}
	got := map[string]vfile{}
	var order []string
	for _, f := range mergedFiles(t, res.Doc) {
		got[f.Filename] = f
		order = append(order, f.Filename)
	}
	want := []string{"six-1.0-py3-none-any.whl", "six-1.0.tar.gz", "six-2.0.tar.gz", "six-3.0.tar.gz"}
	if !slices.Equal(order, want) {
		t.Fatalf("the merged page lists %v, want %v by version and file name (4.0 is not cached in a member the caller may not fill)", order, want)
	}
	if f := got["six-1.0.tar.gz"]; f.Member != vLocal.Name.String() || f.SHA256 != local.SHA256 || f.YankReason != "broken build" {
		t.Errorf("six-1.0.tar.gz is %+v, want the local member's file with its digest and its yank", f)
	}
	if f := got["six-1.0-py3-none-any.whl"]; f.Member != vRemote.Name.String() || !f.Yanked || f.YankReason != "upstream's yank" || f.RequiresPython != ">=3.8" {
		t.Errorf("the wheel of 1.0 is %+v, want the remote's entry with its yank and Requires-Python", f)
	}
	if got["six-2.0.tar.gz"].Member != vRemote.Name.String() || got["six-3.0.tar.gz"].Member != vMirror.Name.String() {
		t.Errorf("2.0 from %q and 3.0 from %q, want the first remote and the second", got["six-2.0.tar.gz"].Member, got["six-3.0.tar.gz"].Member)
	}
}

// TestR_PYPI_017_ACopyHasTheUploadTimeOfItsUpstream: a local member's file whose version is a copy of an upstream's keeps its place on the
// merged page and has the upload time a remote member lists for it; a file of the repository's own, and a copy no remote member lists with
// a time, keep the local member's (R-PYPI-017). Unit, pages of a few hundred bytes.
func TestR_PYPI_017_ACopyHasTheUploadTimeOfItsUpstream(t *testing.T) {
	then, now := time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	file := func(version string, copied bool) vfile {
		f := localEntry("six", "six-"+version+".tar.gz", version)
		f.UploadTime, f.Copied = now, copied
		return f
	}
	listed := entries("six-1.0.tar.gz", "six-2.0.tar.gz")
	for i := range listed {
		listed[i].UploadTime = then
	}
	h := newHost()
	rq, err := h.NewRequest(t.Context(), http.MethodGet, "simple/six/", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := New().Virtual().Merge(t.Context(), rq, formats.Path{Path: "simple/six", Folder: true}, []formats.MemberDocument{
		{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: localDoc(file("1.0", true), file("2.0", false), file("3.0", true), file("4.0", true))},
		{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: upstream(index.HTML, "six", "remote", entries("six-1.0.tar.gz", "six-4.0.tar.gz")...)},
		{Member: vMirror, Tier: formats.TierRemote, Position: 2, Doc: upstream(index.JSON, "six", "mirror", listed...)},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]time.Time{"six-1.0.tar.gz": then, "six-2.0.tar.gz": now, "six-3.0.tar.gz": now, "six-4.0.tar.gz": now}
	files := mergedFiles(t, res.Doc)
	for _, f := range files {
		if !f.UploadTime.Equal(want[f.Filename]) || f.Member != vLocal.Name.String() || f.Copied {
			t.Errorf("%s of %s has the upload time %v (copied %t), want the local member's file with %v", f.Filename, f.Member, f.UploadTime, f.Copied, want[f.Filename])
		}
	}
	if len(files) != len(want) {
		t.Errorf("the merged page lists %d files, want %d", len(files), len(want))
	}
}

// TestR_PYPI_017_TheMembersPartNamesItsCopies: a local member's part says which files are of a copy of an upstream's version, and no others.
// Unit, milliseconds, one wheel under a kilobyte.
func TestR_PYPI_017_TheMembersPartNamesItsCopies(t *testing.T) {
	for _, copied := range []bool{true, false} {
		h := newHost()
		if err := wheel("six", "1.17.0")(h); err != nil {
			t.Fatal(err)
		}
		if copied {
			h.MarkUpstream()
		}
		rq, err := h.NewRequest(t.Context(), http.MethodGet, "simple/six/", nil)
		if err != nil {
			t.Fatal(err)
		}
		doc, _, found, err := New().Virtual().LocalDocument(t.Context(), rq, h.Ref(), formats.Path{Path: "simple/six", Folder: true}, "")
		if err != nil || !found {
			t.Fatalf("found %t: %v", found, err)
		}
		if files := mergedFiles(t, doc); len(files) != 1 || files[0].Copied != copied {
			t.Errorf("the member's part is %+v, want one file, named a copy: %t", files, copied)
		}
	}
}

// virtualResolver stands in for the virtual engine of a virtual repository over vLocal and vRemote: Metadata merges the member pages a
// test sets with the format's adapter, as the engine does after its plan; KeepsAway keeps each name the test lists away from vRemote,
// as a claim of vLocal does (R-REPO-023).
type virtualResolver struct {
	formattest.Resolver
	docs map[string][]formats.MemberDocument
	away []string
}

func (r virtualResolver) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, _ formats.PathInfo, _ string) (*formats.Merged, error) {
	res, err := New().Virtual().Merge(ctx, rq, p, r.docs[p.Path])
	if err != nil {
		return nil, err
	}
	return &formats.Merged{Bytes: res.Doc, CacheStatus: "quader; fwd=miss"}, nil
}

// Artifact answers every file as found: the walk of the tiers is the engine's, not the format's.
func (virtualResolver) Artifact(_ context.Context, _ *formats.Request, _ formats.Path, _ formats.PathInfo, w http.ResponseWriter) error {
	w.WriteHeader(http.StatusOK)
	return nil
}

// Plan leaves vRemote out of the resolution of a name the test lists.
func (r virtualResolver) Plan(_ context.Context, _ *formats.Request, _ formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	plan := &formats.VirtualPlan{Admitted: true, Members: []formats.PlannedMember{{Member: vLocal, Tier: formats.TierLocal}}}
	if !slices.Contains(r.away, info.RoutingName) {
		plan.Members = append(plan.Members, formats.PlannedMember{Member: vRemote, Tier: formats.TierRemote, Position: 1, MayFill: true})
	}
	return plan, nil
}

func (r virtualResolver) KeepsAway(_ context.Context, _ *formats.Request, m formats.RepoRef, term string) (bool, error) {
	return m.Name == vRemote.Name && slices.Contains(r.away, term), nil
}

// TestR_PYPI_017_ThePagesOfAVirtualRepository: the project list is the union of the members' lists, without a name a claim keeps away
// from the remote; a project's page is the merge in both forms, with relative addresses and the versions of PEP 700; a project of no
// member is 404. In-memory host, rows and pages of a few hundred bytes.
func TestR_PYPI_017_ThePagesOfAVirtualRepository(t *testing.T) {
	tw := newTwin()
	res := virtualResolver{away: []string{"acme-tools"}, docs: map[string][]formats.MemberDocument{"simple/six": {
		{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: localDoc(localEntry("six", "six-1.17.0.tar.gz", "1.17.0"))},
		{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: upstream(index.JSON, "six", "remote", entries("six-1.16.0.tar.gz", "six-1.17.0.tar.gz")...)},
	}}}
	h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Virtual, RepoKey: "py-all", Data: tw, Resolver: res})
	*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{repoOf(vLocal), repoOf(vRemote)}, nil, 60)
	for _, r := range []rows.File{
		{RepoID: vLocal.ID, Project: "six", Filename: "six-1.17.0.tar.gz", Version: "1.17"},
		{RepoID: vLocal.ID, Project: "acme-tools", Filename: "acme_tools-1.0.tar.gz", Version: "1"},
		{RepoID: vRemote.ID, Project: "six", Filename: "six-1.16.0.tar.gz", Version: "1.16"},
		{RepoID: vRemote.ID, Project: "acme-tools", Filename: "acme_tools-99.0.tar.gz", Version: "99"},
		{RepoID: vRemote.ID, Project: "seven", Filename: "seven-1.0.tar.gz", Version: "1"},
	} {
		if err := tw.PutFile(context.Background(), nil, r); err != nil {
			t.Fatal(err)
		}
	}

	list := get(t, h, "simple/", index.MediaJSON, "")
	var doc struct {
		Projects []struct {
			Name string `json:"name"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &doc); list.Code != http.StatusOK || err != nil {
		t.Fatalf("the project list: %d %s", list.Code, list.Body.String())
	}
	var listed []string
	for _, p := range doc.Projects {
		listed = append(listed, p.Name)
	}
	if !slices.Equal(listed, []string{"acme-tools", "seven", "six"}) {
		t.Errorf("the project list names %v, want the union acme-tools (the local's), seven and six", listed)
	}
	tw.mu.Lock()
	for k := range tw.files {
		if k.project == "acme-tools" && k.filename == "acme_tools-1.0.tar.gz" {
			delete(tw.files, k)
		}
	}
	tw.mu.Unlock()
	if r := get(t, h, "simple/", "", ""); r.Code != http.StatusOK || strings.Contains(r.Body.String(), "acme-tools") {
		t.Errorf("the claim keeps acme-tools away from the remote, and the list names it: %d %s", r.Code, r.Body.String())
	}

	page := jsonPage(t, h, "six")
	if len(page.Files) != 2 || page.Files[0]["url"] != "../../packages/six/six-1.16.0.tar.gz" ||
		page.Files[0]["hashes"].(map[string]any)["sha256"] != digestOf("remote six-1.16.0.tar.gz") ||
		page.Files[1]["hashes"].(map[string]any)["sha256"] != digestOf("local six-1.17.0.tar.gz") {
		t.Errorf("the JSON page lists %v, want 1.16 from the remote and 1.17 from the local member, at relative addresses", page.Files)
	}
	html := get(t, h, "simple/six/", "", "")
	if html.Code != http.StatusOK || !strings.Contains(html.Body.String(), `href="../../packages/six/six-1.17.0.tar.gz#sha256=`+digestOf("local six-1.17.0.tar.gz")) {
		t.Errorf("the HTML page: %d %s", html.Code, html.Body.String())
	}
	if r := get(t, h, "simple/seven/", "", ""); r.Code != http.StatusNotFound {
		t.Errorf("a project no member page holds: %d, want 404", r.Code)
	}
}

// TestR_PYPI_017_AProjectBesideAProtectedPrefixIsListed: with a claim of acme-* the project list of a virtual repository names the project
// acme of the remote member, whose page it serves, and none below the prefix. In-memory host, two rows.
func TestR_PYPI_017_AProjectBesideAProtectedPrefixIsListed(t *testing.T) {
	tw := newTwin()
	h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Virtual, RepoKey: "py-all", Data: tw, Resolver: formattest.Claimed{
		Prefix: "acme-", Owner: vLocal.Name, Planned: []formats.PlannedMember{{Member: vLocal, Tier: formats.TierLocal}, {Member: vRemote, Tier: formats.TierRemote, MayFill: true}},
	}})
	*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{repoOf(vLocal), repoOf(vRemote)}, nil, 60)
	for _, r := range []rows.File{
		{RepoID: vRemote.ID, Project: "acme", Filename: "acme-1.0.tar.gz", Version: "1"},
		{RepoID: vRemote.ID, Project: "acme-core", Filename: "acme_core-1.0.tar.gz", Version: "1"},
	} {
		if err := tw.PutFile(t.Context(), nil, r); err != nil {
			t.Fatal(err)
		}
	}
	list := get(t, h, "simple/", "", "")
	if body := list.Body.String(); list.Code != http.StatusOK || !strings.Contains(body, ">acme<") || strings.Contains(body, "acme-core") {
		t.Errorf("the project list: %d %s, want acme alone", list.Code, body)
	}
}

// TestR_REPO_005_TheProjectListOfAVirtualRepositoryFollowsItsPatterns: the list names no project the repository's own exclude pattern
// refuses or its include list leaves out. In-memory host, two rows.
func TestR_REPO_005_TheProjectListOfAVirtualRepositoryFollowsItsPatterns(t *testing.T) {
	tw := newTwin()
	h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Virtual, RepoKey: "py-all", Data: tw, Resolver: virtualResolver{}})
	*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{repoOf(vLocal), repoOf(vRemote)}, nil, 60)
	for _, r := range []rows.File{
		{RepoID: vLocal.ID, Project: "corp-core", Filename: "corp_core-1.0.tar.gz", Version: "1"},
		{RepoID: vRemote.ID, Project: "six", Filename: "six-1.16.0.tar.gz", Version: "1.16"},
	} {
		if err := tw.PutFile(t.Context(), nil, r); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		include, exclude []string
		corp, six        bool
	}{{nil, nil, true, true}, {nil, []string{"Corp.*"}, false, true}, {[]string{"corp-*"}, nil, true, false}} {
		h.SetPatterns(t, c.include, c.exclude)
		body := get(t, h, "simple/", "", "").Body.String()
		if corp, six := strings.Contains(body, ">corp-core<"), strings.Contains(body, ">six<"); corp != c.corp || six != c.six {
			t.Errorf("include %q, exclude %q: the list names corp-core %v and six %v, want %v and %v", c.include, c.exclude, corp, six, c.corp, c.six)
		}
	}
}

// TestR_PYPI_029_AVirtualServesEachFilesProvenanceFromItsMember: a virtual repository's page names each file's provenance at its own
// address, the provenance of the member the page takes the file from; its `.provenance` is served from that member, a local member's
// item or a remote member's document, and a file whose member names none is 404 although the other member names one. In-memory host,
// pages of a few hundred bytes, provenances of a few dozen.
func TestR_PYPI_029_AVirtualServesEachFilesProvenanceFromItsMember(t *testing.T) {
	const (
		remoteWheel = "six-1.16.0-py3-none-any.whl"
		localWheel  = "six-1.17.0-py3-none-any.whl"
		localSdist  = "six-1.17.0.tar.gz"
		localProv   = `{"version":1,"attestation_bundles":[{"publisher":{"kind":"GitHub"},"attestations":[]}]}`
	)
	ctx := context.Background()
	tw := newTwin()
	attested := sha256.Sum256([]byte(localProv))
	for _, r := range []rows.File{
		{RepoID: vLocal.ID, Project: "six", Filename: localWheel, Version: "1.17", Provenance: &attested},
		{RepoID: vLocal.ID, Project: "six", Filename: localSdist, Version: "1.17"},
	} {
		if err := tw.PutFile(ctx, nil, r); err != nil {
			t.Fatal(err)
		}
	}
	// The remote names a provenance for every file, the two of 1.17 the local member serves among them.
	named := entries(remoteWheel, localWheel, localSdist)
	for i := range named {
		named[i].Provenance = "https://pypi.org/integrity/six/" + named[i].Filename + "/provenance"
	}
	page := upstream(index.JSON, "six", "remote", named...)
	mem := &formattest.MemRemote{Docs: map[string][]byte{dirSimple + "/six": page, ProvenancePath("six", remoteWheel): []byte(provBody)}}
	res := virtualResolver{docs: map[string][]formats.MemberDocument{}}
	h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Virtual, RepoKey: "py-all", Data: tw, Resolver: res, Remote: mem})
	*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{repoOf(vLocal), repoOf(vRemote)}, nil, 60)
	h.PutItem(ProvenancePath("six", localWheel), mediaProvenance, []byte(localProv))
	rq, err := h.NewRequest(ctx, http.MethodGet, "simple/six/", nil)
	if err != nil {
		t.Fatal(err)
	}
	local, _, ok, err := New().Virtual().LocalDocument(ctx, rq, vLocal, pagePath("six"), "")
	if err != nil || !ok {
		t.Fatalf("the local member's page: %v %v", ok, err)
	}
	res.docs["simple/six"] = []formats.MemberDocument{
		{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: local},
		{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: page},
	}

	links := formattest.Links(formattest.DefaultBaseURL, ID, h.Repo().Name)
	got := map[string]any{}
	for _, f := range jsonPage(t, h, "six").Files {
		got[f["filename"].(string)] = f["provenance"]
	}
	want := map[string]any{
		remoteWheel: links.Path(ProvenancePath("six", remoteWheel)), localWheel: links.Path(ProvenancePath("six", localWheel)), localSdist: nil,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the page names the provenances %v, want %v: each at the virtual repository's address, none for the sdist", got, want)
	}

	for _, c := range []struct{ file, body string }{{localWheel, localProv}, {remoteWheel, provBody}} {
		r := get(t, h, "packages/six/"+c.file+".provenance", "", "")
		if r.Code != http.StatusOK || r.Body.String() != c.body || r.Header().Get("Content-Type") != mediaProvenance {
			t.Errorf("%s's provenance: %d %q %q, want its member's", c.file, r.Code, r.Header().Get("Content-Type"), r.Body.String())
		}
	}
	if r := get(t, h, "packages/six/"+localSdist+".provenance", "", ""); r.Code != http.StatusNotFound {
		t.Errorf("the provenance of a file whose member names none: %d, want 404", r.Code)
	}
	for _, a := range mem.Asked() {
		if strings.HasSuffix(a, localWheel+suffixProvenance) || strings.HasSuffix(a, localSdist+suffixProvenance) {
			t.Errorf("the remote was asked %q for a file the local member serves", a)
		}
	}
}
