package gemx509

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey/pki"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey/pki/pkitest"
)

// The keys of a test binary: RSA 3072 is what `gem cert --build` makes; P-384 the curve of `gem cert --algorithm ec`.
var (
	rsaKey = sync.OnceValue(func() *rsa.PrivateKey { return must(rsa.GenerateKey(rand.Reader, 3072)) })
	ecKey  = sync.OnceValue(func() *ecdsa.PrivateKey { return must(ecdsa.GenerateKey(elliptic.P384(), rand.Reader)) })
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

var spec = gemtest.Spec{Name: "signed", Version: "1.0.0"}

// signed is spec's gem signed by key with its own certificate, as `gem build` signs with `gem cert`'s key and certificate.
func signed(key crypto.Signer, unsigned ...string) []byte {
	return signedOf(spec, key, unsigned...)
}

func signedOf(spec gemtest.Spec, key crypto.Signer, unsigned ...string) []byte {
	cert, _ := gemtest.Certificate(key, "dev@example.com", false, nil, nil)
	return gemtest.Signed(spec, gemtest.Signing{Key: key, Chain: []string{cert}, Unsigned: unsigned})
}

// input is the check of a stored gem's signature as the detector names it: data.tar.gz.sig's bytes, the gem the subject.
func input(t *testing.T, gem []byte) scheme.Input {
	t.Helper()
	sigs, err := gemfile.ReadSignatures(context.Background(), bytes.NewReader(gem), untrusted.Limits{})
	if err != nil {
		t.Fatalf("the gem's signatures: %v", err)
	}
	raw := sigs[gemfile.Data]
	if raw == nil {
		raw = sigs[gemfile.Metadata]
	}
	blobs := pkitest.NewBlobs()
	return scheme.Input{
		Scheme: signatures.SchemeGemX509, Role: signatures.RolePublisher, Raw: raw, Subject: blobs.Put(gem), Blobs: blobs,
		Limits: scheme.DefaultLimits(), ReceivedAt: time.Now(),
	}
}

func run(t *testing.T, in scheme.Input) (scheme.Output, signatures.Signer) {
	t.Helper()
	out, err := Check(context.Background(), in)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	var s signatures.Signer
	if err := json.Unmarshal(out.Result.Signer, &s); err != nil {
		t.Fatalf("the signer: %v", err)
	}
	return out, s
}

func want(t *testing.T, out scheme.Output, state signatures.State, reason string) {
	t.Helper()
	if out.Result.State != state || out.Result.Reason != reason {
		t.Fatalf("the check is %s (%s), want %s (%s): %s", out.Result.State, out.Result.Reason, state, reason, out.Result.Signer)
	}
}

// TestR_GEMS_027_GemBuildSignatureIsValid checks the gem `gem build` 4.0.20 signed (gemfile's testdata): valid, the signer the
// certificate of `gem cert`, the evidence a key a public-key anchor verifies against the signed digest.
func TestR_GEMS_027_GemBuildSignatureIsValid(t *testing.T) {
	gem, err := os.ReadFile("../../../formats/rubygems/gemfile/testdata/Acme_Tools-1.0.gem")
	if err != nil {
		t.Fatal(err)
	}
	out, s := run(t, input(t, gem))
	want(t, out, signatures.StateValid, "")
	if !strings.HasPrefix(s.Subject, "CN=dev,") || s.Identity != "dev@example.com" || s.Algorithm != "RSA 3072" || s.HashAlgorithm != "SHA-256" || len(s.Chain) != 1 {
		t.Errorf("the signer is %+v", s)
	}
	ev := out.Evidence
	if ev == nil || ev.Key == nil || len(ev.Chain) != 1 || ev.Key.Kind != rawkey.KindRSAPKCS1v5 || ev.Key.Hash != "sha256" {
		t.Fatalf("the evidence is %+v", ev)
	}
	leaf := must(x509.ParseCertificate(ev.Chain[0]))
	if ev.Key.KeyID != pki.KeyID(leaf.PublicKey) || !slices.Contains(out.Result.KeyIDs, ev.Key.KeyID) {
		t.Errorf("the key ID %q is not the certificate's key's, key IDs %v", ev.Key.KeyID, out.Result.KeyIDs)
	}
	if _, ok := rawkey.Verify(ev.Key.Kind, leaf.PublicKey, ev.Key.Hash, out.Result.SignedDigest, ev.Key.Signature); !ok {
		t.Error("the certificate's key does not verify the evidence against the signed digest: an anchor's key never would")
	}
}

// TestR_GEMS_027_SignedGemsAreValid checks gems the test signs as `gem cert` makes keys, RSA 3072 and ECDSA P-384, and one whose
// checksums.yaml.gz is written in !binary text.
func TestR_GEMS_027_SignedGemsAreValid(t *testing.T) {
	old := spec
	old.BinarySums = true
	for _, c := range []struct {
		name, algorithm, kind string
		key                   crypto.Signer
		spec                  gemtest.Spec
	}{
		{"rsa", "RSA 3072", rawkey.KindRSAPKCS1v5, rsaKey(), spec},
		{"ecdsa", "ECDSA P-384", rawkey.KindECDSA, ecKey(), spec},
		{"checksums in !binary text", "ECDSA P-384", rawkey.KindECDSA, ecKey(), old},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, s := run(t, input(t, signedOf(c.spec, c.key)))
			want(t, out, signatures.StateValid, "")
			if s.Algorithm != c.algorithm || s.Identity != "dev@example.com" || out.Evidence.Key.Kind != c.kind || out.Parts != 1 {
				t.Errorf("the signer is %+v, the evidence %+v", s, out.Evidence.Key)
			}
			if s.KeyID != pki.KeyID(c.key.Public()) {
				t.Errorf("the signer's key ID is %q", s.KeyID)
			}
		})
	}
}

