package pub

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
)

// The members of the virtual repository of these tests: a local one, and two remotes after it.
var (
	vLocal  = vmember(11, "pub-local", formats.Local)
	vRemote = vmember(12, "pub-remote", formats.Remote)
	vMirror = vmember(13, "pub-mirror", formats.Remote)
)

func vmember(id int64, key string, class formats.Class) formats.RepoRef {
	return formats.RepoRef{ID: id, Name: qname.Repo{Project: "it", Key: key}, Class: class, Format: ID}
}

func vrepo(m formats.RepoRef) repository.Repository {
	return repository.Repository{ID: strconv.FormatInt(m.ID, 10), Name: m.Name, Class: m.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1}
}

// vpart is a local member's part of the kit's package as LocalDocument renders it.
func vpart(pkg rows.Package, versions ...string) []byte {
	stored := make([]rows.Version, len(versions))
	kept := map[string]bool{}
	for i, v := range versions {
		stored[i], kept[v] = heldRow(vLocal.ID, v), true
	}
	doc, err := partOf(vLocal.Name.String(), formats.TierLocal, 0, rewriteListing(kitPackage, nil, pkg, stored, kept, noAddress), nil).encode()
	if err != nil {
		panic(err)
	}
	return doc
}

// docVersions are the versions a member's part, an upstream's listing, a merge or a served listing lists, as written.
func docVersions(doc []byte) []string {
	type object struct {
		Version string `json:"version"`
	}
	var in struct {
		Entries  []object `json:"entries"`
		Versions []object `json:"versions"`
	}
	if json.Unmarshal(doc, &in) != nil {
		return nil
	}
	var out []string
	for _, e := range append(in.Entries, in.Versions...) {
		out = append(out, e.Version)
	}
	return out
}

// holdVersions stores that a member holds versions of the kit's package: the platform's versions, which the kit's host answers for every
// member, and the format's rows.
func holdVersions(h *formattest.Host, m formats.RepoRef, versions []string) error {
	ctx := context.Background()
	st, err := portOf(h.FormatData(ID))
	if err != nil {
		return err
	}
	return h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
		pkg, _, err := w.EnsureLocked(ctx, h.Ref(), kitPackage, kitPackage)
		if err != nil {
			return err
		}
		if _, err := st.LockPackage(ctx, tx, m.ID, kitPackage, kitPackage); err != nil {
			return err
		}
		for _, v := range versions {
			if _, err := w.InsertVersion(ctx, pkg, formats.NewVersion{Version: v, DisplayVersion: v}); err != nil {
				return err
			}
			if err := st.PutVersion(ctx, tx, heldRow(m.ID, v)); err != nil {
				return err
			}
		}
		return nil
	})
}

// mergeFixture is check 5's fixture (R-PUB-018): a listing merged from a local member and a remote one, and from two remotes. The
// documents made of the first case's merge are a version's and, with the kit's record of the package (kitAdvisories), its advisories.
func mergeFixture() *formattest.MergeFixture {
	path := listingPath(kitPackage)
	return &formattest.MergeFixture{
		Cases: []formattest.MergeCase{
			{
				Name: "a local and a remote member", Path: path,
				Parts: []formats.MemberDocument{
					{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: vpart(rows.Package{}, "1.0.0", "1.1.0")},
					{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: kitListing("1.1.0", kitRefused)},
				},
				Sources:   []string{vLocal.Name.String(), vRemote.Name.String()},
				Hidden:    kitRefused,
				Documents: []string{path + "/versions/1.1.0", path + "/" + segAdvisories},
			},
			{
				Name: "two remote members", Path: path,
				Parts: []formats.MemberDocument{
					{Member: vRemote, Tier: formats.TierRemote, Position: 0, Doc: kitListing("1.0.0")},
					{Member: vMirror, Tier: formats.TierRemote, Position: 1, Doc: kitListing("1.0.0", "2.0.0")},
				},
				Sources: []string{vRemote.Name.String(), vMirror.Name.String()},
			},
		},
		Versions: docVersions,
		VersionSource: func(merged []byte, version string) string {
			x, err := decodeVirtual(merged)
			if err != nil {
				return ""
			}
			for _, e := range x.Entries {
				if e.Version == version {
					return e.Member
				}
			}
			return ""
		},
		Hold: holdVersions,
	}
}

