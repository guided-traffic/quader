package nuget

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The reads of the package view (R-API-029, R-EP-016, Q-NUGET-48): what the screens show of a
// NuGet version beyond the generic rows, and the two searches that need the metadata. The
// statements are in internal/meta/postgres/queries/nuget_view.sql.

// maxReadme is the size of a README the view reads: R-NUGET-024's bound for the file.
const maxReadme = 1 << 20

// BlobReader gives ranged reads over the content of a stored blob. The composition root
// binds it to the blob store; the view uses it to open the .nupkg of a version.
type BlobReader interface {
	// ReaderAt returns a reader over the blob with the SHA-256 digest, size bytes long. Each
	// ReadAt is one ranged read of the object store; ctx bounds all of them.
	ReaderAt(ctx context.Context, sha256 []byte, size int64) io.ReaderAt
}

// ViewSummaries reads the description and the tags of the given versions. A version
// without a NuGet row, or in the trash, is absent.
func (s *Store) ViewSummaries(ctx context.Context, ids []int64) ([]rows.ViewSummary, error) {
	var out []rows.ViewSummary
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		out = out[:0]
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rs, err := qs.NuGetViewSummaries(ctx, ids)
		if err != nil {
			return err
		}
		for _, r := range rs {
			var tags []string
			if json.Unmarshal([]byte(r.Tags), &tags) != nil {
				tags = nil
			}
			out = append(out, rows.ViewSummary{
				VersionID: r.VersionID, Description: r.Description, Summary: r.Summary, Tags: nonEmpty(tags), Listed: r.Listed, Deprecation: []byte(r.Deprecation),
				PackageTypes: r.PackageTypes, Chocolatey: r.Chocolatey,
			})
		}
		return nil
	})
	return out, err
}

// nonEmpty drops the empty entries of a tag list.
func nonEmpty(in []string) []string {
	out := in[:0:0]
	for _, t := range in {
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

// ViewDeprecated returns the ids of at most limit versions of the repositories that carry a deprecation (R-NUGET-036).
func (s *Store) ViewDeprecated(ctx context.Context, repos []string, limit int) ([]int64, error) {
	var out []int64
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		out, err = qs.NuGetViewDeprecated(ctx, q.NuGetViewDeprecatedParams{Repos: repos, MaxRows: int32(min(limit, 1<<20))}) //nolint:gosec // bounded above
		return err
	})
	return out, err
}

// ViewDetails reads the metadata of the given versions and, when withReadme is set, the
// README file their .nuspec names, out of the stored package.
func (s *Store) ViewDetails(ctx context.Context, ids []int64, withReadme bool) ([]rows.ViewDetail, error) {
	var found []q.NuGetViewDetailsRow
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		found, err = qs.NuGetViewDetails(ctx, ids)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]rows.ViewDetail, 0, len(found))
	for _, r := range found {
		d := rows.ViewDetail{VersionID: r.VersionID, Metadata: []byte(r.Metadata), Listed: r.Listed, DeclaredID: r.DeclaredID}
		if r.Symbols != "" {
			d.Symbols = &rows.SymbolState{State: r.Symbols, Reason: r.SymbolError, Files: r.SymbolFiles, Hidden: r.SymbolHidden}
		}
		// The object store is read after the transaction ended: a slow range read must not
		// hold a connection.
		if withReadme && s.o.Blobs != nil && len(r.BlobSha256) > 0 {
			if d.ReadmeFile = readmePath(d.Metadata); d.ReadmeFile != "" {
				if d.Readme, err = s.readme(ctx, r.BlobSha256, r.BlobSize, d.ReadmeFile); err != nil {
					return nil, err
				}
			}
		}
		out = append(out, d)
	}
	return out, nil
}

// ViewEmbedded reads a file the .nuspec of a version embeds ("icon", "license", "readme"), at most max bytes, out of the version's
// stored package through EmbeddedFile, the reader of the route of the embedded files (R-NUGET-024, R-NUGET-038). found is false for a
// version without a NuGet row or a stored package, one whose .nuspec names no such file, and one whose package does not hold it within
// max; an object store that fails is an error.
func (s *Store) ViewEmbedded(ctx context.Context, versionID int64, file string, max int64) ([]byte, bool, error) {
	var found []q.NuGetViewDetailsRow
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		found, err = qs.NuGetViewDetails(ctx, []int64{versionID})
		return err
	})
	if err != nil || len(found) == 0 || s.o.Blobs == nil || len(found[0].BlobSha256) == 0 {
		return nil, false, err
	}
	r := found[0]
	path := rows.EmbeddedOf([]byte(r.Metadata)).Path(file)
	if path == "" {
		return nil, false, nil
	}
	// The object store is read after the transaction ended, as the README is.
	b, err := s.EmbeddedFile(ctx, r.BlobSha256, r.BlobSize, path, max)
	return b, b != nil, err
}

// readmePath is the path of the README file the metadata names, "" for none.
func readmePath(metadata []byte) string {
	var m struct {
		Readme string `json:"readme"`
	}
	if json.Unmarshal(metadata, &m) != nil {
		return ""
	}
	return strings.TrimSpace(m.Readme)
}

// readme reads the README file of a stored package through EmbeddedFile, the reader the
// route of the embedded files uses as well (R-NUGET-024). A file the package does not hold,
// one larger than maxReadme and one that is not UTF-8 text are a version without a README
// (""); an object store that fails is an error, so that the failure is not cached as an
// absent README.
func (s *Store) readme(ctx context.Context, sha256 []byte, size int64, path string) (string, error) {
	b, err := s.EmbeddedFile(ctx, sha256, size, path, maxReadme)
	if err != nil || !utf8.Valid(b) {
		return "", err
	}
	return string(b), nil
}

// ViewFind returns the ids of at most limit versions of the repositories (by key) whose
// description contains text or whose tags contain keyword.
func (s *Store) ViewFind(ctx context.Context, repos []string, text, keyword string, limit int) ([]int64, error) {
	if (text == "") == (keyword == "") {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "nuget: a view search sets exactly one of text and keyword")
	}
	var out []int64
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		out, err = qs.NuGetViewFind(ctx, q.NuGetViewFindParams{Repos: repos, Text: textfold.Pattern(text), Keyword: keyword, MaxRows: int32(min(max(limit, 0), math.MaxInt32))})
		return err
	})
	return out, err
}

// ViewStored lists the versions a repository holds of an ID, listed or not: a hosted
// repository newest arrival first, a remote one newest published first.
func (s *Store) ViewStored(ctx context.Context, repoID int64, lowerID string, remote bool, limit int) ([]string, error) {
	maxRows := int32(min(max(limit, 0), math.MaxInt32))
	var out []string
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if remote {
			out, err = qs.NuGetViewStoredRemote(ctx, q.NuGetViewStoredRemoteParams{RepoID: repoID, Name: lowerID, MaxRows: maxRows})
			return err
		}
		out, err = qs.NuGetViewStoredLocal(ctx, q.NuGetViewStoredLocalParams{RepoID: repoID, Name: lowerID, MaxRows: maxRows})
		return err
	})
	return out, err
}
