package pypi

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/dist"
	"github.com/guided-traffic/quader/internal/formats/pypi/index"
	"github.com/guided-traffic/quader/internal/formats/searchguard"
)

// virtualList is the model of a virtual repository's `simple/` (R-PYPI-017): the union of its members' lists, each the projects of the
// files the caller may read in that member, as the member's own list names them (a remote's: what it stored, Q-PYPI-14). A name the
// claims, the pin rules or the patterns of the virtual repository keep away from a member (R-REPO-023), and of a remote member a project
// its delivery rules do not deliver (R-CUR-001), is not taken from that member.
func virtualList(ctx context.Context, rq *formats.Request, st Store) (index.List, error) {
	seen := map[string]bool{}
	for _, m := range rq.Repo.Members() {
		if m.Disabled || string(m.Lifecycle) != "active" || (m.Class != formats.Local && m.Class != formats.Remote) {
			continue // a member that takes no part, and a nested virtual repository, which the merge of a page does not ask either
		}
		mrq, err := rq.Member(&m)
		if err != nil {
			return index.List{}, err
		}
		l, err := projectList(ctx, mrq, st)
		if err != nil {
			return index.List{}, err
		}
		set := formats.Delivery(mrq)
		for _, name := range l.Projects {
			if seen[name] || (set != nil && !set.Package(name).Delivered) {
				continue
			}
			away, err := searchguard.KeepsPackage(ctx, rq, mrq.RepoRef(), name)
			if err != nil {
				return index.List{}, err
			}
			seen[name] = !away
		}
	}
	out := index.List{Projects: []string{}}
	for name, ok := range seen {
		if ok {
			out.Projects = append(out.Projects, name)
		}
	}
	slices.Sort(out.Projects)
	return out, nil
}

// virtualPage is the model of a virtual repository's `simple/<project>/` (R-PYPI-017, R-PYPI-018): the page the virtual engine merged
// for the caller's plan (claims first, then the members the caller may read), less the files the caller may not read in the member they
// come from, each provenance at the virtual repository's absolute address (R-PYPI-029). A project of which nothing is left answers 404,
// as one no member knows.
func (f *Format) virtualPage(ctx context.Context, rq *formats.Request, project string) (index.Page, string, error) {
	target := formats.Target{Package: project, Path: dirSimple + "/" + project, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return index.Page{}, "", err
	}
	files, cacheStatus, err := f.mergedFiles(ctx, rq, project)
	if err != nil {
		return index.Page{}, "", err
	}
	if len(files) == 0 {
		return index.Page{}, "", errs.NotFoundBecause("the repository serves no file of the project " + project)
	}
	pg := index.Page{Name: project, Files: make([]index.File, len(files))}
	versions := map[string]bool{}
	links := rq.Host.Links(rq)
	for i, vf := range files {
		pg.Files[i] = vf.File
		if vf.Provenance != "" {
			// The merged document names the provenance's path; the page names it absolute, as PEP 740 asks (R-PYPI-028).
			pg.Files[i].Provenance = links.Path(vf.Provenance)
		}
		if canon := canonicalOf(project, vf.Filename); !versions[canon] {
			versions[canon] = true
			pg.Versions = append(pg.Versions, vf.Version)
		}
	}
	return pg, cacheStatus, nil
}

// mergedFiles are the files of the page the virtual engine merged for the caller's plan that the caller may read in the member each
// comes from, and the merged cache's status.
func (f *Format) mergedFiles(ctx context.Context, rq *formats.Request, project string) ([]vfile, string, error) {
	p := pagePath(project)
	m, err := rq.Host.Resolver().Metadata(ctx, rq, p, f.Classify(p), "")
	if err != nil {
		return nil, "", err
	}
	var merged vpage
	if err := json.Unmarshal(m.Bytes, &merged); err != nil {
		return nil, "", errs.E(errs.Internal, errs.CodeInternal, "A merged page of the PyPI format does not decode.", errs.WithCause(err))
	}
	files, err := readable(ctx, rq, project, merged.Files)
	return files, m.CacheStatus, err
}

