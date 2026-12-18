package apk

import (
	"bytes"
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/dirindex"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// What an endpoint with exposure rules serves of apk's indexes (R-APK-025, Q-APK-74 to Q-APK-76): the fixture of the kit's checks 29 and
// 35, and the unit test of the cut. Packages of about 575 bytes built in memory, the twin's key of 2,048 bits.

// indexed publishes the indexes of a directory as the job apk-index does (R-APK-009), from the twin's live rows of the Host's
// repository, signed with the twin's key: the kit's Host runs no job.
func indexed(dir string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		ctx := context.Background()
		tw := twinOf(h)
		pkgs, err := tw.DirPackages(ctx, h.Ref().ID, dir)
		if err != nil {
			return err
		}
		signers, err := tw.Signers(ctx, h.Ref().ID)
		if err != nil {
			return err
		}
		ix, err := dirindex.Render(dirindex.Description(h.Repo().Name.String(), dir), dir, pkgs, signers)
		if err != nil {
			return err
		}
		h.PutItem(dir+"/"+IndexV2, dirindex.MediaV2, ix.V2)
		h.PutItem(dir+"/"+IndexV3, dirindex.MediaV3, ix.V3)
		return nil
	}
}

// reachEntries is what apk reads of an index check 35 serves (R-APK-007, R-APK-008): its entries, one "<name> <version>" a line, from the
// compressed and signed file.
func reachEntries(p string, doc []byte, _ func(string) (*formattest.Response, error)) (string, error) {
	f, err := readIndexFile(doc, !strings.HasSuffix(p, "/"+IndexV2), indexLimits)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, e := range f.entries() {
		b.WriteString(e.Name + " " + e.Version + "\n")
	}
	return b.String(), nil
}

// localMember is the local member of check 35's virtual repository: its indexes are the Host's items, which the kit keeps by path.
var localMember = formats.RepoRef{ID: 7, Name: qname.Repo{Project: "it", Key: "apk-local"}, Class: formats.Local, Format: ID}

// memberPlan plans the members a test names for every path, and keeps no name away from them (R-REPO-019, R-REPO-023).
type memberPlan struct {
	proceedResolver
	members []formats.PlannedMember
}

func (r memberPlan) Plan(context.Context, *formats.Request, formats.Path, formats.PathInfo) (*formats.VirtualPlan, error) {
	return &formats.VirtualPlan{Admitted: true, Members: r.members}, nil
}

func (memberPlan) KeepsAway(context.Context, *formats.Request, formats.RepoRef, string) (bool, error) {
	return false, nil
}

// exposureFixture is the kit's Exposure fixture (checks 29 and 35): the ranges of apk's order; the local class's two indexes of the
// directory over the View fixture's versions, cut on an endpoint whose rule hides 1.1-r0; and a virtual repository over a local member
// whose indexes list libfoo 1.0-r0 and 2.0-r0, merged on an endpoint whose rule hides 2.0-r0. A remote is exposed whole (Q-APK-75), so
// the kit holds none of its documents to a rule.
func exposureFixture(dir string) *formattest.ExposureFixture {
	docs := []string{dir + "/" + IndexV2, dir + "/" + IndexV3}
	foo1, foo2, tool := newRemotePkg("libfoo", "1.0-r0", "x86_64"), newRemotePkg("libfoo", "2.0-r0", "x86_64"), newRemotePkg("tool", "3.0-r0", "x86_64")
	return &formattest.ExposureFixture{
		Ranges: []formattest.ExposureRange{
			{Range: ">=1.0-r0 <2", In: []string{"1.0-r0", "1.0-r1", "1.0_p1", "1.9.9", "1.0a"}, Out: []string{"2", "0.9", "1.0_rc1", "1.0", "2.0_alpha1"}},
			{Range: "=1.0-r0", In: []string{"1.0-r0"}, Out: []string{"1.0-r1", "1.0"}},
			{Range: ">9f-r0", In: []string{"9g-r0", "10"}, Out: []string{"9f-r0", "9e"}},
		},
		Refused:   []string{"", ">=v1.0", ">=1.0  <2", "~1.0", ">= 1.0", ">=1.0-rx", ">=1.0 " + strings.Repeat("<9.9.9 ", 40)},
		Documents: docs,
		Hidden:    "1.1-r0",
		Seed:      indexed(dir),
		Reach:     reachEntries,
		Virtual: &formattest.ExposedVirtual{
			Edit: func(o *formattest.HostOptions) {
				o.Members = []repository.Repository{{
					ID: "7", Name: localMember.Name, Class: localMember.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1,
				}}
				o.Resolver = memberPlan{members: []formats.PlannedMember{{Member: localMember, Tier: formats.TierLocal}}}
			},
			Seed: func(h *formattest.Host) error {
				h.PutItem(docs[0], dirindex.MediaV2, indexV2("x86_64", upstreamKey(), foo1, foo2, tool))
				h.PutItem(docs[1], dirindex.MediaV3, indexV3(upstreamKey(), foo1, foo2, tool))
				return nil
			},
			Package: "libfoo", Versions: []string{"1.0-r0", "2.0-r0"}, Hidden: "2.0-r0", Documents: docs,
		},
	}
}

