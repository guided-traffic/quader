package nuget

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/document"
	"github.com/guided-traffic/quader/internal/formats/nuget/id"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The pass-through of an upstream's vulnerability information, nuget.vulnerabilityInfo: upstream (R-NUGET-023).
//
// A remote repository whose upstream announces VulnerabilityInfo/6.7.0 lists the resource in its own service index and serves
// the upstream's index and pages as metadata cache entries: the index at ".vulnerabilities/index.json", each page at
// ".vulnerabilities/<name>/<digest>.json", the digest of its address and its @updated, so that a page the upstream moved or
// changed is another entry and a stored page is never served under a date it does not have (Q-NUGET-190). The index records the
// page addresses in the URL map when it is filled. The index served names the pages at the remote, "<feed>/vulnerabilities/
// <name>.json", and keeps @updated, so a client downloads a page again only when the upstream changed it.
//
// A virtual repository concatenates the indexes of its readable remote members that offer the resource, in resolution order,
// each page renamed to "<first 8 hex of SHA-256 of the member's name>-<name>", cut to 32 characters, and named at the virtual
// repository; at most remote.MaxVulnEntries pages, a member whose pages would pass the bound is left out with every member after
// it, and the drop is logged (Q-NUGET-191).
//
// A page leaves out the packages whose name is internal for an audit through the repository the client addressed (R-VULN-010), as
// Quader's own page does (Q-NUGET-27260): the names the claims of a virtual repository's local members cover. Of these it keeps the
// upstream's entries for the versions copied from an upstream that the caller may read, each version by itself. Through a remote, which
// reaches no claim, no name is internal and the page is the upstream's.

// vulnIndexPath is the canonical path of the upstream's vulnerability index in a remote's cache (R-NUGET-015).
const vulnIndexPath = canonVulnerability + "/" + indexFile

// vulnDigestHex is the length of the digest of a page's canonical path, in hex.
const vulnDigestHex = 32

// maxVirtualVulnName is the length of a page's name in a virtual repository at most (R-NUGET-023).
const maxVirtualVulnName = 32

// vulnPagePath is the canonical path of a page of an upstream's index: its name and the digest of its address and @updated
// (Q-NUGET-190).
func vulnPagePath(e remote.VulnEntry) string {
	sum := sha256.Sum256([]byte(e.ID + "\n" + e.Updated))
	return canonVulnerability + "/" + e.Name + "/" + hex.EncodeToString(sum[:])[:vulnDigestHex] + jsonSuffix
}

// vulnPageTarget takes the segments of a page's canonical path apart: the page's name.
func vulnPageTarget(segs []string) (string, bool) {
	if len(segs) != 3 || !remote.VulnName(segs[1]) {
		return "", false
	}
	digest, ok := strings.CutSuffix(segs[2], jsonSuffix)
	if !ok || len(digest) != vulnDigestHex {
		return "", false
	}
	for i := range len(digest) {
		if c := digest[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return "", false
		}
	}
	return segs[1], true
}

// vulnUpstreamURL is the address of the vulnerability index the upstream's service index announces, and the address a page
// derives from it: "<name>.json" beside the index. A page's own address is the URL map's row its index recorded, which the engine
// puts in place of the derived one.
func vulnUpstreamURL(d *remote.Discovery, t target) (*url.URL, error) {
	if d.Vulnerability == nil {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The upstream announces no vulnerability information.")
	}
	if t.kind == kindVulnIndex {
		c := *d.Vulnerability
		return &c, nil
	}
	return d.Vulnerability.ResolveReference(&url.URL{Path: t.page + jsonSuffix}), nil
}

// vulnIndexMappings checks a fetched vulnerability index and returns the URL-map rows of its pages (R-REPO-043): each page's
// canonical path to its address.
func vulnIndexMappings(doc []byte, m *workmem.Meter) ([]formats.URLMapping, error) {
	entries, err := remote.ParseVulnIndex(doc, MaxDocumentBytes, m)
	if err != nil {
		return nil, err
	}
	maps := make([]formats.URLMapping, len(entries))
	for i, e := range entries {
		maps[i] = formats.URLMapping{Path: formats.Path{Path: vulnPagePath(e)}, Upstream: e.ID}
	}
	return maps, nil
}

// servedVuln is a page of an index served in mode upstream: the name it is served under, the upstream's entry, and the request
// that reads it (the remote's own, or the request derived for a member of a virtual repository).
type servedVuln struct {
	name  string
	entry remote.VulnEntry
	via   *formats.Request
}

