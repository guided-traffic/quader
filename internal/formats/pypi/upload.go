package pypi

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"path"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/dist"
	"github.com/guided-traffic/quader/internal/formats/pypi/names"
	"github.com/guided-traffic/quader/internal/formats/pypi/pep440"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The bounds of an upload's form (R-PYPI-009, R-PYPI-026): the bytes before its first part, a field Quader reads, the field of the
// attestations and the number of attestation objects in it (Q-PYPI-46), and every field besides the content together (the core metadata
// a client repeats and its description, which are read past).
const (
	maxPreamble         = 64 << 10
	maxFieldBytes       = 64 << 10
	maxAttestationBytes = 256 << 10
	maxAttestations     = 8
	maxFormBytes        = 16 << 20
)

// The fields of the form Quader reads; every other one is read past (R-PYPI-009).
const (
	fieldAction   = ":action"
	fieldProtocol = "protocol_version"
	fieldName     = "name"
	fieldVersion  = "version"
	fieldFiletype = "filetype"
	fieldMD5      = "md5_digest"
	fieldSHA256   = "sha256_digest"
	fieldContent  = "content"
	// fieldAttestations is PEP 740's: a JSON array of attestation objects (R-PYPI-026).
	fieldAttestations = "attestations"
)

// The media types of the stored files.
const (
	mediaDistribution = "application/octet-stream"
	mediaMetadata     = "text/plain; charset=utf-8"
	// mediaProvenance is the type of a provenance object, as the integrity API of pypi.org answers it (R-PYPI-027).
	mediaProvenance = "application/vnd.pypi.integrity.v1+json"
)

// form is what is read of an upload's multipart form.
type form struct {
	fields   map[string]string
	filename string
	sp       formats.Spooled
	// attestations is the field of PEP 740 as sent, nil when the form has none.
	attestations []byte
}

func (f *form) get(name string) string { return f.fields[name] }

// incoming is a distribution file read and checked, ready to be decided and committed: what the file name, the metadata and the spool
// say of it.
type incoming struct {
	file dist.File
	meta dist.Metadata
	sp   formats.Spooled
	// filename is the file's name as the client wrote it: a file keeps its own name (R-PYPI-004).
	filename string
	// attestations are the upload's attestation objects as sent (R-PYPI-026), none for an upload without; provenance is the provenance
	// object written of them once the host checked them, nil when it checked nothing (signatures off, Q-SIG-459).
	attestations [][]byte
	provenance   []byte
}

func (in *incoming) project() string { return in.file.Project }
func (in *incoming) version() string { return in.file.Version.Canonical() }
func (in *incoming) path() string    { return FilePath(in.project(), in.filename) }

// handleUpload is POST <repo> (R-PYPI-009): Twine's, uv's and Poetry's upload. The form is read once; its content is streamed into the
// spool, hashed as it goes, and every other field is kept within its bound or read past. What the form and the file say is then checked
// against each other, outside any transaction (the action, the digests, the file name, the metadata), and the upload is decided and
// committed as every upload of the format is (publish). The answer of a stored file, and of the same bytes again, is 200 with the body
// OK, which Twine reads as success.
func (f *Format) handleUpload(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	fm, err := readForm(ctx, rq)
	if err != nil {
		return err
	}
	in, err := f.checkForm(ctx, fm)
	if err != nil {
		return err
	}
	if _, err := f.publish(ctx, rq, in); err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Content-Length", "2")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "OK")
	return nil
}

var _ formats.RawDeployer = (*Format)(nil)

