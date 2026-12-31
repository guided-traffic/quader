package nuget

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/workmem"
)

// upstreamWithVulns is a service index that announces the vulnerability information, as nuget.org's does.
const upstreamWithVulns = `{"version":"3.0.0","resources":[
 {"@id":"https://api.up.test/v3/reg-gz/","@type":"RegistrationsBaseUrl/3.6.0"},
 {"@id":"https://content.up.test/flat/","@type":"PackageBaseAddress/3.0.0"},
 {"@id":"https://api.up.test/v3/vulnerabilities/index.json","@type":"VulnerabilityInfo/6.7.0"}]}`

// upstreamVulnIndex is the upstream's vulnerability index: a base and an update page at addresses of their own.
const upstreamVulnIndex = `[
 {"@name":"base","@id":"https://api.up.test/v3-vulnerabilities/2026.12.01/vulnerability.base.json","@updated":"2026-12-01T00:00:00Z","comment":"The base"},
 {"@name":"update","@id":"https://api.up.test/v3-vulnerabilities/2026.12.01/2026.12.13/vulnerability.update.json","@updated":"2026-12-13T10:00:00Z"}]`

const basePage = `{"acme.widgets":[{"severity":2,"url":"https://github.com/advisories/GHSA-aaaa-aaaa-0001","versions":"[1.0.0, 1.2.0)"}]}`

// vulnRemoteDocs are the stored documents of a remote whose upstream offers the vulnerability information.
func vulnRemoteDocs(t *testing.T) map[string][]byte {
	t.Helper()
	entries, err := remote.ParseVulnIndex([]byte(upstreamVulnIndex), MaxDocumentBytes, remote.NewMeter(context.Background()))
	if err != nil {
		t.Fatal(err)
	}
	return map[string][]byte{
		canonDiscovery + "/" + indexFile: []byte(upstreamWithVulns),
		vulnIndexPath:                    []byte(upstreamVulnIndex),
		vulnPagePath(entries[0]):         []byte(basePage),
		vulnPagePath(entries[1]):         []byte(`{}`),
	}
}

func upstreamVulnHost(t *testing.T, config string, docs map[string][]byte) *formattest.Host {
	t.Helper()
	h := newHost(t, formattest.HostOptions{Class: formats.Remote, Remote: &formattest.MemRemote{Docs: docs}, Vulnerabilities: newScanning()})
	h.Repo().Config = []byte(config)
	return h
}

// TestR_NUGET_023_ARemoteServesItsUpstreamsVulnerabilityInformation: in mode upstream a remote whose upstream announces
// VulnerabilityInfo/6.7.0 lists it, serves the index with the pages named at the remote and the upstream's @updated, and serves
// each page as stored; the service index's ETag follows the stored service index; an upstream without the resource lists none.
func TestR_NUGET_023_ARemoteServesItsUpstreamsVulnerabilityInformation(t *testing.T) {
	const upstream = `{"nuget":{"vulnerabilityInfo":"upstream"}}`
	h := upstreamVulnHost(t, upstream, vulnRemoteDocs(t))
	with := get(t, h, http.MethodGet, "v3/index.json")
	if !listsVulnerabilityInfo(t, with) {
		t.Fatalf("the resource is not listed: %s", with.Body)
	}
	idx := get(t, h, http.MethodGet, "v3/vulnerabilities/index.json")
	want := `[{"@name":"base","@id":"` + feedOfMain + `vulnerabilities/base.json","@updated":"2026-12-01T00:00:00Z","comment":"The base"},` +
		`{"@name":"update","@id":"` + feedOfMain + `vulnerabilities/update.json","@updated":"2026-12-13T10:00:00Z"}]`
	if idx.Code != http.StatusOK || idx.Body.String() != want {
		t.Fatalf("index: %d %s", idx.Code, idx.Body)
	}
	if again := get(t, h, http.MethodGet, "v3/vulnerabilities/index.json", func(r *http.Request) { r.Header.Set("If-None-Match", idx.Header().Get("ETag")) }); again.Code != http.StatusNotModified {
		t.Errorf("the index's validator: %d", again.Code)
	}
	page := get(t, h, http.MethodGet, "v3/vulnerabilities/base.json")
	if page.Code != http.StatusOK || page.Body.String() != basePage || page.Header().Get("Content-Type") != jsonContentType {
		t.Errorf("page: %d %q %s", page.Code, page.Header().Get("Content-Type"), page.Body)
	}
	for _, missing := range []string{"v3/vulnerabilities/quader.json", "v3/vulnerabilities/other.json"} {
		if r := get(t, h, http.MethodGet, missing); r.Code != http.StatusNotFound {
			t.Errorf("%s: %d", missing, r.Code)
		}
	}

	docs := vulnRemoteDocs(t)
	docs[canonDiscovery+"/"+indexFile] = []byte(upstreamIndex)
	without := get(t, upstreamVulnHost(t, upstream, docs), http.MethodGet, "v3/index.json")
	if listsVulnerabilityInfo(t, without) {
		t.Error("an upstream that does not announce the resource has it listed")
	}
	if without.Header().Get("ETag") == with.Header().Get("ETag") {
		t.Error("the service index's ETag does not follow the upstream's service index")
	}
	off := upstreamVulnHost(t, `{"nuget":{"vulnerabilityInfo":"off"}}`, vulnRemoteDocs(t))
	if listsVulnerabilityInfo(t, get(t, off, http.MethodGet, "v3/index.json")) || get(t, off, http.MethodGet, "v3/vulnerabilities/base.json").Code != http.StatusNotFound {
		t.Error("mode off lists or serves the upstream's pages")
	}
}