// upstreamVulnEntry is an entry of an index served in mode upstream.
type upstreamVulnEntry struct {
	Name    string `json:"@name"`
	ID      string `json:"@id"`
	Updated string `json:"@updated"`
	Comment string `json:"comment,omitempty"`
}

// renderVulnIndex renders the pages for the feed (with its trailing slash): each named at the feed, @updated and the comment as
// the upstream wrote them.
func renderVulnIndex(feed string, entries []remote.VulnEntry, list []servedVuln) ([]byte, error) {
	for _, e := range entries {
		list = append(list, servedVuln{name: e.Name, entry: e})
	}
	out := make([]upstreamVulnEntry, len(list))
	for i, s := range list {
		out[i] = upstreamVulnEntry{
			Name: s.name, ID: feed + resVulnerabilities + "/" + s.name + jsonSuffix, Updated: s.entry.Updated, Comment: s.entry.Comment,
		}
	}
	return document.Marshal(out)
}

// vulnMemberName is the name of a member's page in a virtual repository (R-NUGET-023): the member's tag (formats.MemberTag), a hyphen
// and the page's name, together at most 32 characters. A page's name that leaves no room is replaced by as many hex digits of its
// SHA-256, so that two long names of one beginning, as a member that is a virtual repository of another Quader gives them, stay two.
func vulnMemberName(memberID int64, name string) string {
	tag := formats.MemberTag(memberID) + "-"
	if room := maxVirtualVulnName - len(tag); len(name) > room {
		sum := sha256.Sum256([]byte(name))
		name = hex.EncodeToString(sum[:])[:room]
	}
	return tag + name
}

// upstreamListing is vulnListing in mode upstream: a remote lists the resource when its upstream's stored service index announces
// it, a virtual repository when one of its readable remote members offers it (vulnMembers).
func (f *Format) upstreamListing(ctx context.Context, rq *formats.Request) (bool, string) {
	switch rq.Repo.Class {
	case formats.Remote:
		offers, digest := offersVulnerabilities(ctx, rq)
		return offers, "upstream/" + digest + "/" + strconv.FormatBool(offers)
	case formats.Virtual:
		// A plan that cannot be made lists no resource and fails nothing else of the service index; the next request asks again.
		members, input, err := vulnMembers(ctx, rq)
		if err != nil {
			logOf(rq).Warn("the members of a virtual repository cannot be planned; the vulnerability information is not listed", "repo", rq.Repo.Name, "error", err)
			return false, "upstream/unplanned"
		}
		return len(members) > 0, "upstream/" + input
	}
	return false, VulnInfoOff
}

// offersVulnerabilities reads the stored service index of the remote rq acts on, through the engine (fresh, refreshed or stale):
// whether it announces VulnerabilityInfo/6.7.0, and the digest of the stored document, "" when it cannot be read. A service index
// that cannot be read lists no resource; the next request asks again.
func offersVulnerabilities(ctx context.Context, rq *formats.Request) (bool, string) {
	doc, err := storedDocument(ctx, rq, canonDiscovery+"/"+indexFile)
	if err != nil {
		logOf(rq).Debug("the upstream's service index cannot be read; the vulnerability information is not listed", "repo", rq.Repo.Name, "error", err)
		return false, ""
	}
	digest := digestHex(doc.Digest)
	raw, err := doc.Bytes(ctx)
	if err != nil {
		return false, digest
	}
	d, err := remote.ParseDiscovery(raw)
	return err == nil && d.Vulnerability != nil, digest
}

// vulnMembers returns the remote members of the virtual repository rq addresses that offer the vulnerability information, in
// resolution order, as the requests derived for them, and the input of the service index's ETag that decided it: each member the
// caller reads and its stored service index. A member whose own mode is off offers none (Q-NUGET-191).
func vulnMembers(ctx context.Context, rq *formats.Request) ([]*formats.Request, string, error) {
	plan, err := rq.Host.Resolver().Plan(ctx, rq, formats.Path{}, formats.PathInfo{Kind: formats.PathVolatile})
	if err != nil || plan == nil || !plan.Admitted {
		return nil, "", err
	}
	var out []*formats.Request
	var fields []string
	for _, m := range plan.Members {
		if m.Tier == formats.TierLocal {
			continue
		}
		call, err := memberRequest(rq, m.Member.Name)
		if err != nil {
			return nil, "", err
		}
		if settingsOf(call.Repo.Config).VulnerabilityInfo == VulnInfoOff {
			continue
		}
		offers, digest := offersVulnerabilities(ctx, call)
		fields = append(fields, m.Member.Name.String(), digest, strconv.FormatBool(offers))
		if offers {
			out = append(out, call)
		}
	}
	return out, etagOf(fields...), nil
}