// TestR_GEMS_027_ChangedDataIsDigestMismatch checks a gem whose data.tar.gz is not the one checksums.yaml.gz names.
func TestR_GEMS_027_ChangedDataIsDigestMismatch(t *testing.T) {
	gem := replace(t, signed(rsaKey()), gemfile.Data, gzipped("lib/other.rb"))
	out, _ := run(t, input(t, gem))
	want(t, out, signatures.StateInvalid, signatures.ReasonDigestMismatch)
}

// TestR_GEMS_027_SignatureByAnotherKeyIsMismatch checks a gem whose .sig entries another key made than the certificate's.
func TestR_GEMS_027_SignatureByAnotherKeyIsMismatch(t *testing.T) {
	cert, _ := gemtest.Certificate(rsaKey(), "dev@example.com", false, nil, nil)
	gem := gemtest.Signed(spec, gemtest.Signing{Key: ecKey(), Chain: []string{cert}})
	out, _ := run(t, input(t, gem))
	want(t, out, signatures.StateInvalid, signatures.ReasonSignatureMismatch)
	if len(out.Result.KeyIDs) == 0 {
		t.Error("an invalid signature keeps the key IDs it was read with")
	}
}

// TestR_GEMS_027_RefusedGems checks what is not read as a signed gem: a metadata.gz without its .sig, an empty cert_chain, an object none
// of the gem's signatures, and an Ed25519 signer, which RubyGems does not sign with.
func TestR_GEMS_027_RefusedGems(t *testing.T) {
	_, ed := must2(ed25519.GenerateKey(rand.Reader))
	edKey := edSigner{ed}
	edCert, _ := gemtest.Certificate(edKey, "dev@example.com", false, nil, nil)
	for _, c := range []struct {
		name   string
		in     func(t *testing.T) scheme.Input
		state  signatures.State
		reason string
	}{
		{"metadata unsigned", func(t *testing.T) scheme.Input {
			return input(t, signed(rsaKey(), gemfile.Metadata))
		}, signatures.StateMalformed, signatures.ReasonContentUnreadable},
		{"no cert_chain", func(t *testing.T) scheme.Input {
			return input(t, gemtest.Signed(spec, gemtest.Signing{Key: rsaKey(), Chain: []string{}}))
		}, signatures.StateMalformed, signatures.ReasonContentUnreadable},
		{"another object", func(t *testing.T) scheme.Input {
			in := input(t, signed(rsaKey()))
			in.Raw = []byte("no signature of the gem")
			return in
		}, signatures.StateMalformed, signatures.ReasonContentUnreadable},
		{"ed25519", func(t *testing.T) scheme.Input {
			return input(t, gemtest.Signed(spec, gemtest.Signing{Key: edKey, Chain: []string{edCert}}))
		}, signatures.StateUnsupported, signatures.ReasonVersionUnsupported},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, _ := run(t, c.in(t))
			want(t, out, c.state, c.reason)
		})
	}
}

// TestR_GEMS_027_LongChainIsCut checks a cert_chain of 9 certificates, one more than signatures.max_chain: the 8 nearest the signer are
// read, the signature is valid and the cut is said.
func TestR_GEMS_027_LongChainIsCut(t *testing.T) {
	keys := make([]crypto.Signer, 9)
	pems := make([]string, 9)
	var issuer *x509.Certificate
	var issuerKey crypto.Signer
	for i := range keys {
		keys[i] = must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader))
		pems[i], issuer = gemtest.Certificate(keys[i], "ca"+strconv.Itoa(i)+"@example.com", i < 8, issuer, issuerKey)
		issuerKey = keys[i]
	}
	gem := gemtest.Signed(spec, gemtest.Signing{Key: keys[8], Chain: pems})
	out, s := run(t, input(t, gem))
	want(t, out, signatures.StateValid, "")
	if len(s.Chain) != 8 || len(out.Evidence.Chain) != 8 || !strings.Contains(s.Detail, "cert_chain holds 9 certificates; the 8 nearest") {
		t.Errorf("the chain is %v, the detail %q", s.Chain, s.Detail)
	}
	if strings.Contains(s.Detail, "does not sign itself") {
		t.Errorf("a chain whose certificates issue each other is said not to: %q", s.Detail)
	}
}

// edSigner signs as an Ed25519 key signs a message, whatever hash it is handed: the signature RubyGems cannot make, which the check
// refuses before it verifies anything.
type edSigner struct{ ed25519.PrivateKey }

func (e edSigner) Sign(_ io.Reader, msg []byte, _ crypto.SignerOpts) ([]byte, error) {
	return ed25519.Sign(e.PrivateKey, msg), nil
}

func must2[A, B any](a A, b B, err error) (A, B) {
	if err != nil {
		panic(err)
	}
	return a, b
}

// replace rewrites a gem's entry name with body, keeping every other entry: checksums.yaml.gz and the .sig entries then name the old one.
func replace(t *testing.T, gem []byte, name string, body []byte) []byte {
	t.Helper()
	tr := tar.NewReader(bytes.NewReader(gem))
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		data := must(io.ReadAll(tr))
		if h.Name == name {
			data = body
		}
		h.Size = int64(len(data))
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write(data)
	}
	_ = tw.Close()
	return b.Bytes()
}

func gzipped(s string) []byte {
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	_, _ = zw.Write([]byte(s))
	_ = zw.Close()
	return b.Bytes()
}
