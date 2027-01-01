//go:build integration

package vulnfindings

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/rpm"
	rpmkey "github.com/guided-traffic/quader/internal/formats/rpm/advisorykey"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/evaluate"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

const opensuseURL = "https://downloadcontentcdn.opensuse.org/"

// addFile inserts a stored version and its one package file at a path: the state a fill leaves, with a blob no object stands behind.
func (e *env) addFile(repo, name, version, path string) {
	e.t.Helper()
	e.addVersion(repo, name, version)
	e.st.Exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size) VALUES (sha256(convert_to($1::text, 'UTF8')), decode(repeat('00', 20), 'hex'),
		decode(repeat('00', 16), 'hex'), decode(repeat('00', 64), 'hex'), 1)`, repo+"/"+path)
	e.st.Exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size, version_id)
		SELECT r.id, $4::text, $5::text, 'file', sha256(convert_to($1::text || '/' || $4::text, 'UTF8')), 1, pv.id
		  FROM repositories r JOIN packages p ON p.repo_id = r.id AND p.name = $2 JOIN package_versions pv ON pv.package_id = p.id AND pv.version = $3
		 WHERE r.key = $1`, repo, name, version, path, path[:strings.LastIndexByte(path, '/')])
}

// checkStates are the states of the check of a repository's versions in the answer of the package list, by package.
func (e *env) checkStates(token, repo string) map[string]string {
	e.t.Helper()
	a := e.st.Do(e.rep, http.MethodGet, "/api/v1/packages?repository=it/"+repo+"&include=vulnerabilities", token, nil)
	var l struct {
		Items []struct {
			Name  string `json:"name"`
			Grade struct {
				State string `json:"state"`
			} `json:"vulnerabilityGrade"`
		} `json:"items"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &l) != nil {
		e.t.Fatalf("the package list of %s: %d %s", repo, a.Status, a.Body)
	}
	out := map[string]string{}
	for _, i := range l.Items {
		out[i.Name] = i.Grade.State
	}
	return out
}

// coverage is the summary's coverage of one repository: "checked", or the reasons it is not covered.
func (e *env) coverage(token, repo string) string {
	e.t.Helper()
	a := e.st.Do(e.rep, http.MethodGet, "/api/v1/vulnerabilities/summary?repository=it/"+repo, token, nil)
	var s struct {
		Coverage struct {
			Evaluated         int `json:"evaluated"`
			NotCoveredReasons []struct {
				State string `json:"state"`
			} `json:"notCoveredReasons"`
		} `json:"coverage"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &s) != nil {
		e.t.Fatalf("the summary of %s: %d %s", repo, a.Status, a.Body)
	}
	if s.Coverage.Evaluated == 1 {
		return "checked"
	}
	return fmt.Sprint(s.Coverage.NotCoveredReasons)
}

