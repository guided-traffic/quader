package ansible

import (
	"encoding/json"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/ansible/galaxydoc"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
)

// The upstream documents a remote stores as they came, and their rendering for a client (R-ANS-017, R-ANS-020).

func invalidDocument(what, why string, opts ...errs.Option) error {
	return galaxydoc.Unusable(what, why, opts...)
}

// unreadDocument is the 502 of a document a parser of galaxydoc refused with err: the parser's own, where it says what the document is,
// else its reason after what.
func unreadDocument(what string, err error) error {
	if e, ok := errs.As(err); ok && e.Kind == errs.UpstreamFailed {
		return err
	}
	return invalidDocument(what, err.Error(), errs.WithCause(err))
}

// upstreamCollection is the part of a collection document of the public Galaxy that quader reads.
type upstreamCollection struct {
	Namespace      string `json:"namespace"`
	Name           string `json:"name"`
	HighestVersion *struct {
		Version string `json:"version"`
	} `json:"highest_version"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	// Deprecated is the upstream's flag of the collection as a whole (R-ANS-060).
	Deprecated bool `json:"deprecated"`
}

// parseUpstreamCollection reads a collection document an upstream sent into the summary the collection document is rendered from.
func parseUpstreamCollection(doc []byte) (rows.CollectionSummary, error) {
	var u upstreamCollection
	if err := galaxydoc.Decode(doc, "a collection document", &u); err != nil {
		return rows.CollectionSummary{}, err
	}
	if u.Namespace == "" || u.Name == "" {
		return rows.CollectionSummary{}, invalidDocument("a collection document", "it has no namespace and name")
	}
	s := rows.CollectionSummary{
		Namespace: strings.ToLower(u.Namespace), Name: strings.ToLower(u.Name), CreatedAt: parseTime(u.CreatedAt), UpdatedAt: parseTime(u.UpdatedAt),
		Deprecated: u.Deprecated,
	}
	if u.HighestVersion != nil {
		s.HighestVersion = u.HighestVersion.Version
	}
	return s, nil
}

func parseTime(s string) time.Time {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// upstreamPage is a page of the upstream's version list as the offset arithmetic needs it.
type upstreamPage struct {
	entries []galaxydoc.VersionEntry
	count   int
}

func parsePage(doc []byte) (upstreamPage, error) {
	entries, count, _, err := galaxydoc.ParseUpstreamList(doc)
	if err != nil {
		return upstreamPage{}, unreadDocument("a version list", err)
	}
	if count > MaxListVersions {
		return upstreamPage{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed,
			"The upstream lists "+strconv.Itoa(count)+" versions of one collection; a remote reads at most "+strconv.Itoa(MaxListVersions)+" per request.",
			errs.WithBound(errs.BoundUpstreamListEntries, MaxListVersions, int64(count)))
	}
	return upstreamPage{entries: entries, count: count}, nil
}

// hostListed reports whether a lower-case host matches one of the host patterns of remote.extraHosts.
func hostListed(patterns []string, host string) bool {
	for _, p := range patterns {
		if ok, err := path.Match(p, host); err == nil && ok {
			return true
		}
	}
	return false
}

// onOrigin reports whether u is on the upstream's origin: its host name at its effective port, where the default port of each scheme
// stands for none.
func onOrigin(upstream, u *url.URL) bool {
	return strings.EqualFold(u.Hostname(), upstream.Hostname()) && effectivePort(u) == effectivePort(upstream)
}

// roleHostAllowed reports whether a role version may be fetched from rawURL: an https URL without a user part on the upstream's origin
// or on a host of the repository's extraHosts at any port (R-ANS-020, Q-ANS-7, Q-ANS-56140).
func roleHostAllowed(patterns []string, upstream *url.URL, rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return false
	}
	return onOrigin(upstream, u) || hostListed(patterns, strings.ToLower(u.Hostname()))
}

// collectionHostAllowed reports whether the archive or the documentation of a collection version may be fetched from u, by the rule the
// engine's client applies at the fetch (R-ANS-017, Q-ANS-164): http or https, never http under an https upstream; the upstream's origin
// or a host of the repository's extraHosts at any port.
func collectionHostAllowed(patterns []string, upstream, u *url.URL) bool {
	if u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return false
	}
	if upstream.Scheme == "https" && u.Scheme != "https" {
		return false
	}
	return onOrigin(upstream, u) || hostListed(patterns, strings.ToLower(u.Hostname()))
}

// effectivePort is the port of u, with "" for the default port of its scheme (443 of https, 80 of http), so that an http upstream's
// archive may move to https on the same host.
func effectivePort(u *url.URL) string {
	switch p := u.Port(); {
	case u.Scheme == "https" && p == "443", u.Scheme == "http" && p == "80":
		return ""
	default:
		return p
	}
}

// roleVersionsPage is a parsed page of a role's version list: the generic object (every member of the upstream's page that quader
// passes) and the entries that survive the host rule.
type roleVersionsPage struct {
	doc map[string]json.RawMessage
	// kept are the entries a client is shown, in the upstream's order, with the ref of each.
	kept []roleEntry
	// dropped counts the entries the host rule or the grammar of the version name removed.
	dropped int
}

type roleEntry struct {
	obj map[string]json.RawMessage
	ref string
	// url is the upstream's download_url, the URL the archive path maps to.
	url string
}

// parseRoleVersions reads a page of a role's version list. allowed decides the download_url of an entry; an entry whose name is no
// version name, whose download_url is not allowed, or which has none, is dropped (R-ANS-020).
func parseRoleVersions(doc []byte, allowed func(string) bool) (roleVersionsPage, error) {
	var page roleVersionsPage
	if err := galaxydoc.Decode(doc, "a role's version list", &page.doc); err != nil {
		return page, err
	}
	if page.doc == nil {
		return page, invalidDocument("a role's version list", "it is not a JSON object")
	}
	var results []map[string]json.RawMessage
	if raw, ok := page.doc["results"]; ok {
		if err := json.Unmarshal(raw, &results); err != nil {
			return page, invalidDocument("a role's version list", "results is not a list of objects")
		}
	}
	for _, e := range results {
		var name, dl string
		_ = json.Unmarshal(e["name"], &name) //nolint:errcheck // a member of another type is an entry without one
		_ = json.Unmarshal(e["download_url"], &dl)
		if !roleRefOK(name) || dl == "" || !allowed(dl) {
			page.dropped++
			continue
		}
		page.kept = append(page.kept, roleEntry{obj: e, ref: name, url: dl})
	}
	return page, nil
}

// pageParam reads the page number of an upstream link (next_link, next): "page" of its query, 0 when there is none.
func pageParam(link string) int {
	u, err := url.Parse(link)
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(u.Query().Get("page"))
	if err != nil || n < 1 || n > maxRolePage {
		return 0
	}
	return n
}

// renderRoleVersions renders a page of a role's version list for the repository whose URL is repo (with its trailing slash): the
// entries that survive the host rule, each download_url on the repository's role archive route, and the links of the page on the
// repository's own routes (R-ANS-020). keepRepo names the prefix of an address that is already the repository's: Rewrite of an
// already rewritten document keeps those entries, so that it is idempotent; the serving path passes "".
func renderRoleVersions(doc []byte, id string, repo string, allowed func(string) bool, keepRepo string) ([]byte, error) {
	own := ""
	if keepRepo != "" {
		own = keepRepo + "v1/roles/archives/" + id + "/"
	}
	page, err := parseRoleVersions(doc, func(u string) bool {
		return allowed(u) || (own != "" && strings.HasPrefix(u, own))
	})
	if err != nil {
		return nil, err
	}
	results := make([]map[string]json.RawMessage, 0, len(page.kept))
	for _, e := range page.kept {
		obj := e.obj
		obj["download_url"] = rawString(repo + "v1/roles/archives/" + id + "/" + e.ref + ".tar.gz")
		// A version's source is an archive address of its own, which ansible-galaxy downloads from where download_url is missing.
		delete(obj, "source")
		results = append(results, obj)
	}
	return renderRolePage(page.doc, results, repo, "v1/roles/"+id+"/versions/", nil, roleVersionsPageSize)
}

// renderRolePage writes the members of a v1 page with the given results and the links of the page on the repository's address
// repo + path: next and previous whole, next_link and previous_link without the origin, as the public Galaxy writes them and
// ansible-galaxy joins them (Q-ANS-15610). extra are query parameters every link carries (the lookup's owner and name, a search's words),
// size the page_size it names.
func renderRolePage(doc map[string]json.RawMessage, results []map[string]json.RawMessage, repo, path string, extra url.Values, size int) ([]byte, error) {
	out := make(map[string]json.RawMessage, len(doc))
	for k, v := range doc {
		out[k] = v
	}
	rawResults, err := json.Marshal(results)
	if err != nil {
		return nil, err
	}
	out["results"] = rawResults
	cur := 1
	_ = json.Unmarshal(doc["cur_page"], &cur) //nolint:errcheck // absent: the first page
	link := func(address string, upstream json.RawMessage, fallbackPage int) json.RawMessage {
		var s string
		if json.Unmarshal(upstream, &s) != nil || s == "" {
			return json.RawMessage("null")
		}
		page := pageParam(s)
		if page == 0 {
			page = fallbackPage
		}
		q := url.Values{}
		for k, v := range extra {
			q[k] = v
		}
		q.Set("page", strconv.Itoa(page))
		q.Set("page_size", strconv.Itoa(size))
		return rawString(address + "?" + q.Encode())
	}
	whole := repo + path
	relative := galaxydoc.HostRelative(whole)
	for _, l := range []struct {
		key, address string
		fallbackPage int
	}{
		{"next", whole, cur + 1},
		{"next_link", relative, cur + 1},
		{"previous", whole, max(cur-1, 1)},
		{"previous_link", relative, max(cur-1, 1)},
	} {
		if v, ok := doc[l.key]; ok {
			out[l.key] = link(l.address, v, l.fallbackPage)
		}
	}
	return json.Marshal(out)
}

// renderRoleLookup renders a role lookup for the repository whose URL is repo: the roles keep decides on, as the upstream sent them,
// with their own addresses (url, related) on the repository's routes and without their GitHub repository (withoutGitHubRepository), the
// count less the roles left out, the links of the page on the repository's routes. Every other member passes unchanged (R-ANS-020,
// Q-ANS-36). For a narrow caller, whose read depends on the role, the page counts only what it lists (ownPage, Q-ANS-168).
func renderRoleLookup(doc []byte, repo string, owner, name string, keep func(pkg string) bool, narrow bool) ([]byte, error) {
	var page map[string]json.RawMessage
	if err := galaxydoc.Decode(doc, "a role lookup", &page); err != nil {
		return nil, err
	}
	if page == nil {
		return nil, invalidDocument("a role lookup", "it is not a JSON object")
	}
	var results []map[string]json.RawMessage
	if raw, ok := page["results"]; ok {
		if err := json.Unmarshal(raw, &results); err != nil {
			return nil, invalidDocument("a role lookup", "results is not a list of objects")
		}
	}
	kept := results[:0]
	for _, r := range results {
		id := roleIDIn(r["id"]) // a role without a usable id cannot be addressed
		if id == "" || !keep(RolePackage(id)) {
			continue
		}
		withoutGitHubRepository(r)
		r["url"] = rawString(repo + "v1/roles/" + id + "/")
		if raw, ok := r["related"]; ok {
			var rel map[string]string
			if json.Unmarshal(raw, &rel) == nil {
				for k := range rel {
					rel[k] = repo + "v1/roles/" + id + "/" + k + "/"
				}
				r["related"], _ = json.Marshal(rel) //nolint:errcheck // a map of strings
			}
		}
		kept = append(kept, r)
	}
	keptCount(page, len(results), len(kept))
	if narrow {
		ownPage(page, len(kept))
	}
	q := url.Values{}
	if owner != "" {
		q.Set("owner__username", owner)
		q.Set("name", name)
	}
	return renderRolePage(page, kept, repo, "v1/roles/", q, roleVersionsPageSize)
}

// withoutGitHubRepository takes github_user and github_repo out of a role a client is served (R-ANS-020, Q-ANS-165): ansible-galaxy
// downloads https://github.com/<github_user>/<github_repo>/archive/<version>.tar.gz for a version that Quader's list does not have
// (GalaxyRole.fetch), which would send the client past Quader. The facts the screens show are read from the stored document (roleFacts).
func withoutGitHubRepository(r map[string]json.RawMessage) {
	delete(r, "github_user")
	delete(r, "github_repo")
}

func rawString(s string) json.RawMessage {
	b, _ := json.Marshal(s) //nolint:errcheck // a string always marshals
	return b
}
