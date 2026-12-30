package composer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The upstream's packages.json is a remote's discovery document (R-COMPOSER-014, Q-COMPOSER-17): the engine stores it at
// upstream/packages.json, revalidates it under the metadata period and hands what ParseDiscovery read of it to every other request of a
// fetch. Its metadata-url is the address of every package's documents, its filter the lists the remote announces (R-COMPOSER-022), its
// search the catalogue's search (R-COMPOSER-018).
//
//	{"metadata-url":"https://repo.packagist.org/p2/%package%.json","filter":{"metadata":true,"lists":{"malware":{"enabled":true}}}}
//	   p2/monolog/monolog.json     ─▶ https://repo.packagist.org/p2/monolog/monolog.json
//	   p2/monolog/monolog~dev.json ─▶ https://repo.packagist.org/p2/monolog/monolog~dev.json
//	   a host-relative "/p2/%package%.json" is resolved against the upstream URL's scheme and host, as Composer resolves it

// UpstreamDiscoveryPath is where a remote stores its upstream's packages.json. The path is no path of the layout: no route answers it, so
// a client never reads the upstream's document in place of the remote's own (R-COMPOSER-002).
const UpstreamDiscoveryPath = "upstream/" + FileRoot

// maxDiscoveryBytes bounds an upstream's packages.json: Packagist's is under 1 KiB [V-live].
const maxDiscoveryBytes = 1 << 20

// The placeholders of the templates of packages.json: the package's name in a metadata-url, the query and the package type in a search.
const (
	markerPackage = "%package%"
	markerQuery   = "%query%"
	markerType    = "%type%"
)

// upstreamRoot is what a remote reads of its upstream's packages.json.
type upstreamRoot struct {
	// metadataURL is the template of a package's documents as the upstream wrote it: absolute, or host-relative (a path from "/").
	metadataURL string
	// lists are the filter lists the upstream announces with metadata true, as it wrote them; nil for none (R-COMPOSER-022).
	lists json.RawMessage
	// search is the template of the upstream's search as it wrote it, absolute or host-relative, with %query%; "" for none or one
	// Composer could not use either (R-COMPOSER-018).
	search string
}

// parseRoot reads an upstream's packages.json (R-COMPOSER-014): a JSON object whose metadata-url holds %package% and is an absolute http
// or https URL or a path from "/". A document without one is a Composer 1 repository's or none at all: 502, as Quader reads Composer 2
// repositories only (Q-COMPOSER-2). The filter lists are read leniently: a filter Quader does not understand announces none.
func parseRoot(doc []byte) (*upstreamRoot, error) {
	if !utf8.Valid(doc) {
		return nil, notARoot("it is not UTF-8")
	}
	var in struct {
		MetadataURL *string         `json:"metadata-url"`
		Filter      json.RawMessage `json:"filter"`
		Search      json.RawMessage `json:"search"`
	}
	if err := untrusted.UnmarshalJSON(doc, untrusted.Limits{DocumentBytes: maxDiscoveryBytes}, &in); err != nil {
		return nil, notARoot(strings.TrimSuffix(err.Error(), "."), errs.WithCause(err))
	}
	if in.MetadataURL == nil || !strings.Contains(*in.MetadataURL, markerPackage) {
		return nil, notARoot("it names no metadata-url, as a Composer 1 repository's does not; Quader reads Composer 2 repositories")
	}
	if !validTemplate(*in.MetadataURL) {
		return nil, notARoot("its metadata-url is neither an absolute http or https URL nor a path from /")
	}
	return &upstreamRoot{metadataURL: *in.MetadataURL, lists: filterLists(in.Filter), search: searchTemplate(in.Search)}, nil
}

// searchTemplate is the upstream's search template (R-COMPOSER-018), read leniently: a string with %query% that is absolute http or
// https or a path from "/", as Composer resolves it; anything else is no search, and the remote looks packages up by name alone.
func searchTemplate(raw json.RawMessage) string {
	var t string
	if len(raw) == 0 || json.Unmarshal(raw, &t) != nil || !strings.Contains(t, markerQuery) {
		return ""
	}
	if !validTemplate(strings.NewReplacer(markerQuery, "q", markerType, "").Replace(t)) {
		return ""
	}
	return t
}

// validTemplate reports whether a metadata-url is one Composer resolves: absolute http or https with a host, or a path from "/".
func validTemplate(t string) bool {
	probe := strings.ReplaceAll(t, markerPackage, "a/b")
	if strings.HasPrefix(probe, "/") && !strings.HasPrefix(probe, "//") {
		u, err := url.Parse(probe)
		return err == nil && u.Host == "" && u.Scheme == ""
	}
	_, err := webURL(probe)
	return err == nil
}

// errNotWebURL is webURL's refusal: the caller says what it means (an entry left out, a document's address the upstream failed at).
var errNotWebURL = errors.New("no absolute http or https URL")

// webURL parses an absolute http or https URL with a host and without a user or a fragment.
func webURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.Fragment != "" {
		return nil, errNotWebURL
	}
	return u, nil
}

// filterLists are the lists of an upstream's filter (R-COMPOSER-022): its lists member, a JSON object of at least one list, when the
// filter says metadata true; nil otherwise. The summary-url and the api-url are not read: the remote names neither (Q-COMPOSER-27).
func filterLists(raw json.RawMessage) json.RawMessage {
	var f struct {
		Metadata bool            `json:"metadata"`
		Lists    json.RawMessage `json:"lists"`
	}
	var lists map[string]json.RawMessage
	if len(raw) == 0 || json.Unmarshal(raw, &f) != nil || !f.Metadata || json.Unmarshal(f.Lists, &lists) != nil || len(lists) == 0 {
		return nil
	}
	var out bytes.Buffer
	if json.Compact(&out, f.Lists) != nil {
		return nil
	}
	return out.Bytes()
}

