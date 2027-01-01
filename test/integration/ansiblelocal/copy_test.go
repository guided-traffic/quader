//go:build integration

package ansiblelocal

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/ansible/collection/collectiontest"
)

const release = "galaxy-release"

// TestR_ANS_012_ACopiedVersionIsServedByTheTargetWithItsSignatureAndDocumentation: acme.tools 1.0.0 with a posted signature is copied
// through the version route into galaxy-release (R-STOR-119, Q-ANS-157). The target's version document lists the posted signature, the
// target holds the generated documentation without a reindex, and package.published names the source. In process, one replica, one
// archive of a few hundred bytes; about 1 s past the stack.
func TestR_ANS_012_ACopiedVersionIsServedByTheTargetWithItsSignatureAndDocumentation(t *testing.T) {
	e := newEnvOpts(t, envOpts{seed: func(e *env) {
		e.st.Repository(release, "local", "ansible", "{}")
		e.st.Policy("galaxy-release-writers", []string{"read", "deploy", "delete"}, []string{release}, e.alice)
	}})
	e.mustPublish("1.0.0")
	sig, fp := releaseKeySign(t, manifestOf(t, "1.0.0"))
	op := "/api/v1/projects/" + project + "/repositories/" + repo + "/ansible/collections/acme.tools/versions/1.0.0/signatures"
	if a := e.st.Do(e.r, http.MethodPost, op, e.tokB, map[string]string{"signature": sig}); a.Status != http.StatusCreated {
		t.Fatalf("the signature's post: %d %s", a.Status, a.Body)
	}

	route := "/api/v1/projects/" + project + "/repositories/" + repo + "/packages/acme.tools/versions/1.0.0/copy"
	a := e.st.Do(e.r, http.MethodPost, route, e.tokA, map[string]any{"target": project + "/" + release})
	var res struct {
		Files    int
		Messages []struct{ Code, Path string }
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &res) != nil || res.Files != 1 || len(res.Messages) != 0 {
		t.Fatalf("the copy: %d %s", a.Status, a.Body)
	}

	doc := e.st.Do(e.r, http.MethodGet, "/api/ansible/"+project+"/"+release+"/v3/collections/acme/tools/versions/1.0.0/", e.tokA, nil)
	var vd struct {
		DownloadURL string `json:"download_url"`
		Signatures  []struct {
			Signature   string `json:"signature"`
			Fingerprint string `json:"pubkey_fingerprint"`
		} `json:"signatures"`
	}
	if doc.Status != http.StatusOK || json.Unmarshal(doc.Body, &vd) != nil {
		t.Fatalf("the target's version document: %d %s", doc.Status, doc.Body)
	}
	if !strings.Contains(vd.DownloadURL, "/"+release+"/") {
		t.Errorf("the target's download_url %q is not the target's", vd.DownloadURL)
	}
	if len(vd.Signatures) != 1 || vd.Signatures[0].Signature != sig || vd.Signatures[0].Fingerprint != fp {
		t.Errorf("the target's signatures[] = %+v, want the posted signature of %s", vd.Signatures, fp)
	}
	if n := e.st.Number(`SELECT count(*) FROM ansible_version_docs d JOIN repositories r ON r.id = d.repo_id
		WHERE r.key = $1 AND d.name = 'acme.tools' AND d.version = '1.0.0' AND d.source = 'generated'`, release); n != 1 {
		t.Errorf("%d generated documentation rows of the copy in the target, want 1", n)
	}
	if n := e.st.Number(`SELECT count(*) FROM job j JOIN repositories r ON j.dedup_key = 'index:' || r.id WHERE j.kind = 'ansible-reindex' AND r.key = $1`, release); n != 0 {
		t.Errorf("a copy of generated documentation queued %d reindexes of the target", n)
	}
	if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.published' AND details->>'copiedFrom' = $1
		AND details->>'package' = 'acme.tools'`, project+"/"+repo); n != 1 {
		t.Errorf("%d package.published events naming the source, want 1", n)
	}

	// The documentation the copy takes over says as well which role's argument specs could not be read (R-ANS-052).
	e.task(e.tokA, e.publish(e.tokA, collectiontest.Build(contentSpec("1.1.0")), true))
	if a := e.st.Do(e.r, http.MethodPost, strings.Replace(route, "1.0.0", "1.1.0", 1), e.tokA, map[string]any{"target": project + "/" + release}); a.Status != http.StatusOK {
		t.Fatalf("the copy of 1.1.0: %d %s", a.Status, a.Body)
	}
	if n := e.st.Number(`SELECT count(*) FROM ansible_role_specs s JOIN repositories r ON r.id = s.repo_id
		WHERE r.key = $1 AND s.version = '1.1.0' AND s.role = 'broker' AND s.refused = 'docs_yaml_refused'`, release); n != 1 {
		t.Errorf("%d rows of the role in the target, want 1", n)
	}
}
