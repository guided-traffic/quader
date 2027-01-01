package rpm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rpm/build"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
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

// heldView exposes every package, and holds a cut at each one until release is closed; most is the largest number of cuts held at once.
type heldView struct {
	entered chan struct{}
	release chan struct{}
	held    atomic.Int32
	most    atomic.Int32
}

func (v *heldView) Package(string) bool {
	n := v.held.Add(1)
	for m := v.most.Load(); n > m && !v.most.CompareAndSwap(m, n); m = v.most.Load() {
	}
	v.entered <- struct{}{}
	<-v.release
	v.held.Add(-1)
	return true
}

func (*heldView) Version(string, string) bool { return true }

// TestR_RPM_029_AReplicaRunsABoundedNumberOfCutsAtOnce: of two cuts more than maxCuts of different views, maxCuts run and the others wait
// until one ends (Q-RPM-35381); meanwhile a cut the replica keeps is served, and a caller who leaves ends its wait; every cut gives its
// slot back, one that failed too. No order of the goroutines changes what is asserted. Milliseconds; one package of a few hundred bytes.
func TestR_RPM_029_AReplicaRunsABoundedNumberOfCutsAtOnce(t *testing.T) {
	f := New()
	h := formattest.NewHost(f, hostOptions())
	if err := uploaded("quader-hello-1.0-1.noarch.rpm", pkg("quader-hello", "1.0", "1", "noarch"))(h); err != nil {
		t.Fatal(err)
	}
	if err := publish(time.Unix(1_700_000_000, 0))(h); err != nil {
		t.Fatal(err)
	}
	const file = "repodata/" + RepoMD
	rp, ok := parsePath(file)
	if !ok {
		t.Fatal("repomd.xml is no path")
	}
	cut := func(ctx context.Context, fingerprint string, v formats.ExposureView) error {
		rq, err := h.NewRequest(ctx, http.MethodGet, file, nil)
		if err != nil {
			return err
		}
		rq.Endpoint = formats.EndpointFacts{Name: "customers", Rules: true, ExposureFingerprint: fingerprint, Exposure: v}
		_, err = f.serveCut(ctx, rq, httptest.NewRecorder(), rp)
		return err
	}
	open := &heldView{entered: make(chan struct{}, 8), release: make(chan struct{})}
	close(open.release)
	if err := cut(t.Context(), "kept", open); err != nil || len(open.entered) != 1 {
		t.Fatalf("the first cut: %v", err)
	}

	const all = maxCuts + 2
	v := &heldView{entered: make(chan struct{}, all), release: make(chan struct{})}
	done := make(chan error, all)
	for i := range all {
		go func() { done <- cut(t.Context(), fmt.Sprint("view-", i), v) }()
	}
	for range maxCuts {
		<-v.entered
	}
	if n := len(f.cuts); n != maxCuts {
		t.Errorf("%d cuts run with %d slots taken", maxCuts, n)
	}
	soon, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if err := cut(soon, "kept", open); err != nil || len(open.entered) != 1 {
		t.Errorf("a cut the replica keeps, beside %d others: %v, cut %d times", maxCuts, err, len(open.entered))
	}
	gone, leave := context.WithCancel(t.Context())
	leave()
	if err := cut(gone, "gone", open); !errors.Is(err, context.Canceled) {
		t.Errorf("a caller who left while its cut waited: %v", err)
	}
	close(v.release)
	for range all {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	if n := v.most.Load(); n != maxCuts {
		t.Errorf("%d cuts ran at once, want %d", n, maxCuts)
	}

	h.PutItem(wholeFile(t, h, "primary"), build.MediaZstd, []byte("no zstd"))
	if err := cut(t.Context(), "damaged", open); err == nil {
		t.Error("a published file that does not read was cut")
	}
	if n := len(f.cuts); n != 0 {
		t.Errorf("%d slots are taken after the last cut", n)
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

// localPath and remotePath are the member paths of the members with the row IDs 2 and 3 below a root (Q-RPM-66).
var localPath, remotePath = "members/" + formats.MemberTag(2) + "/", "members/" + formats.MemberTag(3) + "/"

// TestR_RPM_029_AnEndpointThatDoesNotFillListsARemoteMembersPackageOnlyWhenItsCacheHoldsIt: on an endpoint with rules that does not fill
// (R-EP-019), a virtual repository's cut lists a local member's package and a remote member's package that the member caches with the
// digest the element names, and neither one it does not cache nor one it caches with other bytes (Q-RPM-96). Once a fill through another
// endpoint brings a package into the cache, the first repomd.xml after the period that follows lists it with nothing forgotten, since
// what the members cache is part of the cut's key and is read once per period (Q-RPM-99); the cached files are read once per cut. On an
// endpoint that fills every package is listed. Milliseconds; four packages of a few hundred bytes.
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
	hrefs := []string{localPath + file(names[0])}
	specs := []rpmtest.Spec{{Name: names[0], Version: "1.0", Release: "1"}}
	for _, n := range names[1:] {
		hrefs = append(hrefs, remotePath+file(n))
		specs = append(specs, rpmtest.Spec{Name: n, Version: "1.0", Release: "1"})
	}
	o := hostOptions()
	o.Class, o.RepoKey = formats.Virtual, "all"
	o.Resolver = fillPlan{member: formats.RepoRef{ID: 3, Name: remote.Name, Class: formats.Remote, Format: ID}, mayFill: true}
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
	clock := time.Unix(1_800_000_000, 0) // the start of a period of 60 s, the virtual repository's mergedMetadataTtlSeconds
	exposedNow = func() time.Time { return clock }
	t.Cleanup(func() { exposedNow = time.Now })
	listed(customers)
	tw.cache(3, root+"/"+file("quader-c"), body("quader-c")) // a fill through another endpoint
	clock = clock.Add(59 * time.Second)
	if got := listed(customers); !slices.Equal(got, []string{"quader-a", "quader-b"}) {
		t.Fatalf("within the period the endpoint lists %v, want the cut it made at its start", got)
	}
	clock = clock.Add(time.Second)
	if got := listed(customers); !slices.Equal(got, []string{"quader-a", "quader-b", "quader-c"}) {
		t.Fatalf("after quader-c entered the cache and the period passed the endpoint lists %v", got)
	}
	if tw.exposed.asked != 2 || tw.exposed.states != 3 {
		t.Fatalf("the cached files were read %d times for two cuts, their state %d times for three periods", tw.exposed.asked, tw.exposed.states)
	}
	partners := formats.EndpointFacts{Name: "partners", Rules: true, CacheFill: true, ExposureFingerprint: "fp"}
	if got := listed(partners); !slices.Equal(got, names) {
		t.Fatalf("an endpoint that fills lists %v, want every package", got)
	}
}

// fillPlan plans the remote member of a virtual repository with the caller's fill right, as the plan of R-REPO-019 decides it for a
// path (R-AUTHZ-008).
type fillPlan struct {
	proceedResolver
	member  formats.RepoRef
	mayFill bool
}

func (r fillPlan) Plan(context.Context, *formats.Request, formats.Path, formats.PathInfo) (*formats.VirtualPlan, error) {
	return &formats.VirtualPlan{Admitted: true, Members: []formats.PlannedMember{{Member: r.member, Tier: formats.TierRemote, MayFill: r.mayFill}}}, nil
}

// TestR_RPM_019_ACallerWhoMayNotFillARemoteMemberReadsWhatItCaches: a virtual repository's root lists of a remote member only what the
// member caches, with the digest the element names, to a caller who may not fill it on an endpoint that fills and to every caller on an
// endpoint without rules that does not fill (R-EP-018, R-EP-019, Q-RPM-98): its repomd.xml is the cut's, signed through the data port,
// and names the published attached documents, which a caller downloads; a file of the cut is cut again from the generations the retention
// keeps on a replica that holds none. A caller who may fill the member reads the published repomd.xml: nothing is cut or signed, and the
// members' cache is not asked. Milliseconds; three packages of a few hundred bytes.
func TestR_RPM_019_ACallerWhoMayNotFillARemoteMemberReadsWhatItCaches(t *testing.T) {
	ctx := context.Background()
	const root = "el10"
	local := repository.Repository{ID: "2", Name: qname.Repo{Project: "it", Key: "rpm-local"}, Class: repository.Local, Format: string(ID), Lifecycle: repository.Active}
	remote := repository.Repository{ID: "3", Name: qname.Repo{Project: "it", Key: "rpm-remote"}, Class: repository.Remote, Format: string(ID), Lifecycle: repository.Active}
	names := []string{"quader-a", "quader-b", "quader-c"}
	file := func(name string) string { return "Packages/" + name + "-1.0-1.noarch.rpm" }
	hrefs := []string{localPath + file(names[0]), remotePath + file(names[1]), remotePath + file(names[2])}
	specs := []rpmtest.Spec{{Name: names[0], Version: "1.0", Release: "1"}, {Name: names[1], Version: "1.0", Release: "1"}, {Name: names[2], Version: "1.0", Release: "1"}}
	attached := []build.Attached{
		{Name: repodata.NameComps, Body: []byte(`<comps><group><id>quader</id></group></comps>`)},
		{Name: repodata.NameUpdateinfo, Body: []byte(`<updates><update type="security"><id>QUADER-1</id></update></updates>`)},
	}
	setup := func(mayFill bool, ep formats.EndpointFacts) (*formattest.Host, func(string) *formattest.Response) {
		o := hostOptions()
		o.Class, o.RepoKey, o.Endpoint = formats.Virtual, "all", ep
		o.Resolver = fillPlan{member: formats.RepoRef{ID: 3, Name: remote.Name, Class: formats.Remote, Format: ID}, mayFill: mayFill}
		h := formattest.NewHost(New(), o)
		*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{local, remote}, nil, 60)
		if err := publishedWith(root, time.Unix(1_700_000_000, 0), attached, hrefs, specs...)(h); err != nil {
			t.Fatal(err)
		}
		twinOf(h).cache(3, root+"/"+file("quader-b"), rpmtest.Build(rpmtest.Spec{Name: "quader-b", Version: "1.0", Release: "1", Arch: "noarch", Summary: "a test package"}))
		return h, func(p string) *formattest.Response {
			t.Helper()
			r, err := h.Serve(ctx, http.MethodGet, root+"/"+p, nil, false)
			if err != nil {
				t.Fatalf("GET %s: %v", p, err)
			}
			return r
		}
	}
	for _, c := range []struct {
		name string
		fill bool
		ep   formats.EndpointFacts
	}{
		{"a reader who may not fill, on an endpoint that fills", false, formats.EndpointFacts{Name: "default", CacheFill: true}},
		{"every reader on an endpoint without rules that does not fill", true, formats.EndpointFacts{Name: "mirror"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, get := setup(c.fill, c.ep)
			md := get("repodata/" + RepoMD)
			if md.Code != http.StatusOK {
				t.Fatalf("repomd.xml: %d %s", md.Code, md.Body.String())
			}
			text, err := reachPrimary(root+"/repodata/"+RepoMD, md.Body.Bytes(), func(p string) (*formattest.Response, error) { return get(strings.TrimPrefix(p, root+"/")), nil })
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(text, "<name>quader-a</name>") || !strings.Contains(text, "<name>quader-b</name>") || strings.Contains(text, "<name>quader-c</name>") {
				t.Fatalf("the cut does not list the local quader-a and the cached quader-b alone:\n%s", text)
			}
			if sig := get("repodata/" + RepoMDSig); sig.Body.String() != string(fakeSignature(md.Body.Bytes(), time.Unix(1_700_000_000, 0))) {
				t.Fatalf("repomd.xml.asc is not the data port's signature of the cut's repomd.xml: %s", sig.Body.String())
			}
			doc, err := repodata.ReadRepoMD(md.Body.Bytes(), untrusted.Limits{})
			if err != nil {
				t.Fatal(err)
			}
			for _, typ := range []string{"group", "updateinfo"} {
				d, ok := doc.Find(typ)
				if !ok || d.Location != wholeFileAt(t, h, root, typ) {
					t.Fatalf("the cut's repomd.xml does not name the published %s: %+v", typ, d)
				}
				if r := get(d.Location); r.Code != http.StatusOK {
					t.Errorf("the %s the cut names: %d", typ, r.Code)
				}
			}
			primary, _ := doc.Find("primary")
			first := get(primary.Location).Body.Bytes()
			h.ForgetRenditions()
			if r := get(primary.Location); r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), first) {
				t.Fatalf("the cut's primary on a replica that holds none: %d, want the same bytes", r.Code)
			}
		})
	}
	t.Run("a reader who may fill reads the published generation", func(t *testing.T) {
		h, get := setup(true, formats.EndpointFacts{Name: "default", CacheFill: true})
		md := get("repodata/" + RepoMD)
		tw := twinOf(h)
		if md.Code != http.StatusOK || md.Body.String() != string(storedBody(t, h, root+"/repodata/"+RepoMD)) || len(tw.exposed.signed) != 0 ||
			tw.exposed.states != 0 || tw.exposed.asked != 0 {
			t.Fatalf("repomd.xml: %d, %d signatures, %d state reads, %d reads of the cached files", md.Code, len(tw.exposed.signed), tw.exposed.states, tw.exposed.asked)
		}
	})
}