// virtualProvenance answers GET and HEAD of a virtual repository's `<file>.provenance` (R-PYPI-029): the provenance of the member the
// caller's merged page takes the file from, never another member's, so that a file and its provenance never come from two members
// (R-PYPI-017). A local member's is its item, checked and served as the virtual repository's read of it, as the engine serves a local
// member's file; a remote member's is its upstream's document, read on the request made for that member. A file the page does not list
// for the caller, one whose entry names no provenance and a provenance the caller may not read in the member are 404.
func (f *Format) virtualProvenance(ctx context.Context, rq *formats.Request, w http.ResponseWriter, d dist.File, path string) error {
	target := formats.Target{Package: d.Project, Version: d.Version.Canonical(), Path: path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	file := pathBase(strings.TrimSuffix(path, suffixProvenance))
	files, _, err := f.mergedFiles(ctx, rq, d.Project)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(files, func(vf vfile) bool { return vf.Filename == file })
	if i < 0 || files[i].Provenance == "" {
		return notFound(file + suffixProvenance)
	}
	mrq, ok, err := memberRequest(rq, files[i].Member)
	if err != nil {
		return err
	}
	if !ok {
		return notFound(file + suffixProvenance)
	}
	// A path pattern of a grant on the member decides the provenance's path there, as it decides the file's (R-AUTHZ-005).
	if allowed, err := rq.Host.PathsAllowed(ctx, mrq, formats.ActionRead, []string{path}); err != nil {
		return err
	} else if !allowed[0] {
		return notFound(file + suffixProvenance)
	}
	if mrq.Repo.Class == formats.Remote {
		return serveRemoteProvenance(ctx, mrq, w, d, path)
	}
	it, found, err := rq.Host.Items().Stat(ctx, mrq.RepoRef(), formats.Path{Path: path})
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return notFound(file + suffixProvenance)
	}
	return rq.Host.Items().Serve(ctx, rq, immutableWriter{w}, it, formats.ServeStored)
}

// readable keeps the merged files the caller may read in the member each comes from (R-AUTHZ-005, R-AUTHZ-009): a path pattern of a
// grant on a member decides that member's files, whatever another member allows. A file of a member the repository no longer has is
// left out.
func readable(ctx context.Context, rq *formats.Request, project string, files []vfile) ([]vfile, error) {
	byMember := map[string][]int{}
	var order []string
	for i, f := range files {
		if _, ok := byMember[f.Member]; !ok {
			order = append(order, f.Member)
		}
		byMember[f.Member] = append(byMember[f.Member], i)
	}
	keep := make([]bool, len(files))
	for _, key := range order {
		mrq, ok, err := memberRequest(rq, key)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		idx := byMember[key]
		paths := make([]string, len(idx))
		for j, i := range idx {
			paths[j] = FilePath(project, files[i].Filename)
		}
		allowed, err := rq.Host.PathsAllowed(ctx, mrq, formats.ActionRead, paths)
		if err != nil {
			return nil, err
		}
		for j, i := range idx {
			keep[i] = allowed[j]
		}
	}
	out := files[:0:0]
	for i, f := range files {
		if keep[i] {
			out = append(out, f)
		}
	}
	return out, nil
}

// memberRequest is the request made for the member of the virtual repository whose key is key; ok is false for a key that names none of
// its members.
func memberRequest(rq *formats.Request, key string) (*formats.Request, bool, error) {
	for _, m := range rq.Repo.Members() {
		if m.Name.String() == key {
			mrq, err := rq.Member(&m)
			return mrq, err == nil, err
		}
	}
	return nil, false, nil
}

// virtualFile answers GET and HEAD of a distribution file or a wheel's core metadata through a virtual repository (R-PYPI-017): the
// engine's walk of the tiers, a local member's item first, then a remote member's cached file, then a fetch through a remote member
// from the address its page names, each decided for the caller in that member. A HEAD of a distribution file is a probe of the member
// that serves it (R-REPO-065) with every file of the version the merged page takes from that member (R-PYPI-014, Q-PYPI-15).
func (f *Format) virtualFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, d dist.File, path string) error {
	target := formats.Target{Package: d.Project, Version: d.Version.Canonical(), Path: path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	p := formats.Path{Path: path}
	if err := rq.Host.Resolver().Artifact(ctx, rq, p, f.Classify(p), immutableWriter{w}); err != nil {
		return err
	}
	if rq.Method == http.MethodHead && rq.Route.Name == routeFileGet {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: d.Project, Version: d.Version.Canonical(), Files: f.virtualVersionFiles(ctx, rq, d, p)})
	}
	return nil
}

// virtualVersionFiles are the paths of a probe through a virtual repository: the probed file first, then the other files of its version
// the merged page takes from the member the probed file comes from, which is the member the host decides the probe on, each wheel's
// announced core metadata beside it (entryPaths). A merged page
// that cannot be read, or that does not list the file, leaves the probed file alone.
func (f *Format) virtualVersionFiles(ctx context.Context, rq *formats.Request, d dist.File, p formats.Path) []formats.Path {
	out := []formats.Path{p}
	pp := pagePath(d.Project)
	m, err := rq.Host.Resolver().Metadata(ctx, rq, pp, f.Classify(pp), "")
	if err != nil {
		return out
	}
	var merged vpage
	if json.Unmarshal(m.Bytes, &merged) != nil {
		return out
	}
	i := slices.IndexFunc(merged.Files, func(vf vfile) bool { return FilePath(d.Project, vf.Filename) == p.Path })
	if i < 0 {
		return out
	}
	canon, member := d.Version.Canonical(), merged.Files[i].Member
	for _, vf := range merged.Files {
		if vf.Member != member || canonicalOf(d.Project, vf.Filename) != canon {
			continue
		}
		for _, fp := range entryPaths(d.Project, vf.File) {
			if fp.Path != p.Path {
				out = append(out, fp)
			}
		}
	}
	return out
}
