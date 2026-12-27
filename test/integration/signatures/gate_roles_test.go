//go:build integration

package signatures

import (
	"encoding/hex"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_SIG_063_TheRoleAPIJudgesWhatWebDoes: the gate of a replica of the role api classifies a file as its format does (Q-SIG-20770). Of
// a gated generic repository with one file and its signature, and of a gated OCI repository with one unsigned image and one SBOM, api
// answers as web does: the preview counts the file, and the image below its digest and its tag, alone; the signature file reads as not
// refused; its content and the SBOM's manifest are downloaded, and the signature is copied. The content and a copy of the file, whose
// signer no anchor knows, and the content of the image are refused on both. One replica each of web, api and worker, files of a few
// bytes, about 1 s past the stack.
func TestR_SIG_063_TheRoleAPIJudgesWhatWebDoes(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "signatures", SignIn: true})
	rita, rex := st.User("rita"), st.User("rex")
	st.Bind("admin", rita)
	st.Repository("web/files-internal", "local", "generic", `{"signatures":{"onlyVerified":true}}`)
	st.Repository("web/files-open", "local", "generic", `{}`)
	st.Repository("web/docker-local", "local", "oci", `{"signatures":{"onlyVerified":true}}`)
	st.Member("web", rex, "reader")
	e := &trustEnv{t: t, st: st, tokRita: st.Token(rita, scope.Scope{Inherit: true, Admin: true})}
	env := []string{"QUADER_API_RATE_LIMITS_ENABLED=false", "QUADER_JOBS_POLL_INTERVAL=200ms", "QUADER_CLUSTER_EPOCH_POLL_INTERVAL=500ms"}
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web1", Env: env})
	api := st.Start(t, testenv.ReplicaOptions{Name: "api1", Role: "api", Env: env})
	st.Start(t, testenv.ReplicaOptions{Name: "worker1", Role: "worker", Env: env})

	file := []byte("a file")
	e.put(e.tokRita, "web/files-internal/tools/a.bin", file)
	e.put(e.tokRita, "web/files-internal/tools/a.bin.asc", newReleaseKey(t).sign(t, file))
	e.waitFor("the check of a.bin's signature", stateOf, "no_key", "files-internal", "tools/a.bin")
	image := pushManifest(e, "1.0", "application/vnd.oci.image.layer.v1.tar", []byte("a layer"))
	sbom := pushManifest(e, "1.0-sbom", "application/spdx+json", []byte(`{"spdxVersion":"SPDX-2.3"}`))

	browser := st.BrowserSession(rex).Headers() // the content route serves a browser's session alone
	for role, r := range map[string]*testenv.Replica{"web": e.r, "api": api} {
		t.Run("R-SIG-063 R-SIG-072 R-SIG-073 "+role, func(t *testing.T) {
			e := e.at(t)
			e.r = r
			const repos = "/api/v1/projects/web/repositories/"
			previewCounts(e, "files-internal", 1, "untrusted")
			previewCounts(e, "docker-local", 2, "missing")
			item := e.call("GET", repos+"files-internal/items?path=tools/a.bin.asc", e.tokRita, nil, http.StatusOK).JSON(t)
			if sig, _ := item["signatures"].(map[string]any); sig["refused"] != false {
				t.Errorf("the signature file's member: %v, want refused false", item["signatures"])
			}
			for path, want := range map[string]int{
				"files-internal/content/tools/a.bin.asc": http.StatusOK, "files-internal/content/tools/a.bin": http.StatusForbidden,
				"docker-local/content/" + sbom: http.StatusOK, "docker-local/content/" + image: http.StatusForbidden,
			} {
				if a := e.st.Do(r, "GET", repos+path, "", nil, browser...); a.Status != want {
					t.Errorf("the content of %s: %d %s, want %d", path, a.Status, a.Body, want)
				}
			}
			var out struct {
				Files    int
				Messages []struct{ Path, Code string }
			}
			a := e.call("POST", "/api/v1/content/copy", e.tokRita, map[string]any{
				"source": map[string]string{"repository": "web/files-internal", "path": "tools"},
				"target": map[string]string{"repository": "web/files-open", "path": role},
			}, http.StatusOK)
			if err := json.Unmarshal(a.Body, &out); err != nil || out.Files != 1 || len(out.Messages) != 1 ||
				out.Messages[0].Path != "tools/a.bin" || out.Messages[0].Code != "signature_not_verified" {
				t.Errorf("the copy of the folder: %s, want the signature taken and a.bin refused", a.Body)
			}
		})
	}
}

// previewCounts requires that the preview of the repository's gate counts so many artifacts, each refused for the reason.
func previewCounts(e *trustEnv, repo string, artifacts int, reason string) {
	e.t.Helper()
	var p struct {
		Artifacts int
		Refused   map[string]int
	}
	a := e.call("GET", "/api/v1/projects/web/repositories/"+repo+"/signatures/preview", e.tokRita, nil, http.StatusOK)
	if err := json.Unmarshal(a.Body, &p); err != nil || p.Artifacts != artifacts || p.Refused[reason] != artifacts {
		e.t.Errorf("the preview of %s: %s, want %d artifacts, each %s", repo, a.Body, artifacts, reason)
	}
}

// pushManifest pushes a manifest of one layer to web/docker-local/app under the tag and answers the path it is stored at.
func pushManifest(e *trustEnv, tag, layerType string, layer []byte) string {
	e.t.Helper()
	const v2, manifestType = "/v2/web/docker-local/app", "application/vnd.oci.image.manifest.v1+json"
	digest := func(b []byte) string { return "sha256:" + hex.EncodeToString(sha256Of(b)) }
	cfg := []byte(`{"architecture":"amd64","os":"linux"}`)
	for _, b := range [][]byte{cfg, layer} {
		if a := e.st.Do(e.r, "POST", v2+"/blobs/uploads/?digest="+digest(b), e.tokRita, b, "Content-Type", "application/octet-stream"); a.Status != http.StatusCreated {
			e.t.Fatalf("blob: %d %s", a.Status, a.Body)
		}
	}
	m, _ := json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": manifestType,
		"config": map[string]any{"mediaType": "application/vnd.oci.image.config.v1+json", "digest": digest(cfg), "size": len(cfg)},
		"layers": []any{map[string]any{"mediaType": layerType, "digest": digest(layer), "size": len(layer)}},
	})
	if a := e.st.Do(e.r, "PUT", v2+"/manifests/"+tag, e.tokRita, m, "Content-Type", manifestType); a.Status != http.StatusCreated {
		e.t.Fatalf("manifest %s: %d %s", tag, a.Status, a.Body)
	}
	return "app/_manifests/" + digest(m)
}
