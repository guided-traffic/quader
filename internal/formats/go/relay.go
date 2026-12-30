package gomod

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/modpath"
	"github.com/guided-traffic/quader/internal/formats/searchguard"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// The checksum database through Quader (formats/go.md R-GO-014, Q-GO-14): a remote relays the database its go.checksumDatabase names,
// so that a go command that reaches no internet verifies a public module through its GOPROXY. The setup's GOSUMDB names the database at
// the repository (Q-GO-43), so the go command reads it there and nowhere else; a go command without that line asks `supported` first
// and, on 200, sends every request of that database through the proxy. The client checks every signature and proof itself, so the
// relay can withhold an answer and never forge one.
//
//	GET sumdb/<name>/supported                 ─▶ 200, empty, when the remote relays <name> and the caller may fill it; else 403
//	                                              go_sumdb_not_relayed, never 404, which would send the go command to <name> itself
//	                                              (Q-GO-44; a virtual repository: its first remote member that relays <name>)
//	GET sumdb/<name>/latest                    ─▶ Query, kept 60 s per replica
//	GET sumdb/<name>/lookup/<emodule>@<ever>   ─▶ Query, kept an hour; a private path 404 without a request
//	GET sumdb/<name>/tile/<H>/<L>/<K>[.p/<W>]  ─▶ Query, kept an hour
//	                     tile/<H>/data/<K>[.p/<W>]

// The paths below a database's name.
const (
	sumSupported = "supported"
	sumLatest    = "latest"
	sumLookup    = "lookup/"
	sumTile      = "tile/"
)

// paramSumPath is the route's parameter: the path below `sumdb/`.
const paramSumPath = "path"

// matchSumDB is the matcher of the route go.sumdb.get: any clean path below `sumdb/`; the handler reads the database's name, which only
// the repository's setting delimits.
func matchSumDB(escaped string) (formats.Params, bool) {
	p, ok := decoded(escaped)
	if !ok {
		return nil, false
	}
	rest, ok := strings.CutPrefix(p, sumdbPrefix)
	if !ok || rest == "" {
		return nil, false
	}
	return formats.Params{paramSumPath: rest}, true
}

// classifySumDB classifies a path below `sumdb/` (R-GO-014): passed through and never stored; a lookup names its module, so that the
// patterns and the fill permission of a package decide it. ok is false for any other path.
func classifySumDB(p string) (formats.PathInfo, bool) {
	rest, ok := strings.CutPrefix(strings.TrimPrefix(p, "/"), sumdbPrefix)
	if !ok {
		return formats.PathInfo{}, false
	}
	info := formats.PathInfo{Kind: formats.PathVolatile}
	if _, lk, ok := strings.Cut(rest, "/"+sumLookup); ok {
		if module, _, ok := lookupTarget(lk); ok {
			info.Package = module
		}
	}
	return info, true
}

// ofRepository reports whether a path is an answer of the relay that names no module (R-GO-014): `supported`, `latest` or a tile of any
// database. Each is the public database's, the same whatever the repository holds, so the decision point decides it on the repository (the
// exposure adapter's RepositoryPaths): an endpoint's rules (endpoints.md Q-EP-118) and the grants (authorization.md Q-AUTHZ-460) alike, and
// whoever may read anything of the repository is relayed the database, `supported` never 404 (Q-GO-44); a lookup names its module and is
// decided on it.
func ofRepository(p string) bool {
	rest, ok := strings.CutPrefix(strings.TrimPrefix(p, "/"), sumdbPrefix)
	if !ok {
		return false
	}
	name, sub, ok := strings.Cut(rest, "/")
	return ok && name != "" && (sub == sumSupported || sub == sumLatest || strings.HasPrefix(sub, sumTile))
}

// lookupTarget reads `<emodule>@<ever>`, the path of a lookup, into the module path and the version.
func lookupTarget(s string) (module, v string, ok bool) {
	i := strings.LastIndexByte(s, '@')
	if i <= 0 {
		return "", "", false
	}
	m, err := modpath.Unescape(s[:i])
	if err != nil {
		return "", "", false
	}
	v, err = modpath.UnescapeVersion(s[i+1:])
	if err != nil || v == "" {
		return "", "", false
	}
	return m, v, true
}

