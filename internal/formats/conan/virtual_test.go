package conan

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The members of the virtual repository of these tests: a local one, and two remotes after it.
var (
	vLocal  = vmember(11, "conan-local", formats.Local)
	vRemote = vmember(12, "conan-remote", formats.Remote)
	vMirror = vmember(13, "conan-mirror", formats.Remote)
)

func vmember(id int64, key string, class formats.Class) formats.RepoRef {
	return formats.RepoRef{ID: id, Name: qname.Repo{Project: "it", Key: key}, Class: class, Format: ID}
}

func vrepo(m formats.RepoRef) repository.Repository {
	return repository.Repository{ID: strconv.FormatInt(m.ID, 10), Name: m.Name, Class: m.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1}
}

// vrev is the n-th recipe revision of the tests, and vat its time: a later n is a later revision.
func vrev(n int) string { return fmt.Sprintf("%032x", n) }

func vat(n int) time.Time { return time.Date(2026, 12, 1, 10, 0, n, 250_000_000, time.UTC) }

// vpkg is the n-th package ID of the tests.
func vpkg(n int) string { return fmt.Sprintf("%040x", n) }

// The documents of the kit's reference the merge tests ask for.
var (
	vRevisions = kitReference(kitKept) + "/revisions"
	vLatest    = kitReference(kitKept) + "/latest"
)

func vBinaries(rrev string) string { return kitReference(kitKept) + "/revisions/" + rrev + "/search" }

func vFiles(rrev string) string { return kitReference(kitKept) + "/revisions/" + rrev + "/files" }

// vpart is a local member's part of the document at path as LocalDocument renders it.
func vpart(path string, a docAnswer) []byte {
	d, ok := documentOf(formats.Path{Path: path})
	if !ok {
		panic(path)
	}
	doc, err := partOf(d, a, vLocal.Name.String(), formats.TierLocal, 0, nil).encode()
	if err != nil {
		panic(err)
	}
	return doc
}

// dated are revisions by their numbers with their times.
func dated(ns ...int) []rows.Dated {
	out := make([]rows.Dated, len(ns))
	for i, n := range ns {
		out[i] = rows.Dated{Revision: vrev(n), RevisedAt: vat(n)}
	}
	return out
}

// upRevisions is an upstream's revisions in ConanCenter's form, newest first as given.
func upRevisions(ns ...int) []byte {
	ds := make([]conantest.Dated, len(ns))
	for i, n := range ns {
		ds[i] = conantest.Dated{Revision: vrev(n), Time: vat(n).Format("2006-01-02T15:04:05.000-0700")}
	}
	return conantest.RevisionsJSON(ds...)
}

// upBinaries is an upstream's binary search of package IDs by their numbers, each with its number as its conaninfo.txt.
func upBinaries(ns ...int) []byte {
	out := map[string]map[string]string{}
	for _, n := range ns {
		out[vpkg(n)] = map[string]string{"content": "[settings]\nn=" + strconv.Itoa(n) + "\n"}
	}
	b, _ := json.Marshal(out)
	return b
}

// docIDs are the revisions or package IDs a member's part, an upstream's answer or a merge lists.
func docIDs(doc []byte) []string {
	var x struct {
		Entries   *[]ventry `json:"entries"`
		Revisions []struct {
			Revision string `json:"revision"`
		} `json:"revisions"`
	}
	if json.Unmarshal(doc, &x) != nil {
		return nil
	}
	var out []string
	if x.Entries != nil {
		for _, e := range *x.Entries {
			out = append(out, e.ID)
		}
		return out
	}
	for _, r := range x.Revisions {
		out = append(out, r.Revision)
	}
	if len(out) == 0 {
		var bins map[string]json.RawMessage
		if json.Unmarshal(doc, &bins) == nil {
			for id := range bins {
				out = append(out, id)
			}
			slices.Sort(out)
		}
	}
	return out
}

// sourceOf is the member a merged entry came from.
func sourceOf(merged []byte, id string) string {
	x, err := decodeVirtual(merged)
	if err != nil {
		return ""
	}
	for _, e := range x.Entries {
		if e.ID == id {
			return e.Member
		}
	}
	return ""
}

