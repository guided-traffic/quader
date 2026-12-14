//go:build integration

package bastion

import (
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/test/npmstub"
)

// TestR_SIG_033_TheKeysAndAnAttestationAreServedOnceForTwoCallers: npm's keys and a version's attestation document of npm-remote are
// served through the Bastion like any document. Both are Metadata routes the main installation marks shared, so the Bastion forwards
// each once with content for two full readers: the second caller is answered from the first caller's copy, and the upstream is
// asked for each document once. Integration, about 1.1 s, the npm stub, two documents of about 150 bytes.
func TestR_SIG_033_TheKeysAndAnAttestationAreServedOnceForTwoCallers(t *testing.T) {
	w := newWorld(t, worldOptions{})
	w.publishNPM("plain-lib", "1.0.0") // what newReader reads to see its grant
	keys := `{"keys":[{"expires":null,"keyid":"SHA256:stub-key","keytype":"ecdsa-sha2-nistp256","scheme":"ecdsa-sha2-nistp256","key":"MFkw"}]}`
	att := `{"attestations":[{"predicateType":"https://slsa.dev/provenance/v1","bundle":{"mediaType":"application/vnd.dev.sigstore.bundle.v0.3+json"}}]}`
	const spec = "left-pad@1.3.0"
	w.npmStub.SetKeys([]byte(keys))
	w.npmStub.SetAttestations(spec, []byte(att))
	before := w.npmStub.Counts()
	second := w.newReader(npmAll, npmLocal, npmRemote)
	r := w.newBastion(t, bastionOptions{}).wait().reps[0]

	docs := map[string]string{
		"/api/npm/" + npmRemote + "/-/npm/v1/keys":                 keys,
		"/api/npm/" + npmRemote + "/-/npm/v1/attestations/" + spec: att,
	}
	m := w.front.Mark()
	for i, c := range []callOpts{
		{token: w.full.token, addr: "198.51.100.241"},
		{token: second.token, addr: "198.51.100.242"},
	} {
		for path, want := range docs {
			got := r.do(t, "GET", path, c)
			if got.Status != http.StatusOK || string(got.Body) != want {
				t.Fatalf("caller %d, %s: %d %s", i+1, path, got.Status, got.Body)
			}
		}
	}
	for path := range docs {
		full := 0
		for _, rc := range w.front.Forwards(m, path) {
			if rc.Status == http.StatusOK {
				full++
			}
		}
		if full != 1 {
			t.Errorf("%s was forwarded with content %d times for two callers, want once", path, full)
		}
	}
	after := w.npmStub.Counts()
	if n := after.Signatures(npmstub.KindKeys, "") - before.Signatures(npmstub.KindKeys, ""); n != 1 {
		t.Errorf("the upstream's keys were asked %d times, want once", n)
	}
	if n := after.Signatures(npmstub.KindAttestations, spec) - before.Signatures(npmstub.KindAttestations, spec); n != 1 {
		t.Errorf("the upstream's attestations were asked %d times, want once", n)
	}
}
