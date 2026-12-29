package v1

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/statusbadge"
	badgestore "github.com/guided-traffic/quader/internal/statusbadge/store"
)

// The status badges of a public package (api-and-ui.md R-API-087): GET /api/v1/projects/{projectKey}/repositories/{repoKey}/badges/
// {check}.{svg|json}. The address answers every caller as the endpoint's anonymous one (the authentication stage reads no credential on
// it, x-quader-credentials: ignored), decides in memory whether that caller may read the package, and serves the picture kept for the
// endpoint: from the replica's cache with no statement, after a change from its one row, and at an address's first request from what the
// anonymous reads answer now, which it keeps. Every refusal answers the same picture, "not found".

// BadgeStore keeps the pictures of the addresses (*badgestore.Store, the table status_badge).
type BadgeStore interface {
	// Get reads an address's pictures with one statement; false when none is kept.
	Get(ctx context.Context, k badgestore.Key) (badgestore.Pictures, bool, error)
	// Insert keeps an address's first pictures; a row the job wrote meanwhile stays.
	Insert(ctx context.Context, k badgestore.Key, p badgestore.Pictures, fingerprint string) error
}

// BadgeWrites is the question the read-only maintenance mode puts to the row of an address's first request (R-OPS-024): nil while
// writes are allowed. *sysstate.Store implements it.
type BadgeWrites interface {
	RefuseWrite(ctx context.Context) error
}

// StatusBadgeServices are what the address needs.
type StatusBadgeServices struct {
	// Store keeps the pictures; nil answers the address 503.
	Store BadgeStore
	// Cache is the replica's cache of kept addresses, flushed by the change area status_badge; nil reads the row every time.
	Cache *cache.Cache[badgestore.Key, badgestore.Pictures]
	// Refusals is the replica's cache of the addresses whose live read named nothing public, each kept for statusbadge.NotFoundFor (its safety
	// TTL), flushed by the same area; nil reads such an address live every time. Its key is the address's hash (refusalKey): the caller
	// chooses these addresses and their length, so the cache holds none of their text (Q-API-633).
	Refusals *cache.Cache[[sha256.Size]byte, struct{}]
	// Writes holds the first request's row back while the installation is in read-only maintenance mode; nil never does.
	Writes BadgeWrites
}

// fileSubjectPrefix marks a generic repository's file among the kept addresses: no package name starts with a slash.
const fileSubjectPrefix = "/"

// The caching of a found badge and of the "not found" picture (statusbadge.CacheControl): one value for every refusal, decided in memory
// or kept, so the header tells none apart. A replica keeps a refusal statusbadge.NotFoundFor, as long as its answer is fresh.
var (
	badgeCache         = statusbadge.CacheControl(true)
	badgeNotFoundCache = statusbadge.CacheControl(false)
)

// errBadgeRefused and errBadgeNotKept end a fill of the replica's cache without an entry: the live read named nothing public (kept among
// the refusals instead), or the pictures are answered but not kept while maintenance holds writes.
var (
	errBadgeRefused = errors.New("status badge: the address names nothing public")
	errBadgeNotKept = errors.New("status badge: not kept while writes are held")
)

// notFoundBadges renders the "not found" pictures once, for the server's life.
func notFoundBadges() badgestore.Pictures {
	out := badgestore.Pictures{}
	for _, c := range statusbadge.Checks() {
		out[c] = statusbadge.Render(statusbadge.NotFound(c))
	}
	return out
}

// badgeAddr is what a badge's address names besides its repository: a package (and a version) or a file.
type badgeAddr struct {
	pkg, version, path string
}

// badgeFile reads the last segment: the check and the form.
func badgeFile(s string) (statusbadge.Check, string, bool) {
	name, form, ok := strings.Cut(s, ".")
	c := statusbadge.Check(name)
	if !ok || !c.Valid() || (form != "svg" && form != "json") {
		return "", "", false
	}
	return c, form, true
}

