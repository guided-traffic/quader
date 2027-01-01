package files

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/malware"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/repository"
)

// copySeam answers the copy facts by format: "generic" is served at /files/, "copier" has package names and a copier, "nocopy" has
// package names and a reason, "claims" has a copier and claims.
type copySeam struct{ packageSeam }

func (*copySeam) CopyFacts(repo repository.Repository) CopyFacts {
	switch repo.Format {
	case "generic":
		return CopyFacts{Known: true, Files: true}
	case "copier":
		return CopyFacts{Known: true, PackageNames: true, Copier: true}
	case "claims":
		return CopyFacts{Known: true, PackageNames: true, Copier: true, Claims: true}
	}
	return CopyFacts{Known: true, PackageNames: true, NoCopy: "its copier is not built"}
}

// TestR_STOR_019_TheTargetsFormatDecidesHowACopyIsTaken: a repository served at /files/ takes files one by one, below the source path
// only in another repository; a repository of another format refuses (422 not_a_package); one of the same format takes versions at
// their own paths through its copier (a format with claims after the shadowing check), refuses another target path (422
// target_path_fixed), and without a copier answers 422 copy_not_supported with its reason. Microseconds, no data.
func TestR_STOR_019_TheTargetsFormatDecidesHowACopyIsTaken(t *testing.T) {
	s := &Service{formats: &copySeam{}}
	repo := func(id, format string) repository.Repository {
		return repository.Repository{ID: id, Format: format, Class: repository.Local}
	}
	for _, tc := range []struct {
		name     string
		src, tgt repository.Repository
		from, to string
		code     string
		versions bool
	}{
		{"generic into generic", repo("1", "generic"), repo("2", "generic"), "a/b", "c/d", "", false},
		{"a format's files into generic", repo("1", "copier"), repo("2", "generic"), "a/b", "c", "", false},
		{"generic into a format", repo("1", "generic"), repo("2", "copier"), "a/b", "a/b", errs.CodeNotAPackage, false},
		{"another format", repo("1", "nocopy"), repo("2", "copier"), "a/b", "a/b", errs.CodeNotAPackage, false},
		{"the same format with a copier", repo("1", "copier"), repo("2", "copier"), "a/b", "a/b", "", true},
		{"another target path", repo("1", "copier"), repo("2", "copier"), "a/b", "x/b", errs.CodeTargetPathFixed, false},
		{"no copier", repo("1", "nocopy"), repo("2", "nocopy"), "a/b", "a/b", errs.CodeCopyNotSupported, false},
		{"a format with claims", repo("1", "claims"), repo("2", "claims"), "a/b", "a/b", "", true},
		{"a version into its own repository", repo("1", "copier"), repo("1", "copier"), "a/b", "a/b", errs.CodeInvalidPath, false},
		{"generic below the source in one repository", repo("1", "generic"), repo("1", "generic"), "a", "a/b", errs.CodeInvalidPath, false},
		{"generic beside the source in one repository", repo("1", "generic"), repo("1", "generic"), "a", "ab", "", false},
	} {
		op := copyOp{req: CopyRequest{SourcePath: tc.from, TargetPath: tc.to}, source: tc.src, target: tc.tgt}
		err := s.copyMode(&op)
		got := ""
		if e, ok := errs.As(err); ok {
			got = e.Code
		}
		if got != tc.code || op.versions != tc.versions || op.claims != (tc.versions && tc.tgt.Format == "claims") {
			t.Errorf("%s: code %q versions %v, want %q %v (%v)", tc.name, got, op.versions, tc.code, tc.versions, err)
		}
	}
}

