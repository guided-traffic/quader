// Package rows holds the values that cross the data port of the apk format (Q-ARCH-193): the row of a package file a local repository
// took (formats/alpine.md R-APK-013) and the event of a publish. It is a leaf: the standard library only, so that internal/formatdata/apk
// and the format share the types without importing each other.
package rows

import "time"

// The generations of a package file (R-APK-003, R-APK-004).
const (
	FormatV2 = "v2"
	FormatV3 = "v3"
)

// The states of a row: live, or with its file in the trash can (R-APK-014). A file removed for good takes its row with it.
const (
	StateLive    = "live"
	StateTrashed = "trashed"
)

// Package is a row of apk_packages: one package file of an architecture directory (R-APK-002, R-APK-003, R-APK-004). What an index
// lists of the package comes from here and never from the file (R-APK-009).
type Package struct {
	ItemID, RepoID int64
	// Path is the file's path in the repository, `<path>/<arch>/<name>-<version>.apk`; Dir its directory `<path>/<arch>`, the unit of
	// an index build (R-APK-009), and Arch the directory's architecture, the last segment of Dir.
	Path, Dir, Arch string
	Name, Version   string
	// PackageArch is the package's own architecture: Arch or noarch (R-APK-013).
	PackageArch string
	// Format is FormatV2 or FormatV3.
	Format string
	// Identity is what an index names the package by: the 20-byte SHA-1 of a v2 package's control member, the 32-byte SHA-256 of a v3
	// package's ADB block. DataHash is a v2 package's datahash, nil for a v3 one.
	Identity, DataHash []byte
	// SHA256 is the file's digest, by which a second upload of the name and version to the directory is told apart (Q-APK-10).
	SHA256 [32]byte
	// Size is the file's size, InstalledSize what the package declares it installs.
	Size, InstalledSize int64
	Description         string
	URL                 string
	License             string
	Origin              string
	Maintainer          string
	Commit              string
	BuildTime           int64
	ProviderPriority    int64
	// The relations in apk's text form, `[!]<name>[<op><version>]`, as an index writes them.
	Depends, Provides, InstallIf, Replaces []string
	// Signatures are the package's own signatures as the file carries them (R-APK-024): a v2 package's members, a v3 package's blocks.
	Signatures []Signature
	State      string
	// Takes is what the package takes of its directory's indexes; the zero value for a package a remote fetched, whose indexes are its
	// upstream's.
	Takes Entries
}

// Identity names a stored package of a directory by what an index names it by: its name, its version and Package.Identity.
type Identity struct {
	Name, Version string
	Identity      []byte
}

// Entries is what packages take of the two indexes of their directory (R-APK-009): their entries' bytes in each, and what reading each
// builds beside them. A directory's row keeps the sum of its live packages'.
type Entries struct {
	Packages           int64
	V2Bytes, V2Decoded int64
	V3Bytes, V3Decoded int64
}

// Add is e and o together.
func (e Entries) Add(o Entries) Entries {
	return Entries{
		Packages: e.Packages + o.Packages, V2Bytes: e.V2Bytes + o.V2Bytes, V2Decoded: e.V2Decoded + o.V2Decoded,
		V3Bytes: e.V3Bytes + o.V3Bytes, V3Decoded: e.V3Decoded + o.V3Decoded,
	}
}

// Signature is one signature a package file carries: a v2 member's type (RSA, RSA256, RSA512, DSA) and the key file name it names, or
// a v3 block's type "ADB" and the key id in hexadecimal.
type Signature struct {
	Type string `json:"type"`
	Key  string `json:"key"`
}

// Published is the event package.published of a publish (R-APK-013).
type Published struct {
	RepoKey string
	Name    string
	Version string
	Path    string
	SHA256  [32]byte
	Size    int64
	Actor   string
	// Claim is the outcome of the name's auto claim, "" when the publish is not the name's first version.
	Claim string
	// ShadowUndetermined says that the shadowing check of the first version could not determine its answer; Shadowed are the pairs of a
	// virtual repository and its remote member whose package the publish shadows (R-REPO-048).
	ShadowUndetermined bool
	Shadowed           []ShadowPair
}

// ShadowPair names a virtual repository and its remote member, both "<project>/<key>".
type ShadowPair struct{ Virtual, Remote string }

// Dir is an architecture directory of a local repository as the unit of its index build (R-APK-009): the sequences every format's units
// carry (repositories-and-proxy.md R-REPO-081), the state of its last build and the fingerprints of the keys that signed the published
// pair of indexes.
type Dir struct {
	Dir                             string
	ChangeSeq, BuiltSeq, Generation int64
	// PublishedAt is the time the published pair carries as its modified_at; nil before the first build.
	PublishedAt *time.Time
	State       string
	Reason      string
	SignedBy    []string
	// Packages counts the live packages of the directory, what its index lists (Q-REPO-673).
	Packages int64
}

// KeyFile is a public key a client fetches from -/keys/ (R-APK-011): its file name and the PEM SubjectPublicKeyInfo.
type KeyFile struct {
	Name   string
	Public string
}

// RemoteIndex is a row of apk_remote_indexes: an upstream index a remote stored (formats/alpine.md R-APK-015), its architecture
// directory, the SHA-256 of the stored bytes and the SHA-256 of the apk.upstreamKeys that verified them (R-APK-016).
type RemoteIndex struct {
	Path, Dir  string
	DocSHA256  [32]byte
	KeysSHA256 [32]byte
}

// RemoteEntry is a row of apk_remote_entries: a package an upstream index lists, by its directory, name and version, with the identity
// the index names for it (the 20-byte SHA-1 of a v2 package, the 32-byte SHA-256 of a v3 one), the size of its file and its origin, ""
// for none (what the check of a remote miss keys it by, R-APK-023).
type RemoteEntry struct {
	IndexPath, Dir string
	Name, Version  string
	PackageArch    string
	Identity       []byte
	Size           int64
	Origin         string
}
