// Package metadata renders the maven-metadata.xml documents Quader computes (formats/maven.md R-MVN-010): the artifact's level with its
// versions, `latest` and `release`; a snapshot version's level with its newest build and, per classifier and extension, the newest build
// holding such a file; and a group's level with its plugin prefixes. The input is what the rows hold; the rules of Q-MVN-10 and Q-MVN-11
// are applied here, so the same rows render the same bytes in any order. Read reads an upstream's document for a remote (R-MVN-014).
//
// The bytes are what Maven's own writer (MetadataXpp3Writer of maven-repository-metadata 3.10.3) writes of the same model: its element
// order, two spaces of indent, its escapes, a newline at the end.
//
// It is a leaf: it imports the format's version and layout leaves, untrusted's XML reader and the standard library only.
package metadata

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/formats/maven2/version"
)

// ModelVersion is the model version every document names.
const ModelVersion = "1.1.0"

// Errors of Render.
var (
	// ErrEmpty is a document with nothing to list: its level answers 404 (R-MVN-010).
	ErrEmpty = errors.New("the document lists nothing")
	// ErrInvalid is an input no document can carry.
	ErrInvalid = errors.New("not a value of a Maven metadata document")
)

// timeLayout is `lastUpdated`'s and `updated`'s form, UTC.
const timeLayout = "20060102150405"

// Document is what one maven-metadata.xml carries. A folder can be several levels at once (layout.Document): the artifact's and the
// group's levels share a document, as the model allows; an artifact's level and a snapshot version's cannot, as both fill `versioning`.
type Document struct {
	Artifact *Artifact
	Snapshot *Snapshot
	Plugins  []Plugin
}

// Artifact is the artifact's level: every version of `groupId:artifactId` that holds a file.
type Artifact struct {
	GroupID, ArtifactID string
	// Versions may repeat a version, as the members of a virtual repository do; it is listed once, with its latest Updated.
	Versions []Version
}

// Version is a version of the artifact's level and when its newest file was stored.
type Version struct {
	Version string
	Updated time.Time
}

// Snapshot is a snapshot version's level: the files of its builds.
type Snapshot struct {
	GroupID, ArtifactID string
	// Version is the snapshot version, `4.3-SNAPSHOT`.
	Version string
	Files   []BuildFile
}

// BuildFile is a file of a snapshot build, by its classifier and extension, and when it was stored.
type BuildFile struct {
	Classifier, Extension string
	Build                 layout.Build
	Updated               time.Time
}

// Plugin is a plugin prefix of the group's level, read from the plugin's `goalPrefix` (Q-MVN-12).
type Plugin struct {
	Prefix, ArtifactID, Name string
}

// Render writes the document. A level is left out when it is nil or empty; a document with no level answers ErrEmpty. A value the model
// cannot carry (a version that is no version, a build without a stamp, text that is no UTF-8) answers an error under ErrInvalid.
//
//   - The artifact's level lists its versions once each in R-MVN-004's order; `latest` is the highest of them, `release` the highest that
//     is no snapshot, and `lastUpdated` the latest Updated (Q-MVN-11).
//   - The snapshot version's level names the build with the highest number as `snapshot`, and per classifier and extension the newest
//     build holding such a file, the main files first, then by classifier and extension (Q-MVN-10); `lastUpdated` is the latest Updated
//     of its files.
//   - The group's level lists one plugin per prefix, the first given, ordered by prefix.
func Render(d Document) ([]byte, error) {
	if d.Artifact != nil && len(d.Artifact.Versions) == 0 {
		d.Artifact = nil
	}
	if d.Snapshot != nil && len(d.Snapshot.Files) == 0 {
		d.Snapshot = nil
	}
	if d.Artifact == nil && d.Snapshot == nil && len(d.Plugins) == 0 {
		return nil, ErrEmpty
	}
	if d.Artifact != nil && d.Snapshot != nil {
		return nil, fmt.Errorf("%w: a document is an artifact's or a snapshot version's, not both", ErrInvalid)
	}
	w := &writer{}
	w.line(0, `<?xml version="1.0" encoding="UTF-8"?>`)
	w.line(0, `<metadata modelVersion="`+ModelVersion+`">`)
	var err error
	switch {
	case d.Artifact != nil:
		err = w.artifact(d.Artifact)
	case d.Snapshot != nil:
		err = w.snapshot(d.Snapshot)
	}
	if err == nil && len(d.Plugins) > 0 {
		err = w.plugins(d.Plugins)
	}
	if err == nil {
		err = w.err
	}
	if err != nil {
		return nil, err
	}
	w.line(0, "</metadata>")
	return w.buf.Bytes(), nil
}