// TestR_STOR_019_ARefusedItemRefusesItsWholeUnit: one item a unit may not take refuses the unit, reported for every file of it; the
// first refused unit ends the rest under stopOnError. Microseconds, no data.
func TestR_STOR_019_ARefusedItemRefusesItsWholeUnit(t *testing.T) {
	sum := make([]byte, 32)
	u := items.CopyUnit{Key: "v1", Files: []items.CopyFile{{Source: "p/1/a", Target: "p/1/a", SHA256: sum}, {Source: "p/1/b", Target: "p/1/b", SHA256: sum}}}
	s := &Service{items: &store{found: true, live: items.Item{Kind: items.KindFile}}}
	op := copyOp{target: repository.Repository{Format: "generic"}}
	refuse := func(srcOK, tgtOK []bool) []items.CopyMessage {
		t.Helper()
		if first, _ := s.refusedTargets(op, []items.CopyUnit{u}, srcOK, tgtOK); first[0] != nil {
			return first[0]
		}
		msgs, err := s.refuseUnit(t.Context(), op, s.gatesOf(Caller{}, op, s.keptFrom(Caller{}, op.source, nil, serves)), u, 0)
		if err != nil {
			t.Fatal(err)
		}
		return msgs
	}
	msgs := refuse([]bool{true, false}, []bool{true, true})
	if len(msgs) != 2 || msgs[0].Path != "p/1/b" || msgs[0].Code != errs.CodeForbidden || msgs[1].Path != "p/1/a" || msgs[1].Code != errs.CodeForbidden {
		t.Fatalf("a unit with one refused source: %+v", msgs)
	}
	if msgs := refuse([]bool{true, true}, []bool{true, false}); len(msgs) != 2 || msgs[0].Path != "p/1/b" {
		t.Fatalf("a unit with one refused target: %+v", msgs)
	}
	if msgs := refuse([]bool{true, true}, []bool{true, true}); msgs != nil {
		t.Fatalf("an allowed unit: %+v", msgs)
	}
}

// shadowSeam answers the shadowing check by name: "lodash" is served by a remote (refused), "@acme/ui" is served and the caller holds
// manage (proceeds, shadowing), of "unheard" nobody could say it (refused), any other name is clear. It counts the checks.
type shadowSeam struct {
	copySeam
	asked map[string]int
	// kinds are the origins asked about, and paths the paths handed over, in order.
	kinds []repository.NameOrigin
	paths []string
	// sources are the repositories the copies named as their source, in order; a restore names none.
	sources []string
}

func (s *shadowSeam) CopyOutShadowCheck(ctx context.Context, source, target repository.Repository, idx *authz.Index, sub authz.Subject, name, path string, origin repository.NameOrigin) (ShadowResult, error) {
	s.sources = append(s.sources, source.Name.Key)
	return s.CopyShadowCheck(ctx, target, idx, sub, name, path, origin)
}

func (s *shadowSeam) CopyShadowCheck(_ context.Context, _ repository.Repository, _ *authz.Index, _ authz.Subject, name, path string, origin repository.NameOrigin) (ShadowResult, error) {
	s.asked[name]++
	s.kinds, s.paths = append(s.kinds, origin), append(s.paths, path)
	switch name {
	case "lodash":
		return ShadowResult{Refusal: errs.E(errs.Forbidden, errs.CodeShadowsRemotePackage, "shadows")}, nil
	case "unheard":
		return ShadowResult{Refusal: errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable, "no answer")}, nil
	case "@acme/ui":
		return ShadowResult{Proceed: true, Shadowed: []items.ShadowPair{{Virtual: "it/npm-all", Remote: "it/npm-remote"}}}, nil
	}
	return ShadowResult{Proceed: true}, nil
}

