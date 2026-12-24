package rubygems

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
)

var _ formats.RawDeployer = (*Format)(nil)

// RawDeploy implements [formats.RawDeployer]: PUT /files/<project>/<repository>/gems/<full>.gem is a push (R-GEMS-011, Q-GEMS-15). A
// .gem describes itself, so the file is read and checked as a push's, and the path must be the one of the specification read: any other
// answers 422 rubygems_deploy_path naming the expected path, in the detail and in the problem's canonicalPath, which the screen's upload
// follows once. A path that names a gem is decided before the body is taken, on the coordinate publish decides again (Q-GEMS-100). A
// deploy keeps no attestations.
func (f *Format) RawDeploy(ctx context.Context, rq *formats.Request, declared formats.Digests) (formats.Deployed, error) {
	if rq.Path.Folder {
		return formats.Deployed{}, deployPath("A RubyGems repository takes a .gem through /files/ at gems/<name>-<version>[-<platform>].gem, not a folder.", "")
	}
	if r, ok := names.ParseGemPath(rq.Path.Path); ok {
		target := formats.Target{Package: r.Name, Version: r.Version.String(), Path: rq.Path.Path, Actions: []formats.Action{formats.ActionDeploy}}
		if err := rq.Host.Authorize(ctx, rq, target); err != nil {
			return formats.Deployed{}, mayNotDeploy(err, rq.Repo.Name)
		}
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, rq.Body, formats.IngestOptions{Expect: declared, MediaType: mediaGem, Length: rq.ContentLength})
	if err != nil {
		return formats.Deployed{}, ioError(err)
	}
	in, err := f.read(ctx, sp)
	if err != nil {
		return formats.Deployed{}, err
	}
	if rq.Path.Path != in.path {
		return formats.Deployed{}, deployPath("The .gem of "+in.name()+" ("+in.label()+") belongs at "+in.path+"; deploy it there.", in.path)
	}
	created, err := f.publish(ctx, rq, in)
	if err != nil {
		return formats.Deployed{}, err
	}
	return formats.Deployed{Path: in.path, Created: created}, nil
}

// deployPath is the 422 of a deploy to a path that is not the .gem's own; canonical, when known, is the path it belongs at.
func deployPath(detail, canonical string) error {
	if canonical == "" {
		return errs.E(errs.Unprocessable, errs.CodeRubyGemsDeployPath, detail)
	}
	return errs.E(errs.Unprocessable, errs.CodeRubyGemsDeployPath, detail, errs.WithExtension("canonicalPath", canonical))
}

var _ formats.ScreenPublisher = (*Format)(nil)

// ScreenPublish names where an upload on the screen sends a .gem (R-GEMS-011): relative to the repository's /files/ address, because the
// format is a [formats.RawDeployer]; the screen appends the path it reads from the .gem, follows a refusal's canonicalPath once, and the
// deploy runs every check of a push.
func (f *Format) ScreenPublish() (pkg, symbols string) { return "", "" }
