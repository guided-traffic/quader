package maven

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/maven/archetypes"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
	"github.com/guided-traffic/quader/internal/repository"
)

// catalogueOf is an upstream's catalogue over "group:artifact:version" entries, each described by the word from and with an element Quader
// does not know.
func catalogueOf(from string, entries ...string) []byte {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<archetype-catalog xmlns=\"http://maven.apache.org/plugins/maven-archetype-plugin/archetype-catalog/1.0.0\">\n<archetypes>\n")
	for _, e := range entries {
		c := strings.SplitN(e, ":", 3)
		b.WriteString("<archetype><groupId>" + c[0] + "</groupId><artifactId>" + c[1] + "</artifactId><version>" + c[2] +
			"</version><other>unknown</other><description>" + from + "</description></archetype>\n")
	}
	b.WriteString("</archetypes>\n</archetype-catalog>\n")
	return []byte(b.String())
}

// holdArchetypes stores the rows of archetypes' JARs a repository holds, without their versions.
func holdArchetypes(h *formattest.Host, repo formats.RepoRef, entries ...string) error {
	for _, e := range entries {
		c := strings.SplitN(e, ":", 3)
		if err := twinOf(h).PutFile(context.Background(), nil, rows.File{
			RepoID: repo.ID, Path: folderOf(c[0], c[1], c[2]) + "/" + c[1] + "-" + c[2] + ".jar",
			GroupID: c[0], ArtifactID: c[1], Version: c[2], Extension: "jar", Archetype: true,
		}); err != nil {
			return err
		}
	}
	return nil
}

// TestR_MVN_4900_ARemoteListsWhatItsCallerCanFetch: a remote answers its upstream's catalogue as coordinates and description, in the
// upstream's order, without an entry whose coordinates name no file, and without what the same caller's request for the POM is refused: the
// kind of version the repository does not take, a name a claim keeps away, a version its delivery rules block, one the endpoint does
// not expose, one the caller may not read. Unit over the fake upstream; six entries; milliseconds.
func TestR_MVN_4900_ARemoteListsWhatItsCallerCanFetch(t *testing.T) {
	const a2, a1, snap, other = "org.acme:lib:2.0 = up", "org.acme:lib:1.0 = up", "org.acme:lib:3.0-SNAPSHOT = up", "com.other:thing:1.5 = up"
	for _, c := range []struct {
		name string
		edit func(o *formattest.HostOptions)
		host func(h *formattest.Host)
		want []string
	}{
		{"nothing narrows", nil, nil, []string{a2, a1, snap, other}},
		{"versionPolicy releases", nil, func(h *formattest.Host) {
			h.Repo().Config = json.RawMessage(`{"maven":{"versionPolicy":"releases"}}`)
		}, []string{a2, a1, other}},
		{"a claim of another repository", func(o *formattest.HostOptions) {
			main := vmemberRef(1, "main", formats.Remote)
			o.Resolver = &keptMembers{plan: []formats.PlannedMember{{Member: main, Tier: formats.TierRemote}}, kept: []string{"main/com.other:thing"}}
		}, nil, []string{a2, a1, snap}},
		{"the delivery rules", func(o *formattest.HostOptions) { o.Delivery = &blocks10 }, nil, []string{a2, snap, other}},
		{"an endpoint's rules", nil, func(h *formattest.Host) {
			h.UseEndpoint(t, customers, packagesInRange("[1.0,2.0)", mergeArtifact))
		}, []string{a1}},
		{"the caller's grant names a package", func(o *formattest.HostOptions) {
			o.Allow = func(t formats.Target) error {
				if t.Package == "com.other:thing" || t.Package == "" && t.Path == "" {
					return nil
				}
				return authz.NotFound()
			}
		}, nil, []string{other}},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := hostOptions()
			o.Class, o.RemoteURL = formats.Remote, kitUpstream
			o.Remote = &formattest.MemRemote{Docs: map[string][]byte{archetypes.Name: catalogueOf("up", "org.acme:lib:2.0", "org.acme:lib:1.0",
				"org.acme:lib:3.0-SNAPSHOT", "org/acme:lib:1.0", "org.acme:lib:=2.5.2", "com.other:thing:1.5")}}
			if c.edit != nil {
				c.edit(&o)
			}
			h := newHostOf(o)
			if c.host != nil {
				c.host(h)
			}
			r := wantArchetypes(t, h, c.want...)
			if strings.Contains(r.Body.String(), "unknown") || strings.Contains(r.Body.String(), "xmlns") {
				t.Errorf("the catalogue carries more than coordinates and description:\n%s", r.Body)
			}
		})
	}
}

