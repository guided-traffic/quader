// Package remote holds what the npm format does with the package documents of an
// upstream registry (R-NPM-024 to R-NPM-027): the checks a fetched document passes
// before it is stored, the facts recorded per version, the rewriting of tarball URLs
// onto the serving repository, the abbreviated and single-version forms derived from
// the stored full document, and the upstream request URLs.
//
// The package is a leaf: it works on bytes and plain values, with the standard
// library, errs, manifest, name, semver and rows. The adapter that binds it to the remote
// engine (the registration of the format's remote class) is in the package above.
package remote

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/npm/manifest"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
	"github.com/guided-traffic/quader/internal/formats/npm/semver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// MaxVersions bounds the versions of an upstream's package document (Q-NPM-139): a fill writes a row, and up to one URL mapping, for
// each. renovate, the package of the public registry with the most versions found, listed 6,226 of them on 2026-12-23.
const MaxVersions = 50_000

// maxEntries bounds each other list of the document that is decoded whole, time, dist-tags, maintainers and keywords, and its top-level
// members (Q-NPM-850). time names the versions unpublished since beside the listed ones.
const maxEntries = 2 * MaxVersions

// invalid is the 502 npm_invalid_upstream_document of R-NPM-024.
func invalid(format string, a ...any) error {
	return errs.E(errs.UpstreamFailed, errs.CodeNPMInvalidUpstreamDocument, "The upstream package document is not valid: "+fmt.Sprintf(format, a...))
}

// namedTwice is the refusal of a document that names a top-level member twice: which of two counts is another one for each reader
// (Q-NPM-850).
func namedTwice(member string) error { return invalid("it names the member %s twice", quote(member)) }

// tooMany is the refusal of a document that lists more of what than max: a bound of quader's own, which a failed download names as such
// and does not retry (remote-curation.md R-CUR-034).
func tooMany(max int, what string) error {
	return errs.E(errs.UpstreamFailed, errs.CodeNPMInvalidUpstreamDocument,
		fmt.Sprintf("The upstream package document lists more than %d %s, the most an npm remote reads.", max, what),
		errs.WithBound(errs.BoundUpstreamListEntries, int64(max), int64(max)+1))
}

// Doc is what a document that passed the checks yields: the facts recorded per
// version and the time.modified the stale-copy rule compares.
type Doc struct {
	Name string
	// Modified is time.modified, zero when the document has none or none that parses.
	Modified time.Time
	// Versions are the facts of every version the document lists, in the order of
	// their version numbers as text, so that two fills of one document record alike.
	Versions []rows.RemoteVersion
	// Tarballs maps a version to the tarball URL the document names for it.
	Tarballs map[string]string
	// Search is what npm's search finds the stored document by and shows of it (R-NPM-037): the top-level description, keywords and
	// maintainers, the version latest names with its time and publisher.
	Search rows.SearchSource
}

// versionCost is what a version's facts and its place in Tarballs cost beside their texts.
const versionCost = 384

// Cost is what the document's facts weigh, which its fill holds until its commit (architecture.md Q-ARCH-1566).
func (d *Doc) Cost() int64 {
	n := versionCost * len(d.Versions)
	for i := range d.Versions {
		v := &d.Versions[i]
		n += len(v.Version) + len(v.Integrity) + len(v.Shasum) + len(v.Repository)
	}
	for _, u := range d.Tarballs {
		n += len(u)
	}
	return int64(n)
}

// versionEntry is the part of a version entry the checks read; every other member is
// passed without being kept.
type versionEntry struct {
	Name, Version, Dist, Repository, NpmUser json.RawMessage
}

func (e *versionEntry) members() map[string]*json.RawMessage {
	return map[string]*json.RawMessage{
		"name": &e.Name, "version": &e.Version, "dist": &e.Dist, "repository": &e.Repository, "_npmUser": &e.NpmUser,
	}
}

type distEntry struct {
	Tarball, Integrity, Shasum json.RawMessage
}

func (d *distEntry) members() map[string]*json.RawMessage {
	return map[string]*json.RawMessage{"tarball": &d.Tarball, "integrity": &d.Integrity, "shasum": &d.Shasum}
}

var errNoObject = errors.New("is not an object")

