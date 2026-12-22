package store

import (
	"context"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// TestR_CUR_001_AFormatWithoutPackageNamesTakesSectionsAlone holds the store's check of a rule of a remote of a format without package
// names (R-CUR-001, Q-REPO-545): a section's pattern is compiled as a path pattern, and a package or a version rule, a range with it, the
// switch and the allow of the stored packages answer 422 not_applicable, since each names a package. A format with package names keeps
// its name patterns.
func TestR_CUR_001_AFormatWithoutPackageNamesTakesSectionsAlone(t *testing.T) {
	reg := catalog.NewRegistry()
	reg.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "pathfmt", Classes: []catalog.Class{catalog.Remote}, Layout: "pathfmt", ProtocolBasePath: catalog.FilesBasePath,
		PatternSubject: catalog.SubjectPath,
	}})
	reg.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "namefmt", Classes: []catalog.Class{catalog.Remote}, Layout: "namefmt", ProtocolBasePath: "/api/namefmt/{project}/{key}/",
		PatternSubject: catalog.SubjectName, PackageNames: true,
	}, Names: lower{}})
	var compiledAsPath []bool
	s := &Store{o: Options{Catalog: reg, Compile: func(_ string, paths bool) (rules.Matcher, error) {
		compiledAsPath = append(compiledAsPath, paths)
		return func(string) bool { return false }, nil
	}}}
	files, names := Target{ID: 1, Format: "pathfmt"}, Target{ID: 2, Format: "namefmt"}

	if r, err := s.Canonical(files, Input{Kind: rc.KindSection, Pattern: "v*/**", Effect: rc.Allow}); err != nil || r.Pattern != "v*/**" {
		t.Fatalf("section = %+v, %v", r, err)
	}
	if _, err := s.Canonical(names, Input{Kind: rc.KindSection, Pattern: "acme-*", Effect: rc.Block}); err != nil {
		t.Fatal(err)
	}
	if len(compiledAsPath) != 2 || !compiledAsPath[0] || compiledAsPath[1] {
		t.Fatalf("compiled as path = %v, want [true false]", compiledAsPath)
	}
	notApplicable := func(what string, err error) {
		t.Helper()
		if e, ok := errs.As(err); !ok || e.Status() != 422 || e.Code != errs.CodeNotApplicable {
			t.Errorf("%s = %v, want 422 not_applicable", what, err)
		}
	}
	for _, in := range []Input{
		{Kind: rc.KindPackage, Name: "tool", Effect: rc.Block},
		{Kind: rc.KindPackage, Name: "tool", Effect: rc.Allow, Range: rc.Range{From: "1.0.0"}},
		{Kind: rc.KindVersion, Name: "tool", Version: "1.0.0", Effect: rc.Allow},
	} {
		_, err := s.Canonical(files, in)
		if e, ok := errs.As(err); !ok || e.Status() != 422 || e.Code != errs.CodeValidation || len(e.Fields) != 1 || e.Fields[0].Pointer != "/kind" || e.Fields[0].Reason != errs.ReasonNotForKind {
			t.Errorf("%s rule = %v, want 422 validation_failed at /kind", in.Kind, err)
		}
	}
	_, err := s.SwitchTx(t.Context(), nil, files, Caller{}, SwitchInput{Name: "tool", Delivered: true})
	notApplicable("the switch", err)
	_, _, err = s.AllowStoredTx(t.Context(), nil, files, Caller{})
	notApplicable("the allow of the stored packages", err)
	if s.NamesNoPackage("namefmt") != nil || s.NamesNoPackage("unknown") != nil {
		t.Error("a format with package names, or one the catalog does not know, is refused as one without")
	}
}

// asyncEvents keeps the events of Record.
type asyncEvents struct{ got []audit.Event }

func (a *asyncEvents) Record(_ context.Context, ev audit.Event)             { a.got = append(a.got, ev) }
func (a *asyncEvents) RecordTx(context.Context, meta.Tx, audit.Event) error { return nil }

// TestR_CUR_004_ARefusalOfAPathCountsInNoRequestList: the refusal of a file of a format without package names writes its event with the
// path and no package, and counts in no request list, since such a format takes no request (R-CUR-004, Q-REPO-545); a package's
// refusal still does.
func TestR_CUR_004_ARefusalOfAPathCountsInNoRequestList(t *testing.T) {
	ev := &asyncEvents{}
	r := NewRecorder(RecorderOptions{Audit: ev})
	repo := qname.Repo{Project: "it", Key: "files"}
	r.Refused(t.Context(), &rules.Refusal{RepoID: 1, Repo: repo, Reason: rc.ReasonBlocked, Kind: rules.KindArtifact, Path: "nightly/x.bin"}, RefusalContext{})
	if len(r.pending) != 0 {
		t.Fatalf("a path's refusal is pending for a request list: %v", r.pending)
	}
	if len(ev.got) != 1 || ev.got[0].Path != "nightly/x.bin" || !strings.Contains(string(ev.got[0].Details), `"package":null`) {
		t.Fatalf("events = %+v", ev.got)
	}
	r.Refused(t.Context(), &rules.Refusal{RepoID: 2, Repo: repo, Name: "lodash", Version: "1.0.0", Reason: rc.ReasonBlocked, Kind: rules.KindArtifact}, RefusalContext{})
	if len(r.pending) != 1 {
		t.Fatalf("a package's refusal is not pending: %v", r.pending)
	}
}
