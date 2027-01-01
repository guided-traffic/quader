package gomod

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The members of the virtual repository of these tests: a local one, and two remotes after it.
var (
	vLocal  = vmemberRef(11, "go-local", formats.Local)
	vRemote = vmemberRef(12, "go-remote", formats.Remote)
	vMirror = vmemberRef(13, "go-mirror", formats.Remote)
)

func vmemberRef(id int64, key string, class formats.Class) formats.RepoRef {
	return formats.RepoRef{ID: id, Name: qname.Repo{Project: "it", Key: key}, Class: class, Format: ID}
}

// localList is a local member's part as LocalDocument renders it.
func localList(versions ...string) []byte {
	l := vlist{}
	for _, v := range versions {
		l.Versions = append(l.Versions, vversion{Version: v})
	}
	b, err := json.Marshal(l)
	if err != nil {
		panic(err)
	}
	return b
}

// upstreamList is a remote member's stored list as an upstream sends it: a version per line, some with a time.
func upstreamList(versions ...string) []byte {
	var b strings.Builder
	for i, v := range versions {
		b.WriteString(v)
		if i%2 == 1 {
			b.WriteString(" 2026-12-13T10:15:00Z")
		}
		b.WriteByte('\n')
	}
	return []byte(b.String())
}

// docVersions reads the versions of a member's part or of a merged list.
func docVersions(doc []byte) []string {
	var l vlist
	if json.Unmarshal(doc, &l) == nil {
		out := make([]string, len(l.Versions))
		for i, v := range l.Versions {
			out[i] = v.Version
		}
		return out
	}
	return listed(doc, mergeModule)
}

// mergeModule is the module of the merge fixture's cases.
const mergeModule = "git.example.com/acme/lib"

// mergeFixture is check 5's fixture (R-GO-015): a local member with a remote one, two remote members.
func mergeFixture() *formattest.MergeFixture {
	list := mergeModule + "/@v/list"
	return &formattest.MergeFixture{
		Cases: []formattest.MergeCase{
			{
				Name: "a local and a remote member", Path: list,
				Parts: []formats.MemberDocument{
					{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: localList("v1.0.0", "v1.1.0-rc.1")},
					{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: upstreamList("v0.9.0", "v1.0.0", "v1.2.0")},
				},
				Sources: []string{vLocal.Name.String(), vRemote.Name.String()},
				// Check 35: the merged list and the latest version chosen from it, with the newest version hidden; @latest answers the
				// .info of a member that holds the version, so the seed stores the rows the kit's host answers for every member.
				Hidden:    "v1.2.0",
				Documents: []string{mergeModule + "/@latest"},
				Seed: func(h *formattest.Host) error {
					return holdRows(h, "v1.0.0", "v1.1.0-rc.1", "v1.2.0")
				},
			},
			{
				Name: "two remote members", Path: list,
				Parts: []formats.MemberDocument{
					{Member: vRemote, Tier: formats.TierRemote, Position: 0, Doc: upstreamList("v1.0.0")},
					{Member: vMirror, Tier: formats.TierRemote, Position: 1, Doc: upstreamList("v1.0.0", "v2.0.0+incompatible", "v1.1.0")},
				},
				Sources: []string{vRemote.Name.String(), vMirror.Name.String()},
			},
		},
		Versions: docVersions,
		VersionSource: func(merged []byte, v string) string {
			var l vlist
			if json.Unmarshal(merged, &l) != nil {
				return ""
			}
			for _, x := range l.Versions {
				if x.Version == v {
					return x.Member
				}
			}
			return ""
		},
		// A remote member holds a version by its row, which its fill of a .mod or a .zip writes (R-GO-010). The kit's host keeps the rows
		// of one repository, which it answers for every member.
		Hold: func(h *formattest.Host, _ formats.RepoRef, versions []string) error { return holdRows(h, versions...) },
	}
}

// holdRows stores rows of the merge fixture's module at the versions in the host's repository.
func holdRows(h *formattest.Host, versions ...string) error {
	return h.Seed(context.Background(), func(w formats.PackageWriter) error {
		pkg, _, err := w.EnsureLocked(context.Background(), h.Ref(), mergeModule, mergeModule)
		if err != nil {
			return err
		}
		for _, v := range versions {
			if _, err := w.InsertVersion(context.Background(), pkg, formats.NewVersion{Version: v, DisplayVersion: v}); err != nil {
				return err
			}
		}
		return nil
	})
}

