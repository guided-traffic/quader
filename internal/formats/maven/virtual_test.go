package maven

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/maven/metadata"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The members of the virtual repository of these tests: a local one, and two remotes after it.
var (
	vLocal  = vmemberRef(11, "maven-local", formats.Local)
	vRemote = vmemberRef(12, "maven-remote", formats.Remote)
	vMirror = vmemberRef(13, "maven-mirror", formats.Remote)
)

func vmemberRef(id int64, key string, class formats.Class) formats.RepoRef {
	return formats.RepoRef{ID: id, Name: qname.Repo{Project: "it", Key: key}, Class: class, Format: ID}
}

// The artifact of the merge fixture's cases and its document's path.
const (
	mergeArtifact = "org.acme:lib"
	mergeDocument = "org/acme/lib/maven-metadata.xml"
)

// localPart is a local member's part as LocalDocument renders it.
func localPart(versions ...string) []byte {
	d := vdoc{Versions: []vversion{}}
	for _, v := range versions {
		d.Versions = append(d.Versions, vversion{Version: v, Updated: t0})
	}
	b, err := json.Marshal(d)
	if err != nil {
		panic(err)
	}
	return b
}

// upstreamPart is a remote member's part: its upstream's document of the artifact.
func upstreamPart(versions ...string) []byte {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<metadata><groupId>org.acme</groupId><artifactId>lib</artifactId>")
	b.WriteString("<versioning><lastUpdated>20261213101500</lastUpdated><versions>")
	for _, v := range versions {
		b.WriteString("<version>" + v + "</version>")
	}
	b.WriteString("</versions></versioning></metadata>\n")
	return []byte(b.String())
}

// partVersions reads the versions of a member's part or of a merged document.
func partVersions(doc []byte) []string {
	var d vdoc
	if json.Unmarshal(doc, &d) == nil {
		out := make([]string, len(d.Versions))
		for i, v := range d.Versions {
			out[i] = v.Version
		}
		return out
	}
	up, err := metadata.Read(doc, New().documentLimits())
	if err != nil {
		return nil
	}
	return up.Versions
}

