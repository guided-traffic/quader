package files

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/malware"
	mgate "github.com/guided-traffic/quader/internal/malware/gate"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/servefacts"
	sgate "github.com/guided-traffic/quader/internal/signatures/gate"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/enforce"
)

var _ CopyStore = (*sourceStore)(nil)

// sourceStore is an item store whose source holds the files of byPath, each a unit of its own or, with version set, all of them one
// version; ran are the units the transaction was handed.
type sourceStore struct {
	store
	version *items.CopyVersion
	ran     []items.CopyUnit
	// replaced is how many more transactions find a document replaced that the plan read; planned counts the plans, each of which hands its
	// number on as what it read.
	replaced, planned int
	// document makes heldPath a document the source stores, which is no item.
	document bool
}

func (s *sourceStore) plan(ctx context.Context, see func(context.Context, []items.Child) ([]items.Sight, error)) (items.CopyPlan, error) {
	var p items.CopyPlan
	paths := slices.Sorted(maps.Keys(s.byPath))
	sight := make([]items.Sight, len(paths))
	if see != nil {
		rows := make([]items.Child, len(paths))
		for i, path := range paths {
			rows[i] = items.Child{Abs: path, Kind: items.KindFile}
		}
		var err error
		if sight, err = see(ctx, rows); err != nil {
			return p, err
		}
	}
	for i, path := range paths {
		if sight[i] == items.SightKept {
			continue
		}
		it := s.byPath[path]
		f := items.CopyFile{ID: it.ID, Source: path, Target: path, SHA256: it.Digest[:], Size: it.Size, Generated: it.Generated}
		if s.document && path == heldPath {
			f = items.CopyFile{Source: path, Target: path, SHA256: it.Digest[:], Size: it.Size, Document: true, ContentStatus: it.ContentStatus}
		}
		if s.version != nil && len(p.Units) == 1 {
			p.Units[0].Files = append(p.Units[0].Files, f)
			continue
		}
		p.Units = append(p.Units, items.CopyUnit{Key: path, Version: s.version, Files: []items.CopyFile{f}})
	}
	p.Items = len(paths)
	if s.planned++; s.version != nil && len(p.Units) == 1 {
		p.Units[0].Files[0].Read = s.planned
	}
	return p, nil
}

func (s *sourceStore) PlanCopy(ctx context.Context, spec items.PlanSpec) (items.CopyPlan, error) {
	return s.plan(ctx, spec.See)
}

func (s *sourceStore) PlanVersion(ctx context.Context, _ items.RepoRef, _ items.CopyVersion) (items.CopyPlan, error) {
	return s.plan(ctx, nil)
}

func (s *sourceStore) Copy(_ context.Context, spec items.CopySpec) (items.CopyResult, error) {
	s.ran = append(s.ran, spec.Units...)
	if s.replaced > 0 {
		s.replaced--
		return items.CopyResult{}, errs.DocumentChanged()
	}
	return items.CopyResult{Files: len(sourceFiles(spec.Units))}, nil
}

func (*sourceStore) EnqueueJob(context.Context, jobs.EnqueueSpec) (items.DeleteResult, error) {
	return items.DeleteResult{}, nil
}

func (*sourceStore) MaxSyncItems() int { return 200 }
func (*sourceStore) BatchSize() int    { return 10 }

// rights answers the decision point per repository and action: denied are "<action> <repository key> <path prefix>", hidden the
// repository the caller may not know, hides one whose refused read is hidden while other actions may be held. A refused write is a 403
// whatever else the caller holds, as in authz (R-AUTHZ-016).
type rights struct {
	*access
	denied []string
	hidden string
	hides  string
	// nobody is a caller without a credential: whatever is asked is a 401, for a missing repository as well.
	nobody bool
	// quiet are the coordinates asked without a record, and quietErr the refusal to answer such a question. What Decide was asked is in
	// decides of access.
	quiet    []authz.Coordinate
	quietErr error
}

// records are the refusals Decide was asked for, as "<action> <repository key> <path>".
func (r *rights) records() []string {
	var out []string
	for _, c := range r.decides {
		for _, a := range c.Actions {
			if !r.allows(a, c.Repository, c.Path) {
				out = append(out, strings.TrimSpace(string(a)+" "+c.Repository.Key+" "+c.Path))
			}
		}
	}
	return out
}

func (r *rights) allows(a authz.Action, repo qname.Repo, path string) bool {
	if repo.Key == r.hidden || r.nobody {
		return false
	}
	for _, d := range r.denied {
		f := strings.Fields(d)
		if f[0] == string(a) && f[1] == repo.Key && (len(f) == 2 || strings.HasPrefix(path, f[2])) {
			return false
		}
	}
	return true
}

func (r *rights) Decide(_ context.Context, c authz.Coordinate) authz.Decision {
	r.decides = append(r.decides, c)
	for _, a := range c.Actions {
		switch {
		case r.allows(a, c.Repository, c.Path):
		case r.nobody:
			return authz.Decision{Outcome: authz.DenyUnauthenticated, Reason: authz.ReasonUnauthenticated}
		case a == authz.Read && (c.Repository.Key == r.hidden || c.Repository.Key == r.hides):
			return authz.Decision{Outcome: authz.DenyHidden}
		default:
			return authz.Decision{Outcome: authz.DenyVisible, Reason: authz.ReasonNoGrant}
		}
	}
	return authz.Decision{Outcome: authz.Allow}
}

func (r *rights) PathsAllowed(_ context.Context, base authz.Coordinate, a authz.Action, paths []string, classify authz.Classifier) ([]bool, error) {
	if r.quietErr != nil {
		return nil, r.quietErr
	}
	out := make([]bool, len(paths))
	for i, p := range paths {
		at := base
		if at.Actions, at.Path, at.Package, at.Version = []authz.Action{a}, p, "", ""; classify != nil {
			at.Package, at.Version = classify(p)
		}
		r.quiet = append(r.quiet, at)
		out[i] = r.allows(a, base.Repository, p)
	}
	return out, nil
}

// noData is a data state in which no ecosystem's advisories were ever imported completely.
type noData struct{}

func (noData) State(string) advisory.DataState { return advisory.DataState{} }

// sourceSeam is the format of the copy tests: it gives the paths of "copier" and "signed" a package and a version, its serve check
// answers hides for heldPath, and "signed" is a format whose signing tools read the artifact first.
type sourceSeam struct {
	copySeam
	hides error
}

func (s *sourceSeam) Classify(repo repository.Repository, p repository.Cleaned) PathClass {
	if repo.Format == "copier" || repo.Format == "signed" {
		repo.Format = "pkgfmt"
	}
	return s.packageSeam.Classify(repo, p)
}

func (s *sourceSeam) DeliverySubject(repo repository.Repository, path, pkg string, _ servefacts.Facts) servefacts.Subject {
	return servefacts.Subject{Package: pkg, Version: s.Classify(repo, repository.Cleaned{Path: path}).Version, Known: true, Read: true}
}