// TestR_NUGET_023_ThePagesOfAnUpstreamAreCachedUnderTheirAddress: the upstream's index records each page's address in the URL
// map, under a canonical path of its name and a digest of its address and @updated, so that a page the upstream changed is another
// cache entry (Q-NUGET-190); the index comes from the service index's resource; an index the remote cannot serve is refused.
func TestR_NUGET_023_ThePagesOfAnUpstreamAreCachedUnderTheirAddress(t *testing.T) {
	d, err := remote.ParseDiscovery([]byte(upstreamWithVulns))
	if err != nil {
		t.Fatal(err)
	}
	rc := formats.RemoteContext{Discovery: d}
	a := New().Remote()
	req, err := a.UpstreamRequest(context.Background(), rc, formats.Path{Path: vulnIndexPath}, documentVariant)
	if err != nil || req.URL.String() != "https://api.up.test/v3/vulnerabilities/index.json" {
		t.Fatalf("index request: %v %v", req, err)
	}
	prep, err := a.PrepareFill(context.Background(), rc, formats.Path{Path: vulnIndexPath}, documentVariant, strings.NewReader(upstreamVulnIndex), int64(len(upstreamVulnIndex)))
	if err != nil || len(prep.Mappings) != 2 {
		t.Fatalf("mappings: %+v %v", prep, err)
	}
	m := prep.Mappings[0]
	if m.Upstream != "https://api.up.test/v3-vulnerabilities/2026.12.01/vulnerability.base.json" ||
		!strings.HasPrefix(m.Path.Path, ".vulnerabilities/base/") || !strings.HasSuffix(m.Path.Path, ".json") {
		t.Errorf("mapping %+v", m)
	}
	if got, err := parseTarget(m.Path); err != nil || got.kind != kindVulnPage || got.page != "base" {
		t.Errorf("the page's path is no target: %+v %v", got, err)
	}
	if info := New().Classify(m.Path); info.Kind != formats.PathMetadata || info.Package != "" {
		t.Errorf("the page's path is classified %+v", info)
	}
	moved := remote.VulnEntry{Name: "base", ID: m.Upstream, Updated: "2026-12-14T00:00:00Z"}
	if vulnPagePath(moved) == m.Path.Path {
		t.Error("a page with another @updated has the same cache entry")
	}
	for _, bad := range []string{
		`{}`, `[{"@name":"index","@id":"https://up.test/a.json"}]`, `[{"@name":"a/b","@id":"https://up.test/a.json"}]`,
		`[{"@name":"a","@id":"https://up.test/a.json"},{"@name":"a","@id":"https://up.test/b.json"}]`,
		`[{"@name":"a","@id":"ftp://up.test/a.json"}]`, `[{"@name":"a","@id":"https://user@up.test/a.json"}]`,
		"[" + strings.Repeat(`{"@name":"a","@id":"https://up.test/a.json"},`, remote.MaxVulnEntries) + `{"@name":"z","@id":"https://up.test/z.json"}]`,
	} {
		if _, err := a.PrepareFill(context.Background(), rc, formats.Path{Path: vulnIndexPath}, documentVariant, strings.NewReader(bad), int64(len(bad))); err == nil {
			t.Errorf("an index the remote cannot serve was accepted: %.80s", bad)
		}
	}
	if _, err := a.PrepareFill(context.Background(), rc, m.Path, documentVariant, strings.NewReader(`[1]`), 3); err == nil {
		t.Error("a page that is no JSON object was accepted")
	}
	d.Vulnerability = nil
	if _, err := a.UpstreamRequest(context.Background(), formats.RemoteContext{Discovery: d}, formats.Path{Path: vulnIndexPath}, documentVariant); err == nil {
		t.Error("an upstream without the resource is asked for its index")
	}
}