// lostUpstream is a remote whose caller may not fill it, whose stored catalogue cannot be opened, or that fails or answers offline.
type lostUpstream struct {
	*formattest.MemRemote
	mayNot    bool
	err, open error
}

func (u *lostUpstream) MayAsk(context.Context, *formats.Request, formats.Path) bool { return !u.mayNot }

func (u *lostUpstream) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, v string) (*formats.RemoteDocument, error) {
	if u.err != nil {
		return nil, u.err
	}
	doc, err := u.MemRemote.Metadata(ctx, rq, p, v)
	if err == nil && u.open != nil {
		doc.Open = func(context.Context) (io.ReadCloser, error) { return nil, u.open }
	}
	return doc, err
}

// TestR_MVN_4900_ARemoteWithoutItsUpstreamsCatalogueListsWhatItHolds: where the upstream has none, may not be asked, or the caller may not
// fill the repository, a remote lists the archetypes it holds; where the upstream fails or its stored catalogue is lost, the same with the
// partial mark, or the failure when it holds none. Unit over the fake upstream and the twin; two rows; milliseconds.
func TestR_MVN_4900_ARemoteWithoutItsUpstreamsCatalogueListsWhatItHolds(t *testing.T) {
	failed := errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "the upstream answered 502")
	with := &formattest.MemRemote{Docs: map[string][]byte{archetypes.Name: catalogueOf("up", "org.acme:lib:2.0")}}
	for _, c := range []struct {
		name    string
		up      formats.RemoteFetcher
		partial bool
	}{
		{"the upstream has none", &formattest.MemRemote{}, false},
		{"the upstream's 404 is remembered", &formattest.MemRemote{NegativeMisses: true}, false},
		{"the upstream may not be asked", &lostUpstream{MemRemote: with, err: formats.ErrOffline}, false},
		{"the caller may not fill the repository", &lostUpstream{MemRemote: with, mayNot: true}, false},
		{"the upstream fails", &lostUpstream{MemRemote: with, err: failed}, true},
		{"the stored catalogue is lost", &lostUpstream{
			MemRemote: with, open: errs.E(errs.Unavailable, errs.CodeContentUnavailable, "the object is gone"),
		}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := hostOptions()
			o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, c.up
			h := newHostOf(o)
			if r, err := get(h, archetypes.Name); err != nil || c.partial && r.Code < 500 || !c.partial && r.Code != http.StatusNotFound {
				t.Errorf("a repository that holds none answers %d %s", r.Code, r.Body)
			}
			if err := holdArchetypes(h, h.Ref(), "org.acme:held:1.0", "org.acme:held:1.1"); err != nil {
				t.Fatal(err)
			}
			if got := wantArchetypes(t, h, "org.acme:held:1.1", "org.acme:held:1.0").Header().Get("Cache-Status"); (got == statusPartial) != c.partial {
				t.Errorf("Cache-Status %q, partial is %v", got, c.partial)
			}
		})
	}
}