// R-VULN-009, R-VULN-021, R-VULN-039 (formats/rpm.md R-RPM-027, Q-RPM-13840 to Q-RPM-13860): a remote of openSUSE's downloads is matched
// against the advisories of `openSUSE` in the release the path of each file names, without the epoch of the stored version; a file fetched
// for the first time is judged by the release of its path. A package below a project's repository, and one of a remote of Rocky Linux whose
// release names no enterprise release, is matched by nothing, and the list and the summary say so; a module build of AlmaLinux names its release.
//
// Integration, in process against the stack; rows inserted directly, no package bytes.
func TestR_VULN_009_AnRPMRemoteOfOpenSUSEIsMatchedInTheReleaseOfItsPaths(t *testing.T) {
	remotes := map[string]string{"rpm-opensuse": opensuseURL, "rpm-projects": opensuseURL, "rpm-rocky": "https://dl.rockylinux.org/pub/rocky/", "rpm-alma": "https://repo.almalinux.org/almalinux/"}
	var reader string
	e := newEnvSeeded(t, func(st *testenv.Stack) {
		for name, url := range remotes {
			st.Repository(name, "remote", "rpm", remoteCfg(url, ""))
		}
		ada := st.User("ada")
		st.Member("it", ada, "reader")
		reader = st.Token(ada, scope.Scope{Inherit: true})
	}, "all")
	ctx := context.Background()

	e.setComplete(rpmkey.OpenSUSE, true)
	e.setComplete(rpmkey.RockyLinux, true)
	e.setComplete(rpmkey.AlmaLinux, true)
	e.addAdvisory(rpmkey.OpenSUSE, "SUSE-SU-2026:9001-1", "", "vulnerability", "unknown")
	e.addAffected(rpmkey.OpenSUSE, "SUSE-SU-2026:9001-1", 0, "Leap 15.6/libquadertest1", fixedRange("ECOSYSTEM", "1.0-150600.2.1"), nil, false, nil)
	e.addAdvisory(rpmkey.OpenSUSE, "MAL-2026-9003", "", "malicious", "critical")
	e.addAffected(rpmkey.OpenSUSE, "MAL-2026-9003", 0, "Tumbleweed/quader-test-mal", everyVersionRange, nil, true, nil)
	e.addAdvisory(rpmkey.RockyLinux, "RLSA-2026:9001", "", "vulnerability", "high")
	e.addAffected(rpmkey.RockyLinux, "RLSA-2026:9001", 0, "9/quader-test-rpm", fixedRange("ECOSYSTEM", "1.0-2.el9"), nil, false, nil)
	e.addAdvisory(rpmkey.AlmaLinux, "ALSA-2026:9001", "", "vulnerability", "unknown")
	e.addAffected(rpmkey.AlmaLinux, "ALSA-2026:9001", 0, "8/quader-test-other", fixedRange("ECOSYSTEM", "1.0-2.el8"), nil, false, nil)

	const leap = "update/leap/15.6/oss/x86_64/"
	e.addFile("rpm-opensuse", "libquadertest1", "1.0-150600.1.1", leap+"libquadertest1-1.0-150600.1.1.x86_64.rpm")
	e.addFile("rpm-opensuse", "libquadertest1", "2:1.0-150600.1.2", leap+"libquadertest1-1.0-150600.1.2.x86_64.rpm")
	e.addFile("rpm-opensuse", "libquadertest1", "1.0-150600.2.1", leap+"libquadertest1-1.0-150600.2.1.x86_64.rpm")
	e.addFile("rpm-opensuse", "libquadertest1", "1.0-1.1", "tumbleweed/repo/oss/x86_64/libquadertest1-1.0-1.1.x86_64.rpm")
	e.addFile("rpm-opensuse", "quader-test-old", "1.0-1.1", "update/leap/42.3/oss/x86_64/quader-test-old-1.0-1.1.x86_64.rpm")
	e.addFile("rpm-projects", "libquadertest1", "1.0-150600.1.1", "repositories/devel/leap/15.6/x86_64/libquadertest1-1.0-150600.1.1.x86_64.rpm")
	e.addFile("rpm-rocky", "quader-test-rpm", "1.0-1", "9/extras/x86_64/os/Packages/q/quader-test-rpm-1.0-1.x86_64.rpm")
	e.addFile("rpm-alma", "quader-test-rpm", "1.0-1.module_el8.10.0+1+a", "8/AppStream/x86_64/os/Packages/quader-test-rpm-1.0-1.module_el8.10.0+1+a.x86_64.rpm")
	for name := range remotes {
		e.rescan(name)
	}

	if got := e.st.Text(`SELECT COALESCE(string_agg(r.key || ' ' || f.package_name || ' ' || f.version || ' ' || f.advisory_id, ',' ORDER BY f.version), '')
		FROM vuln_finding f JOIN repositories r ON r.id = f.repo_id`); got !=
		"rpm-opensuse libquadertest1 1.0-150600.1.1 SUSE-SU-2026:9001-1,rpm-opensuse libquadertest1 2:1.0-150600.1.2 SUSE-SU-2026:9001-1" {
		t.Errorf("the findings are %q, want those of the two versions below the fixed one in Leap 15.6", got)
	}

	none := string(vuln.CheckNoRelease)
	if got := e.checkStates(reader, "rpm-opensuse"); got["libquadertest1"] != string(vuln.CheckChecked) || got["quader-test-old"] != none {
		t.Errorf("the list of the openSUSE remote says %v, want a release without an advisory as %s", got, none)
	}
	for repo, want := range map[string]string{"rpm-opensuse": "checked", "rpm-alma": "checked", "rpm-projects": "[{" + none + "}]", "rpm-rocky": "[{" + none + "}]"} {
		if got := e.coverage(reader, repo); got != want {
			t.Errorf("the summary counts %s as %s, want %s", repo, got, want)
		}
	}
	if got := e.checkStates(reader, "rpm-rocky"); got["quader-test-rpm"] != none {
		t.Errorf("the list of the Rocky Linux remote says %v, want %s", got, none)
	}

	// Before the fetch: no row names the path, its directories name the release.
	f := rpm.New()
	svc := e.service(evaluate.Options{
		States: fixedStates{rpmkey.OpenSUSE: {Complete: true}},
		Ecosystems: []evaluate.Ecosystem{{
			Name: rpmkey.OpenSUSE, Formats: []string{"rpm"}, Adapter: f, Keys: evaluate.OpenSUSEKeys,
			Repositories: func(class repository.Class, url string, document []byte) (matched, named bool) {
				eco, named := f.RepositoryEcosystem(class, url, document)
				return eco == rpmkey.OpenSUSE, named
			},
		}},
		PublicUpstreams: map[string][]string{"rpm": {"downloadcontentcdn.opensuse.org"}},
	})
	for path, want := range map[string]string{
		"tumbleweed/repo/oss/x86_64/quader-test-mal-1.0-1.1.x86_64.rpm":                    "MAL-2026-9003",
		"distribution/leap/15.6/repo/oss/x86_64/quader-test-mal-1.0-1.1.x86_64.rpm":        "",
		"repositories/devel/openSUSE_Tumbleweed/x86_64/quader-test-mal-1.0-1.1.x86_64.rpm": "",
	} {
		b, err := svc.EvaluateMiss(ctx, vuln.Miss{Repo: qr("rpm-opensuse"), Format: "rpm", Name: "quader-test-mal", Version: "1.0-1.1", Path: path})
		if err != nil {
			t.Fatal(err)
		}
		if b.AdvisoryID != want || (want != "") != (b.Reason == vuln.BlockMalicious) {
			t.Errorf("the miss of %s: %+v, want the advisory %q", path, b, want)
		}
	}
}
