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

// handleRemoteLatest answers `<emodule>/@latest` of a remote (R-GO-011, Q-GO-6): remoteLatest after the read of the module's @latest.
func (f *Format) handleRemoteLatest(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	module := rq.Params.Get(paramModule)
	p, _ := latestPath(module)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: module, Path: p, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	b, status, err := remoteLatest(ctx, rq, module)
	if err != nil {
		return err
	}
	setCacheStatus(w, status)
	return writeDoc(w, rq, mediaInfo, b)
}

// remoteLatest is a remote's @latest of a module and the Cache-Status of the document it comes from: the upstream's answer while the
// version it names is delivered and readable, else the .info of the newest version of the module's list that is (a release, else a
// pre-release); 404 when there is none. The caller decided the read of the module.
func remoteLatest(ctx context.Context, rq *formats.Request, module string) ([]byte, string, error) {
	p, _ := latestPath(module)
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: p}, "")
	if err != nil {
		return nil, "", err
	}
	if !doc.Status.Negative {
		b, err := doc.Bytes(ctx)
		if err != nil {
			return nil, "", err
		}
		if v, err := readInfo(b, module); err == nil {
			ok, err := readableVersion(ctx, rq, module, v)
			if err != nil {
				return nil, "", err
			}
			if ok {
				return b, doc.Status.Header, nil
			}
		}
	}
	vs, _, err := remoteListed(ctx, rq, module)
	if err != nil {
		return nil, "", err
	}
	v, ok := latestOf(vs)
	if !ok {
		return nil, "", notFound(module, "")
	}
	return remoteInfoDoc(ctx, rq, module, v)
}

// handleRemoteInfo answers `<emodule>/@v/<version>.info` of a remote (R-GO-011): a canonical version's .info is a document of the
// metadata period (Q-GO-27, remoteInfoDoc); any other version (`master`) is passed through as a Volatile query (remoteQueryInfo).
func (f *Format) handleRemoteInfo(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	module, v := rq.Params.Get(paramModule), rq.Params.Get(paramVersion)
	if version.Check(module, v) == nil {
		p, _ := infoPath(module, v)
		if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: module, Version: v, Path: p, Actions: []formats.Action{formats.ActionRead}}); err != nil {
			return err
		}
		b, status, err := remoteInfoDoc(ctx, rq, module, v)
		if err != nil {
			return err
		}
		setCacheStatus(w, status)
		return writeDoc(w, rq, mediaInfo, b)
	}
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: module, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	b, err := remoteQueryInfo(ctx, rq, module, v)
	if err != nil {
		return err
	}
	return writeDoc(w, rq, mediaInfo, b)
}

// remoteQueryInfo is a remote's .info of a version that is not canonical (`master`): passed through as a Volatile query, kept per
// replica for the metadata period, and answered only when the version it names is delivered and readable. A module the delivery rules
// refuse whole is refused before the upstream is asked (R-CUR-002). The caller decided the read of the request's path.
func remoteQueryInfo(ctx context.Context, rq *formats.Request, module, v string) ([]byte, error) {
	if err := formats.Undelivered(rq, module, "", rules.KindDocument); err != nil {
		return nil, err
	}
	res, err := rq.Host.Remote().Query(ctx, rq, formats.Query{Path: rq.Path, TTL: metadataTTL(rq), Package: module})
	if err != nil {
		return nil, err
	}
	named, err := readInfo(res.Body, module)
	if err != nil {
		return nil, err
	}
	if err := formats.Undelivered(rq, module, named, rules.KindDocument); err != nil {
		return nil, err
	}
	ok, err := readableVersion(ctx, rq, module, named)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, notFound(module, v)
	}
	return res.Body, nil
}

// remoteInfoDoc is a remote's .info of a canonical version and the Cache-Status of the document: the upstream's, stored as a document of
// the metadata period (Q-GO-27). A version whose zip the caller may not read is 404, as the list leaves it out.
func remoteInfoDoc(ctx context.Context, rq *formats.Request, module, v string) ([]byte, string, error) {
	p, _ := infoPath(module, v)
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: p}, "")
	if err != nil {
		return nil, "", err
	}
	if doc.Status.Negative {
		return nil, "", notFound(module, v)
	}
	ok, err := readableVersion(ctx, rq, module, v)
	if err != nil {
		return nil, "", err
	}
	if !ok {
		return nil, "", notFound(module, v)
	}
	b, err := doc.Bytes(ctx)
	if err != nil {
		return nil, "", err
	}
	return b, doc.Status.Header, nil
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

// remoteVersions decides the read of a module's list on a remote and returns remoteListed.
func remoteVersions(ctx context.Context, rq *formats.Request, module string) ([]string, string, error) {
	p, _ := listPath(module)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: module, Path: p, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return nil, "", err
	}
	return remoteListed(ctx, rq, module)
}

// remoteListed returns the versions a remote's list names, oldest first: the upstream's list's canonical versions of the module and the
// versions the remote holds, delivered by the rules and readable by the caller. The string is the Cache-Status of the stored list. A
// module the upstream does not have and the remote holds nothing of is 404. The caller decided the read of the module.
func remoteListed(ctx context.Context, rq *formats.Request, module string) ([]string, string, error) {
	p, _ := listPath(module)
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
	held, err := heldVersions(ctx, rq, rq.RepoRef(), module)
	if err != nil {
		return nil, "", err
	}
	if doc.Status.Negative && len(held) == 0 {
		return nil, "", errs.NotFoundBecause("the upstream has no module "+module, errs.WithHeader("Cache-Status", doc.Status.Header))
	}
	if vs, err = readableVersions(ctx, rq, module, withHeld(vs, held)); err != nil {
		return nil, "", err
	}
	slices.SortFunc(vs, version.Compare)
	return vs, doc.Status.Header, nil
}

// listed reads an upstream's list as the go command reads one: each line's first field that is a canonical version of the module, each
// once.
func listed(doc []byte, module string) []string {
	var out []string
	seen := map[string]bool{}
	for line := range strings.SplitSeq(string(doc), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || seen[f[0]] || version.Check(module, f[0]) != nil {
			continue
		}
		seen[f[0]] = true
		out = append(out, f[0])
	}
	return out
}

// withHeld adds to the versions of an upstream's list those the remote holds that it does not name (Q-REPO-494).
func withHeld(vs, held []string) []string {
	if len(held) == 0 {
		return vs
	}
	named := make(map[string]bool, len(vs))
	for _, v := range vs {
		named[v] = true
	}
	for _, h := range held {
		if !named[h] {
			vs = append(vs, h)
		}
	}
	return vs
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
