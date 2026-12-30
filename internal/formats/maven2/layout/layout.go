// Package layout reads a path below a repository's root in the Maven 2 layout (formats/maven.md R-MVN-003): the file of a release or
// of a snapshot build with its coordinates, build, classifier and extension; the base-version name of a snapshot's file (R-MVN-008); the
// maven-metadata.xml of a folder with the levels it can be (R-MVN-010); an sbt plugin's file by its legacy name (R-MVN-029); and the
// checksum files and the `.asc` signature beside them.
//
//	<g>/<a>/<v>/<a>-<v>[-<c>].<ext>[.asc][.<sha1|md5|sha256|sha512>]        a release's file
//	<g>/<a>/<base>-SNAPSHOT/<a>-<base>-<yyyyMMdd.HHmmss>-<n>[-<c>].<ext>[…]  a snapshot build's file
//	<g>/<a>/<base>-SNAPSHOT/<a>-<base>-SNAPSHOT[-<c>].<ext>[…]               a snapshot's base-version name
//	<g>/<n>_2.12_1.0/<v>/<n>-<v>[-<c>].<ext>[…]                              a release's file by an sbt plugin's legacy name (also _2.10_0.13)
//	<folder>/maven-metadata.xml[.<sha1|md5|sha256|sha512>]                   a document
//
// The parse is exact: a path is read one way or refused, and Path.String writes it back as it came.
//
// It is a leaf that names no format: it imports the version leaf beside it and the standard library only, so that the formats maven
// and generic read a path one way (formats/generic.md R-GENERIC-012, ADR-523).
package layout

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/maven2/version"
)

// MaxSegmentBytes bounds a segment of a path: a folder or a file name, the ending of a checksum file not counted (R-MVN-003).
const MaxSegmentBytes = 255

// MaxPackageBytes bounds a package's name, `groupId:artifactId` (R-MVN-003, Q-MVN-64): the longest name a claim, a pin rule or any other
// pattern can name.
const MaxPackageBytes = 1024

// MetadataName is the name of a document.
const MetadataName = "maven-metadata.xml"

// ErrInvalidPath is under every error of a path outside the layout. A path whose version folder is no version is refused with an
// error under version.ErrInvalid instead.
var ErrInvalidPath = errors.New("outside the Maven 2 layout")

// ErrPackageTooLong is under the error of a path whose package name crosses MaxPackageBytes, beside ErrInvalidPath. The error does not
// quote the path, which has more than a thousand bytes.
var ErrPackageTooLong = errors.New("the package name groupId:artifactId is longer than " + strconv.Itoa(MaxPackageBytes) + " bytes")

// checksums are the checksum files a path may name beside a file or a document, by their extension (R-MVN-012).
var checksums = [...]string{"sha1", "md5", "sha256", "sha512"}

// doubleExtensions are the extensions of two parts, read whole (R-MVN-003).
var doubleExtensions = [...]string{"tar.gz", "tar.bz2", "tar.xz"}

// pluginSuffixes end the artifact ID of an sbt plugin whose release's files may carry the legacy name (R-MVN-029): sbt 1's and sbt 0.13's.
var pluginSuffixes = [...]string{"_2.12_1.0", "_2.10_0.13"}

// Kind is what a path names.
type Kind int

// The kinds of a path.
const (
	// KindFile is a file of a release or of a snapshot build.
	KindFile Kind = iota + 1
	// KindSnapshotName is a snapshot's file by its base-version name, `<a>-<base>-SNAPSHOT[-<c>].<ext>` (R-MVN-008): read as the
	// newest build that holds such a file, never stored.
	KindSnapshotName
	// KindDocument is a maven-metadata.xml.
	KindDocument
	// KindLegacyPluginName is a release's file of an sbt plugin by its legacy name, `<g>/<n>_2.12_1.0/<v>/<n>-<v>[-<c>].<ext>` or the
	// same below `<n>_2.10_0.13` (R-MVN-029): a file of the version of its folder, which a remote fetches and a local refuses (Q-MVN-58).
	KindLegacyPluginName
)

// Coordinates are a version's group ID, artifact ID and version.
type Coordinates struct {
	GroupID, ArtifactID, Version string
}

// Package is `groupId:artifactId`, the name of the package (Q-MVN-2).
func (c Coordinates) Package() string { return c.GroupID + ":" + c.ArtifactID }

// packageTooLong reports whether the package's name crosses MaxPackageBytes.
func (c Coordinates) packageTooLong() bool {
	return len(c.GroupID)+len(":")+len(c.ArtifactID) > MaxPackageBytes
}

// Build is the stamp of a snapshot build, `20261213.101500-7`: its time in UTC to the second and its number (R-MVN-008).
type Build struct {
	Time   time.Time
	Number int
}

