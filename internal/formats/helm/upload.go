package helm

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/formats/helm/chart"
	"github.com/guided-traffic/quader/internal/formats/helm/names"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
	"github.com/guided-traffic/quader/internal/formats/helm/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The bounds of an upload's form (R-HELM-009): the bytes before its first part, and every part besides the archive together, read past.
const (
	maxPreamble  = 64 << 10
	maxFormBytes = 1 << 20
)

// The fields of ChartMuseum's form (R-HELM-009): the archive, and its provenance file.
const (
	fieldChart = "chart"
	fieldProv  = "prov"
)

// mediaArchive is the media type of a stored archive (R-HELM-008).
const mediaArchive = "application/gzip"

// saved is the answer of a stored upload, ChartMuseum's, which the push plugin reads as success with the status 201.
const saved = `{"saved":true}`

// incoming is a chart archive read and checked, ready to be decided and committed.
type incoming struct {
	meta *chart.Metadata
	ver  version.Version
	sp   formats.Spooled
	// facts is the JSON of meta, kept with the version (R-HELM-005).
	facts []byte
	// files is the JSON of the README and values the same walk read (chartarchive.Docs), kept with the version's row for its page
	// (R-HELM-021, Q-HELM-42).
	files []byte
	// prov is the provenance file uploaded with the archive, checked against it (R-HELM-023); nil for none.
	prov formats.Spooled
}

func (in *incoming) name() string    { return in.meta.Name }
func (in *incoming) version() string { return in.ver.Canonical() }
func (in *incoming) display() string { return in.meta.Version }
func (in *incoming) path() string    { return ArchivePath(in.meta.Name, in.meta.Version) }

// withProv checks the provenance file of the upload against its archive (R-HELM-023) and keeps it for the commit; a nil sp is none.
func (in *incoming) withProv(sp formats.Spooled) error {
	if sp == nil {
		return nil
	}
	pf, err := readProvenance(sp)
	if err != nil {
		return err
	}
	if err := checkProvenance(pf, in.name(), in.display(), sum32(in.sp.Digests().SHA256)); err != nil {
		return err
	}
	in.prov = sp
	return nil
}

// handleUpload is POST <repo>api/charts (R-HELM-009): the push plugin's multipart form with the archive in the field chart, or the
// archive as the whole body (`curl --data-binary`), and with the form optionally its provenance file in the field prov. The archive is
// streamed into the spool, read and checked outside any transaction, then decided and committed as every upload of the format is
// (publish), the provenance file in the same commit. `?force` changes nothing (R-HELM-010). The answer of a stored version is 201 with
// ChartMuseum's `{"saved": true}`.
func (f *Format) handleUpload(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	form, err := readUpload(ctx, rq)
	if err != nil {
		return err
	}
	in, err := f.read(ctx, form.chart, form.filename)
	if err != nil {
		return err
	}
	if err := in.withProv(form.prov); err != nil {
		return err
	}
	if _, err := f.publish(ctx, rq, in); err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Content-Length", strconv.Itoa(len(saved)))
	w.WriteHeader(http.StatusCreated)
	_, _ = io.WriteString(w, saved)
	return nil
}

var _ formats.RawDeployer = (*Format)(nil)

