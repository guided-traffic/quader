//go:build integration

package pypiremote

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/test/pypistub"
)

// copyYankedRelease: a release the upstream yanked, whose wheel and sdist the remote stored and whose wheel's .metadata no client
// fetched, is copied into a local repository. The target's page lists both files yanked with the upstream's reason and the wheel with
// the digest of its core metadata, which the copy fetched once from the upstream and the target serves (R-PYPI-012, formats/pypi.md
// Q-PYPI-61, Q-PYPI-62). Two files of about 300 bytes and a core metadata of about 200; six requests.
func copyYankedRelease(t *testing.T, e *tenv, whl, tgz pypistub.File) {
	for _, f := range []pypistub.File{whl, tgz} {
		if a := e.get("py-remote", "packages/eight/"+f.Name); a.Status != http.StatusOK {
			t.Fatalf("the fill of %s: %d %.200s", f.Name, a.Status, a.Body)
		}
	}
	if n := e.items("py-remote", "packages/eight/"+whl.Name+".metadata"); n != 0 {
		t.Fatalf("the remote holds the wheel's core metadata before the copy")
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