// TestR_STOR_019_TheShadowingCheckRunsOncePerNameAndRefusesItsUnits: a copy into a format with claims asks the shadowing check once
// per package name of the operation; a name it refuses refuses every unit of the name, per item with the check's code, and a unit that
// passes carries what the copy records; a file that is no version is not asked about. The check is handed the path the first file of the
// name's first unit takes in the target (Q-STOR-8240), and the repository the copy takes its versions from. Microseconds, no data.
func TestR_STOR_019_TheShadowingCheckRunsOncePerNameAndRefusesItsUnits(t *testing.T) {
	seam := &shadowSeam{asked: map[string]int{}}
	s := &Service{formats: seam}
	unit := func(pkg, version string, files ...string) items.CopyUnit {
		u := items.CopyUnit{Version: &items.CopyVersion{Package: pkg, Version: version, TargetPackage: pkg, TargetVersion: version}}
		for _, f := range files {
			u.Files = append(u.Files, items.CopyFile{Source: "from/" + f, Target: f})
		}
		return u
	}
	units := []items.CopyUnit{
		unit("lodash", "4.17.21", "lodash/-/lodash-4.17.21.tgz"),
		unit("@acme/ui", "1.4.0", "@acme/ui/-/ui-1.4.0.tgz", "@acme/ui/-/ui-1.4.0.sigstore"),
		unit("lodash", "4.17.20", "lodash/-/lodash-4.17.20.tgz"),
		unit("@acme/ui", "1.5.0", "@acme/ui/-/ui-1.5.0.tgz"),
		{Files: []items.CopyFile{{Source: "README", Target: "README"}}},
	}
	b := &CopyBinding{}
	c := Caller{Access: &access{allow: true}}
	from := repository.Repository{Name: qname.Repo{Project: "it", Key: "npm-remote"}, Class: repository.Remote}
	allowed, msgs, err := s.shadowUnits(t.Context(), c, copyOp{source: from}, units, b)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"npm-remote", "npm-remote"}; !slices.Equal(seam.sources, want) {
		t.Errorf("the check was handed the sources %q, want %q", seam.sources, want)
	}
	if seam.asked["lodash"] != 1 || seam.asked["@acme/ui"] != 1 || len(seam.asked) != 2 {
		t.Errorf("checks asked: %v", seam.asked)
	}
	if want := []string{"lodash/-/lodash-4.17.21.tgz", "@acme/ui/-/ui-1.4.0.tgz"}; !slices.Equal(seam.paths, want) {
		t.Errorf("the check was handed %q, want the first target path of each name, %q", seam.paths, want)
	}
	if len(msgs) != 2 || msgs[0].Code != errs.CodeShadowsRemotePackage || msgs[1].Path != "from/lodash/-/lodash-4.17.20.tgz" {
		t.Errorf("messages: %+v", msgs)
	}
	if len(allowed) != 3 || allowed[0].Shadow.Package != "@acme/ui" || len(allowed[0].Shadow.Shadowed) != 1 || allowed[2].Version != nil {
		t.Errorf("allowed: %+v", allowed)
	}
	if _, ok := b.Bases["@acme/ui"]; !ok || len(b.Bases) != 2 {
		t.Errorf("the binding's bases: %v", b.Bases)
	}
	// A name is asked once per origin: its own versions and those of an upstream's a copy brings are two questions (R-REPO-048), and the
	// auto claim confirms the membership the own one read.
	up := unit("vue", "3.0.0", "vue/-/vue-3.0.0.tgz")
	up.Upstream = true
	kinds := &shadowSeam{asked: map[string]int{}}
	mixed := []items.CopyUnit{up, unit("vue", "3.1.0", "vue/-/vue-3.1.0.tgz"), up}
	if got, _, err := (&Service{formats: kinds}).shadowUnits(t.Context(), c, copyOp{}, mixed, &CopyBinding{}); err != nil || len(got) != 3 ||
		!slices.Equal(kinds.kinds, []repository.NameOrigin{repository.FetchedName, repository.OwnName}) {
		t.Errorf("an upstream's version beside an own one: %d units, asked %v, %v", len(got), kinds.kinds, err)
	}
	// Under stopOnError the units after the first refused one are not run.
	allowed, _, err = s.shadowUnits(t.Context(), c, copyOp{req: CopyRequest{StopOnError: true}}, units, &CopyBinding{})
	if err != nil || len(allowed) != 0 {
		t.Errorf("stopOnError: %d units, %v", len(allowed), err)
	}
	// A seam without the check refuses the copy.
	if _, _, err := (&Service{formats: &copySeam{}}).shadowUnits(t.Context(), c, copyOp{}, units, &CopyBinding{}); errs.KindOf(err) != errs.Internal {
		t.Errorf("no check wired: %v", err)
	}
}

