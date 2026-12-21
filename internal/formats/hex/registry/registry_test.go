package registry

import (
	"bufio"
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protowire"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// golden reads hex_core.txt, which testdata/hex_core.escript wrote: one "<name> <hex>" a line.
func golden(t testing.TB) map[string][]byte {
	t.Helper()
	f, err := os.Open("testdata/hex_core.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	out := map[string][]byte{}
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		name, h, ok := strings.Cut(sc.Text(), " ")
		b, err := hex.DecodeString(h)
		if !ok || err != nil {
			t.Fatalf("hex_core.txt: line %q", sc.Text())
		}
		out[name] = b
	}
	return out
}

func filled(b byte) []byte { return bytes.Repeat([]byte{b}, 32) }

// The messages hex_core.escript encodes, as this package's values.
func goldenPackage() *Package {
	high := SeverityHigh
	score := float32(7.5)
	return &Package{
		Name:       "acme_hello",
		Repository: "hexpm",
		Releases: []Release{
			{
				Version: "0.1.0", InnerChecksum: filled(0x11), OuterChecksum: filled(0xAA),
				Dependencies: []Dependency{
					{Package: "tiny", Requirement: "~> 1.0"},
					{Package: "decimal", Requirement: ">= 0.0.0", Optional: true, App: "dec"},
				},
				PublishedAt: &Timestamp{Seconds: 1797900000, Nanos: 5},
			},
			{
				Version: "0.2.0-rc.1", InnerChecksum: filled(0x22), OuterChecksum: filled(0xBB),
				Retired:         &RetirementStatus{Reason: RetiredSecurity, Message: "broken"},
				AdvisoryIndexes: []uint32{0},
				PublishedAt:     &Timestamp{Seconds: 1797990000},
			},
		},
		Advisories: []Advisory{{
			ID: "GHSA-aaaa-bbbb-cccc", Summary: "A flaw", HTMLURL: "https://osv.dev/vulnerability/GHSA-aaaa-bbbb-cccc",
			Severity: &high, CVSSScore: &score, APIURL: "https://api.osv.dev/v1/vulns/GHSA-aaaa-bbbb-cccc",
			Aliases: []string{"CVE-2026-0001"},
		}},
	}
}

func goldenNames() *Names {
	return &Names{Repository: "hexpm", Packages: []NamesPackage{
		{Name: "acme_hello", UpdatedAt: &Timestamp{Seconds: 1797990000}},
		{Name: "tiny"},
	}}
}

func goldenVersions() *Versions {
	return &Versions{Repository: "hexpm", Packages: []VersionsPackage{
		{Name: "acme_hello", Versions: []string{"0.1.0", "0.2.0-rc.1"}, Retired: []int32{1}, WithAdvisories: []int32{1}},
		{Name: "tiny", Versions: []string{"1.0.0"}},
	}}
}

// TestR_HEX_004_PayloadsInHexCoresEncoding writes Package, Names and Versions as hex_core 0.22.0 encodes the same messages, and
// reads hex_core's bytes back to the same values.
func TestR_HEX_004_PayloadsInHexCoresEncoding(t *testing.T) {
	g := golden(t)
	cases := []struct {
		name   string
		write  []byte
		decode func([]byte) ([]byte, error)
	}{
		{"package", goldenPackage().Marshal(), func(b []byte) ([]byte, error) {
			m, err := DecodePackage(b, DefaultLimits())
			if err != nil {
				return nil, err
			}
			if *m.Advisories[0].CVSSScore != 7.5 || m.Releases[1].Retired.Reason != RetiredSecurity || !m.Releases[0].Dependencies[1].Optional {
				t.Errorf("package read as %+v", m)
			}
			return m.Marshal(), nil
		}},
		{"names", goldenNames().Marshal(), func(b []byte) ([]byte, error) {
			m, err := DecodeNames(b, DefaultLimits())
			if err != nil {
				return nil, err
			}
			return m.Marshal(), nil
		}},
		{"versions", goldenVersions().Marshal(), func(b []byte) ([]byte, error) {
			m, err := DecodeVersions(b, DefaultLimits())
			if err != nil {
				return nil, err
			}
			return m.Marshal(), nil
		}},
	}
	for _, c := range cases {
		if !bytes.Equal(c.write, g[c.name]) {
			t.Errorf("%s: written\n%x\nhex_core\n%x", c.name, c.write, g[c.name])
		}
		back, err := c.decode(g[c.name])
		if err != nil || !bytes.Equal(back, g[c.name]) {
			t.Errorf("%s: hex_core's bytes read and written again: %v\n%x", c.name, err, back)
		}
	}
}

// unknownFields are four fields no message of hex_core 0.22.0 numbers, one of each wire type a reader keeps.
func unknownFields() []byte {
	var b []byte
	b = protowire.AppendVarint(protowire.AppendTag(b, 90, protowire.VarintType), 300)
	b = protowire.AppendFixed32(protowire.AppendTag(b, 91, protowire.Fixed32Type), 7)
	b = protowire.AppendFixed64(protowire.AppendTag(b, 92, protowire.Fixed64Type), 8)
	return protowire.AppendString(protowire.AppendTag(b, 93, protowire.BytesType), "a field of a newer hex.pm")
}

// TestR_HEX_004_UnknownFieldsKept reads messages that carry fields this package does not know, at every level, and writes each
// field again byte for byte, after the known ones; the deprecated repository fields of Names and Versions are such fields.
func TestR_HEX_004_UnknownFieldsKept(t *testing.T) {
	u := unknownFields()
	p := goldenPackage()
	p.Unknown = u
	p.Releases[0].Unknown = u
	p.Releases[0].Dependencies[1].Unknown = u
	p.Releases[0].PublishedAt.Unknown = u
	p.Releases[1].Retired.Unknown = u
	p.Advisories[0].Unknown = u
	payload := p.Marshal()
	got, err := DecodePackage(payload, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	for name, kept := range map[string][]byte{
		"package": got.Unknown, "release": got.Releases[0].Unknown, "dependency": got.Releases[0].Dependencies[1].Unknown,
		"timestamp": got.Releases[0].PublishedAt.Unknown, "retirement": got.Releases[1].Retired.Unknown, "advisory": got.Advisories[0].Unknown,
	} {
		if !bytes.Equal(kept, u) {
			t.Errorf("%s: kept %x", name, kept)
		}
	}
	if !bytes.Equal(got.Marshal(), payload) {
		t.Fatal("a package with unknown fields is not written again as read")
	}

	// A field between known ones moves behind them, unchanged.
	names := goldenNames().Marshal()
	deprecated := protowire.AppendString(protowire.AppendTag(nil, 2, protowire.BytesType), "hexpm") // NamesPackage.repository
	inner := append(append(protowire.AppendString(protowire.AppendTag(nil, 1, protowire.BytesType), "tiny"), deprecated...), u...)
	names = append(protowire.AppendBytes(protowire.AppendTag(nil, 1, protowire.BytesType), inner), names...)
	n, err := DecodeNames(names, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if want := append(append([]byte{}, deprecated...), u...); !bytes.Equal(n.Packages[0].Unknown, want) {
		t.Fatalf("names' package kept %x", n.Packages[0].Unknown)
	}
	again, err := DecodeNames(n.Marshal(), DefaultLimits())
	if err != nil || !bytes.Equal(again.Marshal(), n.Marshal()) {
		t.Fatalf("names written again: %v", err)
	}

	signed := (&Signed{Payload: payload, Signature: []byte{1}, Unknown: u}).Marshal()
	s, err := DecodeSigned(signed, DefaultLimits())
	if err != nil || !bytes.Equal(s.Unknown, u) || !bytes.Equal(s.Marshal(), signed) {
		t.Fatalf("signed with unknown fields: %v", err)
	}
}

func strField(num protowire.Number, v string) []byte {
	return protowire.AppendString(protowire.AppendTag(nil, num, protowire.BytesType), v)
}

// TestR_HEX_004_MalformedRefused refuses bytes that two readers could read differently or that are no message, and holds the
// bounds of a file before its signature is checked.
func TestR_HEX_004_MalformedRefused(t *testing.T) {
	pkg := goldenPackage().Marshal()
	group := protowire.AppendTag(protowire.AppendTag(nil, 9, protowire.StartGroupType), 9, protowire.EndGroupType)
	for name, b := range map[string][]byte{
		"cut":              pkg[:len(pkg)-1],
		"name twice":       append(append([]byte{}, pkg...), strField(2, "other")...),
		"name as a varint": append(protowire.AppendVarint(protowire.AppendTag(nil, 2, protowire.VarintType), 1), strField(3, "hexpm")...),
		"no repository":    strField(2, "acme_hello"),
		"a group":          append(append([]byte{}, pkg...), group...),
		"release without its version": append(strField(1, string(strField(2, string(filled(1))))),
			append(strField(2, "a"), strField(3, "hexpm")...)...),
	} {
		if _, err := DecodePackage(b, DefaultLimits()); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := DecodePackage(pkg, Limits{Values: 20}); !errors.Is(err, ErrTooManyValues) {
		t.Errorf("past the field bound: %v", err)
	}

	var many []byte
	for range maxSignatures + 1 {
		many = append(many, strField(3, string(append(strField(1, "k"), strField(2, "s")...)))...)
	}
	signed := append(strField(1, "payload"), many...)
	if _, err := DecodeSigned(signed, DefaultLimits()); !errors.Is(err, ErrMalformed) {
		t.Errorf("17 signatures: %v", err)
	}

	big := Gzip(make([]byte, 1<<20))
	if _, err := Unpack(big, Limits{Bytes: 1 << 19, Values: 10}); !untrusted.IsTooLarge(err) {
		t.Errorf("past the byte bound: %v", err)
	}
	if _, err := Unpack([]byte("no gzip"), DefaultLimits()); !untrusted.IsRefused(err) {
		t.Errorf("no gzip: %v", err)
	}
}

func rsaKey(t testing.TB) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func pemOf(t testing.TB, typ string, der []byte) []byte {
	t.Helper()
	return pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der})
}

// TestR_HEX_004_SignedWithOneKey signs a payload with a repository's RSA key, as Quader's repositories do (Q-HEX-3), and verifies it
// with the key's public part in both PEM forms a client takes; another key, another payload and a file without a signature fail.
func TestR_HEX_004_SignedWithOneKey(t *testing.T) {
	key := rsaKey(t)
	payload := goldenPackage().Marshal()
	file, err := Build(payload, key)
	if err != nil {
		t.Fatal(err)
	}
	spki, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	for _, text := range [][]byte{pemOf(t, "PUBLIC KEY", spki), pemOf(t, "RSA PUBLIC KEY", x509.MarshalPKCS1PublicKey(&key.PublicKey))} {
		pub, err := ParseRSAPublicKey(text)
		if err != nil {
			t.Fatal(err)
		}
		got, err := OpenRSA(file, pub, DefaultLimits())
		if err != nil || !bytes.Equal(got, payload) {
			t.Fatalf("verified with the key's public part: %v", err)
		}
	}
	// PKCS#1 v1.5 is deterministic: the signature is the one hex_core's public_key:sign(Payload, sha512, Key) makes.
	again, _ := Build(payload, key)
	if !bytes.Equal(again, file) {
		t.Fatal("two signatures of one payload differ")
	}

	other := rsaKey(t)
	if _, err := OpenRSA(file, &other.PublicKey, DefaultLimits()); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("another key: %v", err)
	}
	s, _ := Unpack(file, DefaultLimits())
	s.Payload = goldenNames().Marshal()
	if _, err := s.VerifyRSA(&key.PublicKey); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("another payload: %v", err)
	}
	if _, err := OpenRSA(Gzip((&Signed{Payload: payload}).Marshal()), &key.PublicKey, DefaultLimits()); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("no signature: %v", err)
	}
	if _, err := OpenRSA([]byte("no gzip"), &key.PublicKey, DefaultLimits()); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("no gzip stream: %v", err)
	}
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if _, err := Build(payload, ec); err == nil {
		t.Fatal("an ECDSA key signed as the repository's RSA key")
	}
	ecDER, _ := x509.MarshalPKIXPublicKey(&ec.PublicKey)
	if _, err := ParseRSAPublicKey(pemOf(t, "PUBLIC KEY", ecDER)); err == nil {
		t.Fatal("an ECDSA public key read as an RSA key")
	}
}