// TestR_APK_025_AnEndpointWithRulesServesTheIndexesCutToWhatItExposes: on an endpoint whose rule exposes libfoo below 2, a local
// repository's two indexes list libfoo 1.0-r0 alone, verify with the repository's key and keep the published description; the files
// of libfoo 2.0_rc1-r0 and libbar answer 404, the keys 200; a client that holds the cut gets 304; a rule that exposes everything serves
// the published indexes byte for byte, signatures included. A remote takes no rule that narrows it, with the reason, and a rule that
// exposes it whole serves its upstream's index byte for byte (Q-APK-75). Milliseconds; four packages of about 575 bytes.
func TestR_APK_025_AnEndpointWithRulesServesTheIndexesCutToWhatItExposes(t *testing.T) {
	expect := func(t *testing.T, h *formattest.Host, on string, want map[string]int) {
		t.Helper()
		for p, code := range want {
			if got := must(get(h, p)).Code; got != code {
				t.Errorf("%s answers %s with %d, want %d", on, p, got, code)
			}
		}
	}
	file := func(dir, name, v string) string { return dir + "/" + FileName(name, v) }
	const ok, hidden = http.StatusOK, http.StatusNotFound
	below2 := "<2"
	t.Run("local", func(t *testing.T) {
		h := newHost(t)
		for _, p := range [][2]string{{"libfoo", "1.0-r0"}, {"libfoo", "2.0_rc1-r0"}, {"libbar", "1.0-r0"}} {
			if err := uploaded(testDir, p[0], p[1], "x86_64")(h); err != nil {
				t.Fatal(err)
			}
		}
		if err := indexed(testDir)(h); err != nil {
			t.Fatal(err)
		}
		v2, v3 := testDir+"/"+IndexV2, testDir+"/"+IndexV3
		published := [2][]byte{must(get(h, v2)).Body.Bytes(), must(get(h, v3)).Body.Bytes()}
		keys := []string{"-/keys/", "-/keys/" + testKeyName}
		h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true}, authz.ExposureRuleInput{
			Name: "libfoo-below-2", Enabled: true, Packages: authz.PatternLists{Include: []string{"libfoo"}},
			Versions: authz.VersionLists{Range: &below2},
		})
		expect(t, h, "the endpoint", map[string]int{
			file(testDir, "libfoo", "1.0-r0"): ok, file(testDir, "libfoo", "2.0_rc1-r0"): hidden, file(testDir, "libbar", "1.0-r0"): hidden,
			keys[0]: ok, keys[1]: ok,
		})
		for _, p := range []string{v2, v3} {
			r := must(get(h, p))
			if r.Code != http.StatusOK {
				t.Fatalf("%s = %d %s", p, r.Code, r.Body.String())
			}
			f, names := mergedEntries(t, r.Body.Bytes(), p == v3)
			if !slices.Equal(names, []string{"libfoo-1.0-r0@" + string(entryHash(f, "libfoo")[:2])}) {
				t.Errorf("%s lists %q, want libfoo 1.0-r0 alone", p, names)
			}
			if d := description(f); d != "it/main v3.25/main" {
				t.Errorf("%s describes itself as %q, want the repository's", p, d)
			}
			lm := r.Header().Get("Last-Modified")
			again := must(h.Serve(context.Background(), http.MethodGet, p, nil, false, func(rq *http.Request) { rq.Header.Set("If-Modified-Since", lm) }))
			if lm == "" || again.Code != http.StatusNotModified {
				t.Errorf("a client holding the cut of %s (Last-Modified %q) gets %d, want 304", p, lm, again.Code)
			}
		}
		h.UseEndpoint(t, formats.EndpointFacts{Name: "everything", Rules: true}, authz.ExposureRuleInput{Name: "all", Enabled: true})
		for i, p := range []string{v2, v3} {
			if r := must(get(h, p)); r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), published[i]) {
				t.Errorf("%s on an endpoint that exposes everything = %d, not the published file byte for byte", p, r.Code)
			}
		}
	})
	t.Run("remote", func(t *testing.T) {
		foo, bar := newRemotePkg("libfoo", "1.0-r0", "x86_64"), newRemotePkg("libbar", "1.0-r0", "x86_64")
		index, fooFile, barFile := remoteDir+"/"+IndexV2, file(remoteDir, "libfoo", "1.0-r0"), file(remoteDir, "libbar", "1.0-r0")
		doc := indexV2("x86_64", upstreamKey(), foo, bar)
		o := remoteHost()
		o.Class, o.RemoteURL = formats.Remote, "https://apk.upstream.test/"
		o.Remote = &formattest.MemRemote{Docs: map[string][]byte{index: doc}, Artifacts: map[string][]byte{fooFile: foo.body, barFile: bar.body}}
		h := formattest.NewHost(New(), o)
		if err := listed(h, remoteDir, foo, bar); err != nil {
			t.Fatal(err)
		}
		err := h.SetEndpoint(formats.EndpointFacts{Name: "customers", Rules: true}, authz.ExposureRuleInput{
			Name: "libfoo", Enabled: true, Packages: authz.PatternLists{Include: []string{"libfoo"}},
		})
		if err == nil || !strings.Contains(err.Error(), "dimension_not_supported") || !strings.Contains(err.Error(), wholeRemote) {
			t.Fatalf("a rule that narrows a remote is taken or refused for another reason: %v", err)
		}
		h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true}, authz.ExposureRuleInput{Name: "the-mirror", Enabled: true})
		expect(t, h, "the endpoint that exposes the remote whole", map[string]int{fooFile: ok, barFile: ok})
		if r := must(get(h, index)); r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), doc) {
			t.Errorf("the remote's index on the endpoint = %d, not the upstream's byte for byte", r.Code)
		}
	})
}

