package evaluate

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

func finding(status vuln.Status) *store.Finding {
	return &store.Finding{
		ID: "f1", AdvisoryID: "GHSA-1", Kind: advisory.KindVulnerability, Severity: advisory.SeverityMedium, CVSS: 5.3, Status: status,
		AdvisoryModifiedU: 100,
	}
}

func advisoryOf(sev advisory.Severity) *matched {
	return &matched{ID: "GHSA-1", Kind: advisory.KindVulnerability, Severity: sev, CVSS: 5.3, ModifiedUs: 100}
}

// R-VULN-012: a material change is a rise of the severity level, a kind that became malicious or an advisory that became
// known exploited; text, a lower severity or a new modification time are not.
func TestR_VULN_012_MaterialChange(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*matched)
		want   bool
	}{
		{"nothing changed", func(*matched) {}, false},
		{"the level rose", func(m *matched) { m.Severity = advisory.SeverityCritical }, true},
		{"the level fell", func(m *matched) { m.Severity = advisory.SeverityLow }, false},
		{"the score changed inside the level", func(m *matched) { m.CVSS = 6.1 }, false},
		{"the kind became malicious", func(m *matched) { m.Kind = advisory.KindMalicious }, true},
		{"the advisory became known exploited", func(m *matched) { m.KnownExploited = true }, true},
		{"the record was only modified", func(m *matched) { m.ModifiedUs = 200 }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := advisoryOf(advisory.SeverityMedium)
			c.mutate(m)
			if _, got := m.material(finding(vuln.StatusDismissed)); got != c.want {
				t.Errorf("material = %v, want %v", got, c.want)
			}
		})
	}
}

// R-VULN-012: the facts that changed, "modified" only when nothing else did.
func TestR_VULN_012_Changes(t *testing.T) {
	f := finding(vuln.StatusConfirmed)
	m := advisoryOf(advisory.SeverityMedium)
	if got := m.changes(f); len(got) != 0 {
		t.Errorf("unchanged: %v", got)
	}
	m.ModifiedUs = 300
	if got := strings.Join(m.changes(f), ","); got != "modified" {
		t.Errorf("modified only: %q", got)
	}
	m.Severity, m.FixAvailable, m.Fixed = advisory.SeverityHigh, true, []string{"1.2.0"}
	if got := strings.Join(m.changes(f), ","); got != "severity,fix" {
		t.Errorf("severity and fix: %q", got)
	}
}

// R-VULN-012: a resolved finding returns to the status it had; a blocked one blocked; a dismissed one needs triage again when
// a material change happened meanwhile; a finding without a recorded status needs triage.
func TestR_VULN_012_Redetected(t *testing.T) {
	cases := []struct {
		name       string
		before     vuln.Status
		raise      bool
		want       vuln.Status
		wantReopen bool
	}{
		{"confirmed", vuln.StatusConfirmed, false, vuln.StatusConfirmed, false},
		{"blocked", vuln.StatusBlocked, false, vuln.StatusBlocked, false},
		{"dismissed, nothing material", vuln.StatusDismissed, false, vuln.StatusDismissed, false},
		{"dismissed, the level rose meanwhile", vuln.StatusDismissed, true, vuln.StatusNeedsTriage, true},
		{"needs triage", vuln.StatusNeedsTriage, false, vuln.StatusNeedsTriage, false},
		{"none recorded", "", false, vuln.StatusNeedsTriage, false},
		{"garbage", "bogus", false, vuln.StatusNeedsTriage, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := finding(vuln.StatusResolved)
			f.BeforeResolution = c.before
			m := advisoryOf(advisory.SeverityMedium)
			if c.raise {
				m.Severity = advisory.SeverityCritical
			}
			got, reopened, _ := redetected(f, m)
			if got != c.want || reopened != c.wantReopen {
				t.Errorf("redetected = %s, %v; want %s, %v", got, reopened, c.want, c.wantReopen)
			}
		})
	}
}