// badgeAddress reads the query: exactly one of package and path, version only with package, nothing else.
func badgeAddress(r *http.Request) (badgeAddr, error) {
	q := r.URL.Query()
	for k, v := range q {
		if (k != "package" && k != "version" && k != "path") || len(v) != 1 {
			return badgeAddr{}, unreadParam(k, errs.ReasonUnknownMember, "is no parameter of a badge, or is given twice")
		}
	}
	a := badgeAddr{pkg: q.Get("package"), version: q.Get("version"), path: q.Get("path")}
	switch {
	case (a.pkg == "") == (a.path == ""):
		return a, refusedParam(errs.InvalidValue("package", errs.ReasonExactlyOne, "exactly one of package and path names what the badge shows"))
	case a.path != "" && q.Has("version"):
		return a, refusedParam(errs.InvalidValue("version", errs.ReasonNotForKind, "a file has no version"))
	case q.Has("version") && a.version == "":
		return a, refusedParam(errs.Required("version", "must not be empty"))
	}
	return a, nil
}

// badgeSinkKey carries the job's sink of a live read (WithBadgeSink).
type badgeSinkKey struct{}

// WithBadgeSink makes a request of the badge address that runs in process (the job status-badges, wire_status_badges.go) read the
// states live and put them into sink, empty for an address that names nothing public, instead of answering a picture: the job keeps the
// rows current with the same reads the address's first request makes.
func WithBadgeSink(ctx context.Context, sink *[]statusbadge.State) context.Context {
	return context.WithValue(ctx, badgeSinkKey{}, sink)
}