// planned is the plan of the caller at hand.
type planned struct {
	proceedResolver
	now *fillPlan
}

func (p planned) Plan(ctx context.Context, rq *formats.Request, at formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	return p.now.Plan(ctx, rq, at, info)
}

// TestR_RPM_029_ACutFileIsKeptForCallersOfOneFillRight: a metadata file of a cut is served to a caller whose own cut has it, whatever the
// replica keeps for callers of other fill rights. A caller who read its repomd.xml before the member's cache changed still finds the files
// it names. Milliseconds; three packages of a few hundred bytes.
func TestR_RPM_029_ACutFileIsKeptForCallersOfOneFillRight(t *testing.T) {
	const root = "el10"
	local := repository.Repository{ID: "2", Name: qname.Repo{Project: "it", Key: "rpm-local"}, Class: repository.Local, Format: string(ID), Lifecycle: repository.Active}
	remote := repository.Repository{ID: "3", Name: qname.Repo{Project: "it", Key: "rpm-remote"}, Class: repository.Remote, Format: string(ID), Lifecycle: repository.Active}
	file := func(name string) string { return "Packages/" + name + "-1.0-1.noarch.rpm" }
	body := func(name string) []byte {
		return rpmtest.Build(rpmtest.Spec{Name: name, Version: "1.0", Release: "1", Arch: "noarch", Summary: "a test package"})
	}
	who := &fillPlan{member: formats.RepoRef{ID: 3, Name: remote.Name, Class: formats.Remote, Format: ID}}
	o := hostOptions()
	o.Class, o.RepoKey, o.Resolver = formats.Virtual, "all", planned{now: who}
	h := formattest.NewHost(New(), o)
	*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{local, remote}, nil, 60)
	names, hrefs, specs := []string{"quader-a", "quader-b", "quader-c"}, []string{}, []rpmtest.Spec{}
	for i, n := range names {
		hrefs = append(hrefs, []string{localPath, remotePath, remotePath}[i]+file(n))
		specs = append(specs, rpmtest.Spec{Name: n, Version: "1.0", Release: "1"})
	}
	if err := published(root, time.Unix(1_700_000_000, 0), hrefs, specs...)(h); err != nil {
		t.Fatal(err)
	}
	h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true, CacheFill: true, ExposureFingerprint: "fp"}, rangeRules("none", ">=0")...)
	tw := twinOf(h)
	tw.cache(3, root+"/"+file("quader-b"), body("quader-b"))
	clock := time.Unix(1_800_000_000, 0)
	exposedNow = func() time.Time { return clock }
	t.Cleanup(func() { exposedNow = time.Now })
	get := func(mayFill bool, p string) *formattest.Response {
		t.Helper()
		who.mayFill = mayFill
		r, err := h.Serve(t.Context(), http.MethodGet, root+"/"+p, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	named := func(mayFill bool) (primary, filelists string) {
		t.Helper()
		md, err := repodata.ReadRepoMD(get(mayFill, "repodata/"+RepoMD).Body.Bytes(), untrusted.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		p, _ := md.Find("primary")
		f, _ := md.Find("filelists")
		return p.Location, f.Location
	}
	whole, _ := named(true)
	mine, myFilelists := named(false)
	if whole == mine {
		t.Fatalf("both callers are named %s", whole)
	}
	for mayFill, p := range map[bool]string{true: whole, false: mine} {
		if r := get(mayFill, p); r.Code != http.StatusOK {
			t.Fatalf("the primary its own repomd.xml names, may fill %t: %d", mayFill, r.Code)
		}
	}
	for mayFill, p := range map[bool]string{false: whole, true: mine} {
		if r := get(mayFill, p); r.Code != http.StatusNotFound {
			t.Errorf("a file the caller's own cut does not have, may fill %t: %d, want 404", mayFill, r.Code)
		}
	}
	tw.cache(3, root+"/"+file("quader-c"), body("quader-c"))
	clock = clock.Add(61 * time.Second)
	for _, p := range []string{mine, myFilelists} {
		if r := get(false, p); r.Code != http.StatusOK {
			t.Errorf("%s of a repomd.xml read before the member's cache changed: %d, want it", p, r.Code)
		}
	}
	if now, _ := named(false); now == mine {
		t.Errorf("repomd.xml still names %s after the member's cache changed", now)
	}
}

// repomdPlan plans the remote member with the fill right at every path but a root's repomd.xml.
type repomdPlan struct{ fillPlan }

func (p repomdPlan) Plan(ctx context.Context, rq *formats.Request, at formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	p.mayFill = !strings.HasSuffix(at.Path, "/"+DirRepodata+"/"+RepoMD)
	return p.fillPlan.Plan(ctx, rq, at, info)
}

// TestR_RPM_019_TheFillRightOfARootIsDecidedOnItsRepomd: whether a caller may fill a member is decided once per root, on the path of its
// repomd.xml, so a caller is served the files its repomd.xml names also where the right at their own paths is another. Milliseconds; two
// packages of a few hundred bytes.
func TestR_RPM_019_TheFillRightOfARootIsDecidedOnItsRepomd(t *testing.T) {
	const root = "el10"
	remote := repository.Repository{ID: "3", Name: qname.Repo{Project: "it", Key: "rpm-remote"}, Class: repository.Remote, Format: string(ID), Lifecycle: repository.Active}
	o := hostOptions()
	o.Class, o.RepoKey, o.Endpoint = formats.Virtual, "all", formats.EndpointFacts{Name: "default", CacheFill: true}
	o.Resolver = repomdPlan{fillPlan{member: formats.RepoRef{ID: 3, Name: remote.Name, Class: formats.Remote, Format: ID}}}
	h := formattest.NewHost(New(), o)
	*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{remote}, nil, 60)
	hrefs, specs := []string{}, []rpmtest.Spec{}
	for _, n := range []string{"quader-a", "quader-b"} {
		hrefs = append(hrefs, remotePath+"Packages/"+n+"-1.0-1.noarch.rpm")
		specs = append(specs, rpmtest.Spec{Name: n, Version: "1.0", Release: "1"})
	}
	if err := published(root, time.Unix(1_700_000_000, 0), hrefs, specs...)(h); err != nil {
		t.Fatal(err)
	}
	twinOf(h).cache(3, root+"/Packages/quader-a-1.0-1.noarch.rpm", rpmtest.Build(rpmtest.Spec{Name: "quader-a", Version: "1.0", Release: "1", Arch: "noarch", Summary: "a test package"}))
	get := func(p string) *formattest.Response {
		t.Helper()
		r, err := h.Serve(t.Context(), http.MethodGet, root+"/"+p, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	md, err := repodata.ReadRepoMD(get("repodata/"+RepoMD).Body.Bytes(), untrusted.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	d, _ := md.Find("primary")
	if whole := wholeFileAt(t, h, root, "primary"); d.Location == whole {
		t.Fatalf("repomd.xml names the published %s, want a cut", whole)
	}
	if r := get(d.Location); r.Code != http.StatusOK {
		t.Errorf("the primary the caller's repomd.xml names: %d, want it", r.Code)
	}
}

// wholeFileAt is the location the published repomd.xml of a root names for a type.
func wholeFileAt(t *testing.T, h *formattest.Host, root, typ string) string {
	t.Helper()
	md, err := repodata.ReadRepoMD(storedBody(t, h, root+"/repodata/"+RepoMD), untrusted.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	d, _ := md.Find(typ)
	return d.Location
}

// storedBody is the bytes of a stored item.
func storedBody(t *testing.T, h *formattest.Host, p string) []byte {
	t.Helper()
	ctx := context.Background()
	it, ok, err := h.Items().Stat(ctx, h.Ref(), formats.Path{Path: p})
	if err != nil || !ok {
		t.Fatalf("no stored %s: %v", p, err)
	}
	r, err := h.Items().Open(ctx, it)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_RPM_029_AMemberPathIsDecidedOnTheMembersVersionWithItsEpoch: a virtual repository's member path and its own path of a package
// are decided on the version the member's row gives, with its epoch, which the file's name does not carry, so that an endpoint whose
// rule hides epoch 1 hides the file its metadata do not list; an endpoint that exposes it serves it. A package the member stores and its
// lists name no longer is decided on the version it was stored with. A file whose row or stored package has another name than its file
// name needs both exposed, and a path two roots name needs each row exposed. Milliseconds; one package of a few hundred bytes.
func TestR_RPM_029_AMemberPathIsDecidedOnTheMembersVersionWithItsEpoch(t *testing.T) {
	a := newRemotePkg("libfoo", "1.0", "1.el10", "x86_64")
	row := a.row()
	row.EVR = "1:" + row.EVR
	member := repository.Repository{ID: "2", Name: qname.Repo{Project: "it", Key: "rpm-remote"}, Class: repository.Remote, Format: string(ID), Lifecycle: repository.Active}
	viaMember := remoteRoot + "/members/" + formats.MemberTag(2) + "/" + a.href
	renamed, elsewhere := row, a.row()
	renamed.Name = "other"
	elsewhere.Root = "another"
	stored := func(r rows.RemotePackage) []rows.PathVersion {
		return []rows.PathVersion{{Path: a.path(), Name: r.Name, EVR: r.EVR}}
	}
	inRange := func(expr string) []authz.ExposureRuleInput { return rangeRules("libfoo", expr) }
	onlyLibfoo := inRange(">=0")[:1]
	for _, c := range []struct {
		name   string
		rules  []authz.ExposureRuleInput
		listed []rows.RemotePackage
		stored []rows.PathVersion
		want   int
	}{
		{"listed, its epoch hidden", inRange("<1:0"), []rows.RemotePackage{row}, nil, http.StatusNotFound},
		{"listed, its epoch exposed", inRange(">=1:0"), []rows.RemotePackage{row}, nil, http.StatusOK},
		{"stored, its epoch hidden", inRange("<1:0"), nil, stored(row), http.StatusNotFound},
		{"stored, its epoch exposed", inRange(">=1:0"), nil, stored(row), http.StatusOK},
		{"listed under another name that is hidden", onlyLibfoo, []rows.RemotePackage{renamed}, nil, http.StatusNotFound},
		{"listed under another name, both exposed", inRange(">=0"), []rows.RemotePackage{renamed}, nil, http.StatusOK},
		{"stored under another name that is hidden", onlyLibfoo, nil, stored(renamed), http.StatusNotFound},
		{"stored under another name, both exposed", inRange(">=0"), nil, stored(renamed), http.StatusOK},
		{"two roots, the second one's epoch hidden", inRange("<1:0"), []rows.RemotePackage{elsewhere, row}, nil, http.StatusNotFound},
		{"two roots, both exposed", inRange(">=0"), []rows.RemotePackage{elsewhere, row}, nil, http.StatusOK},
	} {
		o := hostOptions()
		o.Class, o.RepoKey, o.Resolver = formats.Virtual, "all", packageResolver{member: formats.RepoRef{ID: 2, Name: member.Name, Class: formats.Remote, Format: ID}}
		o.Remote = &formattest.MemRemote{Artifacts: map[string][]byte{a.path(): a.body}}
		o.Endpoint = formats.EndpointFacts{Name: "customers", Rules: true, ExposureFingerprint: "fp"}
		o.ExposureRules = c.rules
		h := formattest.NewHost(New(), o)
		*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{member}, nil, 60)
		for _, r := range c.listed {
			twinOf(h).parsed(2, r.Root, r)
		}
		twinOf(h).remote.storedVersions = c.stored
		for _, p := range []string{viaMember, a.path()} {
			resp, err := h.Serve(context.Background(), http.MethodGet, p, nil, false)
			if err != nil {
				t.Fatal(err)
			}
			if resp.Code != c.want {
				t.Errorf("%s: GET %s: %d, want %d", c.name, p, resp.Code, c.want)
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