// TestR_NUGET_023_APageLeavesOutTheInternalNames: a page through a virtual repository leaves out the packages whose name is internal for
// an audit through it (R-VULN-010, Q-NUGET-27260), however the upstream writes the ID, keeps the other packages' lists as written, and is
// the stored page when nothing is withheld; a page that is no object is refused. Pages of a few hundred bytes, microseconds.
func TestR_NUGET_023_APageLeavesOutTheInternalNames(t *testing.T) {
	const list = `[{"severity": 2, "url": "https://github.com/advisories/GHSA-aaaa-aaaa-0001", "versions": "[1.0.0, 1.2.0)"}]`
	data := newScanning()
	data.internal["acme.widgets"] = true
	rq := &formats.Request{Repo: &repository.Repository{Name: qr("nuget-all"), Class: formats.Virtual}}
	rq.Host = newHost(t, formattest.HostOptions{Vulnerabilities: data})
	for name, c := range map[string]struct {
		page, want string
		withheld   []string
	}{
		"nothing withheld": {`{ "other.tool": ` + list + ` }`, `{ "other.tool": ` + list + ` }`, nil},
		"one of three":     {`{"a": [], "acme.widgets":` + list + `,"other.tool":` + list + `}`, `{"a":[],"other.tool":` + list + `}`, []string{"acme.widgets"}},
		"another casing, an escape, a second time": {
			`{"Acme.Widgets":` + list + `,"\u0061cme.widgets":[],"other.tool":[],"acme.widgets":[]}`, `{"other.tool":[]}`, []string{"acme.widgets"},
		},
		"the only one":     {`{"acme.widgets":` + list + `}`, `{}`, []string{"acme.widgets"}},
		"an ID no one has": {`{"acme widgets":[],"":[]}`, `{"acme widgets":[],"":[]}`, nil},
	} {
		page, withheld, err := withoutInternal(context.Background(), rq, []byte(c.page), remote.NewMeter(context.Background()))
		if err != nil || string(page) != c.want || !slices.Equal(withheld, c.withheld) {
			t.Errorf("%s: %s without %v, %v; want %s without %v", name, page, withheld, err, c.want, c.withheld)
		}
	}
	if n := len(data.through); n == 0 || data.through[n-1] != rq.Repo.Name {
		t.Errorf("the names were asked through %v, want the repository addressed", data.through)
	}
	if _, _, err := withoutInternal(context.Background(), rq, []byte(`["acme.widgets"]`), remote.NewMeter(context.Background())); err == nil {
		t.Error("a page that is no object was served")
	}
}