// TestR_REPO_048_ACopyInFrontOfARemotePackageSaysSoOnce: the first version of a package the copy took, or its dry run, in front of a
// remote repository's package carries the note, with the claim the transaction created and beside a note of the format; a further version of
// the package, one of another batch included, a refused version and one in front of nothing carry none.
func TestR_REPO_048_ACopyInFrontOfARemotePackageSaysSoOnce(t *testing.T) {
	front := &repository.InFront{Repository: "it/npm-local", Pairs: []repository.InFrontPair{{Virtual: "it/npm-all"}}}
	unit := func(key, pkg string, f *repository.InFront) items.CopyUnit {
		return items.CopyUnit{Key: key, Version: &items.CopyVersion{TargetPackage: pkg}, Shadow: items.ShadowNote{Package: pkg, InFront: f}}
	}
	units := []items.CopyUnit{unit("v1", "ui", front), unit("v2", "ui", front), unit("v3", "ui", front), unit("v4", "lib", nil), unit("v5", "go", front)}
	versions := []items.CopyVersionResult{
		{Unit: "v1", Outcome: items.VersionRefused},
		{Unit: "v2", Outcome: items.VersionDone},
		{Unit: "v3", Outcome: items.VersionDone},
		{Unit: "v4", Outcome: items.VersionDone},
		{Unit: "v5", Outcome: items.VersionUnchanged, Notes: []items.CopyNote{{Code: "go_copied_unverified"}}},
	}
	op := copyOp{told: map[string]bool{}}
	tellInFront(op, units, &CopyBinding{Claimed: map[string]bool{"ui": true}}, versions)
	var got []string
	for _, v := range versions {
		said := v.Unit
		for _, n := range v.Notes {
			said += " " + n.Code
			if n.InFront != nil {
				said += " claimed=" + strconv.FormatBool(n.InFront.Claimed)
			}
		}
		got = append(got, said)
	}
	want := []string{"v1", "v2 shadows_remote claimed=true", "v3", "v4", "v5 go_copied_unverified shadows_remote claimed=false"}
	if !slices.Equal(got, want) {
		t.Errorf("noted %q, want %q", got, want)
	}
	if text := versions[1].Notes[0].Text; !strings.Contains(text, "in it/npm-all, no longer from a remote repository") {
		t.Errorf("the note says %q", text)
	}
	next := []items.CopyVersionResult{{Unit: "v2", Outcome: items.VersionDone}}
	if tellInFront(op, units, &CopyBinding{}, next); next[0].Notes != nil || front.Claimed {
		t.Errorf("the next batch says it again: %+v", next)
	}
}

// fetchSeam is a format whose remote copies fetch the .prov beside an archive: the upstream holds the .prov of "signed" and none of
// "unsigned", and its fetch of "down", or of every file with down, fails. It counts the fetches.
type fetchSeam struct {
	copySeam
	fetched []string
	down    bool
	// asksNone is a replica that contacts no upstream.
	asksNone bool
}

func (s *fetchSeam) AsksUpstream() (bool, error) { return !s.asksNone, nil }

func (*fetchSeam) CopyFetches(_ context.Context, _ repository.Repository, paths []string) ([]CopyWant, error) {
	var out []CopyWant
	for _, p := range paths {
		if !slices.Contains(paths, p+".prov") && !strings.HasSuffix(p, ".prov") {
			out = append(out, CopyWant{Path: p + ".prov"})
		}
	}
	return out, nil
}

func (s *fetchSeam) CopyFetch(_ context.Context, _ repository.Repository, _ *authz.Index, _ authz.Subject, want CopyWant) (bool, error) {
	path := want.Path
	s.fetched = append(s.fetched, path)
	switch {
	case s.down, strings.Contains(path, "/down-"):
		return false, &CopyFetchRefused{Code: errs.CodeHelmProvenanceUnavailable, Text: "The remote is offline.", Fetch: offlineFetch()}
	case strings.Contains(path, "/signed-"):
		return true, nil
	}
	return false, nil
}

// offlineFetch is the failure of a fetch through an offline remote.
func offlineFetch() items.CopyFetchFailure {
	return items.CopyFetchFailure{
		Class: remotecuration.ClassCircuitOpen, Side: remotecuration.SideQuader, Step: remotecuration.StepRequest, Code: errs.CodeNotCachedOffline,
		Retry: items.CopyFetchRetry{Decision: remotecuration.RetryNone, Reason: remotecuration.RetryRepeats}, Trace: "t1",
	}
}

// planStore plans a version again with its archive and its .prov, as the remote holds them after the fetch.
type planStore struct{ CopyStore }

func (planStore) PlanVersion(_ context.Context, _ items.RepoRef, v items.CopyVersion) (items.CopyPlan, error) {
	a := "charts/" + v.Package + "/" + v.Package + "-" + v.Version + ".tgz"
	return items.CopyPlan{Units: []items.CopyUnit{{Version: &v, Files: []items.CopyFile{{Source: a, Target: a}, {Source: a + ".prov", Target: a + ".prov"}}}}}, nil
}

// noProv holds every action but the read of the .prov files of "hidden".
type noProv struct{ access }

func (a *noProv) PathsAllowed(ctx context.Context, base authz.Coordinate, act authz.Action, paths []string, c authz.Classifier) ([]bool, error) {
	out, err := a.access.PathsAllowed(ctx, base, act, paths, c)
	for i, p := range paths {
		out[i] = out[i] && (act != authz.Read || !strings.HasPrefix(p, "charts/hidden/"))
	}
	return out, err
}

