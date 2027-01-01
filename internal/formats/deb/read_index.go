package deb

import (
	"context"
	"net/url"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// **Read the index** of a Debian remote (formats/debian.md R-DEB-036, remote-curation.md Q-CUR-270): the archive format lists no suites
// and has no search, so the catalogue searches the indexes the remote has parsed (Q-CUR-16), and a person reads the indexes of a suite,
// a component or an architecture before any client asked for them. The read is a row of the download queue whose subject is the level
// (the level's path as the levels API names it, each part escaped) and whose version is empty; its run reads the release and the
// indexes through the row's upstream and parses them (the data port's ReadIndex).

var _ formats.IndexReader = remoteAdapter{}

// IndexStore is the part of the data port that reads the index of a level.
type IndexStore interface {
	ReadIndex(ctx context.Context, up discover.Upstream, r rows.IndexRead) (rows.IndexReadResult, error)
}

var (
	// suitePartRE is a suite's name, or a flat directory's path below the upstream URL: letters, digits and ._+~- in segments, which a
	// slash separates.
	suitePartRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+~-]*(/[A-Za-z0-9][A-Za-z0-9._+~-]*)*$`)
	// componentRE is a component's name ("main", "non-free-firmware", "updates/main").
	componentRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]*(/[A-Za-z0-9][A-Za-z0-9._+-]*)*$`)
	// architectureRE is an architecture's name.
	architectureRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
)

// maxLevelPart bounds one part of a level the index is read of.
const maxLevelPart = 128

// IndexLevel implements [formats.IndexReader]: a suite, a suite's component, or a component's architecture, each part following the
// archive's naming; the subject is the path as the levels API names it.
func (remoteAdapter) IndexLevel(path []string) (string, bool) {
	if len(path) == 0 || len(path) > 3 {
		return "", false
	}
	res := []*regexp.Regexp{suitePartRE, componentRE, architectureRE}
	parts := make([]string, len(path))
	for i, p := range path {
		if len(p) > maxLevelPart || !res[i].MatchString(p) {
			return "", false
		}
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/"), true
}

// firstSuite is the suite a first lookup reads of a preset's archive (remote-curation.md Q-CUR-298): Debian's current stable release
// by its alias, which follows each release without a change here, and Ubuntu's current LTS release, the one its probes name; of an
// archive of old releases one of them; empty for a preset of no such suite.
func firstSuite(preset string) string {
	switch preset {
	case "debian":
		return "stable"
	case "debian-security":
		return "stable-security"
	case "ubuntu", "ubuntu-ports":
		return ubuntuSuite
	case "ubuntu-security":
		return ubuntuSuite + "-security"
	case "debian-archive":
		return debianOldSuite
	case "ubuntu-old-releases":
		return ubuntuOldSuite
	}
	return ""
}

// firstIndex is the level a first lookup reads (Q-CUR-297, Q-CUR-298): the first suite of deb.mirror.suites, else the suite of the
// remote's preset; nil for an archive of no preset and without mirror suites, whose suites the protocol does not list. A read of the
// suite takes deb.mirror's components and architectures (ReadIndex).
func firstIndex(u discover.Upstream) []string {
	if s := SettingsOf(u.Settings()).Mirror.Suites; len(s) > 0 {
		if _, ok := (remoteAdapter{}).IndexLevel(s[:1]); ok {
			return s[:1]
		}
	}
	for _, p := range upstreamPresets() {
		if suite := firstSuite(p.ID); suite != "" && discover.SameUpstream(u.Base(), p.URL) {
			return []string{suite}
		}
	}
	return nil
}

// levelOfSubject reads a row's subject back into the level's path.
func levelOfSubject(subject string) ([]string, bool) {
	var path []string
	for _, p := range strings.Split(subject, "/") {
		v, err := url.PathUnescape(p)
		if err != nil {
			return nil, false
		}
		path = append(path, v)
	}
	if s, ok := (remoteAdapter{}).IndexLevel(path); !ok || s != subject {
		return nil, false
	}
	return path, true
}

// ReadIndex implements [formats.IndexReader]: the release directory of the suite, and the Packages indexes of the component and the
// architecture the level names, or, where it names none, of the remote's deb.mirror.components and deb.mirror.architectures (by default
// main and amd64), each with the architecture all and the component's English translation.
func (a remoteAdapter) ReadIndex(ctx context.Context, u discover.Upstream, subject string) (files, parsed int, bytes int64, err error) {
	path, ok := levelOfSubject(subject)
	if !ok {
		return 0, 0, 0, errs.RefusedField(errs.InvalidValue("/name", errs.ReasonUnknown, "The index of "+subject+" is no level a Debian remote reads."))
	}
	st, ok := a.f.mirrorStoreOfBound().(IndexStore)
	ider, ok2 := u.(discover.RepositoryIDer)
	if !ok || !ok2 {
		return 0, 0, 0, errs.E(errs.Internal, errs.CodeInternal, "The Debian format has no data port to read the index into.")
	}
	m := SettingsOf(u.Settings()).Mirror
	r := rows.IndexRead{RepoID: ider.RepositoryID(), Dir: suiteDir(path[0]), Components: m.Components, Architectures: m.Architectures}
	if len(path) > 1 {
		r.Components = []string{path[1]}
	}
	if len(path) > 2 {
		r.Architectures = []string{path[2]}
	}
	res, err := st.ReadIndex(ctx, u, r)
	return res.Indexes, res.Parsed, res.Bytes, err
}
