//go:build integration

package signatures

import (
	"encoding/hex"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/packages/view"
)

// indexPlatforms: an index of two platforms, neither signed, is pushed to the gated web/docker-local, and an auditor releases the
// manifest of linux/amd64 alone. The version's signatures answer refuses the index (missing) and decides each platform apart: linux/amd64
// passes by the release, linux/arm64 is refused as missing (R-SIG-073, R-SIG-074, H-1238). A reader's pull of the tag is refused, of the
// released platform by its digest served, of the other refused (R-SIG-063): what the screen says of a passing platform holds.
func indexPlatforms(t *testing.T, e *trustEnv, u gateUsers) {
	t.Helper()
	digest := func(b []byte) string { return "sha256:" + hex.EncodeToString(sha256Of(b)) }
	v2 := "/v2/web/docker-local/multi"
	push := func(path, mediaType string, body []byte) {
		t.Helper()
		if a := e.st.Do(e.r, "PUT", v2+"/manifests/"+path, e.tokRita, body, "Content-Type", mediaType); a.Status != http.StatusCreated {
			t.Fatalf("manifest %s: %d %s", path, a.Status, a.Body)
		}
	}
	const imageType, indexType = "application/vnd.oci.image.manifest.v1+json", "application/vnd.oci.image.index.v1+json"
	var children []any
	manifests := map[string]string{}
	for _, arch := range []string{"amd64", "arm64"} {
		cfg, layer := []byte(`{"architecture":"`+arch+`","os":"linux"}`), []byte("a layer of "+arch)
		for _, b := range [][]byte{cfg, layer} {
			if a := e.st.Do(e.r, "POST", v2+"/blobs/uploads/?digest="+digest(b), e.tokRita, b, "Content-Type", "application/octet-stream"); a.Status != http.StatusCreated {
				t.Fatalf("blob: %d %s", a.Status, a.Body)
			}
		}
		m, _ := json.Marshal(map[string]any{
			"schemaVersion": 2, "mediaType": imageType,
			"config": map[string]any{"mediaType": "application/vnd.oci.image.config.v1+json", "digest": digest(cfg), "size": len(cfg)},
			"layers": []any{map[string]any{"mediaType": "application/vnd.oci.image.layer.v1.tar", "digest": digest(layer), "size": len(layer)}},
		})
		push(digest(m), imageType, m)
		manifests["linux/"+arch] = digest(m)
		children = append(children, map[string]any{
			"mediaType": imageType, "digest": digest(m), "size": len(m), "platform": map[string]string{"os": "linux", "architecture": arch},
		})
	}
	index, _ := json.Marshal(map[string]any{"schemaVersion": 2, "mediaType": indexType, "manifests": children})
	push("2.0", indexType, index)
	amd := manifests["linux/amd64"]
	const releases = "/api/v1/projects/web/repositories/docker-local/signatures/releases"
	e.call("POST", releases, u.tokAuditor,
		map[string]string{"sha256": amd[len("sha256:"):], "reason": "the amd64 build was checked by hand"}, http.StatusCreated)

	var rep struct {
		Repositories []struct {
			Gate struct {
				Decision  string `json:"decision"`
				Reason    string `json:"reason"`
				Platforms []struct {
					Platform, Digest, Decision string
					Reason                     *string
					PassedBy                   *struct{ Kind string }
				} `json:"platforms"`
			} `json:"gate"`
		} `json:"repositories"`
	}
	path := "/api/v1/packages/" + view.ID("oci", "multi") + "/versions/2.0/signatures?repository=web/docker-local"
	if err := json.Unmarshal(e.call("GET", path, u.tokRex, nil, http.StatusOK).Body, &rep); err != nil || len(rep.Repositories) != 1 {
		t.Fatalf("the version's signatures: %v %+v", err, rep)
	}
	g := rep.Repositories[0].Gate
	if g.Decision != "refused" || g.Reason != "missing" || len(g.Platforms) != 2 {
		t.Fatalf("the index's gate: %+v", g)
	}
	amdGot, armGot := g.Platforms[0], g.Platforms[1]
	if amdGot.Platform != "linux/amd64" || amdGot.Digest != amd || amdGot.Decision != "pass" || amdGot.PassedBy == nil || amdGot.PassedBy.Kind != "release" {
		t.Errorf("linux/amd64: %+v", amdGot)
	}
	if armGot.Platform != "linux/arm64" || armGot.Decision != "refused" || armGot.Reason == nil || *armGot.Reason != "missing" || armGot.PassedBy != nil {
		t.Errorf("linux/arm64: %+v", armGot)
	}
	for ref, want := range map[string]int{"2.0": http.StatusForbidden, amd: http.StatusOK, manifests["linux/arm64"]: http.StatusForbidden} {
		if a := e.st.Do(e.r, "GET", v2+"/manifests/"+ref, u.tokRex, nil); a.Status != want {
			t.Errorf("the reader's pull of %s: %d, want %d", ref, a.Status, want)
		}
	}
	// The release is withdrawn again: the installation's list of releases of the next case holds the files' alone.
	e.call("DELETE", releases+"/"+amd[len("sha256:"):], u.tokAuditor, nil, http.StatusNoContent)
}
