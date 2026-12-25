package helm

import (
	"cmp"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/formats/helm/chart"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
)

// mediaProvenance is the media type of a stored provenance file (R-HELM-008): the cleartext-signed message is text.
const mediaProvenance = "text/plain; charset=utf-8"

// provCommit travels from an upload of a provenance file to OnCommit as the payload of its commit: the version it belongs to and the
// SHA-256 of the archive it signs, which the version must still hold when the file is committed.
type provCommit struct {
	name, version string
	archive       [32]byte
}

// spoolProv spools a provenance file within its bound (R-HELM-023).
func spoolProv(ctx context.Context, rq *formats.Request, r io.Reader, length int64) (formats.Spooled, error) {
	sp, err := rq.Host.Ingest().Spool(ctx, rq, r, formats.IngestOptions{MediaType: mediaProvenance, MaxSize: chartarchive.MaxProvenanceBytes, Length: length})
	if err != nil {
		return nil, ioError(err)
	}
	return sp, nil
}

// readProvenance reads a spooled provenance file as Helm reads it (R-HELM-023).
func readProvenance(sp formats.Spooled) (chartarchive.Provenance, error) {
	r, err := sp.Open()
	if err != nil {
		return chartarchive.Provenance{}, err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, chartarchive.MaxProvenanceBytes+1))
	if err != nil {
		return chartarchive.Provenance{}, err
	}
	pf, err := chartarchive.ParseProvenance(data)
	if errors.Is(err, chartarchive.ErrInvalidProvenance) {
		return chartarchive.Provenance{}, invalidProvenance(unreadProvenance(err))
	}
	return pf, err
}

// checkProvenance holds a provenance file to the archive it belongs with (R-HELM-023, Q-HELM-12), with the upload's refusal.
func checkProvenance(pf chartarchive.Provenance, name, display string, sum [32]byte) error {
	if why := foreignProvenance(pf, name, display, sum); why != "" {
		return invalidProvenance(why)
	}
	return nil
}

// foreignProvenance says why a provenance file does not belong with the archive, "" when it does: it signs the archive's file name and
// names the archive's SHA-256, as `helm verify` checks it.
func foreignProvenance(pf chartarchive.Provenance, name, display string, sum [32]byte) string {
	if want := chart.ArchiveName(name, display); pf.Archive != want {
		return "The provenance file signs " + pf.Archive + ", not " + want + "."
	}
	if pf.Digest != sum {
		return "The provenance file names sha256:" + hex.EncodeToString(pf.Digest[:]) + " for " + pf.Archive +
			", but the archive's SHA-256 is " + hex.EncodeToString(sum[:]) + "."
	}
	return ""
}

// unreadProvenance says why a provenance file is none Quader reads: err wraps chartarchive.ErrInvalidProvenance.
func unreadProvenance(err error) string {
	return "The provenance file is refused: " + err.Error() + "."
}

// handleProvUpload is POST <repo>api/prov (R-HELM-009, R-HELM-023): a provenance file, in the form's field prov or as the whole body, for
// a version the repository holds. The version is the one the file's signed text names; an unknown one is 404, a version that has its
// file already 409 (R-HELM-010), a file that names another digest 400. The answer is 201 with `{"saved": true}`.
func (f *Format) handleProvUpload(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	sp, err := readProvUpload(ctx, rq)
	if err != nil {
		return err
	}
	pf, err := readProvenance(sp)
	if err != nil {
		return err
	}
	if _, err := parseVersion(pf.Version); err != nil {
		return invalidProvenance("The provenance file names the version " + quote(pf.Version) + ", which is no chart version.")
	}
	name, ver := pf.Name, canonical(pf.Version)
	a, ok := parseArchive(name, pf.Archive)
	if !ok {
		return invalidProvenance("The provenance file names the chart " + quote(name) + ", which is no chart name.")
	}
	p := dirCharts + "/" + name + "/" + a.file + suffixProvenance
	target := formats.Target{Package: name, Version: ver, Path: p, Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if err := f.publishProv(ctx, rq, sp, pf, target); err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Content-Length", strconv.Itoa(len(saved)))
	w.WriteHeader(http.StatusCreated)
	_, _ = io.WriteString(w, saved)
	return nil
}

// publishProv stores a provenance file beside the archive of a held version: the caller's write of the chart, the version live with the
// archive the file signs, the file once, then the commit, which OnCommit links to the version.
func (f *Format) publishProv(ctx context.Context, rq *formats.Request, sp formats.Spooled, pf chartarchive.Provenance, target formats.Target) error {
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	if err := rq.Host.CheckOwnership(ctx, rq, target, formats.OwnershipWrite{}); err != nil {
		return err
	}
	repo := rq.RepoRef()
	row, found, err := st.Version(ctx, nil, repo.ID, target.Package, target.Version)
	if err != nil {
		return err
	}
	if !found || row.State != rows.StateLive {
		return errs.E(errs.NotFound, errs.CodeNotFound, "The repository holds no version "+pf.Version+" of "+target.Package+"; upload its archive first.")
	}
	if err := checkProvenance(pf, row.Name, row.Display, row.SHA256); err != nil {
		return err
	}
	if err := provAbsent(ctx, rq, target.Path, row); err != nil {
		return err
	}
	c := formats.Commit{
		Path: formats.Path{Path: target.Path}, MediaType: mediaProvenance, CreateOnly: true,
		Payload:    &provCommit{name: row.Name, version: row.Version, archive: row.SHA256},
		Inspection: &formats.Inspection{Package: row.Name, Version: row.Version},
	}
	if _, err := rq.Host.Ingest().Commit(ctx, rq, sp, c); err != nil {
		if e, ok := errs.As(err); ok && e.Kind == errs.Forbidden && e.Code == errs.CodeForbidden {
			if terr := provAbsent(ctx, rq, target.Path, row); terr != nil {
				return terr
			}
		}
		return err
	}
	return nil
}

// provAbsent refuses a version that holds its provenance file already (R-HELM-010): a provenance file is published once.
func provAbsent(ctx context.Context, rq *formats.Request, p string, row rows.Version) error {
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: p})
	if err != nil {
		return err
	}
	if found && !it.Folder {
		return errs.E(errs.Conflict, errs.CodeHelmProvenanceExists,
			row.Name+" "+row.Display+" holds its provenance file; a provenance file is published once. Publish a new version to sign it again.")
	}
	return nil
}