// RawDeploy implements [formats.RawDeployer]: PUT /files/<project>/<pypi repository>/<path> of a file whose name is a wheel's or a
// source distribution's is the format's upload (R-PYPI-011). The file name is the last segment of the path; what the form would say
// comes from the name and the metadata, the digest is the one the spool computes (and the one the client announced in Repr-Digest,
// which the spool checks), and the file is stored at its canonical path whatever path the PUT named.
func (f *Format) RawDeploy(ctx context.Context, rq *formats.Request, declared formats.Digests) (formats.Deployed, error) {
	name := path.Base(rq.Path.Path)
	file, err := dist.Parse(name)
	if rq.Path.Folder || err != nil {
		return formats.Deployed{}, errs.E(errs.Invalid, errs.CodeInvalidFilename,
			"A PyPI repository takes a wheel (.whl) or a source distribution (.tar.gz, .zip) through /files/, named as the packaging "+
				"standards name it; "+quote(name)+" is neither.")
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, rq.Body, formats.IngestOptions{Expect: declared, MediaType: mediaDistribution, Length: rq.ContentLength})
	if err != nil {
		return formats.Deployed{}, ioError(err)
	}
	in, err := f.read(ctx, sp, file, name)
	if err != nil {
		return formats.Deployed{}, err
	}
	created, err := f.publish(ctx, rq, in)
	if err != nil {
		return formats.Deployed{}, err
	}
	return formats.Deployed{Path: in.path(), Created: created}, nil
}

var _ formats.ScreenPublisher = (*Format)(nil)

// ScreenPublish names where an upload on the screen sends a distribution file (R-PYPI-011): relative to the repository's /files/
// address, because the format is a [formats.RawDeployer]; the deploy stores the file at its canonical path whatever path the screen
// appends, and runs every check of the upload. PyPI has no symbol package.
func (f *Format) ScreenPublish() (pkg, symbols string) { return "", "" }

// readForm reads the multipart form of an upload: the content into the spool, the fields Quader reads within maxFieldBytes, every
// other field read past within maxFormBytes together.
func readForm(ctx context.Context, rq *formats.Request) (*form, error) {
	mt, params, err := mime.ParseMediaType(rq.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" || params["boundary"] == "" {
		return nil, malformed("An upload is a multipart/form-data body with a boundary, as Twine, uv and Poetry send it.")
	}
	pre := &limited{r: rq.Body, left: maxPreamble}
	mr := multipart.NewReader(pre, params["boundary"])
	fm := &form{fields: map[string]string{}}
	var rest int64 = maxFormBytes
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if cerr := ctx.Err(); cerr != nil {
				return nil, ioError(cerr)
			}
			return nil, malformed("The multipart body of the upload is malformed: " + err.Error() + ".")
		}
		// The part's own reads go through the parser, whose buffer has read ahead of the limit already; the limit applies to the
		// preamble alone.
		pre.left = -1
		if err := fm.readPart(ctx, rq, part, &rest); err != nil {
			return nil, err
		}
	}
	return fm, nil
}

// readPart reads one part of the form.
func (fm *form) readPart(ctx context.Context, rq *formats.Request, part *multipart.Part, rest *int64) error {
	defer part.Close()
	name := part.FormName()
	switch name {
	case fieldContent:
		if fm.sp != nil {
			return malformed("The upload holds two content parts; it uploads one file.")
		}
		sp, err := rq.Host.Ingest().Spool(ctx, rq, part, formats.IngestOptions{MediaType: mediaDistribution, Length: -1})
		if err != nil {
			return ioError(err)
		}
		fm.sp, fm.filename = sp, part.FileName()
		return nil
	case fieldAttestations:
		if fm.attestations != nil {
			return malformed("The upload holds two fields attestations.")
		}
		b, err := io.ReadAll(io.LimitReader(part, maxAttestationBytes+1))
		if err != nil {
			return readError(ctx, err)
		}
		if len(b) > maxAttestationBytes {
			return errs.E(errs.TooLarge, errs.CodeAttestationsTooLarge, "The field attestations is longer than 256 KiB.")
		}
		fm.attestations = b
		return nil
	case fieldAction, fieldProtocol, fieldName, fieldVersion, fieldFiletype, fieldMD5, fieldSHA256:
		b, err := io.ReadAll(io.LimitReader(part, maxFieldBytes+1))
		if err != nil {
			return readError(ctx, err)
		}
		if len(b) > maxFieldBytes {
			return malformed("The field " + name + " is longer than 64 KiB.")
		}
		if _, seen := fm.fields[name]; !seen {
			fm.fields[name] = string(b)
		}
		return nil
	}
	n, err := io.Copy(io.Discard, io.LimitReader(part, *rest+1))
	if err != nil {
		return readError(ctx, err)
	}
	if *rest -= n; *rest < 0 {
		return errs.E(errs.TooLarge, errs.CodeTooLarge, "The fields of the upload besides its content are larger than 16 MiB.")
	}
	return nil
}

