package composer

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/composer/minify"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// What a remote makes of its upstream's documents (R-COMPOSER-015, R-COMPOSER-016, Q-COMPOSER-18, Q-COMPOSER-19): the stored document is
// read entry by entry, each expanded where it is minified; an entry Quader cannot serve is left out and counted by its reason; every other
// becomes the entry a client reads, its dist on Quader and without source and notification-url; the versions the remote stored that the
// upstream no longer lists are appended from their rows; the document is minified again and keeps the upstream's filter.
//
//	upstream entry ─▶ name, version, stability, dist (zip or tar, absolute http or https) ─▶ remoteEntry ─▶ rewriteEntry ─▶ minified
//	                  └─ left out: name, version, stability, no_dist, dist_type, dist_url (the counter's reasons)

// maxEntryBytes bounds one entry of an upstream document as read and as expanded: the version's row keeps it whole (at most 2 MiB).
const maxEntryBytes = 1 << 20

// The bounds of an upstream document as expanded (R-COMPOSER-005, Q-COMPOSER-56): a minified version names only what differs from the one
// before, so a document of kilobytes can stand for gigabytes of entries. The largest read of Packagist expands to 50,803 members
// (aws/aws-sdk-php) and to 7.48 MB (laravel/framework).
const (
	maxExpandedMembers = 1_000_000
	maxExpandedBytes   = maxDocumentBytes
)

// What reading an upstream document holds, as it is charged to the replica's memory guard (Q-COMPOSER-56).
const (
	meterStep  = 256 << 10
	entryCost  = 512 // a remoteEntry with its strings and its place in the lists and maps of a document
	memberCost = 40  // a minify.Member: each expanded entry has its own, over values the entries share
	textCopies = 3   // of a document: its packages member, the package's list, its entries' values
)

// newMeter charges what a reader of upstream documents holds; the reader releases it once that is garbage.
func newMeter(ctx context.Context) *workmem.Meter { return workmem.NewMeter(ctx, meterStep) }

// The reasons an upstream's entry is left out (R-COMPOSER-015): the label reason of quader_composer_remote_entries_left_out_total.
const (
	leftName      = "name"      // its name is not the document's
	leftVersion   = "version"   // its version does not normalize
	leftStability = "stability" // a dev version in the document of the tagged ones, or the reverse (Q-COMPOSER-36)
	leftNoDist    = "no_dist"   // no dist: a version its host offers as source only (Q-COMPOSER-18)
	leftDistType  = "dist_type" // a dist other than zip or tar (H-4220)
	leftDistURL   = "dist_url"  // a dist whose url is no absolute http or https URL
)

// Members of an upstream's entry the remote reads or drops.
const (
	memberName            = "name"
	memberVersion         = "version"
	memberDist            = "dist"
	memberSource          = "source"
	memberNotificationURL = "notification-url"
)

// remoteEntry is an upstream's entry the remote serves: the entry as the upstream wrote it, expanded, and what the remote reads of it.
type remoteEntry struct {
	entry minify.Entry
	// name is the package's name, in lower case.
	name string
	// version is the version as the entry writes it, normalized its form by Composer's rule (R-COMPOSER-004).
	version, normalized string
	// dev says that the version's stability is dev: its archive's address carries ~dev (Q-COMPOSER-36).
	dev bool
	// token and typ name the archive's address (R-COMPOSER-006); url is the upstream's dist URL, the address the archive is fetched from.
	token, typ, url string
	// reference is the dist's reference as the upstream wrote it, nil for none.
	reference json.RawMessage
	// shasum is the upstream's SHA-1 of the archive in lower-case hexadecimal, "" when it gave none (Q-COMPOSER-21).
	shasum string
}

// path is the repository path of the entry's archive (R-COMPOSER-006): one per version, also where two versions name one upstream archive
// (Q-COMPOSER-55).
func (r remoteEntry) path() string { return distPath(r.name, r.dev, r.version, r.token, r.typ) }

// upstreamDistFields are the members of an upstream's dist the remote reads.
type upstreamDistFields struct {
	Type      string          `json:"type"`
	URL       string          `json:"url"`
	Reference json.RawMessage `json:"reference"`
	Shasum    string          `json:"shasum"`
}