// mergeFixture is check 5's fixture (R-MVN-016): a local member with a remote one, two remote members.
func mergeFixture() *formattest.MergeFixture {
	return &formattest.MergeFixture{
		Cases: []formattest.MergeCase{
			{
				Name: "a local and a remote member", Path: mergeDocument,
				Parts: []formats.MemberDocument{
					{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: localPart("1.0", "1.1-SNAPSHOT")},
					{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: upstreamPart("0.9", "1.0", "1.2")},
				},
				Sources: []string{vLocal.Name.String(), vRemote.Name.String()},
				Hidden:  "1.2",
			},
			{
				Name: "two remote members", Path: mergeDocument,
				Parts: []formats.MemberDocument{
					{Member: vRemote, Tier: formats.TierRemote, Position: 0, Doc: upstreamPart("1.0")},
					{Member: vMirror, Tier: formats.TierRemote, Position: 1, Doc: upstreamPart("1.0", "2.0-SNAPSHOT", "1.1")},
				},
				Sources: []string{vRemote.Name.String(), vMirror.Name.String()},
			},
		},
		Versions: partVersions,
		VersionSource: func(merged []byte, v string) string {
			var d vdoc
			if json.Unmarshal(merged, &d) != nil {
				return ""
			}
			for _, x := range d.Versions {
				if x.Version == v {
					return x.Member
				}
			}
			return ""
		},
		// A remote member holds a version by its row, which its fill of a version's file writes (R-MVN-014). The kit's host keeps the rows
		// of one repository, which it answers for every member.
		Hold: func(h *formattest.Host, _ formats.RepoRef, versions []string) error {
			return h.Seed(context.Background(), func(w formats.PackageWriter) error {
				pkg, _, err := w.EnsureLocked(context.Background(), h.Ref(), mergeArtifact, mergeArtifact)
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
		},
	}
}

// TestR_MVN_016_AVersionComesFromTheFirstMemberThatHasIt: the merge of an artifact's document (R-MVN-016). The parts come in any order
// and are taken by (tier, position): 1.0 from the local member, 1.1 from the first remote, 1.2 from the second; the second remote,
// which the caller may not fill, gives only what it cached; the first remote takes releases only (R-MVN-005), so its 3.0-SNAPSHOT is
// not listed while the second's 2.0-SNAPSHOT is; a local member lists what it holds whatever the kind. A part that is no document
// leaves the member out, holding nothing. Unit, documents of a few hundred bytes.
func TestR_MVN_016_AVersionComesFromTheFirstMemberThatHasIt(t *testing.T) {
	o := hostOptions()
	o.Class = formats.Virtual
	for _, m := range []formats.RepoRef{vLocal, vRemote, vMirror} {
		r := repository.Repository{
			ID: strconv.FormatInt(m.ID, 10), Name: m.Name, Class: m.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1,
		}
		if m == vRemote {
			r.Config = []byte(`{"maven":{"versionPolicy":"releases"}}`)
		}
		o.Members = append(o.Members, r)
	}
	h := newHostOf(o)
	rq, err := h.NewRequest(context.Background(), http.MethodGet, mergeDocument, nil)
	if err != nil {
		t.Fatal(err)
	}
	merge := func(parts ...formats.MemberDocument) (vdoc, formats.MergeResult) {
		t.Helper()
		res, err := New().Virtual().Merge(context.Background(), rq, formats.Path{Path: mergeDocument}, parts)
		if err != nil {
			t.Fatal(err)
		}
		var d vdoc
		if err := json.Unmarshal(res.Doc, &d); err != nil {
			t.Fatal(err)
		}
		return d, res
	}
	d, res := merge(
		formats.MemberDocument{
			Member: vMirror, Tier: formats.TierRemote, Position: 2, Doc: upstreamPart("1.2", "1.3", "2.0-SNAPSHOT"),
			Restricted: true, CachedVersions: map[string]bool{"1.2": true, "2.0-SNAPSHOT": true},
		},
		formats.MemberDocument{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: upstreamPart("1.0", "1.1", "3.0-SNAPSHOT")},
		formats.MemberDocument{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: localPart("1.0", "1.5-SNAPSHOT")},
	)
	var got []string
	for _, v := range d.Versions {
		got = append(got, v.Version+"@"+v.Member)
	}
	want := []string{
		"1.0@" + vLocal.Name.String(), "1.1@" + vRemote.Name.String(), "1.2@" + vMirror.Name.String(),
		"1.5-SNAPSHOT@" + vLocal.Name.String(), "2.0-SNAPSHOT@" + vMirror.Name.String(),
	}
	if !slices.Equal(got, want) || len(res.LeftOut) != 0 {
		t.Errorf("the merge is %v, left out %v; want %v", got, res.LeftOut, want)
	}
	if u := d.Versions[1].Updated; !u.Equal(time.Date(2026, 12, 13, 10, 15, 0, 0, time.UTC)) {
		t.Errorf("a remote member's version is dated %v, want its upstream's lastUpdated", u)
	}

	d, res = merge(
		formats.MemberDocument{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: localPart("1.0")},
		formats.MemberDocument{Member: vMirror, Tier: formats.TierRemote, Position: 1, Doc: []byte("<html>no document</html>")},
	)
	if len(d.Versions) != 1 || len(res.LeftOut) != 1 || res.LeftOut[0].Member != vMirror || res.LeftOut[0].Held {
		t.Errorf("a part that is no document: %v, left out %v; want the local's 1.0 and the mirror left out holding nothing", d.Versions, res.LeftOut)
	}

	// The core counts a remote member's version as cached by its lead file (Q-MVN-38): the POM, of a release and of a snapshot's build,
	// and not the main JAR the fill hook reads as well.
	ra := remoteAdapter{}
	for p, want := range map[string]bool{
		"org/acme/lib/1.0/lib-1.0.pom": true, "org/acme/lib/3.0-SNAPSHOT/lib-3.0-20261213.101500-3.pom": true,
		"org/acme/lib/1.0/lib-1.0.jar": false, "org/acme/lib/3.0-SNAPSHOT/lib-3.0-20261213.101500-3.jar": false,
		"org/acme/lib/1.0/lib-1.0.pom.sha1": false,
	} {
		if !ra.InspectsFill(formats.Path{Path: p}) && want {
			t.Errorf("%s is no hooked artifact", p)
		}
		if got := ra.LeadsFill(formats.Path{Path: p}); got != want {
			t.Errorf("LeadsFill(%s) = %v, want %v", p, got, want)
		}
	}
}

// TestR_MVN_016_ALocalMembersPartIsWhatItHolds: LocalDocument renders a local member's part from its rows, each version once and dated
// by its newest file, whatever the caller may read; a member without a file of the artifact holds none, and a path below an artifact's
// level alone is no merged document. Unit, two releases of bytes.
func TestR_MVN_016_ALocalMembersPartIsWhatItHolds(t *testing.T) {
	h := newHost()
	for _, step := range []func(*formattest.Host) error{release("org.acme", "lib", "1.0"), release("org.acme", "lib", "2.0")} {
		if err := step(h); err != nil {
			t.Fatal(err)
		}
	}
	va := New().Virtual()
	rq, err := h.NewRequest(context.Background(), http.MethodGet, mergeDocument, nil)
	if err != nil {
		t.Fatal(err)
	}
	doc, _, ok, err := va.LocalDocument(context.Background(), rq, h.Ref(), formats.Path{Path: mergeDocument}, mergeArtifact)
	if err != nil || !ok {
		t.Fatalf("LocalDocument: %v, ok %v", err, ok)
	}
	if got := partVersions(doc); !slices.Equal(got, []string{"1.0", "2.0"}) {
		t.Errorf("the part lists %v, want 1.0 2.0", got)
	}
	_, _, ok, err = va.LocalDocument(context.Background(), rq, h.Ref(), formats.Path{Path: "org/acme/other/maven-metadata.xml"}, "org.acme:other")
	if err != nil || ok {
		t.Errorf("an artifact the member does not hold: ok %v, %v", ok, err)
	}
	if va.Strategy(formats.Path{Path: "org/maven-metadata.xml"}) != formats.FirstMatch ||
		va.Strategy(formats.Path{Path: mergeDocument}) != formats.Merge {
		t.Error("only an artifact's document is merged by the core")
	}
	if got := va.ArtifactPrefix(mergeArtifact); got != "org/acme/lib/" {
		t.Errorf("ArtifactPrefix is %q", got)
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

// TestR_REPO_065_WhatAProbeOfMavenIsThroughAVirtualRepository: through a virtual repository a file is the engine's walk of the tiers, and
// a HEAD of a version's file tells the host of a probe of its version with its POM on the virtual repository, whose member that serves it
// the host finds (Q-REPO-367); a GET tells none. Unit, no bytes.
func TestR_REPO_065_WhatAProbeOfMavenIsThroughAVirtualRepository(t *testing.T) {
	up := &formattest.MemRemote{}
	walk := &tiers{}
	o := hostOptions()
	o.Class, o.RepoKey, o.Resolver, o.Remote = formats.Virtual, "maven-all", walk, up
	h := newHostOf(o)
	jar, pom := "org/acme/lib/1.0/lib-1.0.jar", "org/acme/lib/1.0/lib-1.0.pom"
	for _, c := range []struct{ method, path string }{{http.MethodGet, jar}, {http.MethodHead, jar}} {
		resp, err := h.Serve(context.Background(), c.method, c.path, nil, false)
		if err != nil || resp.Code != http.StatusOK {
			t.Fatalf("%s %s: %v %v", c.method, c.path, resp, err)
		}
	}
	if !slices.Equal(walk.told, []string{jar, jar}) {
		t.Errorf("the tiers were asked for %v", walk.told)
	}
	got, on := up.ProbesSeen(), up.ProbedOnSeen()
	if len(got) != 1 || got[0].Name != mergeArtifact || got[0].Version != "1.0" || !slices.Equal(got[0].Files, []formats.Path{{Path: pom}}) {
		t.Fatalf("probes %+v, want one of %s 1.0 with its POM", got, mergeArtifact)
	}
	if len(on) != 1 || on[0].Name.Key != "maven-all" || on[0].Class != formats.Virtual {
		t.Errorf("the probe was told on %+v, want the virtual repository", on)
	}
}

// planned is the plan of a virtual repository of a local and a remote member the caller may fill, and an artifact's level no member
// holds: what a group's document asks of the core.
type planned struct{ proceedResolver }

func (planned) Plan(context.Context, *formats.Request, formats.Path, formats.PathInfo) (*formats.VirtualPlan, error) {
	return &formats.VirtualPlan{Admitted: true, Members: []formats.PlannedMember{
		{Member: vLocal, Tier: formats.TierLocal, Position: 0}, {Member: vRemote, Tier: formats.TierRemote, Position: 1, MayFill: true},
	}}, nil
}

func (planned) Metadata(context.Context, *formats.Request, formats.Path, formats.PathInfo, string) (*formats.Merged, error) {
	return nil, notFound()
}

// failingUpstream is a remote member whose upstream fails every document, or answers none.
type failingUpstream struct {
	*formattest.MemRemote
	fail bool
}

func (u *failingUpstream) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, v string) (*formats.RemoteDocument, error) {
	if u.fail {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "the upstream answered 502")
	}
	return u.MemRemote.Metadata(ctx, rq, p, v)
}

// TestR_MVN_016_AGroupsDocumentSaysThatAMemberIsMissing: through a virtual repository a group's document lists the local member's plugin;
// while the remote member's upstream fails it is answered with the core's partial mark, so neither a client nor a cache in front of it
// takes the list as whole, and while the upstream answers it carries none (R-MVN-016, R-REPO-020, Q-MVN-37). Unit over the twin; one
// plugin of a few hundred bytes; milliseconds.
func TestR_MVN_016_AGroupsDocumentSaysThatAMemberIsMissing(t *testing.T) {
	up := &failingUpstream{MemRemote: &formattest.MemRemote{}}
	o := hostOptions()
	// The twin keeps the rows of the Host's repository: the local member's, whose plugin is seeded through it.
	o.Class, o.Resolver, o.Remote, o.RepoID = formats.Virtual, planned{}, up, vLocal.ID
	for _, m := range []formats.RepoRef{vLocal, vRemote} {
		o.Members = append(o.Members, repository.Repository{
			ID: strconv.FormatInt(m.ID, 10), Name: m.Name, Class: m.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1,
		})
	}
	h := newHostOf(o)
	if err := plugin("org.acme", "acme-maven-plugin", "1.0", "acme")(h); err != nil {
		t.Fatal(err)
	}
	for _, fail := range []bool{true, false} {
		up.fail = fail
		r, err := get(h, "org/acme/maven-metadata.xml")
		if err != nil || r.Code != http.StatusOK || !strings.Contains(r.Body.String(), "<prefix>acme</prefix>") {
			t.Fatalf("upstream failing %v: %v %d %s", fail, err, r.Code, r.Body.String())
		}
		if got := r.Header().Get("Cache-Status"); (got == statusPartial) != fail {
			t.Errorf("upstream failing %v: Cache-Status %q", fail, got)
		}
	}
}
