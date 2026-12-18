package rpm

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rpm/build"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_RPM_029_TheRangeOfARuleIsRpmsOrder holds the range syntax of an exposure rule to rpm's comparison of a dependency's version
// (R-RPM-029, Q-RPM-91): the epoch first, none being 0, then the version, then the release only where the comparator names one; a
// range admits what lies inside it, refuses what lies outside, and a text that is no range admits nothing. The dimensions are package
// names and versions, and a remote is exposed whole with the reason a refused rule names (Q-RPM-92). Microseconds, no data.
func TestR_RPM_029_TheRangeOfARuleIsRpmsOrder(t *testing.T) {
	x := exposure{}
	d := x.Dimensions()
	if !d.Packages || !d.Versions || d.Tags || len(d.Whole) != 1 || !strings.Contains(d.Whole[formats.Remote], "upstream's key") {
		t.Errorf("the dimensions are %+v; want packages and versions, a remote whole", d)
	}
	for _, c := range []struct {
		expr    string
		in, out []string
	}{
		{"<2.0", []string{"1.0-1", "1.9.9-7.el10", "2.0~rc1-1"}, []string{"2.0-1", "2.0-0.1", "2.0.1-1", "1:1.0-1", "2.0^git1-1"}},
		{"<=2.0", []string{"2.0-1", "2.0-99.el10"}, []string{"2.0.1-1", "1:0.1-1"}},
		{">=1.0-2 <2.0", []string{"1.0-2", "1.0-10", "1.5-1"}, []string{"1.0-1", "2.0-1"}},
		{"=1.0", []string{"1.0-1", "1.0-2.el10", "0:1.0-3"}, []string{"1.0.1-1", "1.0~rc1-1", "1:1.0-1"}},
		{"=1:1.0-1", []string{"1:1.0-1"}, []string{"1.0-1", "1:1.0-2"}},
		{">0:9", []string{"1:0.1-1", "10-1"}, []string{"9-1", "8.9-1"}},
	} {
		if err := x.ValidateRange(c.expr); err != nil {
			t.Fatalf("ValidateRange(%q) = %v", c.expr, err)
		}
		for _, v := range c.in {
			if !x.InRange(v, c.expr) {
				t.Errorf("InRange(%q, %q) is false", v, c.expr)
			}
		}
		for _, v := range c.out {
			if x.InRange(v, c.expr) {
				t.Errorf("InRange(%q, %q) is true", v, c.expr)
			}
		}
	}
	for _, bad := range []string{"", "2.0", "< 2.0", "<2.0  >1", "<2.0 ", "~2.0", "<v:1", "<:1", "<1.0-", "<1-2-3", "<-1", "<1/2", "<1.0 " + strings.Repeat(">0 ", 90)} {
		if x.ValidateRange(bad) == nil || x.InRange("1.0-1", bad) {
			t.Errorf("the range %q is taken", bad)
		}
	}
}

// rangeRules are the rules of an endpoint that expose every package and, of one, the versions inside a range of rpm's order.
func rangeRules(pkg, expr string) []authz.ExposureRuleInput {
	return []authz.ExposureRuleInput{
		{Name: "range", Enabled: true, Packages: authz.PatternLists{Include: []string{pkg}}, Versions: authz.VersionLists{Range: &expr}, Prereleases: true},
		{Name: "others", Enabled: true, Packages: authz.PatternLists{Exclude: []string{pkg}}, Prereleases: true},
	}
}