// RawDeploy implements [formats.RawDeployer]: PUT /files/<project>/<helm repository>/charts/<name>/<name>-<version>.tgz is the format's
// upload (R-HELM-011). The archive is read and checked as an upload's, and the path must be the canonical one of the version its
// Chart.yaml names: any other answers 400 invalid_chart naming the path the archive belongs at, in the detail and in the problem's
// canonicalPath, which the screen's upload follows once (Q-HELM-36). A PUT of `<archive>.prov` is the upload of a provenance file beside
// a held archive (R-HELM-023). A path that names a chart and a version is decided before the body is taken, on the coordinate publish
// decides again (Q-HELM-80).
func (f *Format) RawDeploy(ctx context.Context, rq *formats.Request, declared formats.Digests) (formats.Deployed, error) {
	if a, ok := provOf(rq.Path.Path); ok && !rq.Path.Folder {
		return f.rawDeployProv(ctx, rq, a)
	}
	if rq.Path.Folder {
		return formats.Deployed{}, invalidChart("A Helm repository takes a chart archive through /files/ at charts/<name>/<name>-<version>.tgz, not a folder.")
	}
	if a, ok := archiveOf(rq.Path.Path); ok {
		if err := rq.Host.Authorize(ctx, rq, a.deployAt(rq.Path.Path)); err != nil {
			return formats.Deployed{}, err
		}
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, rq.Body, formats.IngestOptions{Expect: declared, MediaType: mediaArchive, Length: rq.ContentLength})
	if err != nil {
		return formats.Deployed{}, ioError(err)
	}
	in, err := f.read(ctx, sp, "")
	if err != nil {
		return formats.Deployed{}, err
	}
	if rq.Path.Path != in.path() {
		return formats.Deployed{}, errs.E(errs.Invalid, errs.CodeInvalidChart,
			"The archive of "+in.name()+" "+in.display()+" belongs at "+in.path()+"; deploy it there.", errs.WithExtension("canonicalPath", in.path()))
	}
	created, err := f.publish(ctx, rq, in)
	if err != nil {
		return formats.Deployed{}, err
	}
	return formats.Deployed{Path: in.path(), Created: created}, nil
}

var _ formats.ScreenPublisher = (*Format)(nil)

// ScreenPublish names where an upload on the screen sends an archive (R-HELM-011): relative to the repository's /files/ address, because
// the format is a [formats.RawDeployer]; the screen appends the canonical path of the name and version it reads from the archive's
// Chart.yaml, follows a refusal's canonicalPath once, and the deploy runs every check of the upload. Helm has no symbol package.
func (f *Format) ScreenPublish() (pkg, symbols string) { return "", "" }

// uploadForm is what an upload sent: the archive, the part's file name ("" for a body or a part without one) and the provenance file
// (nil for none).
type uploadForm struct {
	chart    formats.Spooled
	filename string
	prov     formats.Spooled
}

// readUpload spools the files of an upload: the parts chart and prov of a multipart form, or the archive as the whole body. The form as a
// whole is held to the upload limit, whatever its parts are: 413 before a byte for a longer declared length, else where it crosses it.
func readUpload(ctx context.Context, rq *formats.Request) (uploadForm, error) {
	mt, params, err := mime.ParseMediaType(rq.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" {
		sp, err := rq.Host.Ingest().Spool(ctx, rq, rq.Body, formats.IngestOptions{MediaType: mediaArchive, Length: rq.ContentLength})
		if err != nil {
			return uploadForm{}, ioError(err)
		}
		return uploadForm{chart: sp}, nil
	}
	if params["boundary"] == "" {
		return uploadForm{}, malformed("A multipart/form-data upload names its boundary, as the push plugin and curl -F send it.")
	}
	body, err := rq.Host.Ingest().Bound(ctx, rq, rq.Body, rq.ContentLength)
	if err != nil {
		return uploadForm{}, err
	}
	pre := &limited{r: body, left: maxPreamble}
	mr := multipart.NewReader(pre, params["boundary"])
	var form uploadForm
	rest := int64(maxFormBytes)
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return uploadForm{}, readError(ctx, cmp.Or(pre.failed, err))
		}
		// The part's own reads go through the parser, whose buffer has read ahead of the limit already; the limit applies to the
		// preamble alone.
		pre.left = -1
		err = form.read(ctx, rq, part, &rest)
		_ = part.Close()
		if err != nil {
			return uploadForm{}, ioError(err)
		}
	}
	if form.chart == nil {
		return uploadForm{}, malformed("The upload holds no part chart with the archive.")
	}
	return form, nil
}

// read takes one part of the form: the archive, the provenance file, or a part read past.
func (form *uploadForm) read(ctx context.Context, rq *formats.Request, part *multipart.Part, rest *int64) error {
	var err error
	switch part.FormName() {
	case fieldChart:
		if form.chart != nil {
			return malformed("The upload holds two parts chart; it uploads one archive.")
		}
		form.chart, err = rq.Host.Ingest().Spool(ctx, rq, part, formats.IngestOptions{MediaType: mediaArchive, Length: -1})
		form.filename = part.FileName()
	case fieldProv:
		if form.prov != nil {
			return malformed("The upload holds two parts prov; it uploads one provenance file.")
		}
		form.prov, err = spoolProv(ctx, rq, part, -1)
	default:
		err = discard(part, rest)
	}
	return err
}

