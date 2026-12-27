//go:build integration

package pypiremote

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/pypistub"
)

// copyYankedRelease: a release the upstream yanked, whose wheel and sdist the remote stored and whose wheel's .metadata no client
// fetched, is copied into a local repository. The target's page lists both files yanked with the upstream's reason and the wheel with
// the digest of its core metadata, which the copy fetched once from the upstream and the target serves (R-PYPI-012, formats/pypi.md
// Q-PYPI-61, Q-PYPI-62); before the copy the remote's version is marked yanked (Q-PYPI-63). Two files of about 300 bytes and a core
// metadata of about 200; seven requests.
func copyYankedRelease(t *testing.T, e *tenv, whl, tgz pypistub.File) {
	for _, f := range []pypistub.File{whl, tgz} {
		if a := e.get("py-remote", "packages/eight/"+f.Name); a.Status != http.StatusOK {
			t.Fatalf("the fill of %s: %d %.200s", f.Name, a.Status, a.Body)
		}
	}
	if n := e.items("py-remote", "packages/eight/"+whl.Name+".metadata"); n != 0 {
		t.Fatalf("the remote holds the wheel's core metadata before the copy")
	}
	// The remote's own version screens mark the upstream's yank (Q-PYPI-63).
	if d := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+view.ID("pypi", "eight")+"/versions/1", e.admin, nil); d.Status != http.StatusOK ||
		!strings.Contains(string(d.Body), `"yanked":{"reason":"broken build"}`) {
		t.Errorf("the remote's version: %d %.300s, want it yanked with the upstream's reason", d.Status, d.Body)
	}
	a := e.st.Do(e.r, http.MethodPost, "/api/v1/content/copy", e.admin, map[string]any{
		"source": map[string]string{"repository": project + "/py-remote", "path": "packages/eight"},
		"target": map[string]string{"repository": project + "/py-promoted", "path": "packages/eight"},
	})
	var out struct {
		Files    int
		Messages []struct{ Level, Path, Code string }
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &out) != nil || out.Files != 3 || len(out.Messages) != 0 {
		t.Fatalf("the copy: %d %s, want the wheel, its core metadata and the sdist", a.Status, a.Body)
	}
	var page struct {
		Files []struct {
			Filename     string            `json:"filename"`
			CoreMetadata map[string]string `json:"core-metadata"`
			Yanked       any               `json:"yanked"`
		} `json:"files"`
	}
	p := e.get("py-promoted", "simple/eight/", "Accept", pypistub.MediaJSON)
	if p.Status != http.StatusOK || json.Unmarshal(p.Body, &page) != nil || len(page.Files) != 2 {
		t.Fatalf("the target's page: %d %s", p.Status, p.Body)
	}
	sum := sha256.Sum256(whl.CoreMetadata)
	for _, f := range page.Files {
		wantMeta := ""
		if f.Filename == whl.Name {
			wantMeta = hex.EncodeToString(sum[:])
		}
		if f.Yanked != "broken build" || f.CoreMetadata["sha256"] != wantMeta {
			t.Errorf("the target lists %s yanked %v with core metadata %v, want the upstream's yank and %q", f.Filename, f.Yanked, f.CoreMetadata, wantMeta)
		}
	}
	if m := e.get("py-promoted", "packages/eight/"+whl.Name+".metadata"); m.Status != http.StatusOK || !bytes.Equal(m.Body, whl.CoreMetadata) {
		t.Errorf("the target's core metadata: %d %q", m.Status, m.Body)
	}
	if n := e.requests(pypistub.KindMetadata, "/"+whl.Name+".metadata"); n != 1 {
		t.Errorf("the stub was asked for the core metadata %d times, want once", n)
	}
}