// TestR_RPM_029_AnEndpointWithRulesServesTheRootCutToWhatItExposes: on an endpoint whose rules expose quader-hello below 2.0, a local
// repository's root serves a repomd.xml whose primary lists 1.0 and the other package and not 2.0, signed through the data port at the
// revision of the published one (Q-RPM-93); the cut is built once and kept, revalidated by its ETag, its files immutable; the hidden
// package's file, the attached documents and a file of no generation are a 404. After the next build the new repomd.xml lists the new
// version and the files of the generation before stay readable (R-RPM-012). On an endpoint without rules the published files are
// served. Milliseconds; four packages of a few hundred bytes.
func TestR_RPM_029_AnEndpointWithRulesServesTheRootCutToWhatItExposes(t *testing.T) {
	ctx := context.Background()
	h := formattest.NewHost(New(), hostOptions())
	customers := formats.EndpointFacts{Name: "customers", Rules: true, ExposureFingerprint: "fp"}
	hello := rangeRules("quader-hello", "<2.0")
	first := time.Unix(1_700_000_000, 0)
	for _, v := range []string{"1.0", "2.0"} {
		if err := uploaded("quader-hello-"+v+"-1.noarch.rpm", pkg("quader-hello", v, "1", "noarch"))(h); err != nil {
			t.Fatal(err)
		}
	}
	if err := uploaded("quader-tool-0.5-1.noarch.rpm", pkg("quader-tool", "0.5", "1", "noarch"))(h); err != nil {
		t.Fatal(err)
	}
	if r, err := put(h, "comps.xml", []byte(`<comps><group><id>quader</id></group></comps>`)); err != nil || r.Code != http.StatusCreated {
		t.Fatalf("comps.xml: %v %v", err, r)
	}
	if err := publish(first)(h); err != nil {
		t.Fatal(err)
	}
	h.UseEndpoint(t, customers, hello...)
	get := func(p string, mods ...func(*http.Request)) *formattest.Response {
		t.Helper()
		resp, err := h.Serve(ctx, http.MethodGet, p, nil, false, mods...)
		if err != nil {
			t.Fatalf("GET %s: %v", p, err)
		}
		return resp
	}
	repomd := get("repodata/" + RepoMD)
	if repomd.Code != http.StatusOK || repomd.Header().Get("Cache-Control") != cacheRevalidate || repomd.Header().Get("Content-Type") != build.MediaRepoMD {
		t.Fatalf("repomd.xml: %d %v", repomd.Code, repomd.Header())
	}
	text, err := reachPrimary("repodata/"+RepoMD, repomd.Body.Bytes(), func(p string) (*formattest.Response, error) { return get(p), nil })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "quader-hello-1.0-1") || !strings.Contains(text, "quader-tool-0.5-1") || strings.Contains(text, "quader-hello-2.0") {
		t.Fatalf("the endpoint's primary does not list quader-hello 1.0 and quader-tool alone:\n%s", text)
	}
	if strings.Contains(repomd.Body.String(), "group") || !strings.Contains(repomd.Body.String(), "<revision>1700000000</revision>") {
		t.Fatalf("the endpoint's repomd.xml names an attached document or another revision:\n%s", repomd.Body.String())
	}
	if sig := get("repodata/" + RepoMDSig); sig.Code != http.StatusOK || sig.Body.String() != string(fakeSignature(repomd.Body.Bytes(), first)) {
		t.Fatalf("repomd.xml.asc is not the data port's signature of the endpoint's repomd.xml at its revision: %d %s", sig.Code, sig.Body.String())
	}
	if n := len(twinOf(h).exposed.signed); n != 1 {
		t.Fatalf("the endpoint's repomd.xml was signed %d times, want once and then kept", n)
	}
	if again := get("repodata/"+RepoMD, func(r *http.Request) { r.Header.Set("If-None-Match", repomd.Header().Get("ETag")) }); again.Code != http.StatusNotModified {
		t.Fatalf("a client that holds the endpoint's repomd.xml: %d", again.Code)
	}
	md, err := repodata.ReadRepoMD(repomd.Body.Bytes(), untrusted.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	primary, _ := md.Find("primary")
	r := get(primary.Location)
	if r.Header().Get("Cache-Control") != cacheImmutable || r.Header().Get("Content-Type") != build.MediaZstd {
		t.Fatalf("the endpoint's primary: %d %v", r.Code, r.Header())
	}
	firstPrimary := r.Body.Bytes()
	for _, p := range []string{
		"quader-hello-2.0-1.noarch.rpm", "comps.xml", "repodata/" + strings.Repeat("ab", 32) + "-primary.xml.zst", wholeFile(t, h, "group"),
		wholeFile(t, h, "primary"),
	} {
		if r := get(p); r.Code != http.StatusNotFound {
			t.Errorf("GET %s on the endpoint with rules: %d, want 404", p, r.Code)
		}
	}
	if r := get("quader-hello-1.0-1.noarch.rpm"); r.Code != http.StatusOK {
		t.Errorf("the exposed package's file: %d", r.Code)
	}

	// The next build: quader-hello 1.5 joins; the cut of the generation before stays readable.
	h.UseEndpoint(t, formats.EndpointFacts{})
	if err := uploaded("quader-hello-1.5-1.noarch.rpm", pkg("quader-hello", "1.5", "1", "noarch"))(h); err != nil {
		t.Fatal(err)
	}
	if err := publish(first.Add(time.Minute))(h); err != nil {
		t.Fatal(err)
	}
	h.UseEndpoint(t, customers, hello...)
	next := get("repodata/" + RepoMD)
	text, err = reachPrimary("repodata/"+RepoMD, next.Body.Bytes(), func(p string) (*formattest.Response, error) { return get(p), nil })
	if err != nil || !strings.Contains(text, "quader-hello-1.5-1") || strings.Contains(text, "quader-hello-2.0") {
		t.Fatalf("after the next build: %v\n%s", err, text)
	}
	if r := get(primary.Location); r.Code != http.StatusOK {
		t.Fatalf("the primary of the generation before: %d, want it kept with its generation", r.Code)
	}
	h.ForgetRenditions() // a replica that cut nothing yet finds it in the generations the retention keeps
	if r := get(primary.Location); r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), firstPrimary) {
		t.Fatalf("the primary of the generation before, cut again: %d, want the same bytes", r.Code)
	}

	// Without rules the published files are served.
	open := hostOptions()
	ho := formattest.NewHost(New(), open)
	if err := uploaded("quader-hello-2.0-1.noarch.rpm", pkg("quader-hello", "2.0", "1", "noarch"))(ho); err != nil {
		t.Fatal(err)
	}
	if err := publish(first)(ho); err != nil {
		t.Fatal(err)
	}
	if r, _ := ho.Serve(ctx, http.MethodGet, "repodata/"+RepoMD, nil, false); r.Code != http.StatusOK || len(twinOf(ho).exposed.signed) != 0 {
		t.Fatalf("an endpoint without rules: %d, %d signatures", r.Code, len(twinOf(ho).exposed.signed))
	}
}

