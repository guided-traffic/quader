package enforce

import (
	"context"
	"errors"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
)

// R-VULN-015, Q-VULN-75: the missing-data rule applies only to a covered policy, whatever the data state; a repository whose
// versions are never in scope (internal, not covered) is never refused for missing data, on a stored item and on a miss.
func TestR_VULN_015_MissingDataAppliesOnlyToACoveredPolicy(t *testing.T) {
	for _, tc := range []struct {
		name      string
		covered   bool
		onMissing vuln.OnMissingData
		complete  bool
		want      bool
	}{
		{"covered block incomplete", true, vuln.MissingBlock, false, true},
		{"covered block complete", true, vuln.MissingBlock, true, false},
		{"covered allow incomplete", true, vuln.MissingAllow, false, false},
		{"covered allow complete", true, vuln.MissingAllow, true, false},
		{"not covered block incomplete", false, vuln.MissingBlock, false, false},
		{"not covered block complete", false, vuln.MissingBlock, true, false},
		{"not covered allow incomplete", false, vuln.MissingAllow, false, false},
		{"not covered allow complete", false, vuln.MissingAllow, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, states{"npm": {Complete: tc.complete}}, vuln.EnforceBlocks)
			p := scanned
			p.Covered, p.OnMissingData = tc.covered, tc.onMissing
			if b := f.e.Decide(context.Background(), p, vuln.BlockRow{}, 7); b.Active() != tc.want {
				t.Errorf("Decide = %+v, want active %v", b, tc.want)
			}
			m := Miss{Repo: repository.Repository{Name: qr("npm-remote"), Format: "npm"}, Package: "p", Version: "1.0.0"}
			if err := f.e.gate(context.Background(), p, m); (err != nil) != tc.want {
				t.Errorf("gate = %v, want refusal %v", err, tc.want)
			}
		})
	}
}

// R-VULN-015: a finding blocks whether or not the policy is covered; only the missing-data rule is scoped.
func TestR_VULN_015_ANotCoveredPolicyStillBlocksOnAFinding(t *testing.T) {
	f := newFixture(t, states{}, vuln.EnforceBlocks)
	p := scanned
	p.Covered, p.OnMissingData = false, vuln.MissingBlock
	if b := f.e.Decide(context.Background(), p, malRow(), 7); !b.Refused() || b.Reason != vuln.BlockMalicious {
		t.Errorf("a malicious finding in a not covered repository: %+v", b)
	}
}

// Q-VULN-75: PolicyOf fills Covered from the option; without the option every repository is covered (fail-closed).
func TestR_VULN_015_PolicyOfFillsCovered(t *testing.T) {
	r := repository.Repository{Name: qr("npm-remote"), Format: "npm"}
	st := states{"npm": {}}
	if p := New(Options{Enabled: true, States: st}).PolicyOf(r); !p.Covered {
		t.Error("an enforcer without the option does not cover")
	}
	e := New(Options{Enabled: true, States: st, Covered: func(repository.Repository) bool { return false }})
	if p := e.PolicyOf(r); p.Covered {
		t.Error("the option's answer is not applied")
	}
}