// R-VULN-031: a finding resolved while dismissed and re-detected after its dismissal ended returns as the end returns it, to the
// status it had before the dismissal, with the change dismissal_expired; a material change still wins.
func TestR_VULN_031_ARedetectionAfterTheEndReturnsAsTheEndWould(t *testing.T) {
	for _, c := range []struct {
		name       string
		over       bool
		raise      bool
		before     vuln.Status
		want       vuln.Status
		wantReopen bool
		change     any
	}{
		{"the end not reached", false, false, vuln.StatusBlocked, vuln.StatusDismissed, false, nil},
		{"the end passed: blocked again", true, false, vuln.StatusBlocked, vuln.StatusBlocked, true, vuln.DismissalExpired},
		{"the end passed: confirmed again", true, false, vuln.StatusConfirmed, vuln.StatusConfirmed, true, vuln.DismissalExpired},
		{"the end passed, no earlier status", true, false, "", vuln.StatusNeedsTriage, true, vuln.DismissalExpired},
		{"a material change wins", true, true, vuln.StatusBlocked, vuln.StatusNeedsTriage, true, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := finding(vuln.StatusResolved)
			f.BeforeResolution, f.BeforeDismissal, f.DismissalOver = vuln.StatusDismissed, c.before, c.over
			m := advisoryOf(advisory.SeverityMedium)
			if c.raise {
				m.Severity = advisory.SeverityCritical
			}
			got, reopened, change := redetected(f, m)
			if got != c.want || reopened != c.wantReopen || (c.change != nil && change["change"] != c.change) {
				t.Errorf("redetected = %s, %v, %v; want %s, %v, %v", got, reopened, change, c.want, c.wantReopen, c.change)
			}
		})
	}
}

// R-VULN-015: the status a finding would have after the fill's evaluation decides the block of a miss.
func TestR_VULN_015_EffectiveStatus(t *testing.T) {
	m := advisoryOf(advisory.SeverityMedium)
	if got := effectiveStatus(nil, m); got != vuln.StatusNeedsTriage {
		t.Errorf("no finding: %s", got)
	}
	f := finding(vuln.StatusResolved)
	f.ResolvedReason, f.BeforeResolution = vuln.ResolvedVersionRemoved, vuln.StatusBlocked
	if got := effectiveStatus(f, m); got != vuln.StatusBlocked {
		t.Errorf("a blocked finding evicted: %s", got)
	}
	d := finding(vuln.StatusDismissed)
	if got := effectiveStatus(d, m); got != vuln.StatusDismissed {
		t.Errorf("dismissed: %s", got)
	}
	m.KnownExploited = true
	if got := effectiveStatus(d, m); got != vuln.StatusNeedsTriage {
		t.Errorf("dismissed, now known exploited: %s", got)
	}
}

// R-VULN-015: the finding that blocks is the one the lateral join returns: malicious first, then the higher level, then the
// smaller identifier.
func TestR_VULN_015_BetterBlock(t *testing.T) {
	mal := blocking{m: &matched{ID: "MAL-1", Severity: advisory.SeverityLow}, reason: vuln.BlockMalicious}
	hi := blocking{m: &matched{ID: "GHSA-2", Severity: advisory.SeverityHigh}, reason: vuln.BlockTriage}
	lo := blocking{m: &matched{ID: "GHSA-1", Severity: advisory.SeverityLow}, reason: vuln.BlockTriage}
	if !betterBlock(mal, hi) || betterBlock(hi, mal) {
		t.Error("a malicious block is not first")
	}
	if !betterBlock(hi, lo) || betterBlock(lo, hi) {
		t.Error("the higher level is not first")
	}
	lo2 := blocking{m: &matched{ID: "GHSA-0", Severity: advisory.SeverityLow}, reason: vuln.BlockTriage}
	if !betterBlock(lo2, lo) {
		t.Error("the smaller identifier is not first")
	}
}

type dottedAdapter struct{}

func (dottedAdapter) Ecosystem() string                       { return "test" }
func (dottedAdapter) AdvisoryName(n string) (string, bool)    { return n, true }
func (dottedAdapter) AdvisoryVersion(v string) (string, bool) { return v, strings.Count(v, ".") == 2 }

func (dottedAdapter) CompareVersions(a, b string) (int, error) {
	return strings.Compare(pad(a), pad(b)), nil
}

func pad(v string) string {
	parts := strings.Split(v, ".")
	for i, p := range parts {
		parts[i] = strings.Repeat("0", 4-len(p)) + p
	}
	return strings.Join(parts, ".")
}