func (s *sourceSeam) ServeCheck(_ context.Context, _ repository.Repository, it items.Item) error {
	if it.Path == heldPath {
		return s.hides
	}
	return nil
}

func (s *sourceSeam) CopyFacts(repo repository.Repository) CopyFacts {
	f := s.copySeam.CopyFacts(repo)
	f.ReadToSign = repo.Format == "signed"
	return f
}

// noSignatures is the store of a signature gate that knows no signature of anything.
type noSignatures struct{ sgate.Store }

func (noSignatures) GateSnapshot(context.Context) (*sgate.Snapshot, error) {
	return &sgate.Snapshot{}, nil
}

func (noSignatures) GateRows(context.Context, string, []int64, [][32]byte) ([]sgate.Row, error) {
	return nil, nil
}

func (noSignatures) GateReleased(context.Context, int64, [][32]byte) (map[[32]byte]bool, error) {
	return nil, nil
}

const heldPath, freePath = "ui/-/ui-1.0.0.tgz", "ui/-/ui-0.9.0.tgz"

// heldSource is a service whose repository "held" (local, or a remote with rules that block ui 1.0.0) holds heldPath as the item says
// and freePath, and whose generic repository "open" takes any file.
func heldSource(t *testing.T, held items.Item, source, target func(*repository.Repository), strict bool, more ...func(*Options)) (*Service, *sourceStore) {
	t.Helper()
	held.Path, held.Kind = heldPath, items.KindFile
	st := &sourceStore{store: store{byPath: map[string]items.Item{heldPath: held, freePath: {
		ID: 2, Path: freePath, Kind: items.KindFile, Size: 1, Malware: malware.Verdict{Known: true, State: malware.StateClean},
	}}}}
	src := repository.Repository{ID: "1", Name: qr("held"), Class: repository.Local, Format: "copier"}
	tgt := repository.Repository{ID: "2", Name: qr("open"), Class: repository.Local, Format: "generic"}
	if source != nil {
		source(&src)
	}
	if target != nil {
		target(&tgt)
	}
	o := Options{
		Items: st, Formats: &sourceSeam{}, Repos: repos{"held": src, "open": tgt},
		Malware:    mgate.New(mgate.Options{Enabled: true, Store: &askedStore{}, OnlyChecked: func() bool { return strict }}),
		Enforce:    enforce.New(enforce.Options{Enabled: true, States: noData{}}),
		Signatures: sgate.New(sgate.Options{Enabled: true, Store: noSignatures{}}),
	}
	for _, f := range more {
		if f != nil {
			f(&o)
		}
	}
	svc, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	return svc, st
}

// TestR_STOR_019_ACopyTakesNothingADownloadWouldNotServe: a copy and a move of a file the source would not serve the caller now refuse
// it with the code its download answers, for each gate of a download, and take the file beside it (SR-030): malware found, not checked and
// being checked, an open block, the delivery rules, the source's patterns, the format's own serve check, stored bytes that are missing or
// damaged. Unit tier, a store of two rows, no bodies, microseconds.
func TestR_STOR_019_ACopyTakesNothingADownloadWouldNotServe(t *testing.T) {
	verdict := func(s malware.State) items.Item {
		return items.Item{ID: 1, Size: 1, Malware: malware.Verdict{Known: true, State: s}}
	}
	clean := verdict(malware.StateClean)
	blocked := clean
	blocked.VersionID, blocked.Policy = 7, vuln.Policy{Enabled: true, BlockMalicious: true, Enforcement: vuln.EnforceBlocks}
	blocked.Block = vuln.BlockRow{FindingID: "f", AdvisoryID: "MAL-1", Kind: advisory.KindMalicious, Status: vuln.StatusNeedsTriage}
	missing := clean
	missing.VersionID = 7
	missing.Policy = vuln.Policy{Enabled: true, Enforcement: vuln.EnforceBlocks, OnMissingData: vuln.MissingBlock, Covered: true, Ecosystem: "npm"}
	ruled := func(r *repository.Repository) {
		r.Class = repository.Remote
		with, err := repository.WithRules(*r, rc.AllExceptBlocked, []rules.Rule{{Kind: rc.KindVersion, Name: "ui", Version: "1.0.0", Effect: rc.Block}}, rules.Canon{})
		if err != nil {
			t.Fatal(err)
		}
		*r = with
	}
	inState := func(status string) items.Item {
		it := clean
		it.ContentStatus = status
		return it
	}
	narrowed := func(r *repository.Repository) { *r = built(t, "filesfmt", `{"excludePatterns":["ui/-/ui-1*"]}`) }
	hidden := func(err error) func(*Options) {
		return func(o *Options) { o.Formats = &sourceSeam{hides: err} }
	}
	for _, tc := range []struct {
		name   string
		held   items.Item
		source func(*repository.Repository)
		strict bool
		code   string
		with   func(*Options)
	}{
		{"malware found", verdict(malware.StateInfected), nil, false, errs.CodeMalwareFound, nil},
		{"not checked for malware", verdict(malware.StateUnscannable), nil, true, errs.CodeMalwareNotChecked, nil},
		{"being checked for malware", verdict(malware.StatePending), nil, true, errs.CodeMalwareCheckPending, nil},
		{"an open malicious finding", blocked, nil, false, errs.CodeVulnerabilityBlocked, nil},
		{"no advisory data", missing, nil, false, errs.CodeVulnerabilityDataMissing, nil},
		{"the delivery rules", clean, ruled, false, errs.CodeNotAllowedInRepository, nil},
		{"the source's patterns", clean, narrowed, false, errs.CodeNotFound, nil},
		{"hidden by its format", clean, nil, false, errs.CodeOCIManifestUnknown, hidden(errs.E(errs.NotFound, errs.CodeOCIManifestUnknown, "x"))},
		{"held back by its format", clean, nil, false, errs.CodeUnavailable, hidden(errs.E(errs.Unavailable, errs.CodeUnavailable, "x"))},
		{"no stored copy", inState(blob.StatusMissing), nil, false, errs.CodeContentUnavailable, nil},
		{"every stored copy damaged", inState(blob.StatusCorrupt), nil, false, errs.CodeBlobUnreadable, nil},
	} {
		for _, move := range []bool{false, true} {
			if move && tc.code == errs.CodeNotAllowedInRepository {
				continue // a move takes from a local repository only
			}
			t.Run(tc.name, func(t *testing.T) {
				svc, st := heldSource(t, tc.held, tc.source, nil, tc.strict, tc.with)
				out, err := svc.Copy(t.Context(), caller2(&rights{access: &access{}}), CopyRequest{Source: qr("held"), SourcePath: "ui", Target: qr("open"), Move: move})
				if err != nil {
					t.Fatal(err)
				}
				if got := sourceFiles(st.ran); !slices.Equal(got, []string{freePath}) {
					t.Errorf("move %v: the transaction was handed %v, want %s alone", move, got, freePath)
				}
				if m := out.Result.Messages; len(m) != 1 || m[0].Path != heldPath || m[0].Code != tc.code {
					t.Errorf("move %v: messages %+v, want %s with %s", move, m, heldPath, tc.code)
				}
			})
		}
	}
}

