package hex

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

var (
	_ formats.RawDeployer     = (*Format)(nil)
	_ formats.ScreenPublisher = (*Format)(nil)
)

// RawDeploy implements [formats.RawDeployer]: PUT /files/<project>/<Hex repository>/tarballs/<name>-<version>.tar is the publish of
// R-HEX-010 with the files API's answer (R-HEX-011). Any other path, installs/ and docs/ included, is 422 with the path a tarball
// belongs at.
func (f *Format) RawDeploy(ctx context.Context, rq *formats.Request, declared formats.Digests) (formats.Deployed, error) {
	l := parsePath(rq.Path.Path)
	if rq.Path.Folder || l.kind != kindTarball {
		return formats.Deployed{}, wrongPath(rq.Path.Path)
	}
	o, err := f.publish(ctx, rq, l.name, declared, l.version)
	if err != nil {
		return formats.Deployed{}, err
	}
	return formats.Deployed{Path: TarballPath(o.name, o.version), Created: !o.repeat}, nil
}

// ScreenPublish implements [formats.ScreenPublisher]: the screen's upload of a .tar goes to the files API at the tarball's canonical
// path, which the screen appends (R-HEX-011); the format takes no second file.
func (f *Format) ScreenPublish() (pkg, symbols string) { return "", "" }
