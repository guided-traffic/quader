package pub

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
)

// The listing of a remote (R-PUB-015, Q-PUB-20): the upstream's listing as the remote stores it, read into what the remote can serve
// (readUpstreamListing), and the listing it serves, rendered by renderListing from the upstream's versions and the versions the remote
// holds that the upstream no longer names (rewriteListing).
//
//	upstream listing ─▶ readUpstreamListing: name, isDiscontinued, replacedBy; per version version, retracted, archive_url,
//	                    archive_sha256, pubspec, published; a version the remote cannot serve left out
//	                 ─▶ rewriteListing: + the held rows, archive_url on Quader, the stored archive's SHA-256, latest computed,
//	                    advisoriesUpdated dropped ─▶ renderListing

// maxPubspecBytes bounds a version's pubspec in an upstream's listing: the most a version's row keeps (00319_pub.sql).
const maxPubspecBytes = 1 << 20

// upstreamEntry is a version's object of an upstream's listing that the remote can serve.
type upstreamEntry struct {
	version   string
	retracted bool
	// url is the archive's absolute address at the upstream, the URL map's row of the archive (R-PUB-014).
	url string
	// sha256 is the listing's archive_sha256; hasSHA is false where the listing names none.
	sha256    [32]byte
	hasSHA    bool
	pubspec   json.RawMessage
	published time.Time
}

// upstreamListing is an upstream's listing as the remote reads it.
type upstreamListing struct {
	name         string
	discontinued bool
	replacedBy   string
	// entries are the versions the remote can serve, each once, in the listing's order.
	entries []upstreamEntry
	// left counts the versions left out: no version pub reads, no absolute archive_url, an archive_sha256 of another shape, no pubspec.
	left int
}

// entry finds the version as written.
func (l *upstreamListing) entry(version string) (upstreamEntry, bool) {
	for _, e := range l.entries {
		if e.version == version {
			return e, true
		}
	}
	return upstreamEntry{}, false
}

// listed returns the versions the listing names, and those of them it marks retracted.
func (l *upstreamListing) listed() rows.Listed {
	out := rows.Listed{Discontinued: l.discontinued, ReplacedBy: l.replacedBy, Versions: make([]string, 0, len(l.entries))}
	for _, e := range l.entries {
		out.Versions = append(out.Versions, e.version)
		if e.retracted {
			out.Retracted = append(out.Retracted, e.version)
		}
	}
	return out
}

// notAListing is the 502 of an upstream document that is no listing of the package: nothing is stored, the stored listing stays.
func notAListing(name, why string) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError,
		"The upstream's answer for "+name+" is no listing of pub's repository API: "+why+".")
}

// readUpstreamListing reads an upstream's listing of name (R-PUB-014, R-PUB-015): a JSON object whose name is the package's as asked and
// whose versions are a list. A version the remote cannot serve is left out and counted: one whose version pub does not read, without an
// absolute http or https archive_url, with an archive_sha256 that is no SHA-256 in hexadecimal, or whose pubspec is no object. A version
// named twice is read once, its first object. replacedBy is kept where the package is discontinued and it names a package.
func readUpstreamListing(doc []byte, name string) (*upstreamListing, error) {
	var in struct {
		Name           *string           `json:"name"`
		IsDiscontinued bool              `json:"isDiscontinued"`
		ReplacedBy     string            `json:"replacedBy"`
		Versions       []json.RawMessage `json:"versions"`
	}
	if err := json.Unmarshal(doc, &in); err != nil {
		return nil, notAListing(name, "it does not read as a listing")
	}
	switch {
	case in.Name == nil || in.Versions == nil:
		return nil, notAListing(name, "it names no package or no versions")
	case *in.Name != name:
		return nil, notAListing(name, "it is the listing of "+short(*in.Name))
	}
	l := &upstreamListing{name: name, discontinued: in.IsDiscontinued, entries: make([]upstreamEntry, 0, len(in.Versions))}
	if in.IsDiscontinued && names.Valid(in.ReplacedBy) == nil {
		l.replacedBy = in.ReplacedBy
	}
	seen := make(map[string]bool, len(in.Versions))
	for _, raw := range in.Versions {
		e, ok := readUpstreamEntry(raw)
		if !ok || seen[e.version] {
			l.left++
			continue
		}
		seen[e.version] = true
		l.entries = append(l.entries, e)
	}
	return l, nil
}