// TestR_MVN_4900_AFetchedCatalogueIsReadBeforeItIsStored: a document that is no catalogue is 502 upstream_error, one past the bounds of
// bytes and of entries upstream_item_too_large, whether the upstream announces its length or not; a good one is stored as it came. Every
// other document keeps its bound of 4 MiB beside the catalogue's 128 MiB, and a POM the reader's of 1 MiB. Unit; bounds lowered for the
// catalogue, 4 MiB of spaces for the others; some 10 ms.
func TestR_MVN_4900_AFetchedCatalogueIsReadBeforeItIsStored(t *testing.T) {
	ctx, f := context.Background(), New()
	f.archetypeLimits = archetypes.Limits{Bytes: 1000, Entries: 2}
	ra := f.Remote()
	refused := func(what string, err error, code string) {
		t.Helper()
		if e, ok := errs.As(err); code == "" && err != nil || code != "" && (!ok || e.Kind != errs.UpstreamFailed || e.Code != code) {
			t.Errorf("%s: %v, want %q", what, err, code)
		}
	}
	prepare := func(p string, doc []byte) error {
		_, err := ra.PrepareFill(ctx, formats.RemoteContext{}, formats.Path{Path: p}, "", bytes.NewReader(doc), int64(len(doc)))
		return err
	}
	// accept is AcceptResponse and the read of the body it leaves.
	accept := func(p string, size int, announced bool) error {
		resp := &http.Response{StatusCode: http.StatusOK, ContentLength: -1, Body: io.NopCloser(io.LimitReader(spaces{}, int64(size)))}
		if announced {
			resp.ContentLength = int64(size)
		}
		if err := ra.AcceptResponse(formats.Path{Path: p}, resp); err != nil {
			return err
		}
		_, err := io.Copy(io.Discard, resp.Body)
		return err
	}
	two := catalogueOf("", "g:a:1", "g:a:2")
	refused("a catalogue", prepare(archetypes.Name, two), "")
	refused("an HTML page", prepare(archetypes.Name, []byte("<html><body>moved</body></html>")), errs.CodeUpstreamError)
	refused("half a catalogue", prepare(archetypes.Name, two[:len(two)-30]), errs.CodeUpstreamError)
	refused("three entries", prepare(archetypes.Name, catalogueOf("", "g:a:1", "g:a:2", "g:a:3")), errs.CodeUpstreamItemTooLarge)
	refused("1,001 bytes", prepare(archetypes.Name, append(two, bytes.Repeat([]byte(" "), 1001-len(two))...)), errs.CodeUpstreamItemTooLarge)

	const doc, pom = "org/acme/lib/maven-metadata.xml", "org/acme/lib/1.0/lib-1.0.pom"
	for _, announced := range []bool{true, false} {
		refused("a catalogue of 1,000 bytes arrives", accept(archetypes.Name, 1000, announced), "")
		refused("a catalogue of 1,001 bytes arrives", accept(archetypes.Name, 1001, announced), errs.CodeUpstreamItemTooLarge)
		for _, p := range []string{doc, doc + ".sha1", pom + ".sha1"} {
			refused(p+" of 4 MiB arrives", accept(p, 4<<20, announced), "")
			refused(p+" past 4 MiB arrives", accept(p, 4<<20+1, announced), errs.CodeUpstreamItemTooLarge)
		}
		refused("a file of the layout has no document's bound", accept("org/acme/lib/1.0/lib-1.0.jar", 5<<20, announced), "")
	}
	refused("a maven-metadata.xml past 4 MiB", prepare(doc, bytes.Repeat([]byte(" "), 4<<20+1)), errs.CodeUpstreamItemTooLarge)
	if f.documentLimits().Bound() != 4<<20 || f.limits().Bound() != 1<<20 {
		t.Errorf("a maven-metadata.xml is read to %d bytes, a POM to %d; want 4 MiB and 1 MiB", f.documentLimits().Bound(), f.limits().Bound())
	}
	if f.Descriptor().MaxDocumentBytes != 128<<20 {
		t.Errorf("the descriptor's bound is %d", f.Descriptor().MaxDocumentBytes)
	}
	if rq, err := ra.UpstreamRequest(ctx, formats.RemoteContext{Upstream: upstreamURL(t)}, formats.Path{Path: archetypes.Name}, ""); err != nil || rq.URL.String() != kitUpstream+archetypes.Name {
		t.Errorf("the upstream is asked for %v, %v", rq, err)
	}
}

// spaces is an endless body of spaces.
type spaces struct{}

func (spaces) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = ' '
	}
	return len(p), nil
}

// keptMembers is a virtual repository's resolver over a fixed plan whose claims keep names from members: "<member>/<group:artifact>". The
// merge of an artifact's document is that of the merge fixture's first case.
type keptMembers struct {
	proceedResolver
	plan []formats.PlannedMember
	kept []string
}

func (k *keptMembers) KeepsAway(_ context.Context, _ *formats.Request, member formats.RepoRef, term string) (bool, error) {
	return slices.Contains(k.kept, member.Name.Key+"/"+term), nil
}

func (k *keptMembers) Plan(_ context.Context, _ *formats.Request, _ formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	return &formats.VirtualPlan{Admitted: true, Members: slices.DeleteFunc(slices.Clone(k.plan), func(m formats.PlannedMember) bool {
		return slices.Contains(k.kept, m.Member.Name.Key+"/"+info.RoutingName)
	})}, nil
}

func (k *keptMembers) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, _ formats.PathInfo, _ string) (*formats.Merged, error) {
	out, err := New().Virtual().Merge(ctx, rq, p, mergeFixture().Cases[0].Parts)
	if err != nil {
		return nil, err
	}
	return &formats.Merged{Bytes: out.Doc}, nil
}

// membersPlan is the plan of the local member and the two remotes, the first of which the caller may fill.
func membersPlan() []formats.PlannedMember {
	return []formats.PlannedMember{
		{Member: vLocal, Tier: formats.TierLocal, Position: 0},
		{Member: vRemote, Tier: formats.TierRemote, Position: 1, MayFill: true},
		{Member: vMirror, Tier: formats.TierRemote, Position: 2},
	}
}