// virtualVulnEntries concatenates the pages of the members that offer the vulnerability information (concatVulnIndexes) and
// returns them with the input of the index's ETag: each member that contributes and the digest of its stored index. A member
// whose index cannot be read is left out, as a member that cannot be asked is left out of a merge.
func virtualVulnEntries(ctx context.Context, rq *formats.Request) ([]servedVuln, string, error) {
	members, _, err := vulnMembers(ctx, rq)
	if err != nil {
		return nil, "", err
	}
	var read []memberVulns
	for _, call := range members {
		entries, digest, err := memberVulnIndex(ctx, call)
		if err != nil {
			logOf(rq).Info("a member's vulnerability index cannot be read; its pages are left out", "repo", rq.Repo.Name, "member", call.Repo.Name, "error", err)
			continue
		}
		read = append(read, memberVulns{via: call, entries: entries, digest: digest})
	}
	out, kept := concatVulnIndexes(read)
	var fields []string
	for i, m := range read {
		if i >= kept {
			// The bound of R-NUGET-023: the members beyond it are dropped in resolution order, and the drop is logged.
			logOf(rq).Warn("a member's vulnerability pages are left out of the virtual repository's index", "repo", rq.Repo.Name,
				"member", m.via.Repo.Name, "pages", len(m.entries), "bound", remote.MaxVulnEntries)
			continue
		}
		fields = append(fields, m.via.Repo.Name.String(), m.digest)
	}
	return out, etagOf(fields...), nil
}

// memberVulns is the stored vulnerability index of a member: its pages and the digest of the stored document.
type memberVulns struct {
	via     *formats.Request
	entries []remote.VulnEntry
	digest  string
}

// concatVulnIndexes concatenates the members' pages in their order, each renamed (vulnMemberName), at most
// remote.MaxVulnEntries (R-NUGET-023): the first member whose pages would pass the bound is dropped with every member after it,
// and so is a member one of whose names is taken already, so that a name never stands for two pages. kept is the number of
// members taken before the first that was dropped.
func concatVulnIndexes(members []memberVulns) (out []servedVuln, kept int) {
	taken := map[string]bool{}
	for _, m := range members {
		renamed := make([]servedVuln, 0, len(m.entries))
		for _, e := range m.entries {
			n := vulnMemberName(m.via.RepoRef().ID, e.Name)
			if taken[n] {
				return out, kept
			}
			taken[n] = true
			renamed = append(renamed, servedVuln{name: n, entry: e, via: m.via})
		}
		if len(out)+len(renamed) > remote.MaxVulnEntries {
			return out, kept
		}
		out = append(out, renamed...)
		kept++
	}
	return out, kept
}

// memberVulnIndex reads the stored vulnerability index of the remote rq acts on: its pages and the digest of the stored document.
func memberVulnIndex(ctx context.Context, rq *formats.Request) ([]remote.VulnEntry, string, error) {
	doc, err := storedDocument(ctx, rq, vulnIndexPath)
	if err != nil {
		return nil, "", err
	}
	raw, err := doc.Bytes(ctx)
	if err != nil {
		return nil, "", err
	}
	m := remote.NewMeter(ctx)
	defer m.Release()
	entries, err := remote.ParseVulnIndex(raw, MaxDocumentBytes, m)
	return entries, digestHex(doc.Digest), err
}

// upstreamVulnIndex serves <feed>/vulnerabilities/index.json in mode upstream.
func (f *Format) upstreamVulnIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	feed := rq.Host.Links(rq).Registry(servingName(rq)) + FeedSegment + "/"
	if rq.Repo.Class == formats.Virtual {
		list, input, err := virtualVulnEntries(ctx, rq)
		if err != nil {
			return err
		}
		if len(list) == 0 {
			return errNoSuchResource()
		}
		return replyVuln(rq, w, etagOf("nuget-vulnerability-upstream-index", strconv.Itoa(RenderVersion), feed, input), func() ([]byte, error) {
			return renderVulnIndex(feed, nil, list)
		})
	}
	doc, err := storedDocument(ctx, rq, vulnIndexPath)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Status", doc.Status.Header)
	etag := etagOf("nuget-vulnerability-upstream-index", strconv.Itoa(RenderVersion), feed, digestHex(doc.Digest))
	return replyVuln(rq, w, etag, func() ([]byte, error) {
		raw, err := doc.Bytes(ctx)
		if err != nil {
			return nil, err
		}
		m := remote.NewMeter(ctx)
		defer m.Release()
		entries, err := remote.ParseVulnIndex(raw, MaxDocumentBytes, m)
		if err != nil {
			return nil, err
		}
		return renderVulnIndex(feed, entries, nil)
	})
}

