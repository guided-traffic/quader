//go:build integration

package vsxremote

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/test/osvstub"
	"github.com/guided-traffic/quader/test/vsxstub"
)

// TestR_VSX_019_AMaliciousRecordRefusesAVersionBeforeItIsFetched: the two malicious-package records of the scanning's test source
// (test/osvstub), one of the plain ecosystem VSCode in the registry's mixed case for every version, one of VSCode:https://open-vsx.org for
// 1.0.0, seeded into PostgreSQL as the sync stores them, folded, with the ecosystem complete. A remote of the test upstream, which is no
// listed public registry, matches with matchPublicAdvisories always (R-VULN-010). The .vsix of a version either record names is refused
// 403 vulnerability_blocked in Open VSX's shape before the upstream is asked for it, and nothing is stored; the version neither names is
// served (formats/vsx.md R-VSX-019, Q-VSX-65; vulnerability-scanning.md R-VULN-015, R-VULN-016). Three .vsix of a few hundred bytes, two
// rows of each table.
func TestR_VSX_019_AMaliciousRecordRefusesAVersionBeforeItIsFetched(t *testing.T) {
	mal := spec(osvstub.VSXMal, "2.4.0")
	listed, next := spec(osvstub.VSXListed, "1.0.0"), spec(osvstub.VSXListed, "1.0.1")
	e := newEnvWith(t, options{
		replicaEnv: []string{"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=online"},
		seed: func(e *env) {
			for _, s := range []vsxtest.Spec{mal, listed, next} {
				e.stub.Add("hub", vsxstub.Version{Spec: s, Key: &e.key, Published: published})
			}
			e.st.Exec(`UPDATE repositories SET config = jsonb_set(config, '{vulnerabilities}', '{"matchPublicAdvisories":"always"}') WHERE key = $1`, remote)
			for _, r := range []struct {
				id, name, versions string
				every              bool
			}{
				{osvstub.IDVSXMal, strings.ToLower(osvstub.VSXMal), "{}", true},
				{osvstub.IDVSXListed, osvstub.VSXListed, "{1.0.0}", false},
			} {
				e.st.Exec(`INSERT INTO vuln_advisory (ecosystem, id, canonical_id, modified, kind, aliases, summary, severity, severity_source, record_sha256)
					VALUES ('VSCode', $1, $1, now(), 'malicious', '{}', 'Malicious code in ' || $2, 'critical', 'malicious', '\x00')`, r.id, r.name)
				ranges := `[]`
				if r.every {
					ranges = `[{"type":"ECOSYSTEM","events":[{"introduced":"0"}]}]`
				}
				e.st.Exec(`INSERT INTO vuln_affected (ecosystem, advisory_id, ord, name, ranges, versions, every_version)
					VALUES ('VSCode', $1, 0, $2, $3::jsonb, $4::text[], $5)`, r.id, r.name, ranges, r.versions, r.every)
			}
			e.st.Exec(`INSERT INTO vuln_source_state (source, ecosystem, state, data_epoch, synced_at) VALUES ('osv', 'VSCode', 'complete', 1, now())
				ON CONFLICT (source, ecosystem) DO UPDATE SET state = 'complete', data_epoch = 1, synced_at = now()`)
		},
	})

	for _, c := range []struct {
		what   string
		s      vsxtest.Spec
		advice string
	}{
		{"a version of an extension every version of which is malicious, in the registry's case", mal, osvstub.IDVSXMal},
		{"the version Open VSX's record names", listed, osvstub.IDVSXListed},
	} {
		t.Run(c.what, func(t *testing.T) {
			e := e.at(t)
			a := e.get(remote, c.s.VSIXPath(), e.alice)
			e.refused(a, c.s.VSIXPath(), http.StatusForbidden, errs.CodeVulnerabilityBlocked)
			if !strings.Contains(string(a.Body), c.advice) || a.Header.Get("Cache-Control") != "no-store" {
				t.Errorf("the refusal %.400s (Cache-Control %q) does not name %s", a.Body, a.Header.Get("Cache-Control"), c.advice)
			}
			if n := e.asked(c.s.VSIXPath()); n != 0 {
				t.Errorf("the upstream was asked %d times for the refused .vsix", n)
			}
			if n := e.items(remote, c.s.VSIXPath()); n != 0 {
				t.Errorf("the refused .vsix is stored %d times", n)
			}
		})
	}
	// The gallery's asset of the same version is the same download (R-VSX-008).
	asset := "vscode/asset/" + listed.Namespace + "/" + listed.Name + "/" + listed.Version + "/Microsoft.VisualStudio.Services.VSIXPackage"
	e.refused(e.get(remote, asset, e.alice), asset, http.StatusForbidden, errs.CodeVulnerabilityBlocked)
	if a := e.get(remote, next.VSIXPath(), e.alice); a.Status != http.StatusOK {
		t.Errorf("the version no record names: %d %.300s", a.Status, a.Body)
	}
}

// spec is the version of an extension ID as a record writes it.
func spec(id, version string) vsxtest.Spec {
	ns, name, _ := strings.Cut(id, ".")
	return vsxtest.Spec{Namespace: ns, Name: name, Version: version}
}
