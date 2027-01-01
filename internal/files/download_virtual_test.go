package files

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/malware"
	mgate "github.com/guided-traffic/quader/internal/malware/gate"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	rulestore "github.com/guided-traffic/quader/internal/remotecuration/rules/store"
	"github.com/guided-traffic/quader/internal/repository"
	sgate "github.com/guided-traffic/quader/internal/signatures/gate"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/enforce"
)

// throughGrants are grants that record the coordinates of the reads decided without an audit event.
type throughGrants struct {
	grants
	asked []authz.Coordinate
}

func (g *throughGrants) PathsAllowed(ctx context.Context, base authz.Coordinate, a authz.Action, paths []string, c authz.Classifier) ([]bool, error) {
	g.asked = append(g.asked, base)
	return g.grants.PathsAllowed(ctx, base, a, paths, c)
}

// packageVirtualFixture is a virtual repository "pkg-all" of a format with a protocol of its own over a remote member listed first and a
// local member: both hold left-pad's 1.0.0, the remote alone stores 2.0.0, the local member holds a folder where the remote stores
// nothing, a disabled local member holds 3.0.0, and the virtual repository holds one generated item of its own.
func packageVirtualFixture(t *testing.T, seam Formats) *Service {
	t.Helper()
	remote := member(1, "pkg-remote", "pkgfmt", repository.Remote)
	local := member(2, "pkg-local", "pkgfmt", repository.Local)
	off := member(3, "pkg-off", "pkgfmt", repository.Local)
	off.Disabled = true
	all := repository.Assemble(member(9, "pkg-all", "pkgfmt", repository.Virtual), []repository.Repository{remote, local, off}, nil, 0)
	st := &treeStore{paths: map[int64][]string{
		1: {"left-pad/-/left-pad-1.0.0.tgz", "left-pad/-/left-pad-2.0.0.tgz"},
		2: {"left-pad/-/left-pad-1.0.0.tgz", "left-pad/docs/"},
		3: {"left-pad/-/left-pad-3.0.0.tgz"},
		9: {"dists/index"},
	}}
	svc, err := New(Options{Items: st, Formats: seam, Repos: repos{"pkg-remote": remote, "pkg-local": local, "pkg-off": off, "pkg-all": all}})
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

// TestR_STOR_012_AFilesReadOfAVirtualRepositoryResolvesThroughItsMembers: GET /files/ of a virtual repository of a format with a
// protocol of its own serves the file its members store: a generated item of its own first, then the local members in their order and
// the remote members' stored files, the first whose file the caller may read, named by Quader-Resolved-From; a member the caller may
// not read, a disabled member and a member that holds a folder at the path are passed over, and a path no readable member stores is the
// 404 of a missing file. Each member's read is decided as an artifact read through the virtual repository (R-AUTHZ-009 rule 2). Unit
// tier, over the fake tree store, no bodies, milliseconds.
func TestR_STOR_012_AFilesReadOfAVirtualRepositoryResolvesThroughItsMembers(t *testing.T) {
	ctx := context.Background()
	file := func(p string) repository.Cleaned { return repository.Cleaned{Path: p} }
	for _, c := range []struct {
		name, path, want, from string
		hidden                 map[string]bool
	}{
		{"a local member before a remote one listed first", "left-pad/-/left-pad-1.0.0.tgz", "pkg-local", "pkg-local", nil},
		{"a remote member's stored file", "left-pad/-/left-pad-2.0.0.tgz", "pkg-remote", "pkg-remote", nil},
		{
			"a member whose file the caller may not read is passed over", "left-pad/-/left-pad-1.0.0.tgz", "pkg-remote", "pkg-remote",
			map[string]bool{"pkg-local:left-pad/-/left-pad-1.0.0.tgz": true},
		},
		{"the virtual repository's own generated item first", "dists/index", "pkg-all", "", nil},
	} {
		t.Run("R-STOR-012 "+c.name, func(t *testing.T) {
			svc := packageVirtualFixture(t, &packageSeam{})
			res, err := svc.Stat(ctx, caller2(&grants{access: access{allow: true}, hiddenPaths: c.hidden}), qr("pkg-all"), file(c.path))
			if err != nil || res.IsFolder || res.Repo.Name != qr(c.want) || res.Item.Repository != qr(c.want) || res.ResolvedFrom != c.from {
				t.Fatalf("got %v (item of %v, from %q, folder %v), err %v; want the file of %s from %q",
					res.Repo.Name, res.Item.Repository, res.ResolvedFrom, res.IsFolder, err, c.want, c.from)
			}
		})
	}
	for _, c := range []struct {
		name, path string
		hidden     map[string]bool
	}{
		{"a path no member stores", "left-pad/-/left-pad-9.0.0.tgz", nil},
		{"a file only a member the caller may not read stores", "left-pad/-/left-pad-2.0.0.tgz", map[string]bool{"pkg-remote:left-pad/-/left-pad-2.0.0.tgz": true}},
		{"a file only a disabled member holds", "left-pad/-/left-pad-3.0.0.tgz", nil},
		{"a folder a member holds is no file", "left-pad/docs", nil},
	} {
		t.Run("R-AUTHZ-016 "+c.name+" is the 404 of a missing file", func(t *testing.T) {
			svc := packageVirtualFixture(t, &packageSeam{})
			_, err := svc.Stat(ctx, caller2(&grants{access: access{allow: true}, hiddenPaths: c.hidden}), qr("pkg-all"), file(c.path))
			if errs.KindOf(err) != errs.NotFound {
				t.Fatalf("got %v, want the 404", err)
			}
		})
	}
	t.Run("R-AUTHZ-009 a member's read is decided as an artifact read through the virtual repository", func(t *testing.T) {
		svc := packageVirtualFixture(t, &packageSeam{})
		g := &throughGrants{grants: grants{access: access{allow: true}}}
		if _, err := svc.Stat(ctx, caller2(g), qr("pkg-all"), file("left-pad/-/left-pad-2.0.0.tgz")); err != nil {
			t.Fatal(err)
		}
		if len(g.asked) != 2 {
			t.Fatalf("asked %d members, want the local one and then the remote one: %+v", len(g.asked), g.asked)
		}
		for _, a := range g.asked {
			if a.Kind != authz.KindArtifact || a.Addressed != qr("pkg-all") || a.Listing || a.Package != "left-pad" {
				t.Errorf("asked %+v, want an artifact read of left-pad through pkg-all", a)
			}
		}
	})
	t.Run("R-EP-018 the subject of an endpoint with exposure rules is told no member, with nothing else set", func(t *testing.T) {
		const path = "left-pad/-/left-pad-2.0.0.tgz"
		for rules, want := range map[bool]string{false: "pkg-remote", true: ""} {
			svc := packageVirtualFixture(t, &packageSeam{})
			c := caller2(&grants{access: access{allow: true}})
			c.Subject.ExposureRules = rules
			res, err := svc.Stat(ctx, c, qr("pkg-all"), file(path))
			if err != nil || res.ResolvedFrom != want || res.Repo.Name != qr("pkg-remote") {
				t.Errorf("rules %v: from %q of %v, %v; want %q", rules, res.ResolvedFrom, res.Repo.Name, err, want)
			}
			if view, err := svc.Properties(ctx, c, qr("pkg-all"), path, nil); err != nil || view.ResolvedFrom != want {
				t.Errorf("rules %v: the properties from %q, %v; want %q", rules, view.ResolvedFrom, err, want)
			}
		}
	})
	t.Run("R-STOR-016 a description through the virtual repository is the item it serves", func(t *testing.T) {
		svc := packageVirtualFixture(t, &packageSeam{})
		everyone := caller2(&grants{access: access{allow: true}})
		if it, err := svc.ItemInfo(ctx, everyone, qr("pkg-all"), "dists/index"); err != nil || it.Repository != qr("pkg-all") {
			t.Fatalf("own item: got %v, err %v", it.Repository, err)
		}
		if it, err := svc.ItemInfo(ctx, everyone, qr("pkg-all"), "left-pad/docs"); err != nil || it.Repository != qr("pkg-local") || it.Kind != items.KindFolder {
			t.Fatalf("a member's folder: got %v %v, err %v", it.Repository, it.Kind, err)
		}
	})
}

// holder is a member of the walk's virtual repository that stores walkPath: what its store, its format, its rules and its signature
// gate say of the file. The zero one is a local member that serves it.
type holder struct {
	class  repository.Class  // "" is local
	item   func(*items.Item) // what the lookup reads with the file
	format error             // the format's serve check
	ruled  bool              // its delivery rules refuse the version
	gated  bool              // only artifacts with a verified signature are served from it
}

const (
	walkPath = "ui/-/ui-1.0.0.tgz"
	// signedOnly is the document of a repository that serves only artifacts with a verified signature.
	signedOnly = `{"signatures":{"onlyVerified":true}}`
)

// walkSeam answers each member's serve check, and walkStore each member's lookup; both note whom they were asked for.
type walkSeam struct {
	packageSeam
	holders map[string]holder
	asked   []string
}

func (s *walkSeam) ServeCheck(_ context.Context, repo repository.Repository, _ items.Item) error {
	s.asked = append(s.asked, repo.Name.Key)
	return s.holders[repo.Name.Key].format
}

type walkStore struct {
	store
	holders map[string]holder
	asked   []string
}

func (s *walkStore) Live(_ context.Context, ref items.RepoRef, path string) (items.Item, bool, error) {
	s.asked = append(s.asked, ref.Name.Key)
	h, ok := s.holders[ref.Name.Key]
	if !ok || path != walkPath {
		return items.Item{}, false, nil
	}
	it := items.Item{ID: 1, Repository: ref.Name, Path: path, Kind: items.KindFile, Malware: malware.Verdict{Known: true, State: malware.StateClean}}
	if h.item != nil {
		h.item(&it)
	}
	return it, true, nil
}

func (s *walkStore) LiveAll(ctx context.Context, ref items.RepoRef, keys []items.LiveKey) (map[string]items.Item, error) {
	return liveAll(ctx, s.Live, ref, keys)
}

// askedVerdicts is the store of a malware gate whose verdicts never arrive.
type askedVerdicts struct{ malware.Store }

func (askedVerdicts) Ask(context.Context, blob.Digest, int64, int64) error { return nil }

// walk is a virtual repository "walk" over holders, "m1" first, and what a read of it asked and recorded.
type walk struct {
	svc      *Service
	st       *walkStore
	seam     *walkSeam
	recorded []string // the repositories whose refusals by delivery rules were recorded
}

// newWalk builds a walk; doc is the virtual repository's document, and strict the installation that serves only what was checked for malware.
func newWalk(t *testing.T, doc string, strict bool, holders ...holder) *walk {
	t.Helper()
	build := func(id int64, key string, class repository.Class, doc string) repository.Repository {
		r, err := repository.Build(id, 1, qr(key), class, "filesfmt", []byte(doc), filesCatalog())
		if err != nil {
			t.Fatal(err)
		}
		r.Format = "pkgfmt" // the seam's format with package names
		return r
	}
	w := &walk{st: &walkStore{holders: map[string]holder{}}, seam: &walkSeam{holders: map[string]holder{}}}
	members := make([]repository.Repository, len(holders))
	for i, h := range holders {
		key, class, doc := fmt.Sprintf("m%d", i+1), cmp.Or(h.class, repository.Local), "{}"
		if h.gated {
			doc = signedOnly
		}
		m := build(int64(i+1), key, class, doc)
		if h.ruled {
			var err error
			m, err = repository.WithRules(m, rc.AllExceptBlocked, []rules.Rule{{Kind: rc.KindVersion, Name: "ui", Version: "1.0.0", Effect: rc.Block}}, rules.Canon{})
			if err != nil {
				t.Fatal(err)
			}
		}
		w.st.holders[key], w.seam.holders[key], members[i] = h, h, m
	}
	var err error
	w.svc, err = New(Options{
		Items: w.st, Formats: w.seam, Repos: repos{"walk": repository.Assemble(build(9, "walk", repository.Virtual, doc), members, nil, 0)},
		Malware:    mgate.New(mgate.Options{Enabled: true, Store: askedVerdicts{}, OnlyChecked: func() bool { return strict }}),
		Enforce:    enforce.New(enforce.Options{Enabled: true, States: noData{}}),
		Signatures: sgate.New(sgate.Options{Enabled: true, Store: refusedSignatures{}}),
		Refusals: rulestore.NewRecorder(rulestore.RecorderOptions{
			Refusals: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "refusals"}, []string{"repo", "reason", "kind"}),
			Label:    func(repo string) string { w.recorded = append(w.recorded, repo); return repo },
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// read is a GET of walkPath at the virtual repository's files address.
func (w *walk) read(ctx context.Context) (Resolved, error) {
	return w.svc.Stat(ctx, caller2(&grants{access: access{allow: true}}), qr("walk"), repository.Cleaned{Path: walkPath})
}

// refusedSignatures is noSignatures for a gate that lists what it refuses.
type refusedSignatures struct{ noSignatures }

func (refusedSignatures) RecordRefusal(context.Context, int64, [32]byte, string, sgate.Reason) error {
	return nil
}

func (refusedSignatures) GateFetches(context.Context, []int64, [][32]byte) ([]sgate.Fetch, error) {
	return nil, nil
}

// TestR_REPO_019_TheFilesAddressWalksItsMembersByTheOneRule: a read of /files/ through a virtual repository goes on to the next member
// that holds the path where the format's address does (R-REPO-019 step 7, storage.md R-STOR-012, Q-STOR-21500): past a local member at
// a miss the walk names, past a remote one also at a named failure of its stored copy and at an item its format holds back. Every other
// answer ends it. When no member serves, the first failure is the answer, then the first refusal, then 404; a refusal by delivery rules
// is recorded only as the answer; each member is asked once, and none after the one that serves. Unit tier, over a fake store, no
// bodies, milliseconds.
func TestR_REPO_019_TheFilesAddressWalksItsMembersByTheOneRule(t *testing.T) {
	const remote = repository.Remote
	state := func(s malware.State) func(*items.Item) {
		return func(it *items.Item) { it.Malware.State = s }
	}
	content := func(s string) func(*items.Item) {
		return func(it *items.Item) { it.ContentStatus = s }
	}
	blocked := func(it *items.Item) {
		it.VersionID, it.Policy = 7, vuln.Policy{Enabled: true, BlockMalicious: true, Enforcement: vuln.EnforceBlocks}
		it.Block = vuln.BlockRow{FindingID: "f", AdvisoryID: "MAL-1", Kind: advisory.KindMalicious, Status: vuln.StatusNeedsTriage}
	}
	withdrawn := errs.E(errs.NotFound, errs.CodeOCIManifestUnknown, "withdrawn")
	mismatch := errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "contradicted")
	timeout := errs.E(errs.UpstreamTimeout, errs.CodeUpstreamTimeout, "no answer in time")
	unverified := errs.E(errs.Forbidden, errs.CodeGoNotVerified, "not verified", errs.WithHeldBack())
	serves := holder{class: remote}
	for _, c := range []struct {
		name     string
		holders  []holder
		from     string // the member that serves, "" for none
		code     string // the answer when none serves
		recorded string // the member whose refusal by delivery rules is recorded, "" for none
		virtual  string // the virtual repository's document, "" for an empty one
		strict   bool   // the installation serves only what was checked for malware
		asked    int    // the members looked up, 0 for all
	}{
		{name: "the first holder serves and no other is asked", holders: []holder{{}, serves}, from: "m1", asked: 1},
		{name: "a local member's withdrawn version", holders: []holder{{format: withdrawn}, serves}, from: "m2"},
		{name: "a remote member's withdrawn version", holders: []holder{{class: remote, format: withdrawn}, serves}, from: "m2"},
		{name: "a remote member's delivery rules", holders: []holder{{class: remote, ruled: true}, serves}, from: "m2"},
		{name: "a failed check of a remote member's stored copy", holders: []holder{{class: remote, format: mismatch}, serves}, from: "m2"},
		{name: "a remote member's lost object", holders: []holder{{class: remote, item: content("missing")}, serves}, from: "m2"},
		{name: "a remote member's damaged object", holders: []holder{{class: remote, item: content("corrupt")}, serves}, from: "m2"},
		{name: "a version a remote member's format holds back", holders: []holder{{class: remote, format: unverified}, serves}, from: "m2"},
		{name: "three members passed", holders: []holder{{format: withdrawn}, {class: remote, format: mismatch}, {class: remote, ruled: true}, serves}, from: "m4"},

		{name: "a local member's lost object ends the walk", holders: []holder{{item: content("missing")}, serves}, code: errs.CodeContentUnavailable, asked: 1},
		{name: "a local member's failed check ends the walk", holders: []holder{{format: mismatch}, serves}, code: errs.CodeUpstreamIntegrityMismatch, asked: 1},
		{name: "malware found ends the walk", holders: []holder{{class: remote, item: state(malware.StateInfected)}, serves}, code: errs.CodeMalwareFound, asked: 1},
		{name: "malware found is said before the rules", holders: []holder{{class: remote, ruled: true, item: state(malware.StateInfected)}, serves}, code: errs.CodeMalwareFound, asked: 1},
		{name: "not checked for malware ends the walk", holders: []holder{{class: remote, item: state(malware.StateFailed)}, serves}, strict: true, code: errs.CodeMalwareNotChecked, asked: 1},
		{name: "a pending answer ends the walk", holders: []holder{{class: remote, item: state(malware.StatePending)}, serves}, strict: true, code: errs.CodeMalwareCheckPending, asked: 1},
		{name: "the vulnerability block ends the walk", holders: []holder{{class: remote, item: blocked}, serves}, code: errs.CodeVulnerabilityBlocked, asked: 1},
		{name: "a member's signature gate ends the walk", holders: []holder{{gated: true}, serves}, code: errs.CodeSignatureNotVerified, asked: 1},
		{name: "the virtual repository's signature gate decides the member reached", holders: []holder{{class: remote, ruled: true}, serves, serves}, virtual: signedOnly, code: errs.CodeSignatureNotVerified, asked: 2},
		{name: "a refusal no rule names ends the walk", holders: []holder{{class: remote, format: errs.E(errs.Forbidden, "a_check_not_yet_written", "x")}, serves}, code: "a_check_not_yet_written", asked: 1},
		{name: "a gate's answer after a passed refusal is the answer", holders: []holder{{class: remote, ruled: true}, {class: remote, item: blocked}}, code: errs.CodeVulnerabilityBlocked},

		{name: "the first failure before a refusal", holders: []holder{{class: remote, ruled: true}, {class: remote, format: timeout}, {class: remote, format: mismatch}}, code: errs.CodeUpstreamTimeout},
		{name: "a refusal by the rules before 404", holders: []holder{{format: withdrawn}, {class: remote, ruled: true}}, code: errs.CodeNotAllowedInRepository, recorded: "m2"},
		{name: "the first refusal of two", holders: []holder{{class: remote, format: unverified}, {class: remote, ruled: true}}, code: errs.CodeGoNotVerified},
		{name: "two members whose rules refuse are one refusal", holders: []holder{{class: remote, ruled: true}, {class: remote, ruled: true}}, code: errs.CodeNotAllowedInRepository, recorded: "m1"},
		{name: "the 404 of a missing file when every version is withdrawn", holders: []holder{{format: withdrawn}, {class: remote, format: withdrawn}}, code: errs.CodeNotFound},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWalk(t, cmp.Or(c.virtual, "{}"), c.strict, c.holders...)
			res, err := w.read(t.Context())
			if codeOf(err) != c.code || (err == nil) != (c.from != "") || res.ResolvedFrom != c.from || err == nil && res.Repo.Name != qr(c.from) {
				t.Fatalf("served by %q, answer %v; want %q, %q", res.ResolvedFrom, err, c.from, c.code)
			}
			want, recorded := []string{"walk"}, []string(nil) // the virtual repository's own items first
			for i := range cmp.Or(c.asked, len(c.holders)) {
				want = append(want, fmt.Sprintf("m%d", i+1))
			}
			if !slices.Equal(w.st.asked, want) {
				t.Errorf("looked up %v, want %v", w.st.asked, want)
			}
			if once := slices.Compact(slices.Clone(w.seam.asked)); len(once) != len(w.seam.asked) {
				t.Errorf("the serve checks asked %v, want each member once", w.seam.asked)
			}
			if c.recorded != "" {
				recorded = []string{qr(c.recorded).String()}
			}
			if !slices.Equal(w.recorded, recorded) {
				t.Errorf("recorded the refusals of %v, want %v", w.recorded, recorded)
			}
		})
	}

	t.Run("a request that ended asks no further member", func(t *testing.T) {
		w := newWalk(t, "{}", false, holder{class: remote, format: mismatch}, serves)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := w.read(ctx); codeOf(err) != errs.CodeUpstreamIntegrityMismatch || !slices.Equal(w.st.asked, []string{"walk", "m1"}) {
			t.Fatalf("%v, looked up %v", err, w.st.asked)
		}
	})
}
