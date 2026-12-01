// Package statusbadge draws the status badges of a public package (vulnerability-scanning.md R-VULN-055, malware-scanning.md R-MAL-043,
// signatures.md R-SIG-079): a picture 20 px high that a foreign page (a project's README) embeds, and the same state as the badge
// service's endpoint document. Left a dark field with the product's mark and the check's name, right a light field with the state's
// symbol and its words: the grade's crest of grade-shield.ts, the glyph of the bundled icon font in the tone the web gives the state.
//
// A picture is a function of its State alone, which names no image, tag or repository: two packages in the same state have the same
// bytes, so a caller keeps a picture by its state and renders it once. The package reads nothing; the main installation's address
// (internal/api/v1 badges_api.go) and a Bastion's give it the state they read.
//
// Everything a badge draws is the product's: the words and the symbol of each state are looks.json, which the web's tests hold to the
// web's own functions; the outlines, the wall and the colours are drawing.json, generated from the web workspace's files and fonts by
// web/scripts/status-badge-drawing.mjs (make generate). Only the words' font is no product's: Verdana with a fixed textLength from
// verdana.json, since no font can load behind an image proxy.
package statusbadge
