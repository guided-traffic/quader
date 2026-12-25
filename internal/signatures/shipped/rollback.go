package shipped

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/sigstore/sigstore-go/pkg/tuf"
	"github.com/theupdateframework/go-tuf/v2/metadata"
)

// The TUF metadata a refresh keeps for the next one, by the names the store gives them beside the targets (R-SIG-017).
const (
	MetadataRoot    = "tuf/root.json"
	MetadataTargets = "tuf/targets.json"
	MetadataNPMRole = "tuf/registry.npmjs.org.json"
)

// roleNPM is the delegated role of the public Sigstore TUF repository that signs npm's keys.
const roleNPM = "registry.npmjs.org"

// maxMetadata bounds the metadata of a role that is kept: the store's bound of a document.
const maxMetadata = 1 << 20

// Metadata is a verified TUF role's metadata as the repository served it, and its version.
type Metadata struct {
	Document []byte
	Version  int64
}

// Versions are the versions of the TUF roles a refresh may not turn back. The zero is a role nobody read yet, or one the targets no
// longer delegate to.
type Versions struct {
	Snapshot, Targets, NPMRole int64
}

// Versions are the versions the refresh verified.
func (r Refreshed) Versions() Versions {
	return Versions{Snapshot: r.TUFVersion, Targets: r.Targets.Version, NPMRole: r.NPMRole.Version}
}

// RollbackError refuses a refresh that verified an older version of a role than Quader verified before or than the release ships.
type RollbackError struct {
	Role       string
	Got, Floor int64
	// Shipped reports that the release's version is the one the refresh went behind.
	Shipped bool
}

func (e *RollbackError) Error() string {
	than := "than Quader verified before"
	if e.Shipped {
		than = "than this release of Quader ships"
	}
	return fmt.Sprintf("the update repository served older metadata (%s version %d) %s (%d)", e.Role, e.Got, than, e.Floor)
}

// CheckRollback refuses versions below the higher of what was verified before (kept) and what the release ships: TUF's rule that a client
// never goes back, which go-tuf holds only against metadata it keeps on disk (R-SIG-017). An equal version passes, and so does npm's role
// when the targets, themselves not older, no longer delegate to it.
func CheckRollback(kept, release, got Versions) error {
	for _, r := range []struct {
		role               string
		kept, release, got int64
	}{
		{metadata.SNAPSHOT, kept.Snapshot, release.Snapshot, got.Snapshot},
		{metadata.TARGETS, kept.Targets, release.Targets, got.Targets},
		{roleNPM, kept.NPMRole, release.NPMRole, got.NPMRole},
	} {
		if r.role == roleNPM && r.got == 0 {
			continue
		}
		if floor := max(r.kept, r.release); r.got < floor {
			return &RollbackError{Role: r.role, Got: r.got, Floor: floor, Shipped: r.release > r.kept}
		}
	}
	return nil
}

// ReleaseVersions are the versions of the TUF metadata the release embeds, read from the metadata.
func ReleaseVersions() Versions {
	return Versions{
		Snapshot: shippedMetadata(metadata.SNAPSHOT).Version,
		Targets:  shippedMetadata(metadata.TARGETS).Version,
		NPMRole:  shippedMetadata(roleNPM).Version,
	}
}

// NewestRoot is the TUF root a refresh starts its chain from: the newest by version of the root the last refresh verified (nil when none
// is kept), the release's newest shipped root and the one sigstore-go embeds.
func NewestRoot(kept []byte) []byte {
	newest := tuf.DefaultRoot()
	for _, doc := range [][]byte{shippedMetadata(metadata.ROOT).Document, kept} {
		if versionOf(doc) > versionOf(newest) {
			newest = doc
		}
	}
	return newest
}

// shippedMetadata is the newest metadata of a role in data/tuf, whose files are named <version>.<role>.json.
func shippedMetadata(role string) Metadata {
	entries, err := fs.ReadDir(data, dataTUF)
	if err != nil {
		return Metadata{}
	}
	var out Metadata
	for _, e := range entries {
		if !strings.HasSuffix("."+e.Name(), "."+role+".json") {
			continue
		}
		doc := readData(path.Join(dataTUF, e.Name()))
		if v := versionOf(doc); v > out.Version {
			out = Metadata{Document: doc, Version: v}
		}
	}
	return out
}

// versionOf is the version a TUF metadata document states; 0 for one that does not read.
func versionOf(doc []byte) int64 {
	var m struct {
		Signed struct {
			Version int64 `json:"version"`
		} `json:"signed"`
	}
	if json.Unmarshal(doc, &m) != nil {
		return 0
	}
	return m.Signed.Version
}