// upstreamUnyank: once the upstream lifts the yank of a release the remote holds, the next fill of the project's page unyanks the remote's
// version (formats/pypi.md Q-PYPI-63). The page is made stale and read once; one request of a page of two entries.
func upstreamUnyank(t *testing.T, e *tenv, eight []pypistub.File) {
	yanks := func() int64 {
		return e.st.Number(`SELECT count(*) FROM pypi_yanks y JOIN package_versions pv ON pv.id = y.version_id
		                      JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
		                     WHERE r.key = 'py-remote' AND p.name = 'eight'`)
	}
	if n := yanks(); n != 1 {
		t.Fatalf("the remote holds %d yanks of eight, want its one version's", n)
	}
	lifted := append([]pypistub.File(nil), eight...)
	for i := range lifted {
		lifted[i].Yanked, lifted[i].YankReason = false, ""
	}
	e.stub.SetProject("eight", lifted...)
	e.st.Exec(`UPDATE remote_cache_entries c SET expires_at = now() - interval '1 hour', validated_at = now() - interval '2 hours'
	             FROM repositories r WHERE r.id = c.repo_id AND r.key = 'py-remote' AND c.path = 'simple/eight'`)
	if a := e.get("py-remote", "simple/eight/", "Accept", pypistub.MediaJSON); a.Status != http.StatusOK || strings.Contains(string(a.Body), "broken build") {
		t.Fatalf("the renewed page: %d %.300s", a.Status, a.Body)
	}
	if n := yanks(); n != 0 {
		t.Errorf("the remote still holds %d yanks of eight after the upstream lifted it", n)
	}
}

// copyOffline: while the remote is offline, a copy out of it refuses the release whose stored page is past its 600 s with pypi_page_stale,
// copying nothing and saying that the remote is offline, Quader's own doing that no wait changes, and copies one whose page is within them
// (R-PYPI-012, formats/pypi.md Q-PYPI-64, Q-PYPI-7170). The page's period is set in the database; no request reaches the stub; one release
// of two files of about 300 bytes, which the target holds already.
func copyOffline(t *testing.T, e *tenv) {
	availability := func(mode string) {
		a := e.st.Do(e.r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/py-remote", e.admin,
			map[string]any{"remote": map[string]any{"availability": map[string]any{"mode": mode}}}, "Content-Type", "application/merge-patch+json", "If-Match", "*")
		if a.Status != http.StatusOK {
			t.Fatalf("set the remote %s: %d %s", mode, a.Status, a.Body)
		}
	}
	expires := func(at string) {
		e.st.Exec(`UPDATE remote_cache_entries c SET expires_at = now() + interval '` + at + `'
		             FROM repositories r WHERE r.id = c.repo_id AND r.key = 'py-remote' AND c.path = 'simple/eight'`)
	}
	type version struct {
		Outcome, Code, Text string
		Fetch               *struct {
			Side, Code string
			Retry      struct{ Reason string }
		}
	}
	copyEight := func() (v version, files int) {
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/content/copy", e.admin, map[string]any{
			"source": map[string]string{"repository": project + "/py-remote", "path": "packages/eight"},
			"target": map[string]string{"repository": project + "/py-promoted", "path": "packages/eight"},
		})
		var out struct {
			Files    int
			Versions []version
		}
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &out) != nil || len(out.Versions) != 1 {
			t.Fatalf("the copy: %d %s, want one version", a.Status, a.Body)
		}
		return out.Versions[0], out.Files
	}
	availability("offline")
	defer availability("online")
	before := e.stub.Counts().Total()
	expires("-1 second")
	v, files := copyEight()
	if v.Outcome != "refused" || v.Code != "pypi_page_stale" || files != 0 {
		t.Errorf("a stale page offline: %+v, %d files, want refused with pypi_page_stale and none", v, files)
	}
	if f := v.Fetch; f == nil || f.Side != "quader" || f.Code != "not_cached_offline" || f.Retry.Reason != "repeats" ||
		!strings.Contains(v.Text, project+"/py-remote is offline.") || strings.Contains(v.Text, "upstream") {
		t.Errorf("a stale page offline is refused with %q and %+v, want that the remote is offline", v.Text, v.Fetch)
	}
	expires("10 minutes")
	if v, _ := copyEight(); v.Outcome == "refused" {
		t.Errorf("a page within its period offline: refused with %s", v.Code)
	}
	if n := e.stub.Counts().Total() - before; n != 0 {
		t.Errorf("the offline remote asked the stub %d times", n)
	}
}
