package app

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/guided-traffic/quader/internal/api/scanlisten"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln/imagescan"
	"github.com/guided-traffic/quader/internal/vuln/store"
	vsync "github.com/guided-traffic/quader/internal/vuln/sync"
)

// Grype's database lies in a generic local repository of the installation (vulnerability-scanning.md R-VULN-057, ADR-372), upstream/
// scanner-grype by default, as the listing v6/latest.json and the archive it names: the task vuln-sync-grype-db reads and writes it
// through the item store (grypeDatabase, vsync.GrypeDatabase); a worker's run looks up whether the repository holds the archive in use
// (databaseInUse with grypeArchive); and the scan listener of packages serves the archive to the loader of every scanner pod
// (grypeDatabaseSource). The archive in use is found by its digest among the files of v6/, so an upload of a newer listing does not hide
// the database in use before the task has recorded the newer one.

// grypeDatabase implements [vsync.GrypeDatabase] over the repository model and the item store, both read when a run asks.
type grypeDatabase struct{ a *App }

var _ vsync.GrypeDatabase = grypeDatabase{}

// ResolveGrype implements [vsync.GrypeDatabase].
func (d grypeDatabase) ResolveGrype(ctx context.Context, key string) (vsync.GrypeRepository, error) {
	repo, st, err := d.a.grypeRepository(ctx, key)
	if err != nil {
		return nil, err
	}
	return &grypeRepo{repo: repo, items: st, db: part[infra](d.a.parts).db}, nil
}

// grypeRepository resolves the repository the setting names and checks it: a generic local repository that is not disabled (R-VULN-057),
// refused with the sentinels of Q-VULN-174.
func (a *App) grypeRepository(ctx context.Context, key string) (repository.Repository, *items.Store, error) {
	repos := part[repositoryArea](a.parts).reader
	st, ok := a.itemStore.get()
	if repos == nil || !ok {
		return repository.Repository{}, nil, errors.New("the vulnerability database: the repository layer of this process is not wired yet")
	}
	invalid := func(detail string) error {
		return &vsync.DatabaseRefusal{Kind: vsync.ErrDatabaseRepositoryInvalid, Detail: detail}
	}
	name, err := qname.ParseRepo(key)
	if err != nil {
		return repository.Repository{}, nil, invalid(fmt.Sprintf("%q is not a repository's qualified name", key))
	}
	repo, err := repos.ByName(ctx, name)
	if errs.KindOf(err) == errs.NotFound {
		return repository.Repository{}, nil, invalid("the repository " + key + " does not exist")
	}
	if err != nil {
		return repository.Repository{}, nil, err
	}
	switch {
	case repo.Format != "generic" || repo.Class != repository.Local:
		return repository.Repository{}, nil, invalid(fmt.Sprintf("the repository %s is a %s repository of the format %s, not a generic local one", key, repo.Class, repo.Format))
	case repo.Disabled:
		return repository.Repository{}, nil, &vsync.DatabaseRefusal{Kind: vsync.ErrDatabaseRepositoryOff, Detail: "the repository " + key + " is switched off"}
	}
	return repo, st, nil
}

// grypeRepo is Grype's database's repository for one run of the task.
type grypeRepo struct {
	repo  repository.Repository
	items *items.Store
	db    meta.Runner
}

var _ vsync.GrypeRepository = (*grypeRepo)(nil)

// Stat implements [vsync.GrypeRepository].
func (r *grypeRepo) Stat(ctx context.Context, path string) (*vsync.MirrorItem, error) {
	it, found, err := r.items.Live(ctx, items.RepoOf(r.repo), path)
	if err != nil || !found || it.Kind != items.KindFile || items.ContentError(it) != nil {
		return nil, err
	}
	st := r.items
	return &vsync.MirrorItem{
		Size: it.Size, SHA256: it.Digest,
		Open: func(ctx context.Context) (io.ReadCloser, error) { return st.Open(ctx, it, nil) },
	}, nil
}

// Put implements [vsync.GrypeRepository]: the body is spooled with the listing's SHA-256 as the expected digest, so content that is not
// it is refused before anything is stored, and committed as the work of system:image-database.
func (r *grypeRepo) Put(ctx context.Context, path string, body io.Reader, size, limit int64, want [32]byte) error {
	length := size
	if length <= 0 {
		length = -1
	}
	sp, err := r.items.Spool(ctx, body, items.IngestOptions{ContentLength: length, MaxSize: limit, Expect: items.Expected{SHA256: want[:]}, Fill: true})
	if errors.Is(err, blob.ErrDigestMismatch) {
		return fmt.Errorf("%w: %w", vsync.ErrGrypeDigestMismatch, err)
	}
	if err != nil {
		return err
	}
	defer func() { _ = sp.Close() }()
	_, err = r.items.Commit(ctx, items.CommitSpec{
		Repo: r.repo, Path: repository.Cleaned{Path: path}, Spooled: sp, MediaType: "application/octet-stream",
		Origin: items.OriginUpload, MayOverwrite: true, Actor: imageDatabaseActor,
	})
	return err
}