// handleSumDB answers `sumdb/<name>/<path>` of a remote (R-GO-014), a lookup of a version the delivery rules refuse with their 403, of a
// virtual repository through a member (virtualSumDB), and of a local repository as a database it does not relay (notRelayed).
func (f *Format) handleSumDB(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if rq.Repo.Class == formats.Virtual {
		return f.virtualSumDB(ctx, rq, w)
	}
	rest := rq.Params.Get(paramSumPath)
	s := goSettingsOf(rq.Repo.Config)
	db, ok, err := databaseOf(s)
	sub, named := strings.CutPrefix(rest, db.Name+"/")
	if err != nil || !ok || !named || rq.Repo.Class != formats.Remote {
		name, sub, _ := strings.Cut(rest, "/")
		return notRelayed(sub, "This repository relays no checksum database "+name+".")
	}
	target := formats.Target{Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	ttl, looked := sumTTL, ""
	switch {
	case sub == sumSupported:
		return f.sumSupported(ctx, rq, w, target, db)
	case sub == sumLatest:
		ttl = sumLatestTTL
	case strings.HasPrefix(sub, sumLookup):
		module, v, ok := lookupTarget(strings.TrimPrefix(sub, sumLookup))
		if !ok {
			return errs.E(errs.NotFound, errs.CodeNotFound, "The path names no lookup of a module version.")
		}
		if s.private(module) {
			// The database never sees a private path (R-GO-014): the go command reads 404 as the module's absence and reports it, and
			// GONOSUMDB keeps it from asking.
			return errs.E(errs.NotFound, errs.CodeNotFound, module+" is private to this repository: add its prefix to GONOSUMDB")
		}
		target.Package, looked = module, v
	case strings.HasPrefix(sub, sumTile) && !strings.Contains(sub, ".."):
	default:
		return errs.E(errs.NotFound, errs.CodeNotFound, "The checksum database "+db.Name+" has no path "+sub+".")
	}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if target.Package != "" {
		// A version the delivery rules refuse is refused before the database is told its name (R-CUR-002).
		if err := formats.Undelivered(rq, target.Package, looked, rules.KindDocument); err != nil {
			return err
		}
	}
	res, err := rq.Host.Remote().Query(ctx, rq, formats.Query{Path: rq.Path, TTL: ttl, Package: target.Package})
	switch {
	case errors.Is(err, formats.ErrOffline):
		return errs.E(errs.NotFound, errs.CodeNotFound, "The checksum database's answer is not kept on this server, and this request may not ask "+db.Name+".")
	case err != nil:
		return err
	}
	ct := res.ContentType
	if ct == "" {
		ct = "application/octet-stream"
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Length", strconv.Itoa(len(res.Body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method != http.MethodHead {
		_, _ = w.Write(res.Body)
	}
	return nil
}

// virtualSumDB answers `sumdb/<name>/<path>` of a virtual repository (R-GO-014): through its first remote member in the resolution
// order whose go.checksumDatabase names <name>, as that member answers it. A lookup of a module a local member holds, or one a claim or a
// pattern keeps from a member that relays <name>, is refused without a request, whatever the caller may read in that member (Q-GO-35);
// how it is refused is privateLookup's.
func (f *Format) virtualSumDB(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name, sub, _ := strings.Cut(rq.Params.Get(paramSumPath), "/")
	target := formats.Target{Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if lk, ok := strings.CutPrefix(sub, sumLookup); ok {
		module, _, ok := lookupTarget(lk)
		if !ok {
			return errs.E(errs.NotFound, errs.CodeNotFound, "The path names no lookup of a module version.")
		}
		target.Package = module
	}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if target.Package != "" {
		private, err := virtualPrivate(ctx, rq, target.Package, name)
		if err != nil {
			return err
		}
		if private {
			return privateLookup(ctx, rq, target.Package)
		}
	}
	ms, _, err := f.planMembers(ctx, rq, rq.Path.Path)
	if err != nil {
		return err
	}
	for _, m := range ms {
		if m.pm.Tier == formats.TierLocal {
			continue
		}
		if _, ok := relayed(m.rq.Repo.Config, name); ok {
			return f.handleSumDB(ctx, m.rq, w)
		}
	}
	return notRelayed(sub, "This repository relays no checksum database "+name+".")
}

// notRelayed answers a path of a database the repository does not relay, here or to this caller (Q-GO-44). `supported` is refused with
// 403: the go command reads 404 and 410 there as leave to ask the database itself, past Quader, and any other answer as a failure. Every
// other path is 404, which fails the go command that reads the database here (its GOSUMDB names the repository, or `supported` said 200).
// The answer is not kept (no-store): a Bastion keeps a 403 otherwise, and the relay starts with a setting or a grant.
func notRelayed(sub, detail string) error {
	if sub != sumSupported {
		return errs.E(errs.NotFound, errs.CodeNotFound, detail)
	}
	return errs.E(errs.Forbidden, errs.CodeGoSumDBNotRelayed, detail+" Set GOSUMDB as the client setup shows; your own modules go in GONOSUMDB.",
		errs.WithHeader("Cache-Control", "no-store"))
}

// relayed is the identity of the database a remote relays under name; ok is false where its go.checksumDatabase names no such one.
func relayed(config json.RawMessage, name string) (id string, ok bool) {
	db, ok, err := databaseOf(goSettingsOf(config))
	return db.ID, err == nil && ok && db.Name == name
}

// virtualPrivate reports whether a module is the virtual repository's own to the database name: a local member holds a version of it
// that no verified record of the relayed database proves, or a claim, a pin rule or an exclude pattern keeps it from a remote member that relays
// name (R-REPO-023). The relayed database is the one a remote member's setting identifies, not its name alone (Q-GO-23370): of two
// members that relay two databases of one name, which one answers depends on the caller, so a version needs a record of each. A version
// copied from a remote that verified it carries the record (Q-GO-42): the database's log holds its path already, so a local member
// holding only such versions keeps nothing private. Every member counts, not only those the caller reads: the database must never see a
// private path, whoever asks.
func virtualPrivate(ctx context.Context, rq *formats.Request, module, name string) (bool, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return false, err
	}
	databases := relayedBy(rq, name)
	for _, m := range rq.Repo.Members() {
		if m.Disabled || string(m.Lifecycle) != "active" || (m.Class != formats.Local && m.Class != formats.Remote) {
			continue
		}
		mrq, err := rq.Member(&m)
		if err != nil {
			return false, err
		}
		if m.Class == formats.Local {
			if private, err := holdsPrivate(ctx, st, rq.Host, mrq.RepoRef(), module, databases); err != nil || private {
				return private, err
			}
			continue
		}
		if _, ok := relayed(m.Config, name); !ok {
			continue
		}
		away, err := searchguard.KeepsQuery(ctx, rq, mrq.RepoRef(), module)
		if err != nil || away {
			return away, err
		}
	}
	return false, nil
}

// relayedBy is the identities of the databases the remote members of a virtual repository relay under name, ordinarily one; the name
// itself where none does.
func relayedBy(rq *formats.Request, name string) []string {
	var ids []string
	for _, m := range rq.Repo.Members() {
		if m.Disabled || string(m.Lifecycle) != "active" || m.Class != formats.Remote {
			continue
		}
		if id, ok := relayed(m.Config, name); ok && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return []string{name}
	}
	return ids
}

// holdsPrivate reports whether a local member holds a version of a module that no verified record proves for each of the databases.
func holdsPrivate(ctx context.Context, st Store, h formats.Host, repo formats.RepoRef, module string, databases []string) (bool, error) {
	held, _, err := h.Packages().Versions(ctx, repo, module)
	if err != nil || len(held) == 0 {
		return false, err
	}
	for _, id := range databases {
		if unverified, err := st.HoldsUnverified(ctx, repo.ID, module, id); err != nil || unverified {
			return unverified, err
		}
	}
	return false, nil
}

// sumSupported answers `sumdb/<name>/supported` (R-GO-014, Q-GO-31): 200 with an empty body when the caller may make the remote fetch
// and the database answers, so that the go command sends the database's requests through this repository; else 403 (notRelayed,
// Q-GO-44), and the go command fails rather than ask the database itself. The question is a query of the database's latest tree head
// that no cache answers: a caller who may not fill the remote (R-AUTHZ-008) is refused without a request, one who may after one.
func (f *Format) sumSupported(ctx context.Context, rq *formats.Request, w http.ResponseWriter, target formats.Target, db database) error {
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	latest := formats.Path{Path: sumdbPrefix + db.Name + "/" + sumLatest}
	if _, err := rq.Host.Remote().Query(ctx, rq, formats.Query{Path: latest}); err != nil {
		if !errors.Is(err, formats.ErrOffline) {
			observability.LoggerFrom(ctx).Debug("go: the checksum database is not relayed", "repo", rq.Repo.Name.String(), "database", db.Name, "error", err)
		}
		return notRelayed(sumSupported, "This repository relays "+db.Name+" to callers who may make it fetch from its upstream, while "+db.Name+" answers.")
	}
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Length", "0")
	w.WriteHeader(http.StatusOK)
	return nil
}

// sumdbRequest builds the request of a path of the checksum database (R-GO-012, R-GO-014): `sumdb/<name>/<rest>` is <rest> below the
// database's URL. The engine sends it only to the upstream's host or an extraHosts entry, so a database on a host of its own needs its
// host in remote.extraHosts.
func sumdbRequest(ctx context.Context, rc formats.RemoteContext, q formats.Query) (*http.Request, error) {
	db, ok, err := databaseOf(goSettingsOf(rc.Repo.Config))
	if err != nil {
		return nil, err
	}
	rest, named := strings.CutPrefix(strings.TrimPrefix(q.Path.Path, sumdbPrefix), db.Name+"/")
	if !ok || !named || len(q.Params) > 0 || rest == "" {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "go: a remote asks the checksum database its go.checksumDatabase names only")
	}
	u, err := upstreamurl.Path(db.Base, rest)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	return req, nil
}

