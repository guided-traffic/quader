//go:build integration

package vulnapi

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha1" //nolint:gosec // the shasum npm writes beside the integrity
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// publishWithEngines publishes an npm version to npm-eol whose manifest declares engines (nil for none), the way libnpmpublish sends it;
// the tarball holds its package.json alone, a few hundred bytes.
func (e *env) publishWithEngines(t *testing.T, name, version string, engines map[string]string) {
	t.Helper()
	pkg := map[string]any{"name": name, "version": version}
	if engines != nil {
		pkg["engines"] = engines
	}
	pj, _ := json.Marshal(pkg)
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	if err := tw.WriteHeader(&tar.Header{Name: "package/package.json", Mode: 0o644, Size: int64(len(pj)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	_, _ = tw.Write(pj)
	_ = tw.Close()
	_ = zw.Close()
	tgz := buf.Bytes()
	s512, s1 := sha512.Sum512(tgz), sha1.Sum(tgz) //nolint:gosec // see the import
	manifest := map[string]any{
		"name": name, "version": version, "_id": name + "@" + version,
		"dist": map[string]any{
			"integrity": "sha512-" + base64.StdEncoding.EncodeToString(s512[:]), "shasum": hex.EncodeToString(s1[:]),
			"tarball": "http://x/" + name + "/-/" + name + "-" + version + ".tgz",
		},
	}
	if engines != nil {
		manifest["engines"] = engines
	}
	doc := map[string]any{
		"_id": name, "name": name, "dist-tags": map[string]string{"latest": version},
		"versions": map[string]any{version: manifest}, "access": nil,
		"_attachments": map[string]any{name + "-" + version + ".tgz": map[string]any{
			"content_type": "application/octet-stream", "data": base64.StdEncoding.EncodeToString(tgz), "length": len(tgz),
		}},
	}
	body, _ := json.Marshal(doc)
	if a := e.st.Do(e.r, "PUT", "/api/npm/it/npm-eol/"+name, e.tokRita, body, "Content-Type", "application/json"); a.Status != 200 && a.Status != 201 {
		t.Fatalf("publishing %s@%s: %d %s", name, version, a.Status, a.Body)
	}
}

// TestR_VULN_038_ARuntimeAtItsEndOfLifeCapsTheGrade: an npm version whose engines.node only Node.js 14 satisfies grades C with the end of
// life of its runtime, though no finding is open; one whose range a supported line satisfies grades S and names the runtime as supported;
// one without engines names none; the list's sort by grade places the capped package with the C's (Q-VULN-304, Q-UI-373). The release lines
// are written as the source eol stores them (its import is test/integration/vulnsync's). Three publishes of a few hundred bytes, about 2 s.
func TestR_VULN_038_ARuntimeAtItsEndOfLifeCapsTheGrade(t *testing.T) {
	// A local repository whose names are matched against the public advisories (matchPublicAdvisories always), so that a publish's
	// claim leaves them evaluated (R-VULN-010).
	e := newEnvWith(t, func(st *testenv.Stack) {
		st.Repository("npm-eol", "local", "npm", `{"local":{"packageOwnership":"off"},"vulnerabilities":{"matchPublicAdvisories":"always"}}`)
	})
	e.st.Exec(`INSERT INTO vuln_source_state (source, ecosystem, state, synced_at) VALUES ('osv', 'npm', 'complete', now())`)
	e.st.Exec(`INSERT INTO runtime_eol_line (product, line, release_date, eol_from, latest) VALUES
		('nodejs', '26', '2026-05-05', '2029-04-30', '26.14.0'), ('nodejs', '14', '2020-04-21', '2023-04-30', '14.21.3')`)
	e.publishWithEngines(t, "old-node", "1.0.0", map[string]string{"node": "^14"})
	e.publishWithEngines(t, "new-node", "1.0.0", map[string]string{"node": ">=14"})
	e.publishWithEngines(t, "no-engines", "1.0.0", nil)
	e.addFinding(finding{Repo: "npm-eol", Package: "new-node", Severity: "high", Advisory: "GHSA-high-0001"})
	if got := e.st.Number(`SELECT count(*) FROM package_runtimes`); got != 2 {
		t.Fatalf("%d runtimes stored, want the two of old-node and new-node", got)
	}

	versionGrade := func(name string) grade {
		t.Helper()
		a := e.get(e.r, "/api/v1/packages/"+packageID("npm", name)+"/versions/1.0.0/vulnerabilities", e.tokRita)
		var v struct{ Repositories []struct{ Grade grade } }
		if err := json.Unmarshal(a.Body, &v); err != nil || a.Status != 200 || len(v.Repositories) != 1 {
			t.Fatalf("%s: %d %s", name, a.Status, a.Body)
		}
		return v.Repositories[0].Grade
	}
	old := versionGrade("old-node")
	if old.Grade != "C" || old.EndOfLife == nil || old.EndOfLife.Kind != "runtime" || old.EndOfLife.Name != "Node.js" ||
		old.EndOfLife.Since == nil || *old.EndOfLife.Since != "2023-04-30" || len(old.Runtimes) != 1 || old.Runtimes[0].State != "end_of_life" ||
		old.Runtimes[0].Declared != "^14" || old.Runtimes[0].Product != "nodejs" {
		t.Errorf("old-node: %+v", old)
	}
	newer := versionGrade("new-node")
	if newer.Grade != "C" || newer.Open.High != 1 || newer.EndOfLife != nil || len(newer.Runtimes) != 1 || newer.Runtimes[0].State != "supported" {
		t.Errorf("new-node: %+v", newer)
	}
	if none := versionGrade("no-engines"); none.Grade != "S" || none.EndOfLife != nil || none.Runtimes != nil {
		t.Errorf("no-engines: %+v", none)
	}

	// The stored grade orders the list: the capped package stands with the C's, above the S.
	e.st.Start(t, testenv.ReplicaOptions{
		Name: "worker", Role: "worker",
		Env: []string{"QUADER_JOBS_POLL_INTERVAL=200ms", "QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off"},
	})
	// The publishes woke vuln-grade; the finding inserted here appended its package without a wake-up, so a job is queued unless one is.
	e.st.Exec(`INSERT INTO job (id, kind, queue, args, dedup_key, dedup_mode, max_attempts)
		SELECT gen_random_uuid(), 'vuln-grade', 'default', '{}', 'vuln-grade', 'coalesce', 3
		 WHERE NOT EXISTS (SELECT 1 FROM job WHERE kind = 'vuln-grade' AND state IN ('queued', 'running'))`)
	e.waitGraded(t, "the grades of the three packages")
	a := e.get(e.r, "/api/v1/packages?repository=it/npm-eol&format=npm&include=vulnerabilities&sort=-grade", e.tokRita)
	var p gradePage
	if err := json.Unmarshal(a.Body, &p); err != nil || a.Status != 200 {
		t.Fatalf("the list: %d %s", a.Status, a.Body)
	}
	var worst []string
	for _, it := range p.Items {
		worst = append(worst, it.Name)
	}
	if len(worst) != 3 || worst[2] != "no-engines" {
		t.Errorf("-grade: %v; want old-node and new-node before no-engines", worst)
	}
	if got := e.st.Number(`SELECT count(*) FROM packages WHERE name = 'old-node' AND grade_rank = 50000000`); got != 1 {
		t.Errorf("the stored rank of old-node is not that of a C made by an end of life")
	}
}
