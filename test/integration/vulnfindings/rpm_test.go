//go:build integration

package vulnfindings

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/rpm"
	rpmkey "github.com/guided-traffic/quader/internal/formats/rpm/advisorykey"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/evaluate"
)

// R-VULN-009 (formats/rpm.md R-RPM-027): a remote of RPM packages declared as dl.rockylinux.org is matched against the advisories of
// `Rocky Linux` under "<major>/<name>" of the release its version names, a remote of another host against none; before a fetch the
// version's <EVR> is read from the remote's parsed row of the path, the epoch included, and a path no row names is matched as the version its
// file name says, which the stored file may replace (Q-RPM-9830); an upstream that moves the remote to another host resolves its findings.
func TestR_VULN_009_AnRPMRemoteOfRockyLinuxIsMatchedAgainstItsMajorRelease(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.st.Repository("rpm-rocky", "remote", "rpm", remoteCfg("https://dl.rockylinux.org/pub/rocky/9/BaseOS/x86_64/os/", ""))
	e.st.Repository("rpm-corp", "remote", "rpm", remoteCfg("https://rpm-mirror.corp.example/rocky/9/BaseOS/x86_64/os/", ""))
	waitSnapshot(t, e, func() bool {
		r, err := e.rep.App.Repositories().ByName(ctx, qr("rpm-rocky"))
		c, cerr := e.rep.App.Repositories().ByName(ctx, qr("rpm-corp"))
		return err == nil && cerr == nil && r.VulnerabilityEcosystem() == rpmkey.RockyLinux && c.VulnerabilityEcosystem() == ""
	})

	e.setComplete(rpmkey.RockyLinux, true)
	e.addAdvisory(rpmkey.RockyLinux, "RLSA-2026:9001", "", "vulnerability", "high")
	e.addAffected(rpmkey.RockyLinux, "RLSA-2026:9001", 0, "9/quader-test-rpm", fixedRange("ECOSYSTEM", "1.0-2.el9"), nil, false, nil)
	e.addAdvisory(rpmkey.RockyLinux, "MAL-2026-9002", "", "malicious", "critical")
	e.addAffected(rpmkey.RockyLinux, "MAL-2026-9002", 0, "9/quader-test-rpm-mal", everyVersionRange, nil, true, nil)
	for _, repo := range []string{"rpm-rocky", "rpm-corp"} {
		e.addVersion(repo, "quader-test-rpm", "1.0-1.el9")
		e.addVersion(repo, "quader-test-rpm", "1.0-2.el9")
		e.addVersion(repo, "quader-test-rpm", "1.0-1.el8")
		e.rescan(repo)
	}
	if got := e.findings("rpm-rocky", "quader-test-rpm", "", ""); got != 1 || e.status("rpm-rocky", "quader-test-rpm", "1.0-1.el9") != "needs_triage" {
		t.Errorf("the Rocky Linux remote has %d findings, want the one of 1.0-1.el9 (status %q)", got, e.status("rpm-rocky", "quader-test-rpm", "1.0-1.el9"))
	}
	if got := e.findings("rpm-corp", "", "", ""); got != 0 {
		t.Errorf("a remote of another host has %d findings", got)
	}

	// The miss: the file name carries no epoch, the parsed row does.
	e.st.Exec(`INSERT INTO rpm_remote_roots (repo_id, root, repomd, repomd_sha256, keys_sha256, fetched_at)
		SELECT id, '', '\x00', sha256('\x00'), sha256('\x00'), now() FROM repositories WHERE key = 'rpm-rocky'`)
	e.st.Exec(`INSERT INTO rpm_remote_packages (repo_id, root, path, name, evr, arch, size, checksum_type, checksum)
		SELECT id, '', 'Packages/q/quader-test-rpm-mal-1.0-1.el9.x86_64.rpm', 'quader-test-rpm-mal', '1:1.0-1.el9', 'x86_64', 1, 'sha256', sha256('\x00')
		FROM repositories WHERE key = 'rpm-rocky'`)
	f := rpm.New()
	rocky := evaluate.Ecosystem{
		Name: rpmkey.RockyLinux, Formats: []string{"rpm"}, Adapter: f, Keys: evaluate.RPMKeys,
		Repositories: func(class repository.Class, url string, document []byte) (matched, named bool) {
			eco, named := f.RepositoryEcosystem(class, url, document)
			return eco == rpmkey.RockyLinux, named
		},
	}
	svc := e.service(evaluate.Options{
		States:          fixedStates{rpmkey.RockyLinux: {Complete: true}},
		Ecosystems:      []evaluate.Ecosystem{rocky},
		PublicUpstreams: map[string][]string{"rpm": {"dl.rockylinux.org"}},
	})
	miss := func(version string) vuln.Block {
		t.Helper()
		b, err := svc.EvaluateMiss(ctx, vuln.Miss{Repo: qr("rpm-rocky"), Format: "rpm", Name: "quader-test-rpm-mal", Version: version})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if b := miss("1.0-1.el9"); b.Reason != vuln.BlockMalicious || b.AdvisoryID != "MAL-2026-9002" || b.Assumed {
		t.Errorf("the miss of a version the rows list with its epoch: %+v", b)
	}
	// A path no row names: the miss is judged as the version the file name says, and a block on it is assumed, as the stored file's header
	// decides; one of a blocked finding whose file the cache no longer holds too. A row of the path takes the place of the name.
	const vulnFile = "Packages/q/quader-test-rpm-1.0-1.el9.x86_64.rpm"
	at := func(name, version, path string) vuln.Block {
		t.Helper()
		b, err := svc.EvaluateMiss(ctx, vuln.Miss{Repo: qr("rpm-rocky"), Format: "rpm", Name: name, Version: version, Path: path})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if b := at("quader-test-rpm-mal", "1.0-3.el9", "Packages/q/quader-test-rpm-mal-1.0-3.el9.x86_64.rpm"); b.Reason != vuln.BlockMalicious || !b.Assumed {
		t.Errorf("the miss of a path no row names, a malicious package: %+v", b)
	}
	if b := at("quader-test-rpm", "1.0-1.el9", vulnFile); b.Active() || b.Assumed {
		t.Errorf("the miss of a path no row names, a finding nobody blocked: %+v", b)
	}
	e.st.Exec(`UPDATE vuln_finding SET status = 'resolved', status_before_resolution = 'blocked', resolved_reason = 'version_removed', resolved_at = now()
		WHERE package_name = 'quader-test-rpm' AND version = '1.0-1.el9'`)
	if b := at("quader-test-rpm", "1.0-1.el9", vulnFile); b.Reason != vuln.BlockTriage || b.AdvisoryID != "RLSA-2026:9001" || !b.Assumed {
		t.Errorf("the miss of a path no row names, a version blocked in triage: %+v", b)
	}
	e.st.Exec(`INSERT INTO rpm_remote_packages (repo_id, root, path, name, evr, arch, size, checksum_type, checksum)
		SELECT id, '', $1, 'quader-test-rpm', '1:1.0-1.el9', 'x86_64', 1, 'sha256', sha256('\x00') FROM repositories WHERE key = 'rpm-rocky'`, vulnFile)
	if b := at("quader-test-rpm", "1.0-1.el9", vulnFile); b.Active() {
		t.Errorf("the miss of a path whose row names a later epoch: %+v", b)
	}
	e.st.Exec(`UPDATE vuln_finding SET status = 'needs_triage', status_before_resolution = NULL, resolved_reason = NULL, resolved_at = NULL
		WHERE package_name = 'quader-test-rpm' AND version = '1.0-1.el9'`)

	// An upstream that moves the remote out of the ecosystem rescans it, and its findings resolve (vulnerability-scanning.md Q-VULN-387).
	e.patchRescanned("rpm-rocky", `{"remote":{"url":"https://rpm-mirror.corp.example/rocky/9/BaseOS/x86_64/os/"}}`)
	if got := e.st.Text(`SELECT f.status || ' ' || COALESCE(f.resolved_reason, '') FROM vuln_finding f JOIN repositories r ON r.id = f.repo_id
		WHERE r.key = 'rpm-rocky' AND f.package_name = 'quader-test-rpm'`); got != "resolved scanning_disabled" {
		t.Errorf("the finding of a remote its upstream moved out of Rocky Linux is %q", got)
	}

	t.Run("R-RPM-027 a local repository and a mirror are matched against the distribution their settings name", func(t *testing.T) {
		e := e.at(t)
		rpmByItsSetting(t, e)
	})
}

// rpmByItsSetting writes rpm.distribution into a local repository and a remote of a mirror that hold the packages of the test above and
// takes it away again: one finding each while the setting names Rocky Linux, none once it does not, and the event of the write that takes
// it away says what it lifted (Q-RPM-85340).
func rpmByItsSetting(t *testing.T, e *env) {
	t.Helper()
	e.st.Repository("rpm-own", "local", "rpm", "{}")
	e.addVersion("rpm-own", "quader-test-rpm", "1.0-1.el9")
	waitSnapshot(t, e, func() bool {
		_, err := e.rep.App.Repositories().ByName(context.Background(), qr("rpm-own"))
		return err == nil
	})
	for _, repo := range []string{"rpm-own", "rpm-corp"} {
		if got := e.findings(repo, "", "", ""); got != 0 {
			t.Errorf("%s has %d findings without the setting", repo, got)
		}
		e.patchRescanned(repo, `{"rpm":{"distribution":"rocky"}}`)
		if got := e.findings(repo, "", "", ""); got != 1 || e.status(repo, "quader-test-rpm", "1.0-1.el9") != "needs_triage" {
			t.Errorf("%s has %d findings with the setting, want the one of 1.0-1.el9 (status %q)", repo, got, e.status(repo, "quader-test-rpm", "1.0-1.el9"))
		}
		e.patchRescanned(repo, `{"rpm":{"distribution":null}}`)
		if got := e.status(repo, "quader-test-rpm", "1.0-1.el9"); got != "resolved" {
			t.Errorf("the finding of %s is %q after the setting was taken away", repo, got)
		}
		if got := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'repository.updated' AND repository = $1
			AND details->>'block' = 'lifted' AND details->'weakened' ? 'rpm.distribution'`, "it/"+repo); got != 1 {
			t.Errorf("%d events name the lifted blocks of %s, want the one write that took the setting away", got, repo)
		}
	}
}
