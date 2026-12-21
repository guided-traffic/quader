package registry

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// fetched is the time of the request that fetched testdata's files from repo.hex.pm (testdata/README.md): the key lists and the
// freshness header are checked at it.
var fetched = time.Date(2026, 12, 21, 2, 15, 1, 0, time.UTC)

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func hexPMLists(t testing.TB) KeyListFiles {
	return KeyListFiles{Intermediate: fixture(t, "keys_intermediate"), Signing: fixture(t, "keys_signing")}
}

// TestR_HEX_004_HexPMPackageReadAndWritten reads hex.pm's packages/jason: its 20 releases and their fields, and the payload and the
// whole Signed message written again byte for byte.
func TestR_HEX_004_HexPMPackageReadAndWritten(t *testing.T) {
	file := fixture(t, "packages_jason")
	if len(file) != 2275 {
		t.Fatalf("the fixture has %d bytes", len(file))
	}
	signed, err := Unpack(file, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := Gunzip(file, DefaultLimits().Bytes)
	if len(raw) != 2851 || !bytes.Equal(signed.Marshal(), raw) {
		t.Fatalf("Signed written again differs: %d bytes decoded", len(raw))
	}
	if len(signed.Signature) != 256 || len(signed.Signatures) != 1 || !strings.HasPrefix(string(signed.Signatures[0].KeyID), "\x3a\x82\xe6\x11") {
		t.Fatalf("signatures: %d bytes RSA, %d entries", len(signed.Signature), len(signed.Signatures))
	}
	pkg, err := DecodePackage(signed.Payload, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pkg.Marshal(), signed.Payload) {
		t.Fatal("Package written again differs from hex.pm's payload")
	}
	if pkg.Name != "jason" || pkg.Repository != "hexpm" || len(pkg.Releases) != 20 || len(pkg.Unknown) != 0 {
		t.Fatalf("package %q of %q, %d releases", pkg.Name, pkg.Repository, len(pkg.Releases))
	}
	first := pkg.Releases[0]
	if first.Version != "1.0.0-rc.1" || len(first.InnerChecksum) != 32 || len(first.OuterChecksum) != 32 ||
		first.PublishedAt == nil || first.PublishedAt.Seconds != 1513935160 || first.PublishedAt.Nanos != 629452000 {
		t.Fatalf("first release: %+v", first)
	}
	if d := first.Dependencies; len(d) != 1 || d[0].Package != "decimal" || d[0].Requirement != "~> 1.0" || !d[0].Optional {
		t.Fatalf("first release's dependencies: %+v", d)
	}
	var newest Release
	for _, r := range pkg.Releases {
		if r.Version == "1.4.4" {
			newest = r
		}
		if r.Retired != nil || len(r.AdvisoryIndexes) != 0 || len(r.Unknown) != 0 {
			t.Fatalf("release %s: retired %v, advisories %v, unknown %x", r.Version, r.Retired, r.AdvisoryIndexes, r.Unknown)
		}
	}
	// The outer checksum mix.lock records for jason 1.4.4 (formats/hex.md, "Client behaviour this page relies on").
	if !strings.HasPrefix(string(newest.OuterChecksum), "\xc5\xeb\x0c\xab") {
		t.Fatalf("jason 1.4.4's outer checksum %x", newest.OuterChecksum)
	}
}

// TestR_HEX_016_HexPMVerifiedWithItsKeys verifies hex.pm's packages/jason with hex.pm's RSA key and with its root keys, key lists and
// freshness header at the time it was fetched; another resource's prefix, a changed payload and a later time are refused.
func TestR_HEX_016_HexPMVerifiedWithItsKeys(t *testing.T) {
	file := fixture(t, "packages_jason")
	pub, err := ParseRSAPublicKey(fixture(t, "public_key.pem"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := OpenRSA(file, pub, DefaultLimits()); err != nil {
		t.Fatalf("hex.pm's RSA signature: %v", err)
	}

	lists, info, err := UpdateKeyLists(hexPMLists(t), nil, HexPM(), fetched)
	if err != nil {
		t.Fatalf("hex.pm's key lists: %v", err)
	}
	if info.Revoked || info.RootKeysRetiring || lists.Intermediate.Version < 3 {
		t.Fatalf("update info %+v, intermediate version %d", info, lists.Intermediate.Version)
	}
	if _, err := LoadKeyLists(lists.Files, HexPM(), fetched); err != nil {
		t.Fatalf("hex.pm's key lists stored: %v", err)
	}
	payload, err := lists.Open(file, ResourcePackage, DefaultLimits(), fetched)
	if err != nil {
		t.Fatalf("hex.pm's signing key: %v", err)
	}
	header := strings.TrimSpace(string(fixture(t, "packages_jason.freshness")))
	expires, err := lists.CheckFreshness(header, PayloadHash(payload), fetched)
	if err != nil || expires.Unix() != 1797903364 {
		t.Fatalf("freshness: %v, %v", expires, err)
	}

	if _, err := lists.Open(file, ResourceVersions, DefaultLimits(), fetched); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("verified as versions: %v", err)
	}
	signed, _ := Unpack(file, DefaultLimits())
	signed.Payload = append([]byte{}, signed.Payload...)
	signed.Payload[len(signed.Payload)-1] ^= 1
	if _, err := lists.Verify(signed, ResourcePackage, fetched); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("changed payload, root keys: %v", err)
	}
	if _, err := signed.VerifyRSA(pub); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("changed payload, RSA key: %v", err)
	}
	later := time.Unix(1797903364, 0)
	if _, err := lists.CheckFreshness(header, PayloadHash(payload), later); !errors.Is(err, ErrFreshnessExpired) {
		t.Fatalf("freshness at its expiry: %v", err)
	}
}

// TestR_HEX_016_ARemotesOwnRootKeys: the preset's text reads as hex.pm's keys, threshold and lowest list version; one key of another
// repository needs one signature and names no version; no key, a text that is none and a key given twice are refused. Two keys made for the
// test.
func TestR_HEX_016_ARemotesOwnRootKeys(t *testing.T) {
	got, err := RootKeysOf([]byte(HexPMRootKeysPEM()))
	if want := HexPM(); err != nil || len(got.Keys) != 3 || got.Threshold != want.Threshold || got.MinVersion != want.MinVersion {
		t.Errorf("hex.pm's root keys read as %d keys, threshold %d, version %d: %v", len(got.Keys), got.Threshold, got.MinVersion, err)
	}
	r := newTestRepo(t)
	one := string(pemOf(t, "PUBLIC KEY", r.key(r.roots[0], KeyActive).PublicKey))
	two := string(pemOf(t, "PUBLIC KEY", r.key(r.roots[1], KeyActive).PublicKey))
	for text, threshold := range map[string]int{one: 1, one + two: 2} {
		if got, err := RootKeysOf([]byte(text)); err != nil || got.Threshold != threshold || got.MinVersion != 0 {
			t.Errorf("%d keys: threshold %d, version %d, %v", len(got.Keys), got.Threshold, got.MinVersion, err)
		}
	}
	for what, text := range map[string]string{"no key": "", "no PEM": "a key", "a key twice": one + two + one} {
		if _, err := RootKeysOf([]byte(text)); err == nil {
			t.Errorf("%s is taken", what)
		}
	}
}