// Newest is the newest build's file of a classifier and extension: the file a read by the base-version name answers (R-MVN-008).
func Newest(files []BuildFile, classifier, extension string) (BuildFile, bool) {
	var best BuildFile
	found := false
	for _, f := range files {
		if f.Classifier == classifier && f.Extension == extension && (!found || newer(f, best)) {
			best, found = f, true
		}
	}
	return best, found
}

// newer orders two files of one kind: the later build, then the later Updated.
func newer(a, b BuildFile) bool {
	if c := a.Build.Compare(b.Build); c != 0 {
		return c > 0
	}
	return a.Updated.After(b.Updated)
}

func (w *writer) coordinates(g, a string) {
	w.element(1, "groupId", g)
	w.element(1, "artifactId", a)
}

func (w *writer) artifact(a *Artifact) error {
	if err := checkCoordinates(a.GroupID, a.ArtifactID); err != nil {
		return err
	}
	updated := map[string]time.Time{}
	for _, v := range a.Versions {
		if err := version.Check(v.Version); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		if t, ok := updated[v.Version]; !ok || v.Updated.After(t) {
			updated[v.Version] = v.Updated
		}
	}
	vs := make([]string, 0, len(updated))
	var last time.Time
	for v, t := range updated {
		vs = append(vs, v)
		last = later(last, t)
	}
	version.Sort(vs)
	release := ""
	for _, v := range slices.Backward(vs) {
		if !version.IsSnapshot(v) {
			release = v
			break
		}
	}
	w.coordinates(a.GroupID, a.ArtifactID)
	w.line(1, "<versioning>")
	w.element(2, "latest", vs[len(vs)-1])
	if release != "" {
		w.element(2, "release", release)
	}
	w.line(2, "<versions>")
	for _, v := range vs {
		w.element(3, "version", v)
	}
	w.line(2, "</versions>")
	w.element(2, "lastUpdated", stamp(last))
	w.line(1, "</versioning>")
	return nil
}

type fileKind struct{ classifier, extension string }

