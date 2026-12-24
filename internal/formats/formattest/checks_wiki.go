package formattest

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
)

// hasWiki reports whether the format has wiki content (R-AUTHZ-034): its catalog facts say so, or its fixture seeds wiki samples.
func (r *run) hasWiki() bool { return r.d.Wiki || len(r.fx.WikiSamples) > 0 }

// wiki is check 15 (R-AUTHZ-034, R-ARCH-010): the wiki of a repository is a part of its own, and a caller who reads the artifacts
// and not the wiki gets none of it.
//
//   - A route declared Wiki serves only wiki content, so it is a Metadata or Computed route with the action read, and only a
//     format whose facts say it has wiki content declares one.
//   - A format with wiki content has wiki samples in its fixture, the texts its content cases seed.
//   - Every content case is served again with the kit host answering as for a caller who reads the artifacts and not the wiki
//     (HostOptions.WikiDenied): no answer holds a byte of any sample, in its body or its headers, but a file of an artifact that holds
//     the wiki text as written (ContentCase.WikiInArtifact, a Download route: H-880).
//   - A Wiki route is served like every other, although the dispatcher's coarse check asks the wiki before its handler runs: that check
//     names no package, so a grant on another package of the repository passes it, and on a virtual repository it decides the artifacts
//     gate alone (R-AUTHZ-035 rule 5, Q-AUTHZ-473). The handler asks Host.WikiReadable for the package, and for each member it reads from.
//     A case of the route answers a reader of the wiki with a sample, so that the denied answer is judged on something.
//   - A format whose package search finds a version by its wiki text (formats.ViewWikiFinder, api-and-ui.md R-API-029) has wiki
//     content and a WikiSearch case; see wikiSearch.
//   - A format with a package view never finds a version by a wiki sample through its description search (ViewAdapter.Find): the
//     core keeps what Find found for every caller who reads the artifacts, so a wiki text there would tell a caller who may not read
//     the wiki which version holds it (api-and-ui.md Q-API-570); see wikiFind.
//
// A format without wiki content declares no Wiki route and has nothing more to judge.
func (r *run) wiki() {
	for _, rt := range r.f.Routes() {
		if !rt.Wiki {
			continue
		}
		if !r.hasWiki() {
			r.failf("%s: the route %q is declared Wiki and the format's facts say it has no wiki content (Facts.Wiki)", CheckWiki, rt.Name)
		}
		if (rt.Kind != formats.Metadata && rt.Kind != formats.Computed) || rt.Action != formats.ActionRead {
			r.failf("%s: the route %q is declared Wiki and is a %s route with the action %q: a wiki route is a Metadata or Computed read", CheckWiki, rt.Name, rt.Kind, rt.Action)
		}
	}
	r.wikiSearch()
	if !r.hasWiki() {
		return
	}
	if len(r.fx.WikiSamples) == 0 {
		r.failf("%s: the format has wiki content (Facts.Wiki) and the fixture has no WikiSamples, the README texts its content cases seed", CheckWiki)
		return
	}
	if len(r.fx.Content) == 0 {
		r.failf("%s: the fixture has no content case to serve for a caller who may not read the wiki", CheckWiki)
		return
	}
	served, searched, shown := 0, 0, map[string]bool{}
	for _, c := range r.fx.Content {
		h := r.contentHost(c, false, func(o *HostOptions) { o.WikiDenied = true })
		if c.Seed != nil {
			if err := c.Seed(h); err != nil {
				r.failf("content case %q: the seed fails: %v", c.Name, err)
				continue
			}
		}
		method := c.Method
		if method == "" {
			method = http.MethodGet
		}
		rq, err := h.NewRequest(context.Background(), method, c.Path, bytes.NewReader(c.Body))
		if err != nil {
			continue // checks 1 and 7 report a case no route takes
		}
		resp := h.ServeRequest(rq, false)
		served++
		if c.Seed != nil && r.wikiFind(h, "content case "+quoteName(c.Name), r.fx.WikiSamples) {
			searched++
		}
		if rq.Route.Wiki && !shown[rq.Route.Name] {
			shown[rq.Route.Name] = r.showsWiki(c, method)
		}
		if c.WikiInArtifact != "" {
			if rq.Route.Kind != formats.Download {
				r.failf("%s: content case %q (route %q) names the wiki text of an artifact (WikiInArtifact) and its route is a %s route: only a file of an artifact, a Download route, reads the wiki text it holds with the artifact", CheckWiki, c.Name, rq.Route.Name, rq.Route.Kind)
			}
			continue
		}
		if s := r.wikiSampleIn(resp); s != "" {
			r.failf("%s: content case %q (route %q) answered a caller who may not read the wiki with the wiki text %q: a route that serves wiki content is declared Wiki, and its handler, like that of a document that embeds it, asks Host.WikiReadable for the package first, in a virtual repository for each member", CheckWiki, c.Name, rq.Route.Name, s)
		}
	}
	for _, rt := range r.f.Routes() {
		if rt.Wiki && !shown[rt.Name] {
			r.failf("%s: no content case of the route %q, declared Wiki, answers a reader of the wiki with a wiki sample, so nothing shows that it keeps the wiki from a caller who may not read it", CheckWiki, rt.Name)
		}
	}
	if served == 0 {
		r.failf("%s: no content case was served for a caller who may not read the wiki, so the check judged nothing", CheckWiki)
	}
	if ws := r.fx.WikiSearch; ws != nil && ws.Seed != nil && ws.Text != "" {
		h := r.hostWith(r.wikiClass(), nil)
		if err := ws.Seed(h); err == nil && r.wikiFind(h, "the WikiSearch case", append([]string{ws.Text}, r.fx.WikiSamples...)) {
			searched++
		}
	}
	if r.f.View() != nil && searched == 0 {
		r.failf("%s: no content case with a seed and no WikiSearch case was searched by a wiki sample, so the description search was judged on nothing", CheckWiki)
	}
}