// TestR_STOR_019_ACopyOutOfARemoteFetchesWhatItsFormatNamesBeforeItsTransaction: a copy of versions out of a remote fetches, through
// the remote and as the caller, each file the source's format names as missing (a Helm chart's .prov, Q-STOR-808, Q-HELM-41) once, and
// plans the unit again when the fetch brought one; the upstream's 404 copies the version as it is; a failed fetch refuses the unit with
// the format's code and the failure as each of its messages carries it, and a path the caller may not read refuses it as forbidden without a fetch; a unit that holds the file is not
// fetched for, a copy out of a local repository fetches nothing, and under stopOnError the units after a refused one go nowhere.
// Microseconds, no data.
func TestR_STOR_019_ACopyOutOfARemoteFetchesWhatItsFormatNamesBeforeItsTransaction(t *testing.T) {
	unit := func(name string, prov bool) items.CopyUnit {
		a := "charts/" + name + "/" + name + "-1.0.0.tgz"
		u := items.CopyUnit{
			Key: name, Version: &items.CopyVersion{Package: name, Version: "1.0.0", TargetPackage: name, TargetVersion: "1.0.0"},
			Files: []items.CopyFile{{Source: a, Target: a}},
		}
		if prov {
			u.Files = append(u.Files, items.CopyFile{Source: a + ".prov", Target: a + ".prov"})
		}
		return u
	}
	units := []items.CopyUnit{unit("signed", false), unit("unsigned", false), unit("down", false), unit("hidden", false), unit("whole", true)}
	remote := repository.Repository{ID: "1", Format: "helm", Class: repository.Remote}
	op := copyOp{source: remote, versions: true}
	seam := &fetchSeam{}
	s := &Service{formats: seam}
	charged := 0
	c := Caller{Access: &noProv{access{allow: true}}, Upstream: func(ctx context.Context, _ repository.Repository) (context.Context, func()) {
		charged++
		return ctx, func() {}
	}}
	all, next, msgs, _, err := s.fetchUnits(t.Context(), c, planStore{}, op, units)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"charts/signed/signed-1.0.0.tgz.prov", "charts/unsigned/unsigned-1.0.0.tgz.prov", "charts/down/down-1.0.0.tgz.prov"}; !slices.Equal(seam.fetched, want) || charged != 1 {
		t.Errorf("fetched %v with %d charges, want %v with one", seam.fetched, charged, want)
	}
	if len(all) != 5 || len(all[0].Files) != 2 || len(all[1].Files) != 1 {
		t.Errorf("the units as planned now: %+v", all)
	}
	var keys []string
	for _, u := range next {
		keys = append(keys, u.Key)
	}
	if !slices.Equal(keys, []string{"signed", "unsigned", "whole"}) {
		t.Errorf("the units that go on: %v", keys)
	}
	if len(msgs) != 2 || msgs[0].Code != errs.CodeHelmProvenanceUnavailable || msgs[0].Path != "charts/down/down-1.0.0.tgz" ||
		msgs[0].Text != "The remote is offline." || msgs[0].Fetch == nil || *msgs[0].Fetch != offlineFetch() ||
		msgs[1].Code != errs.CodeForbidden || msgs[1].Path != "charts/hidden/hidden-1.0.0.tgz" || msgs[1].Fetch != nil {
		t.Errorf("the refusals: %+v", msgs)
	}

	seam.fetched = nil
	stop := op
	stop.req.StopOnError = true
	if _, next, _, _, _ := s.fetchUnits(t.Context(), c, planStore{}, stop, units); len(next) != 2 || len(seam.fetched) != 3 {
		t.Errorf("stopOnError: %d units go on after %d fetches, want 2 after 3", len(next), len(seam.fetched))
	}
	seam.fetched = nil
	local := op
	local.source.Class = repository.Local
	if _, next, msgs, _, _ := s.fetchUnits(t.Context(), c, planStore{}, local, units); len(next) != 5 || msgs != nil || seam.fetched != nil {
		t.Errorf("out of a local repository: %d units, %v, fetched %v", len(next), msgs, seam.fetched)
	}
}