// wholeFile is the path of a file of the type the published repomd.xml names: the whole tree's.
func wholeFile(t *testing.T, h *formattest.Host, typ string) string {
	t.Helper()
	ctx := context.Background()
	it, ok, err := h.Items().Stat(ctx, h.Ref(), formats.Path{Path: "repodata/" + RepoMD})
	if err != nil || !ok {
		t.Fatalf("no published repomd.xml: %v", err)
	}
	r, err := h.Items().Open(ctx, it)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	body, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	md, err := repodata.ReadRepoMD(body, untrusted.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	d, ok := md.Find(typ)
	if !ok {
		t.Fatalf("the published repomd.xml names no %s", typ)
	}
	return d.Location
}

// TestR_RPM_029_AnEndpointThatDoesNotFillListsARemoteMembersPackageOnlyWhenItsCacheHoldsIt: on an endpoint with rules that does not fill
// (R-EP-019), a virtual repository's cut lists a local member's package and a remote member's package that the member caches with the
// digest the element names, and neither one it does not cache nor one it caches with other bytes (Q-RPM-96). Once a fill through another
// endpoint brings a package into the cache, the next repomd.xml lists it with nothing forgotten, since what the members cache is part of
// the cut's key; the cached files are read once per cut. On an endpoint that fills every package is listed. Milliseconds; four packages
// of a few hundred bytes.
func TestR_RPM_029_AnEndpointThatDoesNotFillListsARemoteMembersPackageOnlyWhenItsCacheHoldsIt(t *testing.T) {
	ctx := context.Background()
	const root = "el10"
	local := repository.Repository{ID: "2", Name: qname.Repo{Project: "it", Key: "rpm-local"}, Class: repository.Local, Format: string(ID), Lifecycle: repository.Active}
	remote := repository.Repository{ID: "3", Name: qname.Repo{Project: "it", Key: "rpm-remote"}, Class: repository.Remote, Format: string(ID), Lifecycle: repository.Active}
	names := []string{"quader-a", "quader-b", "quader-c", "quader-d"}
	file := func(name string) string { return "Packages/" + name + "-1.0-1.noarch.rpm" }
	body := func(name string) []byte { // the bytes published hashes for the element's checksum
		return rpmtest.Build(rpmtest.Spec{Name: name, Version: "1.0", Release: "1", Arch: "noarch", Summary: "a test package"})
	}
	hrefs := []string{"members/rpm-local/" + file(names[0])}
	specs := []rpmtest.Spec{{Name: names[0], Version: "1.0", Release: "1"}}
	for _, n := range names[1:] {
		hrefs = append(hrefs, "members/rpm-remote/"+file(n))
		specs = append(specs, rpmtest.Spec{Name: n, Version: "1.0", Release: "1"})
	}
	o := hostOptions()
	o.Class, o.RepoKey = formats.Virtual, "all"
	h := formattest.NewHost(New(), o)
	*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{local, remote}, nil, 60)
	if err := published(root, time.Unix(1_700_000_000, 0), hrefs, specs...)(h); err != nil {
		t.Fatal(err)
	}
	tw := twinOf(h)
	tw.cache(3, root+"/"+file("quader-b"), body("quader-b"))
	tw.cache(3, root+"/"+file("quader-d"), []byte("another build of quader-d"))
	every := rangeRules("none", ">=0")
	listed := func(ep formats.EndpointFacts) []string {
		t.Helper()
		h.UseEndpoint(t, ep, every...)
		get := func(p string) (*formattest.Response, error) { return h.Serve(ctx, http.MethodGet, p, nil, false) }
		md, err := get(root + "/repodata/" + RepoMD)
		if err != nil || md.Code != http.StatusOK {
			t.Fatalf("repomd.xml on %s: %v %v", ep.Name, err, md)
		}
		text, err := reachPrimary(root+"/repodata/"+RepoMD, md.Body.Bytes(), get)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, n := range names {
			if strings.Contains(text, `<name>`+n+`</name>`) {
				out = append(out, n)
			}
		}
		return out
	}
	customers := formats.EndpointFacts{Name: "customers", Rules: true, ExposureFingerprint: "fp"}
	if got := listed(customers); !slices.Equal(got, []string{"quader-a", "quader-b"}) {
		t.Fatalf("an endpoint that does not fill lists %v, want the local member's quader-a and the cached quader-b", got)
	}
	tw.cache(3, root+"/"+file("quader-c"), body("quader-c")) // a fill through another endpoint
	if got := listed(customers); !slices.Equal(got, []string{"quader-a", "quader-b", "quader-c"}) {
		t.Fatalf("after quader-c entered the cache the endpoint lists %v", got)
	}
	if tw.exposed.asked != 2 {
		t.Fatalf("the cached files were read %d times for two cuts", tw.exposed.asked)
	}
	partners := formats.EndpointFacts{Name: "partners", Rules: true, CacheFill: true, ExposureFingerprint: "fp"}
	if got := listed(partners); !slices.Equal(got, names) {
		t.Fatalf("an endpoint that fills lists %v, want every package", got)
	}
}

