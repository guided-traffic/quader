package cran

import "github.com/guided-traffic/quader/internal/formats"

var _ formats.ScreenPublisher = (*Format)(nil)

// ScreenPublish names where an upload on the screen sends a package file (R-CRAN-013, Q-CRAN-16): relative to the repository's /files/
// address, because the format is a [formats.RawDeployer]. The screen reads the file's DESCRIPTION in the browser and proposes its path, a
// source package under src/contrib/ and a binary under its platform's contrib directory for its R version (Q-CRAN-62); it appends that
// path, and the deploy runs every check of the client's upload, a path that does not fit the file answered 422 with the one that does.
// R has no symbol package.
func (f *Format) ScreenPublish() (pkg, symbols string) { return "", "" }
