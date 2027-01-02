package v1

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bidi"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/readme"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/textfold"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/report"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// The packages operations of R-API-029 and the client setup operation of R-API-030.
// A package of the API is a format and a normalized name across repositories; the
// read model (internal/packages/view) answers it for the versions the caller may
// read, and this file turns its answers into the contract: the filters and sorts,
// the cursors, the strong tags and the problem answers.

// PackageServices are what the package operations need. The composition root fills
// it (internal/app/wire_packages.go); without View every operation answers 503.
type PackageServices struct {
	// View is the read model.
	View *view.Service
	// Decider begins the request's index and answers the repository-level questions;
	// Scoper classifies the repositories for a listing. The engine is both.
	Decider authz.Decider
	Scoper  authz.ReadScoper
	// Reader is the snapshot of the repositories: the topology (which virtual
	// repository contains which) and the format and class of one repository.
	Reader repository.Reader
	// Readme renders the README of a version; it keeps what it rendered in the replica's cache of renderings (R-UI-008).
	Readme *readme.Renderer
	// Guides renders the guides of the formats (R-API-053): the same renderer and
	// sanitizer, without the operator's source limit for untrusted READMEs.
	Guides *readme.Renderer
	// TokenEnvVar is ui.client_setup.token_env_var and TokenTTL ui.client_setup.token_ttl.
	TokenEnvVar string
	TokenTTL    time.Duration
	// CIAudience is server.base_url while ci.exchange.enabled is on, "" otherwise: the audience a publish snippet of a client's
	// trusted publishing names (formats.SetupData.CIAudience).
	CIAudience string
	// Bastions answers the base URLs a Bastion registration's deployments reported, and
	// AdditionalBaseURLs is server.additional_base_urls: together they decide the addresses of
	// client-setup with bastion=<name> (R-BAS-007, R-BAS-135). Without Bastions the parameter
	// answers 503.
	Bastions           BastionBaseURLs
	AdditionalBaseURLs []string
	// OwnOrigins are the addresses of this installation (the base URLs of the server and of every endpoint): an image reference at one of
	// them names a repository here (formats/helm.md R-HELM-022).
	OwnOrigins []string
	// Refresh renews a remote's pages of a package that the package's or a version's screen reads past their period (Q-REPO-625); nil
	// renews none.
	Refresh UpstreamRefresh
}

// BastionBaseURLs reads the base URL of a Bastion registration and what it distributes (R-BAS-007).
type BastionBaseURLs interface {
	// ReportedBaseURLs returns the distinct base URLs the registration's replicas reported within
	// the last 24 hours, one per deployment, none while none has; registered is false for a name
	// that is no registration.
	ReportedBaseURLs(ctx context.Context, name string) (baseURLs []string, registered bool, err error)
	// Distributes reports whether the registration distributes the repository (R-BAS-134), whose reads through it are refused
	// otherwise (R-AUTHZ-043).
	Distributes(ctx context.Context, name string, repositoryID int64) (bool, error)
}

func (s *Server) packageServices() (PackageServices, error) {
	ps := s.o.Packages
	if ps.View == nil || ps.Decider == nil || ps.Scoper == nil || ps.Reader == nil {
		return ps, unavailable("The package view")
	}
	return ps, nil
}

// packageScope opens the request's index and builds what the caller may read. The
// anonymous gate runs first: a caller without a credential is answered 401 while
// anonymous access is off, like on the repository list.
func (s *Server) packageScope(r *http.Request, ps PackageServices, req view.ScopeRequest) (context.Context, view.Scope, error) {
	ctx, scopeOf, err := s.packageScopes(r, ps)
	if err != nil {
		return ctx, view.Scope{}, err
	}
	sc, err := scopeOf(req)
	return ctx, sc, err
}

// packageScopes is packageScope for a request that reads more than one scope (the references of a documentation entry to other
// collections, R-ANS-048): the index is opened and the caller's read scope decided once, and scopeOf builds the scope of each request over
// them.
func (s *Server) packageScopes(r *http.Request, ps PackageServices) (context.Context, func(view.ScopeRequest) (view.Scope, error), error) {
	ctx := r.Context()
	if err := s.anonymousGate(ctx); err != nil {
		return ctx, nil, err
	}
	repos, err := ps.Reader.List(ctx)
	if err != nil {
		return ctx, nil, err
	}
	topo := view.NewTopology(mainAreaRepositories(repos))
	ctx, acc, err := requestHolder(ctx, ps.Decider, topo.Names(append(topo.Physical(), topo.Virtual()...))...)
	if err != nil {
		return ctx, nil, err
	}
	rs, err := ps.Scoper.ReadScopeOn(ctx, acc.Index(), acc.Subject, qname.Repo{}, topo.Names(topo.Physical()))
	if err != nil {
		return ctx, nil, err
	}
	virtuals, err := acc.Readable(ctx, topo.Names(topo.Virtual()))
	if err != nil {
		return ctx, nil, err
	}
	readable := topo.IDs(virtuals)
	// What a request's examination stored of a remote is the deciders' until an allow (remote-curation.md Q-CUR-283).
	decides := func(id int64) bool { return acc != nil && manages(ctx, acc, topo.Name(id)) }
	uploaders := internalCaller(ctx)
	return ctx, func(req view.ScopeRequest) (view.Scope, error) {
		req.Decides, req.Uploaders = decides, uploaders
		return ps.View.Scope(ctx, rs, topo, readable, req)
	}, nil
}

func packageNotFound() error {
	return errs.E(errs.NotFound, errs.CodeNotFound, "The package does not exist.")
}

// writeTagged answers 200 with a strong tag over the representation, or 304 when the
// request holds that tag (R-API-029). The tag is a hash of the bytes sent, so two
// callers who see different versions never share a tag.
func writeTagged(w http.ResponseWriter, r *http.Request, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.writeJSON"))
		return
	}
	sum := sha256.Sum256(b)
	tag := `"` + hex.EncodeToString(sum[:16]) + `"`
	if NotModified(w, r, tag) {
		return
	}
	w.Header().Set("ETag", tag)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(append(b, '\n'))
}

// includes reports whether a list's `include` parameter names want.
func includes(lq ListQuery, want string) bool {
	return slices.Contains(splitValues(lq.Filter["include"]), want)
}

// addVulnerabilityGrades adds the grade of each package's latest version to its entry (R-VULN-039, R-UI-052), in a fixed number of
// statements whatever the page holds. It is an addition to a public list: an installation without vulnerability scanning gets the
// list without grades, and grades that cannot be read leave the page without them rather than failing it (Q-VULN-158). An anonymous
// caller, whom the list's anonymous gate admitted, gets the grades of what it reads by the levels, from the open findings, with the
// public states (the owner's decision of 2026-11-26, Q-VULN-280).
func (s *Server) addVulnerabilityGrades(r *http.Request, lq ListQuery, page []view.Package, out []gen.PackageSummary) {
	if len(page) == 0 {
		return
	}
	rep, err := s.vulnReport()
	if err != nil {
		return
	}
	ctx, sn, caller, err := s.vulnRequest(r, rep)
	if err != nil {
		return
	}
	repos, hasRepos, err := findingRepos(lq, sn, caller)
	if err != nil {
		return
	}
	f := store.Filter{Repos: repos, HasRepos: hasRepos, Formats: splitValues(lq.Filter["format"]), Statuses: vuln.OpenStatuses()}
	f.Packages = make([]string, 0, len(page))
	entries := make([]report.LatestEntry, 0, len(page))
	for _, p := range page {
		f.Packages = append(f.Packages, p.Key)
		entries = append(entries, report.LatestEntry{Format: p.Format, Name: p.Key, Version: p.LatestVersion})
	}
	sc, err := rep.Scope(ctx, sn, caller, f)
	if err != nil {
		return
	}
	grades, err := rep.LatestGrades(ctx, sc, entries, f)
	if err != nil {
		return
	}
	for i, p := range page {
		if g, ok := grades[report.PackageListKey(p.Format, p.Key)]; ok {
			grade := toGrade(g)
			out[i].VulnerabilityGrade = &grade
		}
	}
}