// TestR_GO_015_AVersionComesFromTheFirstMemberThatHasIt: the merge of a module's list (Q-GO-16). The parts come in any order and are taken
// by (tier, position): v1.0.0 from the local member, v1.1.0 from the first remote, v1.2.0 from the second, whose upstream lists it
// twice; a pseudo-version the local member holds is kept for @latest; the second remote, which the caller may not fill, gives only
// what it cached; a line that is no version of the module is passed over. A remote member's list that knows the module but names no
// version the caller may take still says so (Q-GO-36), and a part that is no list leaves the member out. Unit, lists of a few lines.
func TestR_GO_015_AVersionComesFromTheFirstMemberThatHasIt(t *testing.T) {
	o := hostOptions()
	o.Class = formats.Virtual
	h := formattest.NewHost(New(), o)
	rq, err := h.NewRequest(context.Background(), http.MethodGet, mergeModule+"/@v/list", nil)
	if err != nil {
		t.Fatal(err)
	}
	merge := func(parts ...formats.MemberDocument) (vlist, formats.MergeResult) {
		t.Helper()
		res, err := New().Virtual().Merge(context.Background(), rq, formats.Path{Path: mergeModule + "/@v/list"}, parts)
		if err != nil {
			t.Fatal(err)
		}
		var l vlist
		if err := json.Unmarshal(res.Doc, &l); err != nil {
			t.Fatal(err)
		}
		return l, res
	}
	pseudo := "v1.0.1-0.20261213101500-0123456789ab"
	l, res := merge(
		formats.MemberDocument{
			Member: vMirror, Tier: formats.TierRemote, Position: 2, Doc: upstreamList("v1.2.0", "v1.2.0", "v1.3.0", "1.4.0", "v2.0.0"),
			Restricted: true, CachedVersions: map[string]bool{"v1.2.0": true},
		},
		formats.MemberDocument{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: upstreamList("v1.0.0", "v1.1.0")},
		formats.MemberDocument{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: localList("v1.0.0", pseudo)},
	)
	var got []string
	for _, v := range l.Versions {
		got = append(got, v.Version+"@"+v.Member)
	}
	want := []string{
		"v1.0.0@" + vLocal.Name.String(), pseudo + "@" + vLocal.Name.String(), "v1.1.0@" + vRemote.Name.String(),
		"v1.2.0@" + vMirror.Name.String(),
	}
	if !slices.Equal(got, want) || !l.Known || len(res.LeftOut) != 0 {
		t.Errorf("the merge is %v known %v left out %v, want %v known", got, l.Known, res.LeftOut, want)
	}

	l, _ = merge(
		formats.MemberDocument{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: localList("v1.0.0")},
		formats.MemberDocument{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: []byte{}},
	)
	if !l.Known {
		t.Error("a remote member whose upstream knows the module with an empty list does not say so")
	}
	l, _ = merge(formats.MemberDocument{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: localList("v1.0.0")},
		formats.MemberDocument{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: upstreamList("v1.1.0"), Restricted: true})
	if l.Known || len(l.Versions) != 1 {
		t.Errorf("a remote member the caller may not fill and that cached nothing gave %v, known %v", l.Versions, l.Known)
	}
	_, res = merge(formats.MemberDocument{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: []byte("v1.0.0\x00\n")})
	if len(res.LeftOut) != 1 || res.LeftOut[0].Member != vRemote || res.LeftOut[0].Held {
		t.Errorf("a part that is no list: left out %v, want the remote member holding nothing", res.LeftOut)
	}
}

// tiers is the engine's walk of the tiers as a virtual repository's file meets it: every path is served, and recorded.
type tiers struct {
	formattest.Resolver
	told []string
}

func (v *tiers) Artifact(_ context.Context, _ *formats.Request, p formats.Path, _ formats.PathInfo, w http.ResponseWriter) error {
	v.told = append(v.told, p.Path)
	w.WriteHeader(http.StatusOK)
	return nil
}