// IsZero reports whether b is no build: the file of a release or a base-version name.
func (b Build) IsZero() bool { return b.Number == 0 }

// Timestamp is the build's time as a stamp writes it: `20261213.101500`.
func (b Build) Timestamp() string { return b.Time.UTC().Format(stampTime) }

// String is the stamp: `20261213.101500-7`.
func (b Build) String() string { return b.Timestamp() + "-" + strconv.Itoa(b.Number) }

// Compare orders builds as the snapshot orders them: by number, then by time.
func (b Build) Compare(o Build) int {
	if b.Number != o.Number {
		if b.Number < o.Number {
			return -1
		}
		return 1
	}
	return b.Time.Compare(o.Time)
}

// stampTime is the layout of a stamp's time.
const stampTime = "20060102.150405"

// maxBuildDigits bounds a build number: nine digits fit an int everywhere.
const maxBuildDigits = 9

// ParseBuild reads a stamp, `20261213.101500-7`: eight digits, a dot, six digits of a time that exists, a hyphen and a number from 1
// without a leading zero. The stamp is the client's, and Quader writes it back as it came.
func ParseBuild(s string) (Build, error) {
	b, rest, ok := cutBuild(s)
	if !ok || rest != "" {
		return Build{}, fmt.Errorf("%w: %q is not a build stamp", ErrInvalidPath, s)
	}
	return b, nil
}

// cutBuild reads a stamp at the start of s and returns the rest.
func cutBuild(s string) (Build, string, bool) {
	const timeLen = len(stampTime)
	if len(s) < timeLen+2 || s[timeLen] != '-' || !digits(s[:8]) || s[8] != '.' || !digits(s[9:timeLen]) {
		return Build{}, "", false
	}
	t, err := time.Parse(stampTime, s[:timeLen])
	if err != nil {
		return Build{}, "", false
	}
	end := timeLen + 1
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	num := s[timeLen+1 : end]
	if num == "" || num[0] == '0' || len(num) > maxBuildDigits {
		return Build{}, "", false
	}
	n, _ := strconv.Atoi(num) // nine digits at most
	return Build{Time: t, Number: n}, s[end:], true
}

