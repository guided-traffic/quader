package rows

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"slices"
)

// The re-parse of the reindex (formats/nuget.md R-NUGET-025, Q-NUGET-182): the format reads a stored .nupkg as the ingestion reads a
// push ([PackageReader]), the data port compares what it read with the stored row ([Reparse]) and writes what differs. The reading is
// the format's, so a fix of the parser reaches the push and the reindex at once; the comparison is here, beside the values it compares,
// so both sides of the port see the one rule.

// PackageFacts is what a stored .nupkg says when it is read as the ingestion reads a push (R-NUGET-005): its identity and every value of
// nuget_version the parser fills. Metadata is the JSON object of nuget_version.metadata without the members that are not of the package
// (the deprecation of R-NUGET-036); the five texts are the parts of search_doc besides the ID.
type PackageFacts struct {
	LowerID, DeclaredID, OriginalVersion, LowerVersion string
	SortKey                                            []byte
	IsPrerelease, IsSemver2                            bool
	// PackageTypes are the lowercased package type names, never empty.
	PackageTypes                               []string
	Metadata                                   []byte
	Title, Tags, Authors, Summary, Description string
}

// ErrRefused marks a stored package the reader refuses today: an archive or a .nuspec its rules no longer accept. The reindex leaves
// such a version as it is stored and counts it; it is a finding of the repository, not a failure of the job.
var ErrRefused = errors.New("the stored package is refused by the reader")

// PackageReader reads a stored .nupkg for the reindex, with ranged reads of its end record, its central directory and its .nuspec; it
// never reads the whole package. The format implements it with the reader of the ingestion and the replica's archive bounds. A refusal
// of the package wraps [ErrRefused]; any other error (the object store failed, the context ended) is the job's to retry.
type PackageReader interface {
	ReadPackage(ctx context.Context, ra io.ReaderAt, size int64) (PackageFacts, error)
}

// StoredVersion is the nuget_version row of a live version as the reindex finds it: its identity (the package name and the URL form of
// the version, which name its stored files and do not change) and the values a re-parse may rewrite.
type StoredVersion struct {
	LowerID, LowerVersion, DeclaredID, OriginalVersion string
	SortKey                                            []byte
	IsPrerelease, IsSemver2                            bool
	PackageTypes                                       []string
	Metadata                                           []byte
}

// Rewrite is what the reindex writes of a version whose re-parse differs from its row: the facts read, and the names of the columns that
// differ, in a fixed order.
type Rewrite struct {
	Facts   PackageFacts
	Changed []string
}

// errMoved is the refusal of a package that reads as another version than the one it is stored as.
var errMoved = errors.New("the package reads as another ID or version than it is stored as")

// notOfPackage is the member of nuget_version.metadata that the .nuspec does not hold: a re-parse neither compares nor writes it.
const notOfPackage = "deprecation"

// Reparse compares the stored row of a version with what its package says now. It answers the rewrite and whether anything differs;
// a package whose identity is no longer the row's (its lowercased ID or the URL form of its version) answers an error that wraps
// [ErrRefused], because its stored files are named by that identity and a rewrite in place would serve them under another one. The
// metadata is compared as JSON values, so the key order and the spacing PostgreSQL gives a jsonb do not count, and the members of
// notOfPackage is left out on both sides.
func Reparse(stored StoredVersion, facts PackageFacts) (Rewrite, bool, error) {
	if facts.LowerID != stored.LowerID || facts.LowerVersion != stored.LowerVersion {
		return Rewrite{}, false, errors.Join(ErrRefused, errMoved)
	}
	sameMeta, err := sameMetadata(stored.Metadata, facts.Metadata)
	if err != nil {
		return Rewrite{}, false, err
	}
	out := Rewrite{Facts: facts}
	for _, c := range []struct {
		name string
		same bool
	}{
		{"declared_id", stored.DeclaredID == facts.DeclaredID},
		{"original_version", stored.OriginalVersion == facts.OriginalVersion},
		{"sort_key", bytes.Equal(stored.SortKey, facts.SortKey)},
		{"is_prerelease", stored.IsPrerelease == facts.IsPrerelease},
		{"is_semver2", stored.IsSemver2 == facts.IsSemver2},
		{"package_types", slices.Equal(stored.PackageTypes, facts.PackageTypes)},
		{"metadata", sameMeta},
	} {
		if !c.same {
			out.Changed = append(out.Changed, c.name)
		}
	}
	return out, len(out.Changed) > 0, nil
}

// sameMetadata compares two metadata objects as JSON values without the member notOfPackage.
func sameMetadata(stored, read []byte) (bool, error) {
	a, err := packageMembers(stored)
	if err != nil {
		// A stored value that is no JSON object differs from any package's.
		return false, nil //nolint:nilerr // an unreadable row is one the rewrite repairs
	}
	b, err := packageMembers(read)
	if err != nil {
		return false, err
	}
	return reflect.DeepEqual(a, b), nil
}

func packageMembers(raw []byte) (map[string]any, error) {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errors.New("the metadata is not a JSON object")
	}
	delete(m, notOfPackage)
	return m, nil
}