// TestR_REPO_065_WhatAProbeOfGoIsThroughAVirtualRepository: through a virtual repository a .mod and a .zip are the engine's walk of the
// tiers, and a HEAD of a zip tells the host of a probe of its version with its .mod and zip on the virtual repository, whose member that
// serves it the host finds (Q-REPO-367); a GET and a HEAD of a .mod tell none. Unit tier, the kit's in-memory host, no bytes.
func TestR_REPO_065_WhatAProbeOfGoIsThroughAVirtualRepository(t *testing.T) {
	up := &formattest.MemRemote{}
	walk := &tiers{}
	o := hostOptions()
	o.Class, o.RepoKey, o.Resolver, o.Remote = formats.Virtual, "go-all", walk, up
	h := formattest.NewHost(New(), o)
	zip, _ := ZipPath(mergeModule, "v1.0.0")
	mod, _ := ModPath(mergeModule, "v1.0.0")
	for _, c := range []struct{ method, path string }{{http.MethodGet, zip}, {http.MethodHead, mod}, {http.MethodHead, zip}} {
		resp, err := h.Serve(context.Background(), c.method, c.path, nil, false)
		if err != nil || resp.Code != http.StatusOK {
			t.Fatalf("%s %s: %v %v", c.method, c.path, resp, err)
		}
	}
	if !slices.Equal(walk.told, []string{zip, mod, zip}) {
		t.Errorf("the tiers were asked for %v", walk.told)
	}
	got, on := up.ProbesSeen(), up.ProbedOnSeen()
	want := []formats.Path{{Path: mod}, {Path: zip}}
	if len(got) != 1 || got[0].Name != mergeModule || got[0].Version != "v1.0.0" || !slices.Equal(got[0].Files, want) {
		t.Fatalf("probes %+v, want one of %s v1.0.0 with %v", got, mergeModule, want)
	}
	if len(on) != 1 || on[0].Name.Key != "go-all" || on[0].Class != formats.Virtual {
		t.Errorf("the probe was told on %+v, want the virtual repository", on)
	}
}

// planned is the resolver of a virtual repository over a local member and a remote one, whose merge is of the parts given.
type planned struct {
	formattest.Claimed
	parts []formats.MemberDocument
}

func (p planned) Metadata(ctx context.Context, rq *formats.Request, cp formats.Path, _ formats.PathInfo, _ string) (*formats.Merged, error) {
	res, err := New().Virtual().Merge(ctx, rq, cp, p.parts)
	return &formats.Merged{Bytes: res.Doc}, err
}

func (planned) Resolved(*formats.Request, formats.ResolutionSource) {}

// TestR_GO_015_ACopiedPseudoVersionIsNotTheLatest: @latest of a module without releases is the remote member's answer where only a copy
// offers the pseudo-version the merged list holds, and the copy's where no remote member answers one; an own pseudo-version and a copied
// release count as they did. The mark is the version row's. Unit, the kit's host, lists of two lines.
func TestR_GO_015_ACopiedPseudoVersionIsNotTheLatest(t *testing.T) {
	older, newer := "v0.0.0-20261101101500-0123456789ab", "v0.0.0-20261213101500-ba9876543210"
	for _, c := range []struct {
		name, held string
		copied     bool
		latest     string // the upstream's, "" for none
		want       string
	}{
		{"a copied pseudo-version", older, true, newer, newer},
		{"a copied pseudo-version, the upstream answers none", older, true, "", older},
		{"an own pseudo-version", older, false, newer, older},
		{"a copied release", "v1.0.0", true, newer, "v1.0.0"},
	} {
		o := hostOptions()
		o.Class, o.RepoKey, o.Members = formats.Virtual, "go-all", []repository.Repository{
			{ID: "11", Name: vLocal.Name, Class: formats.Local, Format: string(ID), Lifecycle: repository.Active, Version: 1},
			{ID: "12", Name: vRemote.Name, Class: formats.Remote, Format: string(ID), Lifecycle: repository.Active, Version: 1},
		}
		up := &formattest.MemRemote{Docs: map[string][]byte{}}
		if c.latest != "" {
			up.Docs[mergeModule+"/@latest"] = kitInfo(c.latest)
		}
		res := &planned{Claimed: formattest.Claimed{Prefix: "-", Planned: []formats.PlannedMember{
			{Member: vLocal, Tier: formats.TierLocal}, {Member: vRemote, Tier: formats.TierRemote, Position: 1, MayFill: true},
		}}}
		o.Remote, o.Resolver = up, res
		h := formattest.NewHost(New(), o)
		if err := holdRows(h, c.held); err != nil {
			t.Fatal(err)
		}
		if c.copied {
			h.MarkUpstream()
		}
		list := mergeModule + "/@v/list"
		rq, err := h.NewRequest(t.Context(), http.MethodGet, list, nil)
		if err != nil {
			t.Fatal(err)
		}
		doc, _, found, err := New().Virtual().LocalDocument(t.Context(), rq, vLocal, formats.Path{Path: list}, "")
		if err != nil || !found {
			t.Fatalf("%s: the local part: %v %v", c.name, found, err)
		}
		res.parts = []formats.MemberDocument{{Member: vLocal, Tier: formats.TierLocal, Doc: doc}}
		resp, err := h.Serve(t.Context(), http.MethodGet, mergeModule+"/@latest", nil, false)
		if err != nil || resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), `"`+c.want+`"`) {
			t.Errorf("%s: %v %v, want %s", c.name, err, resp, c.want)
		}
	}
}
