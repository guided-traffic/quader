package v1

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/terraform/providerdocs"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/packages/readme"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The documentation operations of a Terraform version: a provider's index and one page (formats/terraform.md R-TF-023), and a module's
// view, a submodule or an example with its README (R-TF-022, Q-TF-88). All are wiki content (x-quader-part: wiki, R-AUTHZ-034), read
// rows only and never an upstream. The repository is resolved as the Ansible documentation's is (docsCandidates): the one the query
// names, a virtual one by the member its route for the version takes, or the first that holds the version, local before remote; the
// first of them whose wiki the caller may read and that holds what is asked answers.

// TerraformDocStore is the part of the Terraform data port the documentation operations read.
type TerraformDocStore interface {
	DocHead(ctx context.Context, repoID int64, name, ver string) (rows.DocHead, bool, error)
	DocIndex(ctx context.Context, repoID int64, name, ver string) (rows.DocIndex, bool, error)
	DocPage(ctx context.Context, repoID int64, name, ver, kind, slug string) (rows.DocPage, bool, error)
	ModuleView(ctx context.Context, repoID int64, name, ver, path string) (rows.ModuleView, bool, error)
}

// providerDocsRead is a documentation read resolved to one repository.
type providerDocsRead struct {
	st        TerraformDocStore
	readme    *readme.Renderer
	name, ver string
	repo      repository.Repository
	// shown is the name the answer gives the repository (repoName).
	shown string
}

// resolveProviderDocs finds the repository a read of a provider version's documentation is answered from: the first that holds a set.
func (s *Server) resolveProviderDocs(r *http.Request, id gen.PackageId, version gen.PackageVersionPath, repoParam *gen.DocRepository) (*providerDocsRead, error) {
	return s.resolveTerraformDocs(r, id, version, repoParam, func(ctx context.Context, st TerraformDocStore, repoID int64, name string) (bool, error) {
		_, has, err := st.DocHead(ctx, repoID, name, version)
		return has, err
	})
}

// resolveTerraformDocs finds the repository a read of a Terraform version's documentation is answered from: the first candidate whose
// wiki the caller may read and that has what holds asks for. A version the caller cannot see, a format other than Terraform, a repository
// whose wiki the caller may not read and a version without what is asked are all the 404 of a version that does not exist.
func (s *Server) resolveTerraformDocs(r *http.Request, id gen.PackageId, version gen.PackageVersionPath, repoParam *gen.DocRepository,
	holds func(ctx context.Context, st TerraformDocStore, repoID int64, name string) (bool, error),
) (*providerDocsRead, error) {
	ps, err := s.packageServices()
	if err != nil {
		return nil, err
	}
	st := s.o.TerraformDocs
	if st == nil {
		return nil, unavailable("The Terraform provider documentation")
	}
	format, name, ok := view.ParseID(id)
	if !ok || format != "terraform" {
		return nil, docsNotFound()
	}
	ctx, scopeOf, err := s.packageScopes(r, ps)
	if err != nil {
		return nil, err
	}
	sc, err := scopeOf(view.ScopeRequest{Formats: []string{format}, ExactName: name})
	if err != nil {
		return nil, err
	}
	d, found, err := ps.View.Version(ctx, sc, format, name, version)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, docsNotFound()
	}
	held := map[qname.Repo]string{}
	for _, e := range d.Repositories {
		held[e.Repo] = e.Class
	}
	cands, err := s.docsCandidates(ctx, ps, held, repoParam, name, version)
	if err != nil {
		return nil, err
	}
	read, err := firstProviderDocs(ctx, st, cands, repoParam, name, version, func(c repository.Repository) bool { return sc.MayReadWiki(c.Name, name, version) }, holds)
	if err != nil {
		return nil, err
	}
	read.readme = ps.Readme
	return read, nil
}

