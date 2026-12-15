package qname

import "strings"

// The segments of a repository key in an escaped path, counted from 0 after the leading "/": /files/<project>/<key> and
// /api/<format>/<project>/<key>. Matrix parameters stand only there (storage.md R-STOR-009).
const (
	FilesKeySegment = 2
	APIKeySegment   = 3
)

// CutPathMatrix removes the matrix parameters from segment n of an escaped path, counted from 0 after the leading "/", and
// returns the path without them and the parameters, the text after the segment's first ";" as received:
// "/api/maven/web/maven-local;build.number=17/a/b.jar" with n 3 is "/api/maven/web/maven-local/a/b.jar" and "build.number=17".
// ok is false, and the path is returned as it is, for a path with fewer segments or whose segment has no ";". A repository key
// holds no ";" (INV-5), so the key ends there; a file name with ";" is never cut. It is the one cut of matrix parameters: the
// dispatcher, the raw handler, the rate limiter, the limits and a Bastion read an address with them the same way.
func CutPathMatrix(escaped string, n int) (path, params string, ok bool) {
	parts := strings.SplitN(escaped, "/", n+3)
	if len(parts) < n+2 {
		return escaped, "", false
	}
	key, params, found := strings.Cut(parts[n+1], ";")
	if !found {
		return escaped, "", false
	}
	parts[n+1] = key
	return strings.Join(parts, "/"), params, true
}

// CutAddressMatrix removes the matrix parameters after the repository key of an /api/<format>/ address whose format takes them,
// as takes reports from the format's facts (catalog.Facts.MatrixParameters, formats/maven.md Q-MVN-51). Every other path is
// returned as it is, ok false: an /api/ address of another format, where a key with ";" stays no key, and /files/, whose
// readers decide by the method (storage.md R-STOR-009).
func CutAddressMatrix(escaped string, takes func(format string) bool) (string, bool) {
	tail, ok := strings.CutPrefix(escaped, "/"+string(FamilyAPI)+"/")
	if !ok || takes == nil {
		return escaped, false
	}
	format, _, _ := strings.Cut(tail, "/")
	if !ValidFormat(format) || !takes(format) {
		return escaped, false
	}
	path, _, ok := CutPathMatrix(escaped, APIKeySegment)
	return path, ok
}