// holdRevisions stores that a member holds recipe revisions of the kit's reference, each with its manifest and its time.
func holdRevisions(h *formattest.Host, m formats.RepoRef, revisions []string) error {
	ctx := context.Background()
	st := h.FormatData(ID).(*twin)
	for i, rev := range revisions {
		row, err := st.TakeRevision(ctx, nil, rows.Key{RepoID: m.ID, Name: kitPackage, Version: kitKept, RRev: rev})
		if err != nil {
			return err
		}
		item := int64(1<<41) + m.ID<<16 + int64(i) // of no other file of the host
		stored := location{ref: kitRecipe(kitKept).Ref, rrev: rev}.stored(manifest.FileName)
		sum := sha256.Sum256([]byte(rev))
		st.note(item, stored, sum[:], 32)
		if err := st.PutFile(ctx, nil, row.ID, item, manifest.FileName); err != nil {
			return err
		}
		if err := st.Complete(ctx, nil, row.ID, vat(i+1), nil, nil); err != nil {
			return err
		}
	}
	return nil
}

// memberPlan plans the virtual repository's local member for every path and keeps no name away from it (R-REPO-019, R-REPO-023).
type memberPlan struct{ proceedResolver }

func (memberPlan) Plan(context.Context, *formats.Request, formats.Path, formats.PathInfo) (*formats.VirtualPlan, error) {
	return &formats.VirtualPlan{Admitted: true, Members: []formats.PlannedMember{{Member: vLocal, Tier: formats.TierLocal}}}, nil
}

func (memberPlan) KeepsAway(context.Context, *formats.Request, formats.RepoRef, string) (bool, error) {
	return false, nil
}

// heldRecipe stores a recipe of one version and one revision in a member; n is its number among them.
func heldRecipe(h *formattest.Host, m formats.RepoRef, n int64, name, version string) error {
	ctx, st := context.Background(), h.FormatData(ID).(*twin)
	row, err := st.TakeRevision(ctx, nil, rows.Key{RepoID: m.ID, Name: name, Version: version, RRev: vrev(int(n) + 1)})
	if err != nil {
		return err
	}
	item := int64(1<<42) + n // of no other file of the host
	stored := location{ref: conantest.Recipe(name+"/"+version, "one").Ref, rrev: vrev(int(n) + 1)}.stored(manifest.FileName)
	st.note(item, stored, make([]byte, 32), 32)
	if err := st.PutFile(ctx, nil, row.ID, item, manifest.FileName); err != nil {
		return err
	}
	return st.Complete(ctx, nil, row.ID, vat(int(n)+1), nil, nil)
}

// exposedVirtual is check 35's virtual case (R-CONAN-021, R-CONAN-028): the recipe search of a virtual repository over a local member
// that holds acme-core 1.2 and 1.10, 1.10 hidden by the endpoint's rule. The merged documents of a reference list revisions, which name
// no version, so the search is the virtual's one document that names versions.
func exposedVirtual() *formattest.ExposedVirtual {
	versions := []string{"1.2", "1.10"}
	return &formattest.ExposedVirtual{
		Edit: func(o *formattest.HostOptions) {
			o.Members, o.Resolver = []repository.Repository{vrepo(vLocal)}, memberPlan{}
		},
		Seed: func(h *formattest.Host) error {
			for i, v := range versions {
				if err := heldRecipe(h, vLocal, int64(i), "acme-core", v); err != nil {
					return err
				}
			}
			return nil
		},
		Package: "acme-core", Versions: versions, Hidden: "1.10", Documents: []string{pathSearch + "?q=acme-core/*"},
	}
}

// mergeFixture is check 5's fixture (R-CONAN-021): the revisions of a recipe merged from a local member and a remote one, and from two
// remotes; a revision is the version check 5 follows.
func mergeFixture() *formattest.MergeFixture {
	return &formattest.MergeFixture{
		Cases: []formattest.MergeCase{
			{
				Name: "a local and a remote member", Path: vRevisions,
				Parts: []formats.MemberDocument{
					{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: vpart(vRevisions, docAnswer{revisions: dated(2, 1)})},
					{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: upRevisions(3, 2)},
				},
				Sources: []string{vLocal.Name.String(), vRemote.Name.String()},
			},
			{
				Name: "two remote members", Path: vRevisions,
				Parts: []formats.MemberDocument{
					{Member: vRemote, Tier: formats.TierRemote, Position: 0, Doc: upRevisions(2)},
					{Member: vMirror, Tier: formats.TierRemote, Position: 1, Doc: upRevisions(4, 2)},
				},
				Sources: []string{vRemote.Name.String(), vMirror.Name.String()},
			},
		},
		Versions:      docIDs,
		VersionSource: sourceOf,
		Hold:          holdRevisions,
	}
}