// R-VULN-009, R-VULN-012: the entries of several records of one alias group are one advisory, the fixed versions and the fix
// flag are collected over the entries that affect the version, a withdrawn record matches nothing, and a group whose every
// entry is withdrawn is withdrawn.
func TestR_VULN_009_MatchVersionGroupsEntriesByCanonicalIdentifier(t *testing.T) {
	fixed := func(v string) advisory.Affected {
		return advisory.Affected{Name: "p", Ranges: []advisory.Range{{Type: advisory.RangeEcosystem, Events: []advisory.Event{{Kind: "introduced", Version: "0"}, {Kind: "fixed", Version: v}}}}, Fixed: []string{v}}
	}
	rows := []store.AffectedRow{
		{Name: "p", RecordID: "GHSA-1", CanonicalID: "GHSA-1", Kind: advisory.KindVulnerability, Severity: advisory.SeverityHigh, Entry: fixed("1.2.0")},
		{Name: "p", RecordID: "CVE-1", CanonicalID: "GHSA-1", Kind: advisory.KindVulnerability, Severity: advisory.SeverityHigh, Entry: fixed("1.5.0")},
		{Name: "p", RecordID: "GHSA-2", CanonicalID: "GHSA-2", Withdrawn: true, Kind: advisory.KindVulnerability, Severity: advisory.SeverityLow, Entry: fixed("9.0.0")},
		{Name: "p", RecordID: "GHSA-3", CanonicalID: "GHSA-3", Kind: advisory.KindVulnerability, Severity: advisory.SeverityLow, Entry: advisory.Affected{
			Name: "p", Ranges: []advisory.Range{{Type: advisory.RangeEcosystem, Events: []advisory.Event{{Kind: "introduced", Version: "0"}, {Kind: "fixed", Version: "bad"}}}},
		}},
	}
	g := groupAffected(rows)["p"]
	if !g.withdrawn["GHSA-2"] || g.withdrawn["GHSA-1"] {
		t.Errorf("withdrawn groups: %v", g.withdrawn)
	}
	var st stats
	got := matchVersion(dottedAdapter{}, g, "1.1.0", &st)
	if len(got) != 1 || got["GHSA-1"] == nil {
		t.Fatalf("matched %v", got)
	}
	if m := got["GHSA-1"]; !m.FixAvailable || strings.Join(m.Fixed, ",") != "1.2.0,1.5.0" {
		t.Errorf("GHSA-1: %+v", m)
	}
	if got["GHSA-2"] != nil {
		t.Error("a withdrawn record matched")
	}
	if st.unevaluable != 1 {
		t.Errorf("unevaluable = %d, want 1", st.unevaluable)
	}
	if got := matchVersion(dottedAdapter{}, g, "1.3.0", &st); got["GHSA-1"] == nil || strings.Join(got["GHSA-1"].Fixed, ",") != "1.5.0" {
		t.Errorf("1.3.0: %v", got)
	}
}

// preparing counts the event versions its adapter normalizes, which happens when an entry is prepared.
type preparing struct {
	dottedAdapter
	normalized *int
}

func (p preparing) AdvisoryVersion(v string) (string, bool) {
	*p.normalized++
	return p.dottedAdapter.AdvisoryVersion(v)
}

// R-VULN-009, R-VULN-011: an entry of a name is prepared once, whatever number of stored versions is evaluated against it.
func TestR_VULN_011_AnEntryIsPreparedOncePerName(t *testing.T) {
	rows := []store.AffectedRow{{Name: "p", RecordID: "GHSA-1", CanonicalID: "GHSA-1", Kind: advisory.KindVulnerability, Entry: advisory.Affected{
		Name: "p", Versions: []string{"3.0.0"},
		Ranges: []advisory.Range{{Type: advisory.RangeEcosystem, Events: []advisory.Event{{Kind: "introduced", Version: "1.0.0"}, {Kind: "fixed", Version: "2.0.0"}}}},
	}}}
	normalized := 0
	a := preparing{normalized: &normalized}
	g := groupAffected(rows)["p"]
	var st stats
	for v, want := range map[string]bool{"1.0.0": true, "1.5.0": true, "2.0.0": false, "3.0.0": true, "03.0.0": true} {
		if got := matchVersion(a, g, v, &st)["GHSA-1"] != nil; got != want {
			t.Errorf("%s affected = %v, want %v", v, got, want)
		}
	}
	if normalized != 2 {
		t.Errorf("the entry's two events were normalized %d times over five versions, want once each", normalized)
	}
}

