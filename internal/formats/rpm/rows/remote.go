package rows

import (
	"slices"
	"strings"
	"time"
)

// RemoteRoot is the snapshot of one root of a remote's upstream tree (formats/rpm.md R-RPM-016, R-RPM-017, Q-RPM-55): repomd.xml and its
// signature as the upstream sent them and as the remote serves them, what verified the pair, and the state of the rows parsed of it.
type RemoteRoot struct {
	Root string
	// RepoMD is repomd.xml; Signature its repomd.xml.asc, nil when the upstream serves none.
	RepoMD, Signature             []byte
	RepoMDSHA256, SignatureSHA256 [32]byte
	// KeysSHA256 is the SHA-256 of the rpm.upstreamKeys the pair was verified with, that of "" for none; SignedBy the fingerprint of the
	// key whose signature verified, "" without keys.
	KeysSHA256 [32]byte
	SignedBy   string
	// Revision is repomd.xml's revision; FetchedAt when the pair was fetched.
	Revision  string
	FetchedAt time.Time
	// MadeAt is when the upstream made the metadata, by what repomd.xml says of itself; zero when it names no time or one more than a day
	// after the fetch (Q-RPM-60590). A pair is stored with it; a read of the snapshot does not name it.
	MadeAt time.Time
	// ParsedSHA256 is the repomd.xml the rows were parsed of, zero before the first parse; Packages how many rows it wrote.
	ParsedSHA256 [32]byte
	Packages     int
	// RefusedAt and Refusal say since when and why no pair fetched after this one was taken; zero when none was refused.
	RefusedAt time.Time
	Refusal   Refusal
}

// Refusal is why a fetched pair of a root was not taken (R-RPM-017).
type Refusal struct {
	// Code is the refusal's code: rpm_upstream_signature_invalid, or upstream_error for a repomd.xml that is refused itself.
	Code string
	// Detail is its sentence.
	Detail string
	// Keys are the keys the refused signature names, each by its fingerprint, or by its key ID where the packet names no fingerprint; none
	// for a refusal that is not of the signature.
	Keys []string
}

// Set reports whether a pair was refused.
func (r Refusal) Set() bool { return r.Detail != "" }

// Equal reports whether two refusals say the same.
func (r Refusal) Equal(o Refusal) bool {
	return r.Code == o.Code && r.Detail == o.Detail && slices.Equal(r.Keys, o.Keys)
}

// WentBack says that an upstream serves older metadata of a root than it did before (R-RPM-017): Since is when the first of the older
// states was stored, Newest the time of the newest one taken before. The zero value is a root whose newest metadata are served.
type WentBack struct {
	Since, Newest time.Time
}

// Set reports whether the upstream went back.
func (w WentBack) Set() bool { return !w.Since.IsZero() }

// RootState is what a remote holds of a root, without its documents (api-and-ui.md R-API-090).
type RootState struct {
	Root     string
	Revision string
	// StoredAt is when the remote stored the pair it serves.
	StoredAt  time.Time
	RefusedAt time.Time
	Refusal   Refusal
	WentBack  WentBack
}

// Parsed reports whether the rows are of the stored repomd.xml.
func (r RemoteRoot) Parsed() bool { return r.ParsedSHA256 == r.RepoMDSHA256 }

// The bounds of a path of an RPM repository (Q-RPM-41): its bytes, and the directories above the file.
const (
	MaxPathBytes = 1024
	MaxDirs      = 16
)

// PathFits reports whether a path is within the bounds: no request can name another, and no row holds one.
func PathFits(p string) bool { return len(p) <= MaxPathBytes && strings.Count(p, "/") <= MaxDirs }

// RemotePackage is a row of a package a root's primary lists (R-RPM-016).
type RemotePackage struct {
	Root string
	// Path is the package's path below the repository: the root and the location href.
	Path            string
	Name, EVR, Arch string
	Size            int64
	// ChecksumType is "sha1", "sha256" or "sha512"; Checksum its bytes.
	ChecksumType string
	Checksum     []byte
}

// RootParsed says whether a root has a snapshot whose rows are parsed (R-RPM-018). Snapshot is false for a root the upstream does not
// serve, which counts as parsed; ParsedAt is the time its rows count for (rpm_remote_roots.parsed_at), zero for a root never parsed.
// Renewed says that the remote stores a later repomd.xml of which it has taken no snapshot yet, Serves that one of its rows lists
// the name asked about or that the parse left out a package of it (Q-RPM-9710).
type RootParsed struct {
	Root                              string
	Parsed, Snapshot, Renewed, Serves bool
	ParsedAt                          time.Time
}

// RootSignature is the stored repomd.xml.asc of a root of a remote (Q-UI-2379).
type RootSignature struct {
	Root      string
	Signature []byte
}