// TestR_STOR_019_ACopyLooksItsFilesUpTogether: the gates of a copy look up the files of all units at once, a file two units share once and
// one whose unit is refused before its gates not at all. Unit tier, three rows, microseconds.
func TestR_STOR_019_ACopyLooksItsFilesUpTogether(t *testing.T) {
	svc, st := heldSource(t, items.Item{ID: 1, Size: 1, Malware: malware.Verdict{Known: true, State: malware.StateClean}}, nil, nil, false)
	file := func(source, target string) items.CopyFile {
		return items.CopyFile{ID: st.byPath[source].ID, Source: source, Target: target, SHA256: make([]byte, 32)}
	}
	units := []items.CopyUnit{
		{Key: "v1", Files: []items.CopyFile{file(heldPath, "a/1"), file(freePath, "a/2")}},
		{Key: "v2", Files: []items.CopyFile{file(freePath, "b/2")}},
		{Key: "v3", Files: []items.CopyFile{file("ui/other", "no/3")}},
	}
	repo := func(key string) repository.Repository {
		r, err := svc.repos.ByName(t.Context(), qr(key))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	c := caller2(&rights{access: &access{}, denied: []string{"deploy open no/"}})
	op := copyOp{req: CopyRequest{Source: qr("held"), Target: qr("open")}, source: repo("held"), target: repo("open")}
	allowed, msgs, _, err := svc.decideUnits(t.Context(), c, op, svc.keptFrom(c, op.source, nil, serves), units)
	if err != nil || len(allowed) != 2 || len(msgs) != 1 || msgs[0].Code != errs.CodeForbidden {
		t.Fatalf("allowed %+v, messages %+v, %v", allowed, msgs, err)
	}
	var got []string
	for _, keys := range st.lookups {
		for _, k := range keys {
			got = append(got, k.Path)
		}
	}
	if len(st.lookups) != 1 || !slices.Equal(got, []string{heldPath, freePath}) {
		t.Errorf("%d lookups of %v, want one of the two files the gates are asked about", len(st.lookups), got)
	}
}

// TestR_STOR_019_ACopyTakesAFileWhoseBytesAreBack: a file marked missing whose object the store finds again is copied, as its download is
// served. Unit tier, two rows, microseconds.
func TestR_STOR_019_ACopyTakesAFileWhoseBytesAreBack(t *testing.T) {
	svc, st := heldSource(t, items.Item{ID: 1, Size: 1, ContentStatus: blob.StatusMissing, Malware: malware.Verdict{Known: true, State: malware.StateClean}}, nil, nil, false)
	st.back = true
	out, err := svc.Copy(t.Context(), caller2(&rights{access: &access{}}), CopyRequest{Source: qr("held"), SourcePath: "ui", Target: qr("open")})
	if err != nil || len(st.ran) != 2 || len(out.Result.Messages) != 0 {
		t.Errorf("%d units ran, messages %+v, %v", len(st.ran), out.Result.Messages, err)
	}
}

// TestR_STOR_019_ACopySaysInTheLogWhichBytesAreLost: a file whose stored copies are missing or damaged is refused, also where it is a
// document a remote stores and no item, and the log names the digest and the request. Unit tier, two rows, microseconds.
func TestR_STOR_019_ACopySaysInTheLogWhichBytesAreLost(t *testing.T) {
	for _, tc := range []struct {
		status, code string
		document     bool
	}{
		{blob.StatusMissing, errs.CodeContentUnavailable, false},
		{blob.StatusCorrupt, errs.CodeBlobUnreadable, false},
		{blob.StatusMissing, errs.CodeContentUnavailable, true},
		{blob.StatusCorrupt, errs.CodeBlobUnreadable, true},
	} {
		held := items.Item{ID: 1, Size: 1, Digest: blob.Digest{0xab}, ContentStatus: tc.status}
		held.Malware = malware.Verdict{Known: true, State: malware.StateClean}
		svc, st := heldSource(t, held, nil, nil, false)
		st.document = tc.document
		var log bytes.Buffer
		ctx := observability.ContextWithLogger(t.Context(), slog.New(slog.NewTextHandler(&log, nil)))
		out, err := svc.Copy(ctx, caller2(&rights{access: &access{}}), CopyRequest{Source: qr("held"), SourcePath: "ui", Target: qr("open")})
		if err != nil {
			t.Fatal(err)
		}
		if got := sourceFiles(st.ran); !slices.Equal(got, []string{freePath}) {
			t.Errorf("%+v: the transaction was handed %v, want %s alone", tc, got, freePath)
		}
		if m := out.Result.Messages; len(m) != 1 || m[0].Path != heldPath || m[0].Code != tc.code {
			t.Errorf("%+v: messages %+v, want %s with %s", tc, m, heldPath, tc.code)
		}
		if got := log.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, held.Digest.Hex()+" is "+tc.status) || !strings.Contains(got, "path="+heldPath) {
			t.Errorf("%+v: logged %q, want one line with the path and the digest", tc, got)
		}
	}
}

// askedStore is the malware store of a gate that is asked for priority scans: the digests, in the order of the asks.
type askedStore struct {
	malware.Store
	asked []blob.Digest
}

func (a *askedStore) Ask(_ context.Context, d blob.Digest, _, _ int64) error {
	a.asked = append(a.asked, d)
	return nil
}

