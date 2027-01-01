package pypi

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/index"
	"github.com/guided-traffic/quader/internal/formats/pypi/pep440"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
)

// pageCacheControl is the Cache-Control of a page of a local repository (R-PYPI-006): the page is computed from the rows at each request,
// so a client revalidates every time, which its ETag makes a 304; private, because the files a caller may read decide what it lists.
const pageCacheControl = "private, max-age=0, must-revalidate"

// fileCacheControl is the Cache-Control of a distribution file and of a wheel's core metadata (R-PYPI-008): a file name is published
// once (R-PYPI-010), so its bytes never change and a client keeps them for a year. Private, as npm's tarball and Debian's package file are:
// whether the anonymous principal may read the file is a decision of the repository's policies, which a shared cache cannot follow.
const fileCacheControl = "private, max-age=31536000, immutable"

// pathsChunk bounds the paths one listing decision is asked for.
const pathsChunk = 4096

// handlePages answers the project list `simple/` and a project's page `simple/<project>/` in the form the request accepts (R-PYPI-006,
// Q-PYPI-4): a local repository's computed from the rows at each request, a remote's page from the upstream's it stored and its list from
// the files it stored (Q-PYPI-14), a virtual's from the merge of its members (handlers_virtual.go, R-PYPI-017). A page names only the
// files the caller may read, carries a strong ETag of its bytes and Vary: Accept, and answers 304 to its ETag.
func (f *Format) handlePages(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	var model interface{ Render(index.Form) []byte }
	cacheStatus := ""
	virtual := rq.Repo.Class == formats.Virtual
	switch {
	case rq.Route.Name == routeIndexGet && virtual:
		model, err = virtualList(ctx, rq, st)
	case rq.Route.Name == routeIndexGet:
		model, err = projectList(ctx, rq, st)
	case virtual:
		model, cacheStatus, err = f.virtualPage(ctx, rq, rq.Params.Get(paramProject))
	case rq.Repo.Class == formats.Remote:
		model, cacheStatus, err = remotePage(ctx, rq, st, rq.Params.Get(paramProject))
	default:
		model, err = projectPage(ctx, rq, st, rq.Params.Get(paramProject))
	}
	if err != nil {
		return err
	}
	if cacheStatus != "" {
		w.Header().Set("Cache-Status", cacheStatus)
	}
	form, contentType, ok := index.Negotiate(rq.Header.Get("Accept"))
	if !ok {
		return notAcceptable(w, rq)
	}
	body := model.Render(form)
	etag := index.ETag(body)
	h := w.Header()
	h.Set("Vary", "Accept")
	h.Set("ETag", etag)
	h.Set("Cache-Control", pageCacheControl)
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Type", contentType)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method != http.MethodHead {
		_, err = w.Write(body)
	}
	return err
}

// projectList is the model of `simple/`: every project of the repository with a live file the caller may read, by normalized name.
func projectList(ctx context.Context, rq *formats.Request, st Store) (index.List, error) {
	files, err := st.LiveFilesOfRepo(ctx, rq.RepoRef().ID)
	if err != nil {
		return index.List{}, err
	}
	out := index.List{Projects: []string{}}
	for len(files) > 0 {
		chunk := files[:min(len(files), pathsChunk)]
		files = files[len(chunk):]
		paths := make([]string, len(chunk))
		for i, lf := range chunk {
			paths[i] = FilePath(lf.Project, lf.Filename)
		}
		allowed, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, paths)
		if err != nil {
			return index.List{}, err
		}
		for i, lf := range chunk {
			if allowed[i] && (len(out.Projects) == 0 || out.Projects[len(out.Projects)-1] != lf.Project) {
				out.Projects = append(out.Projects, lf.Project)
			}
		}
	}
	return out, nil
}

