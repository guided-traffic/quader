package rows

import "time"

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
	// ParsedSHA256 is the repomd.xml the rows were parsed of, zero before the first parse; Packages how many rows it wrote.
	ParsedSHA256 [32]byte
	Packages     int
	// RefusedAt and Refusal say why the last pair fetched after this one was not taken; zero and "" when none was refused.
	RefusedAt time.Time
	Refusal   string
}

// Parsed reports whether the rows are of the stored repomd.xml.
func (r RemoteRoot) Parsed() bool { return r.ParsedSHA256 == r.RepoMDSHA256 }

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

// RootParsed says whether a root has a snapshot whose rows are parsed (R-RPM-018).
type RootParsed struct {
	Root   string
	Parsed bool
}

// RootSignature is the stored repomd.xml.asc of a root of a remote (Q-UI-2379).
type RootSignature struct {
	Root      string
	Signature []byte
}
