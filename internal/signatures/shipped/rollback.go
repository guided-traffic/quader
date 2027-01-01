package shipped

import (
	"cmp"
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
	MetadataRoot     = "tuf/root.json"
	MetadataSnapshot = "tuf/snapshot.json"
	MetadataTargets  = "tuf/targets.json"
	MetadataNPMRole  = "tuf/registry.npmjs.org.json"
)

// roleNPM is the delegated role of the public Sigstore TUF repository that signs npm's keys.
const roleNPM = "registry.npmjs.org"

// RoleSnapshot is the role whose version orders the documents in use.
const RoleSnapshot = metadata.SNAPSHOT

// maxMetadata bounds the metadata of a role that is kept: the store's bound of a document.
const maxMetadata = 1 << 20

// Metadata is a verified TUF role's metadata as the repository served it, and its version.
type Metadata struct {
	Document []byte
	Version  int64
}

// Roles are the metadata of the TUF roles one refresh verified, one release embeds or the store keeps. The zero of a role is one nobody
// read yet, or one the targets do not delegate to.
type Roles struct {
	Root, Snapshot, Targets, NPMRole Metadata
}

// Versions are the versions of the roles a refresh may not turn back.
func (r Roles) Versions() Versions {
	return Versions{Snapshot: r.Snapshot.Version, Targets: r.Targets.Version, NPMRole: r.NPMRole.Version}
}

// ByName are the roles by the names the store keeps them under.
func (r Roles) ByName() map[string]Metadata {
	return map[string]Metadata{MetadataRoot: r.Root, MetadataSnapshot: r.Snapshot, MetadataTargets: r.Targets, MetadataNPMRole: r.NPMRole}
}

// Versions are the versions of the TUF roles a refresh may not turn back. The zero is a role nobody read yet, or one the targets no
// longer delegate to.
type Versions struct {
	Snapshot, Targets, NPMRole int64
}

// Roles are the metadata the refresh verified.
func (r Refreshed) Roles() Roles {
	return Roles{Root: r.Root, Snapshot: r.Snapshot, Targets: r.Targets, NPMRole: r.NPMRole}
}

// Versions are the versions the refresh verified.
func (r Refreshed) Versions() Versions {
	return Versions{Snapshot: r.TUFVersion, Targets: r.Targets.Version, NPMRole: r.NPMRole.Version}
}

// RollbackError refuses a refresh that verified an older version of a role than Quader verified before or than the release ships, or that
// has not reached what the public root is held for since a restore (R-SIG-041).
type RollbackError struct {
	Role       string
	Got, Floor int64
	// Shipped reports that the release's version is the one the refresh went behind.
	Shipped bool
	// Held reports that Floor is the snapshot's version the public root is held for since a restore. With Got not below it, the refresh did
	// not show the change of keys the held version comes after.
	Held bool
}

func (e *RollbackError) Error() string {
	switch {
	case e.Held && e.Got >= e.Floor:
		return fmt.Sprintf("the update repository still serves metadata of before a change of its keys, "+
			"and the public root is held since a restore for a version of after it (%d)", e.Floor)
	case e.Held:
		return fmt.Sprintf("the update repository served older metadata (%s version %d) than the public root is held for since a restore (%d)",
			e.Role, e.Got, e.Floor)
	}
	than := "than Quader verified before"
	if e.Shipped {
		than = "than this release of Quader ships"
	}
	return fmt.Sprintf("the update repository served older metadata (%s version %d) %s (%d)", e.Role, e.Got, than, e.Floor)
}

// LetGo is a version that no longer holds a refresh back: its document does not verify any more, and the refresh verified a lower one.
type LetGo struct {
	Role    string `json:"role"`
	Version int64  `json:"version"`
	// Shipped reports that the version is the release's, not a kept one.
	Shipped bool `json:"-"`
}

// Floors are the versions below which a refresh that verified newest may not go: those of the kept documents and of the release's, each
// only while its document still verifies, by its signatures and their threshold and not by its expiry, under the metadata that delegates
// to its role now: the newest root for the snapshot and the targets, the refreshed targets metadata for npm's role (R-SIG-017). It is the
// question go-tuf asks its own cache on disk, which Quader does not use. A version that no longer counts is 0, and letGo lists those above
// what the refresh verified. Only metadata that reads can say that a key was replaced: a document that does not read keeps its version, and
// under a root that does not, every version counts.
func Floors(kept, release, newest Roles) (keptFloor, releaseFloor Versions, letGo []LetGo) {
	keptFloor, releaseFloor = kept.Versions(), release.Versions()
	// Another refresh may have kept a newer root since this one read the kept root to start from.
	root := newest.Root.Document
	if versionOf(kept.Root.Document) > versionOf(root) {
		root = kept.Root.Document
	}
	check := func(by delegator, role string, m Metadata, floor *int64, got int64, ships bool) {
		if m.Version == 0 || stands(by, role, m.Document) {
			return
		}
		*floor = 0
		if m.Version > got {
			letGo = append(letGo, LetGo{Role: role, Version: m.Version, Shipped: ships})
		}
	}
	byRoot := rootDelegator(root)
	check(byRoot, metadata.SNAPSHOT, kept.Snapshot, &keptFloor.Snapshot, newest.Snapshot.Version, false)
	check(byRoot, metadata.SNAPSHOT, release.Snapshot, &releaseFloor.Snapshot, newest.Snapshot.Version, true)
	check(byRoot, metadata.TARGETS, kept.Targets, &keptFloor.Targets, newest.Targets.Version, false)
	check(byRoot, metadata.TARGETS, release.Targets, &releaseFloor.Targets, newest.Targets.Version, true)
	if newest.NPMRole.Version > 0 {
		byTargets := targetsDelegator(newest.Targets.Document)
		check(byTargets, roleNPM, kept.NPMRole, &keptFloor.NPMRole, newest.NPMRole.Version, false)
		check(byTargets, roleNPM, release.NPMRole, &releaseFloor.NPMRole, newest.NPMRole.Version, true)
	}
	return keptFloor, releaseFloor, letGo
}

