package ollamakey

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// testLine is the public key of the seed below, as `ssh-keygen -lf` read it on 2026-12-12:
// "256 SHA256:teM8WNCGLa5/u65UGUDF+tpLDcO1Bj6PztdbTdwKVW4 ollama@test (ED25519)".
const (
	testLine        = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBY4u+/ZvovZi3/R7zQCXJPISpxZOz5W6B/1SGZuK0Cs ollama@test"
	testFingerprint = "SHA256:teM8WNCGLa5/u65UGUDF+tpLDcO1Bj6PztdbTdwKVW4"
)

// testKey is the private key behind testLine, from a seed fixed in the test.
func testKey(phrase string) ed25519.PrivateKey {
	seed := sha256.Sum256([]byte(phrase))
	return ed25519.NewKeyFromSeed(seed[:])
}

// ollamaSign is Ollama's auth.Sign: the public key line's second field, a colon, and the base64 of the signature's blob.
func ollamaSign(t *testing.T, priv ed25519.PrivateKey, data []byte) string {
	t.Helper()
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	parts := bytes.Split(ssh.MarshalAuthorizedKey(signer.PublicKey()), []byte(" "))
	sig, err := signer.Sign(nil, data)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s:%s", bytes.TrimSpace(parts[1]), base64.StdEncoding.EncodeToString(sig.Blob))
}

// ollamaURL is Ollama's registryChallenge.URL: the realm with service, scope, ts and nonce added and encoded.
func ollamaURL(t *testing.T, realm string, ts time.Time) *url.URL {
	t.Helper()
	u, err := url.Parse(realm)
	if err != nil {
		t.Fatal(err)
	}
	v := u.Query()
	v.Add("service", "models.test")
	v.Add("scope", "repository:library/llama:pull")
	v.Add("ts", strconv.FormatInt(ts.Unix(), 10))
	v.Add("nonce", "q2ZgD7mV1o0kq9w8b3cR5A==")
	u.RawQuery = v.Encode()
	return u
}

func rsaLine(t *testing.T) string {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := ssh.NewPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub))) + " rsa@test"
}

func TestR_AUTH_049_AKeyIsStoredByItsFingerprint(t *testing.T) {
	k, err := ParsePublicKey(testLine + "\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := k.Fingerprint(); got != testFingerprint {
		t.Fatalf("fingerprint %s, ssh-keygen -lf prints %s", got, testFingerprint)
	}
	// The hash is the SHA-256 of the wire blob, the base64-decoded second field; the fingerprint is its unpadded base64.
	blob, _ := base64.StdEncoding.DecodeString(strings.Fields(testLine)[1])
	h := k.Hash()
	if h != sha256.Sum256(blob) || "SHA256:"+base64.RawStdEncoding.EncodeToString(h[:]) != testFingerprint {
		t.Fatal("the hash is not the fingerprint's")
	}
	if k.Comment != "ollama@test" || k.Line() != testLine {
		t.Fatalf("comment %q, line %q", k.Comment, k.Line())
	}
	pub, _ := ssh.NewPublicKey(testKey("quader ollama test key").Public())
	if !bytes.Equal(pub.Marshal(), blob) {
		t.Fatal("the test key is not the one of testLine")
	}
	if _, err := ParsePublicKey(rsaLine(t)); !errors.Is(err, ErrAlgorithm) {
		t.Fatalf("an RSA key: %v, want ErrAlgorithm", err)
	}
	for _, bad := range []string{"", "ssh-ed25519", "ssh-ed25519 !!!", testLine + "\n" + testLine, "ssh-rsa " + strings.Fields(testLine)[1]} {
		if _, err := ParsePublicKey(bad); err == nil {
			t.Fatalf("%q parsed", bad)
		}
	}
}

func TestR_AUTH_050_TheSignedRequestIsOllamas(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	priv := testKey("quader ollama test key")
	u := ollamaURL(t, "https://models.test/v2/_token", now)
	auth := ollamaSign(t, priv, SignedData(u.String()))
	if !Looks(auth) {
		t.Fatal("Ollama's value does not look like one")
	}
	k, err := VerifyRequest(auth, u.String(), u.Query().Get("ts"), now)
	if err != nil {
		t.Fatalf("Ollama's request: %v", err)
	}
	if k.Fingerprint() != testFingerprint {
		t.Fatalf("the request names %s", k.Fingerprint())
	}

	// A changed byte of the query fails the signature.
	changed := strings.Replace(u.String(), "pull", "push", 1)
	if _, err := VerifyRequest(auth, changed, u.Query().Get("ts"), now); !errors.Is(err, ErrSignature) {
		t.Fatalf("a changed query: %v", err)
	}
	// ts 301 seconds off either way fails before the signature is checked; 300 seconds passes.
	for _, off := range []time.Duration{301 * time.Second, -301 * time.Second} {
		if _, err := VerifyRequest(auth, u.String(), u.Query().Get("ts"), now.Add(off)); !errors.Is(err, ErrTime) {
			t.Fatalf("ts %v off: %v", off, err)
		}
	}
	if _, err := VerifyRequest(auth, u.String(), u.Query().Get("ts"), now.Add(300*time.Second)); err != nil {
		t.Fatalf("ts 300 s off: %v", err)
	}
	// Another key's signature over the same request, presented with this key, fails.
	other := ollamaSign(t, testKey("another server"), SignedData(u.String()))
	forged := strings.Split(auth, ":")[0] + ":" + strings.Split(other, ":")[1]
	if _, err := VerifyRequest(forged, u.String(), u.Query().Get("ts"), now); !errors.Is(err, ErrSignature) {
		t.Fatalf("another key's signature: %v", err)
	}
	// An RSA key is refused when the value is parsed.
	rsaBlob := strings.Fields(rsaLine(t))[1]
	if _, err := VerifyRequest(rsaBlob+":"+strings.Split(auth, ":")[1], u.String(), u.Query().Get("ts"), now); !errors.Is(err, ErrAlgorithm) {
		t.Fatalf("an RSA key: %v", err)
	}
	for _, bad := range []string{"Bearer x", "abc", ":", strings.Split(auth, ":")[0] + ":AAAA"} {
		if _, err := VerifyRequest(bad, u.String(), u.Query().Get("ts"), now); !errors.Is(err, ErrMalformed) {
			t.Fatalf("%q: %v", bad, err)
		}
	}
}