// checkForm checks what the form says (R-PYPI-009): the action and the protocol, the content and its file name, the announced
// digests against the spooled bytes, the name and the version against the file name, and then the file itself (read).
func (f *Format) checkForm(ctx context.Context, fm *form) (*incoming, error) {
	if a := fm.get(fieldAction); a != "file_upload" {
		return nil, malformed("The upload's :action is " + quote(a) + "; Quader takes file_upload only.")
	}
	if p := fm.get(fieldProtocol); p != "1" {
		return nil, malformed("The upload's protocol_version is " + quote(p) + "; Quader speaks version 1.")
	}
	if fm.sp == nil {
		return nil, malformed("The upload holds no content part with the file.")
	}
	if err := checkDigests(fm); err != nil {
		return nil, err
	}
	name, version := fm.get(fieldName), fm.get(fieldVersion)
	if err := names.Check(name); err != nil {
		return nil, errs.E(errs.Invalid, errs.CodeInvalidName, "The form's name "+quote(name)+" is no project name: "+err.Error()+".")
	}
	v, err := pep440.Parse(version)
	if err != nil {
		return nil, errs.E(errs.Invalid, errs.CodeInvalidVersion, "The form's version "+quote(version)+" is no PEP 440 version.")
	}
	file, err := dist.ParseFor(fm.filename, name)
	if err != nil {
		return nil, invalidFilename(fm.filename, err)
	}
	if err := dist.Agree(file, name, v.Canonical(), "the form"); err != nil {
		return nil, err
	}
	switch t := fm.get(fieldFiletype); {
	case t == "bdist_wheel" && file.Kind != dist.Wheel, t == "sdist" && file.Kind != dist.Sdist:
		return nil, errs.E(errs.Invalid, errs.CodeInvalidFilename, "The form's filetype is "+t+", and "+quote(fm.filename)+" is no such file.")
	}
	in, err := f.read(ctx, fm.sp, file, fm.filename)
	if err != nil {
		return nil, err
	}
	if in.attestations, err = splitAttestations(fm.attestations); err != nil {
		return nil, err
	}
	return in, nil
}

// checkDigests compares the digests the form announced with those of the spooled bytes (Q-PYPI-5): sha256_digest in hexadecimal,
// md5_digest in hexadecimal or URL-safe base64 without padding. One at least must be announced; blake2_256_digest is not checked.
func checkDigests(fm *form) error {
	sum, md5 := fm.get(fieldSHA256), fm.get(fieldMD5)
	if sum == "" && md5 == "" {
		return errs.E(errs.Invalid, errs.CodeDigestRequired, "The upload announces neither sha256_digest nor md5_digest.")
	}
	got := fm.sp.Digests()
	if sum != "" && !sameDigest(sum, got.SHA256) {
		return errs.E(errs.Invalid, errs.CodeDigestMismatch, "The sha256_digest "+quote(clip(sum))+" is not the SHA-256 of the bytes received.")
	}
	if md5 != "" && !sameDigest(md5, got.MD5) {
		return errs.E(errs.Invalid, errs.CodeDigestMismatch, "The md5_digest "+quote(clip(md5))+" is not the MD5 of the bytes received.")
	}
	return nil
}

// sameDigest reports whether an announced digest, hexadecimal or URL-safe base64 without padding, is want.
func sameDigest(announced string, want []byte) bool {
	// The length tells the two forms apart: a base64 string of only hexadecimal digits is no hexadecimal digest.
	decode := base64.RawURLEncoding.DecodeString
	if len(announced) == hex.EncodedLen(len(want)) {
		decode = hex.DecodeString
	}
	b, err := decode(announced)
	return err == nil && len(want) > 0 && subtle.ConstantTimeCompare(b, want) == 1
}

// read reads the file's metadata within the format's bounds and checks that it agrees with the file name (R-PYPI-005).
func (f *Format) read(ctx context.Context, sp formats.Spooled, file dist.File, filename string) (*incoming, error) {
	lim := untrusted.DefaultLimits().Tighten(f.Descriptor().Limits)
	m, err := readDistribution(ctx, sp, file, lim)
	if err != nil {
		return nil, ioError(err)
	}
	return &incoming{file: file, meta: m, sp: sp, filename: filename}, nil
}

