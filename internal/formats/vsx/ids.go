package vsx

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
)

// The gallery's identifiers (R-VSX-009): an extension's extensionId is the UUID of version 5 of its folded ID (names.ExtensionUUID), the
// same in every repository and installation and kept by nobody. An ExtensionId criterion is resolved here:
//
//	the UUID of an extension the repository holds a row of ─▶ that extension, derived from the rows' IDs, no upstream request
//	any other UUID (Open VSX's, of an extension installed from open-vsx.org)
//	   ─▶ the upstream's api/v2/-/query?extensionUuid=<uuid>, stored as the document api/v2/-/query/-/uuid/<uuid> (Q-VSX-51): read once,
//	      kept for the metadata period like every document, an answer that names no extension kept as such
//
// The answer names the extension by the UUID the editor asked with, so that VS Code, which compares extensions by their UUID where both
// sides carry one, takes it for the extension it holds.

// uuidPrefix is the stored path of the upstream's answer for a UUID, below the folder of the pages: "-" is no namespace Open VSX takes,
// so no extension's page shares it.
const uuidPrefix = pathQueryV2 + "/-/uuid/"

// uuidPath is the stored path of the upstream's answer for a UUID in its canonical form.
func uuidPath(u string) string { return uuidPrefix + u }

// parseUUIDPath reads the UUID of a stored path of uuidPath's form.
func parseUUIDPath(p string) (string, bool) {
	u, ok := strings.CutPrefix(p, uuidPrefix)
	if !ok {
		return "", false
	}
	c, ok := canonicalUUID(u)
	return c, ok && c == u
}

// isUUIDQuery tells the stored path of the upstream's answer for a UUID.
func isUUIDQuery(p formats.Path) bool {
	_, ok := parseUUIDPath(p.Path)
	return ok && !p.Folder
}

// uuidQuery is the query of api/v2/-/query that asks the upstream for the extension of the UUID of a stored path: its newest version
// alone, as one object names the extension.
func uuidQuery(p formats.Path) url.Values {
	u, _ := parseUUIDPath(p.Path)
	return url.Values{"extensionUuid": {u}, "size": {"1"}}
}

// canonicalUUID reads a UUID in its textual form, 8-4-4-4-12 hexadecimal digits, in lower case; ok is false for anything else.
func canonicalUUID(s string) (string, bool) {
	if len(s) != 36 {
		return "", false
	}
	for i := range len(s) {
		c := s[i]
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return "", false
			}
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
		default:
			return "", false
		}
	}
	return strings.ToLower(s), true
}

// uuidAnswer is what the upstream's answer for a UUID says: the extension of its first object.
type uuidAnswer struct {
	Extensions []struct {
		Namespace string `json:"namespace"`
		Name      string `json:"name"`
	} `json:"extensions"`
}

// foreignExtension reads the stored answer for a UUID: the extension it names, ok false for one that names none or no valid ID.
func foreignExtension(doc []byte) (extension, bool) {
	var a uuidAnswer
	if json.Unmarshal(doc, &a) != nil || len(a.Extensions) == 0 {
		return extension{}, false
	}
	return extensionOf(a.Extensions[0].Namespace, a.Extensions[0].Name)
}

// ownUUIDs maps the UUIDs given that are Quader's UUID of an extension the repository holds a row of to that extension: one read of the
// rows' IDs, a hash each, no upstream request. The others are left out.
func ownUUIDs(ctx context.Context, st Store, repoID int64, uuids []string) (map[string]extension, error) {
	out := map[string]extension{}
	if len(uuids) == 0 {
		return out, nil
	}
	want := make(map[string]bool, len(uuids))
	for _, u := range uuids {
		want[u] = true
	}
	folded, err := st.Folded(ctx, nil, repoID)
	if err != nil {
		return nil, err
	}
	for _, id := range folded {
		ns, name, _ := strings.Cut(id, ".")
		if u := names.ExtensionUUID(names.ID{Namespace: ns, Name: name}); want[u] {
			if e, ok := extensionOf(ns, name); ok {
				out[u] = e
			}
		}
	}
	return out, nil
}

// foreignUUID resolves a UUID Quader did not issue through the upstream's answer, stored once (R-VSX-009): found is false where the
// upstream names no extension for it.
func foreignUUID(ctx context.Context, rq *formats.Request, u string) (extension, bool, error) {
	doc, found, err := document(ctx, rq.Host, rq, uuidPath(u))
	if err != nil || !found {
		return extension{}, false, err
	}
	e, ok := foreignExtension(doc)
	return e, ok, nil
}