type fakeClaims map[string][]repository.ClaimMatch

func (f fakeClaims) ClaimsFor(_ context.Context, format, name string) ([]repository.ClaimMatch, error) {
	return f[format+"/"+name], nil
}

// SharesVirtual says that no two repositories share a virtual one; [sharedClaims] has pairs that do.
func (fakeClaims) SharesVirtual(context.Context, string, int64, int64) (bool, error) {
	return false, nil
}

type sharedClaims struct {
	fakeClaims
	pairs map[[2]int64]bool
}

func (s sharedClaims) SharesVirtual(_ context.Context, _ string, repo, other int64) (bool, error) {
	return s.pairs[[2]int64{repo, other}], nil
}

type fakeRepos map[string]repository.Repository

func (f fakeRepos) ByName(_ context.Context, name qname.Repo) (repository.Repository, error) {
	r, ok := f[name.Key]
	if !ok {
		if name.Key == "broken" {
			return repository.Repository{}, errors.New("the snapshot cannot be read")
		}
		return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no such repository")
	}
	return r, nil
}
func (f fakeRepos) List(context.Context) ([]repository.Repository, error) { return nil, nil }

func (f fakeRepos) ListProject(context.Context, string) ([]repository.Repository, error) {
	return nil, nil
}

// R-VULN-010: a name is internal for the versions of a local repository only when a claim in effect there covers it: its own, one of
// a local repository it shares a virtual repository of the format with, or a global one. A claimed-name match asks the installation.
func TestR_VULN_010_ClaimRule(t *testing.T) {
	const (
		own, sibling, stranger, vendored, nuget, remote, missing int64 = 1, 2, 3, 4, 5, 6, 7
	)
	local := func(key, format string) repository.Repository {
		return repository.Repository{Name: qr(key), Class: repository.Local, Format: format}
	}
	cat := catalog.NewRegistry()
	cat.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "npm", Classes: []catalog.Class{catalog.Local}, Layout: "plain", ProtocolBasePath: "/api/npm/{project}/{key}/",
		PatternSubject: catalog.SubjectPath,
	}, Ecosystem: "npm"})
	always, err := repository.Build(vendored, 1, qr("npm-vendored"), repository.Local, "npm", []byte(`{"vulnerabilities":{"matchPublicAdvisories":"always"}}`), cat)
	if err != nil {
		t.Fatal(err)
	}
	repos := fakeRepos{
		"npm-local": local("npm-local", "npm"), "npm-sibling": local("npm-sibling", "npm"), "npm-stranger": local("npm-stranger", "npm"),
		"npm-vendored": always, "npm-nugetish": local("npm-nugetish", "nuget"),
		"npm-remote": {Name: qr("npm-remote"), Class: repository.Remote, Format: "npm"},
	}
	members, global := repository.ScopeMembers, repository.ScopeGlobal
	claim := func(key string, id int64, scope string) repository.ClaimMatch {
		return repository.ClaimMatch{Repository: "it/" + key, RepoID: id, Scope: scope}
	}
	cases := map[string]struct {
		claims   []repository.ClaimMatch
		internal bool   // for a version it/npm-local stores
		by       string // the repository named
		claimant string // the holder of a claimed-name match, "-" for none
	}{
		"no claim":                            {nil, false, "", "-"},
		"its own":                             {[]repository.ClaimMatch{claim("npm-local", own, members)}, true, "it/npm-local", "it/npm-local"},
		"its own, before the snapshot has it": {[]repository.ClaimMatch{{RepoID: own, Scope: members}}, true, "", ""},
		"of a repository it shares a virtual with":  {[]repository.ClaimMatch{claim("npm-sibling", sibling, members)}, true, "it/npm-sibling", "it/npm-sibling"},
		"of one it shares nothing with":             {[]repository.ClaimMatch{claim("npm-stranger", stranger, members)}, false, "", "it/npm-stranger"},
		"global, of one it shares nothing with":     {[]repository.ClaimMatch{claim("npm-stranger", stranger, global)}, true, "it/npm-stranger", "it/npm-stranger"},
		"of one that holds public packages":         {[]repository.ClaimMatch{claim("npm-vendored", vendored, members)}, false, "", "-"},
		"global, of one that holds public packages": {[]repository.ClaimMatch{claim("npm-vendored", vendored, global)}, false, "", "-"},
		"global, of another format":                 {[]repository.ClaimMatch{claim("npm-nugetish", nuget, global)}, false, "", "-"},
		"global, of a remote":                       {[]repository.ClaimMatch{claim("npm-remote", remote, global)}, false, "", "-"},
		"of a holder the snapshot lacks":            {[]repository.ClaimMatch{{RepoID: missing, Scope: members}}, false, "", ""},
		"global, of a holder the snapshot lacks":    {[]repository.ClaimMatch{{RepoID: missing, Scope: global}}, true, "", ""},
		"global, of a holder the reader lacks":      {[]repository.ClaimMatch{claim("missing", missing, global)}, true, "it/missing", "it/missing"},
		"the first in effect, past a stranger's":    {[]repository.ClaimMatch{claim("npm-stranger", stranger, members), claim("npm-sibling", sibling, members)}, true, "it/npm-sibling", "it/npm-stranger"},
	}
	shares := map[[2]int64]bool{{own, sibling}: true, {own, vendored}: true}
	for what, c := range cases {
		rule := ClaimRule{Claims: sharedClaims{fakeClaims{"npm/x": c.claims}, shares}, Repos: repos}
		by, internal, err := rule.Claim(context.Background(), "npm", "x", false, own)
		if err != nil || internal != c.internal || by != c.by {
			t.Errorf("%s: Claim = %q, %v, %v; want %q, %v", what, by, internal, err, c.by, c.internal)
		}
		// A version a copy brought out of a remote is internal under none of them (R-REPO-023).
		if by, internal, err := rule.Claim(context.Background(), "npm", "x", true, own); err != nil || internal || by != "" {
			t.Errorf("%s, an upstream's version: Claim = %q, %v, %v; want none", what, by, internal, err)
		}
		claimant, claimed, err := rule.Claimant(context.Background(), "npm", "x")
		if want := c.claimant != "-"; err != nil || claimed != want || want && claimant != c.claimant {
			t.Errorf("%s: Claimant = %q, %v, %v; want %q", what, claimant, claimed, err, c.claimant)
		}
	}
	// A holder the snapshot cannot read is an error, never an answer: a failing read must not pass for "withheld".
	for what, key := range map[string]string{"unreadable": "it/broken", "malformed": "no-slash"} {
		failing := ClaimRule{Claims: fakeClaims{"npm/x": {{Repository: key, RepoID: missing, Scope: global}}}, Repos: repos}
		if repo, internal, err := failing.Claim(context.Background(), "npm", "x", false, own); err == nil {
			t.Errorf("Claim, %s = %q, %v, nil; want an error", what, repo, internal)
		}
		if repo, claimed, err := failing.Claimant(context.Background(), "npm", "x"); err == nil {
			t.Errorf("Claimant, %s = %q, %v, nil; want an error", what, repo, claimed)
		}
	}
	if got, err := (ClaimRule{}).InternalNames(context.Background(), "npm", qr("npm-local"), []string{"x"}); err != nil || len(got) != 0 {
		t.Errorf("a rule without an index: %v, %v", got, err)
	}
}