// TestR_HEX_016_HexCoreRepositoryVerified verifies a repository with root keys that hex_core 0.22.0's builders signed: its key
// lists through two of three root keys, a package through the signing key, the freshness header through the freshness key, and the
// package's RSA signature.
func TestR_HEX_016_HexCoreRepositoryVerified(t *testing.T) {
	g := golden(t)
	sec, _ := strconv.ParseInt(string(g["chain_now"]), 10, 64)
	now := time.Unix(sec, 0)
	var roots []byte
	for _, n := range []string{"chain_root_1", "chain_root_2", "chain_root_3"} {
		roots = append(roots, pemOf(t, "PUBLIC KEY", g[n])...)
	}
	keys, err := ParseRootKeys(roots)
	if err != nil {
		t.Fatal(err)
	}
	root := RootKeys{Keys: keys, Threshold: 2, MinVersion: 4}
	files := KeyListFiles{Intermediate: g["chain_intermediate"], Signing: g["chain_signing"]}
	lists, _, err := UpdateKeyLists(files, nil, root, now)
	if err != nil {
		t.Fatalf("hex_core's key lists: %v", err)
	}
	payload, err := lists.Open(g["chain_package"], ResourcePackage, DefaultLimits(), now)
	if err != nil || !bytes.Equal(payload, g["package"]) {
		t.Fatalf("hex_core's package: %v", err)
	}
	if _, err := lists.CheckFreshness(string(g["chain_freshness"]), PayloadHash(payload), now); err != nil {
		t.Fatalf("hex_core's freshness: %v", err)
	}
	pub, err := ParseRSAPublicKey(g["chain_rsa_public"])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := OpenRSA(g["chain_package"], pub, DefaultLimits()); err != nil {
		t.Fatalf("hex_core's RSA signature: %v", err)
	}
	root.MinVersion = 5
	if _, _, err := UpdateKeyLists(files, nil, root, now); !errors.Is(err, ErrKeyListRollback) {
		t.Fatalf("an intermediate key list of version 4 below the lowest 5: %v", err)
	}
}

