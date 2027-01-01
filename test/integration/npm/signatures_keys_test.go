//go:build integration

package npm

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/signatures/shipped"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The real registry key of registry.npmjs.org that signed the recorded documents of the npm stub (left-pad's versions), from the
// release's snapshot of npm's keys.
const leftPadKeyID = "SHA256:jl3bwswu80PjjokCgh0o2w5c2U4LhQAE57gj9cz1kzA"

// TestR_SIG_028_ARemotesRegistrySignatureIsMatchedByTheKeysItsUpstreamAnnounces: the keys document npm-remote stored at -/npm/v1/keys is
// what the job checks a registry signature of the remote with (R-SIG-006). left-pad's recorded registry signatures, made with npm's real
// key, read no_key while the upstream announces another key. Once npm-remote stores a document that names theirs, they are checked again
// and read valid, and untrusted, because no anchor of the installation knows the key (Q-SIG-24); the same document again has nothing
// checked again. The stub announces the key without its expiry, so the receipt of today counts (H-1169). Integration, about 4 s, the npm
// stub, a recorded document.
func TestR_SIG_028_ARemotesRegistrySignatureIsMatchedByTheKeysItsUpstreamAnnounces(t *testing.T) {
	keys, err := shipped.NPMKeys(shipped.Release().NPMKeys)
	if err != nil {
		t.Fatal(err)
	}
	var der []byte
	for _, k := range keys.Keys {
		if k.KeyID == leftPadKeyID {
			b, _ := pem.Decode([]byte(k.PEM))
			if b == nil {
				t.Fatal("the shipped key does not decode")
			}
			der = b.Bytes
		}
	}
	if der == nil {
		t.Fatalf("the release's npm keys hold no %s", leftPadKeyID)
	}
	another, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	anotherDER, err := x509.MarshalPKIXPublicKey(another.Public())
	if err != nil {
		t.Fatal(err)
	}
	announced := func(keyID string, der []byte) []byte {
		doc, _ := json.Marshal(map[string]any{"keys": []map[string]any{{
			"expires": nil, "keyid": keyID, "keytype": "ecdsa-sha2-nistp256",
			"scheme": "ecdsa-sha2-nistp256", "key": base64.StdEncoding.EncodeToString(der),
		}}})
		return doc
	}
	r := newRemoteEnv(t, remoteOptions{MetadataTTL: everyRequest, Env: []string{"QUADER_JOBS_POLL_INTERVAL=200ms"}})
	rep := r.start(1)[0]
	// announce has npm-remote store the upstream's keys document with this key.
	announce := func(keyID string, der []byte) {
		t.Helper()
		r.stub.SetKeys(announced(keyID, der))
		if a := r.get(rep, rRemote, "-/npm/v1/keys", r.tokA); a.Status != 200 {
			t.Fatalf("the keys of npm-remote: %d %s", a.Status, a.Body)
		}
	}
	announce("SHA256:another", anotherDER)
	if a := r.get(rep, rRemote, "left-pad", r.tokA); a.Status != 200 {
		t.Fatalf("left-pad through npm-remote: %d %s", a.Status, a.Body)
	}
	r.st.Start(t, testenv.ReplicaOptions{Name: "worker-sig", Role: "worker", Env: []string{"QUADER_JOBS_POLL_INTERVAL=200ms"}})
	const versions = `s.subject_name IN ('left-pad@1.2.0', 'left-pad@1.3.0')`
	// reads waits until both signatures are checked and read want.
	reads := func(what, want string) {
		t.Helper()
		got := ""
		for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
			if got = r.st.Text(`SELECT COALESCE(string_agg(s.state || ':' || COALESCE(t.state, '-'), ',' ORDER BY s.subject_name), '')
				FROM signatures s LEFT JOIN signature_trust t ON t.signature_id = s.id AND t.project_id IS NULL
				WHERE NOT s.due AND ` + versions); got == want {
				return
			}
		}
		t.Fatalf("%s: left-pad's registry signatures read %q, want %q\n%s", what, got, want, r.st.SignatureDiagnosisOf(versions))
	}
	reads("another key announced", "no_key:untrusted,no_key:untrusted")
	announce(leftPadKeyID, der)
	reads("their key announced", "valid:untrusted,valid:untrusted")

	r.st.Exec(`UPDATE signatures s SET state = 'no_key' WHERE ` + versions)
	announce(leftPadKeyID, der)
	if n := r.st.Number(`SELECT count(*) FROM signatures s WHERE NOT s.due AND s.state = 'no_key' AND ` + versions); n != 2 {
		t.Errorf("the same document again: %d signatures left alone, want 2", n)
	}
}
