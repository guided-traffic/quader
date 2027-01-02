//go:build integration

package goremote

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/test/gostub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_GO_012_ADeployByChecksumTakesNoUnverifiedVersion: under checksumPolicy require a deploy by checksum does not take the stored zip of
// a version the checksum database has not verified for its source (Q-GO-10790): it answers as for content nobody holds and stores nothing.
// Once the database verified the version, it takes it.
//
// Integration, in process against the stack; one zip of a few hundred bytes.
func TestR_GO_012_ADeployByChecksumTakesNoUnverifiedVersion(t *testing.T) {
	e := newEnv(t)
	skey, vkey := postQuantumKey(t, gostub.SumHost)
	e.stub.EnableSumDB(skey)
	const repo = "go-roads"
	e.repoWith(repo, func(remote, doc map[string]any) {
		remote["extraHosts"] = []any{map[string]any{"pattern": gostub.SumHost, "sendCredentials": false}}
		doc["go"] = map[string]any{"checksumDatabase": "", "privatePaths": ""}
	})
	e.st.Repository("go-blobs", "local", "generic", "")
	e.start()

	zip, body := gostub.Summed+"/@v/v1.0.0.zip", gostub.Zip(gostub.Summed, "v1.0.0")
	if a := e.get(repo, zip); a.Status != http.StatusOK || !bytes.Equal(a.Body, body) {
		t.Fatalf("the zip without a database: %d %.200q", a.Status, a.Body)
	}
	sum := sha256.Sum256(body)
	deploy := func() testenv.Answer {
		return e.st.Do(e.r, http.MethodPut, "/files/"+project+"/go-blobs/kit.zip", e.admin, []byte{},
			"Quader-Deploy-By-Checksum", "?1", "Repr-Digest", "sha-256=:"+base64.StdEncoding.EncodeToString(sum[:])+":")
	}
	require := func(database string) {
		t.Helper()
		if a := e.st.Do(e.r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/"+repo, e.admin, map[string]any{
			"go":     map[string]any{"checksumDatabase": vkey + " " + database},
			"remote": map[string]any{"integrity": map[string]any{"checksumPolicy": "require"}},
		}, "Content-Type", "application/merge-patch+json", "If-Match", "*"); a.Status != http.StatusOK {
			t.Fatalf("the change of the database and the policy: %d %s", a.Status, a.Body)
		}
	}
	require(e.run.DownSumURL())
	if a := deploy(); a.Status != http.StatusNotFound || !bytes.Contains(a.Body, []byte(`"content_not_found"`)) {
		t.Errorf("the deploy by the checksum of a version nothing verified: %d %s, want 404 content_not_found", a.Status, a.Body)
	}
	if n := e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = 'go-blobs'`); n != 0 {
		t.Errorf("the refused deploy by checksum left %d files", n)
	}

	require(e.run.SumURL())
	if a := e.get(repo, zip); a.Status != http.StatusOK {
		t.Fatalf("the zip once the database can be read: %d %.300s", a.Status, a.Body)
	}
	if a := deploy(); a.Status != http.StatusCreated {
		t.Errorf("the deploy by the checksum of the verified version: %d %s", a.Status, a.Body)
	}
}