// readProvUpload spools the provenance file of POST api/prov: the part prov of a multipart form, held to the upload limit as readUpload's
// is, or the whole body.
func readProvUpload(ctx context.Context, rq *formats.Request) (formats.Spooled, error) {
	mt, params, err := mime.ParseMediaType(rq.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" {
		return spoolProv(ctx, rq, rq.Body, rq.ContentLength)
	}
	if params["boundary"] == "" {
		return nil, malformed("A multipart/form-data upload names its boundary, as the push plugin and curl -F send it.")
	}
	body, err := rq.Host.Ingest().Bound(ctx, rq, rq.Body, rq.ContentLength)
	if err != nil {
		return nil, err
	}
	pre := &limited{r: body, left: maxPreamble}
	mr := multipart.NewReader(pre, params["boundary"])
	var sp formats.Spooled
	rest := int64(maxFormBytes)
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, readError(ctx, cmp.Or(pre.failed, err))
		}
		pre.left = -1
		if part.FormName() == fieldProv {
			if sp != nil {
				_ = part.Close()
				return nil, malformed("The upload holds two parts prov; it uploads one provenance file.")
			}
			sp, err = spoolProv(ctx, rq, part, -1)
		} else {
			err = discard(part, &rest)
		}
		_ = part.Close()
		if err != nil {
			return nil, ioError(err)
		}
	}
	if sp == nil {
		return nil, malformed("The upload holds no part prov with the provenance file.")
	}
	return sp, nil
}

// discard reads past a part of the form the upload does not take, within what is left of the form's bound.
func discard(part io.Reader, rest *int64) error {
	n, err := io.Copy(io.Discard, io.LimitReader(part, *rest+1))
	if *rest -= n; err == nil && *rest < 0 {
		err = errs.E(errs.TooLarge, errs.CodeTooLarge, "The parts of the upload besides its archive are larger than 1 MiB.")
	}
	return err
}

// rawDeployProv is PUT /files/…/charts/<name>/<archive>.prov (R-HELM-011): a provenance file beside a held archive, with the checks of
// POST api/prov; the path must be the one of the archive the file signs, and is decided before the body is taken (Q-HELM-80).
func (f *Format) rawDeployProv(ctx context.Context, rq *formats.Request, a archive) (formats.Deployed, error) {
	target := a.deployAt(rq.Path.Path)
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return formats.Deployed{}, err
	}
	sp, err := spoolProv(ctx, rq, rq.Body, rq.ContentLength)
	if err != nil {
		return formats.Deployed{}, err
	}
	pf, err := readProvenance(sp)
	if err != nil {
		return formats.Deployed{}, err
	}
	if pf.Archive != a.file {
		return formats.Deployed{}, invalidProvenance("The provenance file signs " + pf.Archive + "; deploy it beside that archive.")
	}
	if err := f.publishProv(ctx, rq, sp, pf, target); err != nil {
		return formats.Deployed{}, err
	}
	return formats.Deployed{Path: rq.Path.Path, Created: true}, nil
}

// commitProv runs in the transaction that wrote a provenance file (R-HELM-023): the package row lock, then the caller's write of the
// chart as publishProv asked it (R-AUTHZ-018), then the version, which must still be live with the archive the file signs (a removal takes
// the same lock first), then the file joins the version's items, so that a removal of the version takes it with the archive.
func (f *Format) commitProv(ctx context.Context, tx formats.Tx, c formats.CommitEvent, p *provCommit) error {
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, p.name, p.name)
	if err != nil {
		return err
	}
	target := formats.Target{Package: p.name, Version: p.version, Path: c.Path.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := c.Packages.Claim(ctx, target, formats.OwnershipWrite{}); err != nil {
		return err
	}
	row, found, err := st.Version(ctx, tx, c.Repo.ID, p.name, p.version)
	if err != nil {
		return err
	}
	if !found || row.State != rows.StateLive || row.SHA256 != p.archive {
		return errs.E(errs.Conflict, errs.CodeConflict, p.name+" "+p.version+" was removed while its provenance file was uploaded.")
	}
	vs, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range vs {
		if v.Version == p.version {
			return c.Packages.LinkItem(ctx, c.Item, v.ID, false)
		}
	}
	return errs.E(errs.Conflict, errs.CodeConflict, p.name+" "+p.version+" was removed while its provenance file was uploaded.")
}

func invalidProvenance(detail string) error {
	return errs.E(errs.Invalid, errs.CodeInvalidProvenance, detail)
}