// firstProviderDocs is the read of the first candidate that has what holds asks for and whose wiki mayRead admits: the wiki of the
// repository the documentation would come from (R-AUTHZ-034), which the caller's read scope decides without an audit event.
func firstProviderDocs(ctx context.Context, st TerraformDocStore, cands []repository.Repository, asked *gen.DocRepository, name, version string,
	mayRead func(repository.Repository) bool, holds func(ctx context.Context, st TerraformDocStore, repoID int64, name string) (bool, error),
) (*providerDocsRead, error) {
	for _, c := range cands {
		if !mayRead(c) {
			continue
		}
		if has, err := holds(ctx, st, c.NumericID(), name); err != nil {
			return nil, err
		} else if has {
			return &providerDocsRead{st: st, name: name, ver: version, repo: c, shown: repoName(ctx, asked, c)}, nil
		}
	}
	return nil, docsNotFound()
}

// providerType is the type of a provider's package name, the prefix of its resources: the last segment of "<ns>/<type>" or of a
// mirrored provider's "<hostname>/<ns>/<type>".
func providerType(name string) string { return name[strings.LastIndexByte(name, '/')+1:] }

// GetTerraformProviderDocs implements GET /api/v1/packages/{packageId}/versions/{version}/provider-docs (R-TF-023).
func (s *Server) GetTerraformProviderDocs(w http.ResponseWriter, r *http.Request, id gen.PackageId, version gen.PackageVersionPath, params gen.GetTerraformProviderDocsParams) {
	d, err := s.resolveProviderDocs(r, id, version, params.Repository)
	var idx rows.DocIndex
	found := false
	if err == nil {
		idx, found, err = d.st.DocIndex(r.Context(), d.repo.NumericID(), d.name, d.ver)
	}
	if err == nil && !found {
		err = docsNotFound()
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getTerraformProviderDocs"))
		return
	}
	out := gen.TerraformProviderDocIndex{
		Repository: d.shown, Source: gen.TerraformProviderDocSource(idx.Source), BuiltAt: idx.BuiltAt,
		Pages: int32(min(idx.Pages, 1<<30)), Ignored: int32(min(idx.Ignored, 1<<30)), //nolint:gosec // bounded
		Listed: int32(min(idx.Listed, 1<<30)), FetchStopped: idx.FetchStopped, //nolint:gosec // bounded
		Groups: []gen.TerraformProviderDocGroup{},
	}
	// The licence a registry set's upstream names (Q-TF-95).
	if l := idx.License; l.SPDX != "" {
		out.License = &l.SPDX
	}
	if l := idx.License; l.URL != "" {
		out.LicenseUrl = &l.URL
	}
	for _, g := range providerdocs.Index(idx.Entries, providerType(d.name)) {
		og := gen.TerraformProviderDocGroup{
			Kind: gen.TerraformProviderDocKind(g.Kind), Count: int32(min(g.Count, 1<<30)), //nolint:gosec // bounded
			Subcategories: make([]gen.TerraformProviderDocSubcategory, 0, len(g.Subcategories)),
		}
		for _, sub := range g.Subcategories {
			os := gen.TerraformProviderDocSubcategory{Name: sub.Name, Entries: make([]gen.TerraformProviderDocEntry, 0, len(sub.Entries))}
			for _, e := range sub.Entries {
				os.Entries = append(os.Entries, gen.TerraformProviderDocEntry{Slug: e.Slug, Title: e.Title, Name: e.Name})
			}
			og.Subcategories = append(og.Subcategories, os)
		}
		out.Groups = append(out.Groups, og)
	}
	writeJSON(w, r, http.StatusOK, out)
}

// GetTerraformProviderDocPage implements GET /api/v1/packages/{packageId}/versions/{version}/provider-docs/{kind}/{slug} (R-TF-023):
// the page rendered by the README renderer, with a strong tag over its source, the renderer version and the image policy.
func (s *Server) GetTerraformProviderDocPage(w http.ResponseWriter, r *http.Request, id gen.PackageId, version gen.PackageVersionPath,
	kind gen.TerraformProviderDocKind, slug string, params gen.GetTerraformProviderDocPageParams,
) {
	d, err := s.resolveProviderDocs(r, id, version, params.Repository)
	var p rows.DocPage
	found := false
	if err == nil {
		p, found, err = d.st.DocPage(r.Context(), d.repo.NumericID(), d.name, d.ver, string(kind), slug)
	}
	if err == nil && !found {
		err = errs.E(errs.NotFound, errs.CodeNotFound, "The documentation has no such page.")
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getTerraformProviderDocPage"))
		return
	}
	tag := providerDocTag(d.readme, p)
	if NotModified(w, r, tag) {
		return
	}
	res := d.readme.Render(providerdocs.Callouts(p.Body))
	out := gen.TerraformProviderDocPage{
		Repository: d.shown, Kind: kind, Slug: slug, Title: p.Title, Name: providerdocs.Name(p.Kind, slug, providerType(d.name)),
		Subcategory: p.Subcategory, Description: p.Description, Html: res.HTML, Truncated: p.Truncated || res.Truncated,
		ExternalImagesBlocked: res.ExternalImagesBlocked,
	}
	w.Header().Set("ETag", tag)
	w.Header().Set("Cache-Control", "no-store")
	writeJSONKeepCache(w, r, http.StatusOK, out)
}

