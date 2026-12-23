package apk

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/apkindex"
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