// upstreamVulnPage serves <feed>/vulnerabilities/<name>.json in mode upstream: the page the index the repository serves names so,
// through the remote that stores it. The page holds no address of the upstream's, so a remote serves it as it is stored, and a
// virtual repository without the packages its claims withhold (withoutInternal).
func (f *Format) upstreamVulnPage(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name := rq.Params.Get("name")
	var page servedVuln
	if rq.Repo.Class == formats.Virtual {
		list, _, err := virtualVulnEntries(ctx, rq)
		if err != nil {
			return err
		}
		if page = findVuln(list, name); page.via == nil {
			return errNoSuchResource()
		}
	} else {
		entries, _, err := memberVulnIndex(ctx, rq)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.Name == name {
				page = servedVuln{name: name, entry: e, via: rq}
			}
		}
		if page.via == nil {
			return errNoSuchResource()
		}
	}
	doc, err := storedDocument(ctx, page.via, vulnPagePath(page.entry))
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Status", doc.Status.Header)
	m := remote.NewMeter(ctx)
	defer m.Release() // the page is what the reply sends
	etag := []string{"nuget-vulnerability-upstream-page", strconv.Itoa(RenderVersion), digestHex(doc.Digest)}
	if rq.Repo.Class != formats.Virtual {
		return replyVuln(rq, w, etagOf(etag...), func() ([]byte, error) {
			raw, err := doc.Bytes(ctx)
			if err != nil {
				return nil, err
			}
			return remote.VulnPage(raw, MaxDocumentBytes, m)
		})
	}
	// The validator names what is withheld of the page, so the page is read before it is known.
	raw, err := doc.Bytes(ctx)
	if err != nil {
		return err
	}
	body, withheld, err := withoutInternal(ctx, rq, raw, m)
	if err != nil {
		return err
	}
	return replyVuln(rq, w, etagOf(append(etag, withheld...)...), func() ([]byte, error) { return body, nil })
}

// withoutInternal is a stored vulnerability page without the packages whose name is internal for an audit through the repository rq
// addresses (R-VULN-010), but for the versions copied from an upstream that the caller is served (onlyCopies), and what the validator
// names of it: those names, sorted, and the set of the copies where there is one. IDs are compared as R-NUGET-003 compares them, every
// character lower-cased; an ID no package can have is in no claim.
func withoutInternal(ctx context.Context, rq *formats.Request, raw []byte, m *workmem.Meter) (page []byte, withheld []string, err error) {
	page, err = remote.VulnPageNarrowed(raw, MaxDocumentBytes, m, func(ids []string) (map[string]remote.VulnListEdit, error) {
		names := make([]string, 0, len(ids))
		for _, written := range ids {
			if n := strings.Map(unicode.ToLower, written); id.ValidateUpstream(n) == nil {
				names = append(names, n)
			}
		}
		internal, err := rq.Host.Vulnerabilities().InternalNames(ctx, ID, rq.Repo.Name, names)
		if err != nil {
			return nil, err
		}
		for n, is := range internal {
			if is {
				withheld = append(withheld, n)
			}
		}
		if len(withheld) == 0 {
			return nil, nil
		}
		slices.Sort(withheld)
		copies, err := rq.Host.Vulnerabilities().UpstreamVersions(ctx, rq, ID, withheld)
		if err != nil {
			return nil, err
		}
		written := make(map[string][]auditedCopy, len(copies))
		for n, vs := range copies {
			written[n] = auditedCopies(vs)
		}
		pairs := maxCopyPairs
		edits := map[string]remote.VulnListEdit{}
		for _, member := range ids {
			if n := strings.Map(unicode.ToLower, member); internal[n] {
				edits[member] = func(list json.RawMessage, add func([]byte) error) (bool, error) {
					return onlyCopies(ctx, list, written[n], &pairs, add)
				}
			}
		}
		if set := copiesKey(copies); set != "" {
			withheld = append(withheld, set)
		}
		return edits, nil
	})
	return page, withheld, err
}

