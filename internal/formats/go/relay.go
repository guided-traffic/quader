package gomod

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/modpath"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// The checksum database through Quader (formats/go.md R-GO-014, Q-GO-14): a remote relays the database its go.checksumDatabase names,
// so that a go command that reaches no internet verifies a public module through its GOPROXY. The go command asks `supported` first and,
// on 200, sends every request of that database through the proxy; the client checks every signature and proof itself, so the relay can
// withhold an answer and never forge one.
//
//	GET sumdb/<name>/supported                 ─▶ 200, empty, when the remote relays <name> and the caller may fill it; else 404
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

// handleSumDB answers `sumdb/<name>/<path>` of a remote (R-GO-014).
func (f *Format) handleSumDB(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	rest := rq.Params.Get(paramSumPath)
	s := goSettingsOf(rq.Repo.Config)
	db, ok, err := databaseOf(s)
	sub, named := strings.CutPrefix(rest, db.Name+"/")
	if err != nil || !ok || !named || rq.Repo.Class != formats.Remote {
		name, _, _ := strings.Cut(rest, "/")
		return errs.E(errs.NotFound, errs.CodeNotFound, "This repository relays no checksum database "+name+".")
	}
	target := formats.Target{Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	ttl := sumTTL
	switch {
	case sub == sumSupported:
		return f.sumSupported(ctx, rq, w, target, db)
	case sub == sumLatest:
		ttl = sumLatestTTL
	case strings.HasPrefix(sub, sumLookup):
		module, _, ok := lookupTarget(strings.TrimPrefix(sub, sumLookup))
		if !ok {
			return errs.E(errs.NotFound, errs.CodeNotFound, "The path names no lookup of a module version.")
		}
		if s.private(module) {
			// The database never sees a private path (R-GO-014): the go command reads 404 as the module's absence and reports it, and
			// GONOSUMDB keeps it from asking.
			return errs.E(errs.NotFound, errs.CodeNotFound, module+" is private to this repository: add its prefix to GONOSUMDB")
		}
		target.Package = module
	case strings.HasPrefix(sub, sumTile) && !strings.Contains(sub, ".."):
	default:
		return errs.E(errs.NotFound, errs.CodeNotFound, "The checksum database "+db.Name+" has no path "+sub+".")
	}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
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

// sumSupported answers `sumdb/<name>/supported` (R-GO-014, Q-GO-31): 200 with an empty body when the caller may make the remote fetch
// and the database answers, so that the go command sends the database's requests through this repository; else 404, and the go command
// asks the database itself. The question is a query of the database's latest tree head that no cache answers: a caller who may not fill
// the remote (R-AUTHZ-008) is told 404 without a request, one who may is told after one.
func (f *Format) sumSupported(ctx context.Context, rq *formats.Request, w http.ResponseWriter, target formats.Target, db database) error {
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	latest := formats.Path{Path: sumdbPrefix + db.Name + "/" + sumLatest}
	if _, err := rq.Host.Remote().Query(ctx, rq, formats.Query{Path: latest}); err != nil {
		if !errors.Is(err, formats.ErrOffline) {
			observability.LoggerFrom(ctx).Debug("go: the checksum database is not relayed", "repo", rq.Repo.Name.String(), "database", db.Name, "error", err)
		}
		return errs.E(errs.NotFound, errs.CodeNotFound, "This repository relays "+db.Name+" to callers who may make it fetch from its upstream, while "+
			db.Name+" answers.")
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
