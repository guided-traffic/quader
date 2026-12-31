package ansible

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection"
	"github.com/guided-traffic/quader/internal/formats/ansible/galaxydoc"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// discovery is what the stored discovery document of an upstream parsed to (R-ANS-016): the path prefixes of its v3 and v1 APIs,
// each relative to the API root, with their trailing slash; v1 is "" when the upstream serves collections only.
type discovery struct{ v3, v1 string }

// DiscoveryDocument names the API root of the upstream: a metadata document of the repository like any other, stored, revalidated
// and collapsed by the engine, resolved before the first request that needs an address (R-ANS-016).
func (remoteAdapter) DiscoveryDocument() (formats.Path, string, bool) {
	return formats.Path{Path: RootDocument}, documentVariant, true
}

// ParseDiscovery reads the stored API root.
func (remoteAdapter) ParseDiscovery(_ context.Context, _ formats.RemoteContext, doc []byte) (any, error) {
	return parseDiscovery(doc)
}

// parseDiscovery reads {"available_versions": {"v3": "v3/", "v1": "v1/"}}. The v3 API is required, v1 optional. A prefix that is
// absolute, has a scheme, leaves the API root or holds a query is refused (R-ANS-016): every upstream address is built from the
// repository's URL and a relative prefix, so a document cannot send quader elsewhere.
func parseDiscovery(doc []byte) (*discovery, error) {
	var d struct {
		Available map[string]string `json:"available_versions"`
	}
	err := galaxydoc.Decode(doc, "an API root", &d)
	if galaxydoc.Crossed(err) != nil {
		return nil, err
	}
	if err != nil || d.Available == nil {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed,
			"The upstream did not answer a Galaxy API root (a JSON object with available_versions). The API root of a Galaxy usually ends in /api/.")
	}
	out := &discovery{}
	for key, dst := range map[string]*string{"v3": &out.v3, "v1": &out.v1} {
		raw, ok := d.Available[key]
		if !ok {
			continue
		}
		prefix, err := cleanPrefix(raw)
		if err != nil {
			return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The upstream's API root names the "+key+" API at "+strconv.Quote(raw)+", which is not a path below the API root.")
		}
		*dst = prefix
	}
	if out.v3 == "" {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The upstream's API root lists no v3 API, which collections need.")
	}
	return out, nil
}

var errBadPrefix = errors.New("not a relative path")

func cleanPrefix(raw string) (string, error) {
	if raw == "" || len(raw) > 128 || strings.ContainsAny(raw, "?#\\ \t\r\n") || strings.Contains(raw, "://") || strings.HasPrefix(raw, "/") {
		return "", errBadPrefix
	}
	for _, seg := range strings.Split(strings.TrimSuffix(raw, "/"), "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", errBadPrefix
		}
	}
	return strings.TrimSuffix(raw, "/") + "/", nil
}

// discoveryOf returns what the engine resolved for the fetch.
func discoveryOf(rc formats.RemoteContext) (*discovery, error) {
	d, ok := rc.Discovery.(*discovery)
	if !ok || d == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The upstream addresses of the Ansible remote were requested before its API root was resolved.")
	}
	return d, nil
}