// readEntry reads an upstream's entry for the document of name and stability dev (R-COMPOSER-015): reason is "" for an entry the remote
// serves, else why it is left out.
func readEntry(e minify.Entry, name string, dev bool) (remoteEntry, string) {
	n, ok := stringMember(e, memberName)
	if !ok || lowerASCII(n) != name {
		return remoteEntry{}, leftName
	}
	v, ok := stringMember(e, memberVersion)
	if !ok {
		return remoteEntry{}, leftVersion
	}
	normalized, err := semver.Normalize(v)
	if err != nil {
		return remoteEntry{}, leftVersion
	}
	isDev := semver.ParseStability(v) == semver.Dev
	if isDev != dev {
		return remoteEntry{}, leftStability
	}
	raw, ok := e.Get(memberDist)
	var d upstreamDistFields
	if !ok || json.Unmarshal(raw, &d) != nil || bytes.Equal(raw, []byte("null")) {
		return remoteEntry{}, leftNoDist
	}
	if d.Type != distZip && d.Type != distTar {
		return remoteEntry{}, leftDistType
	}
	if _, err := webURL(d.URL); err != nil {
		return remoteEntry{}, leftDistURL
	}
	r := remoteEntry{entry: e, name: name, version: v, normalized: normalized, dev: isDev, typ: d.Type, url: d.URL, shasum: sha1Hex(d.Shasum)}
	ref := ""
	if len(d.Reference) > 0 && d.Reference[0] == '"' && json.Unmarshal(d.Reference, &ref) == nil {
		r.reference = d.Reference
	}
	r.token = tokenOf(ref, d.URL)
	return r, ""
}

// stringMember reads a member whose value is a JSON string.
func stringMember(e minify.Entry, key string) (string, bool) {
	raw, ok := e.Get(key)
	if !ok || len(raw) == 0 || raw[0] != '"' {
		return "", false
	}
	var s string
	return s, json.Unmarshal(raw, &s) == nil
}

// sha1Hex is an upstream's shasum in lower case where it is 40 hexadecimal digits, "" otherwise: an empty or malformed shasum announces
// nothing (Q-COMPOSER-21).
func sha1Hex(s string) string {
	if len(s) != 40 {
		return ""
	}
	if _, err := hex.DecodeString(s); err != nil {
		return ""
	}
	return strings.ToLower(s)
}

// upstreamDocument is a package's document of the upstream as the remote reads it.
type upstreamDocument struct {
	entries []remoteEntry
	// left counts the entries left out, by reason.
	left map[string]int
	// filter is the document's filter member as the upstream wrote it, nil for none (R-COMPOSER-022).
	filter json.RawMessage
}

// readDocument reads an upstream's document of a package's tagged or dev versions (R-COMPOSER-015): a JSON object whose packages member
// holds the list of the name, minified when its minified member says composer/2.0, as Composer reads it whatever the order of the two
// members. A list of which the remote reads no entry is no document (502); a document that names no list of the name lists none, as
// Composer reads it, and so does one whose entries are read but none has a dist Quader can serve (Q-COMPOSER-39: Drupal's document
// of the dev versions, whose branches are Git sources only). The document-level security-advisories is not read: Quader answers advisories itself (R-COMPOSER-021).
// What the document unfolds to is bounded, and charged to mem before it is built; a refusal of the guard and the end of ctx are returned
// as they are, for they say nothing of the document.
func readDocument(ctx context.Context, mem *workmem.Meter, doc []byte, name string, dev bool, lim untrusted.Limits) (*upstreamDocument, error) {
	if err := untrusted.CheckJSON(doc, lim); err != nil {
		return nil, notADocument(name, err)
	}
	if err := mem.Add(textCopies * int64(len(doc))); err != nil {
		return nil, err
	}
	var top struct {
		Minified string          `json:"minified"`
		Packages json.RawMessage `json:"packages"`
		Filter   json.RawMessage `json:"filter"`
	}
	var packages map[string]json.RawMessage
	err := json.Unmarshal(doc, &top)
	if err == nil && !bytes.Equal(top.Packages, []byte("[]")) && len(top.Packages) > 0 {
		// PHP writes an empty map as an empty list.
		err = json.Unmarshal(top.Packages, &packages)
	}
	if err != nil {
		return nil, notADocument(name, untrusted.Refused("the document is no JSON object of a package's versions", errs.WithCause(err)))
	}
	out := &upstreamDocument{left: map[string]int{}, filter: compactJSON(top.Filter)}
	list, ok := packages[name]
	if !ok || bytes.Equal(list, []byte("null")) {
		return out, nil
	}
	n := 0
	bounds := minify.Bounds{
		Versions: MaxVersions, EntryBytes: maxEntryBytes, Members: maxExpandedMembers, Bytes: maxExpandedBytes, Limits: lim,
		Grow: func(members int) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			return mem.Add(entryCost + int64(members)*memberCost)
		},
	}
	err = minify.ReadList(json.NewDecoder(bytes.NewReader(list)), top.Minified == minified, bounds, func(e minify.Entry) error {
		n++
		r, reason := readEntry(e, name, dev)
		if reason != "" {
			out.left[reason]++
			return nil
		}
		out.entries = append(out.entries, r)
		return nil
	})
	switch {
	case untrusted.IsTooLarge(err), untrusted.IsRefused(err):
		return nil, notADocument(name, err)
	case err != nil:
		return nil, err
	}
	if n > 0 && len(out.entries) == 0 && out.left[leftNoDist]+out.left[leftDistType]+out.left[leftDistURL] < n {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError,
			"The upstream's document of "+name+" lists no version Quader can read: no entry has the document's name, a version that "+
				"normalizes and the document's stability.")
	}
	return out, nil
}