// testRepo is a repository with root keys made in the test: three P-384 root keys, an intermediate key, a signing key and a
// freshness key, both lists signed at now.
type testRepo struct {
	t            *testing.T
	now          time.Time
	roots        []crypto.Signer
	intermediate crypto.Signer
	signing      crypto.Signer
	freshness    crypto.Signer
}

func newTestRepo(t *testing.T) *testRepo {
	gen := func(c elliptic.Curve) crypto.Signer {
		k, err := ecdsa.GenerateKey(c, rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	return &testRepo{
		t: t, now: time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC),
		roots:        []crypto.Signer{gen(elliptic.P384()), gen(elliptic.P384()), gen(elliptic.P384())},
		intermediate: gen(elliptic.P256()), signing: gen(elliptic.P384()), freshness: gen(elliptic.P256()),
	}
}

func (r *testRepo) key(s crypto.Signer, status KeyStatus) Key {
	k, err := NewKey(s, status)
	if err != nil {
		r.t.Fatal(err)
	}
	return k
}

func (r *testRepo) rootKeys(threshold int, minVersion uint64) RootKeys {
	var keys []Key
	for _, s := range r.roots {
		keys = append(keys, r.key(s, KeyActive))
	}
	return RootKeys{Keys: keys, Threshold: threshold, MinVersion: minVersion}
}

// intermediateList is keys/intermediate of the version, signed by the root keys given, every root key at the status given.
func (r *testRepo) intermediateList(version uint64, status KeyStatus, signers ...crypto.Signer) []byte {
	l := &IntermediateKeys{
		Version: version, ExpiresAt: r.now.Add(300 * 24 * time.Hour).Unix(),
		IntermediateKeys: []Key{r.key(r.intermediate, KeyActive)},
	}
	for _, s := range r.roots {
		l.RootKeys = append(l.RootKeys, r.key(s, status))
	}
	b, err := l.Build(signers)
	if err != nil {
		r.t.Fatal(err)
	}
	return b
}

func (r *testRepo) signingList(version uint64, expires time.Time) []byte {
	l := &SigningKeys{
		Version: version, ExpiresAt: expires.Unix(),
		SigningKeys: []Key{r.key(r.signing, KeyActive)}, FreshnessKeys: []Key{r.key(r.freshness, KeyActive)},
	}
	b, err := l.Build([]crypto.Signer{r.intermediate})
	if err != nil {
		r.t.Fatal(err)
	}
	return b
}

func (r *testRepo) files(version uint64, signers ...crypto.Signer) KeyListFiles {
	return KeyListFiles{Intermediate: r.intermediateList(version, KeyActive, signers...), Signing: r.signingList(1, r.now.Add(30*24*time.Hour))}
}

// TestR_HEX_016_RootKeysThresholdAndVersions checks the key lists of a repository made in the test: a threshold met and missed, a
// key list's version below the lowest, a rollback and a conflict against stored lists, a root key revoked that must stay revoked,
// expired lists and lists valid too long.
func TestR_HEX_016_RootKeysThresholdAndVersions(t *testing.T) {
	r := newTestRepo(t)
	root := r.rootKeys(2, 3)

	lists, info, err := UpdateKeyLists(r.files(3, r.roots[0], r.roots[2]), nil, root, r.now)
	if err != nil || info.Revoked || info.RootKeysRetiring {
		t.Fatalf("two of three root keys at a threshold of 2: %v, %+v", err, info)
	}
	if _, err := LoadKeyLists(lists.Files, root, r.now); err != nil {
		t.Fatalf("the stored lists: %v", err)
	}
	for name, files := range map[string]KeyListFiles{
		"one root key at a threshold of 2":  r.files(3, r.roots[1]),
		"one root key signing twice":        r.files(3, r.roots[1], r.roots[1]),
		"the signing list by a root key":    {Intermediate: r.intermediateList(3, KeyActive, r.roots...), Signing: mustBuild(t, &SigningKeys{Version: 1, ExpiresAt: r.now.Add(time.Hour).Unix()}, r.roots[0])},
		"lists swapped":                     {Intermediate: r.signingList(1, r.now.Add(time.Hour)), Signing: r.intermediateList(3, KeyActive, r.roots...)},
		"a key list that is no gzip stream": {Intermediate: []byte("x"), Signing: r.signingList(1, r.now.Add(time.Hour))},
	} {
		if _, _, err := UpdateKeyLists(files, nil, root, r.now); !errors.Is(err, ErrUntrustedKeyList) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := LoadKeyLists(r.files(3, r.roots[1]), root, r.now); !errors.Is(err, ErrUntrustedKeyList) {
		t.Errorf("stored lists below the threshold: %v", err)
	}

	if _, _, err := UpdateKeyLists(r.files(2, r.roots...), nil, root, r.now); !errors.Is(err, ErrKeyListRollback) {
		t.Errorf("version 2 below the lowest 3: %v", err)
	}
	if _, err := LoadKeyLists(r.files(2, r.roots...), root, r.now); !errors.Is(err, ErrKeyListRollback) {
		t.Errorf("stored version 2 below the lowest 3: %v", err)
	}
	stored := r.files(5, r.roots...)
	if _, _, err := UpdateKeyLists(r.files(4, r.roots...), &stored, root, r.now); !errors.Is(err, ErrKeyListRollback) {
		t.Errorf("version 4 after a stored 5: %v", err)
	}
	conflicting := &IntermediateKeys{Version: 5, ExpiresAt: r.now.Add(time.Hour).Unix(), IntermediateKeys: []Key{r.key(r.intermediate, KeyActive)}}
	conflict := KeyListFiles{Intermediate: mustBuild(t, conflicting, r.roots...), Signing: stored.Signing}
	if _, _, err := UpdateKeyLists(conflict, &stored, root, r.now); !errors.Is(err, ErrKeyListConflict) {
		t.Errorf("another list of the stored version: %v", err)
	}
	newer := KeyListFiles{Intermediate: stored.Intermediate, Signing: r.signingList(0, r.now.Add(time.Hour))}
	storedSigning := KeyListFiles{Intermediate: stored.Intermediate, Signing: r.signingList(1, r.now.Add(time.Hour))}
	if _, _, err := UpdateKeyLists(newer, &storedSigning, root, r.now); !errors.Is(err, ErrKeyListRollback) {
		t.Errorf("signing list 0 after a stored 1: %v", err)
	}

	// A root key a stored list revokes stays revoked: a list that lists it as active again is refused, a list that keeps it revoked
	// passes, and the update reports a revocation against lists in which it was active.
	revokedFirst := &IntermediateKeys{
		Version: 6, ExpiresAt: r.now.Add(time.Hour).Unix(), IntermediateKeys: []Key{r.key(r.intermediate, KeyActive)},
		RootKeys: []Key{r.key(r.roots[0], KeyRevoked), r.key(r.roots[1], KeyActive), r.key(r.roots[2], KeyActive)},
	}
	revokedFiles := KeyListFiles{Intermediate: mustBuild(t, revokedFirst, r.roots[1], r.roots[2]), Signing: r.signingList(2, r.now.Add(time.Hour))}
	_, info, err = UpdateKeyLists(revokedFiles, &stored, root, r.now)
	if err != nil || !info.Revoked {
		t.Fatalf("a root key revoked: %v, %+v", err, info)
	}
	if _, _, err := UpdateKeyLists(r.files(7, r.roots...), &revokedFiles, root, r.now); !errors.Is(err, ErrUntrustedKeyList) {
		t.Errorf("a revoked root key active again: %v", err)
	}
	if _, _, err := UpdateKeyLists(r.files(7, r.roots[0], r.roots[1]), &revokedFiles, root, r.now); !errors.Is(err, ErrUntrustedKeyList) {
		t.Errorf("a revoked root key counted as a signer: %v", err)
	}

	retiring := KeyListFiles{Intermediate: r.intermediateList(3, KeyRetiring, r.roots...), Signing: r.signingList(1, r.now.Add(time.Hour))}
	if _, info, err := UpdateKeyLists(retiring, nil, root, r.now); err != nil || !info.RootKeysRetiring {
		t.Errorf("retiring root keys: %v, %+v", err, info)
	}

	var expired *ExpiryError
	late := KeyListFiles{Intermediate: stored.Intermediate, Signing: r.signingList(1, r.now)}
	if _, _, err := UpdateKeyLists(late, nil, root, r.now); !errors.Is(err, ErrKeyListExpired) || !errors.As(err, &expired) || !expired.At.Equal(r.now) {
		t.Errorf("a signing list expiring now: %v", err)
	}
	far := KeyListFiles{Intermediate: stored.Intermediate, Signing: r.signingList(1, r.now.Add(61*24*time.Hour))}
	if _, _, err := UpdateKeyLists(far, nil, root, r.now); !errors.Is(err, ErrKeyListExpiryTooFar) {
		t.Errorf("a signing list valid for 61 days: %v", err)
	}
	if _, err := LoadKeyLists(lists.Files, root, r.now.Add(31*24*time.Hour)); !errors.Is(err, ErrKeyListExpired) {
		t.Errorf("stored lists after the signing list expired: %v", err)
	}
	if !lists.Stale(r.now, r.now.Add(25*time.Hour)) || lists.Stale(r.now, r.now.Add(time.Hour)) {
		t.Error("stored lists are used for 24 hours")
	}
	if _, _, err := UpdateKeyLists(lists.Files, nil, RootKeys{Keys: root.Keys}, r.now); err == nil {
		t.Error("a threshold of 0 accepted")
	}
}

// TestR_HEX_016_KeyListsCheckedOneAfterTheOther checks the two files as a remote reads them, each against the lists it stored: a rollback
// and a conflict of either are refused, a signing key list of another intermediate key too, and stored lists the configured root keys did
// not sign, those of the upstream before, hold nothing back.
func TestR_HEX_016_KeyListsCheckedOneAfterTheOther(t *testing.T) {
	r, other := newTestRepo(t), newTestRepo(t)
	root := r.rootKeys(2, 3)
	stored := r.files(5, r.roots...)
	stored.Signing = r.signingList(4, r.now.Add(time.Hour))
	foreign := other.files(9, other.roots...)

	for name, c := range map[string]struct {
		version uint64
		stored  *KeyListFiles
		want    error
	}{
		"the first":                        {3, nil, nil},
		"the first below the lowest":       {2, nil, ErrKeyListRollback},
		"a newer":                          {6, &stored, nil},
		"an older":                         {4, &stored, ErrKeyListRollback},
		"after another upstream's version": {3, &foreign, nil},
	} {
		if err := CheckIntermediate(r.intermediateList(c.version, KeyActive, r.roots...), c.stored, root, r.now); !errors.Is(err, c.want) {
			t.Errorf("intermediate, %s: %v", name, err)
		}
	}
	if err := CheckIntermediate(foreign.Intermediate, &stored, root, r.now); !errors.Is(err, ErrUntrustedKeyList) {
		t.Errorf("another repository's intermediate list: %v", err)
	}
	for name, c := range map[string]struct {
		file   []byte
		stored KeyListFiles
		want   error
	}{
		"the first":              {r.signingList(1, r.now.Add(time.Hour)), KeyListFiles{Intermediate: stored.Intermediate}, nil},
		"a newer":                {r.signingList(5, r.now.Add(time.Hour)), stored, nil},
		"an older":               {r.signingList(3, r.now.Add(time.Hour)), stored, ErrKeyListRollback},
		"the same version again": {r.signingList(4, r.now.Add(2*time.Hour)), stored, ErrKeyListConflict},
		"another repository's":   {foreign.Signing, stored, ErrUntrustedKeyList},
		"no intermediate list":   {r.signingList(5, r.now.Add(time.Hour)), KeyListFiles{}, ErrUntrustedKeyList},
		"expired":                {r.signingList(5, r.now.Add(-time.Hour)), stored, ErrKeyListExpired},
	} {
		if err := CheckSigning(c.file, c.stored, root, r.now); !errors.Is(err, c.want) {
			t.Errorf("signing, %s: %v", name, err)
		}
	}
}

func mustBuild(t *testing.T, l interface {
	Build([]crypto.Signer) ([]byte, error)
}, signers ...crypto.Signer,
) []byte {
	t.Helper()
	b, err := l.Build(signers)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_HEX_016_FilesAndFreshness checks a registry file and its freshness header against the test repository's lists: the
// signing key's file passes and another key's fails, a header expires, and one of another key, payload or form does not count.
func TestR_HEX_016_FilesAndFreshness(t *testing.T) {
	r := newTestRepo(t)
	lists, _, err := UpdateKeyLists(r.files(3, r.roots...), nil, r.rootKeys(2, 3), r.now)
	if err != nil {
		t.Fatal(err)
	}
	payload := goldenPackage().Marshal()
	file, err := BuildSigned(ResourcePackage, payload, nil, []crypto.Signer{r.intermediate, r.signing})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := lists.Open(file, ResourcePackage, DefaultLimits(), r.now); err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("a file of the signing key: %v", err)
	}
	foreign, _ := BuildSigned(ResourcePackage, payload, nil, []crypto.Signer{r.intermediate, r.freshness})
	if _, err := lists.Open(foreign, ResourcePackage, DefaultLimits(), r.now); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("a file no signing key signed: %v", err)
	}
	if _, err := lists.Open(file, ResourcePackage, DefaultLimits(), r.now.Add(30*24*time.Hour)); !errors.Is(err, ErrKeyListExpired) {
		t.Fatalf("a file after the signing list expired: %v", err)
	}

	hash := PayloadHash(payload)
	header, err := BuildFreshness(hash, r.now.Add(23*time.Hour).Unix(), []crypto.Signer{r.freshness})
	if err != nil {
		t.Fatal(err)
	}
	if exp, err := lists.CheckFreshness(header, hash, r.now); err != nil || !exp.Equal(r.now.Add(23*time.Hour)) {
		t.Fatalf("a fresh header: %v, %v", exp, err)
	}
	if _, err := lists.CheckFreshness(header, hash, r.now.Add(24*time.Hour)); !errors.Is(err, ErrFreshnessExpired) {
		t.Fatalf("an expired freshness: %v", err)
	}
	signingKeyHeader, _ := BuildFreshness(hash, r.now.Add(time.Hour).Unix(), []crypto.Signer{r.signing})
	farHeader, _ := BuildFreshness(hash, r.now.Add(61*24*time.Hour).Unix(), []crypto.Signer{r.freshness})
	for name, h := range map[string]string{
		"none":                 "",
		"of the signing key":   signingKeyHeader,
		"of another payload":   mustFreshness(t, PayloadHash(nil), r.now.Add(time.Hour), r.freshness),
		"valid for 61 days":    farHeader,
		"its key in uppercase": strings.Replace(header, "key="+header[strings.Index(header, "key=")+4:][:64], "key="+strings.ToUpper(header[strings.Index(header, "key=")+4:][:64]), 1),
		"expires twice":        header + "; expires=1",
		"17 entries":           strings.Repeat(header+", ", 16) + header,
	} {
		if _, err := lists.CheckFreshness(h, hash, r.now); !errors.Is(err, ErrUntrustedFreshness) {
			t.Errorf("a header %s: %v", name, err)
		}
	}
	if _, err := lists.CheckFreshness("garbage, "+signingKeyHeader+",\t"+header, hash, r.now); err != nil {
		t.Errorf("a valid entry beside entries that do not count: %v", err)
	}

	lists.Signing.FreshnessKeys = nil
	if exp, err := lists.CheckFreshness("", hash, r.now); err != nil || !exp.IsZero() {
		t.Errorf("a repository without freshness keys: %v, %v", exp, err)
	}
}

func mustFreshness(t *testing.T, hash [32]byte, expires time.Time, key crypto.Signer) string {
	t.Helper()
	h, err := BuildFreshness(hash, expires.Unix(), []crypto.Signer{key})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// eachName is the message EachName hands over package by package.
func eachName(b []byte, lim Limits) (*Names, error) {
	m := &Names{}
	var err error
	m.Repository, err = EachName(b, lim, func(p *NamesPackage) { m.Packages = append(m.Packages, *p) })
	if err != nil {
		return nil, err
	}
	return m, nil
}

// TestR_HEX_018_NamesReadOneByOne: EachName hands over the packages DecodeNames decodes and refuses what it refuses, past the field bound
// too. Two names.
func TestR_HEX_018_NamesReadOneByOne(t *testing.T) {
	b := goldenNames().Marshal()
	if got, err := eachName(append(b, unknownFields()...), DefaultLimits()); err != nil || !reflect.DeepEqual(got, goldenNames()) {
		t.Errorf("read %+v, %v", got, err)
	}
	if _, err := eachName(b[:len(b)-1], DefaultLimits()); !errors.Is(err, ErrMalformed) {
		t.Errorf("cut: %v", err)
	}
	if _, err := eachName(strField(1, string(strField(1, "tiny"))), DefaultLimits()); !errors.Is(err, ErrMalformed) {
		t.Errorf("without a repository: %v", err)
	}
	if _, err := eachName(b, Limits{Values: 3}); !errors.Is(err, ErrTooManyValues) {
		t.Errorf("past the field bound: %v", err)
	}
}

// FuzzR_HEX_004_Decode reads any bytes as each message: what reads is written again, and what is written reads back to the same
// bytes. EachName reads what DecodeNames reads.
func FuzzR_HEX_004_Decode(f *testing.F) {
	g := golden(f)
	for _, n := range []string{"package", "names", "versions"} {
		f.Add(g[n])
	}
	raw, _ := Gunzip(fixture(f, "packages_jason"), DefaultLimits().Bytes)
	f.Add(raw)
	f.Add(append(goldenPackage().Marshal(), unknownFields()...))
	lim := Limits{Bytes: 1 << 20, Values: 100_000}
	type codec func([]byte) ([]byte, error)
	codecs := []codec{
		func(b []byte) ([]byte, error) { m, err := DecodePackage(b, lim); return marshalOf(m, err) },
		func(b []byte) ([]byte, error) { m, err := DecodeNames(b, lim); return marshalOf(m, err) },
		func(b []byte) ([]byte, error) { m, err := DecodeVersions(b, lim); return marshalOf(m, err) },
		func(b []byte) ([]byte, error) { m, err := DecodeSigned(b, lim); return marshalOf(m, err) },
		func(b []byte) ([]byte, error) { m, err := DecodeSignedKeys(b, lim); return marshalOf(m, err) },
		func(b []byte) ([]byte, error) { m, err := DecodeIntermediateKeys(b, lim); return marshalOf(m, err) },
		func(b []byte) ([]byte, error) { m, err := DecodeSigningKeys(b, lim); return marshalOf(m, err) },
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		whole, err := DecodeNames(b, lim)
		one, err1 := eachName(b, lim)
		if (err == nil) != (err1 == nil) || err == nil && (whole.Repository != one.Repository || !reflect.DeepEqual(whole.Packages, one.Packages)) {
			t.Fatalf("names read whole and one by one differ: %v, %v\n%+v\n%+v", err, err1, whole, one)
		}
		for i, c := range codecs {
			enc, err := c(b)
			if err != nil {
				continue
			}
			again, err := c(enc)
			if err != nil || !bytes.Equal(again, enc) {
				t.Fatalf("codec %d: written bytes do not read back: %v\n%x\n%x", i, err, enc, again)
			}
		}
	})
}

func marshalOf[M interface{ Marshal() []byte }](m M, err error) ([]byte, error) {
	if err != nil {
		return nil, err
	}
	return m.Marshal(), nil
}
