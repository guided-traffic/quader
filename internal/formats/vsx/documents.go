package vsx

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/platform"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/formats/vsx/version"
)

// The upstream's documents a remote reads (R-VSX-012) [V-live: open-vsx.org, 2026-12-21]:
//
//	api/<ns>/<ext>                     one version's object: namespace, name, version, targetPlatform, timestamp, preRelease, displayName,
//	                                   files {download, sha256, signature, publicKey, …}, engines, dependencies, bundledExtensions, …
//	api/v2/-/query?…&includeAllVersions=true&size=100&offset=<n>
//	                                   {"offset", "totalSize", "extensions": [one such object per version and target platform]}
//
// Members Quader does not read are left alone; a member it reads of another type makes the document no document of its kind (502,
// the stored copy stays).

// maxAnswerBytes bounds a JSON document of the upstream a remote holds in memory: a page of 100 versions of a large extension is about
// 400 KB [V-live: ms-python.python].
const maxAnswerBytes = 8 << 20

// maxFileDocBytes bounds a .sha256 and a key, which are a line and a PEM block.
const maxFileDocBytes = 64 << 10

// upstreamObject is one version's object of the upstream.
type upstreamObject struct {
	Namespace      string            `json:"namespace"`
	Name           string            `json:"name"`
	Version        string            `json:"version"`
	TargetPlatform string            `json:"targetPlatform"`
	Timestamp      string            `json:"timestamp"`
	PreRelease     bool              `json:"preRelease"`
	DisplayName    string            `json:"displayName"`
	Files          map[string]string `json:"files"`
	// DownloadSizes is the size of the .vsix by platform, where the upstream lists it (R-VSX-018).
	DownloadSizes map[string]int64 `json:"downloadSizes"`
	Engines       map[string]any   `json:"engines"`
	Dependencies  []reference      `json:"dependencies"`
	Bundled       []reference      `json:"bundledExtensions"`
	ExtensionKind []string         `json:"extensionKind"`
	// The facts of R-VSX-025 the screens show, kept as the upstream wrote them.
	Description          json.RawMessage `json:"description"`
	License              json.RawMessage `json:"license"`
	Homepage             json.RawMessage `json:"homepage"`
	Repository           json.RawMessage `json:"repository"`
	Bugs                 json.RawMessage `json:"bugs"`
	Categories           json.RawMessage `json:"categories"`
	Tags                 json.RawMessage `json:"tags"`
	Verified             json.RawMessage `json:"verified"`
	Deprecated           json.RawMessage `json:"deprecated"`
	Replacement          json.RawMessage `json:"replacement"`
	NamespaceDisplayName json.RawMessage `json:"namespaceDisplayName"`
	// PublishedBy is the upstream's publisher account, which Theia reads beside the verified mark (R-VSX-010).
	PublishedBy json.RawMessage `json:"publishedBy"`
}

// reference is an extension a version depends on or bundles: Open VSX writes {"namespace", "extension"}.
type reference struct {
	Namespace string `json:"namespace"`
	Extension string `json:"extension"`
}

// UnmarshalJSON reads a reference as Open VSX writes it, or as the ID in a string, which another registry of its API may write.
func (r *reference) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		r.Namespace, r.Extension, _ = strings.Cut(s, ".")
		return nil
	}
	type plain reference
	return json.Unmarshal(b, (*plain)(r))
}

// upstreamPage is a page of the upstream's version list: its members offset, totalSize and extensions.
type upstreamPage struct {
	Offset     int
	TotalSize  int
	Extensions []upstreamObject
}

// notADocument is the 502 of an upstream answer that is no document of its kind: nothing is stored, the stored copy stays.
func notADocument(what string, err error) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's "+what+" is no document Open VSX writes.", errs.WithCause(err))
}

// readObject reads an extension's document and holds it to the extension of its path.
func readObject(e extension, doc []byte) (upstreamObject, error) {
	var o upstreamObject
	if err := json.Unmarshal(doc, &o); err != nil {
		return upstreamObject{}, notADocument("document of "+e.id(), err)
	}
	if err := o.of(e); err != nil {
		return upstreamObject{}, notADocument("document of "+e.id(), err)
	}
	return o, nil
}