// R-VULN-010, Q-VULN-301: a client audit withholds a name only when a claim of a local repository the audited repository
// reaches covers it: the repository itself when local, a local member when virtual. Through a remote, or a virtual repository
// without the claiming member, the public advisories apply; a holder with matchPublicAdvisories always withholds nowhere.
func TestR_VULN_010_AnAuditWithholdsOnlyTheClaimsItReaches(t *testing.T) {
	// A catalog in which npm has the vulnerability adapter, so that the model reads the member vulnerabilities.
	cat := catalog.NewRegistry()
	cat.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "npm", Classes: []catalog.Class{catalog.Local, catalog.Remote, catalog.Virtual}, Layout: "plain", ProtocolBasePath: "/api/npm/{project}/{key}/",
		PatternSubject: catalog.SubjectPath,
	}, Ecosystem: "npm"})
	build := func(id int64, key string, class repository.Class, config string) repository.Repository {
		t.Helper()
		r, err := repository.Build(id, 1, qr(key), class, "npm", []byte(config), cat)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	holder := build(1, "npm-local", repository.Local, `{}`)
	other := build(2, "npm-other", repository.Local, `{}`)
	vendored := build(3, "npm-vendored", repository.Local, `{"vulnerabilities":{"matchPublicAdvisories":"always"}}`)
	remote := build(4, "npm-remote", repository.Remote, `{"remote":{"url":"https://registry.npmjs.org/"}}`)
	virtual := build(5, "npm-all", repository.Virtual, `{}`)
	repos := fakeRepos{
		"npm-local": holder, "npm-other": other, "npm-vendored": vendored, "npm-remote": remote,
		"npm-all":      repository.Assemble(virtual, []repository.Repository{holder, remote}, nil, 60),
		"npm-public":   repository.Assemble(build(6, "npm-public", repository.Virtual, `{}`), []repository.Repository{other, remote}, nil, 60),
		"npm-vendors":  repository.Assemble(build(7, "npm-vendors", repository.Virtual, `{}`), []repository.Repository{vendored, remote}, nil, 60),
		"npm-together": repository.Assemble(build(8, "npm-together", repository.Virtual, `{}`), []repository.Repository{vendored, holder, other}, nil, 60),
	}
	claims := fakeClaims{
		"npm/@acme/ui":       {{Repository: "it/npm-local", Pattern: "@acme/*"}},
		"npm/@vendored/lib":  {{Repository: "it/npm-vendored", Pattern: "@vendored/*"}},
		"npm/both":           {{Repository: "it/npm-vendored", Pattern: "both"}, {Repository: "it/npm-local", Pattern: "b*"}},
		"npm/unknown-holder": {{Repository: ""}},
	}
	rule := ClaimRule{Claims: claims, Repos: repos}
	names := []string{"@acme/ui", "@vendored/lib", "both", "unknown-holder", "free"}
	for _, c := range []struct {
		name    string
		through string
		want    []string
		key     string
	}{
		{"the local holder audited directly", "npm-local", []string{"@acme/ui", "both"}, "1"},
		{"another local repository", "npm-other", nil, "2"},
		{"a remote", "npm-remote", nil, ""},
		{"a virtual repository with the claiming member", "npm-all", []string{"@acme/ui", "both"}, "1"},
		{"a virtual repository without it", "npm-public", nil, "2"},
		{"the holder that sets always, directly", "npm-vendored", nil, ""},
		{"a virtual repository whose only claiming member sets always", "npm-vendors", nil, ""},
		{"a virtual repository with several local members", "npm-together", []string{"@acme/ui", "both"}, "1,2"},
		{"a repository the snapshot does not hold", "gone", nil, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := rule.InternalNames(context.Background(), "npm", qr(c.through), names)
			if err != nil || len(got) != len(c.want) {
				t.Fatalf("InternalNames = %v, %v; want %v", got, err, c.want)
			}
			for _, n := range c.want {
				if !got[n] {
					t.Errorf("%s is not withheld: %v", n, got)
				}
			}
			if key, err := rule.ReachKey(context.Background(), "npm", qr(c.through)); err != nil || key != c.key {
				t.Errorf("ReachKey = %q, %v; want %q", key, err, c.key)
			}
		})
	}
	// A snapshot that cannot be read is an error, never an answer.
	if got, err := rule.InternalNames(context.Background(), "npm", qr("broken"), names); err == nil {
		t.Errorf("an unreadable snapshot: %v, nil", got)
	}
	// The claim of another format's holder is reached by no audit of the format.
	if got, err := rule.InternalNames(context.Background(), "nuget", qr("npm-local"), names); err != nil || len(got) != 0 {
		t.Errorf("another format: %v, %v", got, err)
	}
}