// showsWiki reports whether a content case answers a caller who may read the wiki with a wiki sample.
func (r *run) showsWiki(c ContentCase, method string) bool {
	h := r.contentHost(c, false, nil)
	if c.Seed != nil && c.Seed(h) != nil {
		return false
	}
	resp, err := h.Serve(context.Background(), method, c.Path, bytes.NewReader(c.Body), false)
	return err == nil && r.wikiSampleIn(resp) != ""
}

// wikiSampleIn is the first wiki sample the body or the headers of an answer hold, "" for none.
func (r *run) wikiSampleIn(resp *Response) string {
	for _, s := range r.fx.WikiSamples {
		if s != "" && (strings.Contains(resp.Body.String(), s) || strings.Contains(fmt.Sprint(resp.Header()), s)) {
			return s
		}
	}
	return ""
}

// viewBinder is a twin of a data port whose description search selects repositories by key and answers generic version ids, as the
// statements join repositories and package_versions (the Ansible and the NuGet twins): check 15 binds the host's repository and its
// generic rows before it searches, so the search reads what the host seeded.
type viewBinder interface {
	BindView(repo formats.RepoRef, generic formats.PackageStore)
}

// wikiFind is the part of check 15 for a format with a package view (Q-API-570): its description search (ViewAdapter.Find) over the
// repository h seeded, by each sample of the wiki content, finds no version. It reports whether it searched (the format has a view).
func (r *run) wikiFind(h *Host, what string, samples []string) bool {
	view := r.f.View()
	if view == nil {
		return false
	}
	if b, ok := h.FormatData(r.d.ID).(viewBinder); ok {
		b.BindView(h.Ref(), h.Packages())
	}
	repos := []string{h.Ref().Name.String()}
	for _, s := range samples {
		if s == "" {
			continue
		}
		ids, err := view.Find(context.Background(), h, formats.ViewFind{Repos: repos, Text: s}, 10)
		switch {
		case err != nil:
			r.failf("%s: %s: Find(%q): %v", CheckWiki, what, s, err)
		case len(ids) > 0:
			r.failf("%s: %s: the description search Find(%q) found the versions %v by a text only the wiki holds: Find matches what every "+
				"reader of the artifacts may read (the description, the keywords), and a wiki text is found through formats.ViewWikiFinder alone", CheckWiki, what, s, ids)
		}
	}
	return true
}

// quoteName is a case's name in quotes.
func quoteName(name string) string { return fmt.Sprintf("%q", name) }

// wikiMiss is a search text no wiki content of a check holds.
const wikiMiss = "\x00kit: a text no wiki holds"

