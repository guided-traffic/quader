package ansible

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection"
	"github.com/guided-traffic/quader/internal/formats/ansible/galaxydoc"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The remote class (R-ANS-016 to R-ANS-018, R-ANS-020). The remote engine owns the request path, the freshness, the collapsing of
// concurrent fetches, the negative cache and the circuit (R-REPO-025 to R-REPO-031); this file is what the Galaxy adds to it: where
// the upstream's documents are (its API root), what a fetched document must be before it is stored, and what is recorded of it in the
// transaction that stores it. The documents a client sees are rendered from the stored ones (handlers_remote.go), the digest rule is
// remote_gate.go and the inspection of a fetched archive remote_fill.go.

// remoteAdapter embeds the defaults of the contract: no pass-through query (the Galaxy has no Volatile route a remote forwards).
type remoteAdapter struct {
	formats.RemoteBase
	f *Format
}

var (
	_ formats.RemoteAdapter = remoteAdapter{}
	_ formats.Discoverer    = remoteAdapter{}
	_ formats.FillInspector = remoteAdapter{}
	_ FillCommitter         = remoteAdapter{}
)

// AcceptResponse lets every 2xx response through, except a role archive that declares more than ansible.role_archive_max_bytes
// (R-ANS-020, R-ANS-031); a body of unknown length is bounded as it is read. A media type that does not belong (an HTML page in place
// of a document) is refused by the engine's block list before a byte is stored (R-REPO-042), and a body that is no document by
// PrepareFill.
func (remoteAdapter) AcceptResponse(p formats.Path, resp *http.Response) error {
	t, err := parseTarget(p)
	if err != nil {
		return nil //nolint:nilerr // a path that is no document of the remote is not a role archive
	}
	if t.kind != kindRoleArchive {
		return nil
	}
	limit := roleArchiveLimit()
	if resp.ContentLength > limit {
		return roleArchiveTooLarge(limit, resp.ContentLength)
	}
	resp.Body = &limitedBody{rc: resp.Body, left: limit, limit: limit}
	return nil
}

// roleArchiveTooLarge is the refusal of a role's archive of size bytes, or of at least that many.
func roleArchiveTooLarge(limit, size int64) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
		"The role archive is larger than ansible.role_archive_max_bytes ("+strconv.FormatInt(limit, 10)+" bytes).",
		errs.WithBound(errs.BoundRoleArchiveBytes, limit, size))
}

// limitedBody fails a read that goes past the limit with the error of an item that is too large.
type limitedBody struct {
	rc    io.ReadCloser
	left  int64
	limit int64
}

func (b *limitedBody) Read(p []byte) (int, error) {
	if b.left <= 0 {
		// One more byte decides whether the body ended exactly at the limit.
		var one [1]byte
		n, err := b.rc.Read(one[:])
		if n > 0 {
			return 0, roleArchiveTooLarge(b.limit, b.limit+1)
		}
		return 0, err
	}
	if int64(len(p)) > b.left {
		p = p[:b.left]
	}
	n, err := b.rc.Read(p)
	b.left -= int64(n)
	return n, err
}

func (b *limitedBody) Close() error { return b.rc.Close() }

// ExpectsType declares the media types of the Galaxy's resources, so that the engine does not block them even when the block list
// grows: a document is JSON, an archive a gzip stream or an octet stream.
func (remoteAdapter) ExpectsType(p formats.Path, mediaType string) bool {
	t, err := parseTarget(p)
	if err != nil {
		return false
	}
	archive := t.kind == kindArchive || t.kind == kindRoleArchive
	switch strings.ToLower(mediaType) {
	case "application/json":
		return !archive
	case "application/octet-stream", "application/gzip", "application/x-gzip", "application/x-tar", "application/x-compressed-tar", "binary/octet-stream":
		return archive
	}
	return false
}

// fillData is what PrepareFill hands OnFill.
type fillData struct {
	kind docKind
	pkg  string
	size int64
	// announced is the digest a version document announces.
	announced rows.Announced
	// dropped is the number of role versions the host rule removed from a role's version list.
	dropped int
	// version is the version of a version document or a docs-blob document.
	version string
	// fetchDocs is ansible.fetchDocumentation of the repository at the time of the fill; docsURL says that a version document names a
	// usable address for its documentation (R-ANS-035).
	fetchDocs, docsURL bool
	// docs is the parsed docs-blob document of a documentation fill.
	docs *rows.DocSet
	// roles are the facts of the roles of a lookup or of a role's document (R-ANS-056); content is the README of a role's content document.
	roles   []rows.Role
	content *roleContent
	// deprecated is the flag of a collection document (R-ANS-060).
	deprecated bool
	// listed are the versions a page of a collection's version list names, and whole says the page is the first and names every
	// version the list counts (repositories-and-proxy.md R-REPO-079).
	listed []string
	whole  bool
}