// TestR_NUGET_023_APageKeepsTheUpstreamsCopiesOfAClaimedName: of a claimed name the page keeps the upstream's entries for the versions copied
// from an upstream that their ranges hold, each version as "[V]" with the entry's severity and address as written, and no range; an entry
// whose range is no interval holds none, and the set is part of what the validator names. In process, microseconds.
func TestR_NUGET_023_APageKeepsTheUpstreamsCopiesOfAClaimedName(t *testing.T) {
	entry := func(url, versions string) string {
		return `{"severity":1,"url":"https://github.com/advisories/` + url + `","versions":"` + versions + `"}`
	}
	const a, b = "GHSA-aaaa-aaaa-0001", "GHSA-aaaa-aaaa-0101"
	other := `"other.tool":[` + entry(a, "[1.0.0, 1.2.0)") + `]`
	data := newScanning()
	data.internal["acme.widgets"] = true
	rq := &formats.Request{Repo: &repository.Repository{Name: qr("nuget-all"), Class: formats.Virtual}}
	rq.Host = newHost(t, formattest.HostOptions{Vulnerabilities: data})
	seen := map[string]string{}
	for name, c := range map[string]struct {
		list   string
		copies []string
		want   string // the claimed package's list, "" for a page without it
	}{
		"a range over two copies":     {entry(a, "[1.0.0, 1.2.0)"), []string{"1.0.0", "1.1.0", "1.2.0"}, entry(a, "[1.0.0]") + "," + entry(a, "[1.1.0]")},
		"every version":               {entry(a, "(, )"), []string{"1.1.0"}, entry(a, "[1.1.0]")},
		"two ranges of one advisory":  {entry(a, "(, 2.0.0)") + "," + entry(a, "[1.0.0]"), []string{"1.0.0"}, entry(a, "[1.0.0]")},
		"one advisory of two":         {entry(a, "[3.0.0, )") + "," + entry(b, "(, 2.0.0]"), []string{"2.0.0"}, entry(b, "[2.0.0]")},
		"a range that is no interval": {entry(a, "all"), []string{"2.0.1"}, ""},
		"a pre-release below a bound": {entry(a, "[1.0.0, 1.2.0)"), []string{"1.2.0-beta", "3.0.0"}, entry(a, "[1.2.0-beta]")},
		"no copy":                     {entry(a, "[1.0.0, 1.2.0)"), nil, ""},
	} {
		data.copies = map[string][]string{"acme.widgets": c.copies}
		page, withheld, err := withoutInternal(context.Background(), rq, []byte(`{"Acme.Widgets":[`+c.list+`],`+other+`}`), remote.NewMeter(context.Background()))
		want := `{` + other + `}`
		if c.want != "" {
			want = `{"Acme.Widgets":[` + c.want + `],` + other + `}`
		}
		if err != nil || string(page) != want {
			t.Errorf("%s: %s, %v\nwant %s", name, page, err, want)
		}
		set := strings.Join(withheld, " ")
		if n, dup := seen[set]; dup {
			t.Errorf("%s and %s share what the validator names: %q", name, n, set)
		}
		seen[set] = name
	}
}

// room is a memory guard of limit bytes, which records what it was asked for, the refused charge too.
type room struct{ limit, held, asked int64 }

var errNoRoom = errors.New("no room")

func (r *room) ChargeWork(_ context.Context, n int64) (func(), error) {
	r.asked += n
	if r.held+n > r.limit {
		return nil, errNoRoom
	}
	r.held += n
	return func() { r.held -= n }, nil
}