// Compare orders the release's documents and stored ones that were read at the snapshot version stored, whose metadata is kept: positive
// when the release's are to be used, negative when the stored ones are, 0 when they are of the same version. The higher snapshot version
// counts as long as both snapshots or neither verify under the newest root known. When one alone does, it is the one that counts, except
// that a release never turns back a role whose kept document verifies (R-SIG-017).
func (s Snapshot) Compare(kept Roles, stored int64) int {
	byNumber := cmp.Compare(s.TUFVersion, stored)
	if kept.Snapshot.Version == 0 || s.Metadata.Snapshot.Version == 0 {
		return byNumber
	}
	root := rootDelegator(NewestRoot(kept.Root.Document))
	keeps, ships := stands(root, metadata.SNAPSHOT, kept.Snapshot.Document), stands(root, metadata.SNAPSHOT, s.Metadata.Snapshot.Document)
	switch {
	case keeps == ships:
		return byNumber
	case ships:
		if floor, _ := s.Floors(kept); CheckRollback(floor, Versions{}, s.Metadata.Versions()) == nil {
			return 1
		}
	}
	return -1
}

// Floors are the versions of the kept documents that still verify when the release's documents take their place, and those let go whose
// version is above the release's.
func (s Snapshot) Floors(kept Roles) (Versions, []LetGo) {
	newest := s.Metadata
	newest.Root = Metadata{Document: NewestRoot(kept.Root.Document)}
	floor, _, letGo := Floors(kept, Roles{}, newest)
	return floor, letGo
}

// delegator is TUF metadata that names the keys of other roles: a root, or targets metadata with delegations.
type delegator interface {
	VerifyDelegate(role string, delegated any) error
}

// rootDelegator and targetsDelegator read a delegator; nil for a document that does not read.
func rootDelegator(doc []byte) delegator {
	if m, err := metadata.Root().FromBytes(doc); err == nil {
		return m
	}
	return nil
}

func targetsDelegator(doc []byte) delegator {
	if m, err := metadata.Targets().FromBytes(doc); err == nil {
		return m
	}
	return nil
}

// stands reports whether a role's document carries the signatures its delegator asks for. What cannot be asked fails towards the
// protection: a document that does not read stands, and so does every one without a delegator that reads.
func stands(by delegator, role string, doc []byte) bool {
	if by == nil {
		return true
	}
	if role == metadata.SNAPSHOT {
		m, err := metadata.Snapshot().FromBytes(doc)
		return err != nil || by.VerifyDelegate(role, m) == nil
	}
	m, err := metadata.Targets().FromBytes(doc)
	return err != nil || by.VerifyDelegate(role, m) == nil
}

// CheckRollback refuses versions below the higher of what was verified before (kept) and what the release ships, as [Floors] answers them:
// TUF's rule that a client never goes back, which go-tuf holds only against metadata it keeps on disk (R-SIG-017). An equal version passes,
// and so does npm's role when the targets, themselves not older, no longer delegate to it.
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
func ReleaseVersions() Versions { return shippedRoles().Versions() }

// shippedRoles is the TUF metadata the release embeds, the newest of each role.
func shippedRoles() Roles {
	return Roles{
		Root:     shippedMetadata(metadata.ROOT),
		Snapshot: shippedMetadata(metadata.SNAPSHOT),
		Targets:  shippedMetadata(metadata.TARGETS),
		NPMRole:  shippedMetadata(roleNPM),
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

// SnapshotRoot answers the version of the newest root known beside the kept one ([NewestRoot]), and whether snapshot carries the signatures
// that root asks for. Unlike a floor, a document that does not read verifies nothing.
func SnapshotRoot(kept, snapshot []byte) (version int64, verified bool) {
	root := NewestRoot(kept)
	by := rootDelegator(root)
	m, err := metadata.Snapshot().FromBytes(snapshot)
	return versionOf(root), err == nil && by != nil && by.VerifyDelegate(metadata.SNAPSHOT, m) == nil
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