// TestR_STOR_019_ATargetsRefusalComesBeforeTheFetch: a unit that lacks a file of the remote is asked first what the target answers without
// a cost: deploy on its paths, the patterns and the upload limit for the files the remote holds. A refused unit is reported with the
// target's refusal, also where its source would have refused it too, and nothing is fetched for it, no list and no file, and no charge
// begins; the unit beside it is fetched and goes on. A fetched file is decided afterwards. Unit tier, microseconds, no data.
func TestR_STOR_019_ATargetsRefusalComesBeforeTheFetch(t *testing.T) {
	unit := func(name string) items.CopyUnit {
		a := "charts/" + name + "/" + name + "-1.0.0.tgz"
		return items.CopyUnit{
			Key: name, Version: &items.CopyVersion{Package: name, Version: "1.0.0", TargetPackage: name, TargetVersion: "1.0.0"},
			Files: []items.CopyFile{{Source: a, Target: a, Size: 6}},
		}
	}
	const prov = "charts/signed/signed-1.0.0.tgz.prov"
	for name, tc := range map[string]struct {
		denied   []string
		config   string
		limit    int64
		listed   bool
		asksNone bool
		stop     bool
		code     string // of the unit "no"; "" when it is not refused
		text     string
		fetched  []string
	}{
		"no deploy":                       {denied: []string{"deploy open charts/no/"}, code: errs.CodeForbidden, text: "deploy", fetched: []string{prov}},
		"refused on both sides":           {denied: []string{"deploy open charts/no/", "read held charts/no/"}, code: errs.CodeForbidden, text: "deploy", fetched: []string{prov}},
		"a path the patterns leave out":   {config: `{"excludePatterns":["charts/no/**"]}`, code: errs.CodeNotAdmitted, fetched: []string{prov}},
		"a held file above the limit":     {limit: 5, code: errs.CodeTooLarge},
		"a list named first":              {denied: []string{"deploy open charts/no/"}, listed: true, code: errs.CodeForbidden, text: "deploy", fetched: []string{"v2/files", "charts/signed-1.txz", "charts/down-log"}},
		"stopOnError":                     {denied: []string{"deploy open charts/no/"}, stop: true, code: errs.CodeForbidden, text: "deploy"},
		"a replica that asks no upstream": {denied: []string{"deploy open"}, asksNone: true, code: errs.CodeForbidden, text: "deploy"},
		"a target that takes both":        {fetched: []string{"charts/no/no-1.0.0.tgz.prov", prov}},
	} {
		t.Run(name, func(t *testing.T) {
			seam, charged := &listedSeam{fetchSeam: fetchSeam{asksNone: tc.asksNone}}, 0
			svc, _ := heldSource(t, items.Item{ID: 1}, func(r *repository.Repository) { r.Class = repository.Remote }, func(r *repository.Repository) {
				if tc.config != "" {
					b := built(t, "generic", tc.config)
					b.ID, b.Name = r.ID, r.Name
					*r = b
				}
			}, false, func(o *Options) {
				if o.Formats = CopyFetching(&seam.fetchSeam).(Formats); tc.listed {
					o.Formats = seam
				}
			})
			op := copyOp{source: svc.repos.(repos)["held"], target: svc.repos.(repos)["open"], versions: true, limit: tc.limit}
			op.req = CopyRequest{Source: op.source.Name, Target: op.target.Name, StopOnError: tc.stop}
			c := caller2(&rights{access: &access{}, denied: tc.denied})
			c.Upstream = func(ctx context.Context, _ repository.Repository) (context.Context, func()) {
				charged++
				return ctx, func() {}
			}
			_, next, msgs, _, err := svc.fetchUnits(t.Context(), c, planStore{}, op, []items.CopyUnit{unit("no"), unit("signed")})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(seam.fetched, tc.fetched) || charged != min(len(tc.fetched), 1) {
				t.Errorf("fetched %v in %d charges, want %v", seam.fetched, charged, tc.fetched)
			}
			if tc.code == "" {
				if len(msgs) != 0 || len(next) != 2 {
					t.Errorf("%d units go on, %+v", len(next), msgs)
				}
				return
			}
			if len(msgs) == 0 || msgs[0].Code != tc.code || msgs[0].Path != "charts/no/no-1.0.0.tgz" || !strings.Contains(msgs[0].Text, tc.text) {
				t.Errorf("the refusal: %+v", msgs)
			}
			for _, u := range next {
				if u.Key == "no" {
					t.Error("the refused unit goes on")
				}
			}
			if err := svc.asksElsewhere(t.Context(), op, next); err != nil {
				t.Errorf("handed to a job: %v", err)
			}
		})
	}

	// What the fetch brought is decided with its unit: a file above the limit refuses it then.
	svc, _ := heldSource(t, items.Item{ID: 1}, nil, nil, false)
	op := copyOp{source: svc.repos.(repos)["held"], target: svc.repos.(repos)["open"], versions: true, limit: 10}
	op.req = CopyRequest{Source: op.source.Name, Target: op.target.Name}
	whole := unit("signed")
	whole.Files = append(whole.Files, items.CopyFile{Source: prov, Target: prov, Size: 11})
	c := caller2(&rights{access: &access{}})
	if _, msgs, _, err := svc.decideUnits(t.Context(), c, op, svc.keptFrom(c, op.source, nil, serves), []items.CopyUnit{whole}); err != nil || len(msgs) == 0 || msgs[0].Code != errs.CodeTooLarge || msgs[0].Path != prov {
		t.Errorf("a fetched file above the limit: %+v, %v", msgs, err)
	}
}

