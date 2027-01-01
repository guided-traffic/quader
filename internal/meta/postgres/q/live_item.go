package q

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// This file is written by hand: GetLiveItem and GetLiveItems call the function live_item (migrations 00280 and 00282), whose statements' plans a
// server connection keeps (architecture.md R-ARCH-027, ADR-604, ADR-614), and sqlc reads no column of a function that returns a
// table. The columns below are the function's, in its order; a change of the function's columns changes them here in the same change.

// getLiveItem keeps the sqlc name comment, which the statement metrics and the statement budgets name it by.
const getLiveItem = `-- name: GetLiveItem :many
SELECT * FROM live_item($1::bigint, $2::text, $3::boolean, $4::boolean, $5::text, $6::text, $7::text, $8::boolean, $9::text)`

// getLiveItems is getLiveItem for many paths of one repository, each with the key of its facts: one statement whatever their number.
const getLiveItems = `-- name: GetLiveItems :many
SELECT l.*
  FROM unnest($2::text[], $5::text[], $6::text[], $7::text[]) AS k(path, facts_kind, facts_package, facts_version)
 CROSS JOIN LATERAL live_item($1::bigint, k.path, $3::boolean, $4::boolean, k.facts_kind, k.facts_package, k.facts_version, $8::boolean, $9::text) AS l`

// GetLiveItemsParams are the parameters of GetLiveItems: FactsKinds, FactsPackages and FactsVersions hold one value for each of Paths.
type GetLiveItemsParams struct {
	RepoID         int64
	Paths          []string
	Enforce        bool
	BlockMalicious bool
	FactsKinds     []string
	FactsPackages  []string
	FactsVersions  []string
	EntryProbe     bool
	EntryVariant   string
}

// GetLiveItemParams are the parameters of live_item, in its order.
type GetLiveItemParams struct {
	RepoID         int64
	Path           string
	Enforce        bool
	BlockMalicious bool
	FactsKind      string
	FactsPackage   string
	FactsVersion   string
	EntryProbe     bool
	EntryVariant   string
}

// GetLiveItemRow is a row of live_item.
type GetLiveItemRow struct {
	ID                        int64
	RepoID                    int64
	Path                      string
	ParentPath                string
	Kind                      string
	BlobSha256                []byte
	Size                      pgtype.Int8
	MediaType                 pgtype.Text
	DeclaredSha256            []byte
	DeclaredSha512            []byte
	DeclaredSha1              []byte
	DeclaredMd5               []byte
	ExplicitFolder            bool
	Generated                 bool
	UpstreamUrl               pgtype.Text
	UpstreamPublic            bool
	CreatedAt                 pgtype.Timestamptz
	ModifiedAt                pgtype.Timestamptz
	UpdatedAt                 pgtype.Timestamptz
	CreatedByName             string
	ModifiedByName            string
	BlobSha1                  []byte
	BlobMd5                   []byte
	BlobSha512                []byte
	ContentStatus             pgtype.Text
	VersionID                 int64
	BlockFindingID            string
	BlockAdvisoryID           string
	BlockKind                 string
	BlockStatus               string
	FactKind                  string
	FactTombstoned            bool
	FactOciManifest           bool
	FactDebRemoteKnown        bool
	FactDebRemoteSha256       []byte
	FactDebRemoteSize         int64
	FactDebRemotePackage      string
	FactDebRemoteVersion      string
	FactRpmRemoteListed       bool
	FactRpmRemoteChecksumType string
	FactRpmRemoteChecksum     []byte
	FactRpmRemotePackage      string
	FactRpmRemoteVersion      string
	FactNugetStored           bool
	FactNugetListed           bool
	FactNpmKnown              bool
	FactNpmListed             bool
	FactNpmIntegrity          string
	FactNpmShasum             string
	FactNpmDocStored          bool
	FactNpmDocCurrent         bool
	FactNpmGoneUs             int64
	FactNpmRefuseRemoved      bool
	EntryStored               bool
	MalwareKnown              bool
	MalwareState              string
	MalwareReason             string
	MalwareSignature          string
	MalwarePart               string
	MalwareExceededLimit      string
	MalwareLimits             string
	MalwareDbVersion          string
	MalwareDbBuiltAt          pgtype.Timestamptz
	MalwareScannedAt          pgtype.Timestamptz
	MalwareFirstFoundAt       pgtype.Timestamptz
	MalwareDue                bool
	MalwareCreatedAt          pgtype.Timestamptz
	MalwareScanner            string
	MalwareEngineVersion      string
	MalwareScannerInstance    string
	MalwareModelCheck         string
	MalwareModelFormat        string
	MalwareModelFinding       string
	MalwareModelImports       []string
	MalwareModelByName        string
	MalwareRankBase           pgtype.Timestamptz
	MalwareDownloadsSince     int64
	MalwareRequested          string
	MalwareEngineBehind       bool
	MalwareReleased           bool
	MalwareReleaseReason      string
	MalwareReleaseState       string
	MalwareReleasedBy         string
	MalwareReleasedByName     string
	MalwareReleasedAt         pgtype.Timestamptz
	BlobCopies                string
}