// R-VULN-010: a remote repository is matched when its upstream host is a public upstream of the format or it sets always.
func TestR_VULN_010_ScopeOfARemote(t *testing.T) {
	s := &Service{o: Options{PublicUpstreams: map[string][]string{"npm": {"registry.npmjs.org"}}}}
	v := func(host string, m vuln.MatchPublic) repoView {
		return repoView{Class: repository.Remote, Format: "npm", UpstreamHost: host, Settings: vuln.Settings{Enabled: true, MatchPublicAdvisories: m}}
	}
	cases := []struct {
		name string
		view repoView
		want Scope
	}{
		{"the public registry", v("registry.npmjs.org", vuln.MatchAuto), ScopeMatched},
		{"a mirror", v("npm-mirror.corp.example", vuln.MatchAuto), ScopeNotCovered},
		{"a mirror with always", v("npm-mirror.corp.example", vuln.MatchAlways), ScopeMatched},
		{"the public registry with never", v("registry.npmjs.org", vuln.MatchNever), ScopeNotCovered},
		{"no host", v("", vuln.MatchAuto), ScopeNotCovered},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, _, err := s.scopeOf(context.Background(), c.view, "x", false, ClaimRule{})
			if err != nil || got != c.want {
				t.Errorf("scope = %v, %v; want %v", got, err, c.want)
			}
		})
	}
	if hostOf("https://Registry.NPMJS.org:443/x") != "registry.npmjs.org" || hostOf("%zz") != "" {
		t.Error("hostOf")
	}
}