// PrepareFill checks a fetched metadata document before anything is stored, outside every transaction (R-ARCH-019): an upstream
// document that is not the document its path promises is the 502 upstream_unavailable with the previous entry kept. It returns the
// URL-map rows of the archives the document names (R-REPO-043) and the digest a version document announces.
func (a remoteAdapter) PrepareFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, variant string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	t, err := parseTarget(p)
	if err != nil || variant == "" {
		return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "The Ansible remote fills metadata documents of the paths it stores only.", errs.WithCause(err))
	}
	if size > MaxDocumentBytes {
		var cause error
		if t.kind == kindDocs {
			cause = galaxydoc.ErrDocsTooLarge
		}
		return formats.Prepared{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "The upstream document is larger than the limit of documents held in memory.",
			errs.WithBound(errs.BoundUpstreamDocumentBytes, MaxDocumentBytes, size), errs.WithCause(cause))
	}
	if t.kind == kindRole {
		if err := checkRoleSize(size); err != nil {
			return formats.Prepared{}, err
		}
	}
	doc, err := io.ReadAll(io.NewSectionReader(body, 0, size))
	if err != nil {
		return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "The fetched document cannot be read.", errs.WithCause(err))
	}
	settings, _ := rc.Repo.Remote()
	hosts := make([]string, len(settings.ExtraHosts))
	for i, h := range settings.ExtraHosts {
		hosts[i] = h.Pattern
	}
	out := formats.Prepared{}
	data := fillData{kind: t.kind, pkg: t.pkg(), size: size, version: t.version}
	switch t.kind {
	case kindRoot:
		_, err = parseDiscovery(doc)
	case kindCollection:
		data.deprecated, err = a.checkCollection(doc, t)
	case kindVersions:
		offset, ok := parseOffsetVariant(variant)
		if !ok {
			err = errs.E(errs.Internal, errs.CodeInternal, "The version list of a collection is stored in pages with the variant offset=<n>.")
			break
		}
		var pg upstreamPage
		if pg, err = parsePage(doc); err == nil {
			for _, e := range pg.entries {
				data.listed = append(data.listed, e.Version)
			}
			data.whole = offset == 0 && len(pg.entries) == pg.count
		}
	case kindVersion:
		out.Mappings, data.announced, err = a.checkVersion(rc, hosts, doc, t)
		if err == nil {
			data.fetchDocs = memberSettings(rc.Settings).FetchDocumentation
			if u, ok := docsAddress(rc, hosts, doc, t); ok {
				out.Mappings = append(out.Mappings, formats.URLMapping{Path: formats.Path{Path: DocsDocumentPath(t.ns, t.name, t.version)}, Upstream: u})
				data.docsURL = true
			}
		}
	case kindDocs:
		var set rows.DocSet
		if set, err = galaxydoc.ParseUpstreamDocs(doc); err != nil {
			err = unreadDocument("a documentation document", err)
			break
		}
		data.docs = &set
	case kindRoleLookup:
		if _, _, ok := parseLookupVariant(variant); !ok {
			err = errs.E(errs.Internal, errs.CodeInternal, "The role lookup is stored with the variant owner=<owner>&name=<name>.")
			break
		}
		if err = checkRoleLookup(doc); err == nil {
			data.roles, data.fetchDocs = factsOfRoles(ctx, doc), memberSettings(rc.Settings).FetchDocumentation
		}
	case kindRoleContent:
		var c roleContent
		if c, err = parseRoleContent(doc); err == nil {
			data.content = &c
		}
	case kindRole:
		if data.roles, err = checkRoleDocument(doc, t.roleID); err == nil {
			data.fetchDocs = memberSettings(rc.Settings).FetchDocumentation
		}
	case kindRoleVersions:
		if _, ok := parsePageVariant(variant); !ok {
			err = errs.E(errs.Internal, errs.CodeInternal, "The versions of a role are stored in pages with the variant page=<n>.")
			break
		}
		out.Mappings, data.dropped, err = a.roleMappings(hosts, rc.Upstream, doc, t)
	default:
		err = errs.E(errs.Internal, errs.CodeInternal, "The Ansible remote fills metadata documents only.")
	}
	if err != nil {
		return formats.Prepared{}, err
	}
	// The texts the data keeps are parts of the document: its size stands for them (Q-ARCH-1566).
	if err := workmem.Hold(ctx, size+workmem.Texts(data.listed)); err != nil {
		return formats.Prepared{}, err
	}
	out.Data = data
	return out, nil
}

