package composer

import (
	"bytes"
	"context"
	"io"
	"math"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/composer/archive"
	"github.com/guided-traffic/quader/internal/formats/composer/entry"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
	"github.com/guided-traffic/quader/internal/textfold"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
)

// What the Composer format reads of a stored version beyond its row (formats/composer.md R-COMPOSER-025, R-COMPOSER-026): the packages
// its entry requires and the PHP it runs on, written where the version is (an upload, a fill, a copy) and by the task describe for what
// a restore left without rows; the statements of the package screens over the version's row; and the README out of its stored archive.

// kindRequire is the kind of a dependency row: Composer's require, the one list that reaches a consumer of the package.
const kindRequire = "require"

// maxReadmeArchive is the largest stored archive whose README the screens read: the archive is read whole into memory, verified against
// its digest, and the untrusted zip reader walks it there; a larger one shows no README (H-4278).
const maxReadmeArchive = 16 << 20

// Dependencies reads the packages a version requires from its entry (R-API-086, R-COMPOSER-026): one row per member of require, the
// package by its name in lower case (R-COMPOSER-003) and the range its constraint as written. A platform package (php, ext-…) is held by
// no repository and is no row; require-dev builds the package's own tests and reaches no consumer, so it is none either. An entry that
// does not read names none.
func Dependencies(raw []byte) []dependents.Dependency {
	var out []dependents.Dependency
	for _, l := range entry.ReadFacts(raw).Require {
		if entry.IsPlatform(l.Key) {
			continue
		}
		out = append(out, dependents.Dependency{Name: strings.ToLower(l.Key), Kind: kindRequire, Range: l.Value})
	}
	return out
}

// Runtimes reads the PHP a version runs on (R-COMPOSER-026, Q-COMPOSER-28): the constraint of require.php as written. A version
// without require.php declares none.
func Runtimes(raw []byte) []runtimes.Need {
	for _, l := range entry.ReadFacts(raw).Require {
		if strings.EqualFold(l.Key, "php") && strings.TrimSpace(l.Value) != "" {
			return []runtimes.Need{{Product: runtimeeol.ProductPHP, Declared: l.Value}}
		}
	}
	return nil
}

// versionEntries reads the entries of versions' live rows.
func versionEntries(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]byte, error) {
	rs, err := qs.ComposerVersionEntries(ctx, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]byte, len(rs))
	for _, r := range rs {
		out[r.ID] = r.Entry
	}
	return out, nil
}

// DependencySource reads the dependencies of Composer versions from their live rows' entries, for the task describe (R-API-086).
func DependencySource(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]dependents.Dependency, error) {
	es, err := versionEntries(ctx, qs, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]dependents.Dependency, len(es))
	for id, e := range es {
		out[id] = Dependencies(e)
	}
	return out, nil
}

// RuntimeSource reads the PHP of Composer versions from their live rows' entries, for the task describe (R-VULN-056).
func RuntimeSource(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]runtimes.Need, error) {
	es, err := versionEntries(ctx, qs, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]runtimes.Need, len(es))
	for id, e := range es {
		out[id] = Runtimes(e)
	}
	return out, nil
}

// PutVersionFacts implements the port: the rows of the PHP and the dependencies of a version, written by their extractors in the
// transaction of the upload, the fill or the copy that wrote the version's entry.
func (s *Store) PutVersionFacts(ctx context.Context, tx meta.Tx, versionID int64, raw []byte) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	if err := runtimes.Put(ctx, qs, versionID, Runtimes(raw)); err != nil {
		return err
	}
	return dependents.Put(ctx, qs, versionID, Dependencies(raw))
}

// ViewVersions implements the port.
func (s *Store) ViewVersions(ctx context.Context, ids []int64) ([]rows.ViewVersion, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var out []rows.ViewVersion
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.ComposerViewVersions(ctx, ids)
		out = make([]rows.ViewVersion, len(rs))
		for i, r := range rs {
			out[i] = rows.ViewVersion{ID: r.ID, Entry: r.Entry, Size: r.Size}
			copy(out[i].SHA1[:], r.Sha1)
			copy(out[i].SHA256[:], r.Sha256)
		}
		return err
	})
	return out, err
}

// ViewFind implements the port.
func (s *Store) ViewFind(ctx context.Context, repos []string, text, keyword string, limit int) ([]int64, error) {
	if (text == "") == (keyword == "") {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "composer: a view search sets exactly one of text and keyword")
	}
	if text != "" {
		text = textfold.Pattern(text)
	}
	var out []int64
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.ComposerViewFind(ctx, q.ComposerViewFindParams{
			Repos: repos, Text: text, Keyword: keyword, MaxRows: int32(min(max(limit, 0), math.MaxInt32)), //nolint:gosec // bounded above
		})
		return err
	})
	return out, err
}

// ViewReadme implements the port: the archive is read whole from the blob store, a full read verified as every one is (R-STOR-013), and
// the README read out of it within lim (archive.ReadReadme). An archive larger than maxReadmeArchive, one the store does not hold whole
// and one the reader refuses have none; a store that fails is an error, so that a failure is never shown as a missing README.
func (s *Store) ViewReadme(ctx context.Context, v rows.ViewVersion, named string, lim untrusted.Limits) (rows.Readme, bool, error) {
	if s.o.Blobs == nil || v.Size <= 0 || v.Size > maxReadmeArchive {
		return rows.Readme{}, false, nil
	}
	rc, err := s.o.Blobs.Open(ctx, v.SHA256, v.Size)
	if err != nil {
		return rows.Readme{}, false, err
	}
	defer func() { _ = rc.Close() }()
	body, err := io.ReadAll(io.LimitReader(rc, v.Size+1))
	if err != nil {
		return rows.Readme{}, false, err
	}
	if int64(len(body)) != v.Size {
		return rows.Readme{}, false, nil
	}
	r, found, err := archive.ReadReadme(ctx, bytes.NewReader(body), v.Size, lim, named)
	if err != nil || !found {
		return rows.Readme{}, false, err
	}
	return rows.Readme{Text: r.Text, File: r.File, Cut: r.Cut}, true, nil
}
