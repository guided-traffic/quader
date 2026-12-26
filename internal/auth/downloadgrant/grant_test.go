package downloadgrant

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/secrets"
)

const (
	host    = "quader.example.com"
	archive = "/api/terraform/infra/tf-local/v1/modules/acme/network/aws/1.2.0/archive.tar.gz"
	tokenID = "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a20"
)

// secretHash stands in for the SHA-256 of the secret of the token tokenID.
var secretHash = sha256.Sum256([]byte("the token's secret"))

var t0 = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

// keyFile writes a key file <id>.key of 32 bytes filled from fill and returns its path.
func keyFile(t *testing.T, dir, id string, fill byte) string {
	t.Helper()
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = fill + byte(i)
	}
	p := filepath.Join(dir, id+".key")
	if err := os.WriteFile(p, []byte(base64.StdEncoding.EncodeToString(raw)), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// signerAt loads a ring of the key files with the active key and returns its signer with the default lifetime, on a clock the test
// moves.
func signerAt(t *testing.T, now *time.Time, active string, files ...string) *Signer {
	t.Helper()
	ring, err := secrets.Load(config.Secrets{EncryptionKeyFiles: files, ActiveKeyID: active})
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewSigner(ring, 300*time.Second, func() time.Time { return *now })
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestR_EP_021_AGrantVerifiesOnlyForItsHostPathAndToken is the acceptance of R-EP-021 for the form: a grant minted for a token on the
// module archive names the token and binds its hash; on another path, another host, with another qdr_tid, an altered expiry or
// signature, and after qdr_exp it is refused with the reason the metrics name.
func TestR_EP_021_AGrantVerifiesOnlyForItsHostPathAndToken(t *testing.T) {
	now := t0
	dir := t.TempDir()
	s := signerAt(t, &now, "k1", keyFile(t, dir, "k1", 1))
	q := s.Mint(host, archive, tokenID, secretHash, 0, nil)
	if !strings.HasPrefix(q, "qdr_exp=1796904300&qdr_tid="+tokenID+"&qdr_sig=v1.k1.") {
		t.Fatalf("minted %q, want qdr_exp the minting time plus 300 s, the token and the signature of key k1", q)
	}
	if g, err := s.Verify(host, archive, q); err != nil || g.TokenID != tokenID || !g.Binds(secretHash) {
		t.Fatalf("Verify = %q, %v; want the token and its hash bound", g.TokenID, err)
	}
	if g, err := s.Verify("Quader.Example.COM", archive, "a=1&"+q+"&b=2"); err != nil || g.TokenID != tokenID || !g.Binds(secretHash) {
		t.Fatalf("a host name in another case and further parameters: %q, %v", g.TokenID, err)
	}
	for _, c := range []struct {
		name, host, path, query string
		want                    error
	}{
		{"R-EP-021 another path", host, strings.Replace(archive, "1.2.0", "1.2.1", 1), q, ErrSignature},
		{"R-EP-021 another route of the same repository", host, strings.TrimSuffix(archive, "/archive.tar.gz") + "/download", q, ErrSignature},
		{"R-EP-021 the path escaped otherwise", host, strings.Replace(archive, "acme", "%61cme", 1), q, ErrSignature},
		{"R-EP-021 another host", "evil.example.com", archive, q, ErrSignature},
		{"R-EP-021 another token", host, archive, strings.Replace(q, tokenID, "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a21", 1), ErrSignature},
		{"R-EP-021 a later expiry", host, archive, strings.Replace(q, "1796904300", "1796907900", 1), ErrSignature},
		{"R-EP-021 an altered signature", host, archive, flipAt(q, len(q)-base64.RawURLEncoding.EncodedLen(sha256.Size)), ErrSignature},
		{"R-EP-021 an unknown key ID", host, archive, strings.Replace(q, "v1.k1.", "v1.k9.", 1), ErrUnknownKey},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := s.Verify(c.host, c.path, c.query); !errors.Is(err, c.want) {
				t.Fatalf("Verify = %v, want %v", err, c.want)
			}
		})
	}
	now = t0.Add(300 * time.Second)
	if _, err := s.Verify(host, archive, q); !errors.Is(err, ErrExpired) {
		t.Fatalf("at qdr_exp: %v, want ErrExpired", err)
	}
}

// flipAt changes the character of the signature at i, which stays base64url of 32 bytes.
func flipAt(q string, i int) string {
	repl := "A"
	if q[i] == 'A' {
		repl = "B"
	}
	return q[:i] + repl + q[i+1:]
}

