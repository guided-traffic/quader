package npm

import (
	"context"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/name"
	"github.com/guided-traffic/quader/internal/formats/npm/publish"
	"github.com/guided-traffic/quader/internal/formats/npm/semver"
	"github.com/guided-traffic/quader/internal/formats/npm/tarball"
)

// deployTagParam is the query parameter of a deploy through /files/ that names the version's dist-tag; without it the tag is
// latest (R-NPM-036), as npm publish's.
const (
	deployTagParam   = "distTag"
	defaultDeployTag = "latest"
)

var _ formats.RawDeployer = (*Format)(nil)

// RawDeploy implements [formats.RawDeployer]: PUT /files/<project>/<npm repository>/<path> with a package tarball as its body is a
// publish (R-NPM-036, Q-NPM-24). The name and the version are those of the tarball's package.json, which is also the manifest
// (publish.FromTarball), and everything after the request body is the publish's own (publishVersion): R-NPM-007 without the comparison of
// a request manifest, the immutability of R-NPM-008 with its acknowledged retry, the latest rule and guard of R-NPM-016, the shadowing
// check, and the commit with the repository's patterns, the gates and the signing of every upload. The path must be the tarball's
// canonical path (PKG-NPM-018); another file type is refused before the body is read, and so is a path whose package the caller may
// not publish.
func (f *Format) RawDeploy(ctx context.Context, rq *formats.Request, declared formats.Digests) (formats.Deployed, error) {
	rep := f.replicaOf(rq.Host)
	if rq.Path.Folder || !strings.HasSuffix(rq.Path.Path, tarballSuffix) {
		return formats.Deployed{}, errs.E(errs.Invalid, errs.CodeNPMDeployPath,
			"An npm repository takes a package tarball (.tgz) through /files/, at its path <name>/-/<basename>-<version>.tgz; other files reach it through npm publish only.")
	}
	tag := defaultDeployTag
	if q := rq.URL.Query(); q.Has(deployTagParam) {
		tag = q.Get(deployTagParam)
	}
	if err := semver.ValidateTag(tag); err != nil {
		return formats.Deployed{}, err
	}
	// A path that names a version of a package decides as a publish of that package does before a byte is read (the deploy and the
	// ownership of R-AUTHZ-018); the tarball must name the same package, or the deploy ends in npm_deploy_path below.
	if info := f.Classify(rq.Path); info.Package != "" && info.Version != "" {
		if err := f.precheckDeploy(ctx, rq, info.Package); err != nil {
			return formats.Deployed{}, err
		}
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, rq.Body, formats.IngestOptions{
		Expect: declared, MediaType: "application/octet-stream", MaxSize: int64(rep.cfg.Publish.MaxTarballSize), Length: rq.ContentLength,
	})
	if err != nil {
		return formats.Deployed{}, spoolError(err)
	}
	req, res, err := readDeploy(ctx, sp, rep.cfg.Publish, tag, rq.Path.Path)
	if err != nil {
		return formats.Deployed{}, err
	}
	// The path named this package, so its decisions above stand; asked again, they would be the same.
	st, err := storeOf(rq.Host.FormatData(ID))
	if err != nil {
		return formats.Deployed{}, err
	}
	out, err := f.publishVersion(ctx, rq, rep, st, req, res, sp, nil)
	if err != nil {
		return formats.Deployed{}, err
	}
	h := http.Header{}
	if n := out.notice(req); n != "" {
		h.Set("npm-notice", n)
	}
	return formats.Deployed{Path: TarballPath(req.Name, req.Version.Canonical()), Created: !out.retried, Header: h}, nil
}

// precheckDeploy is what a publish of pkg asks before its body is read (R-NPM-007 step 1): deploy on the package document, and the
// ownership rule of R-AUTHZ-018 as a question that claims nothing.
func (f *Format) precheckDeploy(ctx context.Context, rq *formats.Request, pkg string) error {
	n, err := name.Parse(pkg)
	if err != nil {
		return err
	}
	if err := rq.Host.Authorize(ctx, rq, documentTarget(n, "", formats.ActionDeploy)); err != nil {
		return err
	}
	return f.precheckOwnership(ctx, rq, n.String())
}

// readDeploy reads what the deploy of a tarball publishes (R-NPM-036): the tarball's pass under npm.publish.* (R-NPM-007 step 3), the
// publish its package.json describes with the dist-tag of the request, and the path the tarball belongs at, which must be the one it
// was deployed at (400 npm_deploy_path naming the canonical path, PKG-NPM-018); a file name too long to be stored is refused first.
func readDeploy(ctx context.Context, sp formats.Spooled, cfg config.NPMPublish, tag, path string) (*publish.Request, *tarball.Result, error) {
	res, err := validateTarball(ctx, sp, tarball.Limits{
		MaxCompressedBytes: int64(cfg.MaxTarballSize), MaxUnpackedBytes: int64(cfg.MaxUnpackedSize), MaxEntries: cfg.MaxTarEntries,
	})
	if err != nil {
		return nil, nil, err
	}
	req, err := publish.FromTarball(res.Manifest, res.Facts, tag)
	if err != nil {
		return nil, nil, err
	}
	if err := checkFileName(TarballFile(req.Name, req.Version.Canonical())); err != nil {
		return nil, nil, err
	}
	if want := TarballPath(req.Name, req.Version.Canonical()); path != want {
		return nil, nil, errs.E(errs.Invalid, errs.CodeNPMDeployPath,
			"The tarball holds "+req.Name.String()+"@"+req.Version.Canonical()+", whose path in an npm repository is "+want+"; deploy it there.",
			errs.WithExtension("canonicalPath", want))
	}
	return req, res, nil
}

var _ formats.ScreenPublisher = (*Format)(nil)

// ScreenPublish names where an upload on the screen sends a package (R-NPM-036, R-ANS-061's road): relative to the repository's
// /files/ address, because npm is a [formats.RawDeployer], and the screen appends the tarball's canonical path, which it reads from
// the tarball's package.json; the deploy then runs every check of the publish. npm has no symbol package.
func (f *Format) ScreenPublish() (pkg, symbols string) { return "", "" }
