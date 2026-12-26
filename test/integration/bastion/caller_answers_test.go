//go:build integration

package bastion

import (
	"encoding/json"
	"net/http"
	"net/url"
	"path/filepath"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
	"github.com/guided-traffic/quader/test/terraformstub"
)

// TestR_BAS_013_AnAnswerThatDependsOnTheCallerIsEachCallersOwn: two tokens that may read the whole repository ask one Bastion the
// same thing in turns, and each gets its own answer: its own name from Hugging Face's whoami-v2, and in the version document of
// Terraform's network mirror download links that carry a grant of its own token. The second round is the one that counts: the Bastion
// then knows both as full readers and serves them a kept document without a request (R-BAS-023). Kit checks 12 and 38 hold every format
// to it. Integration; the stub's version document, no artifact, about a second beside the stack's start.
func TestR_BAS_013_AnAnswerThatDependsOnTheCallerIsEachCallersOwn(t *testing.T) {
	ss, err := stubkit.NewSelfSigned("bastion-terraform", terraformstub.LoopbackHosts...)
	if err != nil {
		t.Fatal(err)
	}
	stub, err := terraformstub.New(terraformstub.Config{})
	if err != nil {
		t.Fatal(err)
	}
	run, err := stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	const tfRemote = testenv.DefaultProject + "/tf-remote"
	w := newWorld(t, worldOptions{
		CAFiles:      []string{filepath.ToSlash(testenv.WriteFile(t, t.TempDir(), "terraform-ca.pem", string(ss.CAPEM)))},
		DialOverride: run.DialOverride(),
		Seed: func(w *world) {
			w.st.Repository(hfLocal, "local", "huggingface", "")
			doc, err := json.Marshal(map[string]any{"remote": map[string]any{
				"url": run.URL + "/", "extraHosts": []any{map[string]any{"pattern": terraformstub.DefaultReleaseHost, "sendCredentials": false}},
				"authMode": "none", "username": "", "password": nil, "clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false,
				"outboundProxy": map[string]any{"mode": "direct"}, "connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil,
				"cacheFillAction": "read", "downloadOnProbe": false,
				"cache": map[string]any{
					"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 300,
					"maxStaleSeconds": 0, "unusedRetentionHours": 0,
				},
				"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
				"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
				"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
			}})
			if err != nil {
				t.Fatal(err)
			}
			w.st.Repository(tfRemote, "remote", "terraform", string(doc))
		},
	})
	w.publishNPM("plain-lib", "1.0.0") // newReader waits for its grant with a read of it
	callers := []who{w.newReader(npmLocal, hfLocal, tfRemote), w.newReader(npmLocal, hfLocal, tfRemote)}
	r := w.newBastion(t, bastionOptions{Configure: relaxed}).wait().reps[0]

	for _, c := range []struct {
		name, path string
		own        func(body []byte) string // what the answer says of its caller
		want       func(who) string
	}{
		{"the name in Hugging Face's whoami-v2", "/api/huggingface/" + hfLocal + "/api/whoami-v2", func(body []byte) string {
			var doc struct{ Name string }
			_ = json.Unmarshal(body, &doc)
			return doc.Name
		}, func(c who) string { return c.name }},
		{"the grant in the version document of Terraform's mirror", "/api/terraform/" + tfRemote + "/mirror/v1/" + run.Host + "/hashicorp/null/3.2.4.json", func(body []byte) string {
			var doc struct {
				Archives map[string]struct{ URL string }
			}
			_ = json.Unmarshal(body, &doc)
			u, err := url.Parse(doc.Archives["linux_amd64"].URL)
			if err != nil {
				return err.Error()
			}
			return u.Query().Get("qdr_tid")
		}, func(c who) string { return c.id }},
	} {
		t.Run(c.name, func(t *testing.T) {
			for round := 1; round <= 2; round++ {
				for i, caller := range callers {
					a := r.get(t, c.path, caller.token)
					if got, want := c.own(a.Body), c.want(caller); a.Status != http.StatusOK || got != want {
						t.Errorf("round %d, caller %d: %d, the answer names %q, want its own %q", round, i+1, a.Status, got, want)
					}
				}
			}
		})
	}
}
