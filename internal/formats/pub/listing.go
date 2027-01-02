package pub

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
)

// The listing of a package (R-PUB-007, Q-PUB-14): rendered from rows at each request by renderListing, which the remote's rewrite
// (R-PUB-015) and the virtual's merge (R-PUB-018) call as well, and served by writeDoc with an ETag of its bytes.

// Entry is a version's object of a listing.
type Entry struct {
	// Version is the version as the repository records it, whatever the pubspec writes (Q-PUB-60, Q-PUB-61).
	Version   string
	Retracted bool
	// ArchiveURL is the absolute address of the archive (R-PUB-002).
	ArchiveURL string
	// SHA256 is the archive's; zero leaves the member out, as a remote serves a version whose upstream listing names none until it
	// stored the archive (R-PUB-015).
	SHA256 [32]byte
	// Pubspec is the pubspec as JSON (Q-PUB-7).
	Pubspec json.RawMessage
	// Published is when the version was committed; zero leaves the member out.
	Published time.Time
}

// Listing is what a package's listing is rendered from.
type Listing struct {
	Name string
	// Discontinued and ReplacedBy are the package's discontinuation (R-PUB-012); ReplacedBy "" names none.
	Discontinued bool
	ReplacedBy   string
	// AdvisoriesUpdated is the hour the advisories of the package are answered as of (R-PUB-020), nil for none: the client then asks no
	// advisories.
	AdvisoriesUpdated *time.Time
	// Versions are the versions the caller may read, in pub's order, the oldest first; at least one.
	Versions []Entry
	// Partial says that a member of a virtual repository could not be asked (R-REPO-019 step 7): the listing is not kept by a shared
	// cache.
	Partial bool
	// Restricted says that a remote member's part is cut to what it stores, since the caller may not fill it (R-AUTHZ-008): the listing is
	// not kept by a shared cache either. It is asked for a caller without a credential alone, whose listing such a cache may keep.
	Restricted bool
}

// renderListing renders a listing in the members' order of the repository specification v2 (R-PUB-007): name, isDiscontinued and
// replacedBy where the package is discontinued, advisoriesUpdated where there is one, latest and versions. latest is the object of
// pubver.Primary over the versions not retracted, over all of them where every version is retracted.
func renderListing(l Listing) ([]byte, error) {
	if len(l.Versions) == 0 {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "pub: a listing of "+l.Name+" without a version")
	}
	latest, err := latestOf(l.Versions)
	if err != nil {
		return nil, err
	}
	b := append([]byte(`{"name":`), jsonString(l.Name)...)
	if l.Discontinued {
		b = append(b, `,"isDiscontinued":true`...)
		if l.ReplacedBy != "" {
			b = append(append(b, `,"replacedBy":`...), jsonString(l.ReplacedBy)...)
		}
	}
	if l.AdvisoriesUpdated != nil {
		b = append(append(b, `,"advisoriesUpdated":`...), jsonString(timeText(*l.AdvisoriesUpdated))...)
	}
	b = appendEntry(append(b, `,"latest":`...), l.Versions[latest])
	b = append(b, `,"versions":[`...)
	for i, e := range l.Versions {
		if i > 0 {
			b = append(b, ',')
		}
		b = appendEntry(b, e)
	}
	return append(b, "]}"...), nil
}

// latestOf is the index of the listing's latest version (R-PUB-003): pub's primary version of those not retracted, of all where every
// version is retracted.
func latestOf(es []Entry) (int, error) {
	pick := func(withRetracted bool) (int, error) {
		var vs []pubver.Version
		var at []int
		for i, e := range es {
			if e.Retracted && !withRetracted {
				continue
			}
			v, err := pubver.Parse(e.Version)
			if err != nil {
				return 0, errs.E(errs.Internal, errs.CodeInternal, "pub: the stored version "+e.Version+" does not read", errs.WithCause(err))
			}
			vs, at = append(vs, v), append(at, i)
		}
		p, ok := pubver.Primary(vs)
		if !ok {
			return -1, nil
		}
		for j, v := range vs {
			if v.String() == p.String() {
				return at[j], nil
			}
		}
		return -1, nil
	}
	i, err := pick(false)
	if err == nil && i < 0 {
		i, err = pick(true)
	}
	return i, err
}

// appendEntry appends a version's object: version, retracted, archive_url, archive_sha256 where there is one, pubspec and published.
func appendEntry(b []byte, e Entry) []byte {
	b = append(append(b, `{"version":`...), jsonString(e.Version)...)
	b = append(append(b, `,"retracted":`...), strconv.FormatBool(e.Retracted)...)
	b = append(append(b, `,"archive_url":`...), jsonString(e.ArchiveURL)...)
	if e.SHA256 != ([32]byte{}) {
		b = append(append(append(b, `,"archive_sha256":"`...), hex.EncodeToString(e.SHA256[:])...), '"')
	}
	b = append(append(b, `,"pubspec":`...), e.Pubspec...)
	if !e.Published.IsZero() {
		b = append(append(b, `,"published":`...), jsonString(timeText(e.Published))...)
	}
	return append(b, '}')
}

// timeText is a time as the listing writes it: UTC, RFC 3339 with the fraction of the microseconds PostgreSQL keeps.
func timeText(t time.Time) string { return t.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano) }

// jsonString is a string as JSON, without the escapes of HTML's characters, as Dart's jsonEncode writes it.
func jsonString(s string) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s) // a string always encodes
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}

// Cache-Control of a listing and a version's document (R-PUB-007): a shared cache may keep for a minute the one every caller without a
// credential gets (keptPublic); every other is revalidated each time, which the ETag makes a 304.
const (
	docPrivate = "no-cache"
	docPublic  = "public, max-age=60"
)

// writeDoc writes a document of the API (R-PUB-007, R-PUB-008): application/vnd.pub.v2+json with a strong ETag of its bytes, which
// covers the package's revision, the advisory state, the caller's view and the address the document names; If-None-Match answers 304.
func writeDoc(w http.ResponseWriter, rq *formats.Request, body []byte, public bool) error {
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:]) + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Vary", "Accept")
	if public {
		h.Set("Cache-Control", docPublic)
	} else {
		h.Set("Cache-Control", docPrivate)
	}
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Type", mediaAPI)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, err := w.Write(body)
	return err
}

// ifNoneMatch reports whether an If-None-Match names the ETag, weakly compared (RFC 9110 section 13.1.2).
func ifNoneMatch(header, etag string) bool {
	for _, c := range strings.Split(header, ",") {
		c = strings.TrimSpace(c)
		if c == "*" || strings.TrimPrefix(c, "W/") == etag {
			return true
		}
	}
	return false
}