// recorder is an evaluator that records its calls; silent says that it has nothing to run after a removal.
type recorder struct {
	calls  []string
	silent bool
}

func (r *recorder) OnVersionCommitted(_ context.Context, _ meta.Tx, c vuln.CommittedVersion) error {
	r.calls = append(r.calls, "committed:"+string(c.Trigger)+":"+c.Repo.Key+":"+strconv.FormatInt(c.ItemID, 10))
	return nil
}

func (r *recorder) VersionsRemoving(_ context.Context, _ meta.Tx, ids []int64) (func(context.Context) error, error) {
	s := make([]string, len(ids))
	for i, id := range ids {
		s[i] = strconv.FormatInt(id, 10)
	}
	r.calls = append(r.calls, "removing:"+strings.Join(s, ","))
	if r.silent {
		return nil, nil
	}
	return func(context.Context) error {
		r.calls = append(r.calls, "resolve")
		return nil
	}, nil
}

func (r *recorder) EvaluateMiss(context.Context, vuln.Miss) (vuln.Block, error) {
	return vuln.Block{}, nil
}

type innerHooks struct {
	log *recorder
	err error
}

func (h innerHooks) OnCommit(context.Context, meta.Tx, items.CommitEvent) error {
	h.log.calls = append(h.log.calls, "inner:commit")
	return h.err
}

func (h innerHooks) OnItemsRemoved(context.Context, meta.Tx, items.RemovedEvent) error {
	h.log.calls = append(h.log.calls, "inner:removed")
	return h.err
}

// R-VULN-011: the evaluation of a commit runs after the format's OnCommit and only when it succeeded; a removal reads the findings of its
// versions, each once, before the format's OnItemsRemoved and resolves after it, when it succeeded and a finding was open.
func TestR_VULN_011_HooksOrder(t *testing.T) {
	log := &recorder{}
	h := Hooks(innerHooks{log: log}, log)
	ctx := context.Background()
	repo := items.RepoRef{ID: 7, Name: qr("npm-local"), Format: "npm"}
	if err := h.OnCommit(ctx, nil, items.CommitEvent{Origin: items.OriginUpload, Repo: repo, Item: items.Ref{ID: 3}}); err != nil {
		t.Fatal(err)
	}
	if err := h.OnCommit(ctx, nil, items.CommitEvent{Origin: items.OriginFill, Repo: repo, Item: items.Ref{ID: 4}}); err != nil {
		t.Fatal(err)
	}
	removed := items.RemovedEvent{Repo: repo, Items: []items.Removed{{Version: 5}, {Version: 5}, {Version: 0}, {Version: 6}}}
	if err := h.OnItemsRemoved(ctx, nil, removed); err != nil {
		t.Fatal(err)
	}
	if err := h.OnItemsRemoved(ctx, nil, items.RemovedEvent{Repo: repo, Items: []items.Removed{{Version: 0}}}); err != nil {
		t.Fatal(err)
	}
	want := "inner:commit committed:publish:npm-local:3 inner:commit committed:fill:npm-local:4 removing:5,6 inner:removed resolve inner:removed"
	if got := strings.Join(log.calls, " "); got != want {
		t.Errorf("calls\n got %s\nwant %s", got, want)
	}

	none := &recorder{silent: true}
	if err := Hooks(innerHooks{log: none}, none).OnItemsRemoved(ctx, nil, removed); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(none.calls, " "); got != "removing:5,6 inner:removed" {
		t.Errorf("a removal after which the evaluator runs nothing: %s", got)
	}

	failing := &recorder{}
	h = Hooks(innerHooks{log: failing, err: errors.New("the format refused")}, failing)
	if err := h.OnCommit(ctx, nil, items.CommitEvent{Repo: repo, Item: items.Ref{ID: 3}}); err == nil {
		t.Error("the error of the format's hook was swallowed")
	}
	if got := strings.Join(failing.calls, " "); got != "inner:commit" {
		t.Errorf("a refused commit was evaluated: %s", got)
	}
	if err := h.OnItemsRemoved(ctx, nil, removed); err == nil {
		t.Error("the error of the format's removal hook was swallowed")
	}
	if got := strings.Join(failing.calls, " "); got != "inner:commit removing:5,6 inner:removed" {
		t.Errorf("a refused removal resolved findings: %s", got)
	}
	var inner items.Hooks = items.NoHooks{}
	if got := Hooks(inner, nil); got != inner {
		t.Error("a nil evaluator wrapped the hooks")
	}
}