// compactJSON is a JSON value without its spaces, nil for none or null.
func compactJSON(raw json.RawMessage) json.RawMessage {
	var b bytes.Buffer
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) || json.Compact(&b, raw) != nil {
		return nil
	}
	return b.Bytes()
}

// notADocument is the 502 of an upstream document Composer could not read either, or one past a bound of Quader's, which the sentence
// says (remote-curation.md R-CUR-034); the stored one stays.
func notADocument(name string, cause error) error {
	code, detail := errs.CodeUpstreamError, "The upstream's document of "+name+" is no Composer 2 metadata document"
	if _, over := errs.BoundOf(cause); over {
		code, detail = errs.CodeUpstreamItemTooLarge, "Quader refused the upstream's document of "+name
	}
	if e, ok := errs.As(cause); ok && e.Detail != "" {
		detail += ": " + strings.TrimSuffix(e.Detail, ".")
	}
	return errs.E(errs.UpstreamFailed, code, detail+".", errs.WithCause(cause))
}

// heldEntry reads a stored version's row as the entry it was stored with (R-COMPOSER-015, R-REPO-079): the upstream's entry as it came,
// which reads as it read then; ok is false for a row of the other stability or one that no longer reads.
func heldEntry(v *rows.Version, dev bool, lim untrusted.Limits) (remoteEntry, bool) {
	e, err := minify.ParseEntry(v.Entry, lim)
	if err != nil {
		return remoteEntry{}, false
	}
	r, reason := readEntry(e, v.Name, dev)
	return r, reason == ""
}

// distPrefix is the address of a repository's remote archives: <repo>dist/.
func distPrefix(repo string) string { return repo + segDist + "/" }

// remoteDist is the dist a client reads of a remote's version (R-COMPOSER-006): the type, Quader's address of the archive, the upstream's
// reference and the shasum, which is the stored archive's SHA-1 once stored (stored, "" for none) and the upstream's before. An entry
// whose URL is the repository's own address already (a document this rewrite wrote) keeps it, so the rewrite of its own output changes
// nothing.
func remoteDist(r remoteEntry, repo, stored string) json.RawMessage {
	u := r.url
	if !strings.HasPrefix(u, distPrefix(repo)) {
		u = repo + r.path()
	}
	sum := r.shasum
	if stored != "" {
		sum = stored
	}
	var b bytes.Buffer
	b.WriteString(`{"type":`)
	b.Write(quote(r.typ))
	b.WriteString(`,"url":`)
	b.Write(quote(u))
	if r.reference != nil {
		b.WriteString(`,"reference":`)
		b.Write(r.reference)
	}
	b.WriteString(`,"shasum":`)
	b.Write(quote(sum))
	b.WriteByte('}')
	return b.Bytes()
}

// quote is a string as JSON text; a string always marshals.
func quote(s string) []byte {
	b, _ := json.Marshal(s)
	return b
}

// rewriteEntry is the entry a client reads of an upstream's (R-COMPOSER-015, Q-COMPOSER-18, Q-COMPOSER-19): source and notification-url
// dropped, dist on Quader in its place, every other member as the upstream wrote it, in its order.
func rewriteEntry(r remoteEntry, repo, stored string) minify.Entry {
	out := make(minify.Entry, 0, len(r.entry))
	for _, m := range r.entry {
		switch m.Key {
		case memberSource, memberNotificationURL:
			continue
		case memberDist:
			m.Value = remoteDist(r, repo, stored)
		}
		out = append(out, m)
	}
	return out
}

// renderRemote writes a remote's document of name (R-COMPOSER-015): {"minified": "composer/2.0", "packages": {"<name>": [ … ]}}, the
// entries in their order, each minified against the one before, and the upstream's filter where it wrote one. stored names the stored
// archive's SHA-1 by the address of each archive the remote holds. The document is bounded by maxDocumentBytes.
func renderRemote(name string, entries []remoteEntry, filter json.RawMessage, repo string, stored map[string]string) ([]byte, error) {
	buf := append([]byte(`{"minified":"`+minified+`","packages":{`), quote(name)...)
	buf = append(buf, ":["...)
	var m minify.Minifier
	for i, r := range entries {
		if i > 0 {
			buf = append(buf, ',')
		}
		buf = m.Next(rewriteEntry(r, repo, stored[r.path()])).AppendJSON(buf)
		if len(buf) > maxDocumentBytes {
			return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "The document of "+name+" is larger than the bound of a rendered document.",
				errs.WithBound(errs.BoundUpstreamDocumentBytes, maxDocumentBytes, int64(len(buf))))
		}
	}
	buf = append(buf, "]}"...)
	if filter != nil {
		buf = append(buf, `,"filter":`...)
		buf = append(buf, filter...)
	}
	return append(buf, '}'), nil
}