// projectPage is the model of `simple/<project>/`: the project's live files the caller may read, ordered by version and file name, each
// with its version's yank and, when it has one, its provenance's URL, and the versions they belong to. The page is decided as a read of
// the project; a project without a file the caller may read is missing.
func projectPage(ctx context.Context, rq *formats.Request, st Store, project string) (index.Page, error) {
	target := formats.Target{Package: project, Path: dirSimple + "/" + project, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return index.Page{}, err
	}
	repo := rq.RepoRef()
	files, err := st.ProjectFiles(ctx, nil, repo.ID, project)
	if err != nil {
		return index.Page{}, err
	}
	paths := make([]string, len(files))
	for i, r := range files {
		paths[i] = FilePath(project, r.Filename)
	}
	allowed, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, paths)
	if err != nil {
		return index.Page{}, err
	}
	files = keep(files, allowed)
	if len(files) == 0 {
		return index.Page{}, errs.NotFoundBecause("the repository holds no project " + project)
	}
	facts, err := versionFactsOf(ctx, rq, repo, st, project)
	if err != nil {
		return index.Page{}, err
	}
	slices.SortFunc(files, func(a, b rows.File) int {
		if c := pep440.CompareStrings(a.Version, b.Version); c != 0 {
			return c
		}
		return strings.Compare(a.Filename, b.Filename)
	})
	p := index.Page{Name: project, Files: make([]index.File, len(files))}
	links := rq.Host.Links(rq)
	for i, r := range files {
		e := rowEntry(project, r)
		e.YankReason, e.Yanked = facts.yanks[r.Version]
		if r.Provenance != nil {
			// Absolute on the address the page was read through, as PEP 740 asks (R-PYPI-028, Q-PYPI-43).
			e.Provenance = links.Path(ProvenancePath(project, r.Filename))
		}
		p.Files[i] = e
		v := facts.display[r.Version]
		if v == "" {
			v = r.Version
		}
		if n := len(p.Versions); n == 0 || p.Versions[n-1] != v { // the files are sorted by version
			p.Versions = append(p.Versions, v)
		}
	}
	return p, nil
}

// versionFacts are, by canonical version, the yanks of a project's versions in a repository, the spelling each is shown by, and those that
// are copies of an upstream's (formats.VersionRow.Upstream).
type versionFacts struct {
	yanks, display map[string]string
	copied         map[string]bool
}

// versionFactsOf reads the facts of a project's versions.
func versionFactsOf(ctx context.Context, rq *formats.Request, repo formats.RepoRef, st Store, project string) (versionFacts, error) {
	versions, _, err := rq.Host.Packages().Versions(ctx, repo, project)
	if err != nil {
		return versionFacts{}, err
	}
	ids := make([]int64, len(versions))
	out := versionFacts{yanks: map[string]string{}, display: make(map[string]string, len(versions)), copied: map[string]bool{}}
	for i, v := range versions {
		ids[i] = int64(v.ID)
		out.display[v.Version], out.copied[v.Version] = v.DisplayVersion, v.Upstream
	}
	byID, err := st.Yanks(ctx, ids)
	if err != nil {
		return versionFacts{}, err
	}
	for _, v := range versions {
		if reason, ok := byID[int64(v.ID)]; ok {
			out.yanks[v.Version] = reason
		}
	}
	return out, nil
}

func keep(files []rows.File, allowed []bool) []rows.File {
	out := files[:0]
	for i, f := range files {
		if allowed[i] {
			out = append(out, f)
		}
	}
	return out
}

// codeNotAcceptable starts the line of the 406 (Q-PYPI-19): no problem of the management API, so not in the registry.
const codeNotAcceptable = "not_acceptable"

// notAcceptable answers a page request that accepts neither form with 406 in the format's one line (Q-PYPI-19).
func notAcceptable(w http.ResponseWriter, rq *formats.Request) error {
	body := codeNotAcceptable + ": The pages of the index are " + index.MediaJSON + ", " + index.MediaHTML + " and text/html; the request's " +
		"Accept names none of them."
	h := w.Header()
	h.Set("Vary", "Accept")
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusNotAcceptable)
	if rq.Method != http.MethodHead {
		_, _ = w.Write([]byte(body))
	}
	return nil
}

// ifNoneMatch reports whether an If-None-Match header names the ETag, by the weak comparison of RFC 9110 section 13.1.2, or is "*".
func ifNoneMatch(header, etag string) bool {
	for _, c := range strings.Split(header, ",") {
		c = strings.TrimSpace(c)
		if c == "*" || strings.TrimPrefix(c, "W/") == etag {
			return true
		}
	}
	return false
}

// immutableWriter sets the Cache-Control of a distribution file and of a wheel's core metadata on the status line of an answer that
// carries or validates it (R-PYPI-008): the core's serving sets the revalidation header of a stored file, which a file under its
// name outgrows.
type immutableWriter struct{ http.ResponseWriter }

func (w immutableWriter) WriteHeader(code int) {
	switch code {
	case http.StatusOK, http.StatusPartialContent, http.StatusNotModified:
		w.Header().Set("Cache-Control", fileCacheControl)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w immutableWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
