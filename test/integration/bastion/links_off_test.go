//go:build integration

package bastion

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_BAS_070_R_HA_026_AMissingObjectIsNoAnswerOfABastionWhileTheLinksAreOff: an installation whose download links are off, as the command
// post-restore leaves one whose store lacks a copy (Q-STOR-9110), hands a Bastion's reads over to the store all the same. An object the
// store does not have is the main installation's 503 to the Bastion's caller, never the store's 404, and no answer the Bastion keeps: each
// request asks the main installation again, and the file is served once its object is back.
//
// Integration, in process against the stack, with the relay in front of its object store; one file of a kilobyte.
func TestR_BAS_070_R_HA_026_AMissingObjectIsNoAnswerOfABastionWhileTheLinksAreOff(t *testing.T) {
	const repo = "generic-linksoff"
	relay := newStoreRelay(t)
	w := newWorld(t, worldOptions{Seed: func(w *world) {
		w.st.Repository(repo, "local", "generic", `{}`)
		w.st.Exec(`UPDATE download_link_settings SET enabled = false, min_size = 0, public_addresses = jsonb_build_object('default', $1::text), version = version + 1`,
			relay.address())
	}})
	data := bytes.Repeat([]byte("linksoff"), 128)
	sum := sha256.Sum256(data)
	path := "/files/" + testenv.DefaultProject + "/" + repo + "/dist/kit.bin"
	w.mustAPI("PUT", path, http.StatusCreated, data, "Content-Type", "application/octet-stream")
	w.st.Exec(`INSERT INTO malware_scan (sha256, state, holder_repo_id, size, due, scanned_at)
		SELECT i.blob_sha256, 'clean', i.repo_id, i.size, false, now() FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.kind = 'file'
		ON CONFLICT (sha256) DO UPDATE SET state = 'clean', due = false, scanned_at = now()`, repo)
	w.mustAPI("PATCH", "/api/v1/bastions/partners", http.StatusOK, map[string]any{"switches": map[string]any{"handover": true}},
		"Content-Type", "application/merge-patch+json", "If-Match", "*")
	var bundle []byte
	for _, f := range []string{w.front.caFile, testenv.CAFile(t)} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		bundle = append(append(bundle, b...), '\n')
	}
	caFile := filepath.Join(w.dir, "bastion-ca-bundle.pem")
	if err := os.WriteFile(caFile, bundle, 0o600); err != nil {
		t.Fatal(err)
	}
	r := w.newBastion(t, bastionOptions{CAFile: caFile}).wait().reps[0]
	testWait(t, "the Bastion told the handover is on", func() bool {
		return metricValue(t, r.metrics(t), "quader_bastion_handover_enabled") == 1
	})
	get := func() reply { return r.do(t, "GET", path, callOpts{token: w.admin, addr: "203.0.113.71"}) }

	object := w.st.TakeObject(t, sum[:])
	for i := range 2 {
		m := w.front.Mark()
		if a := get(); a.Status != http.StatusServiceUnavailable {
			t.Errorf("request %d of a file whose object is missing: %d %.300s, want 503", i+1, a.Status, a.Body)
		}
		if n := len(w.front.Forwards(m, "/files/")); n == 0 {
			t.Errorf("request %d was answered without the main installation", i+1)
		}
	}
	// What the store sent the Bastion is the body of its 404: the read was handed over, with the links off.
	if n := relay.sentFor(hex.EncodeToString(sum[:])); n == 0 {
		t.Error("the Bastion did not ask the store")
	}

	w.st.PutObject(t, sum[:], object)
	// The main installation asks the store again for a copy it found missing once its interval is over (Q-STOR-153).
	w.st.Exec(`UPDATE blobs SET checked_at = now() - interval '1 hour' WHERE sha256 = $1`, sum[:])
	var a reply
	testWait(t, "the file served again", func() bool { a = get(); return a.Status == http.StatusOK })
	if !bytes.Equal(a.Body, data) {
		t.Errorf("the file once its object is back: %d bytes, want %d", len(a.Body), len(data))
	}
}