func (remoteAdapter) checkCollection(doc []byte, t target) (deprecated bool, err error) {
	s, err := parseUpstreamCollection(doc)
	if err != nil {
		return false, err
	}
	if s.Namespace != t.ns || s.Name != t.name {
		return false, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed,
			"The upstream answered the collection "+t.ns+"."+t.name+" with the document of "+s.Namespace+"."+s.Name+" (identity_mismatch).")
	}
	return s.Deprecated, nil
}

// checkVersion validates a version document before anything is stored (R-ANS-017): the identity in the document is the path's, the
// digest is 64 hexadecimal digits (ParseUpstreamVersion), and the download_url is an http or https URL on the upstream's host or an
// extra host. It returns the URL-map row of the archive and the digest the document announces.
func (remoteAdapter) checkVersion(rc formats.RemoteContext, hosts []string, doc []byte, t target) ([]formats.URLMapping, rows.Announced, error) {
	v, dl, err := galaxydoc.ParseUpstreamVersion(doc)
	if err != nil {
		return nil, rows.Announced{}, unreadDocument("a version document", err)
	}
	if !strings.EqualFold(v.Namespace, t.ns) || !strings.EqualFold(v.Name, t.name) || v.Version != t.version {
		return nil, rows.Announced{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed,
			"The upstream answered the version "+t.ns+"."+t.name+" "+t.version+" with the document of "+v.Namespace+"."+v.Name+" "+v.Version+" (identity_mismatch).")
	}
	ref, err := url.Parse(dl)
	if err != nil || (!ref.IsAbs() && !strings.HasPrefix(dl, "/")) {
		return nil, rows.Announced{}, invalidDocument("a version document", "its download_url is neither absolute nor a path from the root")
	}
	u := rc.Upstream.ResolveReference(ref)
	u.User, u.Fragment, u.RawFragment = nil, "", ""
	if !collectionHostAllowed(hosts, rc.Upstream, u) {
		return nil, rows.Announced{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed,
			"The version document names its archive at "+u.Scheme+"://"+u.Host+", which is neither the upstream's origin nor a host in the extra hosts of the repository.")
	}
	maps := []formats.URLMapping{{Path: formats.Path{Path: ArtifactPath(t.ns, t.name, t.version)}, Upstream: u.String()}}
	return maps, announcedOf(t.ns, t.name, t.version, v.SHA256, v.Size, v.RequiresAnsible), nil
}

// docsAddress is the address of the documentation of a version: the href of its version document plus "docs-blob/" (R-ANS-035). It is
// used only when collectionHostAllowed takes the address (the upstream's origin or an extra host) and its path ends in
// /versions/<version>/docs-blob/; the engine takes it from the URL map in place of the address it derives, so the request never names
// it.
func docsAddress(rc formats.RemoteContext, hosts []string, doc []byte, t target) (string, bool) {
	href := galaxydoc.UpstreamHref(doc)
	if href == "" {
		return "", false
	}
	ref, err := url.Parse(href)
	if err != nil {
		return "", false
	}
	u := rc.Upstream.ResolveReference(ref)
	u.User, u.Fragment, u.RawFragment, u.RawQuery = nil, "", "", ""
	if !collectionHostAllowed(hosts, rc.Upstream, u) {
		return "", false
	}
	base := strings.TrimSuffix(u.Path, "/")
	if !strings.HasSuffix(base, "/versions/"+t.version) {
		return "", false
	}
	u.Path = base + "/" + segDocsBlob + "/"
	u.RawPath = ""
	return u.String(), true
}

// keepEveryRole keeps every role of a lookup whose reading has no caller: the check of a fetched document and the rewrite of the kit.
func keepEveryRole(string) bool { return true }