// readMembers reads the members of the object raw into the places their exact names have, each named at most once, as a client reads
// them: encoding/json would take Name for name and the last of two (Q-NPM-850). The others are passed and cost nothing, which is what
// untrusted.JSONObject, a copy of every member, does not do for an entry of any size. raw is one valid JSON value.
func readMembers(raw json.RawMessage, places map[string]*json.RawMessage) error {
	dec := jsontext.NewDecoder(bytes.NewBuffer(raw), jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
	if tok, err := dec.ReadToken(); err != nil || tok.Kind() != jsontext.KindBeginObject {
		return errNoObject
	}
	for dec.PeekKind() != jsontext.KindEndObject {
		tok, err := dec.ReadToken()
		if err != nil {
			return errNoObject
		}
		name := tok.String()
		place, read := places[name]
		if !read {
			if err := dec.SkipValue(); err != nil {
				return errNoObject
			}
			continue
		}
		if *place != nil {
			return fmt.Errorf("has the member %s named twice", name)
		}
		v, err := dec.ReadValue()
		if err != nil {
			return errNoObject
		}
		*place = v.Clone()
	}
	return nil
}

// countEntries refuses the list or object raw, the document's member what, that has more than max entries, before it is decoded. A value
// of another shape has none.
func countEntries(raw json.RawMessage, what string, max int) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var err error
	switch {
	case bytes.HasPrefix(raw, []byte("{")):
		err = untrusted.WalkObject(dec, max, func(string) error { return nil })
	case bytes.HasPrefix(raw, []byte("[")):
		err = untrusted.WalkArray(dec, max, func() error { return nil })
	}
	if _, over := errs.BoundIs(err, errs.BoundUpstreamListEntries); over {
		return tooMany(max, "entries of "+what)
	}
	if err != nil {
		return invalid("it is not valid JSON")
	}
	return nil
}

// Check validates the document r holds against the package name that was requested
// and reads the facts of R-NPM-024. It reads the document once as a stream and keeps
// only the facts; an error is the 502 npm_invalid_upstream_document and the previous
// entry stays.
//
// The checks: valid JSON, a top-level object whose name equals the requested name,
// every versions[v].version equal to v and every versions[v].name equal to the name,
// every dist.tarball an absolute http or https URL, every dist.integrity a
// subresource integrity string, and at most [MaxVersions] versions. A key of versions
// that is no canonical version is read past, whatever its entry holds (Q-NPM-180).
// Members are read by their exact names, and none that is read, at the top none at all,
// is named twice (Q-NPM-850).
func Check(r io.Reader, name string) (*Doc, error) { return check(r, name, MaxVersions, maxEntries) }

func check(r io.Reader, name string, maxVersions, maxEntries int) (*Doc, error) {
	dec := json.NewDecoder(r)
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, invalid("it is not a JSON object")
	}
	doc := &Doc{Tarballs: map[string]string{}}
	seen := map[string]bool{}
	var timeRaw, tagsRaw, descriptionRaw, keywordsRaw, maintainersRaw json.RawMessage
	var versions []rows.RemoteVersion
	publishers := map[string]string{}
	tops := map[string]*json.RawMessage{"time": &timeRaw, "dist-tags": &tagsRaw, "description": &descriptionRaw, "keywords": &keywordsRaw, "maintainers": &maintainersRaw}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, invalid("it is not valid JSON")
		}
		key, _ := keyTok.(string)
		if seen[key] {
			return nil, namedTwice(key)
		}
		if len(seen) == maxEntries {
			return nil, tooMany(maxEntries, "members")
		}
		seen[key] = true
		switch key {
		case "name":
			var s json.RawMessage
			if err := dec.Decode(&s); err != nil {
				return nil, invalid("it is not valid JSON")
			}
			var got string
			if json.Unmarshal(s, &got) != nil || got != name {
				return nil, invalid("its name is not the requested package")
			}
		case "versions":
			if versions, err = readVersions(dec, name, maxVersions, doc.Tarballs, publishers); err != nil {
				return nil, err
			}
		case "time", "dist-tags", "description", "keywords", "maintainers":
			if err := dec.Decode(tops[key]); err != nil {
				return nil, invalid("it is not valid JSON")
			}
			if err := countEntries(*tops[key], key, maxEntries); err != nil {
				return nil, err
			}
		default:
			if err := untrusted.SkipValue(dec); err != nil {
				return nil, invalid("it is not valid JSON")
			}
		}
	}
	if _, err := dec.Token(); err != nil {
		return nil, invalid("it is not valid JSON")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, invalid("it holds more than one JSON value")
	}
	if !seen["name"] {
		return nil, invalid("it has no name")
	}
	doc.Name = name
	times := map[string]string{}
	if len(timeRaw) > 0 {
		var m map[string]json.RawMessage
		if json.Unmarshal(timeRaw, &m) == nil {
			for k, v := range m {
				var s string
				if json.Unmarshal(v, &s) == nil {
					times[k] = s
				}
			}
		}
	}
	doc.Modified = ParseTime(times["modified"])
	for i := range versions {
		versions[i].PublishedAt = ParseTime(times[versions[i].Version])
	}
	doc.Versions = versions
	doc.Search = searchSource(tagsRaw, descriptionRaw, keywordsRaw, maintainersRaw, times, publishers)
	return doc, nil
}