// merged merges the parts of the document at path with the format's adapter on h.
func merged(t *testing.T, h *formattest.Host, path string, parts ...formats.MemberDocument) (vdoc, formats.MergeResult) {
	t.Helper()
	ctx := context.Background()
	rq, err := h.NewRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := New().Virtual().Merge(ctx, rq, formats.Path{Path: path}, parts)
	if err != nil {
		t.Fatalf("the merge of %s: %v", path, err)
	}
	x, err := decodeVirtual(res.Doc)
	if err != nil {
		t.Fatal(err)
	}
	return x, res
}

// sourced is a merge's entries as "<id's number> <member's key>".
func sourced(x vdoc) string {
	out := make([]string, len(x.Entries))
	for i, e := range x.Entries {
		n, _ := strconv.ParseInt(e.ID, 16, 64)
		out[i] = strconv.FormatInt(n, 10) + " " + strings.TrimPrefix(e.Member, "it/conan-")
	}
	return strings.Join(out, ", ")
}

// TestR_CONAN_021_TheMergesOfAVirtualRepository: the merges over fakes (R-CONAN-021, Q-CONAN-26, Q-CONAN-27). The parts come in any order
// and are taken by (tier, position). The revisions of a recipe are the union, each revision from the first member that holds it, a
// remote's stored one before one only an earlier remote's upstream lists, a revision the mirror holds and its upstream no longer lists held;
// a mirror the caller may not fill gives what it holds alone, as does one whose upstream deleted the reference; a mirror whose answer does
// not read is left out with what it holds listed.
// The binaries are the union by package ID; latest and files are the first member's that has them, the next one where a remote member the
// caller may not fill holds nothing. Unit, parts below a kilobyte, milliseconds.
func TestR_CONAN_021_TheMergesOfAVirtualRepository(t *testing.T) {
	h := formattest.NewHost(New(), hostOptions())
	if err := holdRevisions(h, vMirror, []string{vrev(1), vrev(3)}); err != nil {
		t.Fatal(err)
	}
	local := formats.MemberDocument{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: vpart(vRevisions, docAnswer{revisions: dated(2)})}
	remote := formats.MemberDocument{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: upRevisions(5, 3, 2)}
	mirror := formats.MemberDocument{Member: vMirror, Tier: formats.TierRemote, Position: 2, Doc: upRevisions(6, 3)}
	restricted, broken := mirror, mirror
	restricted.Restricted = true
	broken.Doc = []byte("<html>")
	for _, c := range []struct {
		name   string
		mirror formats.MemberDocument
		want   string
		left   bool
	}{
		{"every member", mirror, "6 mirror, 5 remote, 3 mirror, 2 local, 1 mirror", false},
		{"a mirror the caller may not fill", restricted, "5 remote, 3 mirror, 2 local, 1 mirror", false},
		{"a mirror whose answer does not read", broken, "5 remote, 3 mirror, 2 local, 1 mirror", true},
	} {
		x, res := merged(t, h, vRevisions, c.mirror, remote, local)
		if left := len(res.LeftOut) == 1 && res.LeftOut[0].Member == vMirror && res.LeftOut[0].Held; left != c.left || !c.left && len(res.LeftOut) > 0 {
			t.Errorf("%s: left out %+v", c.name, res.LeftOut)
		}
		if got := sourced(x); got != c.want {
			t.Errorf("%s: the revisions are\n%s, want\n%s", c.name, got, c.want)
		}
	}

	// A member whose upstream deleted the reference gives what it holds alone, and its stored answer where it holds nothing (R-REPO-079,
	// Q-CONAN-51).
	for _, c := range []struct {
		gone formats.RepoRef
		want string
	}{
		{vMirror, "5 remote, 3 mirror, 2 local, 1 mirror"},
		{vRemote, "6 mirror, 5 remote, 3 mirror, 2 local, 1 mirror"},
	} {
		o := hostOptions()
		o.Class, o.Remote = formats.Virtual, goneRemote{gone: c.gone.Name}
		o.Members = []repository.Repository{vrepo(vLocal), vrepo(vRemote), vrepo(vMirror)}
		g := formattest.NewHost(New(), o)
		if err := holdRevisions(g, vMirror, []string{vrev(1), vrev(3)}); err != nil {
			t.Fatal(err)
		}
		if x, _ := merged(t, g, vRevisions, mirror, remote, local); sourced(x) != c.want {
			t.Errorf("the upstream of %s deleted the reference: the revisions are\n%s, want\n%s", c.gone.Name, sourced(x), c.want)
		}
	}

	// The binaries of a recipe revision: the local's own build beside the remotes'.
	binaries := vBinaries(vrev(2))
	x, _ := merged(t, h, binaries,
		formats.MemberDocument{Member: vMirror, Tier: formats.TierRemote, Position: 2, Doc: upBinaries(1, 3)},
		formats.MemberDocument{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: upBinaries(2, 3)},
		formats.MemberDocument{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: vpart(binaries, docAnswer{binaries: []rows.Binary{{PackageID: vpkg(2), Conaninfo: []byte("local")}}})},
	)
	if got := sourced(x); got != "1 mirror, 2 local, 3 remote" || x.Entries[1].Content != "local" {
		t.Errorf("the binaries are %s (%+v), want the union by package ID, the local's first", got, x.Entries)
	}

	// latest and files: the first member that has one.
	latest := func(n int) []byte {
		return conantest.LatestJSON(conantest.Dated{Revision: vrev(n), Time: vat(n).Format(time.RFC3339)})
	}
	if x, _ := merged(t, h, vLatest,
		formats.MemberDocument{Member: vMirror, Tier: formats.TierRemote, Position: 2, Doc: latest(6)},
		formats.MemberDocument{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: latest(5)},
	); sourced(x) != "5 remote" {
		t.Errorf("latest is %s, want the first remote's", sourced(x))
	}
	if x, _ := merged(t, h, vLatest,
		formats.MemberDocument{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: latest(5), Restricted: true},
		formats.MemberDocument{Member: vMirror, Tier: formats.TierRemote, Position: 2, Doc: latest(6), Restricted: true},
	); sourced(x) != "3 mirror" {
		t.Errorf("latest for a caller who may fill neither remote is %s, want the newest revision the mirror holds", sourced(x))
	}
	files := vFiles(vrev(3))
	x, _ = merged(t, h, files,
		formats.MemberDocument{Member: vMirror, Tier: formats.TierRemote, Position: 2, Doc: []byte(`{"files": {"conanfile.py": {}, "conanmanifest.txt": {}}}`)},
		formats.MemberDocument{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: []byte(`{"files": {"conanfile.py": {}, "conanmanifest.txt": {}, "conan_sources.tgz": {}}}`)},
	)
	if !reflect.DeepEqual(x.Files, []string{"conan_sources.tgz", "conanfile.py", "conanmanifest.txt"}) {
		t.Errorf("the files are %v, want the first remote's", x.Files)
	}
	if x, _ := merged(t, h, files,
		formats.MemberDocument{Member: vMirror, Tier: formats.TierRemote, Position: 2, Doc: []byte(`{"files": {"conanfile.py": {}}}`), Restricted: true},
	); !reflect.DeepEqual(x.Files, []string{manifest.FileName}) {
		t.Errorf("the files for a caller who may not fill the mirror are %v, want the one it holds", x.Files)
	}
}