// read reads the archive's Chart.yaml within the format's bounds (R-HELM-005): a chart Helm's index lists, named as its file is; the same
// walk reads its README and values for the version's page (Q-HELM-42).
func (f *Format) read(ctx context.Context, sp formats.Spooled, filename string) (*incoming, error) {
	lim := untrusted.DefaultLimits().Tighten(f.Descriptor().Limits)
	m, docs, err := readChart(ctx, sp, filename, lim)
	if err != nil {
		return nil, ioError(err)
	}
	v, err := parseVersion(m.Version)
	if err != nil {
		return nil, err
	}
	facts, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	return &incoming{meta: m, ver: v, sp: sp, facts: facts, files: docs.JSON()}, nil
}

// opener is what readChart reads: a spool.
type opener interface {
	Open() (io.ReadCloser, error)
}

// readChart reads the Chart.yaml and the requirements.yaml at the root of the archive in src through the reader of chart archives and
// validates them as Helm does (R-HELM-005); a filename other than "" must be the archive name its Chart.yaml gives. Every refusal of the
// archive is 400 invalid_chart naming the file and the field. The one walk reads the README and the values too, bounded as a chart's page
// shows them (R-HELM-021): an archive is inflated once, at its upload, and never by a view.
func readChart(ctx context.Context, src opener, filename string, lim untrusted.Limits) (*chart.Metadata, chartarchive.Docs, error) {
	files, err := walkChart(ctx, src, lim)
	if err != nil {
		return nil, chartarchive.Docs{}, err
	}
	m, err := chartIn(files, filename)
	if err != nil {
		return nil, chartarchive.Docs{}, err
	}
	return m, chartarchive.DocsOf(files), nil
}

// walkChart is readChart's one walk of the archive. An error is the spool's or the context's, the reader's deadline included; what the
// archive's content decides is Files.Err.
func walkChart(ctx context.Context, src opener, lim untrusted.Limits) (chartarchive.Files, error) {
	if lim.Deadline > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, lim.Deadline)
		defer cancel()
	}
	r, err := src.Open()
	if err != nil {
		return chartarchive.Files{}, err
	}
	defer r.Close()
	return chartarchive.ReadStored(ctx, r, chartarchive.ChartYAML|chartarchive.Requirements|chartarchive.Readme|chartarchive.Values)
}

// chartIn validates what the walk read as Helm does: the chart of the archive, or the refusal 400 invalid_chart.
func chartIn(files chartarchive.Files, filename string) (*chart.Metadata, error) {
	if files.Err != nil {
		return nil, invalidChart("The archive is no chart archive Quader reads: " + refusalWords(files.Err))
	}
	if files.ChartYAML == nil {
		return nil, invalidChart("The archive holds no Chart.yaml in its chart's directory; helm package writes one.")
	}
	m, err := chart.Load(files.ChartYAML, files.RequirementsYAML)
	if err == nil && filename != "" {
		err = m.CheckFileName(filename)
	}
	if err != nil {
		return nil, invalidChart("The chart is refused: " + err.Error() + ".")
	}
	return m, nil
}

// refusalWords are the reader's refusal as sentences, without its code. A file held twice with other content each time gets what helps
// where it is a dependency's: `helm package` writes one that lies in charts/ both unpacked and as an archive twice (Q-HELM-46).
func refusalWords(err error) string {
	var e *errs.Error
	if !errors.As(err, &e) {
		return err.Error() + "."
	}
	var twice *untrusted.CopiesDiffer
	if !errors.As(err, &twice) {
		return strings.TrimPrefix(err.Error(), e.Code+": ") + "."
	}
	if _, rest, _ := strings.Cut(twice.Name, "/"); !strings.HasPrefix(rest, "charts/") {
		return e.Detail + "."
	}
	return e.Detail + ". A dependency lies in charts/ both unpacked and as an archive: remove one of the two and run helm package again."
}

