//go:build integration

package vulnfindings

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/apk"
	apkkey "github.com/guided-traffic/quader/internal/formats/apk/advisorykey"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/evaluate"
)

// R-VULN-009, R-VULN-015 (formats/alpine.md R-APK-023, Q-APK-65, Q-APK-66): a remote of Alpine's CDN is matched in `Alpine`, a remote of
// OpenWrt in none; before a fetch the branch and the origin of the version a client asks for are read from the upstream index's rows, so a
// subpackage is blocked by an advisory of its origin, and a version the rows list only outside a branch is matched by nothing.
//
// Integration, in process against the stack; rows inserted directly, no package bytes.
func TestR_VULN_015_AnApkRemoteMissIsMatchedByTheOriginAndBranchOfItsIndexRow(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.st.Repository("apk-alpine", "remote", "apk", remoteCfg("https://cdn.alpinelinux.org/", ""))
	e.st.Repository("apk-openwrt", "remote", "apk", remoteCfg("https://downloads.openwrt.org/", ""))
	waitSnapshot(t, e, func() bool {
		a, err := e.rep.App.Repositories().ByName(ctx, qr("apk-alpine"))
		o, oerr := e.rep.App.Repositories().ByName(ctx, qr("apk-openwrt"))
		return err == nil && oerr == nil && a.VulnerabilityEcosystem() == apkkey.Ecosystem && o.VulnerabilityEcosystem() == ""
	})

	e.setComplete(apkkey.Ecosystem, true)
	e.addAdvisory(apkkey.Ecosystem, "MAL-2026-9301", "", "malicious", "critical")
	e.addAffected(apkkey.Ecosystem, "MAL-2026-9301", 0, "v3.25/quader-test-apk-mal", everyVersionRange, nil, true, nil)
	// The upstream's index of v3.25/main/x86_64 lists the subpackage libqtm of the origin; edge's lists a later version of it.
	for _, dir := range []string{"v3.25/main/x86_64", "edge/main/x86_64"} {
		e.st.Exec(`INSERT INTO apk_remote_indexes (repo_id, path, dir, doc_sha256, keys_sha256)
			SELECT id, $1, $2, sha256('\x00'), sha256('\x00') FROM repositories WHERE key = 'apk-alpine'`, dir+"/APKINDEX.tar.gz", dir)
	}
	e.st.Exec(`INSERT INTO apk_remote_entries (repo_id, index_path, dir, name, version, package_arch, identity, size, origin)
		SELECT id, 'v3.25/main/x86_64/APKINDEX.tar.gz', 'v3.25/main/x86_64', 'libqtm', '1.0-r0', 'x86_64', sha256('\x00'), 1,
		       'quader-test-apk-mal' FROM repositories WHERE key = 'apk-alpine'`)
	e.st.Exec(`INSERT INTO apk_remote_entries (repo_id, index_path, dir, name, version, package_arch, identity, size, origin)
		SELECT id, 'edge/main/x86_64/APKINDEX.tar.gz', 'edge/main/x86_64', 'libqtm', '1.0-r5', 'x86_64', sha256('\x00'), 1,
		       'quader-test-apk-mal' FROM repositories WHERE key = 'apk-alpine'`)

	f := apk.New()
	alpine := evaluate.Ecosystem{
		Name: apkkey.Ecosystem, Formats: []string{"apk"}, Adapter: f, Keys: evaluate.AlpineKeys,
		Repositories: func(class repository.Class, url string, document []byte) (matched, named bool) {
			eco, named := f.RepositoryEcosystem(class, url, document)
			return eco == apkkey.Ecosystem, named
		},
	}
	svc := e.service(evaluate.Options{
		States:          fixedStates{apkkey.Ecosystem: {Complete: true}},
		Ecosystems:      []evaluate.Ecosystem{alpine},
		PublicUpstreams: map[string][]string{"apk": {"cdn.alpinelinux.org"}},
	})
	miss := func(repo, version string) vuln.Block {
		t.Helper()
		b, err := svc.EvaluateMiss(ctx, vuln.Miss{Repo: qr(repo), Format: "apk", Name: "libqtm", Version: version})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if b := miss("apk-alpine", "1.0-r0"); b.Reason != vuln.BlockMalicious || b.AdvisoryID != "MAL-2026-9301" {
		t.Errorf("the miss of a subpackage the index of v3.25 lists with its origin: %+v", b)
	}
	if b := miss("apk-alpine", "1.0-r5"); b.Active() {
		t.Errorf("the miss of a version only edge's index lists: %+v", b)
	}
	if b := miss("apk-openwrt", "1.0-r0"); b.Active() {
		t.Errorf("the miss through a remote of OpenWrt: %+v", b)
	}
}
