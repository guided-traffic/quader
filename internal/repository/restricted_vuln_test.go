package repository

import (
	"cmp"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/vuln"
)

// TestR_VULN_002_AnOwnerDoesNotWeakenTheScanning: the role Owner alone changes no member that lifts a download
// block (Q-VULN-69); the triage capability, or a holder of repositories:write-config (no delegate), does.
func TestR_VULN_002_AnOwnerDoesNotWeakenTheScanning(t *testing.T) {
	def := vuln.DefaultSettings()
	with := func(f func(*vuln.Settings)) *Document {
		s := def
		f(&s)
		return &Document{Vulnerabilities: &s}
	}
	strict := vuln.DefaultSettings()
	strict.OnMissingData, strict.MatchPublicAdvisories = vuln.MissingBlock, vuln.MatchAlways
	for _, c := range []struct {
		name     string
		cur, nd  *Document
		write    Caller
		wantWeak []string
	}{
		{"scanning off", &Document{}, with(func(s *vuln.Settings) { s.Enabled = false }), Caller{Restricted: true}, []string{"enabled"}},
		{"never matches", &Document{}, with(func(s *vuln.Settings) { s.MatchPublicAdvisories = vuln.MatchNever }), Caller{Restricted: true}, []string{"matchPublicAdvisories"}},
		{"always to auto", &Document{Vulnerabilities: &strict}, with(func(s *vuln.Settings) { s.OnMissingData = vuln.MissingBlock }), Caller{Restricted: true}, []string{"matchPublicAdvisories"}},
		{"malicious block off", &Document{}, with(func(s *vuln.Settings) { s.BlockMalicious = false }), Caller{Restricted: true}, []string{"blockMalicious"}},
		{"missing data block off", &Document{Vulnerabilities: &strict}, with(func(s *vuln.Settings) { s.MatchPublicAdvisories = vuln.MatchAlways }), Caller{Restricted: true}, []string{"onMissingData"}},
		{"a replace that leaves the member out resets always", &Document{Vulnerabilities: &strict}, &Document{}, Caller{Restricted: true}, []string{"matchPublicAdvisories", "onMissingData"}},
		{"strengthening is allowed", &Document{}, with(func(s *vuln.Settings) { s.OnMissingData = vuln.MissingBlock }), Caller{Restricted: true}, nil},
		{"the triage capability may weaken", &Document{}, with(func(s *vuln.Settings) { s.Enabled = false }), Caller{Restricted: true, MayWeakenVulnerabilities: true}, []string{"enabled"}},
		{"a holder of write-config is not restricted", &Document{}, with(func(s *vuln.Settings) { s.Enabled = false }), Caller{}, []string{"enabled"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := weakenedVulnerabilities(c.cur, c.nd); !slices.Equal(got, c.wantWeak) {
				t.Fatalf("weakened = %v, want %v", got, c.wantWeak)
			}
			err := restrictedVulnerabilities(c.write, c.cur, c.nd)
			refused := len(c.wantWeak) > 0 && c.write.Restricted && !c.write.MayWeakenVulnerabilities
			if refused != (err != nil) {
				t.Fatalf("refused = %v, err = %v", refused, err)
			}
			if e, _ := errs.As(err); err != nil && (e == nil || e.Code != errs.CodeVulnerabilityWeakeningRefused) {
				t.Fatalf("code of %v", err)
			}
			if refused != (lackedPermission(err) == permissionWriteConfig) {
				t.Fatalf("the cause of %v names the permission %q", err, lackedPermission(err))
			}
		})
	}
}

// TestR_RPM_027_AnOwnerDoesNotTakeARepositoryOutOfItsDistributionsAdvisories (Q-RPM-85340): a write of rpm.distribution after which the
// repository is matched against other advisories, or against none, lifts blocks as the scanning switched off does: the role Owner alone
// does not make it, the event says block: lifted, and a session is asked for a recent sign-in. Naming a distribution asks nothing.
func TestR_RPM_027_AnOwnerDoesNotTakeARepositoryOutOfItsDistributionsAdvisories(t *testing.T) {
	const rocky, mirror = "https://dl.rockylinux.org/pub/rocky/", "https://mirror.example/rocky/"
	doc := func(class Class, url, distribution string) *Document {
		d := &Document{Class: class, Format: rpmFormat, Settings: Settings{RPM: []byte(`{"distribution":null}`)}}
		if distribution != "" {
			d.RPM = []byte(`{"distribution":"` + distribution + `"}`)
		}
		if url != "" {
			d.Remote = []byte(`{"url":"` + url + `"}`)
		}
		return d
	}
	for _, c := range []struct {
		name     string
		class    Class
		url      string
		cur, nd  string
		moved    string // the address of the new document, "" for the same
		weakened bool
	}{
		{"a local repository names one", Local, "", "", "rocky", "", false},
		{"a local repository names none any more", Local, "", "rocky", "", "", true},
		{"a local repository names another", Local, "", "rocky", "alma", "", true},
		{"a mirror names one", Remote, mirror, "", "rocky", "", false},
		{"a mirror names none any more", Remote, mirror, "rocky", "", "", true},
		{"a remote names its host's", Remote, rocky, "", "rocky", "", false},
		{"a remote names another than its host's", Remote, rocky, "", "alma", "", true},
		{"a remote goes back to its host's", Remote, rocky, "alma", "", "", true},
		{"a remote leaves its host and names another", Remote, rocky, "", "alma", mirror, true},
		{"a remote keeps its setting", Remote, mirror, "rocky", "rocky", "", false},
	} {
		cur, nd := doc(c.class, c.url, c.cur), doc(c.class, cmp.Or(c.moved, c.url), c.nd)
		err := restrictedVulnerabilities(Caller{Restricted: true}, cur, nd)
		if e, _ := errs.As(err); (err != nil) != c.weakened || err != nil && (e == nil || e.Code != errs.CodeVulnerabilityWeakeningRefused) {
			t.Errorf("%s: an owner: %v, want refused %v", c.name, err, c.weakened)
		}
		if c.weakened != (lackedPermission(err) == permissionWriteConfig) {
			t.Errorf("%s: the cause of %v names the permission %q", c.name, err, lackedPermission(err))
		}
		if err := restrictedVulnerabilities(Caller{Restricted: true, MayWeakenVulnerabilities: true}, cur, nd); err != nil {
			t.Errorf("%s: the triage capability: %v", c.name, err)
		}
		d := updateDetails(Repository{Class: c.class, Format: rpmFormat}, nil, cur, nd)
		if slices.Contains(d.Weakened, "rpm.distribution") != c.weakened || (d.Block == "lifted") != c.weakened || widens(cur, nd) != c.weakened {
			t.Errorf("%s: event %+v, widens %v, want weakened %v", c.name, d, widens(cur, nd), c.weakened)
		}
	}
}

// lackedPermission is the permission that the cause of a refusal names, empty for an error without one.
func lackedPermission(err error) string {
	refused, _ := audit.RefusedBy(err)
	return refused.Permission
}