// providerDocTag is the strong tag of a page: its source, the renderer version and the image policy (the README rule of R-API-029).
func providerDocTag(rd *readme.Renderer, p rows.DocPage) string {
	h := sha256.New()
	for _, s := range []string{
		p.Kind, p.Slug, p.Title, p.Subcategory, p.Description, strconv.FormatBool(p.Truncated), p.Body,
		strconv.Itoa(readme.Version), rd.PolicyHash(),
	} {
		h.Write([]byte(s))
		h.Write([]byte{0})
	}
	return `"` + hex.EncodeToString(h.Sum(nil)[:16]) + `"`
}

// GetTerraformModuleView implements GET /api/v1/packages/{packageId}/versions/{version}/module-views/{kind}/{name} (R-TF-022, Q-TF-88):
// a submodule or an example of a module version with its README rendered by the README renderer, with a strong tag over its source, the
// renderer version and the image policy.
func (s *Server) GetTerraformModuleView(w http.ResponseWriter, r *http.Request, id gen.PackageId, version gen.PackageVersionPath,
	kind gen.TerraformModuleViewKind, name string, params gen.GetTerraformModuleViewParams,
) {
	path := string(kind) + "/" + name
	var view rows.ModuleView
	d, err := s.resolveTerraformDocs(r, id, version, params.Repository, func(ctx context.Context, st TerraformDocStore, repoID int64, pkg string) (bool, error) {
		v, found, err := st.ModuleView(ctx, repoID, pkg, version, path)
		view = v
		return found, err
	})
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getTerraformModuleView"))
		return
	}
	tag := moduleViewTag(d.readme, view)
	if NotModified(w, r, tag) {
		return
	}
	out := gen.TerraformModuleView{Repository: d.shown, Path: path, Kind: kind, Name: name, ReadmeFile: view.Readme.File}
	if view.Readme.Text != "" {
		res := d.readme.Render(view.Readme.Text)
		out.Html, out.Truncated, out.ExternalImagesBlocked = res.HTML, res.Truncated, res.ExternalImagesBlocked
	}
	if view.Interface != nil {
		iface, err := moduleInterface(view.Interface)
		if err != nil {
			httpserver.Problem(w, r, errs.Wrap(err, "api.getTerraformModuleView"))
			return
		}
		out.Interface = iface
	}
	w.Header().Set("ETag", tag)
	w.Header().Set("Cache-Control", "no-store")
	writeJSONKeepCache(w, r, http.StatusOK, out)
}

// moduleInterface is a view's inputs and outputs in the API's form (Q-TF-90): the stored form carries the same members.
func moduleInterface(i *rows.Interface) (*gen.TerraformModuleInterface, error) {
	b, err := json.Marshal(i)
	if err != nil {
		return nil, err
	}
	var out gen.TerraformModuleInterface
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// moduleViewTag is the strong tag of a view: its source and interface, the renderer version and the image policy (the README rule of
// R-API-029).
func moduleViewTag(rd *readme.Renderer, v rows.ModuleView) string {
	h := sha256.New()
	iface, _ := json.Marshal(v.Interface) // a value of plain members: Marshal does not fail
	for _, s := range []string{"module-view", v.Path, v.Readme.File, v.Readme.Text, string(iface), strconv.Itoa(readme.Version), rd.PolicyHash()} {
		h.Write([]byte(s))
		h.Write([]byte{0})
	}
	return `"` + hex.EncodeToString(h.Sum(nil)[:16]) + `"`
}
