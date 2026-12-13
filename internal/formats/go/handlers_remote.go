package gomod

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/version"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The answers of a remote repository (R-GO-010, R-GO-011). The engine refuses a document of a module the delivery rules refuse whole and a
// file or .info of a version they refuse before the upstream is asked (remote-curation.md R-CUR-003); the handlers leave a refused version
// out of the list and of @latest's choice.

// handleRemoteList answers `<emodule>/@v/list` of a remote (R-GO-011): the upstream's list, fresh for the metadata period, with the
// versions the remote holds that the upstream no longer lists (repositories-and-proxy.md Q-REPO-494), less the versions the rules hold
// back and those the caller may not read; no pseudo-version (Q-GO-6). A module the upstream does not have and of which the remote holds
// nothing is 404.
func (f *Format) handleRemoteList(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	module := rq.Params.Get(paramModule)
	vs, status, err := remoteVersions(ctx, rq, module)
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, v := range vs {
		if !version.IsPseudo(v) {
			b.WriteString(v)
			b.WriteByte('\n')
		}
	}
	setCacheStatus(w, status)
	return writeDoc(w, rq, mediaList, []byte(b.String()))
}

// handleRemoteLatest answers `<emodule>/@latest` of a remote (R-GO-011, Q-GO-6): the upstream's answer while the version it names is
// delivered and readable, else the .info of the newest version of the module's list that is (a release, else a pre-release); 404 when
// there is none.
func (f *Format) handleRemoteLatest(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	module := rq.Params.Get(paramModule)
	p, _ := latestPath(module)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: module, Path: p, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: p}, "")
	if err != nil {
		return err
	}
	if !doc.Status.Negative {
		b, err := doc.Bytes(ctx)
		if err != nil {
			return err
		}
		if v, err := readInfo(b, module); err == nil {
			ok, err := readableVersion(ctx, rq, module, v)
			if err != nil {
				return err
			}
			if ok {
				setCacheStatus(w, doc.Status.Header)
				return writeDoc(w, rq, mediaInfo, b)
			}
		}
	}
	vs, _, err := remoteVersions(ctx, rq, module)
	if err != nil {
		return err
	}
	v, ok := latestOf(vs)
	if !ok {
		return notFound(module, "")
	}
	return remoteInfo(ctx, rq, w, module, v)
}

// handleRemoteInfo answers `<emodule>/@v/<version>.info` of a remote (R-GO-011): a canonical version's .info is a document of the
// metadata period (Q-GO-27); any other version (`master`) is passed through as a Volatile query, kept per replica for the period, and
// answered only when the version it names is delivered and readable.
func (f *Format) handleRemoteInfo(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	module, v := rq.Params.Get(paramModule), rq.Params.Get(paramVersion)
	if version.Check(module, v) == nil {
		p, _ := infoPath(module, v)
		if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: module, Version: v, Path: p, Actions: []formats.Action{formats.ActionRead}}); err != nil {
			return err
		}
		return remoteInfo(ctx, rq, w, module, v)
	}
	p := rq.Path.Path
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: module, Path: p, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	res, err := rq.Host.Remote().Query(ctx, rq, formats.Query{Path: formats.Path{Path: p}, TTL: metadataTTL(rq), Package: module})
	if err != nil {
		return err
	}
	named, err := readInfo(res.Body, module)
	if err != nil {
		return err
	}
	if err := formats.Undelivered(rq, module, named, rules.KindDocument); err != nil {
		return err
	}
	ok, err := readableVersion(ctx, rq, module, named)
	if err != nil {
		return err
	}
	if !ok {
		return notFound(module, v)
	}
	return writeDoc(w, rq, mediaInfo, res.Body)
}