func checkRoleLookup(doc []byte) error {
	_, err := renderRoleLookup(doc, "https://quader.invalid/", "o", "n", keepEveryRole, false)
	return err
}

// roleMappings records the archive address of every version of a role's version list that passes the host rule (R-ANS-020): the path
// is built from the role id of the document's own path and the version name, so a document cannot map another role's path.
func (remoteAdapter) roleMappings(hosts []string, upstream *url.URL, doc []byte, t target) ([]formats.URLMapping, int, error) {
	page, err := parseRoleVersions(doc, func(u string) bool { return roleHostAllowed(hosts, upstream, u) })
	if err != nil {
		return nil, 0, err
	}
	maps := make([]formats.URLMapping, 0, len(page.kept))
	for _, e := range page.kept {
		maps = append(maps, formats.URLMapping{Path: formats.Path{Path: RoleArchivePath(t.roleID, e.ref)}, Upstream: e.url})
	}
	return maps, page.dropped, nil
}

// OnFill runs in the transaction that upserts the document's cache entry. A version document records the digest it announces
// (RecordAnnounced: the first digest of a cached version stays, R-ANS-018); every fill of a package's document signals the early
// eviction of the merged documents that contain it (R-REPO-020). The records are written only when the fill is not a stale copy of
// the stored document: a stored entry that was fetched later stays, and the records describe it.
func (a remoteAdapter) OnFill(ctx context.Context, tx formats.Tx, ev formats.FillEvent) (formats.FillDecision, error) {
	data, ok := ev.Prepared.Data.(fillData)
	if !ok {
		return formats.FillByFetchTime, errs.E(errs.Internal, errs.CodeInternal, "The fill carries no checked document.")
	}
	if !ev.StoredAt.IsZero() && ev.StoredAt.After(ev.FetchedAt) {
		return formats.FillKeepStored, nil
	}
	rep := a.f.remoteMetricsOfPort(ev.Data)
	rep.observe(data)
	if data.kind == kindVersion {
		st, ok := ev.Data.(Store)
		if !ok {
			return formats.FillByFetchTime, errs.E(errs.Internal, errs.CodeInternal, "The Ansible data port is not bound.")
		}
		prev, had, err := st.Announced(ctx, ev.Repo.ID, data.announced.Name, data.announced.Version)
		if err != nil {
			return formats.FillByFetchTime, err
		}
		if _, err := st.RecordAnnounced(ctx, tx, ev.Repo.ID, []rows.Announced{data.announced}); err != nil {
			return formats.FillByFetchTime, err
		}
		if err := queueDocs(ctx, tx, st, ev.Repo.ID, data, had && prev.SHA256 != data.announced.SHA256); err != nil {
			return formats.FillByFetchTime, err
		}
	}
	if data.kind == kindCollection {
		// The upstream's flag of the collection, for the screens of the remote (R-ANS-060); the document itself is served as stored.
		st, ok := ev.Data.(Store)
		if !ok {
			return formats.FillByFetchTime, errs.E(errs.Internal, errs.CodeInternal, "The Ansible data port is not bound.")
		}
		if err := st.SetUpstreamDeprecated(ctx, tx, ev.Repo.ID, data.pkg, data.deprecated); err != nil {
			return formats.FillByFetchTime, err
		}
	}
	if data.kind == kindDocs && data.docs != nil {
		st, ok := ev.Data.(Store)
		if !ok {
			return formats.FillByFetchTime, errs.E(errs.Internal, errs.CodeInternal, "The Ansible data port is not bound.")
		}
		if err := st.PutDocs(ctx, tx, ev.Repo.ID, data.pkg, data.version, *data.docs); err != nil {
			return formats.FillByFetchTime, err
		}
		a.f.countFill(ev.Data, fillAvailable)
	}
	switch data.kind {
	case kindRoleVersions:
		rep.rolesDropped(ev.Repo.Name.String(), data.dropped)
	case kindRoleLookup, kindRole:
		if err := a.onRoleFacts(ctx, tx, ev, data); err != nil {
			return formats.FillByFetchTime, err
		}
	case kindRoleContent:
		return formats.FillByFetchTime, onRoleContent(ctx, tx, ev, data)
	}
	if data.pkg == "" {
		return formats.FillByFetchTime, nil
	}
	return formats.FillByFetchTime, ev.Packages.Notify(catalog.MetadataChangedArea, catalog.PackageChanged(ev.Repo.ID, data.pkg))
}