// GetStatusBadge implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/badges/{badge} (R-API-087).
func (s *Server) GetStatusBadge(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey, badge string, _ gen.GetStatusBadgeParams) {
	check, form, ok := badgeFile(badge)
	a, err := badgeAddress(r)
	if err == nil && !ok {
		err = refusedParam(errs.InvalidValue("badge", errs.ReasonUnknown, "names no check and form"))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	repo := qname.Repo{Project: projectKey, Key: repoKey}
	if sink, ok := r.Context().Value(badgeSinkKey{}).(*[]statusbadge.State); ok {
		states, err := s.badgeLive(r, repo, a)
		if err != nil {
			httpserver.Problem(w, r, err)
			return
		}
		*sink = states
		w.WriteHeader(http.StatusNoContent)
		return
	}
	pictures, err := s.keptBadge(r, repo, a)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if pictures == nil {
		writeBadge(w, r, s.badgeNotFound[check], form, badgeNotFoundCache)
		return
	}
	writeBadge(w, r, pictures[check], form, badgeCache)
}

// writeBadge answers a picture or its document: loadable by every site, cacheable, no credential, the same headers for every state but
// the age of a "not found" (R-API-087).
func writeBadge(w http.ResponseWriter, r *http.Request, p statusbadge.Picture, form, caching string) {
	body, tag, ctype := p.SVG, p.SVGETag, "image/svg+xml"
	if form == "json" {
		body, tag, ctype = p.JSON, p.JSONETag, "application/json"
	}
	h := w.Header()
	h.Set("ETag", tag)
	h.Set("Cache-Control", caching)
	h.Set("Cross-Origin-Resource-Policy", "cross-origin")
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("X-Robots-Tag", "noindex")
	if IfNoneMatchHits(r, tag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Type", ctype)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body) //nolint:gosec // G705: the renderer's own bytes, no request value reaches them (statusbadge)
	}
}

// refusalKey is the SHA-256 of an address on an endpoint, each of its texts behind its length, so that no two addresses are hashed as the
// same bytes.
func refusalKey(k badgestore.Key) [sha256.Size]byte {
	b := make([]byte, 0, 4*8+len(k.Endpoint)+len(k.Subject)+len(k.Version))
	b = binary.BigEndian.AppendUint64(b, uint64(k.RepoID)) //nolint:gosec // G115: the bits of a row's ID, not its value
	for _, s := range []string{k.Endpoint, k.Subject, k.Version} {
		b = binary.BigEndian.AppendUint64(b, uint64(len(s)))
		b = append(b, s...)
	}
	return sha256.Sum256(b)
}

// keptBadge answers an address's pictures, nil for one that names nothing the anonymous caller may read. The decision is the request's
// index in memory; a decided address is the replica's cache, else a refusal the replica keeps, else its one row, else (its first
// request) the live read, which keeps the pictures in the row or, naming nothing public, the refusal for statusbadge.NotFoundFor.
func (s *Server) keptBadge(r *http.Request, repo qname.Repo, a badgeAddr) (badgestore.Pictures, error) {
	bs := s.o.StatusBadges
	if bs.Store == nil {
		return nil, unavailable("The status badges")
	}
	key, visible, err := s.badgeVisible(r.Context(), repo, a)
	if err != nil || !visible {
		return nil, err
	}
	refusal := refusalKey(key)
	if bs.Refusals != nil {
		if _, refused := bs.Refusals.Get(refusal); refused {
			return nil, nil
		}
	}
	// A value of the query is a part of the request's target, which a key kept as it was read would keep whole.
	key.Subject, key.Version = strings.Clone(key.Subject), strings.Clone(key.Version)
	// unkept are the pictures of a first request that maintenance kept out of the row: answered, never cached.
	var unkept badgestore.Pictures
	load := func(ctx context.Context) (badgestore.Pictures, error) {
		p, ok, err := bs.Store.Get(ctx, key)
		if err != nil || ok {
			return p, err
		}
		p, unkept, err = s.firstBadge(r, repo, a, key)
		return p, err
	}
	var p badgestore.Pictures
	if bs.Cache != nil {
		p, err = bs.Cache.Load(r.Context(), key, load)
	} else {
		p, err = load(r.Context())
	}
	switch {
	case errors.Is(err, errBadgeRefused):
		if bs.Refusals != nil {
			// The live read that refused was made against the package, which no change area of the badges announces: kept without the
			// fill rule, it ends with statusbadge.NotFoundFor whatever happened meanwhile.
			bs.Refusals.Set(refusal, struct{}{})
		}
		return nil, nil
	case errors.Is(err, errBadgeNotKept):
		return unkept, nil
	}
	return p, err
}

// firstBadge is an address's first request: the live read, its pictures kept in the row; errBadgeRefused where it names nothing public,
// and errBadgeNotKept with the pictures as unkept while read-only maintenance mode holds writes (or its mode cannot be read).
func (s *Server) firstBadge(r *http.Request, repo qname.Repo, a badgeAddr, key badgestore.Key) (kept, unkept badgestore.Pictures, err error) {
	bs := s.o.StatusBadges
	states, err := s.badgeLive(r, repo, a)
	switch {
	case err != nil:
		return nil, nil, err
	case len(states) == 0:
		return nil, nil, errBadgeRefused
	}
	pictures, fingerprint := badgestore.Render(states)
	if bs.Writes != nil && bs.Writes.RefuseWrite(r.Context()) != nil {
		return nil, pictures, errBadgeNotKept
	}
	return pictures, nil, bs.Store.Insert(r.Context(), key, pictures, fingerprint)
}

// badgeRepository is the repository an address names, from the replica's snapshot, with the topology of every repository; false for
// an unknown one.
func (s *Server) badgeRepository(ctx context.Context, ps PackageServices, repo qname.Repo) (repository.Repository, view.Topology, bool, error) {
	all, err := ps.Reader.List(ctx)
	if err != nil {
		return repository.Repository{}, view.Topology{}, false, err
	}
	for _, rp := range all {
		if rp.Name == repo {
			return rp, view.NewTopology(all), true, nil
		}
	}
	return repository.Repository{}, view.Topology{}, false, nil
}

// badgeSubject is the kept address's subject: a package's name as its format stores it, or a file's path behind the prefix of a file;
// false for a name the format's rule refuses.
func badgeSubject(format string, a badgeAddr) (string, bool) {
	if a.path != "" {
		p, ok := itemPathOf(a.path)
		return fileSubjectPrefix + p, ok
	}
	return normalizeName(format, a.pkg)
}

// itemPathOf is a file's path as the item store keeps it; false for one it refuses, which names no file.
func itemPathOf(path string) (string, bool) {
	p, err := CheckItemPath(path, PathOptions{})
	return p, err == nil
}

// anonymousAdmitted reports whether the anonymous gate admits the request: an endpoint with public content (anonymousGate).
func (s *Server) anonymousAdmitted(ctx context.Context) bool { return s.anonymousGate(ctx) == nil }

// badgeVisible decides whether the endpoint's anonymous caller may read what the address names (R-API-087), on the request's index in
// memory and without a statement: the anonymous gate, the repository's level, a virtual repository and its members, the endpoint's
// exposure rules over the package's or the file's path. It answers the address's key on that endpoint.
func (s *Server) badgeVisible(ctx context.Context, repo qname.Repo, a badgeAddr) (badgestore.Key, bool, error) {
	ps, err := s.packageServices()
	if err != nil {
		return badgestore.Key{}, false, err
	}
	if !s.anonymousAdmitted(ctx) {
		return badgestore.Key{}, false, nil
	}
	rp, topo, ok, err := s.badgeRepository(ctx, ps, repo)
	if err != nil || !ok {
		return badgestore.Key{}, false, err
	}
	subject, ok := badgeSubject(rp.Format, a)
	if !ok {
		return badgestore.Key{}, false, nil
	}
	ids := topo.IDs([]qname.Repo{repo})
	members := topo.Names(topo.Expand(ids))
	ctx, acc, err := requestHolder(ctx, ps.Decider, append([]qname.Repo{repo}, members...)...)
	if err != nil {
		return badgestore.Key{}, false, err
	}
	if acc == nil {
		return badgestore.Key{}, false, errNoDecisionPoint()
	}
	addressed := qname.Repo{}
	if rp.Class == repository.Virtual {
		readable, err := acc.Readable(ctx, []qname.Repo{repo})
		if err != nil || len(readable) == 0 {
			return badgestore.Key{}, false, err
		}
		addressed = repo
	}
	rs, err := ps.Scoper.ReadScopeOn(ctx, acc.Index(), acc.Subject, addressed, members)
	if err != nil {
		return badgestore.Key{}, false, err
	}
	key := badgestore.Key{Endpoint: httpserver.EndpointFrom(ctx).Name(), RepoID: ids[0], Subject: subject, Version: a.version}
	for _, m := range members {
		if a.path != "" {
			if pr, ok := rs.(authz.PathReader); ok && pr.MayReadPath(m, "", "", strings.TrimPrefix(subject, fileSubjectPrefix)) {
				return key, true, nil
			}
			continue
		}
		if rs.MayRead(m, subject, a.version) {
			return key, true, nil
		}
	}
	return key, false, nil
}

// addBadges marks each repository that holds a version whose status badge answers the version's state (R-API-087, the member `badge`):
// the badge address's own decision, for the anonymous caller of the door the answer is read from and in memory, so the page offers the
// panel Badge only where a badge answers and asks nothing of the others. The caller's holder of the request is left aside: the decision
// is the anonymous caller's, never the reader's. Without the badges' store every member is false, as the address answers 503 then.
func (s *Server) addBadges(ctx context.Context, d view.VersionDetail, out *gen.PackageVersion) error {
	if s.o.StatusBadges.Store == nil {
		return nil
	}
	anon := edge.WithAccess(httpcaller.WithPrincipal(ctx, httpcaller.AnonymousPrincipal()), nil)
	for i, r := range d.Repositories {
		_, ok, err := s.badgeVisible(anon, r.Repo, badgeAddr{pkg: d.Name, version: d.Version})
		if err != nil {
			return err
		}
		out.Repositories[i].Badge = ok
	}
	return nil
}

// liveBadge reads an address's states as the anonymous caller's reads answer them now: none for an address that names nothing it may
// read. It is the address's first request's read and the job's (WithBadgeSink); it makes a fixed number of statements.
func (s *Server) liveBadge(r *http.Request, repo qname.Repo, a badgeAddr) ([]statusbadge.State, error) {
	states, err := s.liveStates(r, repo, a)
	if err != nil && isAbsence(err) {
		return nil, nil
	}
	return states, err
}

// isAbsence reports whether an error of a read is the anonymous caller's absence of the thing: unknown, not readable, not admitted.
func isAbsence(err error) bool {
	var e *errs.Error
	if !errors.As(err, &e) {
		return false
	}
	switch e.Kind {
	case errs.NotFound, errs.Forbidden, errs.Unauthenticated:
		return true
	}
	return false
}

// liveStates reads the three states of a package's version or of a file.
func (s *Server) liveStates(r *http.Request, repo qname.Repo, a badgeAddr) ([]statusbadge.State, error) {
	ps, err := s.packageServices()
	if err != nil {
		return nil, err
	}
	if err := s.anonymousGate(r.Context()); err != nil {
		return nil, err
	}
	rp, topo, ok, err := s.badgeRepository(r.Context(), ps, repo)
	if err != nil || !ok {
		return nil, err
	}
	if a.path != "" {
		return s.fileStates(r, repo, a.path)
	}
	name, ok := normalizeName(rp.Format, a.pkg)
	if !ok {
		return nil, nil
	}
	ctx, sc, err := s.badgeScope(r, ps, topo, rp, view.ScopeRequest{Formats: []string{rp.Format}, ExactName: name})
	if err != nil {
		return nil, err
	}
	version := a.version
	if version == "" {
		p, found, err := ps.View.Package(ctx, sc, rp.Format, name)
		if err != nil || !found {
			return nil, err
		}
		version = p.LatestVersion
	}
	d, found, err := ps.View.Version(ctx, sc, rp.Format, name, version)
	if err != nil || !found {
		return nil, err
	}
	var out gen.PackageVersion
	if err := s.addVersionMalware(ctx, d, &out); err != nil {
		return nil, err
	}
	if err := s.addSignatureStatus(ctx, d, &out); err != nil {
		return nil, err
	}
	grade, err := s.badgeGrade(r, topo, rp, name, version)
	if err != nil {
		return nil, err
	}
	m := statusbadge.Malware{State: "pending"}
	if out.Malware != nil {
		m = statusbadge.Malware{State: string(out.Malware.State), Files: int(out.Malware.Files), Released: out.Malware.Released}
		if out.Malware.Age != nil {
			m.Age = string(*out.Malware.Age)
		}
	}
	sig, why := "", ""
	if out.Signatures != nil {
		sig = string(out.Signatures.State)
		if out.Signatures.UntrustedReason != nil {
			why = string(*out.Signatures.UntrustedReason)
		}
	}
	return []statusbadge.State{statusbadge.Vulnerabilities(grade), statusbadge.MalwareScan(m), statusbadge.Signature(sig, why)}, nil
}

// badgeScope is the package view's scope of the anonymous caller over the one repository the address names (its members, for a virtual
// one, decided as reads through it): the version, the malware and the signature it reads are the ones of that repository.
func (s *Server) badgeScope(r *http.Request, ps PackageServices, topo view.Topology, rp repository.Repository, req view.ScopeRequest) (context.Context, view.Scope, error) {
	ids := topo.IDs([]qname.Repo{rp.Name})
	members := topo.Names(topo.Expand(ids))
	ctx, acc, err := requestHolder(r.Context(), ps.Decider, append([]qname.Repo{rp.Name}, members...)...)
	if err != nil {
		return ctx, view.Scope{}, err
	}
	if acc == nil {
		return ctx, view.Scope{}, errNoDecisionPoint()
	}
	addressed := qname.Repo{}
	var virtuals []qname.Repo
	if rp.Class == repository.Virtual {
		if virtuals, err = acc.Readable(ctx, []qname.Repo{rp.Name}); err != nil {
			return ctx, view.Scope{}, err
		}
		addressed = rp.Name
	}
	rs, err := ps.Scoper.ReadScopeOn(ctx, acc.Index(), acc.Subject, addressed, members)
	if err != nil {
		return ctx, view.Scope{}, err
	}
	sc, err := ps.View.Scope(ctx, rs, topo, topo.IDs(virtuals), req)
	return ctx, sc, err
}

// badgeGrade is the version's grade in the repository the address names, as the anonymous caller reads it (R-VULN-019, Q-VULN-280):
// the worst of the repository's own holders (its members, for a virtual one); N/A Not checked while the installation scans nothing.
func (s *Server) badgeGrade(r *http.Request, topo view.Topology, rp repository.Repository, name, version string) (statusbadge.Grade, error) {
	none := statusbadge.Grade{Letter: "N/A", State: "not_checked"}
	rep, err := s.vulnPublicReport(r)
	if err != nil {
		var e *errs.Error
		if errors.As(err, &e) && e.Kind == errs.Unavailable {
			return none, nil
		}
		return none, err
	}
	ctx, sn, caller, err := s.vulnRequest(r, rep)
	if err != nil {
		return none, err
	}
	sc, err := rep.PackageScope(ctx, sn, caller, rp.Format, name, version)
	if err != nil {
		return none, err
	}
	// Now, not from the anonymous answer cache: the pictures are kept until the next change (Q-VULN-302).
	repos, found, err := rep.VersionNow(ctx, sc, rp.Format, name, version)
	if err != nil || !found {
		return none, err
	}
	holders := map[string]bool{rp.Name.String(): true}
	for _, m := range topo.Names(topo.Expand(topo.IDs([]qname.Repo{rp.Name}))) {
		holders[m.String()] = true
	}
	var worst *gen.VulnerabilityGrade
	for _, rv := range repos {
		if !holders[rv.Repository] {
			continue
		}
		g := toGrade(rv.Grade)
		if worst == nil || gradeOrder(g) > gradeOrder(*worst) {
			worst = &g
		}
	}
	if worst == nil {
		return none, nil
	}
	o := worst.Open
	var endOfLife string
	if worst.EndOfLife != nil {
		endOfLife = string(worst.EndOfLife.Kind)
	}
	return statusbadge.Grade{
		Letter: string(worst.Grade), EndOfLife: endOfLife, State: string(worst.State),
		Open: statusbadge.Counts{Critical: int(o.Critical), High: int(o.High), Medium: int(o.Medium), Low: int(o.Low), None: int(o.None), Unknown: int(o.Unknown)},
	}, nil
}

// gradeOrder orders grades as R-VULN-038 does, N/A lowest: the worst holder decides a virtual repository's badge.
func gradeOrder(g gen.VulnerabilityGrade) int {
	switch g.Grade {
	case "S":
		return 1
	case "A":
		return 2
	case "B":
		return 3
	case "C":
		return 4
	case "D":
		return 5
	case "E":
		return 6
	}
	return 0
}

// fileStates reads the states of a generic repository's file: the malware member and the signature member of GET …/items, and no
// vulnerability scanning (format_not_scanned).
func (s *Server) fileStates(r *http.Request, repo qname.Repo, path string) ([]statusbadge.State, error) {
	svc, err := s.filesService()
	if err != nil {
		return nil, err
	}
	p, ok := itemPathOf(path)
	if !ok {
		return nil, nil
	}
	c, err := s.filesCaller(r, repo)
	if err != nil {
		return nil, err
	}
	it, err := svc.ItemInfo(r.Context(), c, repo, p)
	if err != nil || it.Kind != items.KindFile {
		return nil, err
	}
	// Through a virtual repository the file is its serving member's (R-STOR-016), whose states it carries.
	mv, err := s.malwareMember(r.Context(), it)
	if err != nil {
		return nil, err
	}
	sv, err := s.signatureMember(r.Context(), it.Repository, it)
	if err != nil {
		return nil, err
	}
	m := statusbadge.Malware{State: "pending"}
	if mv != nil {
		m = statusbadge.Malware{State: string(mv.State), Files: 1, Released: mv.Released}
		if mv.Age != nil {
			m.Age = string(*mv.Age)
		}
	}
	sig, why := "", ""
	if sv != nil {
		sig, why = sv.State, sv.UntrustedReason
	}
	return []statusbadge.State{
		statusbadge.Vulnerabilities(statusbadge.Grade{Letter: "N/A", State: "format_not_scanned"}), statusbadge.MalwareScan(m), statusbadge.Signature(sig, why),
	}, nil
}

// BadgeTarget is the address of a kept badge for a request in process (the job's live read): the repository's name now, the subject
// and the version.
func BadgeTarget(project, repo, subject, version string) string {
	q := url.Values{}
	if p, ok := strings.CutPrefix(subject, fileSubjectPrefix); ok {
		q.Set("path", p)
	} else {
		q.Set("package", subject)
		if version != "" {
			q.Set("version", version)
		}
	}
	return "/api/v1/projects/" + url.PathEscape(project) + "/repositories/" + url.PathEscape(repo) + "/badges/vulnerabilities.svg?" + q.Encode()
}
