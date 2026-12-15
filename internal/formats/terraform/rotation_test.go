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

// TestR_TF_021_ARestoredVersionIsSignedWithTheKeysThatSignNow: a provider version in the trash during a rotation keeps only its publish's
// signature. Restored after the promotion, it is signed with the new primary key in the restore's transaction, so its download answer
// names that key at once and its signature verifies under it, with no reindex queued; restored during the overlap, it holds the next
// key's signature at once, so the promotion need not wait for a job. A restored version whose live SHA256SUMS is not what its zips'
// digests render is signed with nothing and queues the reindex, whose run signs it (R-TF-021, Q-TF-59, R-TF-011). A backup's replay, whose
// port holds no key ring and queues no job, brings the version back with the signatures it held and signs and queues nothing
// (Q-TF-111). Milliseconds; the two fixture zips and the two fixture keys.
func TestR_TF_021_ARestoredVersionIsSignedWithTheKeysThatSignNow(t *testing.T) {
	zip := ProviderFilePath(providerPkg, "0.3.0", "terraform-provider-inventory_0.3.0_linux_amd64.zip")
	sums := ProviderFilePath(providerPkg, "0.3.0", "terraform-provider-inventory_0.3.0_SHA256SUMS")
	for _, c := range []struct {
		name string
		// promote promotes the next key before the restore; without, the restore runs during the overlap.
		promote bool
		// damaged hands the restore a SHA256SUMS of other bytes than the zips render.
		damaged bool
		// replay restores through the port of a backup's replay.
		replay bool
	}{
		{name: "after the promotion", promote: true},
		{name: "during the overlap"},
		{name: "a SHA256SUMS that proves nothing", promote: true, damaged: true},
		{name: "a backup's replay", promote: true, replay: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			m := newMem()
			h := formattest.NewHost(Format{}, formattest.HostOptions{Data: m, RepoKey: "tf-local", Resolver: noShadow{}, Grants: grantOf{}})
			m.liveItems = func(prefix string) map[string][32]byte {
				live := h.LiveItems(prefix)
				if d, ok := live[sums]; ok && c.damaged {
					d[0] ^= 0xff
					live[sums] = d
				}
				return live
			}
			served := func() string {
				t.Helper()
				r, err := h.Serve(ctx, http.MethodGet, "v1/providers/acme/inventory/0.3.0/download/linux/amd64", nil, false)
				if err != nil {
					t.Fatal(err)
				}
				var a providerDownloadJSON
				if err := json.Unmarshal(r.Body.Bytes(), &a); err != nil || r.Code != http.StatusOK || len(a.SigningKeys.GPGPublicKeys) != 1 {
					t.Fatalf("download: %d %s", r.Code, r.Body.String())
				}
				id := a.SigningKeys.GPGPublicKeys[0].KeyID
				if !strings.Contains(a.ShasumsSignatureURL, "_SHA256SUMS.sig?") {
					sig, err := h.Serve(ctx, http.MethodGet, relative(t, a.ShasumsSignatureURL), nil, false)
					if err != nil || sig.Code != http.StatusOK {
						t.Fatalf("the stored signature of %s: %v", id, err)
					}
				}
				return id
			}

			if err := publishProvider("0.3.0", false)(h); err != nil {
				t.Fatal(err)
			}
			rq, err := h.NewRequest(ctx, http.MethodGet, "v1/providers/acme/inventory/versions", nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := h.Remove(ctx, rq, "trash", zip); err != nil {
				t.Fatal(err)
			}
			m.addNext()
			if c.promote {
				m.promote()
			}
			m.noRing = c.replay
			if err := h.Restore(ctx, nil, zip); err != nil {
				t.Fatal(err)
			}
			queued := len(m.queued) > 0
			switch {
			case c.replay:
				if id := served(); id != memKeyFingerprint[24:] || queued {
					t.Errorf("after a backup's replay the version is served under %s, reindex queued %v; want its publish's key %s and no reindex",
						id, queued, memKeyFingerprint[24:])
				}
			case !c.promote:
				if !m.signedByNext() || queued {
					t.Errorf("restored during the overlap: the next key's signature %v, reindex queued %v; want the signature and no reindex",
						m.signedByNext(), queued)
				}
			case !c.damaged:
				if id := served(); id != memNextFingerprint[24:] || queued {
					t.Errorf("restored after the promotion the version is served under %s, reindex queued %v; want the primary key %s and no reindex",
						id, queued, memNextFingerprint[24:])
				}
			default:
				if id := served(); id != memKeyFingerprint[24:] || !queued {
					t.Fatalf("an unproven version is served under %s, reindex queued %v; want its publish's key %s and the reindex",
						id, queued, memKeyFingerprint[24:])
				}
				if err := m.reindex(); err != nil {
					t.Fatal(err)
				}
				if id := served(); id != memNextFingerprint[24:] {
					t.Errorf("after the reindex the restored version is served under %s, want the primary key %s", id, memNextFingerprint[24:])
				}
			}
		})
	}
}