// parseVersion reads a version Chart.yaml's validation accepted.
func parseVersion(s string) (version.Version, error) {
	v, err := version.Parse(s)
	if err != nil {
		return version.Version{}, invalidChart("The chart is refused: Chart.yaml: version: " + err.Error() + ".")
	}
	return v, nil
}

// publish decides and commits a checked archive (R-HELM-009, R-HELM-010): deploy on the chart and on the archive's path, the ownership of
// the chart, the version once (its live row, a trashed one, a tombstone of other bytes), a name that differs from a held chart's only by
// case, the shadowing check of the chart's first version, and the commit. What makes the commit safe runs again in OnCommit under the
// repository's revision row. created is false for nothing: a version is published once.
func (f *Format) publish(ctx context.Context, rq *formats.Request, in *incoming) (created bool, err error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return false, err
	}
	target := formats.Target{Package: in.name(), Version: in.version(), Path: in.path(), Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return false, err
	}
	if in.prov != nil {
		pt := target
		pt.Path = in.path() + suffixProvenance
		if err := rq.Host.Authorize(ctx, rq, pt); err != nil {
			return false, err
		}
	}
	repo := rq.RepoRef()
	live, _, err := rq.Host.Packages().Versions(ctx, repo, in.name())
	if err != nil {
		return false, err
	}
	if err := rq.Host.CheckOwnership(ctx, rq, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
		return false, err
	}
	if err := admissible(ctx, st, nil, repo.ID, in.name(), in.version(), in.sp.Digests().SHA256); err != nil {
		return false, err
	}
	shadow, skipped, err := shadowCheck(ctx, rq, in.name(), formats.OwnVersions(live))
	if err != nil {
		return false, err
	}
	up := &upload{in: in, shadowing: shadow, shadowSkipped: skipped, repoKey: rq.Repo.Name.String()}
	c := formats.Commit{
		Path: formats.Path{Path: in.path()}, MediaType: mediaArchive, Payload: up,
		Inspection: &formats.Inspection{Package: in.name(), Version: in.version(), Properties: properties(in.meta)},
	}
	if in.prov != nil {
		c.Companions = []formats.Companion{{
			Spooled: in.prov, Path: formats.Path{Path: in.path() + suffixProvenance}, MediaType: mediaProvenance,
			Payload: &provCommit{name: in.name(), version: in.version(), archive: sum32(in.sp.Digests().SHA256)},
		}}
	}
	if _, err := rq.Host.Ingest().Commit(ctx, rq, in.sp, c); err != nil {
		return false, commitError(ctx, st, repo.ID, in, err)
	}
	return true, nil
}

// admissible applies the rules of R-HELM-010 and Q-HELM-3 to the version version of the chart name, whose archive has the SHA-256 sum,
// before it is stored by an upload or a copy: a version the repository never took passes, and so does a tombstone of the same bytes; a
// live version, one in the trash and a tombstone of other bytes are 409; so is a name that differs from a live chart's only by case.
func admissible(ctx context.Context, st Store, tx formats.Tx, repoID int64, name, version string, sum []byte) error {
	row, found, err := st.Version(ctx, tx, repoID, name, version)
	if err != nil {
		return err
	}
	if found {
		if err := versionTaken(name, sum, row); err != nil {
			return err
		}
	}
	held, found, err := st.Confused(ctx, tx, repoID, name, names.Fold(name))
	switch {
	case err != nil:
		return err
	case found:
		return errs.E(errs.Conflict, errs.CodeHelmNameConfused,
			"The repository holds the chart "+held+", whose name differs from "+name+" only by case; a chart's name is its identity, case and all. Publish it as "+held+".")
	}
	return nil
}

// versionTaken is the answer of a version the repository took before, for an archive of the SHA-256 sum.
func versionTaken(name string, sum []byte, row rows.Version) error {
	switch row.State {
	case rows.StateLive:
		return errs.E(errs.Conflict, errs.CodeHelmVersionExists,
			name+" "+row.Display+" is published; a published chart version is never replaced. Publish a new version.")
	case rows.StateTrashed:
		return errs.E(errs.Conflict, errs.CodeHelmVersionExists,
			name+" "+row.Display+" is in the trash; restore it, or publish a new version.")
	}
	if !bytes.Equal(row.SHA256[:], sum) {
		return errs.E(errs.Conflict, errs.CodeHelmVersionExists,
			name+" "+row.Display+" was published with other bytes and deleted; a deleted chart version comes back with its own archive only. Publish a new version.")
	}
	return nil
}

