package audit

import (
	"encoding/hex"
	"encoding/json"
)

// Published is the data of package.published (R-OPS-014): the one shape every producer writes, so that no format writes a member the
// event's schema does not declare or leaves out one it requires. TestR_OPS_014_PackagePublishedDataIsItsSchema holds the members to the
// schema registered in events_nuget.go.
type Published struct {
	// Package and Version name the version as the format stores it.
	Package string `json:"package"`
	Version string `json:"version"`
	// Files are the stored files the publish or the copy wrote, at most 1,000.
	Files []PublishedFile `json:"files"`
	// Claim and ShadowCheck are the guards of a first version ([Published.Guards]).
	Claim       string `json:"claim,omitempty"`
	ShadowCheck string `json:"shadowCheck,omitempty"`
	// Format and Unit group the event with its files' events in the audit log (R-OPS-056).
	Format string `json:"format,omitempty"`
	Unit   string `json:"unit,omitempty"`
	// CopiedFrom is the source repository ("<project>/<key>") of a version a copy stored.
	CopiedFrom string `json:"copiedFrom,omitempty"`
	// ZipHash and ModHash are a Go module version's h1: hashes, LeftOut the folders the go command leaves out of its zip that the publish
	// held (formats/go.md R-GO-005, R-GO-006).
	ZipHash string   `json:"zipHash,omitempty"`
	ModHash string   `json:"modHash,omitempty"`
	LeftOut []string `json:"leftOut,omitempty"`
}

// PublishedFile is one stored file of package.published: its path, its SHA-256 in lower-case hex and its size.
type PublishedFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// File is the PublishedFile of a stored file by its digest.
func File(path string, sha256 [32]byte, size int64) PublishedFile {
	return PublishedFile{Path: path, SHA256: hex.EncodeToString(sha256[:]), Size: size}
}

// Guards sets the guards of a first version, as [PublishGuards] writes them into a map: the auto claim's outcome, and an undetermined
// shadowing check.
func (p *Published) Guards(claim string, shadowUndetermined bool) {
	p.Claim = claim
	p.ShadowCheck = ""
	if shadowUndetermined {
		p.ShadowCheck = ShadowUndetermined
	}
}

// maxListed bounds the arrays of the event, as its schema does (R-OPS-014).
const maxListed = 1000

// Data is the event data: files an empty list rather than none, and each array cut at the schema's 1,000 entries.
func (p Published) Data() (json.RawMessage, error) {
	if p.Files == nil {
		p.Files = []PublishedFile{}
	}
	if len(p.Files) > maxListed {
		p.Files = p.Files[:maxListed]
	}
	if len(p.LeftOut) > maxListed {
		p.LeftOut = p.LeftOut[:maxListed]
	}
	return json.Marshal(p)
}