// goneRemote is a remote engine whose cache says the upstream deleted the stored documents of one member; the merge asks it nothing else.
type goneRemote struct {
	formats.RemoteFetcher
	gone qname.Repo
}

func (r goneRemote) EntryState(_ context.Context, rq *formats.Request, _ formats.Path) (formats.EntryState, error) {
	if rq.Repo.Name == r.gone {
		return formats.EntryState{Stored: true, GoneAt: vat(9)}, nil
	}
	return formats.EntryState{Stored: true}, nil
}

// partsResolver answers the merge of a document from the parts the test gives, merged by the format's own adapter, as the core's
// merged-metadata cache answers it; a path without parts is the plan's 404. partial marks the merge as one a member is missing from.
type partsResolver struct {
	proceedResolver
	parts   map[string][]formats.MemberDocument
	partial bool
}

func (r partsResolver) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, _ formats.PathInfo, _ string) (*formats.Merged, error) {
	parts, ok := r.parts[p.Path]
	if !ok {
		return nil, errs.NotFoundBecause("no member holds " + p.Path)
	}
	res, err := New().Virtual().Merge(ctx, rq, p, parts)
	if err != nil {
		return nil, err
	}
	out := &formats.Merged{Bytes: res.Doc, Partial: r.partial, CacheStatus: "quader; fwd=miss"}
	if r.partial {
		out.CacheStatus = cacheStatusPartial
	}
	return out, nil
}