// UpstreamRequest maps a canonical path to the upstream request (R-ANS-016, R-ANS-017): the API root is the remote's URL itself,
// every other address is the URL, a prefix the root announced and the Galaxy path. The address of an archive that the version
// document named is the URL map's (R-REPO-043); the address built here is the default the map replaces.
func (remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, variant string) (*http.Request, error) {
	t, err := parseTarget(p)
	if err != nil {
		return nil, err
	}
	var u *url.URL
	if t.kind == kindRoot {
		c := *rc.Upstream
		c.User, c.Fragment, c.RawFragment = nil, "", ""
		u = &c
	} else {
		d, err := discoveryOf(rc)
		if err != nil {
			return nil, err
		}
		if u, err = upstreamURL(rc.Upstream, d, t, variant); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	if t.kind != kindArchive && t.kind != kindRoleArchive {
		req.Header.Set("Accept", "application/json")
	}
	return req, nil
}

// galaxyURL is an address below the API root: the root's path, the prefix the root announced and the segments, each of them encoded
// as one path segment by the one builder of upstream addresses (upstreamurl, R-REPO-025), so neither a name of the client's path nor a
// prefix of the upstream's answer reaches the wire as a dot segment or a path parameter. dir ends the path in "/", as the Galaxy's
// documents and lists are addressed; a file is not.
func galaxyURL(root *url.URL, prefix, query string, dir bool, segs ...string) (*url.URL, error) {
	var all []string
	if p := strings.TrimSuffix(prefix, "/"); p != "" {
		all = strings.Split(p, "/")
	}
	join := upstreamurl.Join
	if dir {
		join = upstreamurl.Dir
	}
	u, err := join(root, append(all, segs...)...)
	if err != nil {
		return nil, err
	}
	u.RawQuery = query
	return u, nil
}

// upstreamURL is the address of a document or file below the API root.
func upstreamURL(root *url.URL, d *discovery, t target, variant string) (*url.URL, error) {
	coll := func(t target, more ...string) []string { return append([]string{"collections", t.ns, t.name}, more...) }
	switch t.kind {
	case kindCollection:
		return galaxyURL(root, d.v3, "", true, coll(t)...)
	case kindVersions:
		offset, ok := parseOffsetVariant(variant)
		if !ok {
			return nil, errs.E(errs.Internal, errs.CodeInternal, "The version list of a collection is stored in pages with the variant offset=<n>.")
		}
		return galaxyURL(root, d.v3, "limit="+strconv.Itoa(upstreamListLimit)+"&offset="+strconv.Itoa(offset), true, coll(t, "versions")...)
	case kindVersion:
		return galaxyURL(root, d.v3, "", true, coll(t, "versions", t.version)...)
	case kindDocs:
		// The default address; the version document's own href, when it has a usable one, replaces it through the URL map (R-ANS-035).
		return galaxyURL(root, d.v3, "", true, coll(t, "versions", t.version, segDocsBlob)...)
	case kindArchive:
		return galaxyURL(root, d.v3, "", false, "artifacts", "collections", t.file)
	}
	if d.v1 == "" {
		return nil, missing()
	}
	switch t.kind {
	case kindRoleLookup:
		owner, name, ok := parseLookupVariant(variant)
		if !ok {
			return nil, errs.E(errs.Internal, errs.CodeInternal, "The role lookup is stored with the variant owner=<owner>&name=<name>.")
		}
		return galaxyURL(root, d.v1, "owner__username="+url.QueryEscape(owner)+"&name="+url.QueryEscape(name), true, "roles")
	case kindRoleVersions:
		page, ok := parsePageVariant(variant)
		if !ok {
			return nil, errs.E(errs.Internal, errs.CodeInternal, "The versions of a role are stored in pages with the variant page=<n>.")
		}
		return galaxyURL(root, d.v1, "page_size="+strconv.Itoa(roleVersionsPageSize)+"&page="+strconv.Itoa(page), true, "roles", t.roleID, "versions")
	case kindRoleArchive:
		return galaxyURL(root, d.v1, "", false, "roles", "archives", t.roleID, t.roleRef+collection.ArchiveSuffix)
	case kindRoleContent:
		return galaxyURL(root, d.v1, "", true, "roles", t.roleID, "content")
	case kindRole:
		return galaxyURL(root, d.v1, "", true, "roles", t.roleID)
	}
	return nil, missing()
}

// announcedOf is the row a version document announces (R-ANS-018); the repository id is the data port's argument.
func announcedOf(ns, name, ver string, sha [32]byte, size int64, requires string) rows.Announced {
	return rows.Announced{Name: ns + "." + name, Version: ver, SHA256: sha, Size: size, RequiresAnsible: requires}
}