func (w *writer) snapshot(s *Snapshot) error {
	if err := checkCoordinates(s.GroupID, s.ArtifactID); err != nil {
		return err
	}
	base, ok := version.Base(s.Version)
	if err := version.Check(s.Version); err != nil || !ok {
		return fmt.Errorf("%w: %q is no snapshot version", ErrInvalid, s.Version)
	}
	kinds := map[fileKind]BuildFile{}
	var newest layout.Build
	var last time.Time
	for _, f := range s.Files {
		if f.Build.IsZero() || f.Extension == "" || !plain(f.Classifier) || !plain(f.Extension) {
			return fmt.Errorf("%w: a snapshot's file needs a build stamp and an extension, %+v", ErrInvalid, f)
		}
		k := fileKind{f.Classifier, f.Extension}
		if have, ok := kinds[k]; !ok || newer(f, have) {
			kinds[k] = f
		}
		if f.Build.Compare(newest) > 0 {
			newest = f.Build
		}
		last = later(last, f.Updated)
	}
	order := slices.SortedFunc(func(yield func(fileKind) bool) {
		for k := range kinds {
			if !yield(k) {
				return
			}
		}
	}, func(a, b fileKind) int {
		return cmp.Or(cmp.Compare(a.classifier, b.classifier), cmp.Compare(a.extension, b.extension))
	})
	w.coordinates(s.GroupID, s.ArtifactID)
	w.line(1, "<versioning>")
	w.element(2, "lastUpdated", stamp(last))
	w.line(2, "<snapshot>")
	w.element(3, "timestamp", newest.Timestamp())
	w.element(3, "buildNumber", strconv.Itoa(newest.Number))
	w.line(2, "</snapshot>")
	w.line(2, "<snapshotVersions>")
	for _, k := range order {
		f := kinds[k]
		w.line(3, "<snapshotVersion>")
		if k.classifier != "" {
			w.element(4, "classifier", k.classifier)
		}
		w.element(4, "extension", k.extension)
		w.element(4, "value", base+"-"+f.Build.String())
		w.element(4, "updated", stamp(f.Updated))
		w.line(3, "</snapshotVersion>")
	}
	w.line(2, "</snapshotVersions>")
	w.line(1, "</versioning>")
	w.element(1, "version", s.Version)
	return nil
}

func (w *writer) plugins(ps []Plugin) error {
	seen := map[string]bool{}
	var kept []Plugin
	for _, p := range ps {
		if p.Prefix == "" || p.ArtifactID == "" {
			return fmt.Errorf("%w: a plugin needs a prefix and an artifact ID, %+v", ErrInvalid, p)
		}
		if !seen[p.Prefix] {
			seen[p.Prefix] = true
			kept = append(kept, p)
		}
	}
	slices.SortStableFunc(kept, func(a, b Plugin) int { return strings.Compare(a.Prefix, b.Prefix) })
	w.line(1, "<plugins>")
	for _, p := range kept {
		w.line(2, "<plugin>")
		if p.Name != "" {
			w.element(3, "name", p.Name)
		}
		w.element(3, "prefix", p.Prefix)
		w.element(3, "artifactId", p.ArtifactID)
		w.line(2, "</plugin>")
	}
	w.line(1, "</plugins>")
	return nil
}

func checkCoordinates(g, a string) error {
	if g == "" || a == "" || !plain(g) || !plain(a) {
		return fmt.Errorf("%w: coordinates %q:%q", ErrInvalid, g, a)
	}
	return nil
}

// plain reports whether s needs no escape: the characters of the layout's segments and versions.
func plain(s string) bool {
	for i := range len(s) {
		if !plainByte(s[i]) {
			return false
		}
	}
	return true
}

func plainByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("._+-", c) >= 0
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func stamp(t time.Time) string { return t.UTC().Format(timeLayout) }

// escape is the escape of Maven's writer: `&` and `<`, and the `>` of a `]]>`.
func escape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	return strings.ReplaceAll(s, "]]>", "]]&gt;")
}

// writer writes the document's lines; the first text that no XML document can carry is kept as its error.
type writer struct {
	buf bytes.Buffer
	err error
}

func (w *writer) line(depth int, s string) {
	for range depth {
		w.buf.WriteString("  ")
	}
	w.buf.WriteString(s)
	w.buf.WriteByte('\n')
}

func (w *writer) element(depth int, name, text string) {
	if w.err == nil && !xmlText(text) {
		w.err = fmt.Errorf("%w: <%s> %q is no XML text", ErrInvalid, name, text)
	}
	w.line(depth, "<"+name+">"+escape(text)+"</"+name+">")
}

// xmlText reports whether s is UTF-8 of XML 1.0's characters, with no carriage return a reader would fold.
func xmlText(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		switch {
		case r == '\t' || r == '\n':
		case r < 0x20 || r == 0xFFFE || r == 0xFFFF || r >= 0xD800 && r <= 0xDFFF:
			return false
		}
	}
	return true
}