// maxCopyPairs bounds how often the ranges of one upstream's page hold a copied version: the most values Quader reads of a document. Entries
// that differ and carry an advisory's address pass the bytes of a document first; short ones and repeats meet this bound.
var maxCopyPairs = untrusted.DefaultLimits().JSONMembers

func tooManyCopyPairs() error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "The ranges of the upstream's vulnerability page hold the copied versions of claimed names "+
		"more than "+strconv.Itoa(maxCopyPairs)+" times, the most Quader works through for one page, which no setting raises.",
		errs.WithBound(errs.BoundUpstreamDocumentValues, int64(maxCopyPairs), int64(maxCopyPairs)+1, errs.RaisedBy(errs.RaisedByNobody, "")))
}

// auditedCopy is a version copied from an upstream, and how a page names it alone.
type auditedCopy struct {
	version version.Version
	written string // "[V]"
}

// auditedCopies parses the versions, each spelling of one once.
func auditedCopies(texts []string) []auditedCopy {
	out := make([]auditedCopy, 0, len(texts))
	seen := make(map[string]bool, len(texts))
	for _, text := range texts {
		v, err := version.Parse(text)
		if err != nil {
			continue
		}
		if w := "[" + v.Normalized() + "]"; !seen[w] {
			seen[w] = true
			out = append(out, auditedCopy{version: v, written: w})
		}
	}
	return out
}

// onlyCopies adds what an upstream's list of a package's vulnerabilities says of these versions alone: of each entry one per version its
// range holds, as "[V]", with its severity and address as the upstream wrote them, each once. It is false for a list the protocol does not
// know. The upstream writes the list, so the work ends with the context of the request, add's charge bounds what is made of it, and pairs,
// what is left of maxCopyPairs for the page, how often a range may hold a version. An entry's severity and address are digested once, so
// that one which only repeats what is written costs a lookup per version and is not written again.
func onlyCopies(ctx context.Context, list json.RawMessage, versions []auditedCopy, pairs *int, add func(entry []byte) error) (bool, error) {
	if len(versions) == 0 {
		return false, nil
	}
	type entry struct {
		Severity json.RawMessage `json:"severity,omitempty"`
		URL      json.RawMessage `json:"url,omitempty"`
		Versions string          `json:"versions"`
	}
	type pair struct {
		entry   [sha256.Size]byte
		version int
	}
	dec := json.NewDecoder(bytes.NewReader(list))
	if t, err := dec.Token(); err != nil || t != json.Delim('[') {
		return false, nil //nolint:nilerr // a list the protocol does not know names nothing
	}
	seen := map[pair]struct{}{}
	for dec.More() {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		var e entry
		if err := dec.Decode(&e); err != nil {
			return false, nil //nolint:nilerr // as above
		}
		holds := vulnRange(e.Versions)
		e.Versions = ""
		head, err := json.Marshal(e)
		if err != nil {
			return false, err
		}
		k := pair{entry: sha256.Sum256(head)}
		for i, v := range versions {
			if !holds(v.version) {
				continue
			}
			if *pairs--; *pairs < 0 {
				return false, tooManyCopyPairs()
			}
			k.version = i
			if _, dup := seen[k]; dup {
				continue
			}
			e.Versions = v.written
			b, err := json.Marshal(e)
			if err != nil {
				return false, err
			}
			if err := add(b); err != nil {
				return false, err
			}
			seen[k] = struct{}{}
		}
	}
	return true, nil
}

// vulnRange returns what the range of a page's entry holds: an interval as a dependency writes it, or "(, )" for every version, which no
// dependency writes. A text that is neither holds none.
func vulnRange(text string) func(version.Version) bool {
	if r, err := version.ParseRange(text); err == nil {
		return r.Satisfies
	}
	all := everyVersion(text)
	return func(version.Version) bool { return all }
}

// everyVersion reports whether the text is the interval without a bound, "(, )", with which NuGet's documents write every version and
// which version.ParseRange refuses, as no .nuspec declares it. The white space in it is bounded as a range is.
func everyVersion(text string) bool {
	return len(text) <= version.MaxRangeLength && strings.Join(strings.Fields(text), "") == "(,)"
}

// findVuln finds the page served under the name; its via is nil when there is none.
func findVuln(list []servedVuln, name string) servedVuln {
	for _, s := range list {
		if s.name == name {
			return s
		}
	}
	return servedVuln{}
}