// GetLiveItem is the item lookup of every download route (live_item).
func (q *Queries) GetLiveItem(ctx context.Context, arg GetLiveItemParams) ([]GetLiveItemRow, error) {
	rows, err := q.db.Query(ctx, getLiveItem,
		arg.RepoID,
		arg.Path,
		arg.Enforce,
		arg.BlockMalicious,
		arg.FactsKind,
		arg.FactsPackage,
		arg.FactsVersion,
		arg.EntryProbe,
		arg.EntryVariant,
	)
	if err != nil {
		return nil, err
	}
	return liveItemRows(rows)
}

// GetLiveItems is GetLiveItem for many paths: the rows of those that hold an item, in no order.
func (q *Queries) GetLiveItems(ctx context.Context, arg GetLiveItemsParams) ([]GetLiveItemRow, error) {
	rows, err := q.db.Query(ctx, getLiveItems,
		arg.RepoID,
		arg.Paths,
		arg.Enforce,
		arg.BlockMalicious,
		arg.FactsKinds,
		arg.FactsPackages,
		arg.FactsVersions,
		arg.EntryProbe,
		arg.EntryVariant,
	)
	if err != nil {
		return nil, err
	}
	return liveItemRows(rows)
}

// liveItemRows reads the rows of live_item.
func liveItemRows(rows pgx.Rows) ([]GetLiveItemRow, error) {
	defer rows.Close()
	items := []GetLiveItemRow{}
	for rows.Next() {
		var i GetLiveItemRow
		if err := rows.Scan(
			&i.ID,
			&i.RepoID,
			&i.Path,
			&i.ParentPath,
			&i.Kind,
			&i.BlobSha256,
			&i.Size,
			&i.MediaType,
			&i.DeclaredSha256,
			&i.DeclaredSha512,
			&i.DeclaredSha1,
			&i.DeclaredMd5,
			&i.ExplicitFolder,
			&i.Generated,
			&i.UpstreamUrl,
			&i.UpstreamPublic,
			&i.CreatedAt,
			&i.ModifiedAt,
			&i.UpdatedAt,
			&i.CreatedByName,
			&i.ModifiedByName,
			&i.BlobSha1,
			&i.BlobMd5,
			&i.BlobSha512,
			&i.ContentStatus,
			&i.VersionID,
			&i.BlockFindingID,
			&i.BlockAdvisoryID,
			&i.BlockKind,
			&i.BlockStatus,
			&i.FactKind,
			&i.FactTombstoned,
			&i.FactOciManifest,
			&i.FactDebRemoteKnown,
			&i.FactDebRemoteSha256,
			&i.FactDebRemoteSize,
			&i.FactDebRemotePackage,
			&i.FactDebRemoteVersion,
			&i.FactRpmRemoteListed,
			&i.FactRpmRemoteChecksumType,
			&i.FactRpmRemoteChecksum,
			&i.FactRpmRemotePackage,
			&i.FactRpmRemoteVersion,
			&i.FactNugetStored,
			&i.FactNugetListed,
			&i.FactNpmKnown,
			&i.FactNpmListed,
			&i.FactNpmIntegrity,
			&i.FactNpmShasum,
			&i.FactNpmDocStored,
			&i.FactNpmDocCurrent,
			&i.FactNpmGoneUs,
			&i.FactNpmRefuseRemoved,
			&i.EntryStored,
			&i.MalwareKnown,
			&i.MalwareState,
			&i.MalwareReason,
			&i.MalwareSignature,
			&i.MalwarePart,
			&i.MalwareExceededLimit,
			&i.MalwareLimits,
			&i.MalwareDbVersion,
			&i.MalwareDbBuiltAt,
			&i.MalwareScannedAt,
			&i.MalwareFirstFoundAt,
			&i.MalwareDue,
			&i.MalwareCreatedAt,
			&i.MalwareScanner,
			&i.MalwareEngineVersion,
			&i.MalwareScannerInstance,
			&i.MalwareModelCheck,
			&i.MalwareModelFormat,
			&i.MalwareModelFinding,
			&i.MalwareModelImports,
			&i.MalwareModelByName,
			&i.MalwareRankBase,
			&i.MalwareDownloadsSince,
			&i.MalwareRequested,
			&i.MalwareEngineBehind,
			&i.MalwareReleased,
			&i.MalwareReleaseReason,
			&i.MalwareReleaseState,
			&i.MalwareReleasedBy,
			&i.MalwareReleasedByName,
			&i.MalwareReleasedAt,
			&i.BlobCopies,
		); err != nil {
			return nil, err
		}
		items = append(items, i)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}
