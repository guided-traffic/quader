package pub

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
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
	// at is where entries holds each version.
	at map[string]int
	// left counts the versions left out: no version pub reads, no absolute archive_url, an archive_sha256 of another shape, no pubspec or
	// one of another package or version.
	left int
}

// entry finds the version as written: what a path, a row and a held version name.
func (l *upstreamListing) entry(version string) (upstreamEntry, bool) {
	i, ok := l.at[version]
	if !ok {
		return upstreamEntry{}, false
	}
	return l.entries[i], true
}

// asked finds the version a question names, in its canonical form or as a person typed it (R-CUR-006): the version as written, else the
// first listed one equal to it by pub's equality.
func (l *upstreamListing) asked(version string) (upstreamEntry, bool) {
	if e, ok := l.entry(version); ok {
		return e, true
	}
	want, err := pubver.Parse(version)
	if err != nil {
		return upstreamEntry{}, false
	}
	for _, e := range l.entries {
		if v, err := pubver.Parse(e.version); err == nil && pubver.Equal(v, want) {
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
func notAListing(name, why string, opts ...errs.Option) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError,
		"The upstream's answer for "+name+" is no listing of pub's repository API: "+why+".", opts...)
}

// maxListedVersions is the most versions of a listing a remote reads (Q-ARCH-1588): the longest found on pub.dev,
// syncfusion_flutter_charts', has 402 [V-live]. It is lower than the lines of other formats' files, since a fill writes one row of the URL
// map per version. A variable so that a unit test passes it with a few versions.
var maxListedVersions = 50_000

// listedVersionCost is what a kept version costs beside its texts, with the slices and maps its caller makes of it, an estimate from their
// sizes; chargeStep is how much is charged at a time.
const (
	listedVersionCost = 1024
	chargeStep        = 64 << 10
)

// readMeter charges what readUpstreamListing keeps to the replica's memory guard; the caller releases it when it is done with the listing.
func readMeter(ctx context.Context) *workmem.Meter { return workmem.NewMeter(ctx, chargeStep) }

// readUpstreamListing reads an upstream's listing of name (R-PUB-014, R-PUB-015): a JSON object whose name is the package's as asked and
// whose versions are a list of at most maxListedVersions, read one at a time and charged to m with the listing rendered of them. A version
// the remote cannot serve is left out and counted: one whose version pub does not read, without an absolute http or https archive_url, with
// an archive_sha256 that is no SHA-256 in hexadecimal, or whose pubspec is no object or states another package or version (statesItself). A version named twice is read once, its first object;
// a member of the listing named twice counts as the last one, as dart pub reads it. replacedBy is kept where the package is discontinued
// and it names a package.
func readUpstreamListing(m *workmem.Meter, doc []byte, name string) (*upstreamListing, error) {
	// The nesting alone: the walk counts the versions, whose number the refusal then names.
	if err := untrusted.CheckJSONLevels(doc, 0, untrusted.Limits{}); err != nil {
		return nil, notAListing(name, "it is nested too deeply", errs.WithCause(err))
	}
	var named *string
	var replacedBy string
	var charge error // the memory guard's refusal, which says nothing about the document
	l := &upstreamListing{name: name}
	versions := false
	dec := json.NewDecoder(bytes.NewReader(doc))
	err := untrusted.WalkObject(dec, maxListedVersions, func(key string) error {
		switch key {
		case "name":
			return dec.Decode(&named)
		case "isDiscontinued":
			return dec.Decode(&l.discontinued)
		case "replacedBy":
			return dec.Decode(&replacedBy)
		case "versions":
			versions = true
			l.entries, l.at, l.left = nil, map[string]int{}, 0
			return untrusted.WalkArray(dec, maxListedVersions, func() error {
				e, ok, err := readUpstreamEntry(dec, name)
				if err != nil {
					return err
				}
				if _, again := l.at[e.version]; !ok || again {
					l.left++
					return nil
				}
				if charge = m.Add(listedVersionCost + int64(len(e.version)+len(e.url)+2*len(e.pubspec))); charge != nil {
					return charge
				}
				l.at[e.version] = len(l.entries)
				l.entries = append(l.entries, e)
				return nil
			})
		}
		return nil
	})
	if err == nil {
		if _, end := dec.Token(); end != io.EOF {
			err = untrusted.Refused("the document holds data after its first value")
		}
	}
	_, over := errs.BoundIs(err, errs.BoundUpstreamListEntries)
	switch {
	case over:
		return nil, notAListing(name, "it has more than "+strconv.Itoa(maxListedVersions)+" versions or members, the most a pub remote reads", errs.WithCause(err))
	case charge != nil:
		return nil, charge
	case err != nil:
		return nil, notAListing(name, "it does not read as a listing", errs.WithCause(err))
	case named == nil || !versions:
		return nil, notAListing(name, "it names no package or no versions")
	case *named != name:
		return nil, notAListing(name, "it is the listing of "+short(*named))
	}
	if l.discontinued && names.Valid(replacedBy) == nil {
		l.replacedBy = replacedBy
	}
	return l, nil
}

// readUpstreamEntry reads dec's next value, one version's object of an upstream's listing of name; ok is false for one the remote cannot
// serve, and err says that the document ends or breaks there.
func readUpstreamEntry(dec *json.Decoder, name string) (e upstreamEntry, ok bool, err error) {
	var in struct {
		Version       string          `json:"version"`
		Retracted     bool            `json:"retracted"`
		ArchiveURL    string          `json:"archive_url"`
		ArchiveSHA256 string          `json:"archive_sha256"`
		Pubspec       json.RawMessage `json:"pubspec"`
		Published     string          `json:"published"`
	}
	if err := dec.Decode(&in); err != nil {
		if typed := (*json.UnmarshalTypeError)(nil); errors.As(err, &typed) { // the value is read past
			return upstreamEntry{}, false, nil
		}
		return upstreamEntry{}, false, err
	}
	if !validVersion(in.Version) {
		return upstreamEntry{}, false, nil
	}
	u, err := url.Parse(in.ArchiveURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return upstreamEntry{}, false, nil //nolint:nilerr // a version without an address is left out
	}
	pubspec := bytes.TrimSpace(in.Pubspec)
	if len(pubspec) < 2 || pubspec[0] != '{' || len(pubspec) > maxPubspecBytes || !statesItself(pubspec, name, in.Version) {
		return upstreamEntry{}, false, nil
	}
	e = upstreamEntry{version: in.Version, retracted: in.Retracted, url: in.ArchiveURL, pubspec: json.RawMessage(pubspec)}
	if in.ArchiveSHA256 != "" {
		sum, err := hex.DecodeString(in.ArchiveSHA256)
		if err != nil || len(sum) != len(e.sha256) {
			return upstreamEntry{}, false, nil //nolint:nilerr // a version of an unreadable checksum is left out
		}
		e.sha256, e.hasSHA = [32]byte(sum), true
	}
	if t, err := time.Parse(time.RFC3339Nano, in.Published); err == nil {
		e.published = t
	}
	return e, true, nil
}

// statesItself says that a listed version's pubspec states the listing's package, as written, and the version it stands under, by pub's
// equality: pub.dev lists 0.0.1 for a pubspec that says 0.0.01 (Q-PUB-60). The client reads both from the pubspec, while Quader decides on
// the entry's version, so a pubspec that says otherwise would show a version nobody decided on (Q-PUB-310). Both members are read by their
// exact names; without one, or with one named twice, the pubspec states neither.
func statesItself(pubspec []byte, name, version string) bool {
	members, err := untrusted.JSONObject(pubspec, untrusted.Limits{}, "name", "version")
	if err != nil {
		return false
	}
	var gotName, gotVersion string
	if json.Unmarshal(members["name"], &gotName) != nil || json.Unmarshal(members["version"], &gotVersion) != nil {
		return false
	}
	got, err := pubver.Parse(gotVersion)
	if err != nil {
		return false
	}
	listed, err := pubver.Parse(version)
	return err == nil && gotName == name && pubver.Equal(got, listed)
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