// entryHash is the identity an index lists of a package name.
func entryHash(f *indexFile, name string) []byte {
	for _, e := range f.entries() {
		if e.Name == name {
			return e.Hash
		}
	}
	return []byte{0, 0}
}

// description is what an index describes itself as.
func description(f *indexFile) string {
	if f.v3 != nil {
		return f.v3.Description
	}
	return f.v2.Description
}

// TestR_APK_025_ConcurrentFirstRequestsOfACutAreCutAndSignedOnce: two first requests of a directory's indexes on an endpoint with rules,
// the second while the first cuts, are one cut and one signature, and both get it (Q-APK-74, Q-ARCH-1360). The kit's Host joins renders
// in flight as a replica's cache does. Milliseconds; two packages of about 575 bytes.
func TestR_APK_025_ConcurrentFirstRequestsOfACutAreCutAndSignedOnce(t *testing.T) {
	h := newHost(t)
	for _, v := range []string{"1.0-r0", "2.0-r0"} {
		if err := uploaded(testDir, "libfoo", v, "x86_64")(h); err != nil {
			t.Fatal(err)
		}
	}
	if err := indexed(testDir)(h); err != nil {
		t.Fatal(err)
	}
	below2 := "<2"
	h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true}, authz.ExposureRuleInput{
		Name: "libfoo-below-2", Enabled: true, Packages: authz.PatternLists{Include: []string{"libfoo"}},
		Versions: authz.VersionLists{Range: &below2},
	})
	tw := twinOf(h)
	var signs atomic.Int32
	entered, release := make(chan struct{}, 2), make(chan struct{})
	tw.mu.Lock()
	tw.onSign = func() {
		signs.Add(1)
		entered <- struct{}{}
		<-release
	}
	tw.mu.Unlock()
	paths := []string{testDir + "/" + IndexV2, testDir + "/" + IndexV3}
	answers := make([]*formattest.Response, len(paths))
	fails := make([]error, len(paths))
	var wg sync.WaitGroup
	serve := func(i int) { wg.Go(func() { answers[i], fails[i] = get(h, paths[i]) }) }
	serve(0)
	<-entered // the first request cuts and signs
	serve(1)
	deadline := time.Now().Add(5 * time.Second)
	for h.RenderWaiters() == 0 && len(entered) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	close(release)
	wg.Wait()
	for i, p := range paths {
		if fails[i] != nil || answers[i].Code != http.StatusOK {
			t.Fatalf("%s: %v %v", p, answers[i], fails[i])
		}
		if _, names := mergedEntries(t, answers[i].Body.Bytes(), i == 1); len(names) != 1 {
			t.Errorf("%s lists %q, want libfoo 1.0-r0 alone", p, names)
		}
	}
	if n := signs.Load(); n != 1 {
		t.Errorf("two concurrent first requests cut and signed %d times, want once", n)
	}
}
