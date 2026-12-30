package apk

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/apkindex"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/workmem"
)

// charges is a request's ticket of the memory guard: what is charged now, and what was charged in all; err refuses every charge.
type charges struct {
	mu         sync.Mutex
	held, over int64
	err        error
}

func (c *charges) ChargeWork(_ context.Context, n int64) (func(), error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return nil, c.err
	}
	c.held, c.over = c.held+n, c.over+n
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.held -= n
	}, nil
}

func (c *charges) now() (held, over int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.held, c.over
}

// askedPlan is vresolver that tells when the merge asks about a name, which it does with every member's entries in memory.
type askedPlan struct {
	vresolver
	ask func()
}

func (r askedPlan) KeepsAway(context.Context, *formats.Request, formats.RepoRef, string) (bool, error) {
	r.ask()
	return false, nil
}

// TestR_APK_015_AnIndexIsChargedWhileItsEntriesAreUsed: what an index decodes to stays charged to the request until its entries are no longer
// used: while a virtual repository merges its members and while an endpoint's cut is written, both given back at the end; and after a
// fill's PrepareFill, whose rows hold the index's text, until the fetch ends, but at once where the index is refused (SR-054). Unit
// tier, indexes of one to three packages.
func TestR_APK_015_AnIndexIsChargedWhileItsEntriesAreUsed(t *testing.T) {
	pkg := newRemotePkg("libfoo", "1.0-r0", "x86_64")
	path := remoteDir + "/" + IndexV2
	doc := indexV2("x86_64", upstreamKey(), pkg)

	t.Run("fill", func(t *testing.T) {
		for name, c := range map[string]struct {
			doc  []byte
			held bool
		}{
			"an index the keys verify": {doc, true},
			"one of another key":       {indexV2("x86_64", otherKey(), pkg), false},
			"no index":                 {[]byte("<html>"), false},
		} {
			guard := &charges{}
			_, err := remoteAdapter{f: New()}.PrepareFill(workmem.With(t.Context(), guard), formats.RemoteContext{Settings: keyMember(upstreamKey())},
				formats.Path{Path: path}, "", bytes.NewReader(c.doc), int64(len(c.doc)))
			if held, over := guard.now(); (err == nil) != c.held || (held > 0) != c.held || over == 0 {
				t.Errorf("%s: %v, %d bytes still charged of %d", name, err, held, over)
			}
		}
	})
	t.Run("virtual", func(t *testing.T) {
		guard := &charges{}
		var merging int64
		h := virtualOverRemote(t, map[string][]byte{path: doc, remoteDir + "/" + IndexV3: indexV3(upstreamKey(), pkg)}, func(m formats.RepoRef) formats.Resolver {
			return askedPlan{vresolver: vresolver{member: m}, ask: func() { merging, _ = guard.now() }}
		})
		r, err := h.Serve(workmem.With(t.Context(), guard), http.MethodGet, path, nil, false)
		if err != nil || r.Code != http.StatusOK {
			t.Fatalf("%v %v", r, err)
		}
		if held, _ := guard.now(); merging == 0 || held != 0 {
			t.Errorf("%d bytes charged while the members are merged, %d after the answer", merging, held)
		}
	})
	t.Run("cut", func(t *testing.T) {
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
		guard := &charges{}
		var signing int64
		tw := twinOf(h)
		tw.mu.Lock()
		tw.onSign = func() { signing, _ = guard.now() }
		tw.mu.Unlock()
		r, err := h.Serve(workmem.With(t.Context(), guard), http.MethodGet, testDir+"/"+IndexV2, nil, false)
		if err != nil || r.Code != http.StatusOK {
			t.Fatalf("%v %v", r, err)
		}
		if held, _ := guard.now(); signing == 0 || held != 0 {
			t.Errorf("%d bytes charged while the cut is signed, %d after the answer", signing, held)
		}
	})
}