// readDistribution reads a distribution's metadata under the deadline of the limits.
func readDistribution(ctx context.Context, sp dist.Source, file dist.File, lim untrusted.Limits) (dist.Metadata, error) {
	if lim.Deadline > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, lim.Deadline)
		defer cancel()
	}
	return dist.Read(ctx, sp, file, lim)
}

// publish decides and commits a checked file (R-PYPI-009, R-PYPI-010): deploy on the project and on the file's path (and its core
// metadata's), the ownership of the project, the file name's row (the same bytes again change nothing, other bytes are 409 also after
// a delete), the shadowing check of the project's first version, and the commit of the file with a wheel's core metadata beside it.
// What makes the commit safe runs again in OnCommit under the package's lock. created is false for the same bytes again.
func (f *Format) publish(ctx context.Context, rq *formats.Request, in *incoming) (created bool, err error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return false, err
	}
	target := formats.Target{Package: in.project(), Version: in.version(), Path: in.path(), Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return false, err
	}
	wheel := in.file.Kind == dist.Wheel
	// A companion is a file of its own, decided on its own path (as NuGet's .nuspec, Q-NUGET-121): the core metadata of a wheel and the
	// provenance of attestations.
	var companions []string
	if wheel {
		companions = append(companions, MetadataPath(in.project(), in.filename))
	}
	if len(in.attestations) > 0 {
		companions = append(companions, ProvenancePath(in.project(), in.filename))
	}
	for _, p := range companions {
		t := target
		t.Path = p
		if err := rq.Host.Authorize(ctx, rq, t); err != nil {
			return false, err
		}
	}
	repo := rq.RepoRef()
	live, _, err := rq.Host.Packages().Versions(ctx, repo, in.project())
	if err != nil {
		return false, err
	}
	if err := rq.Host.CheckOwnership(ctx, rq, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
		return false, err
	}
	// The attestations are checked before the name's rule: the same bytes again with a failing attestation are refused too (Q-PYPI-45).
	if err := checkAttestations(ctx, rq, in); err != nil {
		return false, err
	}
	if same, err := nameTaken(ctx, st, nil, repo.ID, in); same || err != nil {
		return false, err
	}
	shadow, skipped, err := shadowCheck(ctx, rq, in.project(), len(live))
	if err != nil {
		return false, err
	}
	up := &upload{in: in, shadowing: shadow, shadowSkipped: skipped, repoKey: rq.Repo.Name.String()}
	c := formats.Commit{
		Path: formats.Path{Path: in.path()}, MediaType: mediaDistribution, Payload: up,
		Inspection: &formats.Inspection{Package: in.project(), Version: in.version(), Properties: properties(in.meta)},
	}
	if wheel {
		meta, err := rq.Host.Ingest().Spool(ctx, rq, bytes.NewReader(in.meta.Raw), formats.IngestOptions{
			MediaType: mediaMetadata, Length: int64(len(in.meta.Raw)),
		})
		if err != nil {
			return false, ioError(err)
		}
		// The companion is no generated item of the platform (storage.md Q-STOR-182): a delete of the wheel's version or project through
		// the items API takes it with the subtree, which a generated item would refuse whole (Q-PYPI-27). Only the format writes it
		// (OnCommit refuses any other write, RawDeploy any other name), and its removal without its wheel is refused (OnItemsRemoved).
		c.Companions = []formats.Companion{{
			Spooled: meta, Path: formats.Path{Path: MetadataPath(in.project(), in.filename)}, MediaType: mediaMetadata, Payload: &companion{},
		}}
	}
	if in.provenance != nil {
		// The provenance is a companion as the core metadata is (R-PYPI-027, Q-PYPI-42), of a wheel and an sdist alike.
		prov, err := rq.Host.Ingest().Spool(ctx, rq, bytes.NewReader(in.provenance), formats.IngestOptions{
			MediaType: mediaProvenance, Length: int64(len(in.provenance)),
		})
		if err != nil {
			return false, ioError(err)
		}
		c.Companions = append(c.Companions, formats.Companion{
			Spooled: prov, Path: formats.Path{Path: ProvenancePath(in.project(), in.filename)}, MediaType: mediaProvenance, Payload: &companion{},
		})
	}
	done, err := rq.Host.Ingest().Commit(ctx, rq, in.sp, c)
	if err != nil {
		return false, commitError(ctx, st, repo.ID, in, err)
	}
	return !done.Identical, nil
}