// readUpstreamEntry reads one version's object of an upstream's listing; ok is false for one the remote cannot serve.
func readUpstreamEntry(raw json.RawMessage) (upstreamEntry, bool) {
	var in struct {
		Version       string          `json:"version"`
		Retracted     bool            `json:"retracted"`
		ArchiveURL    string          `json:"archive_url"`
		ArchiveSHA256 string          `json:"archive_sha256"`
		Pubspec       json.RawMessage `json:"pubspec"`
		Published     string          `json:"published"`
	}
	if json.Unmarshal(raw, &in) != nil || !validVersion(in.Version) {
		return upstreamEntry{}, false
	}
	u, err := url.Parse(in.ArchiveURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return upstreamEntry{}, false
	}
	pubspec := bytes.TrimSpace(in.Pubspec)
	if len(pubspec) < 2 || pubspec[0] != '{' || len(pubspec) > maxPubspecBytes {
		return upstreamEntry{}, false
	}
	e := upstreamEntry{version: in.Version, retracted: in.Retracted, url: in.ArchiveURL, pubspec: json.RawMessage(pubspec)}
	if in.ArchiveSHA256 != "" {
		sum, err := hex.DecodeString(in.ArchiveSHA256)
		if err != nil || len(sum) != len(e.sha256) {
			return upstreamEntry{}, false
		}
		e.sha256, e.hasSHA = [32]byte(sum), true
	}
	if t, err := time.Parse(time.RFC3339Nano, in.Published); err == nil {
		e.published = t
	}
	return e, true
}

// rewriteListing is the listing a remote serves (R-PUB-015, R-PUB-016) of the versions kept names, which the caller reads (readable):
// the upstream's versions with archive_url on Quader (archiveURL), then the versions the remote holds that the upstream's listing no
// longer names, from their rows (Q-REPO-494). A version the remote stored states its stored archive's SHA-256, any other the listing's,
// and none where the listing names none. The retraction and the discontinuation are the upstream's, the rows' where the upstream has no
// listing; latest is renderListing's over what is served, and the upstream's advisoriesUpdated is never carried: Quader's own is
// R-PUB-020's. The versions are in pub's order, the oldest first.
func rewriteListing(name string, up *upstreamListing, pkg rows.Package, stored []rows.Version, kept map[string]bool, archiveURL func(string) string) Listing {
	l := Listing{Name: name, Discontinued: pkg.Discontinued, ReplacedBy: pkg.ReplacedBy}
	if up != nil {
		l.Discontinued, l.ReplacedBy = up.discontinued, up.replacedBy
	}
	byVersion := make(map[string]rows.Version, len(stored))
	for _, r := range stored {
		byVersion[r.Version] = r
	}
	upstream := map[string]bool{}
	if up != nil {
		for _, e := range up.entries {
			upstream[e.version] = true
			if !kept[e.version] {
				continue
			}
			entry := Entry{Version: e.version, Retracted: e.retracted, ArchiveURL: archiveURL(e.version), Pubspec: e.pubspec, Published: e.published}
			if r, ok := byVersion[e.version]; ok {
				entry.SHA256 = r.SHA256
			} else if e.hasSHA {
				entry.SHA256 = e.sha256
			}
			l.Versions = append(l.Versions, entry)
		}
	}
	for _, r := range stored {
		if upstream[r.Version] || !kept[r.Version] {
			continue
		}
		l.Versions = append(l.Versions, Entry{
			Version: r.Version, Retracted: r.Retracted, ArchiveURL: archiveURL(r.Version), SHA256: r.SHA256, Pubspec: r.Pubspec,
			Published: r.PublishedAt,
		})
	}
	slices.SortStableFunc(l.Versions, func(a, b Entry) int { return pubver.CompareStrings(a.Version, b.Version) })
	return l
}

// short cuts a text an upstream sent to what a message quotes of it.
func short(s string) string {
	if len(s) <= 64 {
		return s
	}
	n := 64
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}