// notARoot is the 502 of an upstream's packages.json that Composer 2 could not read either.
func notARoot(why string, opts ...errs.Option) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's packages.json is no Composer 2 repository's: "+why+".", opts...)
}

// resolve resolves an address of packages.json as Composer does (ComposerRepository::canonicalizeUrl): a path from "/" against the
// upstream URL's scheme and host, any other address as it is.
func resolve(upstream *url.URL, raw string) (*url.URL, error) {
	if strings.HasPrefix(raw, "/") {
		if upstream == nil {
			return nil, errs.E(errs.Internal, errs.CodeInternal, "composer: the remote has no upstream URL")
		}
		raw = upstream.Scheme + "://" + upstream.Host + raw
	}
	u, err := webURL(raw)
	if err != nil {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The address "+raw+" is no absolute http or https URL.")
	}
	return u, nil
}

// searchURL is the address of a search for q (R-COMPOSER-018): the search template with %query% the query escaped as a URL's query
// value and %type% empty, as Composer sends a search without --type, resolved as Composer resolves it.
func (r *upstreamRoot) searchURL(upstream *url.URL, q string) (*url.URL, error) {
	return resolve(upstream, strings.NewReplacer(markerQuery, url.QueryEscape(q), markerType, "").Replace(r.search))
}

// documentURL is the upstream address of a package's document (R-COMPOSER-014): the metadata-url with %package% replaced by the name, or
// by the name and ~dev for the dev versions' document; a host-relative one resolved against the upstream URL's scheme and host.
func (r *upstreamRoot) documentURL(upstream *url.URL, name string, dev bool) (*url.URL, error) {
	if dev {
		name += devSuffix
	}
	return resolve(upstream, strings.ReplaceAll(r.metadataURL, markerPackage, name))
}

// DiscoveryDocument names the upstream's packages.json (R-COMPOSER-014).
func (remoteAdapter) DiscoveryDocument() (formats.Path, string, bool) {
	return formats.Path{Path: UpstreamDiscoveryPath}, "", true
}

// ParseDiscovery reads the stored packages.json.
func (remoteAdapter) ParseDiscovery(_ context.Context, _ formats.RemoteContext, doc []byte) (any, error) {
	return parseRoot(doc)
}

// rootOf is what ParseDiscovery read of the upstream's packages.json, handed to a request of the fetch.
func rootOf(rc formats.RemoteContext) (*upstreamRoot, error) {
	if r, ok := rc.Discovery.(*upstreamRoot); ok && r != nil {
		return r, nil
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "composer: the upstream's packages.json was not read before the request")
}

// filterMember is the member filter of packages.json (R-COMPOSER-022, Q-COMPOSER-27): a remote announces the lists its upstream
// announces, metadata true and without a summary-url or an api-url, so that Composer reads the marks from the documents it fetches
// anyway; a virtual repository announces the union of its remote members' lists (memberLists); a remote whose upstream announces none, and
// a local, announce none. The upstream's packages.json is read through the engine under its period: a remote that cannot read it answers
// 502.
func filterMember(ctx context.Context, rq *formats.Request) (json.RawMessage, error) {
	var lists json.RawMessage
	switch rq.Repo.Class {
	case formats.Remote:
		root, err := storedRoot(ctx, rq)
		if err != nil {
			return nil, err
		}
		lists = root.lists
	case formats.Virtual:
		var err error
		if lists, err = memberLists(ctx, rq); err != nil {
			return nil, err
		}
	}
	if lists == nil {
		return nil, nil
	}
	return json.Marshal(struct {
		Metadata bool            `json:"metadata"`
		Lists    json.RawMessage `json:"lists"`
	}{true, lists})
}

// memberLists is the union of the lists a virtual repository's remote members announce (R-COMPOSER-022): each list once, as the first
// member in the members' order wrote it; nil for none. A member whose upstream's packages.json cannot be read for the caller is left out,
// as a merge leaves out a member that cannot answer (R-REPO-020): the root document of the virtual is the one Composer reads first, and the
// lists only name what its documents may mark.
func memberLists(ctx context.Context, rq *formats.Request) (json.RawMessage, error) {
	union := map[string]json.RawMessage{}
	for _, m := range rq.Repo.Members() {
		if m.Class != formats.Remote {
			continue
		}
		mrq, err := rq.Member(&m)
		if err != nil {
			return nil, err
		}
		root, err := storedRoot(ctx, mrq)
		switch {
		case err == nil:
		case ctx.Err() != nil || errs.KindOf(err) == errs.Internal:
			return nil, err
		default:
			continue
		}
		var lists map[string]json.RawMessage
		if json.Unmarshal(root.lists, &lists) != nil {
			continue
		}
		for name, l := range lists {
			if _, ok := union[name]; !ok {
				union[name] = l
			}
		}
	}
	if len(union) == 0 {
		return nil, nil
	}
	return json.Marshal(union)
}

// storedRoot reads the upstream's packages.json through the engine (fresh, revalidated or fetched) and parses it.
func storedRoot(ctx context.Context, rq *formats.Request) (*upstreamRoot, error) {
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: UpstreamDiscoveryPath}, "")
	if err != nil {
		return nil, err
	}
	if doc.Status.Negative {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError,
			"The upstream has no packages.json at its URL: a Composer repository's URL is the one before packages.json.")
	}
	b, err := doc.Bytes(ctx)
	if err != nil {
		return nil, err
	}
	return parseRoot(b)
}
