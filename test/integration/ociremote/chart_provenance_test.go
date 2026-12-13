//go:build integration

package ociremote

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/ocistub"
)

// TestR_OCI_060_ARemoteFetchesAChartsProvenanceWithItsSignatures: a signed Helm chart behind the remote's upstream (a chart layer and
// the provenance layer `helm push` writes beside it) is read through the remote as Helm without --verify reads it: the manifest and the
// chart layer, never the provenance layer. The job signature-fetch then fetches the provenance layer once and stores it, so its OpenPGP
// check, against an anchor of the signing key, is valid; with the gate on, the chart pulls. At a remote whose fetch is off the check
// finds no layer and could not run (pending, an attempt spent, never malformed); a client's fetch of the layer makes it due at once and
// valid, long before the back-off of a minute. Integration, about 4 s, the stub of R-OCI-035, two charts of under 1 KiB each.
func TestR_OCI_060_ARemoteFetchesAChartsProvenanceWithItsSignatures(t *testing.T) {
	env := []string{"QUADER_JOBS_POLL_INTERVAL=200ms"}
	e := newEnv(t, options{env: env})
	off := map[string]any{"pattern": ocistub.LoopbackRealmHost, "sendCredentials": false}
	cdn := map[string]any{"pattern": ocistub.LoopbackCDNHost, "sendCredentials": false}
	e.repo("oci-nofetch", e.run.URL, "none", 300, off, cdn)
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(config, '{signatures}', '{"fetch": false}') WHERE key = 'oci-nofetch'`)

	created := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	secret, public, _, err := openpgp.Generate("Chart publisher", created)
	if err != nil {
		t.Fatal(err)
	}
	key, err := openpgp.ParseSecret(secret, nil, time.Now(), openpgp.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	// chart puts name:0.1.0 behind the upstream: its config, a chart layer of a few bytes and its provenance layer.
	chart := func(name string) (manifest, chartLayer, provLayer string) {
		archive := []byte("the chart archive of " + name)
		sum := sha256.Sum256(archive)
		text := "apiVersion: v2\nname: " + name + "\nversion: 0.1.0\n...\nfiles:\n  " + name + "-0.1.0.tgz: sha256:" + hex.EncodeToString(sum[:]) + "\n"
		prov, err := openpgp.ClearSign([]byte(text), []*openpgp.Key{key}, created.Add(time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		cfg := []byte(`{"apiVersion":"v2","name":"` + name + `","version":"0.1.0","type":"application"}`)
		m, layers := e.stub.PutLayers("charts/"+name, "0.1.0", "application/vnd.cncf.helm.config.v1+json", cfg,
			ocistub.Layer{MediaType: "application/vnd.cncf.helm.chart.content.v1.tar+gzip", Data: archive},
			ocistub.Layer{MediaType: "application/vnd.cncf.helm.chart.provenance.v1.prov", Data: prov})
		return m, layers[0], layers[1]
	}
	signed, signedChart, signedProv := chart("signed")
	held, heldChart, heldProv := chart("held")
	web := e.start(1)[0]
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker-1", Role: "worker", DialOverride: e.dial, Env: env})
	anchor, _ := json.Marshal(map[string]any{"key": "chart-publisher", "title": "Chart publisher", "kind": "openpgp", "openpgp": map[string]string{"keys": string(public)}})
	if a := e.st.Do(web, http.MethodPost, "/api/v1/signatures/anchors", e.admin, anchor, "Content-Type", "application/json"); a.Status != http.StatusCreated {
		t.Fatalf("the anchor: %d %s", a.Status, a.Body)
	}

	// state is the provenance signature of a chart's manifest: state, reason and attempts.
	state := func(subject string) string {
		return e.st.Text(`SELECT coalesce(string_agg(s.state || ':' || coalesce(s.reason, '') || ':' || s.attempts, ','), '') FROM signatures s
			JOIN signature_objects o ON o.sha256 = s.object_sha256
			WHERE o.scheme = 'openpgp' AND s.role = 'publisher' AND s.subject_sha256 = decode($1, 'hex')`, strings.TrimPrefix(subject, "sha256:"))
	}
	// read is Helm without --verify: the manifest by its tag, then the chart layer.
	read := func(repo, name, manifest, chartLayer string) {
		t.Helper()
		if a := e.doAs(web, e.admin, "pull", http.MethodGet, repo, "charts/"+name+"/manifests/0.1.0"); a.Status != http.StatusOK ||
			a.Header.Get("Docker-Content-Digest") != manifest {
			t.Fatalf("the manifest of %s through %s: %d %s", name, repo, a.Status, a.Body)
		}
		if a := e.doAs(web, e.admin, "pull", http.MethodGet, repo, "charts/"+name+"/blobs/"+chartLayer); a.Status != http.StatusOK {
			t.Fatalf("the chart layer of %s through %s: %d %s", name, repo, a.Status, a.Body)
		}
	}

	// The fetch stores the provenance layer with one request, and the check reads it.
	e.stub.Reset()
	read(rAnon, "signed", signed, signedChart)
	// What the signatures read when a wait below runs out: the background fetch and the worker's check take seconds on a loaded runner.
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("the provenance signatures: signed %q, held %q", state(signed), state(held))
		}
	})
	eventually(t, 20*time.Second, "the provenance of the chart read through the remote is valid", func() bool { return state(signed) == "valid::0" })
	if n := e.stub.Counts().BlobFetches(signedProv); n != 1 {
		t.Errorf("the provenance layer was fetched %d times, want once", n)
	}
	if n := e.itemCount(rAnon, "charts/signed/_blobs/"+signedProv); n != 1 {
		t.Errorf("%d items of the provenance layer stored, want 1", n)
	}

	// Without the fetch, the check finds no layer and could not run; the layer a client fetches makes it due at once.
	read("oci-nofetch", "held", held, heldChart)
	eventually(t, 15*time.Second, "the check without its layer spends an attempt", func() bool { return state(held) == "pending::1" })
	if a := e.doAs(web, e.admin, "pull", http.MethodGet, "oci-nofetch", "charts/held/blobs/"+heldProv); a.Status != http.StatusOK {
		t.Fatalf("the client's fetch of the provenance layer: %d %s", a.Status, a.Body)
	}
	eventually(t, 20*time.Second, "the stored layer makes the check due and valid", func() bool { return state(held) == "valid::0" })

	// The gate judges the chart's manifest by its provenance: a reader pulls the chart.
	repoPath := "/api/v1/projects/" + testenv.DefaultProject + "/repositories/" + rAnon
	etag := e.st.Do(web, http.MethodGet, repoPath, e.admin, nil).Header.Get("ETag")
	if a := e.st.Do(web, http.MethodPatch, repoPath, e.admin, []byte(`{"signatures":{"onlyVerified":true}}`),
		"Content-Type", "application/merge-patch+json", "If-Match", etag); a.Status != http.StatusOK {
		t.Fatalf("the gate: %d %s", a.Status, a.Body)
	}
	var a testenv.Answer
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if a = e.get(web, rAnon, "charts/signed/manifests/"+signed); a.Status == http.StatusOK {
			return
		}
	}
	t.Fatalf("the gated pull of the chart: %d %s, want 200", a.Status, a.Body)
}