// TestR_RPM_029_AMemberPathIsDecidedOnTheMembersVersionWithItsEpoch: a virtual repository's member path and its own path of a package
// are decided on the version the member's row gives, with its epoch, which the file's name does not carry, so that an endpoint whose
// rule hides epoch 1 hides the file its metadata do not list; an endpoint that exposes it serves it. Milliseconds; one package of a few
// hundred bytes.
func TestR_RPM_029_AMemberPathIsDecidedOnTheMembersVersionWithItsEpoch(t *testing.T) {
	a := newRemotePkg("libfoo", "1.0", "1.el10", "x86_64")
	row := a.row()
	row.EVR = "1:" + row.EVR
	member := repository.Repository{ID: "2", Name: qname.Repo{Project: "it", Key: "rpm-remote"}, Class: repository.Remote, Format: string(ID), Lifecycle: repository.Active}
	viaMember := remoteRoot + "/members/rpm-remote/" + a.href
	for _, c := range []struct {
		expr string
		want int
	}{{"<1:0", http.StatusNotFound}, {">=1:0", http.StatusOK}} {
		o := hostOptions()
		o.Class, o.RepoKey, o.Resolver = formats.Virtual, "all", packageResolver{member: formats.RepoRef{ID: 2, Name: member.Name, Class: formats.Remote, Format: ID}}
		o.Remote = &formattest.MemRemote{Artifacts: map[string][]byte{a.path(): a.body}}
		o.Endpoint = formats.EndpointFacts{Name: "customers", Rules: true, ExposureFingerprint: "fp"}
		o.ExposureRules = rangeRules("libfoo", c.expr)
		h := formattest.NewHost(New(), o)
		*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{member}, nil, 60)
		twinOf(h).parsed(2, remoteRoot, row)
		for _, p := range []string{viaMember, a.path()} {
			resp, err := h.Serve(context.Background(), http.MethodGet, p, nil, false)
			if err != nil {
				t.Fatal(err)
			}
			if resp.Code != c.want {
				t.Errorf("GET %s under the range %s: %d, want %d", p, c.expr, resp.Code, c.want)
			}
		}
	}
}

// TestR_RPM_029_AVirtualServesNoFileOfItsMembersTreesOnAnEndpointWithRules: on an endpoint with rules a virtual repository answers 404
// for an attached document and for any other file of its members' trees, as a local repository does, before it asks a member: such a
// file is no metadata cut to what the endpoint exposes, so the ceiling's decision of a path without a package on the repository
// (Q-EP-115) holds only for what the format cuts (Q-RPM-93). In process, milliseconds, no data.
func TestR_RPM_029_AVirtualServesNoFileOfItsMembersTreesOnAnEndpointWithRules(t *testing.T) {
	o := hostOptions()
	o.Class, o.RepoKey = formats.Virtual, "all"
	o.Endpoint = formats.EndpointFacts{Name: "customers", Rules: true, ExposureFingerprint: "fp"}
	o.ExposureRules = rangeRules("libfoo", ">=0")
	h := formattest.NewHost(New(), o)
	for _, p := range []string{"10/BaseOS/x86_64/os/.treeinfo", "media.1/media", remoteRoot + "/comps.xml", remoteRoot + "/updateinfo.xml"} {
		resp, err := h.Serve(context.Background(), http.MethodGet, p, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if resp.Code != http.StatusNotFound {
			t.Errorf("GET %s: %d, want 404", p, resp.Code)
		}
	}
}
