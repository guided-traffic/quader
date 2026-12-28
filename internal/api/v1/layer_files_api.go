package v1

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/malware/modelcheck"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/workmem"
)

// ListPackageVersionLayerFiles implements GET /api/v1/packages/{packageId}/versions/{version}/layers/{layerDigest}/files (formats/oci.md
// R-OCI-041, Q-OCI-21020): a page of the files in an uncompressed tar layer. The layer is one the version's manifests name to the caller,
// and its files are its content: the caller is asked what a download of the layer asks, in each repository that holds the version, and
// the first that would serve it is read. The page is the walk of the model check over the tar's headers (modelcheck.ListTar).
func (s *Server) ListPackageVersionLayerFiles(w http.ResponseWriter, r *http.Request, id gen.PackageId, version gen.PackageVersionPath,
	layerDigest string, _ gen.ListPackageVersionLayerFilesParams,
) {
	out, err := s.layerFiles(r, id, version, layerDigest)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if out.NextCursor != nil {
		w.Header().Set("Link", "<"+nextURL(r, *out.NextCursor)+`>; rel="next"`)
	}
	writeJSON(w, r, http.StatusOK, out)
}

func (s *Server) layerFiles(r *http.Request, id, version, digest string) (gen.PackageVersionLayerFiles, error) {
	out := gen.PackageVersionLayerFiles{Items: []gen.PackageFileEntry{}, Complete: true}
	ps, err := s.packageServices()
	if err != nil {
		return out, err
	}
	svc, err := s.filesService()
	if err != nil {
		return out, err
	}
	lq, err := ParseList(r, ListSpec{}, s.o.API.Paging)
	if err != nil {
		return out, err
	}
	from, err := layerCursor(lq.After, digest)
	if err != nil {
		return out, err
	}
	format, name, ok := view.ParseID(id)
	if !ok || format != containerImages {
		return out, layerNotFound()
	}
	ctx, sc, err := s.packageScope(r, ps, view.ScopeRequest{Formats: []string{format}, ExactName: name})
	if err != nil {
		return out, err
	}
	d, found, err := ps.View.Version(ctx, sc, format, name, version)
	if err != nil {
		return out, err
	}
	if !found || !namesLayer(d.Metadata, digest) {
		return out, layerNotFound()
	}
	it, held, err := s.layerItem(r.WithContext(ctx), svc, sc, d, name, version, rows.BlobPath(name, digest))
	if err != nil {
		return out, err
	}
	if held != "" {
		out.State, out.Code = gen.Held, &held
		return out, nil
	}
	release, err := workmem.Charge(ctx, modelcheck.ListWork)
	if err != nil {
		return out, err
	}
	defer release()
	page, err := modelcheck.ListTar(ctx, storedLayer{files: svc, item: it}, from, lq.Limit)
	if err != nil {
		return out, errs.Wrap(err, "api.listPackageVersionLayerFiles")
	}
	if page == nil {
		out.State = gen.NotATar
		return out, nil
	}
	out.State, out.Complete = gen.Listed, !page.Broken
	for _, f := range page.Files {
		out.Items = append(out.Items, layerFile(f))
	}
	if page.Next > 0 {
		next := lq.EncodeCursor([]string{digest, strconv.FormatInt(page.Next, 10)})
		out.NextCursor = &next
	}
	return out, nil
}

func layerNotFound() error {
	return errs.E(errs.NotFound, errs.CodeNotFound, "The version has no such layer, or it is not stored where you may read it.")
}

// layerCursor is the place in the layer a cursor names, 0 without one. The cursor is sealed, so the place is one an earlier page named;
// it names its layer, since the seal covers the list and not the path of the request.
func layerCursor(after []string, digest string) (int64, error) {
	if len(after) == 0 {
		return 0, nil
	}
	if len(after) != 2 || after[0] != digest {
		return 0, invalidCursor()
	}
	from, err := strconv.ParseInt(after[1], 10, 64)
	if err != nil || from <= 0 {
		return 0, invalidCursor()
	}
	return from, nil
}

// namesLayer reports whether a manifest of the version names the layer: the member `blobs` of its metadata, by manifest.
func namesLayer(metadata map[string]any, digest string) bool {
	raw, err := json.Marshal(metadata["blobs"])
	var manifests map[string]rows.ImageBlobs
	if err != nil || json.Unmarshal(raw, &manifests) != nil {
		return false
	}
	for _, m := range manifests {
		if slices.ContainsFunc(m.Layers, func(l rows.BlobDescriptor) bool { return l.Digest == digest }) {
			return true
		}
	}
	return false
}

// layerItem is the stored layer in the first repository of the version that would serve a download of it to the caller now, the one the
// page describes first; held is the code of the first that holds it back when none would.
func (s *Server) layerItem(r *http.Request, svc *files.Service, sc view.Scope, d view.VersionDetail, name, version, path string) (it items.Item, held string, err error) {
	repos := []qname.Repo{d.Repo}
	for _, e := range d.Repositories {
		if e.Class != string(repository.Virtual) && e.Repo != d.Repo {
			repos = append(repos, e.Repo)
		}
	}
	for _, repo := range repos {
		if !sc.MayReadPath(repo, name, version, path) {
			continue
		}
		c, err := s.filesCaller(r, repo)
		if err != nil {
			return it, "", err
		}
		c.Page = httpserver.InfoFrom(r.Context()).Page
		code, err := svc.Hold(r.Context(), c, repo, path)
		if err == nil && code == "" {
			// Nothing would hold it, or it is not there: Stat, a download's own question, tells the two apart.
			var res files.Resolved
			if res, err = svc.Stat(r.Context(), c, repo, repository.Cleaned{Path: path}); err == nil && !res.IsFolder {
				return res.Item, "", nil
			}
		}
		if err != nil && errs.KindOf(err) != errs.NotFound {
			return it, "", err
		}
		if held == "" {
			held = code
		}
	}
	if held == "" {
		err = layerNotFound()
	}
	return it, held, err
}

func layerFile(f modelcheck.ListedFile) gen.PackageFileEntry {
	e := gen.PackageFileEntry{Path: f.Path, Kind: gen.PackageFileEntryKind(f.Kind)}
	if f.Kind == modelcheck.KindFile {
		e.Size = &f.Size
	}
	if f.Target != "" {
		e.Target = &f.Target
	}
	return e
}

// storedLayer is a stored layer as the walk reads it (modelcheck.Source): by ranges, as a download with a Range header is.
type storedLayer struct {
	files *files.Service
	item  items.Item
}

func (l storedLayer) Size() int64 { return l.item.Size }

func (l storedLayer) Open(ctx context.Context, off, n int64) (io.ReadCloser, error) {
	r, err := l.files.Open(ctx, l.item, &items.Range{Offset: off, Length: n})
	if err != nil {
		return nil, err
	}
	return modelcheck.StoredRange(r, n), nil
}