// readPage reads a page of an extension's versions and holds each object to the extension and the page to its offset. A page of more
// than pageSize entries, which is what a remote asks for, is refused with its bound (remote-curation.md R-CUR-034).
func readPage(e extension, offset int, doc []byte) (upstreamPage, error) {
	pg, err := decodePage(doc)
	if err != nil {
		return upstreamPage{}, notADocument("list of the versions of "+e.id(), err)
	}
	if pg.Offset != offset || pg.TotalSize < 0 {
		return upstreamPage{}, notADocument("list of the versions of "+e.id(), errs.E(errs.Invalid, errs.CodeInvalid, "it answers another offset than the one asked for"))
	}
	for _, o := range pg.Extensions {
		if err := o.of(e); err != nil {
			return upstreamPage{}, notADocument("list of the versions of "+e.id(), err)
		}
	}
	return pg, nil
}

// decodePage reads a page's members by their exact names, each once, and its list entry by entry: an entry of three bytes is an object
// of about 500 in memory, so entry pageSize+1 is refused before it is decoded.
func decodePage(doc []byte) (upstreamPage, error) {
	var pg upstreamPage
	dec := json.NewDecoder(bytes.NewReader(doc))
	read := map[string]bool{}
	err := untrusted.WalkObject(dec, untrusted.DefaultLimits().JSONMembers, func(member string) error {
		var err error
		switch member {
		case "offset":
			err = dec.Decode(&pg.Offset)
		case "totalSize":
			err = dec.Decode(&pg.TotalSize)
		case "extensions":
			if bytes.HasPrefix(bytes.TrimLeft(doc[dec.InputOffset():], ": \t\r\n"), []byte("null")) {
				break // as a page without the member: the walk passes the value
			}
			err = untrusted.WalkArray(dec, pageSize, func() error {
				var o upstreamObject
				if err := dec.Decode(&o); err != nil {
					return err
				}
				pg.Extensions = append(pg.Extensions, o)
				return nil
			})
		default:
			return nil
		}
		if err == nil && read[member] {
			err = untrusted.Refused("the page names " + member + " twice")
		}
		read[member] = true
		return err
	})
	if err != nil {
		return upstreamPage{}, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return upstreamPage{}, untrusted.Refused("the page holds data after its first value")
	}
	return pg, nil
}

// of holds an object to the extension asked for, its version and platform to Open VSX's rules.
func (o upstreamObject) of(e extension) error {
	if got, ok := extensionOf(o.Namespace, o.Name); !ok || got != e {
		return errs.E(errs.Invalid, errs.CodeInvalid, "it names the extension "+short(o.Namespace+"."+o.Name))
	}
	if _, err := version.Parse(o.Version); err != nil {
		return err
	}
	_, err := platform.ParseParam(o.TargetPlatform)
	return err
}

// target is the object's target platform: universal where it names none.
func (o upstreamObject) target() platform.Platform {
	tp, _ := platform.ParseParam(o.TargetPlatform) // of has read it
	return tp
}

// downloadSize is the size of the object's .vsix as the upstream lists it, 0 where it lists none.
func (o upstreamObject) downloadSize() int64 {
	return max(o.DownloadSizes[string(o.target())], 0)
}

// location is the .vsix of the object's version and platform.
func (o upstreamObject) location(e extension) location {
	return location{ext: e, version: o.Version, platform: o.target()}
}

