package pub

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/archive"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
)

var (
	_ formats.RawDeployer     = (*Format)(nil)
	_ formats.ScreenPublisher = (*Format)(nil)
)

// RawDeploy implements [formats.RawDeployer]: PUT /files/<project>/<repository>/packages/<name>/versions/<version>.tar.gz is a publish
// (R-PUB-011, Q-PUB-15). An archive names its package and version in its pubspec, so the body is read and checked as an upload's, and the
// path must be the one of the pubspec read: any other path, a folder's included, answers 422 content_refused naming the path the archive
// belongs at, in the detail and in the problem's canonicalPath, which the screen's upload follows once. Then the publish runs every check
// of R-PUB-009 and R-PUB-010; a repeat of the same bytes is no change. A path that names a package and a version is decided before the
// body is taken, on the coordinate publish decides again: the version in its canonical form (Q-PUB-100).
func (f *Format) RawDeploy(ctx context.Context, rq *formats.Request, declared formats.Digests) (formats.Deployed, error) {
	if rq.ContentLength > archive.MaxArchiveBytes {
		return formats.Deployed{}, tooLarge()
	}
	if name, version, ok := parseArchivePath(rq.Path.Path); ok && !rq.Path.Folder {
		v, err := pubver.Parse(version)
		if err != nil {
			return formats.Deployed{}, err
		}
		target := formats.Target{
			Package: name, Version: v.Canonical(), Path: archivePath(name, v.Canonical()), Actions: []formats.Action{formats.ActionDeploy},
		}
		if err := rq.Host.Authorize(ctx, rq, target); err != nil {
			return formats.Deployed{}, err
		}
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, &capped{r: rq.Body, left: archive.MaxArchiveBytes},
		formats.IngestOptions{Expect: declared, MediaType: mediaArchive, Length: rq.ContentLength})
	if err != nil {
		return formats.Deployed{}, ioError(err)
	}
	in, err := f.read(ctx, sp)
	if err != nil {
		return formats.Deployed{}, err
	}
	if rq.Path.Folder || rq.Path.Path != in.path {
		return formats.Deployed{}, errs.E(errs.Unprocessable, errs.CodeContentRefused,
			"The archive of "+in.name()+" "+in.version()+" belongs at "+in.path+"; deploy it there.", errs.WithExtension("canonicalPath", in.path))
	}
	created, err := f.publish(ctx, rq, in)
	if err != nil {
		return formats.Deployed{}, err
	}
	return formats.Deployed{Path: in.path, Created: created}, nil
}

// ScreenPublish names where an upload on the screen sends an archive (R-PUB-011): relative to the repository's /files/ address, because
// the format is a [formats.RawDeployer]; the screen appends the path of the name and the version the pubspec names, follows a refusal's
// canonicalPath once, and the deploy runs every check of a publish. pub has no symbol package.
func (f *Format) ScreenPublish() (pkg, symbols string) { return "", "" }