// TestR_ARCH_005_ANarrowedPageIsChargedWhileItGrows: the entries a page gets for the copies of a claimed name are charged one by one, so a
// replica without room refuses the page before the page exists, and Release gives everything back. In process: 32 entries of 4 KiB and 16
// copies, a page of 2 MiB if it were made; milliseconds.
func TestR_ARCH_005_ANarrowedPageIsChargedWhileItGrows(t *testing.T) {
	const entries, address, versions, limit, step = 32, 4 << 10, 16, 1 << 20, 256 << 10
	list := make([]string, entries)
	for i := range list {
		list[i] = `{"severity":1,"url":"https://up.test/` + strings.Repeat("u", address) + strconv.Itoa(i) + `","versions":"(, )"}`
	}
	data := newScanning()
	data.internal["acme.widgets"] = true
	data.copies = map[string][]string{}
	for i := range versions {
		data.copies["acme.widgets"] = append(data.copies["acme.widgets"], "1."+strconv.Itoa(i)+".0")
	}
	rq := &formats.Request{Repo: &repository.Repository{Name: qr("nuget-all"), Class: formats.Virtual}}
	rq.Host = newHost(t, formattest.HostOptions{Vulnerabilities: data})
	guard := &room{limit: limit}
	m := remote.NewMeter(workmem.With(context.Background(), guard))
	page, _, err := withoutInternal(context.Background(), rq, []byte(`{"Acme.Widgets":[`+strings.Join(list, ",")+`]}`), m)
	if !errors.Is(err, errNoRoom) || page != nil {
		t.Errorf("a page past the room is %d bytes, %v; want the guard's refusal", len(page), err)
	}
	if guard.asked > limit+step {
		t.Errorf("the guard was asked for %d bytes; want at most a step of %d past its %d", guard.asked, step, limit)
	}
	if m.Release(); guard.held != 0 {
		t.Errorf("%d bytes stay charged", guard.held)
	}
}

// TestR_ARCH_005_ARepeatedEntryIsWrittenOnce: entries of a claimed name that say the same of the same copies are not written again to find
// that out. Writing one allocates, so an entry more that only repeats costs fewer allocations than there are copies. In process: 50 entries
// of 60 bytes and 200 copies, milliseconds.
func TestR_ARCH_005_ARepeatedEntryIsWrittenOnce(t *testing.T) {
	const repeats, versions = 50, 200
	data := newScanning()
	data.internal["acme.widgets"], data.copies = true, map[string][]string{}
	for i := range versions {
		data.copies["acme.widgets"] = append(data.copies["acme.widgets"], "1."+strconv.Itoa(i)+".0")
	}
	rq := &formats.Request{Repo: &repository.Repository{Name: qr("nuget-all"), Class: formats.Virtual}}
	rq.Host = newHost(t, formattest.HostOptions{Vulnerabilities: data})
	narrowed := func(entries int) (page []byte, allocs float64) {
		entry := `{"severity":1,"url":"https://up.test/1","versions":"(, 9.0.0)"}`
		doc := []byte(`{"Acme.Widgets":[` + strings.Repeat(entry+",", entries-1) + entry + `]}`)
		allocs = testing.AllocsPerRun(1, func() {
			var err error
			if page, _, err = withoutInternal(context.Background(), rq, doc, remote.NewMeter(context.Background())); err != nil {
				t.Fatal(err)
			}
		})
		return page, allocs
	}
	page, once := narrowed(1)
	same, more := narrowed(1 + repeats)
	if n := bytes.Count(page, []byte(`"versions"`)); n != versions || !bytes.Equal(page, same) {
		t.Errorf("one entry makes %d of %d copies, and its repeats another page: %t", n, versions, !bytes.Equal(page, same))
	}
	if each := (more - once) / repeats; each >= versions {
		t.Errorf("a repeated entry costs %.0f allocations; want fewer than its %d copies", each, versions)
	}
}

// TestR_ARCH_028_ThePairsOfANarrowedPageAreBounded: how often the ranges of a page hold a copy is bounded over its lists together, repeats
// counted; a version no range holds counts for nothing. In process, a bound of 5 and lists of three entries, microseconds.
func TestR_ARCH_028_ThePairsOfANarrowedPageAreBounded(t *testing.T) {
	const entry = `{"severity":1,"url":"https://up.test/1","versions":"[1.0.0]"}`
	list := json.RawMessage(`[` + entry + `,` + entry + `,` + entry + `]`)
	versions, pairs, added := auditedCopies([]string{"1.0.0", "2.0.0"}), 5, 0
	add := func([]byte) error { added++; return nil }
	if keep, err := onlyCopies(t.Context(), list, versions, &pairs, add); !keep || err != nil || added != 1 {
		t.Fatalf("within the bound: %t, %v, %d entries; want one entry", keep, err, added)
	}
	_, err := onlyCopies(t.Context(), list, versions, &pairs, add)
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeUpstreamItemTooLarge || !strings.Contains(e.Detail, "more than 2000000 times") {
		t.Errorf("the sixth of five: %v; want the refusal, which names the bound", err)
	}
}