// extensionRow is what the object says of its extension.
func (o upstreamObject) extensionRow(e extension) rows.Extension {
	facts, _ := json.Marshal(struct { //nolint:errchkjson // raw messages the decoder accepted encode
		Description          json.RawMessage `json:"description,omitempty"`
		License              json.RawMessage `json:"license,omitempty"`
		Homepage             json.RawMessage `json:"homepage,omitempty"`
		Repository           json.RawMessage `json:"repository,omitempty"`
		Bugs                 json.RawMessage `json:"bugs,omitempty"`
		Categories           json.RawMessage `json:"categories,omitempty"`
		Tags                 json.RawMessage `json:"tags,omitempty"`
		Verified             json.RawMessage `json:"verified,omitempty"`
		Deprecated           json.RawMessage `json:"deprecated,omitempty"`
		Replacement          json.RawMessage `json:"replacement,omitempty"`
		NamespaceDisplayName json.RawMessage `json:"namespaceDisplayName,omitempty"`
		PublishedBy          json.RawMessage `json:"publishedBy,omitempty"`
	}{
		o.Description, o.License, o.Homepage, o.Repository, o.Bugs, o.Categories, o.Tags, o.Verified, o.Deprecated, o.Replacement,
		o.NamespaceDisplayName, o.PublishedBy,
	})
	return rows.Extension{Folded: e.id(), Namespace: o.Namespace, Name: o.Name, DisplayName: o.DisplayName, Facts: facts}
}

// versionRow is what the object says of its version and platform, for the page at path.
func (o upstreamObject) versionRow(page string) rows.Version {
	v := rows.Version{
		Version: o.Version, Platform: string(o.target()), SortKey: version.Key(o.Version), PreRelease: o.PreRelease,
		Dependencies: ids(o.Dependencies), Pack: ids(o.Bundled), Web: o.target() == platform.Web || slices.Contains(o.ExtensionKind, "web"),
		SignatureListed: o.Files["signature"] != "", SHA256Listed: o.Files["sha256"] != "", KeyID: o.keyID(), Page: page,
	}
	if s, ok := o.Engines["vscode"].(string); ok {
		v.Engine = s
	}
	if t, err := time.Parse(time.RFC3339Nano, o.Timestamp); err == nil {
		v.PublishedAt = t.UTC()
	}
	return v
}

// keyID is the ID of the key the object's files.publicKey names: the last segment of its URL, "" for none or one of no key's shape.
func (o upstreamObject) keyID() string {
	raw := o.Files["publicKey"]
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	id := u.Path[strings.LastIndex(u.Path, "/")+1:]
	if !validKeyID(id) {
		return ""
	}
	return id
}

// ids are the IDs of references as written, those that are no ID dropped.
func ids(refs []reference) []string {
	out := make([]string, 0, len(refs))
	for _, r := range refs {
		if id, err := names.ParseID(r.Namespace + "." + r.Extension); err == nil {
			out = append(out, id.String())
		}
	}
	return out
}

// readSHA256 reads a .sha256 file: the hex digest, as its first word.
func readSHA256(doc []byte) ([]byte, bool) {
	fields := bytes.Fields(doc)
	if len(fields) == 0 {
		return nil, false
	}
	sum, err := hex.DecodeString(string(fields[0]))
	if err != nil || len(sum) != 32 {
		return nil, false
	}
	return sum, true
}

// eachPage reads an extension's pages of versions in order through read, which answers found false for a page the upstream does not
// have, and hands each object to visit until visit answers true or the list ends. At most maxPages are read: a list that goes on past
// them is refused with pagesPastBound.
func eachPage(e extension, read func(path string) ([]byte, bool, error), visit func(upstreamObject) bool) error {
	for offset := 0; ; offset += pageSize {
		doc, found, err := read(e.page(offset))
		if err != nil || !found {
			return err
		}
		pg, err := readPage(e, offset, doc)
		if err != nil {
			return err
		}
		for _, o := range pg.Extensions {
			if visit(o) {
				return nil
			}
		}
		if len(pg.Extensions) == 0 || offset+pageSize >= pg.TotalSize {
			return nil
		}
		if offset+pageSize >= pageSize*maxPages {
			return pagesPastBound(e, pg.TotalSize)
		}
	}
}

// pagesPastBound is the 502 of an extension whose pages list more versions and platforms than maxPages hold. The bound is Quader's,
// which a download names as Quader's and does not retry (remote-curation.md R-CUR-034).
func pagesPastBound(e extension, total int) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed,
		"The upstream lists "+strconv.Itoa(total)+" versions and platforms of "+e.id()+", more than the "+
			strconv.Itoa(pageSize*maxPages)+" a VS Code extension remote reads.",
		errs.WithBound(errs.BoundExtensionPageItems, pageSize*maxPages, int64(total)))
}
