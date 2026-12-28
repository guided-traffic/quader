package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// containerImages is the format a chart's image references name artifacts of.
const containerImages = "oci"

// ListPackageVersionImages implements GET /api/v1/packages/{packageId}/versions/{version}/images (formats/helm.md R-HELM-022, ADR-938):
// the images a Helm chart's version names, each with the version held here that the caller may read. The names are the member `images` of
// the version's metadata, read as the version's page reads it, so that the answer names no image the page does not show the same caller.
// The images are resolved in a scope of their own (view.Service.Referenced): a repository the caller may not read is not looked at, and
// its image is answered like one that is not held.
func (s *Server) ListPackageVersionImages(w http.ResponseWriter, r *http.Request, id gen.PackageId, version gen.PackageVersionPath) {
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
	out, err := s.versionImages(r, ps, format, name, version)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, out)
}

func (s *Server) versionImages(r *http.Request, ps PackageServices, format, name, version string) (gen.PackageVersionImages, error) {
	out := gen.PackageVersionImages{Items: []gen.PackageVersionImage{}}
	ctx, scopeOf, err := s.packageScopes(r, ps)
	if err != nil {
		return out, err
	}
	sc, err := scopeOf(view.ScopeRequest{Formats: []string{format}, ExactName: name})
	if err != nil {
		return out, err
	}
	d, found, err := ps.View.Version(ctx, s.withContentHold(r, sc), format, name, version)
	if err != nil {
		return out, err
	}
	if !found {
		return out, errs.E(errs.NotFound, errs.CodeNotFound, "The version does not exist.")
	}
	named, err := imagesNamed(d.Metadata)
	if err != nil || len(named) == 0 {
		return out, err
	}
	images, err := scopeOf(view.ScopeRequest{Formats: []string{containerImages}})
	if err != nil {
		return out, err
	}
	req := view.ReferenceRequest{Format: containerImages, Origins: ps.OwnOrigins}
	for _, img := range named {
		req.Texts = append(req.Texts, img.Image)
	}
	for _, h := range d.Repositories {
		req.Near = append(req.Near, h.Repo.Project)
	}
	held, err := ps.View.Referenced(ctx, images, req)
	if err != nil {
		return out, err
	}
	for i, img := range named {
		e := gen.PackageVersionImage{Image: img.Image}
		if img.Name != "" {
			e.Name = &named[i].Name
		}
		if h := held[i]; h != nil {
			e.Held = &gen.PackageVersionImageHeld{
				PackageId: h.ID, Format: h.Format, Name: h.Name, Key: h.Key, Version: h.Version, Repository: h.Repo.String(),
			}
		}
		out.Items = append(out.Items, e)
	}
	if err := s.addImageMalware(ctx, held, out.Items); err != nil {
		return out, err
	}
	s.addImageGrades(r, held, out.Items)
	return out, nil
}

// imagesNamed reads the member `images` of a version's metadata, which a chart's version alone has (Helm repositories and OCI charts
// write one shape, chartarchive.Image).
func imagesNamed(metadata map[string]any) ([]chartarchive.Image, error) {
	raw, ok := metadata["images"]
	if !ok {
		return nil, nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil, errs.Wrap(err, "api.imagesNamed")
	}
	var m struct {
		List []chartarchive.Image `json:"list"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, errs.Wrap(err, "api.imagesNamed")
	}
	return m.List, nil
}

// addImageMalware sets the malware state of each held image (R-MAL-039).
func (s *Server) addImageMalware(ctx context.Context, held []*view.Referenced, out []gen.PackageVersionImage) error {
	var units []malwareUnit
	var at []int
	for i, h := range held {
		if h != nil {
			units, at = append(units, malwareUnit{id: h.VersionID, repo: h.Repo}), append(at, i)
		}
	}
	got, err := s.malwareSummaries(ctx, units)
	for i := range got {
		out[at[i]].Held.Malware = got[i]
	}
	return err
}

// addImageGrades sets the grade of each held image in its repository. Like the grades of the package list (addVulnerabilityGrades) they
// are an addition to a public read: an installation without vulnerability scanning answers none, and grades that cannot be read are left
// out rather than failing the answer (Q-VULN-158).
func (s *Server) addImageGrades(r *http.Request, held []*view.Referenced, out []gen.PackageVersionImage) {
	rep, err := s.vulnReport()
	if err != nil {
		return
	}
	if !slices.ContainsFunc(held, func(h *view.Referenced) bool { return h != nil }) {
		return
	}
	ctx, sn, caller, err := s.vulnRequest(r, rep)
	if err != nil {
		return
	}
	candidate := func(h *view.Referenced) store.Candidate {
		return store.Candidate{RepoID: sn.Topo.ID(h.Repo), Package: h.Key, Version: h.Version}
	}
	var asked []store.Candidate
	for _, h := range held {
		if h != nil {
			asked = append(asked, candidate(h))
		}
	}
	grades, err := rep.HeldGrades(ctx, sn, caller, containerImages, asked)
	if err != nil {
		return
	}
	for i, h := range held {
		if h == nil {
			continue
		}
		if g, ok := grades[candidate(h)]; ok {
			grade := toGrade(g)
			out[i].Held.VulnerabilityGrade = &grade
		}
	}
}