func digits(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// File is a file of the layout: a version's coordinates, the build of a snapshot's file (zero for a release's file and a base-version
// name), its classifier and its extension, and whether it is named by an sbt plugin's legacy name.
type File struct {
	Coordinates
	Build      Build
	Classifier string
	Extension  string
	// Legacy names the file by the artifact ID without its plugin suffix (KindLegacyPluginName); only a release's file of an artifact
	// whose ID ends in one of the suffixes is so named.
	Legacy bool
}

// Name is the file's name: `<a>-<v>[-<c>].<ext>`, `<a>-<base>-<stamp>[-<c>].<ext>` for a build's, `<n>-<v>[-<c>].<ext>` for a legacy
// name.
func (f File) Name() string {
	var b strings.Builder
	if n, ok := pluginName(f.ArtifactID); ok && f.Legacy {
		b.WriteString(n)
	} else {
		b.WriteString(f.ArtifactID)
	}
	b.WriteByte('-')
	if base, ok := version.Base(f.Version); ok && !f.Build.IsZero() {
		b.WriteString(base)
		b.WriteByte('-')
		b.WriteString(f.Build.String())
	} else {
		b.WriteString(f.Version)
	}
	if f.Classifier != "" {
		b.WriteByte('-')
		b.WriteString(f.Classifier)
	}
	b.WriteByte('.')
	b.WriteString(f.Extension)
	return b.String()
}

// Folder is the version's folder: `<g>/<a>/<v>`.
func (c Coordinates) Folder() string {
	return strings.ReplaceAll(c.GroupID, ".", "/") + "/" + c.ArtifactID + "/" + c.Version
}

// Path is the file's path below the root.
func (f File) Path() string { return f.Folder() + "/" + f.Name() }

// Document is a maven-metadata.xml by the levels its folder can be (R-MVN-010). One folder can be several: `org/acme` is the group
// `org.acme` and the artifact `org:acme`; which of them holds anything is the rows' to say.
type Document struct {
	// Folder is the document's folder below the root.
	Folder string
	// Group is the folder read as a group ID (the group level), empty when a segment is no group segment.
	Group string
	// Artifact is the folder read as an artifact's (the artifact level), without a version; zero when the folder has one segment or
	// its segments are no group and artifact.
	Artifact Coordinates
	// Snapshot is the folder read as a snapshot version's (the snapshot version's level), zero unless its last segment is a snapshot
	// version.
	Snapshot Coordinates
}

// Path is a path of the layout.
type Path struct {
	Kind Kind
	// File is the file a KindFile, KindSnapshotName or KindLegacyPluginName path names, or whose signature or checksum file it names.
	File File
	// Document is the document of a KindDocument path.
	Document Document
	// Signature is true for the `.asc` beside File, or the checksum file of that `.asc`.
	Signature bool
	// Checksum is the extension of a checksum file (sha1, md5, sha256, sha512) beside the file, its signature or the document; empty for the file, the
	// signature or the document itself.
	Checksum string
}

// String writes the path back below the root.
func (p Path) String() string {
	var s string
	if p.Kind == KindDocument {
		s = p.Document.Folder + "/" + MetadataName
	} else {
		s = p.File.Path()
		if p.Signature {
			s += ".asc"
		}
	}
	if p.Checksum != "" {
		s += "." + p.Checksum
	}
	return s
}

// Parse reads a path below the repository's root (no leading slash). A path outside the layout, the root's archetype-catalog.xml and
// the folders `.index` and `.meta` among them (Q-MVN-3), is refused with an error under ErrInvalidPath; one whose version folder is no
// version (R-MVN-004) with an error under version.ErrInvalid.
func Parse(p string) (Path, error) {
	segs := strings.Split(p, "/")
	if len(segs) < 2 || segs[0] == ".index" || segs[0] == ".meta" {
		return Path{}, invalid(p, "not below a group's folder")
	}
	base, sum := cutChecksum(segs[len(segs)-1])
	if len(base) > MaxSegmentBytes {
		return Path{}, invalid(p, "the file name is longer than 255 bytes")
	}
	if base == MetadataName {
		d, err := parseDocument(segs[:len(segs)-1])
		if err != nil {
			return Path{}, refused(p, err)
		}
		return Path{Kind: KindDocument, Document: d, Checksum: sum}, nil
	}
	out := Path{Kind: KindFile, Checksum: sum}
	if b, ok := strings.CutSuffix(base, ".asc"); ok {
		base, out.Signature = b, true
	}
	f, kind, err := parseFile(segs, base)
	if err != nil {
		return Path{}, refused(p, err)
	}
	out.File, out.Kind = f, kind
	return out, nil
}

// refused is the error of Parse for what a reader of the folders or the file name refused at p.
func refused(p string, err error) error {
	switch {
	case errors.Is(err, version.ErrInvalid):
		return err
	case errors.Is(err, ErrPackageTooLong):
		return fmt.Errorf("%w: %w", ErrInvalidPath, err)
	}
	return invalid(p, err.Error())
}

func invalid(p, why string) error {
	return fmt.Errorf("%w: %q: %s", ErrInvalidPath, p, why)
}

// cutChecksum splits a checksum file's extension off a name.
func cutChecksum(name string) (string, string) {
	for _, sum := range checksums {
		if base, ok := strings.CutSuffix(name, "."+sum); ok {
			return base, sum
		}
	}
	return name, ""
}

// parseDocument reads a document's folder by every level it can be. A level whose package name crosses MaxPackageBytes is none, a group
// that leaves no room for an artifact ID of one byte included.
func parseDocument(folder []string) (Document, error) {
	n := len(folder)
	d := Document{Folder: strings.Join(folder, "/")}
	long := false
	fits := func(c Coordinates) bool {
		over := c.packageTooLong()
		long = long || over
		return !over
	}
	if groupSegments(folder) {
		if g := strings.Join(folder, "."); fits(Coordinates{GroupID: g, ArtifactID: "a"}) {
			d.Group = g
		}
	}
	if n >= 2 && groupSegments(folder[:n-1]) && artifactSegment(folder[n-1]) {
		if c := (Coordinates{GroupID: strings.Join(folder[:n-1], "."), ArtifactID: folder[n-1]}); fits(c) {
			d.Artifact = c
		}
	}
	if n >= 3 && groupSegments(folder[:n-2]) && artifactSegment(folder[n-2]) && version.Check(folder[n-1]) == nil &&
		version.IsSnapshot(folder[n-1]) {
		if c := (Coordinates{GroupID: strings.Join(folder[:n-2], "."), ArtifactID: folder[n-2], Version: folder[n-1]}); fits(c) {
			d.Snapshot = c
		}
	}
	switch {
	case d.Group != "" || d.Artifact.ArtifactID != "" || d.Snapshot.ArtifactID != "":
		return d, nil
	case long:
		return Document{}, ErrPackageTooLong
	}
	return Document{}, errors.New("the folder is no group, artifact or snapshot version")
}

// parseFile reads `<g>/<a>/<v>/<name>`, name without its checksum and signature extensions.
func parseFile(segs []string, name string) (File, Kind, error) {
	n := len(segs)
	if n < 4 {
		return File{}, 0, errors.New("a file lies below a group, an artifact and a version")
	}
	group, a, v := segs[:n-3], segs[n-3], segs[n-2]
	if !groupSegments(group) || !artifactSegment(a) {
		return File{}, 0, errors.New("a group or artifact folder is not 1 to 255 letters, digits, _ and - (and . in an artifact ID)")
	}
	if err := version.Check(v); err != nil {
		return File{}, 0, err
	}
	if buildVersion(v) {
		return File{}, 0, errors.New("a build's files lie in its snapshot version's folder")
	}
	if !nameBytes(name) {
		return File{}, 0, errors.New("the file name is not letters, digits and . _ + -")
	}
	f := File{Coordinates: Coordinates{GroupID: strings.Join(group, "."), ArtifactID: a, Version: v}}
	if f.packageTooLong() {
		return File{}, 0, ErrPackageTooLong
	}
	kind := KindFile
	rest, ok := strings.CutPrefix(name, a+"-"+v)
	if base, snapshot := version.Base(v); snapshot && ok {
		kind = KindSnapshotName
	} else if snapshot {
		var stamped bool
		if rest, stamped = strings.CutPrefix(name, a+"-"+base+"-"); stamped {
			f.Build, rest, ok = cutBuild(rest)
		}
		if !stamped || !ok {
			return File{}, 0, errors.New("a snapshot's file is named <artifact>-<base>-<yyyyMMdd.HHmmss>-<n>")
		}
	} else if !ok {
		n, plugin := pluginName(a)
		if rest, ok = strings.CutPrefix(name, n+"-"+v); !plugin || !ok {
			return File{}, 0, errors.New("the file name does not start with <artifact>-<version>")
		}
		f.Legacy, kind = true, KindLegacyPluginName
	}
	var err error
	if f.Classifier, f.Extension, err = classifierAndExtension(rest); err != nil {
		return File{}, 0, err
	}
	return f, kind, nil
}

// pluginName is an sbt plugin's artifact ID without its suffix, the name its legacy files start with; ok is false for an artifact ID
// that ends in no plugin suffix or is the suffix alone.
func pluginName(a string) (string, bool) {
	for _, s := range pluginSuffixes {
		if n, ok := strings.CutSuffix(a, s); ok && n != "" {
			return n, true
		}
	}
	return "", false
}

// buildVersion reports whether a version folder is a build's version, `4.3-20261213.101500-7`: Maven reads such a version in the folder
// of `4.3-SNAPSHOT`, so no client names a folder by it.
func buildVersion(v string) bool {
	for i := strings.IndexByte(v, '-'); i > 0; {
		if _, rest, ok := cutBuild(v[i+1:]); ok && rest == "" {
			return true
		}
		j := strings.IndexByte(v[i+1:], '-')
		if j < 0 {
			return false
		}
		i += 1 + j
	}
	return false
}

// classifierAndExtension splits what follows `<a>-<v>` or the stamp: `.<ext>` or `-<c>.<ext>`, the extension the longest of the
// double extensions or the text after the last dot.
func classifierAndExtension(rest string) (string, string, error) {
	ext := ""
	for _, d := range doubleExtensions {
		if strings.HasSuffix(rest, "."+d) {
			ext = d
			break
		}
	}
	if ext == "" {
		if i := strings.LastIndexByte(rest, '.'); i >= 0 {
			ext = rest[i+1:]
		}
	}
	if ext == "" || ext == "asc" || slices.Contains(checksums[:], ext) {
		return "", "", errors.New("the file name has no extension of its own")
	}
	head := rest[:len(rest)-len(ext)-1]
	switch {
	case head == "":
		return "", ext, nil
	case len(head) > 1 && head[0] == '-':
		return head[1:], ext, nil
	}
	return "", "", errors.New("the file name is not <artifact>-<version>[-<classifier>].<extension>")
}

// groupSegments reports whether every segment is a group's: 1 to 255 bytes of letters, digits, `_` and `-`. A dot never stands in a group
// folder: Maven writes the dots of a group ID as slashes, so `org.acme/lib` is no path of `org.acme:lib`.
func groupSegments(segs []string) bool {
	for _, s := range segs {
		if s == "" || len(s) > MaxSegmentBytes || strings.Contains(s, ".") || !segmentBytes(s) {
			return false
		}
	}
	return len(segs) > 0
}

// artifactSegment reports whether s is an artifact ID: 1 to 255 bytes of letters, digits, `.`, `_` and `-`, not `.` or `..`.
func artifactSegment(s string) bool {
	return s != "" && s != "." && s != ".." && len(s) <= MaxSegmentBytes && segmentBytes(s)
}

func segmentBytes(s string) bool {
	for i := range len(s) {
		if !segmentByte(s[i]) {
			return false
		}
	}
	return true
}

func segmentByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-'
}

// nameBytes reports whether a file name is letters, digits, `.`, `_`, `+` and `-`.
func nameBytes(s string) bool {
	return s != "" && segmentBytes(strings.ReplaceAll(s, "+", "_"))
}