// virtualOptions are the options of a virtual repository of the plan's members over the upstream; the twin keeps the local member's rows.
func virtualOptions(o *formattest.HostOptions, res *keptMembers, up formats.RemoteFetcher) {
	o.Class, o.RepoKey, o.Resolver, o.Remote, o.RepoID = formats.Virtual, "maven-all", res, up, vLocal.ID
	o.Members = nil
	for _, m := range res.plan {
		o.Members = append(o.Members, repository.Repository{
			ID: strconv.FormatInt(m.Member.ID, 10), Name: m.Member.Name, Class: m.Member.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1,
		})
	}
}

// TestR_MVN_4900_AVirtualListsItsMembersParts: a virtual repository lists the local member's archetypes, then the upstream's of the remote
// the caller may fill, then what the remote it may not fill holds, each version from the first member that lists it; a claim takes a name
// from a member and gives it to the next; a member's failure and a merged catalogue past its bound leave the partial mark. Unit over the
// twin and a fake upstream; nine entries; milliseconds.
func TestR_MVN_4900_AVirtualListsItsMembersParts(t *testing.T) {
	up := &lostUpstream{MemRemote: &formattest.MemRemote{Docs: map[string][]byte{
		archetypes.Name: catalogueOf("up", "org.acme:lib:1.0", "org.acme:lib:2.0", "org.acme:up:1.0"),
	}}}
	res := &keptMembers{plan: membersPlan()}
	f := New()
	o := hostOptions()
	virtualOptions(&o, res, up)
	h := formattest.NewHost(f, o)
	twinOf(h).bind(h)
	seeded(t, h, archetypeRelease("org.acme", "lib", "1.0", "ours"))
	if err := holdArchetypes(h, vRemote, "org.acme:cached:1.0"); err != nil {
		t.Fatal(err)
	}
	if err := holdArchetypes(h, vMirror, "org.acme:lib:2.0", "org.acme:mirrored:1.0"); err != nil {
		t.Fatal(err)
	}
	const ours, lib2, upOne, mirrored = "org.acme:lib:1.0 = ours", "org.acme:lib:2.0 = up", "org.acme:up:1.0 = up", "org.acme:mirrored:1.0"
	partial := func(want bool, entries ...string) {
		t.Helper()
		if got := wantArchetypes(t, h, entries...).Header().Get("Cache-Status"); (got == statusPartial) != want {
			t.Errorf("Cache-Status %q, partial is %v", got, want)
		}
	}
	partial(false, ours, lib2, upOne, mirrored)

	res.kept = []string{vRemote.Name.Key + "/" + mergeArtifact}
	partial(false, ours, upOne, "org.acme:lib:2.0", mirrored)
	res.kept = append(res.kept, vLocal.Name.Key+"/"+mergeArtifact, vMirror.Name.Key+"/"+mergeArtifact)
	partial(false, upOne, mirrored)
	res.kept = nil

	up.err = errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "the upstream answered 502")
	partial(true, ours, "org.acme:cached:1.0", "org.acme:lib:2.0", mirrored)
	up.err = nil

	f.archetypeLimits.Entries = 3
	partial(true, ours, lib2, upOne)
}

func upstreamURL(t *testing.T) *url.URL {
	t.Helper()
	u, err := url.Parse(kitUpstream)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// TestR_REPO_005_TheArchetypesOfAVirtualRepositoryFollowItsPatterns: the catalogue lists no artifact the repository's own exclude pattern
// refuses or its include list leaves out. Unit over the twin and a fake upstream, two entries.
func TestR_REPO_005_TheArchetypesOfAVirtualRepositoryFollowItsPatterns(t *testing.T) {
	up := &formattest.MemRemote{Docs: map[string][]byte{archetypes.Name: catalogueOf("up", "org.acme:lib:1.0", "org.corp:core:1.0")}}
	o := hostOptions()
	virtualOptions(&o, &keptMembers{plan: membersPlan()}, up)
	h := formattest.NewHost(New(), o)
	twinOf(h).bind(h)
	const lib, core = "org.acme:lib:1.0 = up", "org.corp:core:1.0 = up"
	wantArchetypes(t, h, lib, core)
	h.SetPatterns(t, nil, []string{"org.corp:*"})
	wantArchetypes(t, h, lib)
	h.SetPatterns(t, []string{"org.corp:*"}, nil)
	wantArchetypes(t, h, core)
}
