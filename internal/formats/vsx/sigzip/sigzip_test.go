package sigzip

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// vsixBytes stands for a .vsix: the check signs bytes, whatever they hold.
var vsixBytes = []byte("PK\x03\x04 a .vsix of a test, signed whole " + strings.Repeat("x", 1500))

type member struct {
	name string
	body []byte
	// declared, when positive, writes body as the compressed bytes of a member of that declared size.
	declared uint64
}

// sigzipOf writes the members in a zip, deflated, as Open VSX's ZipOutputStream writes them.
func sigzipOf(t testing.TB, members ...member) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, m := range members {
		var f io.Writer
		var err error
		if m.declared > 0 {
			f, err = w.CreateRaw(&zip.FileHeader{
				Name: m.name, Method: zip.Deflate, CompressedSize64: uint64(len(m.body)),
				UncompressedSize64: m.declared,
			})
		} else {
			f, err = w.CreateHeader(&zip.FileHeader{Name: m.name, Method: zip.Deflate})
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(m.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// openVSXSigzip is the .sigzip Open VSX writes for sig: the signature, a manifest, the empty .signature.p7s.
func openVSXSigzip(t testing.TB, sig []byte) []byte {
	return sigzipOf(t, member{name: SignatureMember, body: sig},
		member{name: ManifestMember, body: []byte(`{"package":{"size":1,"digests":{"sha256":"AA=="}},"entries":{}}`)},
		member{name: P7SMember})
}

func pemOf(t testing.TB, pub any) []byte {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

func readSig(t testing.TB, data []byte) ([]byte, error) {
	t.Helper()
	return Read(context.Background(), bytes.NewReader(data), int64(len(data)), untrusted.DefaultLimits())
}

// R-VSX-015: a .vsix signed with a key pair generated here verifies through the .sigzip and the PEM key; one altered byte, another
// key and a signature of other bytes are mismatches that refuse the fill.
func TestR_VSX_015_AGoodSignatureVerifiesAndAnAlteredVsixDoesNot(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := readSig(t, openVSXSigzip(t, ed25519.Sign(priv, vsixBytes)))
	if err != nil {
		t.Fatal(err)
	}
	key, err := ParseKey(pemOf(t, pub))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(key.Bytes(), pub) {
		t.Fatal("the key's bytes differ")
	}
	if err := Verify(key, sig, bytes.NewReader(vsixBytes)); err != nil {
		t.Fatalf("a good signature: %v", err)
	}
	altered := bytes.Clone(vsixBytes)
	altered[len(altered)/2] ^= 1
	otherPub, otherPriv, _ := ed25519.GenerateKey(rand.Reader)
	otherKey, err := ParseKey(pemOf(t, otherPub))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		key  *Key
		sig  []byte
		msg  []byte
	}{
		{"an altered .vsix", key, sig, altered},
		{"a .vsix one byte longer", key, sig, append(bytes.Clone(vsixBytes), 0)},
		{"another key", otherKey, sig, vsixBytes},
		{"a signature by another key", key, ed25519.Sign(otherPriv, vsixBytes), vsixBytes},
	} {
		err := Verify(c.key, c.sig, bytes.NewReader(c.msg))
		if !errors.Is(err, ErrMismatch) || !Invalid(err) || KeyUnavailable(err) {
			t.Errorf("%s: %v, want a mismatch", c.name, err)
		}
	}
}

// failingReader fails the test when the check reads the .vsix.
type failingReader struct{ t *testing.T }

func (r failingReader) Read([]byte) (int, error) {
	r.t.Error("the .vsix was read for a signature that cannot verify")
	return 0, io.ErrUnexpectedEOF
}

// R-VSX-015: a signature of another length than 64 bytes, a short one among them, is refused before a byte of the .vsix is read, and
// so is one whose S is not canonical.
func TestR_VSX_015_AShortSignatureIsRefusedBeforeTheVsixIsRead(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	key, err := ParseKey(pemOf(t, pub))
	if err != nil {
		t.Fatal(err)
	}
	good := ed25519.Sign(priv, vsixBytes)
	for _, c := range []struct {
		name string
		sig  []byte
		want error
	}{
		{"empty", nil, ErrSignatureLength},
		{"short by one byte", good[:63], ErrSignatureLength},
		{"half", good[:32], ErrSignatureLength},
		{"long by one byte", append(bytes.Clone(good), 0), ErrSignatureLength},
		{"S above the group order", nonCanonical(good), ErrMismatch},
		{"high bits of S set", func() []byte { s := bytes.Clone(good); s[63] |= 0xe0; return s }(), ErrMismatch},
	} {
		sig, err := readSig(t, openVSXSigzip(t, c.sig))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		err = Verify(key, sig, failingReader{t})
		if !errors.Is(err, c.want) || !Invalid(err) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
}

// order is the order of Ed25519's group, l = 2^252 + 27742317777372353535851937790883648493.
var order, _ = new(big.Int).SetString("7237005577332262213973186563042994240857116359379907606001950938285454250989", 10)

// nonCanonical is sig with S + l in place of S: the same point, an encoding crypto/ed25519 refuses.
func nonCanonical(sig []byte) []byte {
	le := func(b []byte) []byte {
		out := bytes.Clone(b)
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
		return out
	}
	s := new(big.Int).SetBytes(le(sig[32:]))
	s.Add(s, order)
	be := s.FillBytes(make([]byte, 32))
	return append(bytes.Clone(sig[:32]), le(be)...)
}

// R-VSX-015: a key of another type, an X25519 key on the same curve and a P-256 key, is refused as such, and a key that is no PEM
// public key as unreadable; both leave the version's key unavailable, never a refused fill.
func TestR_VSX_015_AKeyOfAnotherTypeIsRefused(t *testing.T) {
	x, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p256, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(pub)
	for _, c := range []struct {
		name string
		key  []byte
		want error
	}{
		{"X25519", pemOf(t, x.PublicKey()), ErrKeyType},
		{"ECDSA P-256", pemOf(t, &p256.PublicKey), ErrKeyType},
		{"no PEM", []byte("MCowBQYDK2VwAyEAje+vAaSS1zHV5WHCJSa5UXvxRo6+yerEU3IEmtuEuF4="), ErrKeyUnreadable},
		{"another block type", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), ErrKeyUnreadable},
		{
			"no SubjectPublicKeyInfo", pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: []byte{0x30, 0x03, 0x02, 0x01, 0x01}}),
			ErrKeyUnreadable,
		},
		{"larger than the bound", append(pemOf(t, pub), bytes.Repeat([]byte("\n"), MaxKey)...), ErrKeyUnreadable},
	} {
		_, err := ParseKey(c.key)
		if !errors.Is(err, c.want) || !KeyUnavailable(err) || Invalid(err) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
}

// R-VSX-015: the streaming check answers what crypto/ed25519.Verify answers, for good signatures and for each kind of damage, and
// whatever pieces the bytes are written in.
func TestR_VSX_015_TheStreamingCheckAnswersAsTheStandardLibrary(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	key, err := ParseKey(pemOf(t, pub))
	if err != nil {
		t.Fatal(err)
	}
	for size := 0; size <= 4096; size += 257 {
		msg := make([]byte, size)
		_, _ = rand.Read(msg)
		good := ed25519.Sign(priv, msg)
		flip := func(i int) []byte { s := bytes.Clone(good); s[i] ^= 0x10; return s }
		for _, sig := range [][]byte{good, flip(0), flip(31), flip(32), flip(62), nonCanonical(good)} {
			want := ed25519.Verify(pub, msg, sig)
			v, err := NewVerifier(key, sig)
			if err == nil {
				for rest := msg; len(rest) > 0; {
					n := min(len(rest), 1+size%97)
					_, _ = v.Write(rest[:n])
					rest = rest[n:]
				}
				err = v.Verify()
			}
			if got := err == nil; got != want {
				t.Fatalf("size %d: verified %v, crypto/ed25519 %v (%v)", size, got, want, err)
			}
		}
	}
}

// R-VSX-015: the .sigzip of open-vsx.org for markrobbins.keybindfocus 1.0.1 and the key it names (testdata/README.md) read as Open VSX
// wrote them: a signature of 64 bytes and an Ed25519 key. The signature was checked against that .vsix once, off line (the README);
// here it must not verify other bytes.
func TestR_VSX_015_ReadsTheSigzipOfOpenVSX(t *testing.T) {
	data, err := os.ReadFile("testdata/markrobbins.keybindfocus-1.0.1.sigzip")
	if err != nil {
		t.Fatal(err)
	}
	sig, err := readSig(t, data)
	if err != nil {
		t.Fatal(err)
	}
	if len(sig) != SignatureSize {
		t.Fatalf("signature of %d bytes", len(sig))
	}
	pemData, err := os.ReadFile("../openvsxkeys/open-vsx-14ccb407.pem")
	if err != nil {
		t.Fatal(err)
	}
	key, err := ParseKey(pemData)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(key, sig, bytes.NewReader(vsixBytes)); !errors.Is(err, ErrMismatch) {
		t.Fatalf("other bytes: %v, want a mismatch", err)
	}
}

// R-VSX-015: the .sigzip is read through the untrusted zip reader within its bounds: no .signature.sig, a member above 64 KiB by its
// declaration, more members than the bound and a body that is no zip are refused, and each refuses the fill.
func TestR_VSX_015_TheSigzipIsBounded(t *testing.T) {
	many := make([]member, 0, MaxEntries+1)
	for i := range MaxEntries + 1 {
		many = append(many, member{name: string(rune('a'+i)) + ".txt", body: []byte("x")})
	}
	for _, c := range []struct {
		name  string
		data  []byte
		large bool
		cause error
	}{
		{
			name: "no signature", data: sigzipOf(t, member{name: ManifestMember, body: []byte("{}")}, member{name: P7SMember}),
			cause: ErrNoSignature,
		},
		{
			name: "the signature in a folder", data: sigzipOf(t, member{name: "x/" + SignatureMember, body: make([]byte, 64)}),
			cause: ErrNoSignature,
		},
		{name: "a manifest above 64 KiB", data: sigzipOf(t, member{name: SignatureMember, body: make([]byte, 64)},
			member{name: ManifestMember, body: make([]byte, 1024), declared: MaxMember + 1}), large: true},
		{name: "more members than the bound", data: sigzipOf(t, many...), large: true},
		{name: "no zip", data: make([]byte, 64)},
	} {
		_, err := readSig(t, c.data)
		switch {
		case c.large && !untrusted.IsTooLarge(err):
			t.Errorf("%s: %v, want too large", c.name, err)
		case !c.large && !untrusted.IsRefused(err):
			t.Errorf("%s: %v, want refused", c.name, err)
		case c.cause != nil && !errors.Is(err, c.cause):
			t.Errorf("%s: %v, want under %v", c.name, err, c.cause)
		case !Invalid(err):
			t.Errorf("%s: %v does not refuse the fill", c.name, err)
		}
	}
}

// R-VSX-015, R-CUR-034: a member of the .sigzip declared above 64 KiB is refused with the bound marked, so that a remote's download
// names the refusal as Quader's. Unit, an archive of about a kilobyte.
func TestR_VSX_015_AMemberAboveItsBoundCarriesTheBound(t *testing.T) {
	_, err := readSig(t, sigzipOf(t, member{name: SignatureMember, body: make([]byte, 64)},
		member{name: ManifestMember, body: make([]byte, 1024), declared: MaxMember + 1}))
	b, ok := errs.BoundOf(err)
	if !untrusted.IsTooLarge(err) || !Invalid(err) || !ok || b.Limit != MaxMember || b.Value != MaxMember+1 {
		t.Fatalf("%v (bound %+v, %v), want too large with the bound of a member", err, b, ok)
	}
}

// R-VSX-015: whatever the bytes, Read answers a signature of at most 64 KiB or a refusal of the untrusted zip reader, and ParseKey a
// key or an unavailable key; neither panics.
func FuzzR_VSX_015_Read(f *testing.F) {
	if data, err := os.ReadFile("testdata/markrobbins.keybindfocus-1.0.1.sigzip"); err == nil {
		f.Add(data)
		f.Add(data[:len(data)/2])
	}
	if data, err := os.ReadFile("../openvsxkeys/open-vsx-14ccb407.pem"); err == nil {
		f.Add(data)
	}
	f.Add([]byte("PK\x05\x06"))
	f.Fuzz(func(t *testing.T, data []byte) {
		sig, err := Read(context.Background(), bytes.NewReader(data), int64(len(data)), untrusted.DefaultLimits())
		switch {
		case err != nil && !Invalid(err):
			t.Fatalf("%v", err)
		case err == nil && len(sig) > MaxMember:
			t.Fatalf("signature of %d bytes", len(sig))
		}
		if _, err := ParseKey(data); err != nil && !KeyUnavailable(err) {
			t.Fatalf("%v", err)
		}
	})
}
