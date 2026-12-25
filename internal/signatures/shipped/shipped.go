// Package shipped is the trust anchors Quader ships (signatures.md R-SIG-017, Q-SIG-4, Q-SIG-29): the public Sigstore root, the registry
// signing keys of registry.npmjs.org, the archive keyrings of Debian and Ubuntu, nuget.org's repository signing certificates and the roots
// of the timestamp authorities its countersignatures carry, the keys Alpine Linux signs its packages with, and the release keys Rocky Linux,
// AlmaLinux, CentOS Stream, openSUSE and SUSE sign their packages with. The release embeds each; the public Sigstore root and npm's keys are TUF
// targets of the public Sigstore TUF repository, read by `make shipped-anchors` and kept current online by the task
// signature-trust-root through [Refresh].
package shipped

import (
	"context"
	"net/http"
	"time"

	"github.com/guided-traffic/quader/internal/signatures/anchors"
)

// The keys of the shipped anchors (R-SIG-017).
const (
	KeySigstorePublic       = "sigstore-public"
	KeyNPMJS                = "npmjs"
	KeyDebianArchive        = "debian-archive"
	KeyUbuntuArchive        = "ubuntu-archive"
	KeyNuGetOrg             = "nuget-org"
	KeyNuGetOrgTimestamping = "nuget-org-timestamping"
	KeyAlpine               = "alpine-keys"
	KeyRocky                = "rocky-keys"
	KeyAlmaLinux            = "almalinux-keys"
	KeyCentOSStream         = "centos-stream-keys"
	KeyOpenSUSE             = "opensuse-keys"
	KeySUSE                 = "suse-keys"
)

// The TUF targets the release embeds and the task refreshes.
const (
	TargetTrustedRoot = "trusted_root.json"
	TargetNPMKeys     = "registry.npmjs.org/keys.json"
)

// Anchor is one shipped anchor: its key, title, kind, the preset of the well-known repository that names it ("" for sigstore-public),
// and its material as the release carries it.
type Anchor struct {
	Key      string
	Title    string
	Kind     string
	Preset   string
	Material anchors.Material
}

// Snapshot is the release's snapshot of the two TUF targets: their documents, the TUF repository's version they were read at and when, and
// the TUF metadata they were verified through.
type Snapshot struct {
	TrustedRoot []byte
	NPMKeys     []byte
	TUFVersion  int64
	BuiltAt     time.Time
	Metadata    Roles
}

// Anchors returns every shipped anchor with the release's material, in a stable order.
func Anchors() []Anchor { return anchorsOf() }

// Release returns the release's snapshot of the TUF targets.
func Release() Snapshot { return release() }

// NPMKeys converts npm's keys.json (the TUF target) or a registry's -/npm/v1/keys document (keyid, key, expires) to a public-key anchor's
// material: one entry per key, a key npm names for two uses once with the later expiry.
func NPMKeys(doc []byte) (*anchors.PublicKeyMaterial, error) { return npmKeys(doc) }

// RefreshOptions configure [Refresh].
type RefreshOptions struct {
	// URL is signatures.trust_root.url: the TUF repository (default https://tuf-repo-cdn.sigstore.dev), or a mirror of your own.
	URL string
	// Client fetches through the outbound client and its egress rules.
	Client *http.Client
	// Now is the clock of the TUF metadata's expiry; the zero time is the wall clock.
	Now time.Time
	// Root is the TUF root to start the chain from; nil is the public Sigstore TUF root sigstore-go embeds. The task passes the newest
	// root Quader knows ([NewestRoot]), a test the root of its own TUF repository (internal/signatures/shipped/tuftest).
	Root []byte
}

// Refreshed is what one refresh read: the two targets, verified through the chain of TUF metadata from the root it started at, the
// TUF snapshot's version, and the metadata the next refresh is held to ([NewestRoot], [Floors]).
type Refreshed struct {
	TrustedRoot []byte
	NPMKeys     []byte
	TUFVersion  int64
	// Root is the newest TUF root the chain verified, Snapshot the snapshot of TUFVersion, Targets the targets metadata, NPMRole the delegated role that signs npm's keys (empty
	// in a repository whose targets metadata lists them itself).
	Root, Snapshot, Targets, NPMRole Metadata
}

// Refresh fetches the TUF metadata from o.URL, verifies the chain from o.Root with go-tuf's updater (the one sigstore-go's TUF client
// wraps; driven directly for its reference time o.Now), and returns the two targets and the metadata that signs them. It writes nothing to
// disk. A target not signed by the chain, or a signed target that does not parse, is an error, and the caller keeps what it had.
func Refresh(ctx context.Context, o RefreshOptions) (Refreshed, error) { return refresh(ctx, o) }