// searchSource is what npm's search reads of a checked document (R-NPM-037): what the members hold where they hold it, nothing where
// they do not; a member of another shape than the registry's is none, never an invalid document.
func searchSource(tags, description, keywords, maintainers json.RawMessage, times, publishers map[string]string) rows.SearchSource {
	var src rows.SearchSource
	var t map[string]json.RawMessage
	if json.Unmarshal(tags, &t) == nil {
		src.Latest, _ = asString(t["latest"])
	}
	src.Description, _ = asString(description)
	src.Keywords = manifest.Keywords(keywords)
	src.Date = ParseTime(times[src.Latest])
	src.Publisher = publishers[src.Latest]
	var ms []json.RawMessage
	_ = json.Unmarshal(maintainers, &ms) //nolint:errcheck // a member of another shape lists no maintainer
	for _, m := range ms {
		var named struct {
			Name string `json:"name"`
		}
		if s, ok := asString(m); ok && s != "" {
			src.Maintainers = append(src.Maintainers, s)
		} else if json.Unmarshal(m, &named) == nil && named.Name != "" {
			src.Maintainers = append(src.Maintainers, named.Name)
		}
	}
	return src
}

// readVersions walks the versions object, decoding each entry on its own so that a
// document of tens of megabytes is never held as a tree. An entry above max refuses the
// document before it is decoded.
func readVersions(dec *json.Decoder, name string, max int, tarballs, publishers map[string]string) ([]rows.RemoteVersion, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, invalid("it is not valid JSON")
	}
	if tok == nil {
		return nil, nil
	}
	if tok != json.Delim('{') {
		return nil, invalid("versions is not an object")
	}
	var out []rows.RemoteVersion
	seen := map[string]bool{}
	var raw json.RawMessage // one buffer for every entry
	for n := 0; dec.More(); n++ {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, invalid("it is not valid JSON")
		}
		v, _ := keyTok.(string)
		if n == max {
			return nil, tooMany(max, "versions")
		}
		if _, ok := semver.ParseCanonical(v); !ok {
			if err := untrusted.SkipValue(dec); err != nil {
				return nil, invalid("it is not valid JSON")
			}
			continue
		}
		var e versionEntry
		if err := dec.Decode(&raw); err != nil {
			return nil, invalid("it is not valid JSON")
		}
		if err := readMembers(raw, e.members()); err != nil {
			return nil, invalid("the entry of version %s %v", quote(v), err)
		}
		if seen[v] {
			return nil, invalid("version %s is listed twice", quote(v))
		}
		seen[v] = true
		if !isString(e.Version, v) {
			return nil, invalid("the entry of version %s names another version", quote(v))
		}
		if !isString(e.Name, name) {
			return nil, invalid("the entry of version %s names another package", quote(v))
		}
		var d distEntry
		if len(e.Dist) == 0 {
			return nil, invalid("version %s has no dist", quote(v))
		}
		if err := readMembers(e.Dist, d.members()); err != nil {
			return nil, invalid("the dist of version %s %v", quote(v), err)
		}
		tarball, ok := asString(d.Tarball)
		if !ok || !absoluteURL(tarball) {
			return nil, invalid("the tarball of version %s is not an absolute http or https URL", quote(v))
		}
		rv := rows.RemoteVersion{Version: v}
		if len(d.Integrity) > 0 && !bytes.Equal(d.Integrity, []byte("null")) {
			s, ok := asString(d.Integrity)
			if !ok || !ValidSRI(s) {
				return nil, invalid("the integrity of version %s is not a subresource integrity string", quote(v))
			}
			rv.Integrity = s
		}
		if s, ok := asString(d.Shasum); ok && validShasum(s) {
			rv.Shasum = strings.ToLower(s)
		}
		// The repository its provenance is held to (signatures.md R-SIG-084): a member that is there but no URL so read holds it to "".
		if len(e.Repository) > 0 && !bytes.Equal(e.Repository, []byte("null")) {
			rv.Repository, rv.NamesRepository = manifest.RepositoryURL(e.Repository), true
		}
		tarballs[v] = tarball
		var publisher json.RawMessage
		if readMembers(e.NpmUser, map[string]*json.RawMessage{"name": &publisher}) == nil {
			if s, ok := asString(publisher); ok && s != "" {
				publishers[v] = s
			}
		}
		out = append(out, rv)
	}
	if _, err := dec.Token(); err != nil {
		return nil, invalid("it is not valid JSON")
	}
	sortVersions(out)
	return out, nil
}