func summaryOf(p view.Package) gen.PackageSummary {
	out := gen.PackageSummary{
		Id: p.ID, Format: p.Format, Name: p.Name, Key: &p.Key, Description: p.Description, LatestVersion: p.LatestVersion,
		Keywords: p.Keywords, Repositories: repoTexts(p.Repositories), CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
		VersionCount: p.VersionCount, DownloadCount: p.DownloadCount, Deprecation: deprecationRep(p.Deprecation),
	}
	if p.Kind != "" {
		kind := p.Kind
		out.Kind = &kind
	}
	if p.ModelPackaging != "" {
		packaging := gen.PackageSummaryModelPackaging(p.ModelPackaging)
		out.ModelPackaging = &packaging
	}
	if p.LatestRefs != nil {
		refs := make([]gen.PackageVersionRef, 0, len(p.LatestRefs))
		for _, r := range p.LatestRefs {
			refs = append(refs, gen.PackageVersionRef{Name: r.Name, Kind: gen.PackageVersionRefKind(r.Kind)})
		}
		out.LatestRefs = &refs
	}
	out.LatestCommittedAt = p.LatestCommittedAt
	if p.Similar {
		out.Similar = &p.Similar
	}
	return out
}

// repoFilter reads the repositories a filter names. A text that is no repository name stands for nothing, as an unknown
// repository does.
func repoFilter(texts []string) []qname.Repo {
	out := make([]qname.Repo, 0, len(texts))
	for _, t := range texts {
		if n, err := qname.ParseRepo(t); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// repoTexts renders repository names for the answer.
func repoTexts(names []qname.Repo) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = n.String()
	}
	return out
}

// packageFilter reads the filters of the list.
func packageFilter(lq ListQuery) (view.Filter, error) {
	f := view.Filter{
		Formats: splitValues(lq.Filter["format"]),
		Q:       lq.First("q"), Keyword: lq.First("keyword"), NamePrefix: lq.First("namePrefix"),
		Project: lq.First("project"),
	}
	if reps, ok := lq.Filter["repository"]; ok {
		f.Repositories, f.HasRepositories = repoFilter(splitValues(reps)), true
	}
	switch raw := lq.First("deprecated"); raw {
	case "", "false":
	case "true":
		f.Deprecated = true
	default:
		return f, unreadParam("deprecated", errs.ReasonType, "must be true or false")
	}
	if ns := lq.First("namespace"); ns != "" {
		prefix, err := namespaceFilter(f.Formats, ns, f.NamePrefix)
		if err != nil {
			return f, err
		}
		f.NamePrefix = prefix
	}
	if raw := lq.First("dependsOn"); raw != "" {
		name, err := dependsOnFilter(f.Formats, raw)
		if err != nil {
			return f, err
		}
		f.DependsOn = name
	}
	if raw, ok := lq.Filter["name"]; ok {
		names, err := namesFilter(f.Formats, raw)
		if err != nil {
			return f, err
		}
		f.Names, f.HasNames = names, true
	}
	switch raw := lq.First("signed"); raw {
	case "", "false":
	case "true":
		f.Signed = true
	default:
		return f, unreadParam("signed", errs.ReasonType, "must be true or false")
	}
	for _, p := range []struct {
		name string
		to   **time.Time
	}{{"createdFrom", &f.CreatedFrom}, {"createdTo", &f.CreatedTo}} {
		if raw := lq.First(p.name); raw != "" {
			t, err := time.Parse(time.RFC3339Nano, raw)
			if err != nil {
				return f, unreadParam(p.name, errs.ReasonTime, "must be an RFC 3339 date and time")
			}
			*p.to = &t
		}
	}
	return f, nil
}

// maxNames bounds the filter name: the dependencies one version's page asks about (60) fit.
const maxNames = 100

// namesFilter reads the filter name (R-API-029): package names of the one format asked, each read by the format's name rule. A text
// that is no package name of the format stands for nothing, as an unknown repository does: a version's page asks for the names its
// dependencies write, which a publisher may have written wrong.
func namesFilter(formatNames []string, raw []string) ([]string, error) {
	if len(formatNames) != 1 {
		return nil, refusedParam(errs.InvalidValue("name", errs.ReasonNeedsOther, "needs exactly one format"))
	}
	if len(raw) > maxNames {
		return nil, refusedParam(errs.AtMost("name", maxNames, errs.UnitEntries))
	}
	out := make([]string, 0, len(raw))
	for _, r := range raw {
		if len(r) > dependents.MaxName {
			continue
		}
		if norm, ok := normalizeName(formatNames[0], r); ok && !slices.Contains(out, norm) {
			out = append(out, norm)
		}
	}
	return out, nil
}

// namespaceFilter is the name prefix of the filter namespace (R-UI-220): the namespace of the one format asked, as its rule makes it.
func namespaceFilter(formatNames []string, ns, namePrefix string) (string, error) {
	if len(formatNames) != 1 {
		return "", refusedParam(errs.InvalidValue("namespace", errs.ReasonNeedsOther, "needs exactly one format"))
	}
	if namePrefix != "" {
		return "", refusedParam(errs.InvalidValue("namespace", errs.ReasonExactlyOne, "cannot be combined with namePrefix"))
	}
	if len(ns) > dependents.MaxName {
		return "", refusedParam(errs.AtMost("namespace", dependents.MaxName, errs.UnitBytes))
	}
	f, ok := formats.Lookup(formatNames[0])
	if !ok || f.Descriptor().Namespaces == nil {
		return "", refusedParam(errs.InvalidValue("namespace", errs.ReasonNotForKind, "names a format without namespaces"))
	}
	prefix, ok := f.Descriptor().Namespaces.Prefix(strings.ToLower(ns))
	if !ok {
		return "", refusedParam(errs.InvalidValue("namespace", errs.ReasonSyntax, "is no namespace of the format"))
	}
	return prefix, nil
}