// TestR_CONAN_021_TheAnswersOfAVirtualRepository: what a client reads of the merges (R-CONAN-021, R-CONAN-024): latest from the local,
// revisions with a remote's older pin, the binaries of a reference as those of the virtual's latest, a revision's files, an ETag that answers
// 304; a reference no member holds is 404; a partial merge is marked, and 502 where it holds nothing. Unit, parts below a kilobyte,
// milliseconds.
func TestR_CONAN_021_TheAnswersOfAVirtualRepository(t *testing.T) {
	local := func(path string, a docAnswer) formats.MemberDocument {
		return formats.MemberDocument{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: vpart(path, a)}
	}
	remote := func(doc []byte) formats.MemberDocument {
		return formats.MemberDocument{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: doc}
	}
	parts := map[string][]formats.MemberDocument{
		vLatest:    {local(vLatest, docAnswer{revisions: dated(2)}), remote(conantest.LatestJSON(conantest.Dated{Revision: vrev(3), Time: vat(3).Format(time.RFC3339)}))},
		vRevisions: {local(vRevisions, docAnswer{revisions: dated(2)}), remote(upRevisions(3, 1))},
		vBinaries(vrev(2)): {
			local(vBinaries(vrev(2)), docAnswer{binaries: []rows.Binary{{PackageID: vpkg(2), Conaninfo: []byte("[settings]\nos=Linux\n")}}}),
			remote(upBinaries(1)),
		},
		vFiles(vrev(2)): {local(vFiles(vrev(2)), docAnswer{files: []string{"conanfile.py", "conanmanifest.txt"}})},
	}
	get := func(r partsResolver, p string, opts ...func(*http.Request)) *formattest.Response {
		t.Helper()
		o := hostOptions()
		o.Class, o.Resolver = formats.Virtual, r
		o.Members = []repository.Repository{vrepo(vLocal), vrepo(vRemote)}
		resp, err := send(formattest.NewHost(New(), o), http.MethodGet, p, nil, opts...)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	both := partsResolver{parts: parts}
	for _, c := range []struct{ path, want string }{
		{vLatest, `{"revision":"` + vrev(2) + `","time":"2026-12-01T10:00:02.250000Z"}`},
		{vRevisions, `{"revisions":[{"revision":"` + vrev(3) + `","time":"2026-12-01T10:00:03.250000Z"},{"revision":"` + vrev(2) +
			`","time":"2026-12-01T10:00:02.250000Z"},{"revision":"` + vrev(1) + `","time":"2026-12-01T10:00:01.250000Z"}]}`},
		{kitReference(kitKept) + "/search", `{"` + vpkg(1) + `":{"content":"[settings]\nn=1\n"},"` + vpkg(2) + `":{"content":"[settings]\nos=Linux\n"}}`},
		{vFiles(vrev(2)), `{"files":{"conanfile.py":{},"conanmanifest.txt":{}}}`},
	} {
		resp := get(both, c.path)
		if resp.Code != http.StatusOK || resp.Body.String() != c.want || resp.Header().Get("Content-Type") != mediaJSON {
			t.Errorf("%s: %d %s %v, want\n%s", c.path, resp.Code, resp.Body, resp.Header(), c.want)
		}
	}
	etag := get(both, vRevisions).Header().Get("ETag")
	if r := get(both, vRevisions, func(r *http.Request) { r.Header.Set("If-None-Match", etag) }); etag == "" || r.Code != http.StatusNotModified {
		t.Errorf("If-None-Match %s: %d, want 304", etag, r.Code)
	}
	if r := get(both, "v2/conans/kit_absent/1.0.0/_/_/latest"); r.Code != http.StatusNotFound {
		t.Errorf("a reference no member holds: %d %s, want 404", r.Code, r.Body)
	}
	partial := partsResolver{parts: map[string][]formats.MemberDocument{vRevisions: parts[vRevisions][:1]}, partial: true}
	if r := get(partial, vRevisions); r.Code != http.StatusOK || r.Header().Get("Cache-Status") != cacheStatusPartial {
		t.Errorf("a partial merge: %d %v", r.Code, r.Header())
	}
	partial.parts[vRevisions] = nil
	if r := get(partial, vRevisions); r.Code != http.StatusBadGateway || r.Header().Get("Cache-Status") != cacheStatusPartial {
		t.Errorf("a partial merge that holds nothing: %d %v %s, want 502", r.Code, r.Header(), r.Body)
	}
}

// artifactResolver answers every file through a virtual repository as the member that serves it would.
type artifactResolver struct{ proceedResolver }

func (artifactResolver) Artifact(_ context.Context, _ *formats.Request, _ formats.Path, _ formats.PathInfo, w http.ResponseWriter) error {
	w.WriteHeader(http.StatusOK)
	return nil
}

// TestR_REPO_065_WhatAProbeOfConanIsThroughAVirtualRepository: a HEAD of a recipe revision's conanfile.py through a virtual repository is a
// probe told with the request addressed to the virtual repository, which the core resolves to the member that serves the file (R-CONAN-020,
// R-CONAN-021); a GET of it and a HEAD of a binary's file are none. In-memory host, no data.
func TestR_REPO_065_WhatAProbeOfConanIsThroughAVirtualRepository(t *testing.T) {
	m := &formattest.MemRemote{}
	o := hostOptions()
	o.Class, o.RepoKey, o.Resolver, o.Remote = formats.Virtual, "conan-all", artifactResolver{}, m
	h := formattest.NewHost(New(), o)
	r := kitRecipe(kitKept)
	probe := &formats.Probe{Name: kitPackage, Version: kitKept, Files: []formats.Path{{Path: r.Stored(manifest.FileName)}, {Path: r.Stored("conanfile.py")}}}
	for _, tc := range []struct {
		method, path string
		want         *formats.Probe
	}{
		{http.MethodGet, r.Path("conanfile.py"), nil},
		{http.MethodHead, conantest.Binary(r, "Linux", "one").Path("conaninfo.txt"), nil},
		{http.MethodHead, r.Path("conanfile.py"), probe},
	} {
		m.Probes, m.ProbedOn = nil, nil
		resp, err := h.Serve(context.Background(), tc.method, tc.path, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		got, on := m.ProbesSeen(), m.ProbedOnSeen()
		switch {
		case tc.want == nil && len(got) != 0:
			t.Errorf("%s %s is no probe and told the host of %+v", tc.method, tc.path, got)
		case tc.want != nil && (resp.Code != http.StatusOK || len(got) != 1 || !reflect.DeepEqual(got[0], *tc.want)):
			t.Errorf("%s: %d %s, probes %+v, want %+v", tc.method, resp.Code, resp.Body.String(), got, *tc.want)
		case tc.want != nil && (on[0].Name.Key != "conan-all" || on[0].Class != formats.Virtual):
			t.Errorf("%s was told on %+v, want the virtual repository", tc.method, on[0])
		}
	}
}

// noTargetResolver is the plan of a virtual repository without a deploy target.
type noTargetResolver struct{ proceedResolver }

func (noTargetResolver) DeployTarget(context.Context, *formats.Request) (*repository.Repository, error) {
	return nil, errs.E(errs.MethodNotAllowed, errs.CodeNoDeployTarget, "", errs.WithAllow(http.MethodGet, http.MethodHead))
}

// TestR_CONAN_022_AWriteWithoutADeployTargetIs405: an upload and a delete through a virtual repository without a deploy target answer 405
// (R-CONAN-022, R-REPO-021) and store nothing. Unit, a recipe of a few hundred bytes.
func TestR_CONAN_022_AWriteWithoutADeployTargetIs405(t *testing.T) {
	o := hostOptions()
	o.Class, o.Resolver = formats.Virtual, noTargetResolver{}
	h, st := newHost(t, o)
	r := conantest.Recipe("acme-core/1.0.0", "one")
	for _, c := range []struct {
		method, path string
		body         []byte
	}{
		{http.MethodPut, r.Path("conanfile.py"), r.File("conanfile.py").Data},
		{http.MethodDelete, r.Dir(), nil},
	} {
		resp, err := send(h, c.method, c.path, c.body)
		if err != nil || resp.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s %s: %v %d %s, want 405", c.method, c.path, err, resp.Code, resp.Body)
		}
	}
	if len(st.revisions) != 0 {
		t.Errorf("the twin holds %d revisions, want none", len(st.revisions))
	}
}