// TestR_PUB_018_EachVersionComesFromTheFirstMemberThatHasIt: the merge by version (R-PUB-018, R-REPO-020). The parts come in any order
// and are taken by (tier, position): the local's 1.0.0-01 wins over the remote's 1.0.0-1, equal in pub's order; the mirror's stored
// 1.1.0 is in the cached tier and wins over the earlier remote's; a version the mirror stored and its listing no longer names is held; a
// mirror the caller may not fill gives only what it stores; a member whose listing does not read is left out with what it holds listed.
// Unit, parts of a few kilobytes, milliseconds.
func TestR_PUB_018_EachVersionComesFromTheFirstMemberThatHasIt(t *testing.T) {
	h := formattest.NewHost(New(), hostOptions())
	ctx := context.Background()
	if err := holdVersions(h, vMirror, []string{"0.9.0", "1.1.0"}); err != nil {
		t.Fatal(err)
	}
	rq, err := h.NewRequest(ctx, http.MethodGet, listingPath(kitPackage), nil)
	if err != nil {
		t.Fatal(err)
	}
	local := formats.MemberDocument{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: vpart(rows.Package{}, "1.0.0-01")}
	remote := formats.MemberDocument{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: kitListing("1.0.0-1", "1.1.0", "2.0.0", "3.0.0")}
	mirror := formats.MemberDocument{Member: vMirror, Tier: formats.TierRemote, Position: 2, Doc: kitListing("1.1.0", "3.0.0", "4.0.0")}
	restricted, broken := mirror, mirror
	restricted.Restricted = true
	broken.Doc = []byte("<html>")
	l, r, m := vLocal.Name.Key, vRemote.Name.Key, vMirror.Name.Key
	for _, c := range []struct {
		name   string
		mirror formats.MemberDocument
		want   string
		left   bool
	}{
		{"every member", mirror, "0.9.0 " + m + ", 1.0.0-01 " + l + ", 1.1.0 " + m + ", 2.0.0 " + r + ", 3.0.0 " + r + ", 4.0.0 " + m, false},
		{"a mirror the caller may not fill", restricted, "0.9.0 " + m + ", 1.0.0-01 " + l + ", 1.1.0 " + m + ", 2.0.0 " + r + ", 3.0.0 " + r, false},
		{"a mirror whose listing does not read", broken, "0.9.0 " + m + ", 1.0.0-01 " + l + ", 1.1.0 " + m + ", 2.0.0 " + r + ", 3.0.0 " + r, true},
	} {
		res, err := New().Virtual().Merge(ctx, rq, formats.Path{Path: listingPath(kitPackage)}, []formats.MemberDocument{c.mirror, remote, local})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if left := len(res.LeftOut) == 1 && res.LeftOut[0].Member == vMirror && res.LeftOut[0].Held; left != c.left || (!c.left && len(res.LeftOut) > 0) {
			t.Errorf("%s: left out %+v", c.name, res.LeftOut)
		}
		x, err := decodeVirtual(res.Doc)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, len(x.Entries))
		for i, e := range x.Entries {
			got[i] = e.Version + " " + strings.TrimPrefix(e.Member, "it/")
		}
		if s := strings.Join(got, ", "); s != c.want {
			t.Errorf("%s: the merge is\n%s, want\n%s", c.name, s, c.want)
		}
	}
}

// partsResolver answers the merge of a package's listing from the parts the test gives, merged by the format's own adapter, as the core's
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
		out.CacheStatus = "quader; detail=partial"
	}
	return out, nil
}

// Plan is the plan the parts come from: a remote member whose part is restricted is one the caller may not fill.
func (r partsResolver) Plan(_ context.Context, _ *formats.Request, p formats.Path, _ formats.PathInfo) (*formats.VirtualPlan, error) {
	out := &formats.VirtualPlan{Admitted: true}
	for _, d := range r.parts[p.Path] {
		out.Members = append(out.Members, formats.PlannedMember{Member: d.Member, Tier: d.Tier, Position: d.Position, MayFill: d.Tier == formats.TierRemote && !d.Restricted})
	}
	return out, nil
}