// R-VULN-015, Q-VULN-344: a repository of an ecosystem the installation does not import (left out of
// vulnerabilities.sources.osv.ecosystems) is not covered: its data never comes, so onMissingData block refuses none of its versions, on
// a stored item and on a miss, while a repository of an imported ecosystem stays refused. A finding still blocks it. Unit, microseconds.
func TestR_VULN_015_AnEcosystemTheInstallationDoesNotImportIsNeverRefusedForMissingData(t *testing.T) {
	cat := catalog.NewRegistry()
	for _, f := range []struct{ id, eco string }{{"npm", "npm"}, {"nuget", "NuGet"}} {
		cat.Register(catalog.Entry{Facts: catalog.Facts{
			ID: catalog.ID(f.id), Classes: []catalog.Class{catalog.Local}, Layout: "plain", ProtocolBasePath: "/api/" + f.id + "/{project}/{key}/",
			PatternSubject: catalog.SubjectPath,
		}, Ecosystem: f.eco})
	}
	strict := []byte(`{"vulnerabilities":{"matchPublicAdvisories":"always","onMissingData":"block"}}`)
	build := func(id int64, key, format string) repository.Repository {
		r, err := repository.Build(id, 1, qr(key), repository.Local, format, strict, cat)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	npm, nuget := build(1, "npm-strict", "npm"), build(2, "nuget-strict", "nuget")
	e := New(Options{Enabled: true, Imports: []string{"npm"}, States: states{"npm": {}, "NuGet": {}}, Evaluator: &evaluator{}})
	ctx := context.Background()
	p := e.PolicyOf(nuget)
	if p.Ecosystem != "NuGet" || !p.Enabled || p.Covered || p.OnMissingData != vuln.MissingBlock {
		t.Fatalf("policy of the ecosystem not imported = %+v, want enabled, blocking missing data, not covered", p)
	}
	if b := e.Decide(ctx, p, vuln.BlockRow{}, 7); b.Active() {
		t.Errorf("a stored version refused for missing data: %+v", b)
	}
	if err := e.gate(ctx, p, Miss{Repo: nuget, Package: "Contoso.Json", Version: "1.0.0"}); err != nil {
		t.Errorf("a miss refused for missing data: %v", err)
	}
	if b := e.Decide(ctx, p, malRow(), 7); !b.Refused() || b.Reason != vuln.BlockMalicious {
		t.Errorf("a malicious finding: %+v, want refused", b)
	}
	if b := e.Decide(ctx, e.PolicyOf(npm), vuln.BlockRow{}, 7); b.Reason != vuln.BlockMissingData || !b.Refused() {
		t.Errorf("the imported ecosystem without its data: %+v, want refused for missing data", b)
	}
	if p := New(Options{Enabled: true, States: states{}}).PolicyOf(nuget); !p.Covered {
		t.Error("an enforcer without an import list does not cover every ecosystem")
	}
}

// R-VULN-015, R-VULN-010: in a local repository with matchPublicAdvisories auto, a version whose name a claim makes internal needs no
// advisory data, so missing data does not refuse it; a public name stays refused, and so does a name whose claims cannot be read. The
// name is read once a minute per version, and only on the path of a missing-data block.
func TestR_VULN_015_AClaimedNameOfALocalRepositoryIsServedWithoutAdvisoryData(t *testing.T) {
	lookups := 0
	internal := func(_ context.Context, format, name string) (bool, error) {
		lookups++
		if format != "npm" {
			t.Errorf("claims asked for the format %q", format)
		}
		switch name {
		case "quader-test-mal":
			return true, nil
		case "unreadable":
			return false, errors.New("the claim index is not loaded")
		}
		return false, nil
	}
	n := &names{}
	local := repository.Repository{Name: qr("npm-local"), Format: "npm", Class: repository.Local}
	e := New(Options{
		Enabled: true, States: states{"npm": {}}, Names: n, Internal: internal,
		NameDecides: func(r repository.Repository) bool { return r.Class == repository.Local },
	})
	p := e.PolicyOf(local)
	p.Enabled, p.OnMissingData = true, vuln.MissingBlock
	if p.ClaimFormat != "npm" {
		t.Fatalf("ClaimFormat = %q, want npm", p.ClaimFormat)
	}
	for range 2 {
		if b := e.Decide(context.Background(), p, vuln.BlockRow{}, 7); b.Active() {
			t.Fatalf("a claimed name refused for missing data: %+v", b)
		}
	}
	if n.calls != 1 || lookups != 2 {
		t.Errorf("names read %d times, claims %d times; want 1 and 2", n.calls, lookups)
	}
	p.BlockMalicious = true
	if b := e.Decide(context.Background(), p, malRow(), 7); !b.Refused() || b.Reason != vuln.BlockMalicious {
		t.Errorf("a finding of a claimed name: %+v", b)
	}
	p.BlockMalicious = false
	for _, name := range []string{"left-pad", "unreadable"} {
		e := New(Options{Enabled: true, States: states{"npm": {}}, Names: namedAs(name), Internal: internal})
		if b := e.Decide(context.Background(), p, vuln.BlockRow{}, 7); b.Reason != vuln.BlockMissingData {
			t.Errorf("%s: %+v, want refused for missing data", name, b)
		}
	}
	p.ClaimFormat = ""
	if b := e.Decide(context.Background(), p, vuln.BlockRow{}, 7); b.Reason != vuln.BlockMissingData {
		t.Errorf("a repository whose claims do not decide: %+v, want refused for missing data", b)
	}
}

type namedAs string

func (n namedAs) VersionNames(context.Context, int64) (string, string, bool, error) {
	return string(n), "1.0.0", true, nil
}