// Prune implements [vsync.GrypeRepository]: the files directly in dir other than keep go in one removal of their own transaction.
func (r *grypeRepo) Prune(ctx context.Context, dir string, keep []string) (int, error) {
	if r.db == nil {
		return 0, errors.New("the vulnerability database: this process has no metadata store")
	}
	files, err := grypeFiles(ctx, r.items, r.repo, dir)
	if err != nil {
		return 0, err
	}
	var gone []string
	for _, f := range files {
		if p := dir + "/" + f.Path; !containsString(keep, p) {
			gone = append(gone, p)
		}
	}
	if len(gone) == 0 {
		return 0, nil
	}
	if err := r.db.InTx(ctx, func(tx meta.Tx) error {
		return r.items.RemoveIn(ctx, tx, items.RemoveSpec{Repo: items.RepoOf(r.repo), Paths: gone, Actor: imageDatabaseActor})
	}); err != nil {
		return 0, err
	}
	return len(gone), nil
}

// maxGrypeFiles bounds the files of v6/ one look-up reads: the task keeps two, an operator's uploads a few more.
const maxGrypeFiles = 256

// grypeFiles lists the files directly in dir.
func grypeFiles(ctx context.Context, st *items.Store, repo repository.Repository, dir string) ([]items.Child, error) {
	all := func(_ context.Context, rows []items.Child) ([]bool, error) {
		out := make([]bool, len(rows))
		for i := range out {
			out[i] = true
		}
		return out, nil
	}
	page, err := st.Children(ctx, items.RepoOf(repo), items.ChildrenQuery{Path: dir, Limit: maxGrypeFiles}, all)
	if err != nil {
		return nil, err
	}
	out := page.Items[:0]
	for _, c := range page.Items {
		if c.Kind == items.KindFile && !strings.Contains(c.Path, "/") {
			out = append(out, c)
		}
	}
	return out, nil
}

// grypeArchive looks up the archive of digest in the database's repository: the live, usable file of v6/ whose content is that digest.
func (a *App) grypeArchive(ctx context.Context, key, digest string) (items.Item, *items.Store, bool, error) {
	repo, st, err := a.grypeRepository(ctx, key)
	if err != nil {
		return items.Item{}, nil, false, err
	}
	want := strings.TrimPrefix(digest, "sha256:")
	files, err := grypeFiles(ctx, st, repo, vsync.GrypeDir)
	if err != nil {
		return items.Item{}, nil, false, err
	}
	for _, f := range files {
		if !strings.EqualFold(f.SHA256, want) {
			continue
		}
		it, found, err := st.Live(ctx, items.RepoOf(repo), vsync.GrypeDir+"/"+f.Path)
		if err != nil || !found || it.Kind != items.KindFile || items.ContentError(it) != nil {
			return items.Item{}, nil, false, err
		}
		if hex.EncodeToString(it.Digest[:]) != strings.ToLower(want) {
			continue
		}
		return it, st, true, nil
	}
	return items.Item{}, nil, false, nil
}

// grypeDatabaseSource is what the scan listener's Grype route serves (R-VULN-049, R-VULN-057): the database in use from the row of the
// source grype, and its archive from the item store of the repository the setting names.
type grypeDatabaseSource struct {
	a    *App
	rows *store.Images
	repo string
}

var _ scanlisten.TrivyDatabaseSource = grypeDatabaseSource{}

// InUse implements [scanlisten.TrivyDatabaseSource].
func (s grypeDatabaseSource) InUse(ctx context.Context) (imagescan.DatabaseListing, error) {
	db, found, err := s.rows.DB(ctx)
	if err != nil || !found || !imagescan.ValidDigest(db.Digest) {
		return imagescan.DatabaseListing{}, err
	}
	out := imagescan.DatabaseListing{Digest: db.Digest}
	if !db.BuiltAt.IsZero() {
		built := db.BuiltAt
		out.BuiltAt = &built
	}
	it, _, held, err := s.a.grypeArchive(ctx, s.repo, db.Digest)
	switch {
	case errors.Is(err, vsync.ErrDatabaseRepositoryInvalid), errors.Is(err, vsync.ErrDatabaseRepositoryOff):
	case err != nil:
		return imagescan.DatabaseListing{}, err
	case held:
		out.Size = it.Size
	}
	return out, nil
}

// Open implements [scanlisten.TrivyDatabaseSource]: the archive of digest while it is the database in use and the repository holds it.
func (s grypeDatabaseSource) Open(ctx context.Context, digest string) (io.ReadCloser, int64, error) {
	db, found, err := s.rows.DB(ctx)
	if err != nil {
		return nil, 0, err
	}
	if !found || db.Digest != digest {
		return nil, 0, scanlisten.ErrNoTrivyDatabase
	}
	it, st, held, err := s.a.grypeArchive(ctx, s.repo, digest)
	switch {
	case errors.Is(err, vsync.ErrDatabaseRepositoryInvalid), errors.Is(err, vsync.ErrDatabaseRepositoryOff):
		return nil, 0, scanlisten.ErrNoTrivyDatabase
	case err != nil:
		return nil, 0, err
	case !held:
		return nil, 0, scanlisten.ErrNoTrivyDatabase
	}
	if it, err = st.Usable(ctx, it); err != nil {
		if items.ContentLost(err) {
			return nil, 0, scanlisten.ErrNoTrivyDatabase
		}
		return nil, 0, err
	}
	rc, err := st.Open(ctx, it, nil)
	if items.ContentLost(err) {
		return nil, 0, scanlisten.ErrNoTrivyDatabase
	}
	if err != nil {
		return nil, 0, err
	}
	return rc, it.Size, nil
}
