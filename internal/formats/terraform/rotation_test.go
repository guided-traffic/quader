package terraform

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// TestR_TF_021_TheDocumentsDuringARotation: while a next key exists, signing-key.asc carries both keys and a publish signs with both,
// the download answer still naming the primary key; after the re-signing and the promotion, the answer names the new primary key and
// points at its stored signature, SHA256SUMS.<key ID>.sig, which verifies under the key the answer names over the unchanged
// SHA256SUMS; signing-key.asc carries the new key alone, and a key ID that has signed nothing answers 404 (R-TF-021, Q-TF-55, Q-TF-56).
// Milliseconds; the two fixture zips and the two fixture keys.
func TestR_TF_021_TheDocumentsDuringARotation(t *testing.T) {
	ctx := context.Background()
	m := newMem()
	h := formattest.NewHost(Format{}, formattest.HostOptions{Data: m, RepoKey: "tf-local", Resolver: noShadow{}, Grants: grantOf{}})
	get := func(path string) *formattest.Response {
		t.Helper()
		r, err := h.Serve(ctx, http.MethodGet, path, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	download := func(ver string) providerDownloadJSON {
		t.Helper()
		r := get("v1/providers/acme/inventory/" + ver + "/download/linux/amd64")
		var a providerDownloadJSON
		if err := json.Unmarshal(r.Body.Bytes(), &a); err != nil || r.Code != http.StatusOK {
			t.Fatalf("download %s: %d %s", ver, r.Code, r.Body.String())
		}
		return a
	}
	// verify fetches the answer's SHA256SUMS and signature and checks the signature under the key the answer names.
	verify := func(a providerDownloadJSON) string {
		t.Helper()
		keys := a.SigningKeys.GPGPublicKeys
		if len(keys) != 1 {
			t.Fatalf("the answer names %d keys", len(keys))
		}
		certs, err := openpgp.ParseCertificates([]byte(keys[0].ASCIIArmor), time.Now(), openpgp.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		sums, sig := get(relative(t, a.ShasumsURL)), get(relative(t, a.ShasumsSignatureURL))
		signer, err := openpgp.VerifyDetached(sums.Body.Bytes(), sig.Body.Bytes(), certs, time.Now(), openpgp.Limits{})
		if err != nil || signer[24:] != keys[0].KeyID {
			t.Fatalf("the signature of %s does not verify under the key %s: %q %v", a.ShasumsSignatureURL, keys[0].KeyID, signer, err)
		}
		return keys[0].KeyID
	}
	keysOf := func() int {
		t.Helper()
		certs, err := openpgp.ParseCertificates(get(SigningKeyPath).Body.Bytes(), time.Now(), openpgp.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		return len(certs)
	}

	if err := publishProvider("0.3.0", false)(h); err != nil {
		t.Fatal(err)
	}
	m.addNext()
	if n := keysOf(); n != 2 {
		t.Errorf("signing-key.asc during the rotation holds %d keys, want 2", n)
	}
	if err := publishProvider("0.4.0", false)(h); err != nil {
		t.Fatal(err)
	}
	cosigned := download("0.4.0")
	if id := verify(cosigned); id != memKeyFingerprint[24:] || !strings.Contains(cosigned.ShasumsSignatureURL, "_SHA256SUMS.sig?") {
		t.Errorf("a version published during the rotation is served under %s at %s", id, cosigned.ShasumsSignatureURL)
	}
	nextSig := get("v1/providers/acme/inventory/0.4.0/terraform-provider-inventory_0.4.0_SHA256SUMS." + memNextFingerprint[24:] + ".sig")
	if nextSig.Code != http.StatusOK || nextSig.Header().Get("Content-Type") != mediaSignature {
		t.Errorf("the next key's signature of a publish during the rotation: %d %v", nextSig.Code, nextSig.Header())
	}

	if err := m.resign(); err != nil {
		t.Fatal(err)
	}
	m.promote()
	for _, ver := range []string{"0.3.0", "0.4.0"} {
		a := download(ver)
		if id := verify(a); id != memNextFingerprint[24:] || !strings.Contains(a.ShasumsSignatureURL, "_SHA256SUMS."+memNextFingerprint[24:]+".sig?") {
			t.Errorf("%s after the promotion is served under %s at %s", ver, id, a.ShasumsSignatureURL)
		}
	}
	if n := keysOf(); n != 1 {
		t.Errorf("signing-key.asc after the promotion holds %d keys, want 1", n)
	}
	if r := get("v1/providers/acme/inventory/0.3.0/terraform-provider-inventory_0.3.0_SHA256SUMS." + memKeyFingerprint[24:] + ".sig"); r.Code != http.StatusNotFound {
		t.Errorf("a key ID that has signed nothing stored: %d", r.Code)
	}
}

// relative cuts an absolute URL of the host down to the path the routes match.
func relative(t *testing.T, u string) string {
	t.Helper()
	base := formattest.DefaultBaseURL + "/api/terraform/it/tf-local/"
	path, ok := strings.CutPrefix(u, base)
	if !ok {
		t.Fatalf("%s is not below %s", u, base)
	}
	path, _, _ = strings.Cut(path, "?")
	return path
}