// commitError decides what a failed commit means: a version another upload took meanwhile is the rule of R-HELM-010, not the 403 the
// item store gives a path that holds other content.
func commitError(ctx context.Context, st Store, repoID int64, in *incoming, err error) error {
	e, ok := errs.As(err)
	if !ok || e.Kind != errs.Forbidden || e.Code != errs.CodeForbidden {
		return err
	}
	if terr := admissible(ctx, st, nil, repoID, in.name(), in.version(), in.sp.Digests().SHA256); terr != nil {
		return terr
	}
	return err
}

// shadowCheck is the shadowing check of a chart's first version (R-REPO-048). It runs with no transaction open. skipped says that the
// repository held a live version, so nothing was asked: the commit must not find the upload to be the first one then.
func shadowCheck(ctx context.Context, rq *formats.Request, name string, live int) (found shadowing, skipped bool, err error) {
	if live > 0 {
		return shadowing{}, true, nil
	}
	out, err := rq.Host.Resolver().ShadowCheck(ctx, rq, name)
	if err != nil {
		return shadowing{}, false, err
	}
	if !out.Proceed {
		if out.Refusal != nil {
			return shadowing{}, false, out.Refusal
		}
		return shadowing{}, false, errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
			"Whether the chart is served by a remote repository could not be determined; try again.", errs.WithRetryAfter(out.RetryAfter))
	}
	s := shadowing{undetermined: out.Undetermined}
	for _, x := range out.Shadowed {
		s.shadowed = append(s.shadowed, rows.ShadowPair{Virtual: x.Virtual, Remote: x.Remote})
	}
	return s, false, nil
}

// shadowing is what the shadowing check found of a first version, for the audit events of the commit.
type shadowing struct {
	undetermined bool
	shadowed     []rows.ShadowPair
}

// properties are the read-only properties of an archive (R-HELM-005): the chart's name, its version as written and its app version, so
// the property search and the package search find it.
func properties(m *chart.Metadata) map[string]string {
	p := map[string]string{"helm.name": m.Name, "helm.version": m.Version}
	if m.AppVersion != "" {
		p["helm.appVersion"] = m.AppVersion
	}
	return p
}

func invalidChart(detail string) error { return errs.E(errs.Invalid, errs.CodeInvalidChart, detail) }

func malformed(detail string) error { return errs.E(errs.Invalid, errs.CodeInvalid, detail) }

// readError classifies a failed read of the form: a cancelled request is a failure to retry, the upload limit's refusal stays what it is,
// anything else is a malformed body.
func readError(ctx context.Context, err error) error {
	if cerr := ctx.Err(); cerr != nil {
		return ioError(cerr)
	}
	if _, ok := errs.As(err); ok {
		return err
	}
	return malformed("The multipart body of the upload is malformed: " + err.Error() + ".")
}

// ioError classifies what a read or a pass over the body returned that is not a refusal of the archive: a cancelled or expired request
// is a failure to retry.
func ioError(err error) error {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The request ended before the upload was complete.",
			errs.WithCause(err), errs.WithRetryAfter(time.Second))
	}
	return err
}

// limited fails a read once left bytes were consumed; a negative left lifts the limit.
type limited struct {
	r    io.Reader
	left int64
	// failed is what the reads below ended with, unless that is the end of the body: the parser drops it where it falls into a part's
	// header and calls the header malformed.
	failed error
}

func (l *limited) Read(p []byte) (int, error) {
	if l.left >= 0 {
		if l.left == 0 {
			return 0, errors.New("the multipart preamble is too long")
		}
		if int64(len(p)) > l.left {
			p = p[:l.left]
		}
	}
	n, err := l.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		l.failed = err
	}
	if l.left >= 0 {
		l.left -= int64(n)
	}
	return n, err
}

func quote(s string) string { return strconv.Quote(s) }