// TestR_APK_015_ARefusalOfQuadersOwnIsNotTheIndexs: the guard's refusal and a request that ended leave the fill as they are, not as a 502
// of an index that does not read, and an index beyond the budget names Quader's bound (R-CUR-034). Unit tier, an index of one package.
func TestR_APK_015_ARefusalOfQuadersOwnIsNotTheIndexs(t *testing.T) {
	pkg := newRemotePkg("libfoo", "1.0-r0", "x86_64")
	busy := errs.E(errs.Unavailable, errs.CodeServerBusy, "no room")
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	for path, doc := range map[string][]byte{remoteDir + "/" + IndexV2: indexV2("x86_64", upstreamKey(), pkg), remoteDir + "/" + IndexV3: indexV3(upstreamKey(), pkg)} {
		for _, c := range []struct {
			ctx  context.Context
			want error
		}{{workmem.With(t.Context(), &charges{err: busy}), busy}, {ended, context.Canceled}} {
			_, err := remoteAdapter{f: New()}.PrepareFill(c.ctx, formats.RemoteContext{Settings: keyMember(upstreamKey())}, formats.Path{Path: path}, "", bytes.NewReader(doc), int64(len(doc)))
			if !errors.Is(err, c.want) || codeOf(err) == errs.CodeUpstreamError {
				t.Errorf("%s: %v, want %v", path, err, c.want)
			}
			frame, err := openIndex(doc, path != remoteDir+"/"+IndexV2, indexLimits, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := frame.decode(workmem.NewMeter(c.ctx, workStep).Add); !errors.Is(err, c.want) || codeOf(err) == errs.CodeUpstreamError {
				t.Errorf("the entries of %s: %v, want %v", path, err, c.want)
			}
		}
	}

	x, err := apkindex.Open(indexV2("x86_64", upstreamKey(), pkg), indexLimits)
	if err != nil {
		t.Fatal(err)
	}
	_, err = x.Decode(apkfile.NewBudget(100, nil))
	if b, _ := errs.BoundOf(unreadableIndex(err)); b.Key != errs.BoundAPKDecodedBytes {
		t.Errorf("an index beyond the budget names the bound %+v", b)
	}
}

// TestR_APK_017_AConnectionTestsIndexIsChargedToTheTest: what the connection test inflates and decodes of an index is charged with the
// test's charge, a v2 index and a v3 one, and an error of the charge ends the read. Unit tier, an index of one package.
func TestR_APK_017_AConnectionTestsIndexIsChargedToTheTest(t *testing.T) {
	pkg := newRemotePkg("libfoo", "1.0-r0", "x86_64")
	for file, doc := range map[string][]byte{IndexV2: indexV2("x86_64", upstreamKey(), pkg), IndexV3: indexV3(upstreamKey(), pkg)} {
		var charged int64
		a := formats.ProbeAnswer{
			Address: "https://apk.upstream.test/" + remoteDir + "/" + file, Status: http.StatusOK, Body: doc,
			Charge: func(n int64) error { charged += n; return nil },
		}
		if v := (remoteAdapter{f: New()}).ProbeVerify(a, keyMember(upstreamKey())); v.Code != "" || charged < apkfile.InfoBytes {
			t.Errorf("%s: %+v, %d bytes charged", file, v, charged)
		}
		asked := 0
		a.Charge = func(int64) error { asked++; return errors.New("no room") }
		if v := (remoteAdapter{f: New()}).ProbeVerify(a, keyMember(upstreamKey())); v.Code == "" || asked != 1 {
			t.Errorf("%s without room: %+v, asked %d times", file, v, asked)
		}
	}
}

// TestR_APK_004_AV3PackageIsChargedWhileItIsUsed: what a v3 package decodes to is charged to its request before it is held: to an upload and
// a check until they end, to a remote's fetch until the fetch ends, whose commit reads the package, but at once where the package is
// refused. A replica without room answers 503 server_busy and stores nothing: neither the package nor its upstream is at fault. Unit
// tier, packages of 200 bytes.
func TestR_APK_004_AV3PackageIsChargedWhileItIsUsed(t *testing.T) {
	body := v3Package("libfoo", "1.0-r0", "", "small")
	file := FileName("libfoo", "1.0-r0")
	busy := errs.E(errs.Unavailable, errs.CodeServerBusy, "no room")

	t.Run("upload", func(t *testing.T) {
		h := newHost(t)
		send := func(guard *charges) *formattest.Response {
			r, err := h.Serve(workmem.With(t.Context(), guard), http.MethodPut, testDir+"/"+file, bytes.NewReader(body), false,
				func(r *http.Request) { r.ContentLength = int64(len(body)) })
			if err != nil {
				t.Fatal(err)
			}
			return r
		}
		if r := send(&charges{err: busy}); r.Code != http.StatusServiceUnavailable || !bytes.Contains(r.Body.Bytes(), []byte(errs.CodeServerBusy)) {
			t.Errorf("without room: %d %s", r.Code, r.Body)
		}
		guard := &charges{}
		if r := send(guard); r.Code != http.StatusCreated {
			t.Fatalf("with room, after the refusal: %d %s", r.Code, r.Body)
		}
		if held, over := guard.now(); held != 0 || over == 0 {
			t.Errorf("%d bytes still charged of %d", held, over)
		}
	})
	t.Run("fetch", func(t *testing.T) {
		h := formattest.NewHost(New(), remoteHost())
		in, err := readPackage(bytes.NewReader(body), New().Descriptor().Limits, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := listed(h, remoteDir, remotePkg{body: body, info: in.info}); err != nil {
			t.Fatal(err)
		}
		for _, c := range []struct {
			name  string
			body  []byte
			guard *charges
			code  string
			held  bool
		}{
			{"the package the index lists", body, &charges{}, "", true},
			{"one it does not list", v3Package("libfoo", "1.0-r0", "", "other"), &charges{}, errs.CodeAPKIdentityMismatch, false},
			{"without room", body, &charges{err: busy}, errs.CodeServerBusy, false},
		} {
			_, err := remoteAdapter{f: New()}.InspectFill(workmem.With(t.Context(), c.guard), formats.RemoteContext{Repo: h.Repo(), Data: twinOf(h), Settings: keyMember(upstreamKey())},
				formats.Path{Path: remoteDir + "/" + file}, formattest.Spool(c.body))
			if held, _ := c.guard.now(); (err == nil) != (c.code == "") || (err != nil && codeOf(err) != c.code) || (held > 0) != c.held {
				t.Errorf("%s: %v, %d bytes charged", c.name, err, held)
			}
		}
	})
}

// TestR_APK_018_AMergesCopiesAreCharged: the entries and lists a merge copies are charged to its request until the merge ends, and the
// files and winners it returns with the caller's charge, which covers them; a refusal of either ends the merge as the guard's own. Unit
// tier, two members of one package each, and one of 4,000 entries in memory.
func TestR_APK_018_AMergesCopiesAreCharged(t *testing.T) {
	member := func(name string) mergePart {
		p := newRemotePkg(name, "1.0-r0", "x86_64")
		return mergePart{files: memberFiles(t, indexV2("x86_64", upstreamKey(), p), indexV3(upstreamKey(), p))}
	}
	parts := []mergePart{member("libfoo"), member("libbar")}
	merge := func(ctx context.Context, stays func(int64) error) (merged, error) {
		return mergeDirectory(ctx, "acme/apk-virtual "+mergeDir, mergeDir, indexFamily(IndexV2), parts, virtualSigner(), stays)
	}
	guard := &charges{}
	var stayed int64
	mg, err := merge(workmem.With(t.Context(), guard), func(n int64) error { stayed += n; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if returned := int64(cap(mg.files[0]) + cap(mg.files[1]) + 2*mapEntryBytes); stayed < returned {
		t.Errorf("%d bytes charged for %d returned", stayed, returned)
	}
	// One step for what the whole merge holds and one for each file's copies.
	if held, over := guard.now(); held != 0 || over != 3*workStep {
		t.Errorf("%d bytes still charged of %d, want none of %d", held, over, 3*workStep)
	}

	// Of many entries every copy counts: which are kept, the list and the names seen of the file, and the writer's sorted list.
	const many = 4000
	infos := make([]apkfile.Info, many)
	for i := range infos {
		infos[i] = apkfile.Info{Name: "p" + strconv.Itoa(i), Version: "1", Arch: "x86_64", Hash: []byte{1}}
	}
	large := []mergePart{{files: []*indexFile{{v2: &apkindex.Index{Packages: infos}}}}, member("libfoo")}
	guard = &charges{}
	if _, err := mergeDirectory(workmem.With(t.Context(), guard), "", mergeDir, []string{IndexV2}, large, virtualSigner(), nil); err != nil {
		t.Fatal(err)
	}
	if held, over := guard.now(); held != 0 || over < many*(2*mapEntryBytes+2*apkfile.InfoSize) {
		t.Errorf("%d bytes still charged of %d, want at least %d", held, over, many*(2*mapEntryBytes+2*apkfile.InfoSize))
	}

	busy := errs.E(errs.Unavailable, errs.CodeServerBusy, "no room")
	if _, err := merge(workmem.With(t.Context(), &charges{err: busy}), nil); !errors.Is(err, busy) || codeOf(err) != errs.CodeServerBusy {
		t.Errorf("without room for the copies: %v", err)
	}
	for _, room := range []int64{0, 2 * (mapEntryBytes + 64)} { // the winners, then a file
		left := room
		_, err := merge(t.Context(), func(n int64) error {
			if left -= n; left < 0 {
				return busy
			}
			return nil
		})
		if codeOf(err) != errs.CodeServerBusy {
			t.Errorf("without room beyond %d bytes for what stays: %v", room, err)
		}
	}
}

// TestR_APK_018_AVirtualsAnswerGivesItsChargesBack: a virtual repository's index and the lookup of a package's member hold what they merged
// until they are done with it and give all of it back; without room either is 503 server_busy. Unit tier, one member of one package.
func TestR_APK_018_AVirtualsAnswerGivesItsChargesBack(t *testing.T) {
	pkg := newRemotePkg("libfoo", "1.0-r0", "x86_64")
	docs := map[string][]byte{remoteDir + "/" + IndexV2: indexV2("x86_64", upstreamKey(), pkg), remoteDir + "/" + IndexV3: indexV3(upstreamKey(), pkg)}
	for _, path := range []string{remoteDir + "/" + IndexV2, remoteDir + "/" + FileName("libfoo", "1.0-r0")} {
		for _, busy := range []bool{false, true} {
			guard := &charges{}
			if busy {
				guard.err = errs.E(errs.Unavailable, errs.CodeServerBusy, "no room")
			}
			h := virtualOverRemote(t, docs, func(m formats.RepoRef) formats.Resolver { return vresolver{member: m} })
			r, err := h.Serve(workmem.With(t.Context(), guard), http.MethodGet, path, nil, false)
			if err != nil {
				t.Fatal(err)
			}
			held, over := guard.now()
			if held != 0 || (over == 0) != busy || (r.Code == http.StatusServiceUnavailable) != busy {
				t.Errorf("%s, busy %v: %d %s; %d bytes still charged of %d", path, busy, r.Code, r.Body, held, over)
			}
		}
	}
}