func (h innerHooks) VersionClosure(context.Context, items.RepoRef, items.CopyVersionKey) ([]items.ClosurePath, bool, error) {
	return nil, false, nil
}

func (h innerHooks) OnItemsCopied(context.Context, meta.Tx, items.CopiedEvent) error {
	h.log.calls = append(h.log.calls, "inner:copied")
	return h.err
}

func (innerHooks) KeptByMove(context.Context, meta.Tx, items.RepoRef, []string) ([]string, error) {
	return nil, nil
}

// R-VULN-011, R-STOR-119: a copy is evaluated in the target, with the target's repository, after the format's OnItemsCopied gave the
// copied items their versions there, once per copied item, as a publish; a copy the format refused is not evaluated.
func TestR_VULN_011_ACopyIsEvaluatedInTheTargetAfterTheFormatsHook(t *testing.T) {
	log := &recorder{}
	h := items.CopyHooksOf(Hooks(innerHooks{log: log}, log))
	ctx := context.Background()
	src := items.RepoRef{ID: 7, Name: qr("npm-local"), Format: "npm"}
	dst := items.RepoRef{ID: 8, Name: qr("npm-release"), Format: "npm"}
	ev := items.CopiedEvent{Source: src, Target: dst, Items: []items.CopiedItem{
		{Source: items.Ref{ID: 3}, Target: items.Ref{ID: 30}},
		{Source: items.Ref{ID: 4}, Target: items.Ref{ID: 31}},
		{Source: items.Ref{ID: 4}, Target: items.Ref{ID: 31}},
	}}
	if err := h.OnItemsCopied(ctx, nil, ev); err != nil {
		t.Fatal(err)
	}
	want := "inner:copied committed:publish:npm-release:30 committed:publish:npm-release:31"
	if got := strings.Join(log.calls, " "); got != want {
		t.Errorf("calls\n got %s\nwant %s", got, want)
	}

	failing := &recorder{}
	h = items.CopyHooksOf(Hooks(innerHooks{log: failing, err: errors.New("the format refused")}, failing))
	if err := h.OnItemsCopied(ctx, nil, ev); err == nil {
		t.Error("the error of the format's hook was swallowed")
	}
	if got := strings.Join(failing.calls, " "); got != "inner:copied" {
		t.Errorf("a refused copy was evaluated: %s", got)
	}
}

type enqueuer struct{ specs []jobs.EnqueueSpec }

func (e *enqueuer) Enqueue(_ context.Context, _ meta.Tx, s jobs.EnqueueSpec) (jobs.Result, error) {
	e.specs = append(e.specs, s)
	return jobs.Result{Created: true}, nil
}

// R-VULN-002: a repository that is not scanned (a virtual one, a format without the adapter) enqueues nothing, and so does a
// change that touches no scanning input.
func TestR_VULN_002_RepositoryHookIgnoresRepositoriesTheScanningDoesNotApplyTo(t *testing.T) {
	q := &enqueuer{}
	h := NewRepositoryHook(q)
	if err := h.OnUpdated(context.Background(), nil, repository.Caller{}, repository.Repository{}, repository.Repository{}); err != nil {
		t.Fatal(err)
	}
	if len(q.specs) != 0 {
		t.Errorf("enqueued %v for a repository without an ecosystem", q.specs)
	}
	if err := h.OnDelete(context.Background(), nil, repository.Caller{}, repository.Repository{}); err != nil {
		t.Fatal(err)
	}
}

func (f fakeRepos) ByID(context.Context, int64) (repository.Repository, error) {
	return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no such repository")
}
