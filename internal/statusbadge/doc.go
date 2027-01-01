// Package statusbadge draws the status badges of a public package (vulnerability-scanning.md R-VULN-055, malware-scanning.md R-MAL-043,
// signatures.md R-SIG-079): a picture 20 px high that a foreign page (a project's README) embeds, and the same state as the badge
// service's endpoint document. It has the shape of the badges it stands beside (Q-VULN-14900): left a grey field with the product's mark
// and the check's name, right a field in the state's colour with its words, both in white.
//
// A picture is a function of its State alone, which names no image, tag or repository: two packages in the same state have the same
// bytes, so a caller keeps a picture by its state and renders it once. The package reads nothing; the main installation's address
// (internal/api/v1 status_badges_api.go) and a Bastion's give it the state they read.
//
// The words and the tone of each state are looks.json, which the web's tests hold to the web's own functions; the wall is drawing.json,
// generated from the web workspace's mark by web/scripts/status-badge-drawing.mjs (make generate). The fields' colours are the badge's own
// (render.go). The words' font is no product's: Verdana with a fixed textLength from verdana.json, since no font can load behind an image
// proxy.
package statusbadge