// TestR_EP_021_TheKeyRingAloneMintsNoGrantOfAToken: a grant minted with the installation's own keys for a token whose stored hash the
// minter does not know has a form, a path and an expiry that verify and does not bind the token, and neither does a grant whose second
// MAC was altered, one of another token's hash, or the zero [Grant].
func TestR_EP_021_TheKeyRingAloneMintsNoGrantOfAToken(t *testing.T) {
	now := t0
	s := signerAt(t, &now, "k1", keyFile(t, t.TempDir(), "k1", 1))
	good := s.Mint(host, archive, tokenID, secretHash, 0, nil)
	for name, q := range map[string]string{
		"no hash":              s.Mint(host, archive, tokenID, [32]byte{}, 0, nil),
		"another token's hash": s.Mint(host, archive, tokenID, sha256.Sum256([]byte("another secret")), 0, nil),
		"an altered MAC":       flipAt(good, len(good)-2),
	} {
		g, err := s.Verify(host, archive, q)
		if err != nil || g.TokenID != tokenID {
			t.Fatalf("%s: Verify = %q, %v; want the first MAC to hold", name, g.TokenID, err)
		}
		if g.Binds(secretHash) {
			t.Errorf("%s: the grant binds the token", name)
		}
	}
	if (Grant{}).Binds([32]byte{}) {
		t.Error("the zero grant binds a token")
	}
}

// TestR_EP_021_TheExpiryIsTheLifetimeAndNeverAfterTheToken: qdr_exp is the minting time plus server.download_grant_ttl, and the token's
// own expiry when that comes first, so a grant never outlives its token.
func TestR_EP_021_TheExpiryIsTheLifetimeAndNeverAfterTheToken(t *testing.T) {
	now := t0
	s := signerAt(t, &now, "k1", keyFile(t, t.TempDir(), "k1", 1))
	soon := t0.Add(90*time.Second + 500*time.Millisecond)
	q := s.Mint(host, archive, tokenID, secretHash, 0, &soon)
	if !strings.HasPrefix(q, "qdr_exp=1796904090&") {
		t.Fatalf("minted %q, want the token's expiry in whole seconds", q)
	}
	later := t0.Add(24 * time.Hour)
	if q := s.Mint(host, archive, tokenID, secretHash, 0, &later); !strings.HasPrefix(q, "qdr_exp=1796904300&") {
		t.Fatalf("minted %q, want the lifetime", q)
	}
	now = soon
	if _, err := s.Verify(host, archive, q); !errors.Is(err, ErrExpired) {
		t.Fatalf("after the token's expiry: %v, want ErrExpired", err)
	}
}

// TestR_EP_021_AKeyRotationKeepsOutstandingGrants: a grant signed with the old active key verifies while its key stays in the ring, and
// a ring without it refuses the grant as one of an unknown key (R-ARCH-021).
func TestR_EP_021_AKeyRotationKeepsOutstandingGrants(t *testing.T) {
	now := t0
	dir := t.TempDir()
	k1, k2 := keyFile(t, dir, "k1", 1), keyFile(t, dir, "k2.2026-12", 2)
	q := signerAt(t, &now, "k1", k1, k2).Mint(host, archive, tokenID, secretHash, 0, nil)
	rotated := signerAt(t, &now, "k2.2026-12", k1, k2)
	if _, err := rotated.Verify(host, archive, q); err != nil {
		t.Fatalf("a grant of the old active key after the rotation: %v", err)
	}
	q2 := rotated.Mint(host, archive, tokenID, secretHash, 0, nil)
	if !strings.Contains(q2, "qdr_sig=v1.k2.2026-12.") {
		t.Fatalf("minted %q, want the new active key, whose ID holds dots", q2)
	}
	if _, err := rotated.Verify(host, archive, q2); err != nil {
		t.Fatalf("a key ID with dots: %v", err)
	}
	if _, err := signerAt(t, &now, "k2.2026-12", k2).Verify(host, archive, q); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("the old key removed from the ring: %v, want ErrUnknownKey", err)
	}
}

// TestR_EP_021_AMalformedGrantIsRefused: a query that is not the minted form is malformed, never read in part.
func TestR_EP_021_AMalformedGrantIsRefused(t *testing.T) {
	now := t0
	s := signerAt(t, &now, "k1", keyFile(t, t.TempDir(), "k1", 1))
	q := s.Mint(host, archive, tokenID, secretHash, 0, nil)
	exp, _, _ := strings.Cut(q, "&")
	for name, query := range map[string]string{
		"R-EP-021 no signature":           exp + "&qdr_tid=" + tokenID,
		"R-EP-021 no expiry":              strings.TrimPrefix(q, exp+"&"),
		"R-EP-021 no token":               strings.Replace(q, "qdr_tid="+tokenID+"&", "", 1),
		"R-EP-021 a parameter twice":      q + "&" + exp,
		"R-EP-021 an expiry with a sign":  strings.Replace(q, "qdr_exp=", "qdr_exp=+", 1),
		"R-EP-021 an expiry too long":     strings.Replace(q, "qdr_exp=", "qdr_exp=9999999999", 1),
		"R-EP-021 a token ID with a dot":  strings.Replace(q, tokenID, "a.b", 1),
		"R-EP-021 another version":        strings.Replace(q, "qdr_sig=v1.", "qdr_sig=v2.", 1),
		"R-EP-021 a signature without ID": strings.Replace(q, "v1.k1.", "v1.", 1),
		"R-EP-021 a short MAC":            q[:len(q)-4],
		"R-EP-021 an escaped value":       strings.Replace(q, "v1.k1.", "v1%2Ek1.", 1),
		"R-EP-021 an empty query":         "",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := s.Verify(host, archive, query); err == nil || errors.Is(err, ErrExpired) {
				t.Fatalf("Verify(%q) = %v, want a refusal of the form", query, err)
			}
		})
	}
}

