// Package manual embeds Quader's documentation (docs/manual) into the binary, so that every installation serves the
// documentation of the version it runs under /docs/ (R-API-054, R-UI-050). internal/manual renders it; this package only holds
// the files, because go:embed cannot reach a directory above the package.
package manual

import "embed"

// Files holds the site's tree, nav.yaml, and its pages, `<section>/<page>.md`.
//
//go:embed nav.yaml */*.md
var Files embed.FS