// listedSeam is a format whose upstream lists a version's files: before the listing was read it names one file by its default name.
type listedSeam struct {
	fetchSeam
	unlisted bool // the listing cannot be read
	listed   bool
}

func (s *listedSeam) CopyFetches(context.Context, repository.Repository, []string) ([]CopyWant, error) {
	out := []CopyWant{{Path: "v2/files", Listing: true}}
	if s.listed {
		return append(out, CopyWant{Path: "charts/signed-1.txz"}, CopyWant{Path: "charts/down-log", Optional: true}), nil
	}
	return append(out, CopyWant{Path: "charts/signed-1.tgz"}), nil
}

func (s *listedSeam) CopyFetch(ctx context.Context, repo repository.Repository, idx *authz.Index, sub authz.Subject, want CopyWant) (bool, error) {
	if want.Listing {
		s.fetched = append(s.fetched, want.Path)
		if s.listed = !s.unlisted; s.unlisted {
			return false, &CopyFetchRefused{Code: errs.CodeConflict}
		}
		return true, nil
	}
	return s.fetchSeam.CopyFetch(ctx, repo, idx, sub, want)
}

// TestR_STOR_019_ACopyReadsTheUpstreamsListFirst: where the source's format names an upstream's list, the copy reads it before it asks the
// format which files to fetch (Q-STOR-36070); a list that cannot be read leaves what the format names without it, and a file the version is
// whole without refuses nothing when its fetch fails. A replica that contacts no upstream reads no list and hands the copy to its job. Unit
// tier, microseconds, no data.
func TestR_STOR_019_ACopyReadsTheUpstreamsListFirst(t *testing.T) {
	a := "charts/signed/signed-1.0.0.tgz"
	units := []items.CopyUnit{{
		Key: "v1", Version: &items.CopyVersion{Package: "signed", Version: "1.0.0", TargetPackage: "signed", TargetVersion: "1.0.0"},
		Files: []items.CopyFile{{Source: a, Target: a}},
	}}
	op := copyOp{source: repository.Repository{ID: "1", Format: "helm", Class: repository.Remote}, versions: true}
	c := Caller{Access: &access{allow: true}}
	for _, tc := range []struct {
		seam *listedSeam
		want []string
	}{
		{&listedSeam{}, []string{"v2/files", "charts/signed-1.txz", "charts/down-log"}},
		{&listedSeam{unlisted: true}, []string{"v2/files", "charts/signed-1.tgz"}},
		{&listedSeam{fetchSeam: fetchSeam{asksNone: true}}, nil},
	} {
		s := &Service{formats: tc.seam}
		_, next, msgs, _, err := s.fetchUnits(t.Context(), c, planStore{}, op, units)
		if err != nil || len(next) != 1 || msgs != nil || !slices.Equal(tc.seam.fetched, tc.want) {
			t.Errorf("fetched %v, want %v; %d units go on, %v, %v", tc.seam.fetched, tc.want, len(next), msgs, err)
		}
		if err := s.asksElsewhere(t.Context(), op, next); errs.IsUpstreamElsewhere(err) != tc.seam.asksNone {
			t.Errorf("handed to a job: %v", err)
		}
	}
}

// remoteFetches is the copier format of the copy tests with the fetches of fetchSeam; charged are the subjects its fetches ran for, as
// the context of each carries them.
type remoteFetches struct {
	fetchSeam
	charged []string
}

type chargedTo struct{}

func (s *remoteFetches) CopyFetch(ctx context.Context, repo repository.Repository, idx *authz.Index, sub authz.Subject, want CopyWant) (bool, error) {
	who, _ := ctx.Value(chargedTo{}).(string)
	s.charged = append(s.charged, who)
	return s.fetchSeam.CopyFetch(ctx, repo, idx, sub, want)
}

