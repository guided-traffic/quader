// Package manual embeds Quader's documentation (docs/manual) into the binary, so that every installation serves the
// documentation of the version it runs under /docs/ (R-API-054, R-UI-050). internal/manual renders it; this package only holds
// the files, because go:embed cannot reach a directory above the package.
package manual

import "embed"

// Files holds the site's tree, nav.yaml, its pages, `<section>/<page>.md`, the drawings of their diagrams with their manifest
// (_diagrams) and the pictures and fingerprints of their screenshots (shots), R-UI-276.
//
//go:embed nav.yaml */*.md _diagrams/manifest.json _diagrams/*.svg shots/*
var Files embed.FS