// nameTaken applies the rule of R-PYPI-010 to the file name before the commit: a name the repository never took passes; the same
// bytes of a live file answer same (nothing changes); other bytes, live or deleted, are 409 pypi_file_exists. The same bytes of a
// deleted file pass: they are stored again.
func nameTaken(ctx context.Context, st Store, tx formats.Tx, repoID int64, in *incoming) (same bool, err error) {
	row, found, err := st.File(ctx, tx, repoID, in.project(), in.filename)
	switch {
	case err != nil || !found:
		return false, err
	case !bytes.Equal(row.SHA256[:], in.sp.Digests().SHA256):
		return false, fileExists(in.filename, row.State)
	}
	return row.State == rows.StateLive, nil
}

func fileExists(filename, state string) error {
	if state == rows.StateLive {
		return errs.E(errs.Conflict, errs.CodePyPIFileExists,
			"The file "+filename+" is stored with other bytes. A file never changes: publish a new version, or a new build number of a wheel.")
	}
	return errs.E(errs.Conflict, errs.CodePyPIFileExists,
		"The file "+filename+" was stored with other bytes and deleted; its name is not taken again. Publish a new version, or a new build number of a wheel.")
}

// commitError decides what a failed commit means: a file name another upload took meanwhile is the rule of R-PYPI-010, not the 403
// the item store gives a path that took other content.
func commitError(ctx context.Context, st Store, repoID int64, in *incoming, err error) error {
	e, ok := errs.As(err)
	if !ok || e.Kind != errs.Forbidden || e.Code != errs.CodeForbidden {
		return err
	}
	if _, terr := nameTaken(ctx, st, nil, repoID, in); terr != nil {
		return terr
	}
	return err
}

// shadowCheck is the shadowing check of a project's first version (R-REPO-048). It runs with no transaction open. skipped says that
// the repository held a live version, so nothing was asked: the commit must not find the upload to be the first one then.
func shadowCheck(ctx context.Context, rq *formats.Request, project string, live int) (found shadowing, skipped bool, err error) {
	if live > 0 {
		return shadowing{}, true, nil
	}
	out, err := rq.Host.Resolver().ShadowCheck(ctx, rq, project)
	if err != nil {
		return shadowing{}, false, err
	}
	if !out.Proceed {
		if out.Refusal != nil {
			return shadowing{}, false, out.Refusal
		}
		return shadowing{}, false, errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
			"Whether the project is served by a remote repository could not be determined; try again.", errs.WithRetryAfter(out.RetryAfter))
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

// properties are the read-only properties of a distribution file (R-PYPI-005): the display name, the version and the summary, so the
// property search and the package search find it.
func properties(m dist.Metadata) map[string]string {
	p := map[string]string{"pypi.name": m.Name, "pypi.version": m.Version.String()}
	if m.Summary != "" {
		p["pypi.summary"] = m.Summary
	}
	return p
}

func invalidFilename(filename string, err error) error {
	if errors.Is(err, dist.ErrOtherProject) {
		return errs.E(errs.Invalid, errs.CodeInvalidFilename, "The file "+quote(filename)+" is no file of the project the form names.")
	}
	return errs.E(errs.Invalid, errs.CodeInvalidFilename, upperFirst(err.Error())+".")
}

func malformed(detail string) error { return errs.E(errs.Invalid, errs.CodeInvalid, detail) }

// readError classifies a failed read of a form's field: a cancelled request is a failure to retry, anything else a malformed body.
func readError(ctx context.Context, err error) error {
	if cerr := ctx.Err(); cerr != nil {
		return ioError(cerr)
	}
	return malformed("The multipart body of the upload is malformed: " + err.Error() + ".")
}

// ioError classifies what a read or a pass over the body returned that is not a refusal of the file: a cancelled or expired request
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
	if l.left >= 0 {
		l.left -= int64(n)
	}
	return n, err
}