// TestR_STOR_019_ACopyAsksForTheCheckItWaitsFor: a copy that is refused because the source still checks its files asks for those checks as a
// download does (malware-scanning.md R-MAL-014): for every file of the version although it names one, for at most 100 files a run whatever
// its batches, for none in a dry run and none for a file that is refused for what was found in it. Unit tier, at most 101 rows in memory,
// milliseconds.
func TestR_STOR_019_ACopyAsksForTheCheckItWaitsFor(t *testing.T) {
	ui := &items.CopyVersion{Package: "ui", Version: "1.0.0", TargetPackage: "ui", TargetVersion: "1.0.0"}
	for _, tc := range []struct {
		name    string
		files   int
		version *items.CopyVersion
		state   malware.State
		dry     bool
		asked   int
		code    string
	}{
		{"a version of two files", 2, ui, malware.StatePending, false, 2, errs.CodeMalwareCheckPending},
		{"its dry run", 2, ui, malware.StatePending, true, 0, errs.CodeMalwareCheckPending},
		{"a folder of more files than a run asks for", 101, nil, malware.StatePending, false, 100, errs.CodeMalwareCheckPending},
		{"a version of more files than a run asks for", 101, ui, malware.StatePending, false, 100, errs.CodeMalwareCheckPending},
		{"a version malware was found in", 2, ui, malware.StateInfected, false, 0, errs.CodeMalwareFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ms := &askedStore{}
			svc, st := heldSource(t, items.Item{ID: 1}, nil, nil, true, func(o *Options) {
				o.Malware = mgate.New(mgate.Options{Enabled: true, Store: ms, OnlyChecked: func() bool { return true }})
			})
			st.version, st.byPath = tc.version, map[string]items.Item{}
			for i := range tc.files {
				path := fmt.Sprintf("ui/-/ui-1.0.%d.tgz", i)
				st.byPath[path] = items.Item{ID: int64(i), Path: path, Kind: items.KindFile, Size: 1, Digest: blob.Digest{byte(i), 1}, Malware: malware.Verdict{Known: true, State: tc.state}}
			}
			req := CopyRequest{Source: qr("held"), SourcePath: "ui", Target: qr("open"), DryRun: tc.dry}
			out, err := svc.Copy(t.Context(), caller2(&rights{access: &access{}}), req)
			if err != nil || len(st.ran) != 0 || len(out.Result.Messages) != tc.files || out.Result.Messages[0].Code != tc.code {
				t.Fatalf("%v, %d units ran, messages %+v", err, len(st.ran), out.Result.Messages)
			}
			if tc.version != nil && !strings.HasPrefix(out.Result.Messages[1].Text, "Not copied: "+out.Result.Messages[0].Path) {
				t.Errorf("the message of the second file: %+v", out.Result.Messages[1])
			}
			distinct := map[blob.Digest]bool{}
			for _, d := range ms.asked {
				distinct[d] = true
			}
			if len(ms.asked) != tc.asked || len(distinct) != tc.asked {
				t.Errorf("asked for %d checks of %d files, want %d", len(ms.asked), len(distinct), tc.asked)
			}
		})
	}
}

// TestR_STOR_019_AJobsBatchesShareWhatTheyAskFor: what one run asks for is counted over its batches, so a job of any number of files asks
// for no more than a request. Unit tier, 101 rows in memory, milliseconds.
func TestR_STOR_019_AJobsBatchesShareWhatTheyAskFor(t *testing.T) {
	ms := &askedStore{}
	svc, st := heldSource(t, items.Item{ID: 1}, nil, nil, true, func(o *Options) {
		o.Malware = mgate.New(mgate.Options{Enabled: true, Store: ms, OnlyChecked: func() bool { return true }})
	})
	st.byPath = map[string]items.Item{}
	for i := range 101 {
		path := fmt.Sprintf("ui/-/ui-1.0.%d.tgz", i)
		st.byPath[path] = items.Item{ID: int64(i), Path: path, Kind: items.KindFile, Digest: blob.Digest{byte(i), 1}, Malware: malware.Verdict{Known: true, State: malware.StatePending}}
	}
	c := caller2(&rights{access: &access{}})
	op, err := svc.prepareCopy(t.Context(), c, CopyRequest{Source: qr("held"), SourcePath: "ui", Target: qr("open")})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := st.PlanCopy(t.Context(), items.PlanSpec{})
	if err != nil {
		t.Fatal(err)
	}
	for _, batch := range [][]items.CopyUnit{plan.Units[:60], plan.Units[60:]} {
		if _, err := svc.runCopy(t.Context(), c, st, op, batch, nil); err != nil {
			t.Fatal(err)
		}
	}
	if len(ms.asked) != 100 {
		t.Errorf("two batches of one run asked for %d checks, want 100", len(ms.asked))
	}
}