// leaving is a scanning whose caller leaves while the copies are read.
type leaving struct {
	*scanning
	leave context.CancelFunc
}

func (l leaving) UpstreamVersions(ctx context.Context, rq *formats.Request, f formats.ID, names []string) (map[string][]string, error) {
	defer l.leave()
	return l.scanning.UpstreamVersions(ctx, rq, f, names)
}

// TestR_ARCH_005_TheNarrowingOfAPageEndsWithTheRequest: no entry of a claimed name's list is read once the request has ended, also where
// none has yielded anything to charge. In process, one entry, microseconds.
func TestR_ARCH_005_TheNarrowingOfAPageEndsWithTheRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	data := newScanning()
	data.internal["acme.widgets"], data.copies = true, map[string][]string{"acme.widgets": {"1.0.0"}}
	rq := &formats.Request{Repo: &repository.Repository{Name: qr("nuget-all"), Class: formats.Virtual}}
	rq.Host = newHost(t, formattest.HostOptions{Vulnerabilities: leaving{data, cancel}})
	page, _, err := withoutInternal(ctx, rq, []byte(`{"Acme.Widgets":[{"severity":1,"url":"https://up.test/1","versions":"[2.0.0, )"}]}`), remote.NewMeter(ctx))
	if !errors.Is(err, context.Canceled) {
		t.Errorf("the page of a request that ended is %q, %v; want the context's error", page, err)
	}
}

// TestR_NUGET_023_AVirtualRenamesAndBoundsItsMembersPages: the concatenation of the members' pages, each named
// "<member tag>-<name>" and served at the virtual repository, so that no name holds the member's key (R-EP-018); a name that would pass 32
// characters ends in hex digits of its hash, and two long names of one beginning stay two; a member whose pages would pass 16 is dropped
// with every member after it.
func TestR_NUGET_023_AVirtualRenamesAndBoundsItsMembersPages(t *testing.T) {
	member := func(id, key string, names ...string) memberVulns {
		m := memberVulns{via: &formats.Request{Repo: &repository.Repository{ID: id, Name: qr(key)}}}
		for _, n := range names {
			m.entries = append(m.entries, remote.VulnEntry{Name: n, ID: "https://up.test/" + n + ".json", Updated: "2026-12-13T00:00:00Z"})
		}
		return m
	}
	many := make([]string, 15)
	for i := range many {
		many[i] = "p" + strconv.Itoa(i)
	}
	long := strings.Repeat("x", 40)
	out, kept := concatVulnIndexes([]memberVulns{member("2", "org", "base", long+"1", long+"2"), member("3", "big", many...), member("4", "small", "one")})
	if kept != 1 || len(out) != 3 {
		t.Fatalf("kept %d members, %d pages: %+v", kept, len(out), out)
	}
	if out[0].name != formats.MemberTag(2)+"-base" {
		t.Errorf("name %q, want the member's tag before the page's name", out[0].name)
	}
	for _, p := range out[1:] {
		if len(p.name) != maxVirtualVulnName || !strings.HasPrefix(p.name, formats.MemberTag(2)+"-") || strings.Contains(p.name, "org") {
			t.Errorf("a long name is %q", p.name)
		}
	}
	if out[1].name == out[2].name {
		t.Errorf("two long names of one beginning are both %q", out[1].name)
	}
	if out, kept = concatVulnIndexes([]memberVulns{member("2", "org", "base"), member("3", "big", many...)}); kept != 2 || len(out) != 16 {
		t.Errorf("sixteen pages: kept %d members, %d pages", kept, len(out))
	}
	body, err := renderVulnIndex(feedOfAll, nil, out[:1])
	if err != nil {
		t.Fatal(err)
	}
	var got []map[string]string
	if err := json.Unmarshal(body, &got); err != nil || got[0]["@id"] != feedOfAll+"vulnerabilities/"+out[0].name+".json" || got[0]["@updated"] != "2026-12-13T00:00:00Z" {
		t.Errorf("index %s %v", body, err)
	}
}
