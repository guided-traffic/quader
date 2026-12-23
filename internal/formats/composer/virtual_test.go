package composer

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // Composer's shasum is SHA-1 (R-COMPOSER-006)
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/minify"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The members of the virtual repository of these tests: a local one, and two remotes after it.
var (
	vLocal  = vmember(11, "composer-local", formats.Local)
	vRemote = vmember(12, "composer-remote", formats.Remote)
	vMirror = vmember(13, "composer-mirror", formats.Remote)
)

func vmember(id int64, key string, class formats.Class) formats.RepoRef {
	return formats.RepoRef{ID: id, Name: qname.Repo{Project: "it", Key: key}, Class: class, Format: ID}
}

func vrepo(m formats.RepoRef) repository.Repository {
	return repository.Repository{ID: strconv.FormatInt(m.ID, 10), Name: m.Name, Class: m.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1}
}

// localRow is a local version's row of the kit's package, its archive's SHA-1 that of seed's bytes.
func localRow(repoID int64, v, seed string) *rows.Version {
	n, _ := semver.Normalize(v)
	return &rows.Version{
		RepoID: repoID, Name: kitPackage, Version: v, Normalized: n, SortKey: semver.Key(v), SHA1: sha1.Sum([]byte(seed + v)), //nolint:gosec
		Entry: []byte(`{"description":"` + seed + `"}`), State: rows.StateLive, PublishedAt: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
	}
}

// localPart is a local member's part of the kit's package as LocalDocument renders it.
func localPart(seed string, versions ...string) []byte {
	var x vdoc
	for _, v := range versions {
		r := localRow(0, v, seed)
		e, err := entryOf(r, "", nil, untrusted.DefaultLimits())
		if err != nil {
			panic(err)
		}
		x.Entries = append(x.Entries, ventry{Tier: formats.TierLocal, Version: v, Normalized: r.Normalized, Path: archivePath(kitPackage, v), Entry: e.AppendJSON(nil)})
	}
	doc, err := x.encode()
	if err != nil {
		panic(err)
	}
	return doc
}

// upstreamDoc is a remote member's stored document of the kit's package: the entries of the versions, unminified, with a filter member
// when filter is not "".
func upstreamDoc(filter string, versions ...string) []byte {
	entries := make([]string, len(versions))
	for i, v := range versions {
		entries[i] = kitEntry(v)
	}
	doc := `{"packages":{"` + kitPackage + `":[` + strings.Join(entries, ",") + `]}`
	if filter != "" {
		doc += `,"filter":` + filter
	}
	return []byte(doc + "}")
}

// docVersions are the versions a member's part, an upstream's document or a merged document lists, as written: a part and a merge are the
// adapter's JSON with its entries, an upstream's document and a served one Composer's.
func docVersions(doc []byte) []string {
	var x vdoc
	var probe map[string]json.RawMessage
	if json.Unmarshal(doc, &probe) != nil {
		return nil
	}
	if _, ok := probe["entries"]; ok && json.Unmarshal(doc, &x) == nil {
		out := make([]string, 0, len(x.Entries))
		for _, e := range x.Entries {
			out = append(out, e.Version)
		}
		return out
	}
	var out []string
	for _, e := range servedEntries(doc) {
		var v string
		raw, _ := e.Get(memberVersion)
		_ = json.Unmarshal(raw, &v)
		out = append(out, v)
	}
	return out
}

// servedEntries reads a Composer document of the kit's package, minified or not, as its entries.
func servedEntries(doc []byte) []minify.Entry {
	var top struct {
		Minified string                     `json:"minified"`
		Packages map[string]json.RawMessage `json:"packages"`
	}
	if json.Unmarshal(doc, &top) != nil {
		return nil
	}
	var out []minify.Entry
	_ = minify.ReadList(json.NewDecoder(bytes.NewReader(top.Packages[kitPackage])), top.Minified == minified,
		minify.Bounds{Versions: 100, EntryBytes: 1 << 20, Members: maxExpandedMembers, Bytes: maxExpandedBytes, Limits: untrusted.DefaultLimits()}, func(e minify.Entry) error {
			out = append(out, e)
			return nil
		})
	return out
}

// holdRemote stores that a remote member holds versions of the kit's package: its rows with the upstream's entries as they came.
func holdRemote(h *formattest.Host, m formats.RepoRef, versions []string) error {
	st, err := portOf(h.FormatData(ID))
	if err != nil {
		return err
	}
	for _, v := range versions {
		n, err := semver.Normalize(v)
		if err != nil {
			return err
		}
		archive := kitArchive(v)
		row := rows.Version{
			RepoID: m.ID, Name: kitPackage, Normalized: n, Version: v, SortKey: semver.Key(v), Entry: []byte(kitEntry(v)),
			SHA1: sha1.Sum(archive), //nolint:gosec // Composer's shasum
		}
		if err := st.PutRemoteVersion(context.Background(), nil, row); err != nil {
			return err
		}
	}
	return nil
}

