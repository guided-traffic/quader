package cargo

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/cargotest"
	"github.com/guided-traffic/quader/internal/formats/cargo/index"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The members of the virtual repository of these tests: a local one, and two remotes after it.
var (
	vLocal  = vmember(11, "cargo-local", formats.Local)
	vRemote = vmember(12, "cargo-remote", formats.Remote)
	vMirror = vmember(13, "cargo-mirror", formats.Remote)
	vSecond = vmember(14, "cargo-second", formats.Local)
)

func vmember(id int64, key string, class formats.Class) formats.RepoRef {
	return formats.RepoRef{ID: id, Name: qname.Repo{Project: "it", Key: key}, Class: class, Format: ID}
}

func vrepo(m formats.RepoRef) repository.Repository {
	return repository.Repository{ID: strconv.FormatInt(m.ID, 10), Name: m.Name, Class: m.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1}
}

// vcrate is a .crate of a crate version whose bytes, and so whose cksum, differ by seed: the same version in two members is two files
// unless their seeds agree.
func vcrate(name, version, seed string) []byte {
	return []byte(seed + " " + name + "@" + version)
}

// upstreamFile is a remote member's stored index file: one line per version, each with the cksum of its seed's .crate.
func upstreamFile(name, seed string, versions ...string) []byte {
	var b []byte
	for _, v := range versions {
		b = append(b, cargotest.Line(name, v, vcrate(name, v, seed), false)...)
	}
	return b
}

// localPart is a local member's part as LocalDocument renders it.
func localPart(name, seed string, versions ...string) []byte {
	var x vindex
	for _, v := range versions {
		x.Lines = append(x.Lines, vline{Name: name, Vers: v, Line: string(cargotest.Line(name, v, vcrate(name, v, seed), false))})
	}
	doc, err := x.encode()
	if err != nil {
		panic(err)
	}
	return doc
}

// docVersions are the versions a member's part or a merged document lists, as published: a local's part and the merge are the adapter's
// JSON with its lines, an upstream's file and a served index file are Cargo's lines (one of which is a JSON object of its own).
func docVersions(doc []byte) []string {
	var out []string
	var x vindex
	if json.Unmarshal(doc, &x) == nil && x.Lines != nil {
		for _, l := range x.Lines {
			out = append(out, l.Vers)
		}
		return out
	}
	for raw := range bytes.Lines(doc) {
		if l, err := index.ParseLine(bytes.TrimSpace(raw)); err == nil {
			out = append(out, l.Vers)
		}
	}
	return out
}