func sortVersions(vs []rows.RemoteVersion) {
	// A plain text order, not SemVer: the facts are keyed by the text and must not
	// depend on the order the upstream listed them in.
	sort.Slice(vs, func(i, j int) bool { return vs[i].Version < vs[j].Version })
}

// quote shows a version text from a hostile document: cut and printable.
func quote(s string) string {
	if len(s) > 64 {
		s = s[:64]
	}
	return fmt.Sprintf("%q", strings.ToValidUTF8(s, "?"))
}

func isString(raw json.RawMessage, want string) bool {
	s, ok := asString(raw)
	return ok && s == want
}

func asString(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 {
		return "", false
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return "", false
	}
	return s, true
}

// absoluteURL reports whether s is an absolute http or https URL with a host.
func absoluteURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// ParseTime reads a time of the time map ("2024-05-01T10:00:00.000Z"); the zero time
// for text that is not one.
func ParseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t.UTC()
}

// ValidSRI reports whether s is a subresource integrity string (W3C SRI): one or more
// whitespace-separated entries "<algorithm>-<base64>[?options]" whose algorithm is
// sha1, sha256, sha384 or sha512 and whose digest has the length of its algorithm.
func ValidSRI(s string) bool {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return false
	}
	for _, f := range fields {
		algo, rest, ok := strings.Cut(f, "-")
		if !ok {
			return false
		}
		sum, _, _ := strings.Cut(rest, "?")
		n, known := map[string]int{"sha1": 20, "sha256": 32, "sha384": 48, "sha512": 64}[algo]
		if !known {
			return false
		}
		raw, err := base64.StdEncoding.DecodeString(sum)
		if err != nil || len(raw) != n {
			return false
		}
	}
	return true
}

// SHA512 returns the sha512 digest an SRI string announces, nil when it has none.
func SHA512(integrity string) []byte {
	for _, f := range strings.Fields(integrity) {
		sum, ok := strings.CutPrefix(f, "sha512-")
		if !ok {
			continue
		}
		sum, _, _ = strings.Cut(sum, "?")
		if raw, err := base64.StdEncoding.DecodeString(sum); err == nil && len(raw) == 64 {
			return raw
		}
	}
	return nil
}

// sriDigest returns the digest of the first field of an SRI string that has the algorithm prefix and the
// length of its algorithm, nil when there is none.
func sriDigest(integrity, algo string, n int) []byte {
	for _, f := range strings.Fields(integrity) {
		sum, ok := strings.CutPrefix(f, algo+"-")
		if !ok {
			continue
		}
		sum, _, _ = strings.Cut(sum, "?")
		if raw, err := base64.StdEncoding.DecodeString(sum); err == nil && len(raw) == n {
			return raw
		}
	}
	return nil
}

// SHA256 returns the sha256 digest an SRI string announces, nil when it has none.
func SHA256(integrity string) []byte { return sriDigest(integrity, "sha256", 32) }

// SHA1Integrity returns the sha1 digest an SRI string announces, nil when it has none.
func SHA1Integrity(integrity string) []byte { return sriDigest(integrity, "sha1", 20) }

// HasSHA384 reports whether an SRI string announces a sha384 digest.
func HasSHA384(integrity string) bool { return sriDigest(integrity, "sha384", 48) != nil }

// SHA1 returns the digest of a dist.shasum, nil for text that is no SHA-1.
func SHA1(shasum string) []byte {
	if !validShasum(shasum) {
		return nil
	}
	raw, err := hex.DecodeString(shasum)
	if err != nil {
		return nil
	}
	return raw
}

func validShasum(s string) bool {
	if len(s) != 40 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}