// TestR_EP_021_PresentReadsTheNamesAsSent: a parameter of a grant makes the query one that carries a grant; an escaped name, a name
// that merely starts alike and a value that holds one do not.
func TestR_EP_021_PresentReadsTheNamesAsSent(t *testing.T) {
	for query, want := range map[string]bool{
		"qdr_sig=x":               true,
		"a=1&qdr_exp=1":           true,
		"qdr_tid":                 true,
		"":                        false,
		"page=2":                  false,
		"qdr%5Fsig=x":             false,
		"qdr_sigx=1":              false,
		"q=qdr_sig%3Dx&x=qdr_tid": false,
	} {
		if got := Present(query); got != want {
			t.Errorf("Present(%q) = %v, want %v", query, got, want)
		}
	}
}

// TestR_EP_021_TheLifetimeIsBounded: server.download_grant_ttl lies between 1 s and an hour.
func TestR_EP_021_TheLifetimeIsBounded(t *testing.T) {
	ring, err := secrets.Load(config.Secrets{EncryptionKeyFiles: []string{keyFile(t, t.TempDir(), "k1", 1)}, ActiveKeyID: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, ttl := range []time.Duration{0, time.Hour + time.Second} {
		if _, err := NewSigner(ring, ttl, nil); err == nil {
			t.Errorf("NewSigner(%s) accepted the lifetime", ttl)
		}
	}
	if _, err := NewSigner(ring, time.Hour, nil); err != nil {
		t.Errorf("NewSigner(1h): %v", err)
	}
}

// TestR_HF_028_AnUploadGrantIsBoundToItsPartAndItsOwnKeys: an upload grant (ADR-486) minted for part 1 of an LFS object verifies there
// and is refused on part 2, on the object's completion and on another object, after its expiry, and by the download grant's signer over
// the same ring, which refuses no download grant of its own; the upload signer refuses a download grant. Its life lies between 1 s and
// 24 hours. Unit tier, microseconds, no data.
func TestR_HF_028_AnUploadGrantIsBoundToItsPartAndItsOwnKeys(t *testing.T) {
	now := t0
	ring, err := secrets.Load(config.Secrets{EncryptionKeyFiles: []string{keyFile(t, t.TempDir(), "k1", 1)}, ActiveKeyID: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	clock := func() time.Time { return now }
	up, err := NewUploadSigner(ring, MaxUploadTTL, clock)
	if err != nil {
		t.Fatal(err)
	}
	down, err := NewSigner(ring, 300*time.Second, clock)
	if err != nil {
		t.Fatal(err)
	}
	const object = "/api/huggingface/ml/hf-local/acme/tiny.git/info/lfs/objects/4c2b0f0b5bd2b9c0bdbe5d7b9d1e3f4a5b6c7d8e9f00112233445566778899aa/10485760"
	part1 := object + "/1"
	q := up.Mint(host, part1, tokenID, secretHash, 0, nil)
	if g, err := up.Verify(host, part1, q); err != nil || g.TokenID != tokenID || !g.Binds(secretHash) {
		t.Fatalf("Verify on its part = %q, %v", g.TokenID, err)
	}
	for name, path := range map[string]string{
		"part 2": object + "/2", "the completion": object, "another object": strings.Replace(part1, "4c2b", "5c2b", 1),
	} {
		if _, err := up.Verify(host, path, q); !errors.Is(err, ErrSignature) {
			t.Errorf("%s: %v, want ErrSignature", name, err)
		}
	}
	if _, err := down.Verify(host, part1, q); !errors.Is(err, ErrSignature) {
		t.Errorf("the download signer took an upload grant: %v", err)
	}
	if _, err := up.Verify(host, part1, down.Mint(host, part1, tokenID, secretHash, 0, nil)); !errors.Is(err, ErrSignature) {
		t.Errorf("the upload signer took a download grant: %v", err)
	}
	now = t0.Add(MaxUploadTTL)
	if _, err := up.Verify(host, part1, q); !errors.Is(err, ErrExpired) {
		t.Errorf("after 24 hours: %v, want ErrExpired", err)
	}
	for _, ttl := range []time.Duration{0, MaxUploadTTL + time.Second} {
		if _, err := NewUploadSigner(ring, ttl, nil); err == nil {
			t.Errorf("NewUploadSigner(%s) accepted the lifetime", ttl)
		}
	}
}