// built is the local repository "held" of the format with the document as the snapshot loads it.
func built(t *testing.T, format, doc string) repository.Repository {
	t.Helper()
	r, err := repository.Build(1, 1, qr("held"), repository.Local, format, []byte(doc), filesCatalog())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestR_STOR_019_AWriterCopiesWhatItMayReadToSign: the signature gate of the source refuses a copy as it refuses the download
// (signature_not_verified), except for a caller who may write to the source where the format's signing tools read the artifact first
// (signatures.md Q-SIG-211). Unit tier, two rows, microseconds.
func TestR_STOR_019_AWriterCopiesWhatItMayReadToSign(t *testing.T) {
	reader := caller2(&rights{access: &access{}, denied: []string{"deploy held"}})
	writer := caller2(&rights{access: &access{}})
	for _, tc := range []struct {
		name, format string
		c            Caller
		takes        int
	}{
		{"a reader", "signed", reader, 0},
		{"a writer", "signed", writer, 2},
		{"a writer of a format that signs elsewhere", "copier", writer, 0},
	} {
		gated := func(r *repository.Repository) { *r = built(t, tc.format, `{"signatures":{"onlyVerified":true}}`) }
		svc, st := heldSource(t, items.Item{ID: 1, Size: 1}, gated, nil, false)
		out, err := svc.Copy(t.Context(), tc.c, CopyRequest{Source: qr("held"), SourcePath: "ui", Target: qr("open")})
		if err != nil {
			t.Fatal(err)
		}
		if len(st.ran) != tc.takes || len(out.Result.Messages) != 2-tc.takes {
			t.Errorf("%s: %d files taken, messages %+v", tc.name, len(st.ran), out.Result.Messages)
		}
		for _, m := range out.Result.Messages {
			if m.Code != errs.CodeSignatureNotVerified {
				t.Errorf("%s: %+v", tc.name, m)
			}
		}
	}
}

// TestR_STOR_019_WhatTheSourceKeepsIsNotThere: a version a request's examination withholds from the caller (R-CUR-015) is left out of a
// copy without a message; a path that holds nothing else, and the version by its name, answer exactly as ones that hold nothing. Who may
// decide the remote's requests copies it. Unit tier, two rows, microseconds.
func TestR_STOR_019_WhatTheSourceKeepsIsNotThere(t *testing.T) {
	remote := func(r *repository.Repository) { r.Class, r.Format = repository.Remote, "copier" }
	withheld := func(o *Options) {
		o.Examined = func(context.Context, []int64) (map[int64]rc.Withheld, error) {
			return map[int64]rc.Withheld{1: rc.NewWithheld([]string{"ui"}, map[string][]string{"ui": {"1.0.0"}}, func(_, v string) bool { return v == "0.9.0" })}, nil
		}
	}
	reader := caller2(&manager{access: &access{allow: true}})
	ask := func(c Caller, req CopyRequest, only ...string) (items.CopyResult, []string, error) {
		svc, st := heldSource(t, items.Item{ID: 1, Size: 1}, remote, nil, false, withheld)
		for p := range st.byPath {
			if len(only) > 0 && !slices.Contains(only, p) {
				delete(st.byPath, p)
			}
		}
		req.Source, req.Target = qr("held"), qr("open")
		out, err := svc.Copy(t.Context(), c, req)
		return out.Result, sourceFiles(st.ran), err
	}
	res, ran, err := ask(reader, CopyRequest{SourcePath: "ui"})
	if err != nil || !slices.Equal(ran, []string{freePath}) || len(res.Messages) != 0 || res.Unreadable != 0 {
		t.Errorf("a folder with a withheld version: %v ran, %+v, %v", ran, res, err)
	}
	if _, ran, err := ask(caller2(&manager{access: &access{allow: true}, decides: true}), CopyRequest{SourcePath: "ui"}); err != nil || len(ran) != 2 {
		t.Errorf("who decides the requests: %v ran, %v", ran, err)
	}
	_, _, kept := ask(reader, CopyRequest{SourcePath: "ui"}, heldPath)
	_, _, empty := ask(reader, CopyRequest{SourcePath: "ui"}, "none")
	if errs.KindOf(kept) != errs.NotFound || kept.Error() != empty.Error() {
		t.Errorf("a path that holds a withheld version alone: %v, one that holds nothing: %v", kept, empty)
	}

	svc, _ := heldSource(t, items.Item{ID: 1}, remote, nil, false, withheld)
	version := func(v string) error {
		op := copyOp{req: CopyRequest{Version: &items.CopyVersion{Package: "ui", Version: v}}, source: svc.repos.(repos)["held"]}
		_, _, err := svc.planCopy(t.Context(), reader, noVersion{}, op)
		return err
	}
	missing := strings.ReplaceAll(version("0.9.0").Error(), "0.9.0", "1.0.0")
	if err := version("1.0.0"); errs.KindOf(err) != errs.NotFound || err.Error() != missing {
		t.Errorf("a withheld version by its name: %v, one the source does not hold: %s", err, missing)
	}
}

// noVersion is a source whose format says in its own words that it holds no version.
type noVersion struct{ CopyStore }

func (noVersion) PlanVersion(context.Context, items.RepoRef, items.CopyVersion) (items.CopyPlan, error) {
	return items.CopyPlan{}, errs.E(errs.NotFound, errs.CodeNotFound, "The repository holds no tag.")
}

// TestR_STOR_019_AFileReplacedSinceThePlanIsGone: the gates are asked about the bytes the source holds now, so a file whose bytes are not
// the planned ones, and one that is gone, is refused as source_gone. Unit tier, two rows, microseconds.
func TestR_STOR_019_AFileReplacedSinceThePlanIsGone(t *testing.T) {
	svc, _ := heldSource(t, items.Item{ID: 1}, nil, nil, false)
	c, held := caller2(&rights{access: &access{}}), svc.repos.(repos)["held"]
	g := svc.gatesOf(c, copyOp{source: held}, svc.keptFrom(c, held, nil, serves))
	zero, other := make([]byte, 32), append(make([]byte, 31), 1)
	for _, tc := range []struct {
		f    items.CopyFile
		code string
	}{
		{items.CopyFile{Source: heldPath, SHA256: zero}, ""},
		{items.CopyFile{Source: heldPath, SHA256: other}, items.CopySourceGone},
		{items.CopyFile{Source: "ui/-/ui-2.0.0.tgz", SHA256: zero}, items.CopySourceGone},
	} {
		if code, _, err := g.refusal(t.Context(), tc.f); err != nil || code != tc.code {
			t.Errorf("%s with %x: %q %v, want %q", tc.f.Source, tc.f.SHA256[31], code, err, tc.code)
		}
	}
}

// TestR_ARCH_019_ACopyIsPlannedAgainForAReplacedDocument: a copy whose transaction finds a stored document of the source replaced since
// the plan read it is planned and decided again and run with what the new plan read, three times in all; then it is a failure to try
// again later. Unit tier, two rows, microseconds.
func TestR_ARCH_019_ACopyIsPlannedAgainForAReplacedDocument(t *testing.T) {
	for _, tc := range []struct{ replaced, runs int }{{0, 1}, {1, 2}, {2, 3}, {3, 3}} {
		svc, st := heldSource(t, items.Item{ID: 1, Size: 1, Malware: malware.Verdict{Known: true, State: malware.StateClean}}, nil, nil, false)
		st.version, st.replaced = &items.CopyVersion{Package: "ui", Version: "1.0.0", TargetPackage: "ui", TargetVersion: "1.0.0"}, tc.replaced
		op := copyOp{source: svc.repos.(repos)["held"], target: svc.repos.(repos)["open"], versions: true}
		op.req.Source, op.req.Target, op.limit = op.source.Name, op.target.Name, 1<<20
		plan, err := st.PlanVersion(t.Context(), items.RepoRef{}, *st.version)
		if err != nil {
			t.Fatal(err)
		}
		res, err := svc.runCopy(t.Context(), caller2(&rights{access: &access{allow: true}}), st, op, plan.Units, nil)
		if (err != nil) != (tc.replaced == 3) || err != nil && !errs.IsDocumentChanged(err) {
			t.Errorf("%d replaced: %v", tc.replaced, err)
		}
		if len(st.ran) != tc.runs {
			t.Fatalf("%d replaced: %d runs, want %d: %+v", tc.replaced, len(st.ran), tc.runs, res.Messages)
		}
		for i, u := range st.ran {
			if u.Files[0].Read != i+1 {
				t.Errorf("%d replaced: run %d has what plan %v read", tc.replaced, i+1, u.Files[0].Read)
			}
		}
	}
}

// TestR_STOR_019_AMessageNamesOnlyWhatTheCallerMayRead: a file the caller may not read is not named by a copy or a move, whose message
// would tell its path (SR-136), and a move of a file the caller may delete and not read is refused (R-STOR-019). Unit tier, two rows,
// microseconds.
func TestR_STOR_019_AMessageNamesOnlyWhatTheCallerMayRead(t *testing.T) {
	for _, move := range []bool{false, true} {
		svc, st := heldSource(t, items.Item{ID: 1, Size: 1}, nil, nil, false)
		c := caller2(&rights{access: &access{}, denied: []string{"read held " + heldPath}})
		out, err := svc.Copy(t.Context(), c, CopyRequest{Source: qr("held"), SourcePath: "ui", Target: qr("open"), Move: move})
		if err != nil {
			t.Fatal(err)
		}
		if got := sourceFiles(st.ran); !slices.Equal(got, []string{freePath}) {
			t.Errorf("move %v: the transaction was handed %v, want %s alone", move, got, freePath)
		}
		if out.Result.Unreadable != 1 || len(out.Result.Messages) != 0 {
			t.Errorf("move %v: %d files counted as unreadable, messages %+v", move, out.Result.Unreadable, out.Result.Messages)
		}
	}
	// A version the caller may read a part of is refused for the part it may read, and the rest is counted.
	svc, st := heldSource(t, items.Item{ID: 1, Size: 1}, nil, nil, false)
	st.version = &items.CopyVersion{Package: "ui", Version: "1.0.0", TargetPackage: "ui", TargetVersion: "1.0.0"}
	c := caller2(&rights{access: &access{}, denied: []string{"read held " + heldPath}})
	out, err := svc.Copy(t.Context(), c, CopyRequest{Source: qr("held"), SourcePath: "ui", Target: qr("open")})
	if err != nil {
		t.Fatal(err)
	}
	res := out.Result
	if len(st.ran) != 0 || res.Unreadable != 1 || len(res.Messages) != 1 || res.Messages[0].Path != freePath || res.Messages[0].Code != errs.CodeForbidden ||
		strings.Contains(res.Messages[0].Text, heldPath) || len(res.Versions) != 1 || res.Versions[0].Outcome != items.VersionRefused {
		t.Errorf("a version read in part: %+v", res)
	}
	// So is one whose format refused an item of its closure, whose own message would name it.
	refused, err := svc.planned(t.Context(), c, copyOp{req: CopyRequest{Source: qr("held")}, source: repository.Repository{Format: "copier"}}, items.CopyPlan{
		Refused: []items.ClosureRefusal{{Version: st.version, Messages: []items.CopyMessage{
			{Level: "error", Path: heldPath, Code: errs.CodeOCINotCached, Text: heldPath + " is not cached"},
			{Level: "error", Path: freePath, Code: errs.CodeOCINotCached, Text: "Not copied: " + heldPath + " was refused."},
		}}},
	})
	if err != nil || refused.Unreadable != 1 || len(refused.Messages) != 1 || strings.Contains(refused.Messages[0].Text+refused.Versions[0].Text, heldPath) {
		t.Errorf("a refused closure read in part: %+v, %v", refused, err)
	}
}

// keptOfAVersion are the three things that keep heldPath and not the file beside it: a request's examination, a global claim on the name
// its version stands under, the endpoint's rules.
func keptOfAVersion() map[string]func(*Options) {
	return map[string]func(*Options){
		"an examination": func(o *Options) {
			o.Examined = func(context.Context, []int64) (map[int64]rc.Withheld, error) {
				return map[int64]rc.Withheld{1: rc.NewWithheld([]string{"ui"}, map[string][]string{"ui": {"1.0.0"}}, func(_, v string) bool { return v == "0.9.0" })}, nil
			}
		},
		"a claim": func(o *Options) {
			o.Formats.(*partSeam).pkg = "@acme/app"
			o.Router = claimRouter{}
		},
		"the endpoint's rules": func(o *Options) {
			o.Formats.(*partSeam).unexposed = true
			o.Exposure = func(_ context.Context, _ *authz.Index, endpoint string, addressed, _ qname.Repo) Exposure {
				return Exposure{Endpoint: endpoint, Fingerprint: "f1", Addressed: addressed, View: exposesAll{}}
			}
		},
	}
}

// partSeam is sourceSeam whose layout holds heldPath under another package or as content the endpoint does not expose.
type partSeam struct {
	sourceSeam
	pkg       string
	unexposed bool
}

func (s *partSeam) Classify(repo repository.Repository, p repository.Cleaned) PathClass {
	if s.pkg != "" && p.Path == heldPath {
		return PathClass{Package: s.pkg, Version: "1.0.0"}
	}
	return s.sourceSeam.Classify(repo, p)
}

func (s *partSeam) Unexposed(_ context.Context, _ repository.Repository, _ Exposure, paths []string) ([]bool, error) {
	out := make([]bool, len(paths))
	for i, p := range paths {
		out[i] = s.unexposed && p == heldPath
	}
	return out, nil
}

// texts are every word a copy's result says to its caller.
func texts(r items.CopyResult) string {
	var b strings.Builder
	for _, m := range r.Messages {
		b.WriteString(m.Path + " " + m.Text + "\n")
	}
	for _, v := range r.Versions {
		b.WriteString(v.Package + " " + v.Version + " " + v.Text + "\n")
	}
	return b.String()
}

// TestR_STOR_019_AKeptFileOfAVersionIsCounted: a version that holds a file the source keeps from the caller is refused as one with a file
// the caller may not read: nothing runs, the file is counted, the message stands on the other file and nothing says the kept path, whatever
// keeps it, also where a gate refuses the file beside it and where the format refuses the closure. Who manages the remote copies what an
// examination keeps. Unit tier, two rows, microseconds.
func TestR_STOR_019_AKeptFileOfAVersionIsCounted(t *testing.T) {
	remote := func(r *repository.Repository) { r.Class = repository.Remote }
	local := func(r *repository.Repository) { r.Format = "copier" }
	version := &items.CopyVersion{Package: "ui", Version: "0.9.0", TargetPackage: "ui", TargetVersion: "0.9.0"}
	req := CopyRequest{Source: qr("held"), Target: qr("open"), Version: version}
	reader := func() Caller { return caller2(&manager{access: &access{allow: true}}) }
	fixture := func(t *testing.T, keep func(*Options)) (*Service, *sourceStore) {
		svc, st := heldSource(t, items.Item{ID: 1, Size: 1}, remote, local, false, func(o *Options) { o.Formats = &partSeam{} }, keep)
		st.version = version
		return svc, st
	}
	// What a version answers that holds a file the caller may not read.
	svc, _ := fixture(t, nil)
	unread, err := svc.Copy(t.Context(), caller2(&rights{access: &access{}, denied: []string{"read held " + heldPath}}), req)
	if err != nil || unread.Result.Unreadable != 1 {
		t.Fatalf("a version read in part: %+v, %v", unread.Result, err)
	}
	for name, keep := range keptOfAVersion() {
		t.Run(name, func(t *testing.T) {
			svc, st := fixture(t, keep)
			out, err := svc.Copy(t.Context(), reader(), req)
			if err != nil || len(st.ran) != 0 {
				t.Fatalf("%v, %d units ran", err, len(st.ran))
			}
			if !reflect.DeepEqual(out.Result, unread.Result) || strings.Contains(texts(out.Result), heldPath) {
				t.Errorf("a kept file: %+v, one the caller may not read: %+v", out.Result, unread.Result)
			}

			// The file beside it is refused by its gate.
			svc, st = fixture(t, keep)
			free := st.byPath[freePath]
			free.Malware.State = malware.StateInfected
			st.byPath[freePath] = free
			if out, err := svc.Copy(t.Context(), reader(), req); err != nil || out.Result.Unreadable != 1 || strings.Contains(texts(out.Result), heldPath) {
				t.Errorf("beside a refused file: %+v, %v", out.Result, err)
			}

			// The format refused the closure, and its own message names the file.
			svc, _ = fixture(t, keep)
			src := svc.repos.(repos)["held"]
			refused, err := svc.planned(t.Context(), reader(), copyOp{req: req, source: src}, items.CopyPlan{Refused: []items.ClosureRefusal{{Version: version, Messages: []items.CopyMessage{
				{Level: "error", Path: heldPath, Code: errs.CodeOCINotCached, Text: heldPath + " is not cached"},
				{Level: "error", Path: freePath, Code: errs.CodeOCINotCached, Text: "Not copied: " + heldPath + " was refused."},
			}}}})
			if err != nil || refused.Unreadable != 1 || len(refused.Messages) != 1 || strings.Contains(texts(refused), heldPath) {
				t.Errorf("a refused closure: %+v, %v", refused, err)
			}
		})
	}
	svc, st := fixture(t, keptOfAVersion()["an examination"])
	if out, err := svc.Copy(t.Context(), caller2(&manager{access: &access{allow: true}, decides: true}), req); err != nil || len(st.ran) != 1 || out.Result.Unreadable != 0 {
		t.Errorf("who manages the remote: %d units ran, %+v, %v", len(st.ran), out.Result, err)
	}
}

// arrivingSeam is partSeam of a remote whose upstream holds heldPath, which the version lacks until the copy fetched it, or, with absent
// set, holds nothing of what the version of both files lacks. asked says that a fetch ran.
type arrivingSeam struct {
	partSeam
	st            *sourceStore
	item          items.Item
	absent, asked bool
}

func (*arrivingSeam) AsksUpstream() (bool, error) { return true, nil }

func (s *arrivingSeam) CopyFetches(_ context.Context, _ repository.Repository, paths []string) ([]CopyWant, error) {
	if s.absent {
		return []CopyWant{{Path: heldPath + ".prov"}}, nil
	}
	if slices.Contains(paths, heldPath) {
		return nil, nil
	}
	return []CopyWant{{Path: heldPath}}, nil
}

func (s *arrivingSeam) CopyFetch(context.Context, repository.Repository, *authz.Index, authz.Subject, CopyWant) (bool, error) {
	if s.asked = true; s.absent {
		return false, nil
	}
	s.st.byPath[heldPath] = s.item
	return true, nil
}

// TestR_STOR_019_AVersionPlannedAgainIsAskedAgain: a version for which a copy asked its remote is asked again what the source keeps from
// the caller, with what is kept by then: a file that joined it, or that it held before the remote was asked and that is kept since, is
// counted and not named. Unit tier, two rows, microseconds.
func TestR_STOR_019_AVersionPlannedAgainIsAskedAgain(t *testing.T) {
	version := &items.CopyVersion{Package: "ui", Version: "0.9.0", TargetPackage: "ui", TargetVersion: "0.9.0"}
	for name, tc := range map[string]struct{ withheld, absent bool }{
		"kept by then": {withheld: true}, "not kept": {}, "nothing came and a file is kept by then": {withheld: true, absent: true}, "nothing came": {absent: true},
	} {
		t.Run(name, func(t *testing.T) {
			seam := &arrivingSeam{absent: tc.absent}
			svc, st := heldSource(t, items.Item{ID: 1, Size: 1}, func(r *repository.Repository) { r.Class = repository.Remote },
				func(r *repository.Repository) {
					r.Format, r.Config = "copier", []byte(`{"storage":{"maxUploadSize":9}}`)
				}, false, func(o *Options) {
					o.Formats = seam
					o.Examined = func(context.Context, []int64) (map[int64]rc.Withheld, error) {
						if !seam.asked || !tc.withheld {
							return nil, nil
						}
						return map[int64]rc.Withheld{1: rc.NewWithheld([]string{"ui"}, map[string][]string{"ui": {"1.0.0"}}, func(_, v string) bool { return v == "0.9.0" })}, nil
					}
				})
			seam.st, seam.item, st.version = st, st.byPath[heldPath], version
			if !tc.absent {
				delete(st.byPath, heldPath)
			}
			out, err := svc.Copy(t.Context(), caller2(&manager{access: &access{allow: true}}), CopyRequest{Source: qr("held"), Target: qr("open"), Version: version})
			if err != nil {
				t.Fatal(err)
			}
			res := out.Result
			if !tc.withheld {
				if len(sourceFiles(st.ran)) != 2 || len(res.Messages) != 0 {
					t.Errorf("%d files ran, %+v", len(sourceFiles(st.ran)), res)
				}
				return
			}
			if len(st.ran) != 0 || res.Unreadable != 1 || len(res.Messages) != 1 || res.Messages[0].Path != freePath || len(res.Versions) != 1 || strings.Contains(texts(res), heldPath) {
				t.Errorf("%d units ran, %+v", len(st.ran), res)
			}
		})
	}
}

// TestR_STOR_019_ACopyHoldsTheTargetsUploadLimit: a file above the target's storage.maxUploadSize is refused with the code its deploy
// answers (SR-237); one that Quader generates is not measured. Unit tier, two rows, microseconds.
func TestR_STOR_019_ACopyHoldsTheTargetsUploadLimit(t *testing.T) {
	limited := func(r *repository.Repository) { r.Config = []byte(`{"storage":{"maxUploadSize":5}}`) }
	svc, st := heldSource(t, items.Item{ID: 1, Size: 6}, nil, limited, false)
	req := CopyRequest{Source: qr("held"), SourcePath: "ui", Target: qr("open")}
	out, err := svc.Copy(t.Context(), caller2(&rights{access: &access{}}), req)
	if err != nil {
		t.Fatal(err)
	}
	if m := out.Result.Messages; len(m) != 1 || m[0].Path != heldPath || m[0].Code != errs.CodeTooLarge || len(st.ran) != 1 {
		t.Errorf("six bytes into a limit of five: %+v, %d units ran", m, len(st.ran))
	}
	svc, st = heldSource(t, items.Item{ID: 1, Size: 6, Generated: true}, nil, limited, false)
	if _, err := svc.Copy(t.Context(), caller2(&rights{access: &access{}}), req); err != nil || len(st.ran) != 2 {
		t.Errorf("a generated file above the limit: %v, %d units ran", err, len(st.ran))
	}
}

// TestR_AUTHZ_029_ALookAtARepositoryRecordsNoRefusal: whether the caller may know the repository a copy or the trash names is asked without
// a record, manage at the coordinate of the write and then the read of the repository; only a caller who is refused that read leaves the
// one record of it. A question that is not answered is decided as before. Unit tier, no data, microseconds.
func TestR_AUTHZ_029_ALookAtARepositoryRecordsNoRefusal(t *testing.T) {
	stale := errs.E(errs.Unavailable, errs.CodeAuthzStale, "stale")
	part := []string{"deploy open own", "manage open"} // deploy is refused on the paths below own only
	for name, tc := range map[string]struct {
		r      rights
		target func(*repository.Repository)
		copied []string // the refusals a copy to "open" records, beside the one of deploy its result reports
		trash  []string // those of the trash's repository
		copyTo errs.Kind
		kind   errs.Kind // of the trash's answer
	}{
		"a writer of a part":       {r: rights{denied: part}},
		"a reader":                 {r: rights{denied: []string{"deploy open", "manage open"}}},
		"a manager":                {r: rights{denied: []string{"deploy open", "read open"}}},
		"refused the read, seen":   {r: rights{denied: []string{"deploy open", "manage open", "read open"}}, copied: []string{"read open"}, trash: []string{"read open"}},
		"a hidden repository":      {r: rights{hidden: "open"}, copied: []string{"read open"}, trash: []string{"read open"}, copyTo: errs.NotFound, kind: errs.NotFound},
		"a question not answered":  {r: rights{denied: []string{"deploy open"}, quietErr: stale}, copyTo: errs.Unavailable, kind: errs.Unavailable},
		"a virtual without target": {r: rights{denied: []string{"deploy open", "manage open"}}, target: func(r *repository.Repository) { r.Class = repository.Virtual }, trash: []string{"deploy open"}, copyTo: errs.MethodNotAllowed, kind: errs.MethodNotAllowed},
	} {
		t.Run(name, func(t *testing.T) {
			ask := func() *rights { r := tc.r; r.access = &access{}; return &r }
			svc, _ := heldSource(t, items.Item{ID: 1}, nil, tc.target, false)
			r := ask()
			_, err := svc.Copy(t.Context(), caller2(r), CopyRequest{Source: qr("held"), SourcePath: "ui", Target: qr("open"), TargetPath: "own"})
			if errs.KindOf(err) != tc.copyTo {
				t.Errorf("the copy answers %v", err)
			}
			got := r.records()
			if len(got) == 0 || got[0] != "deploy open own" || !slices.Equal(got[1:], tc.copied) {
				t.Errorf("the copy recorded %q, want its deploy and %q", got, tc.copied)
			}
			r = ask()
			if _, err := svc.TrashRepo(t.Context(), caller2(r), qr("open")); errs.KindOf(err) != tc.kind {
				t.Errorf("the trash answers %v", err)
			}
			if got := r.records(); !slices.Equal(got, tc.trash) {
				t.Errorf("the trash recorded %q, want %q", got, tc.trash)
			}
		})
	}

	// manage is asked on the coordinate of the write: a version copy's names the package and the version of its request.
	r := &rights{access: &access{}, denied: []string{"deploy open"}}
	at := coordinate(qr("open"), "ui", PathClass{Package: "ui", Version: "2.0.0"}, authz.KindWrite, authz.Deploy)
	c := caller2(r)
	if err := c.sees(t.Context(), at, c.Access.Decide(t.Context(), at)); err != nil {
		t.Fatal(err)
	}
	if want := []authz.Action{authz.Manage}; len(r.quiet) != 1 || r.quiet[0].Package != "ui" || r.quiet[0].Version != "2.0.0" || r.quiet[0].Path != "ui" ||
		r.quiet[0].Kind != authz.KindWrite || !slices.Equal(r.quiet[0].Actions, want) {
		t.Errorf("asked %+v", r.quiet)
	}
}

// TestR_AUTHZ_016_ARepositoryTheCallerMayNotKnowIsMissing: the target of a copy (SR-211) and the repository of a trash request (SR-212)
// that is hidden from the caller answers as one that does not exist, whatever its class and format; one the caller sees and may not
// deploy to does not. Unit tier, no data, microseconds.
func TestR_AUTHZ_016_ARepositoryTheCallerMayNotKnowIsMissing(t *testing.T) {
	virtual := func(r *repository.Repository) { r.Class = repository.Virtual }
	ask := func(c Caller, target func(*repository.Repository), key string) (copied, trash error) {
		svc, _ := heldSource(t, items.Item{ID: 1}, nil, target, false)
		_, copied = svc.Copy(t.Context(), c, CopyRequest{Source: qr("held"), SourcePath: "ui", Target: qr(key)})
		_, trash = svc.TrashRepo(t.Context(), c, qr(key))
		return copied, trash
	}
	text := func(err error) string {
		if e, ok := errs.As(err); ok {
			return e.Code + ": " + e.Detail
		}
		return ""
	}
	wantCopy, wantTrash := ask(caller2(&rights{access: &access{}, hidden: "ghost"}), nil, "ghost")
	for name, target := range map[string]func(*repository.Repository){"local": nil, "virtual": virtual} {
		copied, trash := ask(caller2(&rights{access: &access{}, hidden: "open"}), target, "open")
		if errs.KindOf(copied) != errs.NotFound || text(copied) != text(wantCopy) {
			t.Errorf("a copy to a hidden %s repository: %v, to a missing one: %v", name, copied, wantCopy)
		}
		if errs.KindOf(trash) != errs.NotFound || text(trash) != text(wantTrash) {
			t.Errorf("the trash of a hidden %s repository: %v, of a missing one: %v", name, trash, wantTrash)
		}
	}
	for _, key := range []string{"open", "ghost"} { // without a credential both answer 401, so neither says which of them exists
		if copied, trash := ask(caller2(&rights{access: &access{}, nobody: true}), nil, key); errs.KindOf(copied) != errs.Unauthenticated || errs.KindOf(trash) != errs.Unauthenticated {
			t.Errorf("no credential, repository %s: copy %v, trash %v", key, copied, trash)
		}
	}
	copied, trash := ask(caller2(&rights{access: &access{}, denied: []string{"deploy open", "manage open"}}), nil, "open")
	if copied != nil || trash != nil {
		t.Errorf("a repository the caller sees: copy %v, trash %v", copied, trash)
	}
}

// TestR_AUTHZ_029_AReadOfARemotesFilesRefusesNothing: a read of a remote's files that keeps something from who does not manage it asks for
// manage once and records no refusal of it. Unit tier, no data, microseconds.
func TestR_AUTHZ_029_AReadOfARemotesFilesRefusesNothing(t *testing.T) {
	remote := repository.Repository{ID: "9", Name: qr("npm-remote"), Class: repository.Remote, Format: "pkgfmt"}
	svc, err := New(Options{
		Items: &subtree{}, Formats: &scopedSeam{}, Repos: repos{"npm-remote": remote},
		Examined: func(context.Context, []int64) (map[int64]rc.Withheld, error) { return nil, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	r := &rights{access: &access{}, denied: []string{"manage npm-remote"}}
	k := svc.keptFrom(caller2(r), remote, nil, shows)
	if k.load(t.Context()) != nil || k.manages(t.Context()) || len(r.records()) != 0 || len(r.quiet) != 1 {
		t.Errorf("a reader's files of a remote: manages %v, the refusals %q, %d questions, want no refusal and one question", k.manage, r.records(), len(r.quiet))
	}
}
