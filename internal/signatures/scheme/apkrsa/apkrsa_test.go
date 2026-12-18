package apkrsa

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/apk/alpinekeys"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/apktest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey"
)

// alpineKey is the file name of the key Alpine's builders signed libjpeg-9f-r0.apk with.
const alpineKey = "alpine-devel@lists.alpinelinux.org-6165ee59.rsa.pub"

// libjpeg is Alpine's libjpeg-9f-r0.apk of v3.25/main/x86_64 (1,268 bytes), signed by abuild-sign with the key 6165ee59
// (internal/formats/apk/apkfile/testdata/fetch.sh).
func libjpeg(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("../../../formats/apk/apkfile/testdata/libjpeg-9f-r0.apk")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// alpineKeys parses Alpine's keys of the leaf alpinekeys as a public-key anchor holds them, those whose file name holds one of names,
// every key for none.
func alpineKeys(t *testing.T, names ...string) []anchors.ParsedKey {
	t.Helper()
	m := &anchors.PublicKeyMaterial{}
	for _, k := range alpinekeys.Keys() {
		if len(names) == 0 || slices.ContainsFunc(names, func(n string) bool { return strings.Contains(k.Name, n) }) {
			m.Keys = append(m.Keys, anchors.PublicKeyEntry{PEM: string(k.PEM)})
		}
	}
	p, err := anchors.Parse(anchors.KindPublicKey, anchors.Material{PublicKey: m})
	if err != nil {
		t.Fatal(err)
	}
	return p.Public
}

// blobs is the stored packages of a test, by their SHA-256.
type blobs map[[32]byte][]byte

func (b blobs) Content(_ context.Context, d [32]byte) (scheme.Content, error) {
	data, ok := b[d]
	if !ok {
		return nil, scheme.ErrBlobMissing
	}
	return content(data), nil
}

type content []byte

func (c content) Size() int64 { return int64(len(c)) }
func (c content) Bytes(limit int64) ([]byte, error) {
	if int64(len(c)) > limit {
		return nil, fmt.Errorf("the blob is larger than %d bytes", limit)
	}
	return c, nil
}
func (c content) Reader() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(c)), nil }
func (c content) ReaderAt() (io.ReaderAt, error) { return bytes.NewReader(c), nil }

// input is the check of the first signature member of a stored package, as the detector names it: the member's bytes, the package as
// the subject and its control member as the content.
func input(t *testing.T, pkg []byte, keys []anchors.ParsedKey) scheme.Input {
	t.Helper()
	sigs, err := apkfile.ReadSignatures(bytes.NewReader(pkg))
	if err != nil || len(sigs) == 0 {
		t.Fatalf("the package's signature members: %v %v", sigs, err)
	}
	s := sigs[0]
	sum := sha256.Sum256(pkg)
	return scheme.Input{
		Scheme: signatures.SchemeAPKRSA, Role: signatures.RolePublisher, Raw: pkg[s.Offset : s.Offset+s.Size],
		Subject: sum, ContentBlob: sum, ContentLocator: LocatorControl, Blobs: blobs{sum: pkg},
		Keys: scheme.Keys{Public: keys}, Limits: scheme.DefaultLimits(), ReceivedAt: time.Now(),
	}
}

func run(t *testing.T, in scheme.Input) scheme.Output {
	t.Helper()
	out, err := Check(context.Background(), in)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	return out
}

// testKey is one RSA key of 2,048 bits per test binary.
var testKey = sync.OnceValue(func() *rsa.PrivateKey {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return k
})