// TestR_PUB_018_TheListingIsServedOnTheVirtualsAddress: the listing a client reads of a merge (R-PUB-018): every archive on the virtual's
// address, latest over the union without the retracted versions, the discontinuation of the first member that holds the package, an ETag
// that answers 304, a version's document cut from it, and the advisories of the virtual's name in the same listing (R-PUB-020), none for an
// internal name; a package no member holds is 404; a partial merge is marked and kept by no shared cache, and 502 when it lists nothing.
// Unit, parts of a few kilobytes, milliseconds.
func TestR_PUB_018_TheListingIsServedOnTheVirtualsAddress(t *testing.T) {
	path := listingPath(kitPackage)
	local := formats.MemberDocument{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: vpart(rows.Package{Discontinued: true, ReplacedBy: "kit_next"}, "1.0.0")}
	remote := formats.MemberDocument{
		Member: vRemote, Tier: formats.TierRemote, Position: 1,
		Doc: []byte(strings.Replace(string(kitListing("1.0.0", "1.5.0", "2.0.0")), `{"version":"2.0.0","retracted":false`, `{"version":"2.0.0","retracted":true`, 2)),
	}
	data := kitAdvisories()
	data.records[kitPackage] = []advisory.Advisory{record("GHSA-kit0-kit0-0009", kitPackage, at(12), advisory.Affected{Ranges: before("1.5.0")})}
	get := func(r partsResolver, p string, opts ...func(*http.Request)) *formattest.Response {
		t.Helper()
		o := hostOptions()
		o.Class, o.Resolver, o.Vulnerabilities = formats.Virtual, r, data
		o.Members = []repository.Repository{vrepo(vLocal), vrepo(vRemote)}
		resp, err := send(formattest.NewHost(formatAt(testHour), o), http.MethodGet, p, nil, opts...)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	both := partsResolver{parts: map[string][]formats.MemberDocument{path: {local, remote}}}
	resp := get(both, path)
	var l struct {
		IsDiscontinued bool   `json:"isDiscontinued"`
		ReplacedBy     string `json:"replacedBy"`
		Updated        string `json:"advisoriesUpdated"`
		Latest         struct {
			Version string `json:"version"`
		} `json:"latest"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &l); resp.Code != http.StatusOK || err != nil {
		t.Fatalf("the listing: %d %v %s", resp.Code, err, resp.Body)
	}
	if got := docVersions(resp.Body.Bytes()); !slices.Equal(got, []string{"1.0.0", "1.5.0", "2.0.0"}) || l.Latest.Version != "1.5.0" {
		t.Errorf("the listing holds %v, latest %s, want the union and 1.5.0, 2.0.0 being retracted", got, l.Latest.Version)
	}
	if !l.IsDiscontinued || l.ReplacedBy != "kit_next" || l.Updated != timeText(testHour) {
		t.Errorf("discontinued %v for %q, advisories updated %q", l.IsDiscontinued, l.ReplacedBy, l.Updated)
	}
	for _, u := range archiveURLs(resp.Body.Bytes()) {
		if !strings.HasPrefix(u, formattest.DefaultBaseURL+"/api/pub/it/main/packages/"+kitPackage+"/versions/") {
			t.Errorf("an archive_url is %s, want the virtual's address", u)
		}
	}
	etag := resp.Header().Get("ETag")
	if r := get(both, path, func(r *http.Request) { r.Header.Set("If-None-Match", etag) }); etag == "" || r.Code != http.StatusNotModified {
		t.Errorf("If-None-Match %s: %d, want 304", etag, r.Code)
	}
	if r := get(both, path+"/versions/1.5.0"); r.Code != http.StatusOK || !strings.HasPrefix(r.Body.String(), `{"version":"1.5.0"`) {
		t.Errorf("a version's document: %d %s", r.Code, r.Body)
	}
	// The record's range reaches the version the local member lists alone.
	if r := get(both, path+"/advisories"); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"versions":["1.0.0"]`) {
		t.Errorf("the advisories: %d %s", r.Code, r.Body)
	}
	data.internal = map[string]bool{kitPackage: true}
	if r := get(both, path); strings.Contains(r.Body.String(), "advisoriesUpdated") {
		t.Errorf("the listing of an internal name: %s", r.Body)
	}
	if r := get(both, path+"/advisories"); r.Code != http.StatusNotFound {
		t.Errorf("the advisories of an internal name: %d %s, want 404", r.Code, r.Body)
	}
	if r := get(both, listingPath("kit_absent")); r.Code != http.StatusNotFound {
		t.Errorf("a package no member holds: %d %s, want 404", r.Code, r.Body)
	}
	partial := partsResolver{parts: map[string][]formats.MemberDocument{path: {local}}, partial: true}
	if r := get(partial, path); r.Code != http.StatusOK || r.Header().Get("Cache-Status") != "quader; detail=partial" || r.Header().Get("Cache-Control") != docPrivate {
		t.Errorf("a partial merge: %d %v", r.Code, r.Header())
	}
	partial.parts[path] = nil
	if r := get(partial, path); r.Code != http.StatusBadGateway || r.Header().Get("Cache-Status") != "quader; detail=partial" {
		t.Errorf("a partial merge that lists nothing: %d %v %s, want 502", r.Code, r.Header(), r.Body)
	}
}

// TestR_PUB_007_ASharedCacheKeepsTheListingOfEveryCallerWithoutACredential: a package's listing, a version's document and the advisories of a
// repository that is readable without a credential say public to the caller who sent none; to a caller with a credential, where the part of a
// remote member is cut to what it stores, and where a member is missing they say no-cache. Unit, parts of a few kilobytes, milliseconds.
func TestR_PUB_007_ASharedCacheKeepsTheListingOfEveryCallerWithoutACredential(t *testing.T) {
	path := listingPath(kitPackage)
	local := formats.MemberDocument{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: vpart(rows.Package{}, "1.0.0")}
	whole := formats.MemberDocument{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: kitListing("1.5.0", "2.0.0")}
	cut := whole
	cut.Restricted, cut.CachedVersions = true, map[string]bool{"1.5.0": true}
	data := kitAdvisories()
	data.records[kitPackage] = []advisory.Advisory{record("GHSA-kit0-kit0-0009", kitPackage, at(12), advisory.Affected{Ranges: before("1.5.0")})}
	anonymous := authz.Subject{Anonymous: true}
	for _, c := range []struct {
		name    string
		sub     authz.Subject
		remote  formats.MemberDocument
		partial bool
		want    string
	}{
		{"no credential", anonymous, whole, false, docPublic},
		{"a credential", authz.Subject{}, whole, false, docPrivate},
		{"a part cut to what the member stores", anonymous, cut, false, docPrivate},
		{"a member missing", anonymous, whole, true, docPrivate},
	} {
		o := hostOptions()
		o.Class, o.Subject, o.Vulnerabilities = formats.Virtual, c.sub, data
		o.Resolver = partsResolver{parts: map[string][]formats.MemberDocument{path: {local, c.remote}}, partial: c.partial}
		o.Members = []repository.Repository{vrepo(vLocal), vrepo(vRemote)}
		for i := range o.Members {
			o.Members[i].Visibility.Artifacts = repository.LevelPublic
		}
		h := formattest.NewHost(formatAt(testHour), o)
		h.Repo().Visibility.Artifacts = repository.LevelPublic
		for _, p := range []string{path, path + "/versions/1.5.0", path + "/advisories"} {
			r, err := send(h, http.MethodGet, p, nil)
			if err != nil || r.Code != http.StatusOK || r.Header().Get("Cache-Control") != c.want {
				t.Errorf("%s, %s: %v %d, Cache-Control %q, want %q", c.name, p, err, r.Code, r.Header().Get("Cache-Control"), c.want)
			}
		}
	}
}

// noTargetResolver is the plan of a virtual repository without a deployment target.
type noTargetResolver struct{ proceedResolver }

func (noTargetResolver) DeployTarget(context.Context, *formats.Request) (*repository.Repository, error) {
	return nil, errs.E(errs.MethodNotAllowed, errs.CodeNoDeployTarget, "", errs.WithAllow(http.MethodGet, http.MethodHead))
}

// TestR_PUB_019_APublishWithoutADeployTargetNamesTheRepository: the three requests of a publish to a virtual repository without a deploy
// target answer 405 with the sentence, as the JSON dart pub prints and as the XML it prints at the upload (R-PUB-019, R-PUB-005). Unit, an
// archive of a few hundred bytes.
func TestR_PUB_019_APublishWithoutADeployTargetNamesTheRepository(t *testing.T) {
	o := hostOptions()
	o.Class, o.Resolver = formats.Virtual, noTargetResolver{}
	h := formattest.NewHost(New(), o)
	upload, err := uploadArchiveWith(h, kitArchive(kitKept), withRefusal)
	if err != nil {
		t.Fatal(err)
	}
	want := refusal().Name.String() + " has no deployment target; publish to a local repository."
	if upload.Code != http.StatusMethodNotAllowed || !strings.Contains(upload.Body.String(), "<Message>"+want+"</Message>") {
		t.Errorf("the upload: %d %s", upload.Code, upload.Body)
	}
	for _, p := range []string{pathNew, finalizePath(kitPackage, kitKept)} {
		r, err := send(h, http.MethodGet, p, nil, withRefusal)
		if err != nil || r.Code != http.StatusMethodNotAllowed || !strings.Contains(r.Body.String(), `"message":"`+want+`"`) {
			t.Errorf("%s: %v %d %s", p, err, r.Code, r.Body)
		}
	}
}

// TestR_PUB_018_ACopyTakesNoDiscontinuationAway: a local member that holds the package only as copies says nothing of its discontinuation
// while a remote member has the package: the listing says what the upstream does, and with the remote member gone what the local one does.
// A member with a version of its own keeps its word. Unit, parts of a few kilobytes.
func TestR_PUB_018_ACopyTakesNoDiscontinuationAway(t *testing.T) {
	path := listingPath(kitPackage)
	part := func(copies, discontinued bool) formats.MemberDocument {
		t.Helper()
		h := formattest.NewHost(New(), hostOptions())
		if err := holdVersions(h, h.Ref(), []string{"1.0.0"}); err != nil {
			t.Fatal(err)
		}
		if copies {
			h.MarkUpstream()
		}
		rq, err := h.NewRequest(t.Context(), http.MethodGet, path, nil)
		if err != nil {
			t.Fatal(err)
		}
		doc, _, found, err := New().Virtual().LocalDocument(t.Context(), rq, h.Ref(), formats.Path{Path: path}, "")
		if err != nil || !found {
			t.Fatalf("the local part: %v %v", found, err)
		}
		x, err := decodeVirtual(doc)
		if err != nil {
			t.Fatal(err)
		}
		for i := range x.Holders {
			x.Holders[i].Member, x.Holders[i].Discontinued = vLocal.Name.String(), discontinued
		}
		for i := range x.Entries {
			x.Entries[i].Member = vLocal.Name.String()
		}
		if doc, err = x.encode(); err != nil {
			t.Fatal(err)
		}
		return formats.MemberDocument{Member: vLocal, Tier: formats.TierLocal, Doc: doc}
	}
	live := kitListing("1.0.0", "1.5.0")
	gone := []byte(strings.Replace(string(live), `{"name":`, `{"isDiscontinued":true,"replacedBy":"kit_next","name":`, 1))
	remote := func(doc []byte) *formats.MemberDocument {
		return &formats.MemberDocument{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: doc}
	}
	for _, c := range []struct {
		name   string
		local  formats.MemberDocument
		remote *formats.MemberDocument
		want   string
	}{
		{"copies, the upstream discontinued it", part(true, false), remote(gone), "true kit_next"},
		{"copies marked discontinued, the upstream did not", part(true, true), remote(live), "false "},
		{"copies alone", part(true, true), nil, "true "},
		{"an own version, the upstream discontinued it", part(false, false), remote(gone), "false "},
	} {
		docs := []formats.MemberDocument{c.local}
		if c.remote != nil {
			docs = append(docs, *c.remote)
		}
		o := hostOptions()
		o.Class, o.Members = formats.Virtual, []repository.Repository{vrepo(vLocal), vrepo(vRemote)}
		o.Resolver = partsResolver{parts: map[string][]formats.MemberDocument{path: docs}}
		resp, err := send(formattest.NewHost(New(), o), http.MethodGet, path, nil)
		if err != nil || resp.Code != http.StatusOK {
			t.Fatalf("%s: %v %d %s", c.name, err, resp.Code, resp.Body)
		}
		var l struct {
			IsDiscontinued bool   `json:"isDiscontinued"`
			ReplacedBy     string `json:"replacedBy"`
		}
		if err := json.Unmarshal(resp.Body.Bytes(), &l); err != nil {
			t.Fatal(err)
		}
		if got := strconv.FormatBool(l.IsDiscontinued) + " " + l.ReplacedBy; got != c.want {
			t.Errorf("%s: discontinued and replaced by %q, want %q", c.name, got, c.want)
		}
	}
}