// privateLookup is the 404 of a lookup virtualPrivate refused (Q-GO-39): with the hint to GONOSUMDB for a caller who may read the module
// in a local member that holds it, or, where no local member holds it (a claim or a pattern alone), in any local member; for every other
// caller the one answer of a missing module (errs.NotFoundBecause), so that the refusal tells nobody that a member hides a module.
func privateLookup(ctx context.Context, rq *formats.Request, module string) error {
	var locals []formats.RepoRef
	for _, m := range rq.Repo.Members() {
		if m.Disabled || string(m.Lifecycle) != "active" || m.Class != formats.Local {
			continue
		}
		mrq, err := rq.Member(&m)
		if err != nil {
			return err
		}
		locals = append(locals, mrq.RepoRef())
	}
	keys := make([]qname.Repo, len(locals))
	for i, l := range locals {
		keys[i] = l.Name
	}
	scope, err := rq.Host.Resolver().ReadScope(ctx, rq, keys)
	if err != nil {
		return err
	}
	var held, readable, readableHeld bool
	for _, l := range locals {
		vs, _, err := rq.Host.Packages().Versions(ctx, l, module)
		if err != nil {
			return err
		}
		reads := scope.MayRead(l.Name, module, "")
		held = held || len(vs) > 0
		readable = readable || reads
		readableHeld = readableHeld || (reads && len(vs) > 0)
	}
	if readableHeld || (!held && readable) {
		return errs.E(errs.NotFound, errs.CodeNotFound, module+" is private to this repository: add its prefix to GONOSUMDB")
	}
	return errs.NotFoundBecause("the virtual repository keeps " + module + " from the checksum database for a member the caller may not read")
}