// mergeFixture is check 5's fixture (R-COMPOSER-019): a document merged from a local member and a remote one, and from two remotes.
func mergeFixture() *formattest.MergeFixture {
	path := documentPath(kitPackage, false)
	return &formattest.MergeFixture{
		Cases: []formattest.MergeCase{
			{
				Name: "a local and a remote member", Path: path,
				Parts: []formats.MemberDocument{
					{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: localPart("local", "1.0.0", "1.1.0")},
					{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: upstreamDoc("", "1.1.0", "7.3.1")},
				},
				Sources: []string{vLocal.Name.String(), vRemote.Name.String()},
				Hidden:  "7.3.1",
			},
			{
				Name: "two remote members", Path: path,
				Parts: []formats.MemberDocument{
					{Member: vRemote, Tier: formats.TierRemote, Position: 0, Doc: upstreamDoc("", "1.0.0")},
					{Member: vMirror, Tier: formats.TierRemote, Position: 1, Doc: upstreamDoc("", "1.0.0", "2.0.0")},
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
		Hold: holdRemote,
	}
}

// TestR_COMPOSER_019_EachVersionComesFromTheFirstMemberThatHasIt: the merge by normalized version (R-COMPOSER-019, Q-COMPOSER-24,
// R-REPO-020). The parts come in any order and are taken by (tier, position): the local's 1.0.0 wins over the remote's v1.0.0, the same
// version; the mirror's stored 1.1.0 is in the cached tier and wins over the earlier remote's entry; an entry Quader cannot serve costs
// only its version; a version the mirror stored and its document no longer lists is held; a mirror the caller may not fill gives only what
// it stores. The entries are listed newest first, each dist relative to the repository on the member's path. Unit, parts of a few
// kilobytes.
func TestR_COMPOSER_019_EachVersionComesFromTheFirstMemberThatHasIt(t *testing.T) {
	h := formattest.NewHost(New(), hostOptions())
	ctx := context.Background()
	if err := holdRemote(h, vMirror, []string{"1.1.0", "0.9.0"}); err != nil {
		t.Fatal(err)
	}
	remote := upstreamDoc("", "v1.0.0", "1.1.0", "2.0.0", "3.0.0")
	// An entry whose version does not normalize: Quader leaves it out, and the merge goes on.
	remote = bytes.Replace(remote, []byte(`[`), []byte(`[{"name":"`+kitPackage+`","version":"not a version"},`), 1)
	parts := []formats.MemberDocument{
		{Member: vMirror, Tier: formats.TierRemote, Position: 2, Doc: upstreamDoc("", "1.1.0", "3.0.0", "4.0.0")},
		{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: remote},
		{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: localPart("local", "1.0.0")},
	}
	rq, err := h.NewRequest(ctx, http.MethodGet, documentPath(kitPackage, false), nil)
	if err != nil {
		t.Fatal(err)
	}
	merge := func(parts []formats.MemberDocument) (map[string]string, string) {
		t.Helper()
		res, err := New().Virtual().Merge(ctx, rq, formats.Path{Path: documentPath(kitPackage, false)}, parts)
		if err != nil || len(res.LeftOut) > 0 {
			t.Fatalf("Merge: %v, left out %v", err, res.LeftOut)
		}
		x, err := decodeVirtual(res.Doc)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		var order []string
		for _, e := range x.Entries {
			got[e.Version] = e.Member
			order = append(order, e.Version)
			if !strings.Contains(string(e.Entry), `"url":"`+e.Path+`"`) || strings.Contains(string(e.Entry), `"source"`) {
				t.Errorf("the entry of %s: %s, want its dist at %s and no source", e.Version, e.Entry, e.Path)
			}
		}
		return got, strings.Join(order, " ")
	}
	got, order := merge(parts)
	want := map[string]string{
		"1.0.0": vLocal.Name.String(), "2.0.0": vRemote.Name.String(), "3.0.0": vRemote.Name.String(),
		"1.1.0": vMirror.Name.String(), "4.0.0": vMirror.Name.String(), "0.9.0": vMirror.Name.String(),
	}
	if !equalMaps(got, want) || order != "4.0.0 3.0.0 2.0.0 1.1.0 1.0.0 0.9.0" {
		t.Errorf("the merge took %v in the order %s, want %v newest first", got, order, want)
	}
	// The mirror for a caller who may not fill it: its stored versions alone.
	parts[0].Restricted = true
	got, order = merge(parts)
	delete(want, "4.0.0")
	if !equalMaps(got, want) || order != "3.0.0 2.0.0 1.1.0 1.0.0 0.9.0" {
		t.Errorf("the merge for a caller who may not fill the mirror took %v in the order %s, want %v", got, order, want)
	}
}

func equalMaps(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// partsResolver answers the merge of a package's document from the parts the test gives, merged by the format's own adapter, as the core's
// merged-metadata cache answers it; a path without parts is the plan's 404.
type partsResolver struct {
	proceedResolver
	parts map[string][]formats.MemberDocument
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
	return &formats.Merged{Bytes: res.Doc, CacheStatus: "quader; fwd=miss"}, nil
}

// TestR_COMPOSER_019_R_COMPOSER_022_TheDocumentIsServedOnTheVirtualsAddress: the document a client reads of a merge (R-COMPOSER-019): each
// dist on the virtual repository's address with the member's path, the local's archive by version and the remote's below dist/, minified;
// the filter of the remote member whose entries it serves (R-COMPOSER-022), and none when the caller reads none of them; a package no
// member holds is 404, and so is a remote's archive the document does not name. Unit, parts of a few kilobytes.
func TestR_COMPOSER_019_R_COMPOSER_022_TheDocumentIsServedOnTheVirtualsAddress(t *testing.T) {
	ctx := context.Background()
	path := documentPath(kitPackage, false)
	mark := `{"malware":[{"package":"` + kitPackage + `","constraint":"<0.0.1","reason":"a mark"}]}`
	parts := []formats.MemberDocument{
		{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: localPart("local", "1.0.0")},
		{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: upstreamDoc(mark, "1.0.0", "2.0.0")},
	}
	serve := func(parts []formats.MemberDocument, p string) *formattest.Response {
		t.Helper()
		o := hostOptions()
		o.Class, o.Resolver = formats.Virtual, partsResolver{parts: map[string][]formats.MemberDocument{path: parts}}
		o.Members = []repository.Repository{vrepo(vLocal), vrepo(vRemote)}
		resp, err := formattest.NewHost(New(), o).Serve(ctx, http.MethodGet, p, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	resp := serve(parts, path)
	if resp.Code != http.StatusOK {
		t.Fatalf("the document: %d %s", resp.Code, resp.Body)
	}
	repo := formattest.DefaultBaseURL + "/api/composer/it/main/"
	dists := map[string]string{}
	for _, e := range servedEntries(resp.Body.Bytes()) {
		var v string
		var d dist
		raw, _ := e.Get(memberVersion)
		_ = json.Unmarshal(raw, &v)
		raw, _ = e.Get(memberDist)
		_ = json.Unmarshal(raw, &d)
		dists[v] = d.URL
	}
	want := map[string]string{"1.0.0": repo + "kit/core/1.0.0.zip", "2.0.0": repo + kitDist("2.0.0")}
	if !equalMaps(dists, want) {
		t.Errorf("the dists are %v, want %v", dists, want)
	}
	var top struct {
		Minified string          `json:"minified"`
		Filter   json.RawMessage `json:"filter"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &top); err != nil || top.Minified != minified || !bytes.Contains(top.Filter, []byte(`"a mark"`)) {
		t.Errorf("the document's minified %q and filter %s, want composer/2.0 and the remote's mark: %v", top.Minified, top.Filter, err)
	}
	// The remote for a caller who may not fill it, with nothing stored: the local's entry alone, and no filter.
	parts[1].Restricted = true
	resp = serve(parts, path)
	if strings.Contains(resp.Body.String(), `"filter"`) || strings.Contains(resp.Body.String(), "2.0.0") {
		t.Errorf("the document without the remote's entries: %s, want no filter and no 2.0.0", resp.Body)
	}
	if r := serve(parts, documentPath("kit/absent", false)); r.Code != http.StatusNotFound {
		t.Errorf("a package no member holds: %d %s, want 404", r.Code, r.Body)
	}
	parts[1].Restricted = false
	if r := serve(parts, distPath(kitPackage, false, "2.0.0", strings.Repeat("0a", 20), distZip)); r.Code != http.StatusNotFound {
		t.Errorf("an archive the document does not name: %d %s, want 404", r.Code, r.Body)
	}
}

// TestR_COMPOSER_022_TheFilterListsOfTheServedMembersAreJoined: the filter member of a merged document joins the lists of the members whose
// entries it serves, each list's entries in the members' order and an entry once; a member it serves no entry of adds nothing. Unit,
// bytes.
func TestR_COMPOSER_022_TheFilterListsOfTheServedMembersAreJoined(t *testing.T) {
	a := `{"malware":[{"package":"kit/core","constraint":"1.0.0"}]}`
	b := `{"malware":[{"package":"kit/core","constraint":"1.0.0"},{"package":"kit/core","constraint":"2.0.0"}],"other":[{"x":1}]}`
	c := `{"spam":[{"package":"kit/core"}]}`
	fs := []vfilter{{Member: "a", Filter: json.RawMessage(a)}, {Member: "b", Filter: json.RawMessage(b)}, {Member: "c", Filter: json.RawMessage(c)}}
	got := string(unionFilters(fs, map[string]bool{"a": true, "b": true}))
	want := `{"malware":[{"package":"kit/core","constraint":"1.0.0"},{"package":"kit/core","constraint":"2.0.0"}],"other":[{"x":1}]}`
	if got != want {
		t.Errorf("the union is %s, want %s", got, want)
	}
	if got := unionFilters(fs, map[string]bool{"d": true}); got != nil {
		t.Errorf("the union of no served member is %s, want none", got)
	}
}
