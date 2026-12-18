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
// version's <EVR> is read from the remote's parsed rows, the epoch included, and a version the rows do not list is matched by nothing; an
// upstream that moves the remote to another host resolves its findings.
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
		Repositories: func(class repository.Class, url string) bool {
			return f.RepositoryEcosystem(class, url) == rpmkey.RockyLinux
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
	if b := miss("1.0-1.el9"); b.Reason != vuln.BlockMalicious || b.AdvisoryID != "MAL-2026-9002" {
		t.Errorf("the miss of a version the rows list with its epoch: %+v", b)
	}
	if b := miss("1.0-3.el9"); b.Active() {
		t.Errorf("the miss of a version the rows do not list: %+v", b)
	}

	// An upstream that moves the remote out of the ecosystem rescans it, and its findings resolve (vulnerability-scanning.md Q-VULN-387).
	e.patchRescanned("rpm-rocky", `{"remote":{"url":"https://rpm-mirror.corp.example/rocky/9/BaseOS/x86_64/os/"}}`)
	if got := e.st.Text(`SELECT f.status || ' ' || COALESCE(f.resolved_reason, '') FROM vuln_finding f JOIN repositories r ON r.id = f.repo_id
		WHERE r.key = 'rpm-rocky' AND f.package_name = 'quader-test-rpm'`); got != "resolved scanning_disabled" {
		t.Errorf("the finding of a remote its upstream moved out of Rocky Linux is %q", got)
	}
}