func parsedKey(t *testing.T, pub crypto.PublicKey) anchors.ParsedKey {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	p, err := anchors.Parse(anchors.KindPublicKey, anchors.Material{PublicKey: &anchors.PublicKeyMaterial{Keys: []anchors.PublicKeyEntry{
		{PEM: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	return p.Public[0]
}

// signed is a package of apktest with one signature member of typ made with the test key over its control member, as abuild-sign
// prepends it.
func signed(t *testing.T, typ string, h crypto.Hash) []byte {
	t.Helper()
	body := apktest.Package("foo", "1.0-r0", "x86_64")
	p, err := apkfile.Read(bytes.NewReader(body), untrusted.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	digest := map[crypto.Hash][]byte{crypto.SHA1: p.Control.SHA1, crypto.SHA256: p.Control.SHA256, crypto.SHA512: p.Control.SHA512}[h]
	sig, err := rsa.SignPKCS1v15(rand.Reader, testKey(), h, digest)
	if err != nil {
		t.Fatal(err)
	}
	member, err := apkfile.SignatureMember(typ, "builder-0123abcd.rsa.pub", sig)
	if err != nil {
		t.Fatal(err)
	}
	return append(member, body...)
}

// otherData keeps a package's signature and control members and replaces its data member with another valid gzip member: the
// control member's datahash names data the package no longer holds.
func otherData(t *testing.T, pkg []byte) []byte {
	t.Helper()
	m := apkfile.NewMembers(bytes.NewReader(pkg))
	for range 2 {
		r, err := m.Next()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(io.Discard, r); err != nil {
			t.Fatal(err)
		}
	}
	m.Digests()
	var data bytes.Buffer
	zw := gzip.NewWriter(&data)
	if _, err := zw.Write(make([]byte, 1024)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return append(append([]byte(nil), pkg[:m.Consumed()]...), data.Bytes()...)
}

// TestR_APK_024_AnAlpinePackagesSignatureVerifiesWithItsKey holds the check of apk-rsa (formats/alpine.md R-APK-024, signatures.md
// R-SIG-006, Q-SIG-512): Alpine's libjpeg-9f-r0.apk, signed .SIGN.RSA. (SHA-1) by abuild-sign, verifies with Alpine's key 6165ee59 of the
// leaf alpinekeys and with all 18 keys, whatever key its member names; with another key it is no_key, and that key's stored digest is
// what the trust step verifies with the right key later; a data member other than its datahash names is digest_mismatch. Packages
// signed .SIGN.RSA256. and .SIGN.RSA512. verify with the key that made them; a DSA member is unsupported. Unit, the real package of
// 1,268 bytes and packages of about 1 KB built in the test, one key of 2,048 bits; milliseconds beside the key's generation.
func TestR_APK_024_AnAlpinePackagesSignatureVerifiesWithItsKey(t *testing.T) {
	pkg := libjpeg(t)
	right := alpineKeys(t, "6165ee59")
	t.Run("Alpine's key", func(t *testing.T) {
		out := run(t, input(t, pkg, right))
		r := out.Result
		if r.State != signatures.StateValid || r.DigestAlg != "sha1" || len(r.SignedDigest) != 20 {
			t.Fatalf("state %s (%s), digest %s %x; signer %s", r.State, r.Reason, r.DigestAlg, r.SignedDigest, r.Signer)
		}
		if !strings.Contains(string(r.Signer), right[0].SHA256) || !strings.Contains(string(r.Signer), `"hashAlgorithm":"SHA-1"`) ||
			!strings.Contains(string(r.Signer), alpineKey) {
			t.Fatalf("the signer %s does not name the key %s, SHA-1 and the key file", r.Signer, right[0].SHA256)
		}
	})
	t.Run("every key of the anchor is tried", func(t *testing.T) {
		if out := run(t, input(t, pkg, alpineKeys(t))); out.Result.State != signatures.StateValid {
			t.Fatalf("with the 18 keys: %s (%s)", out.Result.State, out.Result.Reason)
		}
	})
	t.Run("another key", func(t *testing.T) {
		out := run(t, input(t, pkg, alpineKeys(t, "4a6a0840", "616db30d")))
		if out.Result.State != signatures.StateNoKey || out.Evidence == nil || out.Evidence.Key == nil {
			t.Fatalf("with other keys: %s (%s)", out.Result.State, out.Result.Reason)
		}
		ev := out.Evidence.Key
		if _, ok := rawkey.Verify(ev.Kind, right[0].Key, ev.Hash, out.Result.SignedDigest, ev.Signature); !ok {
			t.Fatal("Alpine's key does not verify the stored digest as the trust step does")
		}
	})
	t.Run("another data member", func(t *testing.T) {
		out := run(t, input(t, otherData(t, pkg), right))
		if out.Result.State != signatures.StateInvalid || out.Result.Reason != signatures.ReasonDigestMismatch {
			t.Fatalf("%s (%s)", out.Result.State, out.Result.Reason)
		}
	})
	own := parsedKey(t, testKey().Public())
	for _, tc := range []struct {
		typ string
		h   crypto.Hash
		alg string
	}{{apkfile.SigRSA256, crypto.SHA256, "sha256"}, {apkfile.SigRSA512, crypto.SHA512, "sha512"}} {
		t.Run(tc.typ, func(t *testing.T) {
			out := run(t, input(t, signed(t, tc.typ, tc.h), []anchors.ParsedKey{right[0], own}))
			if out.Result.State != signatures.StateValid || out.Result.DigestAlg != tc.alg {
				t.Fatalf("%s (%s), %s", out.Result.State, out.Result.Reason, out.Result.DigestAlg)
			}
		})
	}
	t.Run("DSA", func(t *testing.T) {
		member, err := apkfile.SignatureMember(apkfile.SigDSA, alpineKey, make([]byte, 64))
		if err != nil {
			t.Fatal(err)
		}
		out := run(t, input(t, append(member, apktest.Package("foo", "1.0-r0", "x86_64")...), right))
		if out.Result.State != signatures.StateUnsupported || out.Result.Reason != signatures.ReasonSchemeUnknown {
			t.Fatalf("%s (%s)", out.Result.State, out.Result.Reason)
		}
	})
	t.Run("an object that is no signature member", func(t *testing.T) {
		in := input(t, pkg, right)
		in.Raw = []byte("not a gzip member")
		if out := run(t, in); out.Result.State != signatures.StateMalformed {
			t.Fatalf("%s (%s)", out.Result.State, out.Result.Reason)
		}
	})
}