// queueDocs decides, in the fill transaction of a version document, what becomes of the version's documentation (R-ANS-042): with
// ansible.fetchDocumentation on it queues the job when the version has no documentation and nothing is known about it, when the digest
// the document announces changed, or when a fetch that failed with upstream_error is more than an hour old; a document that names no usable
// address records that there is nothing to fetch. Another state that is known (documentation, pending, unavailable for a reason a retry
// would repeat, a recorded none) is not asked again until the digest changes.
func queueDocs(ctx context.Context, tx formats.Tx, st Store, repoID int64, data fillData, digestChanged bool) error {
	if !data.fetchDocs {
		return nil
	}
	state, err := st.DocState(ctx, repoID, data.pkg, data.version)
	if err != nil {
		return err
	}
	switch {
	case !data.docsURL:
		if state.State == rows.DocAvailable {
			return nil
		}
		return st.SetDocFetch(ctx, tx, repoID, data.pkg, data.version, rows.DocFetchNone, "")
	case digestChanged || state.State == rows.DocNone && !state.NoneKnown || state.RetryDue:
		return st.EnqueueDocsFill(ctx, tx, repoID, data.pkg, data.version)
	}
	return nil
}

// Rewrite renders a stored upstream document for one response of the serving repository (R-ANS-017): the documents carry the
// repository's addresses and nothing of the upstream's. The request path renders with the paging of the request (handlers_remote.go),
// which this is one instance of: a stored version-list page is shown as the page it is.
func (a remoteAdapter) Rewrite(_ context.Context, rc formats.RemoteContext, p formats.Path, doc []byte, links formats.LinkBuilder) ([]byte, error) {
	t, err := parseTarget(p)
	if err != nil {
		return nil, err
	}
	repo := links.Repository()
	addr := galaxydoc.Addr{Repo: repo, Namespace: t.ns, Name: t.name}
	settings, _ := rc.Repo.Remote()
	hosts := make([]string, len(settings.ExtraHosts))
	for i, h := range settings.ExtraHosts {
		hosts[i] = h.Pattern
	}
	switch t.kind {
	case kindRoot:
		d, err := parseDiscovery(doc)
		if err != nil {
			return nil, err
		}
		return galaxydoc.RenderRoot(d.v1 != ""), nil
	case kindCollection:
		s, err := parseUpstreamCollection(doc)
		if err != nil {
			return nil, err
		}
		return galaxydoc.RenderCollection(s, addr), nil
	case kindVersions:
		page, err := parsePage(doc)
		if err != nil {
			return nil, err
		}
		offset := pageOffsetOf(doc, len(page.entries), page.count)
		return galaxydoc.RenderVersionList(page.entries, page.count, upstreamListLimit, offset, addr), nil
	case kindVersion:
		v, _, err := galaxydoc.ParseUpstreamVersion(doc)
		if err != nil {
			return nil, unreadDocument("a version document", err)
		}
		v.Filename = ArtifactFile(t.ns, t.name, t.version)
		return galaxydoc.RenderVersion(v, addr), nil
	case kindDocs, kindRoleContent, kindRole:
		// The documentation and a role's README hold HTML of the upstream, which only the Host's renderer sanitizes: a route or the
		// screens render it (remoteDocs, R-ANS-056), never this document as it came. A role's own document is served by no route.
		return nil, missing()
	case kindRoleLookup:
		// No caller here: the request path decides each role for its caller (remoteRoleFind).
		return renderRoleLookup(doc, repo, "", "", keepEveryRole, false)
	case kindRoleVersions:
		return renderRoleVersions(doc, t.roleID, repo, func(u string) bool { return roleHostAllowed(hosts, rc.Upstream, u) }, repo)
	}
	return nil, missing()
}

// ArtifactFile is the file name of the archive of a version as the repository serves it.
func ArtifactFile(ns, name, ver string) string { return collection.FileName(ns, name, ver) }

// ProbeContent implements [formats.RemoteAdapter]: the content of a collection version is its archive, of a role version its
// archive, which the probe names (R-REPO-065, Q-ANS-80).
func (remoteAdapter) ProbeContent(_ context.Context, _ discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	return formats.ProbeFiles(p), nil
}
