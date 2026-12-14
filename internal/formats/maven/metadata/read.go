package metadata

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/formats/maven2/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Upstream is what a maven-metadata.xml an upstream wrote says (formats/maven.md R-MVN-014): the levels a remote reads of it. Read keeps
// what Maven's reader would use and passes over what no client reads; a value Quader's writer could not carry is left out, never
// refused, so that one odd entry of an upstream does not cost a remote the whole document.
type Upstream struct {
	GroupID, ArtifactID, Version string
	// Versions are the artifact level's versions, each valid version once, in the document's order.
	Versions []string
	// LastUpdated is the document's `lastUpdated`, zero when it names none or one that is no stamp.
	LastUpdated time.Time
	// Snapshot is the snapshot version's level, nil when the document names neither `snapshot` nor `snapshotVersions`.
	Snapshot *UpstreamSnapshot
	// Plugins are the group level's plugin prefixes, each with a prefix and an artifact ID.
	Plugins []Plugin
}

// UpstreamSnapshot is a snapshot version's level as an upstream wrote it.
type UpstreamSnapshot struct {
	// Build is `snapshot`'s timestamp and build number, zero when it names none (Maven 3 writes both).
	Build layout.Build
	// Files are `snapshotVersions`: per classifier and extension the build that holds such a file.
	Files []BuildFile
}

// raw is the model of the document as encoding/xml reads it.
type raw struct {
	XMLName    xml.Name `xml:"metadata"`
	GroupID    string   `xml:"groupId"`
	ArtifactID string   `xml:"artifactId"`
	Version    string   `xml:"version"`
	Versioning struct {
		LastUpdated string   `xml:"lastUpdated"`
		Versions    []string `xml:"versions>version"`
		Snapshot    *struct {
			Timestamp   string `xml:"timestamp"`
			BuildNumber string `xml:"buildNumber"`
		} `xml:"snapshot"`
		SnapshotVersions []struct {
			Classifier string `xml:"classifier"`
			Extension  string `xml:"extension"`
			Value      string `xml:"value"`
			Updated    string `xml:"updated"`
		} `xml:"snapshotVersions>snapshotVersion"`
	} `xml:"versioning"`
	Plugins []struct {
		Name       string `xml:"name"`
		Prefix     string `xml:"prefix"`
		ArtifactID string `xml:"artifactId"`
	} `xml:"plugins>plugin"`
}

// Read reads an upstream's document within untrusted's XML bounds (R-ARCH-028). A body that is no XML document with the root
// `metadata` is refused with an error under ErrInvalid; inside one, a version that is no version (R-MVN-004), a snapshot entry without a
// stamp of the snapshot's base version and a plugin without a prefix or an artifact ID are left out.
func Read(data []byte, l untrusted.Limits) (*Upstream, error) {
	var r raw
	if err := untrusted.UnmarshalXML(data, l, &r); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	u := &Upstream{
		GroupID: strings.TrimSpace(r.GroupID), ArtifactID: strings.TrimSpace(r.ArtifactID), Version: strings.TrimSpace(r.Version),
		LastUpdated: parseStamp(r.Versioning.LastUpdated),
	}
	seen := map[string]bool{}
	for _, v := range r.Versioning.Versions {
		v = strings.TrimSpace(v)
		if version.Check(v) == nil && !seen[v] {
			seen[v] = true
			u.Versions = append(u.Versions, v)
		}
	}
	if s := r.Versioning.Snapshot; s != nil || len(r.Versioning.SnapshotVersions) > 0 {
		u.Snapshot = &UpstreamSnapshot{}
		if s != nil {
			u.Snapshot.Build = stampBuild(s.Timestamp, s.BuildNumber)
		}
		base, _ := version.Base(u.Version)
		for _, sv := range r.Versioning.SnapshotVersions {
			value, ext := strings.TrimSpace(sv.Value), strings.TrimSpace(sv.Extension)
			stamp, ok := strings.CutPrefix(value, base+"-")
			b, err := layout.ParseBuild(stamp)
			if base == "" || !ok || err != nil || ext == "" {
				continue
			}
			u.Snapshot.Files = append(u.Snapshot.Files, BuildFile{
				Classifier: strings.TrimSpace(sv.Classifier), Extension: ext, Build: b, Updated: parseStamp(sv.Updated),
			})
		}
	}
	for _, p := range r.Plugins {
		p := Plugin{Prefix: strings.TrimSpace(p.Prefix), ArtifactID: strings.TrimSpace(p.ArtifactID), Name: strings.TrimSpace(p.Name)}
		if p.Prefix != "" && p.ArtifactID != "" && plain(p.Prefix) && plain(p.ArtifactID) {
			u.Plugins = append(u.Plugins, p)
		}
	}
	return u, nil
}

// SnapshotBuild is the build a snapshot's base-version name of the classifier and extension reads in an upstream's snapshot version's
// document (R-MVN-008): the newest of `snapshotVersions` that holds such a file, else, for a document that names no
// `snapshotVersions` (Maven 2's), the build `snapshot` names. ok is false for a document that names neither.
func (u *Upstream) SnapshotBuild(classifier, extension string) (layout.Build, bool) {
	if u == nil || u.Snapshot == nil {
		return layout.Build{}, false
	}
	if len(u.Snapshot.Files) > 0 {
		f, ok := Newest(u.Snapshot.Files, classifier, extension)
		return f.Build, ok
	}
	return u.Snapshot.Build, !u.Snapshot.Build.IsZero()
}

// parseStamp reads `lastUpdated` and `updated`, `yyyyMMddHHmmss` in UTC; zero for anything else.
func parseStamp(s string) time.Time {
	t, err := time.Parse(timeLayout, strings.TrimSpace(s))
	if err != nil {
		return time.Time{}
	}
	return t
}

// stampBuild reads `snapshot`'s timestamp and build number as a build; zero when either is no part of a stamp.
func stampBuild(timestamp, number string) layout.Build {
	n, err := strconv.Atoi(strings.TrimSpace(number))
	if err != nil || n < 1 {
		return layout.Build{}
	}
	b, err := layout.ParseBuild(strings.TrimSpace(timestamp) + "-" + strconv.Itoa(n))
	if err != nil {
		return layout.Build{}
	}
	return b
}
