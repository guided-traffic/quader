package helm

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// errNotAllowed is a refusal of a path by a grant.
var errNotAllowed = errs.E(errs.Forbidden, errs.CodeForbidden, "The grant does not reach the path.")

// The members of the virtual repository of these tests: a local one and two remotes.
var (
	vLocal  = vmemberRef(11, "helm-local", formats.Local)
	vRemote = vmemberRef(12, "helm-remote", formats.Remote)
	vMirror = vmemberRef(13, "helm-mirror", formats.Remote)
)

func vmemberRef(id int64, key string, class formats.Class) formats.RepoRef {
	return formats.RepoRef{ID: id, Name: qname.Repo{Project: "it", Key: key}, Class: class, Format: ID}
}

// vpart is a member's part of the form Merge reads: the versions of the chart nginx, each entry's description naming its member, so that
// the kit reads back where a merged version came from.
func vpart(source string, versions ...string) []byte {
	d := vdoc{Entries: []vrow{}}
	for _, v := range versions {
		facts, _ := json.Marshal(map[string]string{"apiVersion": "v2", "name": "nginx", "version": v, "description": source})
		sum := sha256.Sum256([]byte(source + v))
		d.Entries = append(d.Entries, vrow{Name: "nginx", Version: v, Digest: digestHex(sum), Created: time.Unix(1_700_000_000, 0).UTC(), Chart: facts})
	}
	b, _ := json.Marshal(d)
	return b
}

// mergedSource is the description, and so the member, of the merged entry of a version.
func mergedSource(merged []byte, version string) string {
	var d vdoc
	if json.Unmarshal(merged, &d) != nil {
		return ""
	}
	for _, e := range d.Entries {
		if canonical(e.Version) == version {
			var facts struct{ Description string }
			_ = json.Unmarshal(e.Chart, &facts)
			return facts.Description
		}
	}
	return ""
}