// remoteInfo answers the .info of a canonical version of a remote: the upstream's, stored as a document of the metadata period (Q-GO-27).
// A version whose zip the caller may not read is 404, as the list leaves it out.
func remoteInfo(ctx context.Context, rq *formats.Request, w http.ResponseWriter, module, v string) error {
	p, _ := infoPath(module, v)
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: p}, "")
	if err != nil {
		return err
	}
	if doc.Status.Negative {
		return notFound(module, v)
	}
	ok, err := readableVersion(ctx, rq, module, v)
	if err != nil {
		return err
	}
	if !ok {
		return notFound(module, v)
	}
	b, err := doc.Bytes(ctx)
	if err != nil {
		return err
	}
	setCacheStatus(w, doc.Status.Header)
	return writeDoc(w, rq, mediaInfo, b)
}

// handleRemoteFile answers a version's `.mod` or `.zip` of a remote (R-GO-010, R-GO-011): the stored item, or one fetch from the
// upstream, checked by InspectFill and stored for good. A HEAD of a zip names its version's .mod and .zip: a probe (R-GO-013).
func (f *Format) handleRemoteFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, module, v, p string) error {
	if err := rq.Host.Remote().Artifact(ctx, rq, formats.Path{Path: p}, formats.Digests{}, immutableWriter{w}); err != nil {
		return err
	}
	if rq.Method == http.MethodHead && rq.Route.Name == routeZip {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: module, Version: v, Files: versionFiles(module, v)})
	}
	return nil
}

// remoteVersions decides the read of a module's list on a remote and returns the versions it names, oldest first: the upstream's list's
// canonical versions of the module and the versions the remote holds, delivered by the rules and readable by the caller. The string is
// the Cache-Status of the stored list. A module the upstream does not have and the remote holds nothing of is 404.
func remoteVersions(ctx context.Context, rq *formats.Request, module string) ([]string, string, error) {
	p, _ := listPath(module)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: module, Path: p, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return nil, "", err
	}
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: p}, "")
	if err != nil {
		return nil, "", err
	}
	var vs []string
	if !doc.Status.Negative {
		b, err := doc.Bytes(ctx)
		if err != nil {
			return nil, "", err
		}
		vs = listed(b, module)
	}
	held, _, err := rq.Host.Packages().Versions(ctx, rq.RepoRef(), module)
	if err != nil {
		return nil, "", err
	}
	if doc.Status.Negative && len(held) == 0 {
		return nil, "", errs.E(errs.NotFound, errs.CodeNotFound, "The upstream has no module "+module+".",
			errs.WithHeader("Cache-Status", doc.Status.Header))
	}
	for _, h := range held {
		if !slices.Contains(vs, h.Version) {
			vs = append(vs, h.Version)
		}
	}
	if vs, err = readableVersions(ctx, rq, module, vs); err != nil {
		return nil, "", err
	}
	slices.SortFunc(vs, version.Compare)
	return vs, doc.Status.Header, nil
}

// listed reads an upstream's list as the go command reads one: each line's first field that is a canonical version of the module, each
// once.
func listed(doc []byte, module string) []string {
	var out []string
	for _, line := range strings.Split(string(doc), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || version.Check(module, f[0]) != nil || slices.Contains(out, f[0]) {
			continue
		}
		out = append(out, f[0])
	}
	return out
}

// readableVersion reports whether a remote answers a version the upstream named: the request's view lets it through (the delivery rules,
// an endpoint's exposure) and the caller may read its zip, the file that is the version (FetchLeadFile).
func readableVersion(ctx context.Context, rq *formats.Request, module, v string) (bool, error) {
	vs, err := readableVersions(ctx, rq, module, []string{v})
	return len(vs) == 1, err
}

// readableVersions keeps the versions the request's view lets through and whose zip the caller may read (readable, filter.go), in the
// order given.
func readableVersions(ctx context.Context, rq *formats.Request, module string, vs []string) ([]string, error) {
	rs := make([]formats.VersionRow, len(vs))
	for i, v := range vs {
		rs[i] = formats.VersionRow{Version: v}
	}
	kept, err := readable(ctx, rq, module, rs)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(kept))
	for i, r := range kept {
		out[i] = r.Version
	}
	return out, nil
}

// setCacheStatus passes the engine's Cache-Status of a stored document to the answer (R-REPO-047).
func setCacheStatus(w http.ResponseWriter, status string) {
	if status != "" {
		w.Header().Set("Cache-Status", status)
	}
}