// brokenStore ends a copy at its transaction, after its fetches.
type brokenStore struct{ sourceStore }

var errBroken = errors.New("the transaction failed")

func (*brokenStore) Copy(context.Context, items.CopySpec) (items.CopyResult, error) {
	return items.CopyResult{}, errBroken
}

// TestR_STOR_019_ACopyJobsFetchesAreChargedToWhoAskedForTheCopy: what a copy's job fetches through a remote before its transaction runs
// in the charge of the subject the job carries, on the standing read for the attempt (Q-STOR-15190), and the charge ends with the batch's
// fetches. Unit tier, a store of two rows whose transaction fails, microseconds.
func TestR_STOR_019_ACopyJobsFetchesAreChargedToWhoAskedForTheCopy(t *testing.T) {
	seam := &remoteFetches{}
	st := &brokenStore{}
	svc, src := heldSource(t, items.Item{ID: 1, Size: 1, Malware: malware.Verdict{Known: true, State: malware.StateClean}},
		func(r *repository.Repository) { r.Class = repository.Remote }, func(r *repository.Repository) { r.Format = "copier" }, false,
		func(o *Options) { o.Items, o.Formats = st, seam })
	st.sourceStore = *src
	st.version = &items.CopyVersion{Package: "ui", Version: "1.0.0", TargetPackage: "ui", TargetVersion: "1.0.0"}
	begin := func(context.Context, authz.Subject, ...qname.Repo) (Access, error) { return &access{allow: true}, nil }
	ended := 0
	charge := func(sub authz.Subject, now authz.Standing, _ *authz.Index) func(context.Context, repository.Repository) (context.Context, func()) {
		return func(ctx context.Context, repo repository.Repository) (context.Context, func()) {
			return context.WithValue(ctx, chargedTo{}, sub.ID+" "+now.TechnicalTokenID+" at "+repo.Name.Key), func() { ended++ }
		}
	}
	a := CopyJobArgs{Request: CopyRequest{Source: qr("held"), SourcePath: "ui", Target: qr("open"), TargetPath: "ui"}, SourceID: 1, TargetID: 2}
	_, err := svc.runCopyJob(t.Context(), &jobs.Run{}, a, anna, begin, &standings{now: authz.Standing{TechnicalTokenID: "tt-1"}}, charge)
	if !errors.Is(err, errBroken) {
		t.Fatalf("the job: %v", err)
	}
	if want := []string{"u-1 tt-1 at held", "u-1 tt-1 at held"}; !slices.Equal(seam.charged, want) || ended != 1 {
		t.Errorf("the fetches of %v were charged to %q, %d charges ended; want %q and one", seam.fetched, seam.charged, ended, want)
	}
}

// TestR_STOR_019_ACopysResultCarriesTheFailedFetch: a version whose file the source remote could not fetch is refused in the copy's
// result, not with an error, so that a job, whose batches run the same step, ends with it and repeats nothing (Q-STOR-21880): every
// message of its files and its version result carry the failure (Q-STOR-21860). Unit tier, a store of two rows, microseconds.
func TestR_STOR_019_ACopysResultCarriesTheFailedFetch(t *testing.T) {
	st := &brokenStore{}
	svc, src := heldSource(t, items.Item{ID: 1, Size: 1, Malware: malware.Verdict{Known: true, State: malware.StateClean}},
		func(r *repository.Repository) { r.Class = repository.Remote }, func(r *repository.Repository) { r.Format = "copier" }, false,
		func(o *Options) { o.Items, o.Formats = st, &fetchSeam{down: true} })
	st.sourceStore = *src
	st.version = &items.CopyVersion{Package: "ui", Version: "1.0.0", TargetPackage: "ui", TargetVersion: "1.0.0"}
	out, err := svc.Copy(t.Context(), Caller{Access: &access{allow: true}}, CopyRequest{Source: qr("held"), SourcePath: "ui", Target: qr("open"), TargetPath: "ui"})
	if err != nil {
		t.Fatal(err)
	}
	res := out.Result
	if len(res.Messages) != 2 || len(res.Versions) != 1 || res.Versions[0].Outcome != items.VersionRefused {
		t.Fatalf("the result: %+v", res)
	}
	for _, f := range []*items.CopyFetchFailure{res.Messages[0].Fetch, res.Messages[1].Fetch, res.Versions[0].Fetch} {
		if f == nil || *f != offlineFetch() {
			t.Errorf("the failure: %+v", f)
		}
	}
}