// virtualConformance adds the class virtual's check 5 to the kit's fixture (R-HELM-017): a part of a local and two remotes, and one of two
// remotes, merged by version.
func virtualConformance(fx *formattest.Fixture) {
	delete(fx.Skip, formattest.CheckMerge)
	fx.Merge = &formattest.MergeFixture{
		Cases: []formattest.MergeCase{
			{
				Name: "a local and two remote members", Path: fileIndex,
				Parts: []formats.MemberDocument{
					{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: vpart("local", "1.0.0", "1.1.0")},
					{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: vpart("remote", "1.1.0", "1.2.0")},
					{Member: vMirror, Tier: formats.TierRemote, Position: 2, Doc: vpart("mirror", "1.2.0", "v2.0")},
				},
				Sources: []string{"local", "remote", "mirror"},
			},
			{
				Name: "two remote members", Path: fileIndex,
				Parts: []formats.MemberDocument{
					{Member: vRemote, Tier: formats.TierRemote, Position: 0, Doc: vpart("remote", "1.0.0")},
					{Member: vMirror, Tier: formats.TierRemote, Position: 1, Doc: vpart("mirror", "1.0.0", "2.0.0")},
				},
				Sources: []string{"remote", "mirror"},
			},
		},
		Versions: func(doc []byte) []string {
			var d vdoc
			if json.Unmarshal(doc, &d) != nil {
				return nil
			}
			var out []string
			for _, e := range d.Entries {
				if v := canonical(e.Version); !slices.Contains(out, v) {
					out = append(out, v)
				}
			}
			return out
		},
		VersionSource: mergedSource,
		// A remote member holds a cached archive of each version: its helm_versions row.
		Hold: func(h *formattest.Host, m formats.RepoRef, versions []string) error {
			for _, v := range versions {
				facts, _ := json.Marshal(map[string]string{"apiVersion": "v2", "name": "nginx", "version": v, "description": "held"})
				r := rows.Version{RepoID: m.ID, Name: "nginx", Folded: "nginx", Version: v, Display: v, Chart: facts, UploadedAt: time.Unix(1_700_000_000, 0)}
				if err := twinOf(h).PutVersion(context.Background(), nil, r); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

// vstore is a data port of several repositories for the virtual index: each member's stored versions and a remote's upstream entries, by
// repository id. The methods the index does not call are the nil Store's.
type vstore struct {
	Store
	stored  map[int64][]rows.IndexRow
	listed  map[int64][]rows.IndexRow
	revs    map[int64]int64
	queries int
	reading bool // rows are being handed over, in a transaction that holds a connection
}

func (s *vstore) Revision(_ context.Context, id int64) (rows.Revision, error) {
	s.queries++
	return rows.Revision{Revision: s.revs[id], ChangedAt: time.Unix(1_700_000_000+s.revs[id], 0)}, nil
}

func (s *vstore) send(id int64, rs []rows.IndexRow, begin func(rows.Revision) error, row func(*rows.IndexRow) error) error {
	s.queries++
	s.reading = true
	defer func() { s.reading = false }()
	if err := begin(rows.Revision{Revision: s.revs[id], ChangedAt: time.Unix(1_700_000_000+s.revs[id], 0)}); err != nil {
		return err
	}
	rs = slices.Clone(rs)
	slices.SortStableFunc(rs, func(a, b rows.IndexRow) int { return strings.Compare(a.Name, b.Name) })
	for i := range rs {
		if err := row(&rs[i]); err != nil {
			return err
		}
	}
	return nil
}

func (s *vstore) IndexRows(_ context.Context, id int64, begin func(rows.Revision) error, row func(*rows.IndexRow) error) error {
	return s.send(id, s.stored[id], begin, row)
}

func (s *vstore) RemoteIndexRows(_ context.Context, id int64, begin func(rows.Revision) error, row func(*rows.IndexRow) error) error {
	return s.send(id, append(slices.Clone(s.listed[id]), s.stored[id]...), begin, row)
}

// find is the row of a version among rs.
func find(rs []rows.IndexRow, name, version string) (rows.IndexRow, bool) {
	for _, r := range rs {
		if r.Name == name && canonical(r.Display) == version {
			return r, true
		}
	}
	return rows.IndexRow{}, false
}

func (s *vstore) Version(_ context.Context, _ formats.Tx, id int64, name, version string) (rows.Version, bool, error) {
	s.queries++
	r, ok := find(s.stored[id], name, version)
	return rows.Version{RepoID: id, Name: r.Name, Version: version, Display: r.Display, SHA256: r.SHA256, State: rows.StateLive}, ok, nil
}

func (s *vstore) RemoteEntry(_ context.Context, _ formats.Tx, id int64, name, version string) (rows.RemoteEntry, bool, error) {
	s.queries++
	r, ok := find(s.listed[id], name, version)
	return rows.RemoteEntry{Name: r.Name, Version: version, Display: r.Display, SHA256: r.SHA256, HasDigest: true}, ok, nil
}

// vrowOf is a row of a version, its digest from seed.
func vrowOf(name, version, seed string) rows.IndexRow {
	facts, _ := json.Marshal(map[string]string{"apiVersion": "v2", "name": name, "version": version, "description": seed})
	return rows.IndexRow{Name: name, Display: version, SHA256: sha256.Sum256([]byte(seed)), Chart: facts, UploadedAt: time.Unix(1_700_000_000, 0)}
}

// vresolver plans the members of the virtual repository, answers the claims from away and the read scope from narrow.
type vresolver struct {
	formattest.Resolver
	members []formats.PlannedMember
	away    map[string]bool // "<member key>/<chart>"
	stem    string          // a chart away holds for a typed word alone: the stem of a protected prefix
	narrow  bool
	st      *vstore // the claims are refused while it hands over rows: they may be read from the database too
	// seals is the installation's key of the caller's marks; unsealed is an installation without one.
	seals    string
	unsealed bool
}

func (r *vresolver) Plan(_ context.Context, _ *formats.Request, _ formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	if r.st != nil && r.st.reading {
		return nil, errors.New("the claims were asked while the rows are read")
	}
	n := info.RoutingName
	return &formats.VirtualPlan{Admitted: true, Members: slices.DeleteFunc(slices.Clone(r.members), func(m formats.PlannedMember) bool {
		return n != "" && n != r.stem && r.away[m.Member.Name.Key+"/"+n]
	})}, nil
}

func (r *vresolver) KeepsAway(_ context.Context, _ *formats.Request, m formats.RepoRef, term string) (bool, error) {
	return r.away[m.Name.Key+"/"+term], nil
}

func (r *vresolver) ReadScope(context.Context, *formats.Request, []qname.Repo) (formats.ReadScope, error) {
	return vscope{r: r}, nil
}

type vscope struct {
	formats.NoCompiledRows
	r *vresolver
}

func (s vscope) Seal(text string) (string, bool) { return s.r.seals + " " + text, !s.r.unsealed }

func (s vscope) Shape(qname.Repo) formats.ReadShape {
	if s.r.narrow {
		return formats.ReadRows
	}
	return formats.ReadAll
}

func (vscope) MayRead(qname.Repo, string, string) bool { return true }

// vfetcher is a remote engine whose every index is current.
type vfetcher struct{ formats.RemoteFetcher }

func (vfetcher) Metadata(context.Context, *formats.Request, formats.Path, string) (*formats.RemoteDocument, error) {
	return &formats.RemoteDocument{}, nil
}

// virtualHost is a virtual repository over the three members: the local one, the remote the caller may fill and the mirror it may not.
func virtualHost(st *vstore, res *vresolver, allow func(formats.Target) error, remote formats.RemoteFetcher) *formattest.Host {
	if remote == nil {
		remote = vfetcher{}
	}
	var members []repository.Repository
	for _, m := range []formats.RepoRef{vLocal, vRemote, vMirror} {
		members = append(members, repository.Repository{
			ID: strconv.FormatInt(m.ID, 10), Name: m.Name, Class: m.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1,
		})
	}
	res.members = []formats.PlannedMember{
		{Member: vMirror, Tier: formats.TierRemote, Position: 2},
		{Member: vLocal, Tier: formats.TierLocal, Position: 0},
		{Member: vRemote, Tier: formats.TierRemote, Position: 1, MayFill: true},
	}
	return formattest.NewHost(New(), formattest.HostOptions{
		Class: formats.Virtual, RepoKey: "helm-all", Data: st, Resolver: res, Remote: remote, Members: members, Allow: allow,
	})
}

// indexVersions reads an index answer: each chart's versions with their digests' first bytes, and the context path.
func indexVersions(t *testing.T, r *formattest.Response) (map[string][]string, string) {
	t.Helper()
	var doc struct {
		Entries map[string][]struct {
			Version string `yaml:"version"`
			Digest  string `yaml:"digest"`
		} `yaml:"entries"`
		ServerInfo struct {
			ContextPath string `yaml:"contextPath"`
		} `yaml:"serverInfo"`
	}
	if r.Code != http.StatusOK {
		t.Fatalf("index.yaml: %d %s", r.Code, r.Body.String())
	}
	if err := yaml.Unmarshal(r.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for name, vs := range doc.Entries {
		for _, v := range vs {
			out[name] = append(out[name], v.Version+"@"+v.Digest[:8])
		}
	}
	return out, doc.ServerInfo.ContextPath
}

func digest8(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return digestHex(sum)[:8]
}

// TestR_HELM_017_AChartBesideAProtectedPrefixIsListed: with a claim of acme-* the index of a virtual repository lists the remote's chart
// acme and none below the prefix, and the kept rendition stays valid. Unit, two rows.
func TestR_HELM_017_AChartBesideAProtectedPrefixIsListed(t *testing.T) {
	st := &vstore{listed: map[int64][]rows.IndexRow{vRemote.ID: {vrowOf("acme", "1.0.0", "acme"), vrowOf("acme-core", "1.0.0", "core")}}, revs: map[int64]int64{}}
	h := virtualHost(st, &vresolver{stem: "acme", away: map[string]bool{"helm-remote/acme": true, "helm-remote/acme-core": true}}, nil, nil)
	r, err := h.Serve(t.Context(), http.MethodGet, fileIndex, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := indexVersions(t, r); len(got) != 1 || len(got["acme"]) != 1 {
		t.Errorf("the index lists %v, want acme alone", got)
	}
	etag := r.Header().Get("ETag")
	r, err = h.Serve(t.Context(), http.MethodGet, fileIndex, nil, false, func(rq *http.Request) { rq.Header.Set("If-None-Match", etag) })
	if err != nil || r.Code != http.StatusNotModified {
		t.Errorf("a revalidation: %v %d, want 304", err, r.Code)
	}
}

// TestR_HELM_017_TheClaimsAreAskedAfterTheRowsAreRead: a render asks for the claims of a member's charts once its rows are read, so that it
// waits for no second connection while it holds one, and a claimed chart is still not listed. Unit, two rows.
func TestR_HELM_017_TheClaimsAreAskedAfterTheRowsAreRead(t *testing.T) {
	st := &vstore{listed: map[int64][]rows.IndexRow{vRemote.ID: {vrowOf("acme", "1.0.0", "acme"), vrowOf("tiny", "1.0.0", "tiny")}}, revs: map[int64]int64{}}
	h := virtualHost(st, &vresolver{st: st, away: map[string]bool{"helm-remote/acme": true}}, nil, nil)
	r, err := h.Serve(t.Context(), http.MethodGet, fileIndex, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := indexVersions(t, r); len(got) != 1 || len(got["tiny"]) != 1 {
		t.Errorf("the index lists %v, want tiny alone", got)
	}
}

// TestR_REPO_005_TheIndexOfAVirtualRepositoryFollowsItsPatterns: the index lists no chart the repository's own exclude pattern refuses or
// its include list leaves out, and a changed pattern ends the kept rendition: the validator of the index before it answers no 304. Unit, two rows.
func TestR_REPO_005_TheIndexOfAVirtualRepositoryFollowsItsPatterns(t *testing.T) {
	st := &vstore{listed: map[int64][]rows.IndexRow{vRemote.ID: {vrowOf("corp-core", "1.0.0", "core"), vrowOf("tiny", "1.0.0", "tiny")}}, revs: map[int64]int64{}}
	h, etag := virtualHost(st, &vresolver{}, nil, nil), ""
	for _, c := range []struct{ include, exclude, want []string }{
		{nil, nil, []string{"corp-core", "tiny"}},
		{nil, []string{"corp-*"}, []string{"tiny"}},
		{[]string{"corp-*"}, nil, []string{"corp-core"}},
	} {
		h.SetPatterns(t, c.include, c.exclude)
		r, err := h.Serve(t.Context(), http.MethodGet, fileIndex, nil, false, func(rq *http.Request) { rq.Header.Set("If-None-Match", etag) })
		if err != nil {
			t.Fatal(err)
		}
		got, _ := indexVersions(t, r)
		if names := slices.Sorted(maps.Keys(got)); !slices.Equal(names, c.want) {
			t.Errorf("include %q, exclude %q: the index lists %q, want %q", c.include, c.exclude, names, c.want)
		}
		etag = r.Header().Get("ETag")
	}
}

// TestR_REPO_005_ANestedVirtualRepositorysChangedPatternEndsAKeptIndex: the exclude pattern of a nested virtual repository changes no version
// of the addressed one, and the kept rendition ends all the same, since its decisions are asked again: the validator of the index before it
// answers no 304. Unit, two rows.
func TestR_REPO_005_ANestedVirtualRepositorysChangedPatternEndsAKeptIndex(t *testing.T) {
	st := &vstore{listed: map[int64][]rows.IndexRow{vRemote.ID: {vrowOf("corp-core", "1.0.0", "core"), vrowOf("tiny", "1.0.0", "tiny")}}, revs: map[int64]int64{}}
	h := virtualHost(st, &vresolver{}, nil, nil)
	addressed, members := *h.Repo(), slices.Clone(h.Repo().Members())
	inner := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Virtual, RepoKey: "helm-inner", Data: st, Members: members})
	nested := func(exclude ...string) {
		inner.SetPatterns(t, nil, exclude)
		n := *inner.Repo()
		n.Lifecycle = repository.Active
		*h.Repo() = repository.Assemble(addressed, []repository.Repository{n}, nil, 0)
	}
	get := func(etag string) *formattest.Response {
		r, err := h.Serve(t.Context(), http.MethodGet, fileIndex, nil, false, func(rq *http.Request) { rq.Header.Set("If-None-Match", etag) })
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	nested()
	etag := get("").Header().Get("ETag")
	if r := get(etag); r.Code != http.StatusNotModified {
		t.Fatalf("a revalidation without a change: %d, want 304: the rendition is not kept", r.Code)
	}
	nested("corp-*")
	if got, _ := indexVersions(t, get(etag)); len(got) != 1 || got["tiny"] == nil {
		t.Errorf("after the exclude of corp-* on the nested repository the index lists %v, want tiny alone", got)
	}
}

// TestR_HELM_017_TheVirtualIndexTakesEachVersionFromTheFirstMember: the merge of the handler over fakes (Q-HELM-21). tiny 1.0.0 is in the
// local member and the remote: the local's entry and digest win, the remote adds 1.1.0; acme-app is claimed by the local member, so the
// remote's 99.0.0 is not taken (R-REPO-023); the mirror the caller may not fill gives its stored 2.0.0 of other and not the listed 3.0.0
// (R-AUTHZ-008); the context path is the virtual repository's (R-HELM-018). A reader of the whole repository gets the kept rendition and
// a 304; a claim removed by hand changes no revision and still ends the kept rendition. A reader whose grant excludes tiny sees no tiny.
// Unit, rows of a few hundred bytes, milliseconds.
func TestR_HELM_017_TheVirtualIndexTakesEachVersionFromTheFirstMember(t *testing.T) {
	st := &vstore{
		stored: map[int64][]rows.IndexRow{
			vLocal.ID:  {vrowOf("tiny", "1.0.0", "local tiny 1.0.0"), vrowOf("acme-app", "0.1.0", "local acme")},
			vMirror.ID: {vrowOf("other", "2.0.0", "mirror other 2.0.0")},
		},
		listed: map[int64][]rows.IndexRow{
			vRemote.ID: {vrowOf("tiny", "1.0.0", "remote tiny 1.0.0"), vrowOf("tiny", "1.1.0", "remote tiny 1.1.0"), vrowOf("acme-app", "99.0.0", "public acme")},
			vMirror.ID: {vrowOf("other", "3.0.0", "mirror other 3.0.0")},
		},
		revs: map[int64]int64{vLocal.ID: 3, vRemote.ID: 7, vMirror.ID: 2},
	}
	res := &vresolver{away: map[string]bool{"helm-remote/acme-app": true, "helm-mirror/acme-app": true}}
	h := virtualHost(st, res, nil, nil)
	ctx := context.Background()

	r, err := h.Serve(ctx, http.MethodGet, fileIndex, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	got, ctxPath := indexVersions(t, r)
	want := map[string][]string{
		"tiny":     {"1.1.0@" + digest8("remote tiny 1.1.0"), "1.0.0@" + digest8("local tiny 1.0.0")},
		"acme-app": {"0.1.0@" + digest8("local acme")},
		"other":    {"2.0.0@" + digest8("mirror other 2.0.0")},
	}
	for name, vs := range want {
		if !slices.Equal(got[name], vs) {
			t.Errorf("%s lists %v, want %v", name, got[name], vs)
		}
	}
	if len(got) != len(want) {
		t.Errorf("the index lists %v, want %v", got, want)
	}
	if !strings.HasSuffix(ctxPath, "/helm-all") {
		t.Errorf("serverInfo.contextPath is %q, want the virtual repository's path", ctxPath)
	}
	etag := r.Header().Get("ETag")

	// A reader of the whole repository: the kept rendition, a 304 for its ETag, no member's rows read again.
	before := st.queries
	r, err = h.Serve(ctx, http.MethodGet, fileIndex, nil, false, func(rq *http.Request) { rq.Header.Set("If-None-Match", etag) })
	if err != nil || r.Code != http.StatusNotModified {
		t.Fatalf("a revalidation: %v %d, want 304", err, r.Code)
	}
	if n := st.queries - before; n != 3 {
		t.Errorf("a revalidation ran %d queries, want one revision per member", n)
	}

	// The validator tells nobody which charts the claims keep away: it is one of the installation's key, and without a key the index is
	// kept for no one.
	for _, other := range []vresolver{{seals: "another key"}, {unsealed: true}} {
		res.seals, res.unsealed = other.seals, other.unsealed
		r, err = h.Serve(ctx, http.MethodGet, fileIndex, nil, false, func(rq *http.Request) { rq.Header.Set("If-None-Match", etag) })
		if err != nil || r.Code != http.StatusOK {
			t.Fatalf("under the key %q, unsealed %v, the validator of the first: %v %d, want 200", other.seals, other.unsealed, err, r.Code)
		}
	}
	res.seals, res.unsealed = "", false

	// The claim is removed by hand: no revision moves, and the kept rendition is not served.
	delete(res.away, "helm-remote/acme-app")
	r, err = h.Serve(ctx, http.MethodGet, fileIndex, nil, false, func(rq *http.Request) { rq.Header.Set("If-None-Match", etag) })
	if err != nil || r.Code != http.StatusOK {
		t.Fatalf("after the claim's removal: %v %d, want 200", err, r.Code)
	}
	if got, _ := indexVersions(t, r); !slices.Contains(got["acme-app"], "99.0.0@"+digest8("public acme")) {
		t.Errorf("after the claim's removal acme-app lists %v, want the remote's 99.0.0 as well", got["acme-app"])
	}

	// A reader whose grant excludes tiny's archives renders its own index.
	res.narrow = true
	narrow := virtualHost(st, res, func(tg formats.Target) error {
		if strings.HasPrefix(tg.Path, "charts/tiny/") {
			return errNotAllowed
		}
		return nil
	}, nil)
	r, err = narrow.Serve(ctx, http.MethodGet, fileIndex, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := indexVersions(t, r); got["tiny"] != nil || got["other"] == nil {
		t.Errorf("a reader without tiny sees %v", got)
	}
}

// TestR_HELM_017_AReaderOfSomeChartsGetsTheVirtualIndexOfThose: through the virtual repository a caller whose grants leave out the chart
// secret reads an index that names tiny and nothing of secret, dated by the newest entry it lists (Q-HELM-43, Q-HELM-44); a new version
// of secret and a moved revision leave its ETag and Last-Modified where they were, and its rendering and the rendition of a reader of the
// whole repository are never served to the other. The remote member's index is fetched with the populate check asked anywhere in it.
// Unit, rows of a few hundred bytes, milliseconds.
func TestR_HELM_017_AReaderOfSomeChartsGetsTheVirtualIndexOfThose(t *testing.T) {
	at := func(r rows.IndexRow, sec int64) rows.IndexRow {
		r.UploadedAt = time.Unix(1_700_000_000+sec, 0).UTC()
		return r
	}
	st := &vstore{
		stored: map[int64][]rows.IndexRow{vLocal.ID: {at(vrowOf("tiny", "1.0.0", "local tiny"), 10), at(vrowOf("secret", "1.0.0", "local secret"), 20)}},
		listed: map[int64][]rows.IndexRow{vRemote.ID: {at(vrowOf("tiny", "1.1.0", "remote tiny"), 15)}},
		revs:   map[int64]int64{vLocal.ID: 3, vRemote.ID: 7, vMirror.ID: 2},
	}
	res := &vresolver{}
	hide := false
	up := &fillNoting{RemoteFetcher: vfetcher{}}
	h := virtualHost(st, res, func(tg formats.Target) error {
		if hide && strings.HasPrefix(tg.Path, "charts/secret/") {
			return errNotAllowed
		}
		return nil
	}, up)
	ctx := context.Background()
	get := func(header ...string) *formattest.Response {
		t.Helper()
		r, err := h.Serve(ctx, http.MethodGet, fileIndex, nil, false, func(rq *http.Request) {
			for i := 0; i+1 < len(header); i += 2 {
				rq.Header.Set(header[i], header[i+1])
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	full := get() // the reader of the whole repository first: its rendition is kept
	if got, _ := indexVersions(t, full); got["secret"] == nil {
		t.Fatalf("the whole index lists %v", got)
	}

	res.narrow, hide = true, true
	r := get()
	got, _ := indexVersions(t, r)
	if len(got) != 1 || len(got["tiny"]) != 2 || strings.Contains(r.Body.String(), "secret") {
		t.Fatalf("a reader without secret reads %s", r.Body)
	}
	etag, modified := r.Header().Get("ETag"), r.Header().Get("Last-Modified")
	if etag == full.Header().Get("ETag") {
		t.Fatal("a reader without secret is validated by the whole index's ETag")
	}
	newest := time.Unix(1_700_000_015, 0).UTC()
	if modified != newest.Format(http.TimeFormat) || generatedOf(t, r) != newest.Format(time.RFC3339) {
		t.Fatalf("Last-Modified %q and generated %q, want the newest entry it lists, %v", modified, generatedOf(t, r), newest)
	}

	// secret gains a version and the local member's revision moves: nothing of what this reader sees moves.
	st.stored[vLocal.ID] = append(st.stored[vLocal.ID], at(vrowOf("secret", "2.0.0", "local secret 2"), 30))
	st.revs[vLocal.ID]++
	if r := get("If-None-Match", etag); r.Code != http.StatusNotModified || r.Header().Get("Last-Modified") != modified {
		t.Fatalf("after secret moved: %d, Last-Modified %q; want 304, %q", r.Code, r.Header().Get("Last-Modified"), modified)
	}

	// The remote member's index is fetched with the populate check asked anywhere in it, as the plan asked MayFill (Q-HELM-43).
	if len(up.anywhere) == 0 || slices.Contains(up.anywhere, false) {
		t.Errorf("the member's fetches of its index decided the populate check anywhere: %v, want every one", up.anywhere)
	}

	res.narrow, hide = false, false
	if got, _ := indexVersions(t, get()); len(got["secret"]) != 2 {
		t.Fatalf("the whole index after the narrow reader lists %v", got)
	}
	res.narrow, hide = true, true
	if r := get(); r.Header().Get("ETag") != etag || strings.Contains(r.Body.String(), "secret") {
		t.Fatalf("the reader without secret after the whole index: ETag %q, %s", r.Header().Get("ETag"), r.Body)
	}
}

// TestR_HELM_018_ARemovalThroughAVirtualRepositoryIsRefused: DELETE api/charts/<name>/<version> on a virtual repository answers 405 in
// the format's error shape, so that a version an index takes from a remote is never mistaken for the deploy target's. Unit, milliseconds.
func TestR_HELM_018_ARemovalThroughAVirtualRepositoryIsRefused(t *testing.T) {
	h := virtualHost(&vstore{}, &vresolver{}, nil, nil)
	r, err := h.Serve(context.Background(), http.MethodDelete, pathDeletePrefix+"tiny/1.0.0", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if r.Code != http.StatusMethodNotAllowed || !strings.Contains(r.Body.String(), `"error"`) {
		t.Errorf("DELETE through a virtual repository: %d %s, want 405 with ChartMuseum's error", r.Code, r.Body.String())
	}
}