// mergeFixture is check 5's fixture (R-CARGO-019): an index file merged from a local member and a remote one, and from two remotes.
func mergeFixture() *formattest.MergeFixture {
	return &formattest.MergeFixture{
		Cases: []formattest.MergeCase{
			{
				Name: "a local and a remote member", Path: "ac/me/acme",
				Parts: []formats.MemberDocument{
					{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: localPart("acme", "local", "1.0.0", "1.1.0")},
					{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: upstreamFile("acme", "remote", "1.1.0", "2.0.0")},
				},
				Sources: []string{vLocal.Name.String(), vRemote.Name.String()},
				Hidden:  "2.0.0",
			},
			{
				Name: "two remote members", Path: "ac/me/acme",
				Parts: []formats.MemberDocument{
					{Member: vRemote, Tier: formats.TierRemote, Position: 0, Doc: upstreamFile("acme", "remote", "1.0.0")},
					{Member: vMirror, Tier: formats.TierRemote, Position: 1, Doc: upstreamFile("acme", "mirror", "1.0.0", "2.0.0")},
				},
				Sources: []string{vRemote.Name.String(), vMirror.Name.String()},
			},
		},
		Versions: docVersions,
		VersionSource: func(merged []byte, version string) string {
			var x vindex
			if json.Unmarshal(merged, &x) != nil {
				return ""
			}
			for _, l := range x.Lines {
				if l.Vers == version {
					return l.Member
				}
			}
			return ""
		},
		// A remote member holds a cached .crate of each version: its cargo_versions row with the line.
		Hold: func(h *formattest.Host, m formats.RepoRef, versions []string) error {
			st, err := portOf(h.FormatData(ID))
			if err != nil {
				return err
			}
			for _, v := range versions {
				line := cargotest.Line("acme", v, vcrate("acme", v, "held"), false)
				row := rows.Version{RepoID: m.ID, Canonical: "acme", Name: "acme", VersionCanon: semver.Canon(v), Version: v, Line: line, Facts: []byte(`{}`)}
				if err := st.PutVersion(context.Background(), nil, row); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

// mergedLines reads a merged index file.
func mergedLines(t *testing.T, doc []byte) []vline {
	t.Helper()
	x, err := decodeIndex(doc)
	if err != nil {
		t.Fatal(err)
	}
	return x.Lines
}

// TestR_CARGO_019_EachVersionComesFromTheFirstMemberThatHasIt: the merge by version (R-CARGO-019, R-REPO-020). The parts come in any
// order and are taken by (tier, position): the local's 1.0.0 wins over the remote's 1.0.0+build.1, the same version; a remote's stored
// 1.1.0 is in the cached tier and wins over the earlier remote's line; a remote's line Quader cannot read costs only its version; a
// version the remote holds and its file no longer lists is appended; a remote the caller may not fill gives only what it stores. The
// lines keep the members' order. Unit, parts of a few hundred bytes.
func TestR_CARGO_019_EachVersionComesFromTheFirstMemberThatHasIt(t *testing.T) {
	h := formattest.NewHost(New(), hostOptions())
	ctx := context.Background()
	st, err := portOf(h.FormatData(ID))
	if err != nil {
		t.Fatal(err)
	}
	// The mirror stores 1.1.0, which its file lists, and 0.9.0, which its file no longer lists.
	for _, v := range []string{"1.1.0", "0.9.0"} {
		line := cargotest.Line("acme", v, vcrate("acme", v, "mirror"), false)
		row := rows.Version{RepoID: vMirror.ID, Canonical: "acme", Name: "acme", VersionCanon: v, Version: v, Line: line, Facts: []byte(`{}`)}
		if err := st.PutVersion(ctx, nil, row); err != nil {
			t.Fatal(err)
		}
	}
	remote := append(upstreamFile("acme", "remote", "1.0.0+build.1", "1.1.0"), []byte(`{"name":"acme","vers":"1.5.0","cksum":"x"}`+"\n")...)
	remote = append(remote, upstreamFile("acme", "remote", "2.0.0", "3.0.0")...)
	parts := []formats.MemberDocument{
		{Member: vMirror, Tier: formats.TierRemote, Position: 2, Doc: upstreamFile("acme", "mirror", "1.1.0", "3.0.0", "4.0.0")},
		{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: remote},
		{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: localPart("acme", "local", "1.0.0")},
	}
	rq, err := h.NewRequest(ctx, http.MethodGet, "ac/me/acme", nil)
	if err != nil {
		t.Fatal(err)
	}
	merge := func(parts []formats.MemberDocument) map[string]string {
		t.Helper()
		res, err := New().Virtual().Merge(ctx, rq, formats.Path{Path: "ac/me/acme"}, parts)
		if err != nil || len(res.LeftOut) > 0 {
			t.Fatalf("Merge: %v, left out %v", err, res.LeftOut)
		}
		got := map[string]string{}
		var order []string
		for _, l := range mergedLines(t, res.Doc) {
			got[l.Vers] = l.Member
			order = append(order, l.Vers)
		}
		got["order"] = strings.Join(order, " ")
		return got
	}
	got := merge(parts)
	want := map[string]string{
		"1.0.0": vLocal.Name.String(), "2.0.0": vRemote.Name.String(), "3.0.0": vRemote.Name.String(),
		"1.1.0": vMirror.Name.String(), "4.0.0": vMirror.Name.String(), "0.9.0": vMirror.Name.String(),
		"order": "1.0.0 2.0.0 3.0.0 1.1.0 4.0.0 0.9.0",
	}
	if !equalMaps(got, want) {
		t.Errorf("the merge took %v, want %v", got, want)
	}
	// The mirror for a caller who may not fill it: its stored versions alone.
	parts[0].Restricted = true
	got = merge(parts)
	want = map[string]string{
		"1.0.0": vLocal.Name.String(), "2.0.0": vRemote.Name.String(), "3.0.0": vRemote.Name.String(),
		"1.1.0": vMirror.Name.String(), "0.9.0": vMirror.Name.String(), "order": "1.0.0 2.0.0 3.0.0 1.1.0 0.9.0",
	}
	if !equalMaps(got, want) {
		t.Errorf("the merge for a caller who may not fill the mirror took %v, want %v", got, want)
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

// spellingResolver answers the merge of each index file from the parts the test gives that path, merged by the format's own adapter, as
// the core's merged-metadata cache answers it; a path without parts is the plan's 404.
type spellingResolver struct {
	proceedResolver
	parts map[string][]formats.MemberDocument
	asked *[]string
}

func (r spellingResolver) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, _ formats.PathInfo, _ string) (*formats.Merged, error) {
	*r.asked = append(*r.asked, p.Path)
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

// TestR_CARGO_019_TheFirstMembersSpellingIsTheCrates: a crate the local member holds as acme-core and the remote after it as acme_core is
// acme-core through the virtual repository (Q-CARGO-54): its index file lists the local's lines, and acme_core's is 404, which sends Cargo
// to the other spelling; without the local's crate the remote's spelling is served. Two spellings of one index file, which differ in
// case, are the first member's alone (R-CARGO-019). A name without - or _ asks one merge. Unit, two
// members' parts of a few hundred bytes.
func TestR_CARGO_019_TheFirstMembersSpellingIsTheCrates(t *testing.T) {
	ctx := context.Background()
	remote := formats.MemberDocument{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: upstreamFile("acme_core", "remote", "9.9.9")}
	local := formats.MemberDocument{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: localPart("acme-core", "local", "1.0.0")}
	serve := func(parts map[string][]formats.MemberDocument, p string) (*formattest.Response, []string) {
		t.Helper()
		var asked []string
		o := hostOptions()
		o.Class, o.Resolver = formats.Virtual, spellingResolver{parts: parts, asked: &asked}
		o.Members = []repository.Repository{vrepo(vLocal), vrepo(vRemote)}
		resp, err := formattest.NewHost(New(), o).Serve(ctx, http.MethodGet, p, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		return resp, asked
	}
	both := map[string][]formats.MemberDocument{"ac/me/acme-core": {local}, "ac/me/acme_core": {remote}}
	if resp, asked := serve(both, "ac/me/acme_core"); resp.Code != http.StatusNotFound {
		t.Errorf("the remote's spelling, which the local member holds in another: %d %s, want 404", resp.Code, resp.Body)
	} else if !slices.Equal(asked, []string{"ac/me/acme_core", "ac/me/acme-core"}) {
		t.Errorf("the merges asked %v, want the spelling asked and the other", asked)
	}
	resp, _ := serve(both, "ac/me/acme-core")
	if got := docVersions(resp.Body.Bytes()); resp.Code != http.StatusOK || !slices.Equal(got, []string{"1.0.0"}) {
		t.Errorf("the local's spelling: %d %v, want 200 with the local's 1.0.0 alone", resp.Code, got)
	}
	resp, _ = serve(map[string][]formats.MemberDocument{"ac/me/acme_core": {remote}}, "ac/me/acme_core")
	if got := docVersions(resp.Body.Bytes()); resp.Code != http.StatusOK || !slices.Equal(got, []string{"9.9.9"}) {
		t.Errorf("the remote's spelling without the local's crate: %d %v, want 200 with 9.9.9", resp.Code, got)
	}
	// Two spellings of one index file, Acme_Core and acme_core: the first member's alone.
	h := formattest.NewHost(New(), hostOptions())
	rq, err := h.NewRequest(ctx, http.MethodGet, "ac/me/acme_core", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := New().Virtual().Merge(ctx, rq, formats.Path{Path: "ac/me/acme_core"}, []formats.MemberDocument{
		{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: upstreamFile("acme_core", "remote", "1.0.0", "2.0.0")},
		{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: localPart("Acme_Core", "local", "1.0.0")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := mergedLines(t, res.Doc); len(got) != 1 || got[0].Name != "Acme_Core" {
		t.Errorf("the merge of Acme_Core and acme_core is %+v, want the local's Acme_Core 1.0.0 alone", got)
	}
	one := formats.MemberDocument{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: localPart("acme", "local", "1.0.0")}
	if _, asked := serve(map[string][]formats.MemberDocument{names.IndexPath("acme"): {one}}, names.IndexPath("acme")); len(asked) != 1 {
		t.Errorf("a name of one spelling asked the merges %v, want one", asked)
	}
}
