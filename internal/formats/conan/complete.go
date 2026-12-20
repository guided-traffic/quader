package conan

import (
	"context"
	"encoding/hex"
	"io"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/archive"
	"github.com/guided-traffic/quader/internal/formats/conan/conaninfo"
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
)

// complete checks the revision its manifest closes and commits the manifest with it (R-CONAN-012): the manifest's lines hash to the
// revision, the named file and the archives are what the lines say, and conaninfo.txt is the package ID's. Nothing of the revision is
// listed before that commit, and a refusal leaves it pending. The checks read the stored files with no transaction open; the hook holds
// the revision to the very files they read.
func (u *uploading) complete(ctx context.Context, r rows.Revision) error {
	m, err := readManifest(u.l, u.sp)
	if err != nil {
		return err
	}
	var files []rows.File
	if r.ID != 0 {
		if files, err = u.st.Files(ctx, nil, r.ID); err != nil {
			return err
		}
	}
	c := &completion{l: u.l, repoKey: u.rq.Repo.Name.String(), checked: map[string][32]byte{}}
	if err := u.check(ctx, m, files, c); err != nil {
		return err
	}
	live, _, err := u.rq.Host.Packages().Versions(ctx, u.repo(), u.l.ref.Name)
	if err != nil {
		return err
	}
	if err := u.owned(ctx, live); err != nil {
		return err
	}
	if c.shadowing, c.shadowSkipped, err = u.shadowCheck(ctx, live); err != nil {
		return err
	}
	return u.commit(ctx, c, true)
}

// readManifest reads an uploaded manifest and holds the location's revision to its hash.
func readManifest(l location, sp formats.Spooled) (*manifest.Manifest, error) {
	data, err := readAtMost(sp.Open, manifest.MaxBytes)
	if err != nil {
		return nil, err
	}
	m, err := manifest.Parse(data)
	if err != nil {
		return nil, err
	}
	if l.isRecipe() {
		return m, m.CheckRecipeRevision(l.rrev)
	}
	return m, m.CheckPackageRevision(l.prev)
}

// readConaninfo reads a binary's conaninfo.txt and holds the location's package ID to it.
func readConaninfo(l location, open func() (io.ReadCloser, error)) ([]byte, error) {
	data, err := readAtMost(open, conaninfo.MaxBytes)
	if err != nil {
		return nil, err
	}
	if _, err := conaninfo.Parse(data); err != nil {
		return nil, err
	}
	return data, conaninfo.CheckPackageID(data, l.pkgid)
}

// check holds the pending files to the manifest, the cheap ones first: the named file, then each archive, read once in a stream. It notes
// in c what it read, so that the commit completes these bytes and no others.
func (u *uploading) check(ctx context.Context, m *manifest.Manifest, files []rows.File, c *completion) error {
	rev := archive.NewPackage(m)
	if u.l.isRecipe() {
		rev = archive.NewRecipe(m)
	}
	var archives []archive.File
	for _, file := range files {
		switch a, isArchive := archive.ParseName(file.Path); {
		case isArchive:
			archives = append(archives, a)
			c.checked[file.Path] = file.SHA256
		case file.Path == u.l.named():
			c.checked[file.Path] = file.SHA256
			if err := u.checkNamed(ctx, rev, file, c); err != nil {
				return err
			}
		}
	}
	for _, a := range archives {
		if err := u.checkArchive(ctx, rev, a, c.checked[a.Name]); err != nil {
			return err
		}
	}
	return rev.Done()
}

// checkNamed holds conanfile.py or conaninfo.txt to its line, and a binary's conaninfo.txt to its package ID.
func (u *uploading) checkNamed(ctx context.Context, rev *archive.Revision, file rows.File, c *completion) error {
	it, err := u.pending(ctx, file.Path, file.SHA256)
	if err != nil {
		return err
	}
	if err := rev.Named(file.Path, hex.EncodeToString(it.Digests.MD5)); err != nil {
		return err
	}
	open := func() (io.ReadCloser, error) { return u.rq.Host.Items().Open(ctx, it) }
	if u.l.isRecipe() {
		c.recipe, err = recipeFacts(open)
		return err
	}
	c.conaninfo, err = readConaninfo(u.l, open)
	return err
}

// checkArchive holds every member of an archive to the manifest.
func (u *uploading) checkArchive(ctx context.Context, rev *archive.Revision, a archive.File, sha256 [32]byte) error {
	it, err := u.pending(ctx, a.Name, sha256)
	if err != nil {
		return err
	}
	r, err := u.rq.Host.Items().Open(ctx, it)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	ms, err := archive.Read(ctx, r, a, u.f.limits())
	if err != nil {
		return err
	}
	return rev.Archive(ms)
}

// pending is the stored item of a file the revision's rows list; errMoved when the path holds another content by now.
func (u *uploading) pending(ctx context.Context, file string, sha256 [32]byte) (formats.Item, error) {
	it, found, err := u.rq.Host.Items().Stat(ctx, u.repo(), formats.Path{Path: u.l.stored(file)})
	if err != nil {
		return formats.Item{}, err
	}
	if !found || it.Folder || string(it.Digests.SHA256) != string(sha256[:]) {
		return formats.Item{}, errMoved
	}
	if len(it.Digests.MD5) == 0 {
		return formats.Item{}, errs.E(errs.Internal, errs.CodeInternal, "conan: a stored file has no MD5")
	}
	return it, nil
}