// wikiSearch is the part of check 15 for a format with a formats.ViewWikiFinder (R-API-029, R-AUTHZ-034): its package search finds a
// version by its wiki text, and only for a caller who may read that wiki. The core keeps a found version only while the decision point
// lets the caller read the wiki of that version (authz.ReadScope.MayReadWiki); the kit holds the format to what the core relies on.
//
//   - The format has wiki content and the fixture a WikiSearch case; a format without the hook has none.
//   - Over an empty repository, over a repository it was not asked about and for a text no wiki holds it finds nothing; with the limit 0
//     it answers at most one version.
//   - Over the seeded repository the text finds versions, every one a stored version of the seeded package, so that the core decides the
//     wiki of the version the format found.
//   - With the core's rule applied (a found version kept while Host.WikiReadable says yes for it): a caller who reads the artifacts and
//     not the wiki (HostOptions.WikiDenied) finds nothing by the text, and a caller who reads both finds the versions.
func (r *run) wikiSearch() {
	wf, ws := formats.CapabilitiesOf(r.f).ViewWikiFinder, r.fx.WikiSearch
	switch {
	case wf == nil && ws != nil:
		r.failf("%s: the fixture has a WikiSearch case and the format has no formats.ViewWikiFinder", CheckWiki)
		return
	case wf == nil:
		return
	case !r.hasWiki():
		r.failf("%s: the format finds versions by their wiki text (formats.ViewWikiFinder) and its facts say it has no wiki content (Facts.Wiki)", CheckWiki)
	}
	if ws == nil || ws.Seed == nil || ws.Package == "" || ws.Text == "" {
		r.failf("%s: the format finds versions by their wiki text and the fixture has no WikiSearch case with a Package, a Text and a Seed", CheckWiki)
		return
	}
	class := r.wikiClass()
	ctx := context.Background()
	find := func(h *Host, repos []string, text string, limit int) []formats.VersionID {
		ids, err := wf.FindWiki(ctx, h, formats.ViewFind{Repos: repos, Text: text}, limit)
		if err != nil {
			r.failf("%s: FindWiki(%q over %v): %v", CheckWiki, text, repos, err)
		}
		return ids
	}
	empty := r.hostWith(class, nil)
	if ids := find(empty, []string{empty.Ref().Name.String()}, ws.Text, 10); len(ids) != 0 {
		r.failf("%s: FindWiki over an empty repository found %v", CheckWiki, ids)
	}
	h := r.hostWith(class, nil)
	denied := r.hostWith(class, func(o *HostOptions) { o.WikiDenied = true })
	for _, x := range []*Host{h, denied} {
		if err := ws.Seed(x); err != nil {
			r.failf("%s: the WikiSearch case could not seed %q: %v", CheckWiki, ws.Package, err)
			return
		}
	}
	repo := []string{h.Ref().Name.String()}
	found := find(h, repo, ws.Text, 10)
	stored := r.wikiVersions(h, ws.Package, found)
	switch {
	case len(found) == 0:
		r.failf("%s: FindWiki(%q) finds no version of the seeded package %q", CheckWiki, ws.Text, ws.Package)
	case len(stored) != len(found):
		r.failf("%s: FindWiki(%q) answered %v, of which only %d are stored versions of %q: the core decides the wiki of the version an id names", CheckWiki, ws.Text, found, len(stored), ws.Package)
	}
	if ids := find(h, []string{"it/kit-no-such-repository"}, ws.Text, 10); len(ids) != 0 {
		r.failf("%s: FindWiki over a repository it was not asked about found %v: it answers versions of the repositories asked only", CheckWiki, ids)
	}
	if ids := find(h, repo, wikiMiss, 10); len(ids) != 0 {
		r.failf("%s: FindWiki(%q) found %v for a text no wiki holds", CheckWiki, wikiMiss, ids)
	}
	if ids := find(h, repo, ws.Text, 0); len(ids) > 1 {
		r.failf("%s: FindWiki with the limit 0 answered %d versions, want at most limit+1", CheckWiki, len(ids))
	}
	if kept := r.wikiKept(denied, ws.Package, find(denied, repo, ws.Text, 10)); len(kept) != 0 {
		r.failf("%s: a caller who reads the artifacts and not the wiki found %v by the wiki text %q", CheckWiki, kept, ws.Text)
	}
	if kept := r.wikiKept(h, ws.Package, found); len(found) > 0 && len(kept) != len(stored) {
		r.failf("%s: a caller who reads the artifacts and the wiki found %v of %v by the wiki text %q", CheckWiki, kept, found, ws.Text)
	}
}

// wikiClass is the class of the WikiSearch case's repository: local, or remote for a format without the class local.
func (r *run) wikiClass() formats.Class {
	if !r.supports(formats.Local) {
		return formats.Remote
	}
	return formats.Local
}

// wikiVersions are the stored versions of pkg in the Host's repository among ids, by id.
func (r *run) wikiVersions(h *Host, pkg string, ids []formats.VersionID) map[formats.VersionID]string {
	rows, _, err := h.Packages().Versions(context.Background(), h.Ref(), pkg)
	if err != nil {
		r.failf("%s: the versions of %q: %v", CheckWiki, pkg, err)
		return nil
	}
	out := map[formats.VersionID]string{}
	for _, row := range rows {
		if slices.Contains(ids, row.ID) {
			out[row.ID] = row.Version
		}
	}
	return out
}

// wikiKept applies the core's rule to what the format found: a stored version of pkg is kept while the caller may read its artifacts
// and its wiki.
func (r *run) wikiKept(h *Host, pkg string, ids []formats.VersionID) []formats.VersionID {
	var kept []formats.VersionID
	for id, v := range r.wikiVersions(h, pkg, ids) {
		t := formats.Target{Package: pkg, Version: v, Actions: []formats.Action{formats.ActionRead}}
		if h.authorize(t) != nil {
			r.failf("%s: the caller of the WikiSearch case may not read the version %s of %q, the artifacts it found", CheckWiki, v, pkg)
			continue
		}
		if h.WikiReadable(context.Background(), nil, t) {
			kept = append(kept, id)
		}
	}
	return kept
}