// ListPackages implements GET /api/v1/packages (R-API-029).
func (s *Server) ListPackages(w http.ResponseWriter, r *http.Request, _ gen.ListPackagesParams) {
	ps, err := s.packageServices()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	lq, err := ParseList(r, ListSpec{
		Filters: []string{
			"format", "project", "repository", "q", "namePrefix", "namespace", "signed", "keyword", "createdFrom", "createdTo", "include",
			"deprecated", "dependsOn", "name",
		},
		Sorts: []string{
			"name", "-name", "createdAt", "-createdAt", "updatedAt", "-updatedAt", "relevance", "-relevance", "grade", "-grade",
		},
	}, s.o.API.Paging)
	var f view.Filter
	if err == nil {
		f, err = packageFilter(lq)
	}
	order := view.Order{Sort: lq.Sort, Desc: lq.Desc}
	if order.Sort == "grade" {
		if _, rerr := s.vulnReport(); rerr != nil {
			// A replica without the report shows no grade, so it orders by none (Q-UI-373).
			order.Sort = "name"
		}
	}
	var after *view.After
	if err == nil && lq.After != nil {
		if after, err = order.ParseAfter(lq.After); err != nil {
			err = invalidCursor()
		}
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	ctx, sc, err := s.packageScope(r, ps, view.ScopeRequest{Formats: f.Formats, NamePrefix: f.NamePrefix})
	var rows []view.Package
	if err == nil {
		rows, err = ps.View.List(ctx, sc, f, order, after, lq.Limit)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	page := MapPage(NewPage(lq, rows, order.Key), summaryOf)
	if includes(lq, "vulnerabilities") {
		s.addVulnerabilityGrades(r, lq, rows[:min(len(page.Items), len(rows))], page.Items)
	}
	if err := s.addVerifiedBadges(ctx, ps, rows[:min(len(page.Items), len(rows))], page.Items); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if err := s.addPackageMalware(ctx, rows[:min(len(page.Items), len(rows))], page.Items); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	WritePage(w, r, page)
}

// addVerifiedBadges adds the verified badge of each entry's latest version (R-ANS-057, Q-ANS-122) in one statement for the page, on an
// installation that verifies signatures; an entry whose latest version carries no verified signature gets none.
func (s *Server) addVerifiedBadges(ctx context.Context, ps PackageServices, page []view.Package, out []gen.PackageSummary) error {
	if sv := s.o.Signatures; !sv.Enabled || len(page) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(page))
	for _, p := range page {
		if p.LatestVersionID != 0 {
			ids = append(ids, p.LatestVersionID)
		}
	}
	got, err := ps.View.Verified(ctx, ids)
	if err != nil {
		return err
	}
	for i, p := range page {
		if state, ok := got[p.LatestVersionID]; ok {
			b := gen.PackageSummarySignature(state)
			out[i].Signature = &b
		}
	}
	return nil
}

// LookupPackage implements GET /api/v1/packages/lookup (R-API-029).
func (s *Server) LookupPackage(w http.ResponseWriter, r *http.Request, params gen.LookupPackageParams) {
	ps, err := s.packageServices()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	norm, ok := normalizeName(params.Format, params.Name)
	if !ok {
		httpserver.Problem(w, r, packageNotFound())
		return
	}
	s.writePackage(w, r, ps, params.Format, norm)
}

// GetPackage implements GET /api/v1/packages/{packageId} (R-API-029).
func (s *Server) GetPackage(w http.ResponseWriter, r *http.Request, id gen.PackageId, _ gen.GetPackageParams) {
	ps, err := s.packageServices()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	format, name, ok := view.ParseID(id)
	if !ok {
		httpserver.Problem(w, r, packageNotFound())
		return
	}
	s.writePackage(w, r, ps, format, name)
}

func (s *Server) writePackage(w http.ResponseWriter, r *http.Request, ps PackageServices, format, name string) {
	ctx, sc, err := s.packageScope(r, ps, view.ScopeRequest{Formats: []string{format}, ExactName: name})
	var p view.Package
	var found bool
	if err == nil {
		p, found, err = ps.View.Package(ctx, sc, format, name)
	}
	if err == nil && !found {
		err = packageNotFound()
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := summaryOf(p)
	out.Refreshing = refreshingRep(refreshUpstream(ctx, ps, sc.Topology(), format, name, "", p.Repositories))
	writeTagged(w, r, out)
}

// normalizeName applies the package-name rule of the format: the name as the
// format stores it. A name the rule refuses, and a format without a rule, stand for
// no package.
func normalizeName(format, name string) (string, bool) {
	f, ok := formats.Lookup(format)
	if !ok || f.View() == nil {
		return "", false
	}
	n := f.Descriptor().Names
	if n == nil {
		return name, name != ""
	}
	return n.Normalize(name)
}

// ListPackageVersions implements GET /api/v1/packages/{packageId}/versions
// (R-API-029).
func (s *Server) ListPackageVersions(w http.ResponseWriter, r *http.Request, id gen.PackageId, _ gen.ListPackageVersionsParams) {
	ps, err := s.packageServices()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	format, name, ok := view.ParseID(id)
	if !ok {
		httpserver.Problem(w, r, packageNotFound())
		return
	}
	lq, f, grouped, err := versionListQuery(r, s.o.API.Paging)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	order := view.VersionOrder{Sort: lq.Sort, Desc: lq.Desc}
	ctx, sc, err := s.packageScope(r, ps, view.ScopeRequest{Formats: []string{format}, ExactName: name})
	var page Page[view.VersionSummary]
	found := false
	if err == nil {
		var rows []view.VersionSummary
		var next []string
		if grouped {
			rows, next, found, err = ps.View.Images(ctx, sc, format, name, f, lq.After, lq.Limit)
			page = Page[view.VersionSummary]{Items: rows}
			if next != nil {
				c := lq.EncodeCursor(next)
				page.NextCursor = &c
			}
			if page.Items == nil {
				page.Items = []view.VersionSummary{}
			}
		} else {
			rows, found, err = ps.View.Versions(ctx, sc, format, name, f, order, lq.After, lq.Limit)
			page = NewPage(lq, rows, order.VersionKey)
		}
		if view.IsBadCursor(err) {
			err = invalidCursor()
		}
		if view.IsNoContents(err) {
			param := "q"
			if f.Tags != view.TagsAll {
				param = "tags"
			}
			err = refusedParam(errs.InvalidValue(param, errs.ReasonNotForKind, "is for a format whose versions name a content"))
		}
	}
	if err == nil && !found {
		err = packageNotFound()
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	// The member signatures of each row (R-SIG-034): one statement for the page's files and one count per project, none per row.
	sigs, err := s.versionListSignatures(ctx, name, page.Items)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := MapPage(page, func(v view.VersionSummary) gen.PackageVersionSummary {
		return versionSummaryOf(v, sigs[v.Version])
	})
	if err := s.addVersionListMalware(ctx, page.Items, out.Items); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if err := s.addVersionListCleanup(ctx, page.Items, out.Items); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	WritePage(w, r, out)
}

// versionListQuery reads the parameters of the version list (R-API-029): the filters, the sort and group=content, the list by content
// (Q-API-432), which takes the order of the versions newest first and no pre-release filter, and alone the text q (Q-API-51940) and the part tags.
func versionListQuery(r *http.Request, p edge.Paging) (ListQuery, view.VersionFilter, bool, error) {
	var f view.VersionFilter
	lq, err := ParseList(r, ListSpec{
		Filters: []string{"prerelease", "repository", "include", "group", "q", "tags"}, Sorts: []string{"-version", "version", "-publishedAt", "publishedAt"},
	}, p)
	if err != nil {
		return lq, f, false, err
	}
	if raw := lq.First("prerelease"); raw != "" {
		b, perr := strconv.ParseBool(raw)
		if perr != nil || (raw != "true" && raw != "false") {
			return lq, f, false, unreadParam("prerelease", errs.ReasonType, "must be true or false")
		}
		f.Prerelease = &b
	}
	if reps, ok := lq.Filter["repository"]; ok {
		f.Repositories, f.HasRepositories = repoFilter(splitValues(reps)), true
	}
	f.WithDigest = includes(lq, "digest")
	f.WithState = includes(lq, "state")
	f.WithKind = includes(lq, "kind")
	f.WithRefs = includes(lq, "refs")
	f.WithDeclaredSize = includes(lq, "declaredSize")
	f.WithPlatforms = includes(lq, "platforms")
	grouped := false
	if g, ok := lq.Filter["group"]; ok {
		switch {
		case len(g) != 1 || g[0] != "content":
			return lq, f, false, refusedParam(errs.NotOneOf("group", "content"))
		case lq.Sort != "version" || !lq.Desc:
			return lq, f, false, refusedParam(errs.InvalidValue("group", errs.ReasonNeedsOther, "takes sort=-version only"))
		case f.Prerelease != nil:
			return lq, f, false, refusedParam(errs.InvalidValue("group", errs.ReasonExactlyOne, "takes no prerelease filter"))
		}
		grouped = true
	}
	if _, ok := lq.Filter["q"]; ok {
		if !grouped {
			return lq, f, false, refusedParam(errs.InvalidValue("q", errs.ReasonNeedsOther, "takes group=content only"))
		}
		f.Text = textfold.Fold(strings.TrimSpace(lq.First("q")))
	}
	if t, ok := lq.Filter["tags"]; ok {
		switch {
		case !grouped:
			return lq, f, false, refusedParam(errs.InvalidValue("tags", errs.ReasonNeedsOther, "takes group=content only"))
		case len(t) != 1 || (t[0] != string(view.TagsNamed) && t[0] != string(view.TagsCommit)):
			return lq, f, false, refusedParam(errs.NotOneOf("tags", string(view.TagsNamed), string(view.TagsCommit)))
		}
		f.Tags = view.TagsPart(t[0])
	}
	return lq, f, grouped, nil
}

// versionSummaryOf is an entry of the version list as the API answers it; an entry of the list by content carries its aliases.
func versionSummaryOf(v view.VersionSummary, sig *gen.SignatureStatus) gen.PackageVersionSummary {
	summary := gen.PackageVersionSummary{
		Version: v.Version, Prerelease: v.Prerelease, PublishedAt: v.PublishedAt, ArrivedBy: gen.VersionArrival(v.ArrivedBy),
		SizeBytes: v.SizeBytes, SizePartial: v.SizePartial,
		Repositories: repoTexts(v.Repositories), DownloadCount: v.DownloadCount, LastDownloadedAt: v.LastDownloadedAt,
		Signatures: sig, Deprecation: deprecationRep(v.Deprecation), Unlisted: unlistedRep(v.Unlisted), Yanked: yankRep(v.Yanked),
		UpstreamGone: upstreamGoneRep(v.UpstreamGoneAt),
	}
	if v.Digest != "" {
		digest := v.Digest
		summary.Digest = &digest
	}
	if v.State != "" {
		state := v.State
		summary.State = &state
	}
	if v.CurrentIn != nil {
		in := repoTexts(v.CurrentIn)
		summary.CurrentIn = &in
	}
	if v.Kind != "" {
		kind := v.Kind
		summary.Kind = &kind
	}
	if v.ModelPackaging != "" {
		packaging := gen.PackageVersionSummaryModelPackaging(v.ModelPackaging)
		summary.ModelPackaging = &packaging
	}
	if v.Refs != nil {
		refs := make([]gen.PackageVersionRef, 0, len(v.Refs))
		for _, r := range v.Refs {
			refs = append(refs, gen.PackageVersionRef{Name: r.Name, Kind: gen.PackageVersionRefKind(r.Kind)})
		}
		summary.Refs = &refs
	}
	summary.CommittedAt = v.CommittedAt
	if v.CommitSummary != "" {
		summary.CommitSummary = &v.CommitSummary
	}
	summary.DeclaredSizeBytes = v.DeclaredSizeBytes
	if v.Platforms != nil {
		platforms := v.Platforms
		summary.Platforms = &platforms
	}
	if v.Aliases != nil {
		aliases, more := v.Aliases, v.AliasesMore
		summary.Aliases, summary.AliasesMore = &aliases, &more
	}
	return summary
}

// GetPackageVersion implements GET /api/v1/packages/{packageId}/versions/{version}
// (R-API-029).
func (s *Server) GetPackageVersion(w http.ResponseWriter, r *http.Request, id gen.PackageId, version gen.PackageVersionPath, _ gen.GetPackageVersionParams) {
	ps, err := s.packageServices()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	format, name, ok := view.ParseID(id)
	if !ok {
		httpserver.Problem(w, r, packageNotFound())
		return
	}
	ctx, sc, err := s.packageScope(r, ps, view.ScopeRequest{Formats: []string{format}, ExactName: name})
	var d view.VersionDetail
	found := false
	if err == nil {
		d, found, err = ps.View.Version(ctx, s.withContentHold(r, sc), format, name, version)
	}
	if err == nil && !found {
		err = errs.E(errs.NotFound, errs.CodeNotFound, "The version does not exist.")
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := versionOf(s.addressBases(ctx), d)
	out.Refreshing = refreshingRep(refreshUpstream(ctx, ps, sc.Topology(), format, name, d.Version, remoteHolders(d.Repositories)))
	if err := linkAlternate(ctx, ps, sc, format, out.Deprecation); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if err := addAvailable(ctx, ps.Reader, d, &out); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if err := s.addVersionMalware(ctx, d, &out); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if err := s.addSignatureStatus(ctx, d, &out); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if err := s.addBadges(ctx, d, &out); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if err := s.addVersionCleanup(ctx, d, &out); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	labels := make([]labelledFile, len(d.Files))
	for i, f := range d.Files { // out.Files are d.Files in their order (versionOf)
		labels[i] = labelledFile{repo: f.Repo, path: f.Path, to: &out.Files[i].Label}
	}
	var c files.Caller
	if acc, ok := edge.AccessFrom(ctx); ok {
		c.Access, c.Subject = acc, acc.Subject
	}
	if err := s.labelFiles(ctx, c, labels); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if format == "ansible" {
		// The announcement of the documentation is wiki content: absent for a caller who may not read it (R-ANS-036, R-ANS-037).
		out.Metadata.Docs = s.docsAnnouncement(r, id, version)
	}
	if format == "deb" {
		if err := s.addSuiteReleases(ctx, d.Metadata, &out); err != nil {
			httpserver.Problem(w, r, err)
			return
		}
	}
	writeTagged(w, r, out)
}

// addSuiteReleases names the releases of Debian or Ubuntu the suites of a Debian version name by their codenames, each with its end of
// life (Q-VULN-16610). The suites are those of the version's coordinates, which the view read for the caller.
func (s *Server) addSuiteReleases(ctx context.Context, metadata map[string]any, out *gen.PackageVersion) error {
	coords, _ := metadata["coordinates"].([]string)
	if s.o.Deb.Releases == nil || len(coords) == 0 {
		return nil
	}
	var suites []string
	for _, c := range coords { // "<suite>/<component>", and a suite may hold a slash
		if suite := c[:max(strings.LastIndexByte(c, '/'), 0)]; suite != "" && !slices.Contains(suites, suite) {
			suites = append(suites, suite)
		}
	}
	list, err := s.o.Deb.Releases.SuiteReleases(ctx, suites)
	if err != nil || len(list) == 0 {
		return err
	}
	rs := make([]gen.VulnerabilityRuntime, len(list))
	for i, v := range list {
		rs[i] = toRuntime(v)
	}
	out.DistributionReleases = &rs
	return nil
}

// withContentHold gives the scope of a version's page the question of the serve point of stored content (view.Scope.WithHold,
// formats/oci.md R-OCI-040): what the format read from a file's content (an image's configuration, a chart's values) goes to the caller
// only while a download of that file through /files/ would be served to the same caller, decided by the checks of that download
// (files.Service.Hold over sgate.Serve.Hold) and recording nothing. A replica without the files service asks nothing.
func (s *Server) withContentHold(r *http.Request, sc view.Scope) view.Scope {
	svc := s.o.Files
	if svc == nil {
		return sc
	}
	page := httpserver.InfoFrom(r.Context()).Page
	return sc.WithHold(func(ctx context.Context, repo qname.Repo, path string) (string, error) {
		c, err := s.filesCaller(r, repo)
		if err != nil {
			return "", err
		}
		c.Page = page
		return svc.Hold(ctx, c, repo, path)
	})
}

// addAvailable marks the repositories a client gets the version through, from the replica's snapshot (Q-UI-965): a disabled
// repository answers every client request 404, and a virtual repository leaves a disabled member out (R-REPO-019 step 2), so it
// serves the version only through a member that takes part and holds it. The version page offers no install command and no
// download through the others. A repository the snapshot no longer holds stays available: its client is told.
func addAvailable(ctx context.Context, reader repository.Reader, d view.VersionDetail, out *gen.PackageVersion) error {
	holders := map[qname.Repo]bool{}
	for _, r := range d.Repositories {
		if r.Class != string(repository.Virtual) {
			holders[r.Repo] = true
		}
	}
	for i, r := range d.Repositories {
		if i >= len(out.Repositories) {
			break
		}
		repo, err := reader.ByName(ctx, r.Repo)
		if errs.KindOf(err) == errs.NotFound {
			out.Repositories[i].Available = true
			continue
		}
		if err != nil {
			return err
		}
		ok, err := servesVersion(ctx, reader, repo, d, holders, map[qname.Repo]bool{})
		if err != nil {
			return err
		}
		out.Repositories[i].Available = ok
		// A remote that stores the version and whose rules do not deliver it lists it, marked, with the reason (R-CUR-014, Q-CUR-26).
		if dec := repo.Delivery().Decide(ruleName(d), d.Version); repo.Class == repository.Remote && !dec.Delivered {
			reason := gen.PackageVersionRepositoryUnavailableReason(dec.Reason)
			out.Repositories[i].UnavailableReason = &reason
		}
	}
	return nil
}

// ruleName is the name the delivery rules decide a version's package by: the normalized name of its id, not the display name the
// details show (an Ansible role's role/<id> and not its <owner>.<name>, formats/ansible.md R-ANS-056).
func ruleName(d view.VersionDetail) string {
	if _, name, ok := view.ParseID(d.PackageID); ok {
		return name
	}
	return d.Name
}

// servesVersion reports whether a client gets the version through repo: repo is not disabled, and it holds the version and its
// delivery rules deliver it (a remote's, R-CUR-003), or it is a virtual repository with a member that takes part and serves it. seen
// guards against a cycle of virtual repositories.
func servesVersion(ctx context.Context, reader repository.Reader, repo repository.Repository, d view.VersionDetail, holders, seen map[qname.Repo]bool) (bool, error) {
	if repo.Disabled || repo.Lifecycle == repository.Deleting {
		return false, nil
	}
	if repo.Class != repository.Virtual {
		return holders[repo.Name] && repo.Delivery().Decide(ruleName(d), d.Version).Delivered, nil
	}
	if seen[repo.Name] {
		return false, nil
	}
	seen[repo.Name] = true
	for _, m := range repo.Members() {
		if !m.TakesPart() {
			continue
		}
		if m.Class == repository.Virtual {
			// A nested virtual repository's own members are read from the snapshot by its name.
			nested, err := reader.ByName(ctx, m.Name)
			if errs.KindOf(err) == errs.NotFound {
				continue
			}
			if err != nil {
				return false, err
			}
			m = nested
		}
		ok, err := servesVersion(ctx, reader, m, d, holders, seen)
		if err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

func versionOf(bases addressBases, d view.VersionDetail) gen.PackageVersion {
	out := gen.PackageVersion{
		PackageId: d.PackageID, Format: d.Format, Name: d.Name, Version: d.Version, Prerelease: d.Prerelease,
		PublishedAt: d.PublishedAt, ArrivedBy: gen.VersionArrival(d.ArrivedBy), Licenses: d.Licenses, Keywords: d.Keywords, SizeBytes: d.SizeBytes, SizePartial: d.SizePartial, DownloadCount: d.DownloadCount,
		LastDownloadedAt: d.LastDownloadedAt, HasReadme: d.HasReadme, Metadata: metadataOf(d.Metadata),
		Deprecation: deprecationRep(d.Deprecation), Unlisted: unlistedRep(d.Unlisted), Yanked: yankRep(d.Yanked),
		UpstreamGone: upstreamGoneRep(d.UpstreamGoneAt), Runs: runsRep(d.Runs),
		Repositories: make([]gen.PackageVersionRepository, 0, len(d.Repositories)),
		Files:        make([]gen.PackageFile, 0, len(d.Files)),
	}
	if d.Aliases != nil {
		aliases, more := d.Aliases, d.AliasesMore
		out.Aliases, out.AliasesMore = &aliases, &more
	}
	for _, r := range d.Repositories {
		out.Repositories = append(out.Repositories, gen.PackageVersionRepository{
			Key: r.Repo.String(), Class: gen.PackageVersionRepositoryClass(r.Class), PublishedAt: r.PublishedAt,
			ArrivedBy: gen.VersionArrival(r.ArrivedBy), Marks: holderMarks(r.Marks), UpstreamGone: upstreamGoneRep(r.UpstreamGoneAt),
			UpstreamCopy: upstreamCopyRep(d.Format, r.UpstreamCopy),
		})
	}
	for _, f := range d.Files {
		var unread *string
		if f.Unread != "" {
			unread = &f.Unread
		}
		out.Files = append(out.Files, gen.PackageFile{
			Path: f.Path, SizeBytes: f.SizeBytes, Sha256: f.SHA256, Sha1: f.SHA1, DownloadUrl: downloadURL(bases, d.Format, f.Repo, f.Path),
			// f.Path is the path of the file item in f.Repo, the repository that holds it (PackageViewFiles).
			ContentUrl: edge.ContentPath(f.Repo, f.Path), Lead: &f.Lead, StoredAt: f.StoredAt, Unread: unread,
		})
	}
	return out
}

// runsRep is what a version runs when it is installed or built (R-UI-221), nil while it is not known: the member is absent then, and an
// empty list where nothing runs.
func runsRep(runs []view.Run) *[]gen.PackageRun {
	if runs == nil {
		return nil
	}
	out := make([]gen.PackageRun, len(runs))
	for i, r := range runs {
		out[i] = gen.PackageRun{Kind: gen.PackageRunKind(r.Kind), Names: append([]string{}, r.Names...)}
	}
	return &out
}

// upstreamGoneRep is the mark that the upstream no longer offers a version (R-REPO-079), nil while it does: the member is absent.
func upstreamGoneRep(at *time.Time) *gen.UpstreamGone {
	if at == nil {
		return nil
	}
	return &gen.UpstreamGone{At: *at}
}

// upstreamCopyRep says that the marks of a version take manage in a repository (formats.AuthorizeMark): the repository holds a copy of an
// upstream's version, of a format in which such a copy hides nothing of the upstream. The member is absent otherwise.
func upstreamCopyRep(format string, copied bool) *bool {
	f, ok := formats.Lookup(format)
	if !copied || !ok || !f.Descriptor().VersionsFixed {
		return nil
	}
	return &copied
}

// holderMarks are the marks of a repository's copy of a version (formats/terraform.md Q-TF-109), nil for none: the member is absent.
func holderMarks(marks []string) *[]gen.PackageVersionRepositoryMarks {
	if len(marks) == 0 {
		return nil
	}
	out := make([]gen.PackageVersionRepositoryMarks, len(marks))
	for i, m := range marks {
		out[i] = gen.PackageVersionRepositoryMarks(m)
	}
	return &out
}

// metadataOf maps the format-specific metadata of a version to the typed member: the announcement of the documentation (`docs`,
// R-ANS-036) is the one member the document types, everything else passes as it is.
func metadataOf(m map[string]any) gen.PackageVersion_Metadata {
	out := gen.PackageVersion_Metadata{AdditionalProperties: map[string]any{}}
	for k, v := range m {
		if k != "docs" {
			out.AdditionalProperties[k] = v
			continue
		}
		var docs gen.PackageVersionDocs
		if b, err := json.Marshal(v); err == nil && json.Unmarshal(b, &docs) == nil {
			out.Docs = &docs
		}
	}
	return out
}

// downloadURL is the URL a client downloads a file from: the format's protocol
// path of the repository when the format has one, at the path the format names for
// the stored one (formats.DownloadPather, a model's file's {id}/resolve/{commit}/{file})
// or the stored one, else the raw file path. Every segment is escaped once (R-ARCH-007). It lies on the host that serves the path; nil
// where none can be named (Q-EP-65420).
func downloadURL(bases addressBases, format string, repo qname.Repo, path string) *string {
	f, known := formats.Lookup(format)
	if dp := formats.CapabilitiesOf(f).DownloadPather; known && dp != nil {
		if p, ok := dp.DownloadPath(path); ok {
			path = p
		}
	}
	segs := strings.Split(path, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	family, address := config.SurfaceFiles, qname.FilesBase(repo)
	if known && len(f.Routes()) > 0 {
		family, address = addressFamily(f), qname.ProtocolBase(f.Descriptor().ProtocolBasePath, repo)
	}
	base := bases(family, repo)
	if base == "" {
		return nil
	}
	u := base + address + strings.Join(segs, "/")
	return &u
}

// readmeTag is the strong tag of a README answer: the source, the stored files its
// relative references name, the renderer version and the hash of the image origin
// list (R-API-029). It is computed before the rendering, so a request that holds it
// costs no rendering.
func readmeTag(rd *readme.Renderer, r view.Readme) string {
	h := sha256.New()
	h.Write([]byte(r.Source))
	h.Write([]byte{0})
	if r.HTML {
		h.Write([]byte("html\x00"))
	}
	for _, rel := range slices.Sorted(maps.Keys(r.Linked)) {
		f := r.Linked[rel]
		h.Write([]byte(rel + "\x00" + f.Repo.String() + "\x00" + f.Path + "\x00"))
	}
	h.Write([]byte(strconv.Itoa(readme.Version)))
	h.Write([]byte{0})
	h.Write([]byte(rd.PolicyHash()))
	return `"` + hex.EncodeToString(h.Sum(nil)[:16]) + `"`
}

// GetPackageVersionReadme implements
// GET /api/v1/packages/{packageId}/versions/{version}/readme (R-API-029, R-UI-008).
func (s *Server) GetPackageVersionReadme(w http.ResponseWriter, r *http.Request, id gen.PackageId, version gen.PackageVersionPath, _ gen.GetPackageVersionReadmeParams) {
	ps, err := s.packageServices()
	if err == nil && ps.Readme == nil {
		err = unavailable("The README renderer")
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	format, name, ok := view.ParseID(id)
	// One answer for a version that is not visible and for one without a README: the
	// difference would tell a caller that a hidden version exists.
	none := errs.E(errs.NotFound, errs.CodeNotFound, "The version has no README.")
	if !ok {
		httpserver.Problem(w, r, none)
		return
	}
	ctx, sc, err := s.packageScope(r, ps, view.ScopeRequest{Formats: []string{format}, ExactName: name})
	var rd view.Readme
	found := false
	if err == nil {
		rd, found, err = ps.View.ReadmeOf(ctx, sc, format, name, version)
	}
	if err == nil && !found {
		err = none
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	tag := readmeTag(ps.Readme, rd)
	if NotModified(w, r, tag) {
		return
	}
	b := renderReadme(ps.Readme, rd)
	if b == nil {
		httpserver.Problem(w, r, errs.E(errs.Internal, errs.CodeInternal, "The README answer could not be written."))
		return
	}
	w.Header().Set("ETag", tag)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b) //nolint:gosec // G705: application/json; the HTML member is the output of the README sanitizer (R-UI-008)
}

// renderReadme renders a README answer, its JSON with the closing newline; nil if it cannot be marshalled. An upstream's HTML (an
// Ansible role's README, R-ANS-039) is sanitized as it is; a text in a markup Quader does not render (a PyPI description of
// reStructuredText or plain text, formats/pypi.md R-PYPI-021) is shown as it is; every other source is Markdown. A README with a base
// (a model card, formats/huggingface.md R-HF-018) shows a relative image as the stored file it names, through the content route the
// session authenticates, and one it does not find as its alternative text.
func renderReadme(rdr *readme.Renderer, rd view.Readme) []byte {
	var res readme.Result
	var contentType gen.PackageReadmeContentType
	switch {
	case rd.HTML:
		res, contentType = rdr.RenderHTML(rd.Source), gen.PackageReadmeContentTypeTexthtml
	case rd.Text:
		res, contentType = rdr.RenderText(rd.Source), gen.PackageReadmeContentTypeTextplain
	case rd.Linked != nil:
		res, contentType = rdr.RenderLinked(rd.Source, nil, storedImages(rd)), gen.PackageReadmeContentTypeTextmarkdown
	default:
		res, contentType = rdr.Render(rd.Source), gen.PackageReadmeContentTypeTextmarkdown
	}
	b, err := json.Marshal(gen.PackageReadme{
		ContentType: contentType, Html: res.HTML, Truncated: res.Truncated,
		ExternalImagesBlocked: res.ExternalImagesBlocked,
	})
	if err != nil {
		return nil
	}
	return append(b, '\n')
}

// storedImages resolves a README's relative image to the content route of the stored file it names.
func storedImages(rd view.Readme) readme.Links {
	return func(href string) (string, bool) {
		f, ok := rd.Link(href)
		if !ok {
			return "", false
		}
		return edge.ContentPath(f.Repo, f.Path), true
	}
}

// GetClientSetup implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/client-setup
// (R-API-030). The operation's declaration (read on the repository) has been
// enforced by the time the handler runs.
func (s *Server) GetClientSetup(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, params gen.GetClientSetupParams) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	ps, err := s.packageServices()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out, err := s.clientSetup(r, ps, repoKey, params)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, out)
}

// setupDisplayName is the display name of a package the caller may read, "" when there is none.
func (s *Server) setupDisplayName(r *http.Request, ps PackageServices, format, name string) string {
	ctx, sc, err := s.packageScope(r, ps, view.ScopeRequest{Formats: []string{format}, ExactName: name})
	if err != nil {
		return ""
	}
	p, found, err := ps.View.Package(ctx, sc, format, name)
	if err != nil || !found || p.Name == name {
		return ""
	}
	return p.Name
}

// maxSetupValue bounds a value the snippets embed.
const maxSetupValue = 256

// setupScope is what a scope may hold after its "@" (Q-API-637): the characters of npm's scopes and of a Debian suite. None means
// anything in an ini line, a YAML key, a shell word or an APT source, into which the templates write it as it is.
var setupScope = regexp.MustCompile(`^[A-Za-z0-9._~+-]+$`)

// setupValues collects the values of the client setup that end up in a snippet and
// refuses one above maxSetupValue, with a control character or an invisible direction mark (a command
// must read in the order it runs, Q-API-638), in the shape of a token or with the token's placeholder, which the browser would fill,
// or, for the package and the version, starting with "-": a client reads
// such an argument as an option, quoted or not, and "--registry=…" would point a
// pasted install elsewhere (Q-NPM-50).
func setupValues(p gen.GetClientSetupParams) (map[string]string, error) {
	values := map[string]string{"client": p.Client}
	if p.Package != nil {
		values["package"] = *p.Package
	}
	if p.Version != nil {
		values["version"] = *p.Version
	}
	if p.Scope != nil {
		values["scope"] = *p.Scope
	}
	if p.Kind != nil {
		values["kind"] = *p.Kind
	}
	for name, v := range values {
		switch {
		case len(v) > maxSetupValue || strings.ContainsFunc(v, func(r rune) bool { return r < 0x20 || r == 0x7f }):
			return nil, refusedParam(errs.InvalidValue(name, errs.ReasonPlainText, "is too long or holds a control character"))
		case bidi.Contains(v):
			return nil, refusedParam(errs.InvalidValue(name, errs.ReasonPlainText, "holds an invisible character that changes the direction of the text"))
		case holdsTokenShape(v), strings.Contains(v, tokenPlaceholder):
			return nil, refusedParam(errs.InvalidValue(name, errs.ReasonSecretMaterial, "must not hold a token or its placeholder"))
		case (name == "package" || name == "version") && strings.HasPrefix(v, "-"):
			return nil, refusedParam(errs.InvalidValue(name, errs.ReasonSyntax, "must not start with \"-\""))
		}
	}
	return values, nil
}

// setupFile reads the path and the SHA-256 of a client setup for a format whose items are paths (formats/generic.md
// R-GENERIC-017): the path is held to the path rules of /files/ (repository.CleanPath: no empty, "." or ".." segment, no control
// character or backslash, the lengths of Q-GENERIC-53), a trailing slash makes it a folder, and "/" is the root. It is refused for
// a format whose items are named by packages, beside a package, and in the shape of a token. The SHA-256 is hexadecimal and names
// a file. Without a path it answers nil.
func setupFile(p gen.GetClientSetupParams, f formats.Format, pkg string) (*fileTarget, error) {
	if p.Path == nil {
		if p.Sha256 != nil {
			return nil, refusedParam(errs.InvalidValue("sha256", errs.ReasonNeedsOther, "needs the path of a file"))
		}
		return nil, nil
	}
	raw := *p.Path
	switch {
	case f.Descriptor().PatternSubject != formats.SubjectPath:
		return nil, refusedParam(errs.InvalidValue("path", errs.ReasonNotForKind, "is offered for a format whose items are paths only, such as generic"))
	case pkg != "":
		return nil, refusedParam(errs.InvalidValue("path", errs.ReasonExactlyOne, "and package exclude each other"))
	case raw == "":
		return nil, refusedParam(errs.Required("path", "is empty: / is the root"))
	case len(raw) > repository.MaxPathBytes+1 || holdsTokenShape(raw):
		return nil, refusedParam(errs.InvalidValue("path", errs.ReasonPath, "is too long or holds a token"))
	}
	// CleanPath decodes once; each segment is encoded first, so the value is read as written, a "%" included.
	segs := strings.Split(raw, "/")
	for i, seg := range segs {
		segs[i] = url.PathEscape(seg)
	}
	clean, err := repository.CleanPath(strings.Join(segs, "/"))
	if err != nil {
		return nil, err
	}
	t := &fileTarget{Path: clean.Path, Folder: clean.Folder}
	if p.Sha256 != nil {
		sum := strings.ToLower(*p.Sha256)
		if t.Folder || len(sum) != 64 || strings.Trim(sum, "0123456789abcdef") != "" {
			return nil, refusedParam(errs.InvalidValue("sha256", errs.ReasonSHA256, "must be the hexadecimal SHA-256 of a file the path names"))
		}
		t.SHA256 = sum
	}
	return t, nil
}

// spelled is the package an install snippet writes: the request's spelling when it differs from the normalized name only in letter
// case, the name the screens show (a NuGet ID in its declared casing, formats/nuget.md R-NUGET-037), else the normalized name. The
// spelling passed the format's name rule and the checks of setupValues, and is quoted like any value.
func spelled(asked, norm string) string {
	// ASCII letters only: a case mapping beyond them (the Kelvin sign folds to k) is not the same name to every client.
	if asked != norm && strings.ToLower(asked) == norm && !strings.ContainsFunc(asked, func(r rune) bool { return r > unicode.MaxASCII }) {
		return asked
	}
	return norm
}

// setupKind is the kind of package the install snippets are rendered for: the asked one when an install template of the format names
// it, else "" (formats.SetupTemplate.Kind): a kind for which no snippet differs is a package of no kind.
func setupKind(templates []formats.SetupTemplate, kind string) string {
	if kind != "" && slices.ContainsFunc(templates, func(t formats.SetupTemplate) bool { return t.Section == "install" && t.Kind == kind }) {
		return kind
	}
	return ""
}

// setupPackage checks the package of a client setup and writes into values what its snippets name: the package as spelled gives it, and
// the display name where the client's install template asks for it. Nothing without a package.
func (s *Server) setupPackage(r *http.Request, ps PackageServices, f formats.Format, format string, templates []formats.SetupTemplate, client string,
	values map[string]string,
) error {
	pkg := values["package"]
	if pkg == "" {
		return nil
	}
	// The package is normalized by the format's one name rule (R-AUTHZ-005). It refuses what is no name of the format, but lets any
	// text with a pattern character through as a pattern; that such a text does no harm in a snippet is substitutePackage's to ensure.
	norm, ok := "", false
	if names := f.Descriptor().Names; names != nil {
		norm, ok = names.Normalize(pkg)
	}
	if !ok {
		return refusedParam(errs.InvalidValue("package", errs.ReasonPackageName, "is not a package name of the format "+format))
	}
	values["package"] = spelled(pkg, norm)
	if claimingPrefix(templates, client, norm) != "" {
		// A package an install template of its own claims is written by its display name, the name its client knows (an
		// Ansible role's "<owner>.<name>" for its package "role/<id>", R-ANS-056), when the caller may read the package.
		values["displayName"] = s.setupDisplayName(r, ps, format, norm)
	}
	return nil
}

func (s *Server) clientSetup(r *http.Request, ps PackageServices, repoKey qname.Repo, p gen.GetClientSetupParams) (gen.ClientSetup, error) {
	ctx := r.Context()
	creds := credPlaceholder
	if p.Credentials != nil {
		creds = string(*p.Credentials)
	}
	if !slices.Contains([]string{credPlaceholder, credEnv, credNone}, creds) {
		return gen.ClientSetup{}, refusedParam(errs.NotOneOf("credentials", credPlaceholder, credEnv, credNone))
	}
	values, err := setupValues(p)
	if err != nil {
		return gen.ClientSetup{}, err
	}
	var scopeName string
	if sc := values["scope"]; sc != "" {
		scopeName = strings.TrimPrefix(sc, "@")
		if !setupScope.MatchString(scopeName) {
			return gen.ClientSetup{}, refusedParam(errs.InvalidValue("scope", errs.ReasonSyntax,
				"must be an npm scope such as @team-a or an APT suite: letters, digits and . _ ~ + -"))
		}
	}

	repo, err := ps.Reader.ByName(ctx, repoKey)
	if err != nil {
		return gen.ClientSetup{}, err
	}
	f, ok := formats.Lookup(repo.Format)
	if !ok || len(f.SetupTemplates()) == 0 {
		return gen.ClientSetup{}, refusedParam(errs.InvalidValue("client", errs.ReasonNotForKind, "is not offered for the format of this repository"))
	}
	templates := formats.SetupTemplatesOf(f, repo.Class)
	if !slices.Contains(setupClients(templates), p.Client) {
		return gen.ClientSetup{}, refusedParam(errs.NotOneOf("client", setupClients(templates)...))
	}
	if scopeName != "" && !clientHasScopedVariant(templates, p.Client) {
		// A scope the client has no variant for would be ignored; the caller learns
		// that instead of receiving the unscoped snippets (Q-API-235).
		return gen.ClientSetup{}, refusedParam(errs.InvalidValue("scope", errs.ReasonNotForKind, "is not offered for the client "+p.Client+" of the format "+repo.Format))
	}
	if err := s.setupPackage(r, ps, f, repo.Format, templates, p.Client, values); err != nil {
		return gen.ClientSetup{}, err
	}
	file, err := setupFile(p, f, values["package"])
	if err != nil {
		return gen.ClientSetup{}, err
	}

	ctx, acc, err := requestHolder(ctx, ps.Decider, repoKey)
	if err != nil {
		return gen.ClientSetup{}, err
	}
	bastion := p.Bastion != nil
	// A Bastion's setup is on the Bastion's address, whatever this endpoint serves.
	var host clientsHost
	if !bastion {
		host = s.clientsHost(ctx, f, repoKey)
	}
	out := gen.ClientSetup{
		Repository: repoKey.String(), Format: repo.Format, Client: p.Client, Credentials: gen.ClientSetupCredentials(creds),
		TokenTtlSeconds: int64(ps.TokenTTL / time.Second), Snippets: []gen.ClientSnippet{},
	}
	if !acc.Subject.Anonymous {
		name := acc.Subject.Name
		out.Username = &name
	}
	if host.none {
		out.Host = host.rep(false)
		return out, nil
	}
	registry, registryKey, err := setupRegistry(ctx, ps, p, f, repoKey, repo.NumericID(), host)
	if err != nil {
		return gen.ClientSetup{}, err
	}

	facts, rooted, err := s.setupFacts(ctx, acc, f, repo, p.Root)
	if err != nil {
		return gen.ClientSetup{}, err
	}
	target, mayPublish := s.publishTarget(acc, repo)
	if bastion {
		// A Bastion is read-only (R-BAS-007): no publish snippet and no publish target.
		target, mayPublish = nil, false
	}
	// The target stays where the host takes no publish: it is what the caller may publish to, once a host takes it.
	mayPublish, publishLeftOut := host.publish(mayPublish, publishes(templates, p.Client))
	requiresAuth := true
	if keys, err := host.readableAnonymously(ctx, acc, []qname.Repo{repoKey}); err == nil {
		requiresAuth = len(keys) == 0
	}
	// The host the clients' endpoint binds to the repository (formats/terraform.md R-TF-012); a Bastion's setup is on the Bastion's
	// address, which binds none.
	boundHost := ""
	if !bastion {
		boundHost = s.boundHost(ctx, host, repoKey)
	}

	endpoint, _ := host.endpoint(ctx)
	snippets, err := renderSnippets(setupInput{
		Templates: templates, Client: p.Client, Credentials: creds, TokenEnvVar: ps.TokenEnvVar,
		Data: formats.SetupData{
			RegistryURL: registry, ImagePrefix: imagePrefix(f, registry), Repository: repoKey.String(), Project: repoKey.Project, Key: repoKey.Key, Endpoint: endpoint,
			RequiresAuth: requiresAuth, AsksCredential: requiresAuth, Bastion: bastion, BoundHost: boundHost, CIAudience: ciAudience(ps, bastion),
			BoundHostPrivate: readsPrivacy(templates, nil) && boundHostPrivate(ctx, resolveBoundHost, boundHost),
			LocalPrefixes:    s.setupLocalPrefixes(r, ps, f, repo, templates), Facts: facts.Facts,
			CodeLogin:  !bastion && host.codeLogin(ctx),
			PublicKey:  s.setupPublicKey(ctx, templates, nil, repo.NumericID()),
			UpstreamOn: setupUpstreamOn(ctx, ps.Reader, acc, host, repo.Format, bastion, requiresAuth, creds == credNone, templates, nil),
		},
		Package: values["package"], Version: values["version"], DisplayName: values["displayName"], Kind: setupKind(templates, values["kind"]),
		Scope: scopeName, MayPublish: mayPublish, File: file,
	})
	if err != nil {
		return gen.ClientSetup{}, errs.Wrap(err, "api.clientSetup")
	}
	if identity, ok := s.verifyIdentity(ctx); ok && !bastion {
		// The tab verify while an identity is current (R-SIG-055, Q-SIG-71); a Bastion's setup has none, as its URL space has no API.
		base, err := setupBase(ctx, "The client setup")
		if err != nil {
			return gen.ClientSetup{}, err
		}
		snippets = append(snippets, verifySnippets(f, base, identity, !acc.Subject.ExposureRules || repo.Class != repository.Virtual, setupInput{
			Client: p.Client, Credentials: creds, TokenEnvVar: ps.TokenEnvVar, Package: values["package"],
			Data: formats.SetupData{ImagePrefix: imagePrefix(f, registry), Project: repoKey.Project, Key: repoKey.Key},
		})...)
	}
	out.RegistryUrl, out.EndpointPath, out.PublishTarget, out.Host = registry, registryKey, target, host.rep(publishLeftOut)
	if rooted {
		out.Root, out.Roots = setupRoots(facts)
	}
	for _, sn := range snippets {
		if holdsTokenShape(sn.Content) {
			// Not reachable with a template over SetupData; a defect that would
			// otherwise hand a token to a caller.
			return gen.ClientSetup{}, errs.E(errs.Internal, errs.CodeInternal, "A setup snippet holds a token.")
		}
		out.Snippets = append(out.Snippets, clientSnippet(sn))
	}
	return out, nil
}

// clientSnippet is the representation of a rendered snippet. Its language is the template's: the command-line languages
// (shell, powershell, cmd) tell a screen which prompt and which syntax a command has (Q-UI-801).
func clientSnippet(sn snippet) gen.ClientSnippet {
	cs := gen.ClientSnippet{
		Id: sn.ID, Tab: gen.ClientSnippetTab(sn.Tab), Language: gen.ClientSnippetLanguage(sn.Language), Content: sn.Content,
		PartOfFile: sn.PartOfFile,
		Marks:      make([]gen.SnippetMark, 0, len(sn.Marks)),
	}
	for _, m := range sn.Marks {
		cs.Marks = append(cs.Marks, gen.SnippetMark{Text: m.Text, Kind: gen.SnippetMarkKind(m.Kind)})
	}
	if sn.FileName != "" {
		fn := sn.FileName
		cs.FileName = &fn
	}
	return cs
}

// setupAddress is the registry URL of a repository key and its scheme-less form,
// the key npm binds a credential to; both "" where no host of the clients can be named. The addresses
// come from the configured base URL of the clients' endpoint, never from the Host the request carried:
// the snippets and the guide end up in files users copy. what names the operation in the 503.
func setupAddress(ctx context.Context, h clientsHost, f formats.Format, key qname.Repo, what string) (registry, registryKey string, err error) {
	if h.none {
		return "", "", nil
	}
	base, err := h.base(ctx, what)
	if err != nil {
		return "", "", err
	}
	return registryAt(base, f, key)
}

// setupBase is the configured base URL of the request's own endpoint.
func setupBase(ctx context.Context, what string) (string, error) {
	info := httpserver.InfoFrom(ctx)
	if info.BaseURLSource != "config" || info.BaseURL == "" {
		return "", errs.E(errs.Unavailable, errs.CodeUnavailable,
			what+" needs server.base_url (or the base URL of the endpoint); it is not configured.")
	}
	return info.BaseURL, nil
}

// placeholderAddress is the address of a format with <project> and <repository> in place of the names, for the
// guide of a format that names no repository; "" as setupAddress.
func placeholderAddress(ctx context.Context, h clientsHost, f formats.Format, what string) (registry, registryKey string, err error) {
	if h.none {
		return "", "", nil
	}
	base, err := h.base(ctx, what)
	if err != nil {
		return "", "", err
	}
	registry = strings.TrimSuffix(base, "/") + strings.NewReplacer("{project}", formats.GuideProjectPlaceholder, "{key}", formats.GuideRepositoryPlaceholder).Replace(f.Descriptor().ProtocolBasePath)
	u, err := url.Parse(registry)
	if err != nil {
		return "", "", errs.Wrap(err, "api.setupAddress")
	}
	return registry, "//" + u.Host + u.Path, nil
}

// imagePrefix is SetupData.ImagePrefix: "<host>/<projectKey>/<repoKey>" for the format that declares the registry root, derived from
// its registry URL by dropping the scheme and the "/v2" prefix; "" for every other format.
func imagePrefix(f formats.Format, registry string) string {
	if !f.Descriptor().RegistryRoot {
		return ""
	}
	u, err := url.Parse(registry)
	if err != nil {
		return ""
	}
	return u.Host + strings.TrimSuffix(strings.TrimPrefix(u.Path, "/v2"), "/")
}

// registryAt is setupAddress over a base URL that is already decided.
func registryAt(base string, f formats.Format, key qname.Repo) (registry, registryKey string, err error) {
	registry = strings.TrimSuffix(base, "/") + qname.ProtocolBase(f.Descriptor().ProtocolBasePath, key)
	u, err := url.Parse(registry)
	if err != nil {
		return "", "", errs.Wrap(err, "api.setupAddress")
	}
	return registry, "//" + u.Host + u.Path, nil
}

// bastionName is the name rule of a registration (R-BAS-004).
var bastionName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,19}$`)

// setupRegistry is the registry address of a client setup and its endpoint path: on a Bastion's address with bastion (R-BAS-007,
// R-BAS-135), on the installation's host for clients otherwise; address without bastion is refused.
func setupRegistry(ctx context.Context, ps PackageServices, p gen.GetClientSetupParams, f formats.Format, repoKey qname.Repo,
	repositoryID int64, h clientsHost,
) (registry, registryKey string, err error) {
	if p.Bastion == nil {
		if p.Address != nil {
			return "", "", refusedParam(errs.InvalidValue("address", errs.ReasonNeedsOther, "is an address of a Bastion and needs the parameter bastion"))
		}
		return setupAddress(ctx, h, f, repoKey, "The client setup")
	}
	base, err := bastionBase(ctx, ps, *p.Bastion, p.Address, repositoryID)
	if err != nil {
		return "", "", err
	}
	return registryAt(base, f, repoKey)
}

// bastionBase is the base URL the snippets for a Bastion are rendered on (R-BAS-007, Q-BAS-97, R-BAS-135): one of the base URLs
// its deployments reported within the last 24 hours, from the networks its registration lists once it lists any (Q-BAS-15531), that is an entry of server.additional_base_urls, the one address names, or
// without it the lexically first, which stays the same whichever deployment made contact last. A name that is no registration
// answers 404; a registration that does not distribute the repository (its ID) 409 repository_not_distributed, since it would refuse
// every read of it (R-AUTHZ-043); a registration without such an address, or an address that is not one of them, 409
// bastion_base_url_unknown.
func bastionBase(ctx context.Context, ps PackageServices, name string, address *string, repositoryID int64) (string, error) {
	if ps.Bastions == nil {
		return "", unavailable("The client setup for a Bastion")
	}
	notFound := errs.E(errs.NotFound, errs.CodeNotFound, "The Bastion does not exist.")
	if !bastionName.MatchString(name) {
		return "", notFound
	}
	reported, registered, err := ps.Bastions.ReportedBaseURLs(ctx, name)
	if err != nil {
		return "", errs.Wrap(err, "api.bastionBase")
	}
	if !registered {
		return "", notFound
	}
	distributes, err := ps.Bastions.Distributes(ctx, name, repositoryID)
	if err != nil {
		return "", errs.Wrap(err, "api.bastionBase")
	}
	if !distributes {
		return "", errs.E(errs.Conflict, errs.CodeRepositoryNotDistributed, "The Bastion "+name+" does not distribute this repository.")
	}
	listed := listedAddresses(reported, ps.AdditionalBaseURLs)
	switch {
	case address != nil:
		want := strings.TrimSuffix(*address, "/")
		for _, l := range listed {
			if strings.EqualFold(l, want) {
				return l, nil
			}
		}
		return "", errs.E(errs.Conflict, errs.CodeBastionBaseURLUnknown,
			"The address "+strconv.Quote(*address)+" is not one of the addresses of the Bastion "+name+".")
	case len(listed) > 0:
		return listed[0], nil
	case len(reported) == 0:
		return "", errs.E(errs.Conflict, errs.CodeBastionBaseURLUnknown,
			"The Bastion reported no base URL within the last 24 hours. While its registration lists networks, only a contact from one of them counts.")
	}
	return "", errs.E(errs.Conflict, errs.CodeBastionBaseURLUnknown,
		"The base URL the Bastion reported is not an entry of server.additional_base_urls; add it there.")
}

// publishTarget returns the repository a publish through repo goes to and whether
// the caller may deploy there: repo itself when it is a local repository, the
// deployment target of a virtual one, none for a remote one.
func (s *Server) publishTarget(acc *edge.Access, repo repository.Repository) (*string, bool) {
	var key qname.Repo
	switch repo.Class {
	case repository.Local:
		key = repo.Name
	case repository.Virtual:
		t, ok := repo.DeployTarget()
		if !ok {
			return nil, false
		}
		key = t.Name
	default:
		return nil, false
	}
	if acc.Subject.Anonymous {
		return nil, false
	}
	ok, err := acc.Check([]authz.CheckItem{{Repository: key, Action: authz.Deploy}})
	if err != nil || len(ok) != 1 || !ok[0] {
		return nil, false
	}
	name := key.String()
	return &name, true
}

// ciAudience is the audience of a CI job's ID token the snippets of a repository name (formats.SetupData.CIAudience): none at a Bastion,
// which exchanges nothing.
func ciAudience(ps PackageServices, bastion bool) string {
	if bastion {
		return ""
	}
	return ps.CIAudience
}
