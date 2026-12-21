package hextest

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/formats/hex/tarball"
)

// Signer holds the keys of a Hex repository that signs its registry as hex.pm does (R-HEX-016): three root keys, an intermediate, a signing
// and a freshness key, and the one RSA key older clients check. Made in the test; none is a real repository's.
type Signer struct {
	Roots                            []crypto.Signer
	Intermediate, Signing, Freshness crypto.Signer
	RSA                              *rsa.PrivateKey
}

// must is a value a test cannot go on without.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func ec(c elliptic.Curve) crypto.Signer { return must(ecdsa.GenerateKey(c, rand.Reader)) }

// NewSigner makes the keys.
func NewSigner() *Signer {
	return &Signer{
		Roots:        []crypto.Signer{ec(elliptic.P384()), ec(elliptic.P384()), ec(elliptic.P384())},
		Intermediate: ec(elliptic.P384()), Signing: ec(elliptic.P256()), Freshness: ec(elliptic.P256()),
		RSA: must(rsa.GenerateKey(rand.Reader, 2048)),
	}
}

func publicPEM(keys ...crypto.PublicKey) string {
	var b strings.Builder
	for _, k := range keys {
		b.Write(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: must(x509.MarshalPKIXPublicKey(k))}))
	}
	return b.String()
}

// RootKeysPEM is what hex.upstreamRootKeys of a remote of the repository holds, PublicKeyPEM what hex.upstreamPublicKey holds.
func (s *Signer) RootKeysPEM() string {
	return publicPEM(s.Roots[0].Public(), s.Roots[1].Public(), s.Roots[2].Public())
}

// PublicKeyPEM is the RSA key's public half, the repository's public_key.
func (s *Signer) PublicKeyPEM() string { return publicPEM(&s.RSA.PublicKey) }

// IntermediateList is the file keys/intermediate of a version that expires at the time given, signed by two root keys.
func (s *Signer) IntermediateList(version uint64, expires time.Time) []byte {
	l := &registry.IntermediateKeys{
		Version: version, ExpiresAt: expires.Unix(), IntermediateKeys: []registry.Key{must(registry.NewKey(s.Intermediate, registry.KeyActive))},
	}
	for _, r := range s.Roots {
		l.RootKeys = append(l.RootKeys, must(registry.NewKey(r, registry.KeyActive)))
	}
	return must(l.Build(s.Roots[:2]))
}

// SigningList is the file keys/signing of a version that expires at the time given, signed by the intermediate key.
func (s *Signer) SigningList(version uint64, expires time.Time) []byte {
	l := &registry.SigningKeys{
		Version: version, ExpiresAt: expires.Unix(), SigningKeys: []registry.Key{must(registry.NewKey(s.Signing, registry.KeyActive))},
		FreshnessKeys: []registry.Key{must(registry.NewKey(s.Freshness, registry.KeyActive))},
	}
	return must(l.Build([]crypto.Signer{s.Intermediate}))
}

// File is a registry file of a payload, signed by the signing key and the RSA key as hex.pm's are.
func (s *Signer) File(r registry.Resource, payload []byte) []byte {
	return must(registry.BuildSigned(r, payload, s.RSA, []crypto.Signer{s.Signing}))
}

// FreshnessOf is the x-hex-freshness header of a payload, current until the time given.
func (s *Signer) FreshnessOf(payload []byte, expires time.Time) string {
	return must(registry.BuildFreshness(registry.PayloadHash(payload), expires.Unix(), []crypto.Signer{s.Freshness}))
}

// ReleaseOf is the release of a tarball as a repository's Package lists it: both checksums, the dependencies with the repository hex.pm
// names, the time of the publish.
func ReleaseOf(file []byte, published time.Time) registry.Release {
	tb := must(tarball.Read(context.Background(), bytes.NewReader(file), tarball.DefaultLimits()))
	outer := sha256.Sum256(file)
	r := registry.Release{
		Version: tb.Metadata.Version, InnerChecksum: tb.InnerChecksum[:], OuterChecksum: outer[:],
		PublishedAt: &registry.Timestamp{Seconds: published.Unix(), Nanos: int32(published.Nanosecond())}, //nolint:gosec // G115: Nanosecond is below 10^9
	}
	for _, d := range tb.Metadata.Requirements {
		r.Dependencies = append(r.Dependencies, registry.Dependency{
			Package: d.Name, Requirement: d.Requirement, Optional: d.Optional, Repository: "hexpm",
		})
	}
	return r
}
