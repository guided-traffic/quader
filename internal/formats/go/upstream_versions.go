package gomod

import (
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/version"
)

var _ formats.VersionLister = remoteAdapter{}

// moduleList is what PrepareFill read of a module's @v/list: the module and its versions; nil for a body that is not a list of versions
// of the module, which then says nothing of a version.
type moduleList struct {
	module   string
	versions []string
}

// readList reads a fetched @v/list: every line that is not empty names a canonical version of the module first; a body with any other
// line (an HTML page a misconfigured proxy answers with) is no list, and nil.
func readList(body io.ReaderAt, size int64, module string) *moduleList {
	if size > MaxDocumentBytes {
		return nil
	}
	doc := make([]byte, size)
	if _, err := body.ReadAt(doc, 0); err != nil && err != io.EOF {
		return nil
	}
	if !utf8.Valid(doc) || slices.Contains(doc, 0) {
		return nil
	}
	l := &moduleList{module: module}
	for _, line := range strings.Split(string(doc), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if version.Check(module, f[0]) != nil {
			return nil
		}
		l.versions = append(l.versions, f[0])
	}
	return l
}

// ListedVersions implements [formats.VersionLister]: a module's @v/list names every tagged version the proxy offers of it
// (repositories-and-proxy.md R-REPO-079) and, by the protocol, no pseudo-version, so it speaks for the tagged versions alone.
func (remoteAdapter) ListedVersions(_ formats.Path, _ string, data any) (formats.VersionListing, bool) {
	l, ok := data.(*moduleList)
	if !ok || l == nil {
		return formats.VersionListing{}, false
	}
	return formats.VersionListing{Packages: []formats.ListedPackage{{
		Name: l.module, Versions: l.versions, Covers: func(v string) bool { return !version.IsPseudo(v) },
	}}}, true
}

// DeletedVersions implements [formats.VersionLister]: the proxy's 404 or 410 for a version's .info is the deletion of that version, and
// for a module's @v/list the deletion of the module, every version with it; @latest names no version of its own.
func (remoteAdapter) DeletedVersions(p formats.Path, _ string) (string, string, bool) {
	c, ok := parse(p.Path)
	switch {
	case !ok:
		return "", "", false
	case c.kind == kindList:
		return c.module, "", true
	case c.kind == kindInfo && c.canonical():
		return c.module, c.version, true
	}
	return "", "", false
}
