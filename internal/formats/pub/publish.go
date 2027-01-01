package pub

import (
	"cmp"
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/archive"
	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
)

// The three requests of dart pub publish (R-PUB-009, Q-PUB-8): versions/new names the upload's address, the upload reads, checks and
// commits the archive in one request, and the finalize confirms the version the upload's Location names.

// The bounds of an upload's form (R-PUB-009): what precedes the first part, the parts besides the archive, and the form's frame beyond
// pub's bound of an archive, above which a declared length is refused before a byte is read.
const (
	maxPreamble   = 64 << 10
	maxOtherParts = 1 << 20
	maxFormFrame  = maxOtherParts + maxPreamble
)

// partFile is the part of the upload's form that holds the archive, as dart pub publish names it.
const partFile = "file"

// tombstoneKeeps is how long the tombstone of a deleted version holds its SHA-256 against other bytes (R-PUB-010, Q-PUB-9).
const tombstoneKeeps = 90 * 24 * time.Hour

// incoming is an archive read, ready to be decided and committed.
type incoming struct {
	// a is the archive read; its pubspec's Version is the recorded form (recorded).
	a archive.Archive
	// v is the version parsed from the pubspec's spelling, which its String keeps for a refusal's sentence.
	v pubver.Version
	// fold keeps one spelling per name (names.Fold); path is the archive's, packages/<name>/versions/<version>.tar.gz.
	fold, path string
	sp         formats.Spooled
}

func (in *incoming) name() string    { return in.a.Pubspec.Name }
func (in *incoming) version() string { return in.a.Pubspec.Version }

// handleNew is GET api/packages/versions/new (R-PUB-009): the address the client sends its archive to, with no fields of its own, as a
// document with its ETag. The coarse check decided deploy on the repository; a virtual repository names its own address and needs a
// deploy target (R-PUB-019).
func (f *Format) handleNew(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if negotiated(w, rq) {
		return nil
	}
	if _, err := writeTarget(ctx, rq); err != nil {
		return err
	}
	body := append(append([]byte(`{"url":`), jsonString(rq.Host.Links(rq).Path(pathUpload))...), `,"fields":{}}`...)
	return writeDoc(w, rq, body, false)
}

// handleUpload is POST api/packages/versions/upload (R-PUB-009): the archive of the form's part file spooled while the request streams,
// read, checked and committed. 204 with the finalize's Location for a stored version and for a repeat of the same bytes (R-PUB-010); the
// version is in the listing when the answer is sent. An upload to a virtual repository is stored in its deploy target and answered with
// the virtual's address (R-PUB-019). A refusal is the XML the client prints (WriteError).
func (f *Format) handleUpload(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	to, err := writeTarget(ctx, rq)
	if err != nil {
		return err
	}
	in, err := f.readUpload(ctx, to)
	if err != nil {
		return err
	}
	if _, err := f.publish(ctx, to, in); err != nil {
		return err
	}
	w.Header().Set("Location", rq.Host.Links(rq).Path(finalizePath(in.name(), in.version())))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// handleFinalize is GET api/packages/versions/finalize/<name>/<version> (R-PUB-009): 200 with the sentence the client prints when the
// version is published and the caller may publish and read it, else 404 with the JSON body. Through a virtual repository the version is its
// deploy target's, and the sentence names the repository the client published to.
func (f *Format) handleFinalize(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if negotiated(w, rq) {
		return nil
	}
	to, err := writeTarget(ctx, rq)
	if err != nil {
		return err
	}
	name, v := rq.Params.Get(paramName), rq.Params.Get(paramVersion)
	p := archivePath(name, v)
	target := formats.Target{Package: name, Version: v, Path: p, Actions: []formats.Action{formats.ActionDeploy, formats.ActionRead}}
	if err := to.Host.Authorize(ctx, to, target); err != nil {
		return err
	}
	it, found, err := to.Host.Items().Stat(ctx, to.RepoRef(), formats.Path{Path: p})
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return notFound("version " + v + " of " + name)
	}
	body := append(append([]byte(`{"success":{"message":`), jsonString(name+" "+v+" is published in "+rq.Repo.Name.String()+".")...), "}}"...)
	return writeDoc(w, rq, body, false)
}

// readUpload spools the archive of the form's part file and reads it; every other part is read past within a bound. A declared length
// beyond an archive of 100 MiB and the form's frame is 413 before a byte is read, an archive beyond 100 MiB 413 where the stream crosses
// it.
func (f *Format) readUpload(ctx context.Context, rq *formats.Request) (*incoming, error) {
	mt, params, err := mime.ParseMediaType(rq.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" || params["boundary"] == "" {
		return nil, invalidUpload("An upload is the multipart/form-data form dart pub publish sends, with the package archive in the part " +
			partFile + ".")
	}
	if rq.ContentLength > archive.MaxArchiveBytes+maxFormFrame {
		return nil, tooLarge()
	}
	body, err := rq.Host.Ingest().Bound(ctx, rq, rq.Body, rq.ContentLength)
	if err != nil {
		return nil, err
	}
	pre := &limited{r: body, left: maxPreamble}
	mr := multipart.NewReader(pre, params["boundary"])
	var sp formats.Spooled
	rest := int64(maxOtherParts)
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, formError(ctx, cmp.Or(pre.failed, err))
		}
		// The parts' own reads go through the parser, whose buffer has read ahead of the limit already; the limit is the preamble's.
		pre.left = -1
		switch part.FormName() {
		case partFile:
			if sp != nil {
				err = invalidUpload("The upload holds two parts " + partFile + "; it publishes one package archive.")
				break
			}
			sp, err = rq.Host.Ingest().Spool(ctx, rq, &capped{r: part, left: archive.MaxArchiveBytes},
				formats.IngestOptions{MediaType: mediaArchive, Length: -1})
		default:
			err = discard(part, &rest)
		}
		_ = part.Close()
		if err != nil {
			return nil, ioError(err)
		}
	}
	if sp == nil {
		return nil, invalidUpload("The upload holds no part " + partFile + " with the package archive.")
	}
	return f.read(ctx, sp)
}

// formError is the answer of a form the parser refuses: the end of the request passes through, a refusal of the bound too, anything else
// is the client's.
func formError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ioError(ctx.Err())
	}
	if _, ok := errs.As(err); ok {
		return err
	}
	return invalidUpload("The multipart/form-data upload does not read: " + err.Error() + ".")
}

// read reads a spooled archive (R-PUB-004) and checks the identity its pubspec names (R-PUB-003): the version the upload stores is named by
// its pubspec, whatever the client named the file, in its canonical form (Q-PUB-61). Every write into a local passes here: the upload, the
// deploy by path and a virtual's deploy target.
func (f *Format) read(ctx context.Context, sp formats.Spooled) (*incoming, error) {
	r, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	a, err := archive.Read(ctx, r, f.limits())
	if err != nil {
		return nil, ioError(err)
	}
	v, err := recorded(&a.Pubspec)
	if err != nil {
		return nil, err
	}
	return &incoming{a: a, v: v, fold: names.Fold(a.Pubspec.Name), path: archivePath(a.Pubspec.Name, a.Pubspec.Version), sp: sp}, nil
}

// publish checks and stores a read archive (R-PUB-009, R-PUB-010), in the order of R-PUB-009: deploy on the archive's path with the name as
// the package (403); the name's spelling and the version once (409, or a repeat of the same bytes); the claims and the shadowing check of
// the package's first version (403); the commit, with the quota and the malware gate. What makes the commit safe runs again in OnCommit.
// created is false for a repeat of the same bytes (R-PUB-011's deploy answers it as no change).
func (f *Format) publish(ctx context.Context, rq *formats.Request, in *incoming) (created bool, _ error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return false, err
	}
	target := formats.Target{Package: in.name(), Version: in.version(), Path: in.path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return false, err
	}
	repo := rq.RepoRef()
	check := func() (bool, []formats.VersionRow, error) {
		live, _, err := rq.Host.Packages().Versions(ctx, repo, in.name())
		if err != nil {
			return false, nil, err
		}
		repeat, err := admissible(ctx, st, nil, repo, in, live, time.Now())
		return repeat, live, err
	}
	repeat, live, err := check()
	if err != nil || repeat {
		return false, err
	}
	if err := rq.Host.CheckOwnership(ctx, rq, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
		return false, err
	}
	shadow, skipped, err := shadowCheck(ctx, rq, in.name(), formats.OwnVersions(live))
	if err != nil {
		return false, err
	}
	c := formats.Commit{
		Path: formats.Path{Path: in.path}, MediaType: mediaArchive,
		Payload:    &upload{in: in, shadowing: shadow, shadowSkipped: skipped, repoKey: rq.Repo.Name.String()},
		Inspection: &formats.Inspection{Package: in.name(), Version: in.version(), Properties: properties(in.a.Pubspec)},
	}
	if _, err := rq.Host.Ingest().Commit(ctx, rq, in.sp, c); err != nil {
		// A version another publish stored meanwhile is the rule of R-PUB-010, not the 403 the item store gives a path that holds other
		// content; the same bytes are a repeat.
		if repeat, _, terr := check(); terr != nil || repeat {
			return false, terr
		}
		return false, err
	}
	return true, nil
}

// admissible applies R-PUB-003 and R-PUB-010 to a read archive before a publish stores it, as of now; live are the package's live
// versions as the platform holds them. A name the repository holds in another spelling is 409 pub_name_taken. Of the rows of the same
// version: a live one with the same bytes is a repeat; a live one with other bytes and one in the trash are 409 pub_version_exists, and so
// is a tombstone younger than 90 days of other bytes. A row the format still holds live of a version the platform no longer holds (its
// archive was removed without the format's delete) counts as a tombstone of unknown age. A version written otherwise but equal in pub's
// order to one the repository holds live or in the trash is 409 too, with the sentence of the spelling it came in.
func admissible(ctx context.Context, st Store, tx formats.Tx, repo formats.RepoRef, in *incoming, live []formats.VersionRow, now time.Time) (repeat bool, err error) {
	p, found, err := st.Package(ctx, tx, repo.ID, in.fold)
	switch {
	case err != nil:
		return false, err
	case !found:
		return false, nil
	case p.Name != in.name():
		return false, nameTaken(in.name(), p.Name, repo.Name)
	}
	vs, err := st.Versions(ctx, tx, repo.ID, in.fold)
	if err != nil {
		return false, err
	}
	held := make(map[string]bool, len(live))
	for _, v := range live {
		held[v.Version] = true
	}
	canonical := in.v.Canonical()
	for _, r := range vs {
		if r.Canonical != canonical {
			continue
		}
		// One row per canonical version: the rows' key.
		same := r.SHA256 == in.a.SHA256 && r.Version == in.version()
		taken := func() error {
			sent := in.v.String()
			if sent == r.Version {
				// A row a copy brought in another spelling than the canonical one (H-5018) is not the version this publish records.
				sent = in.version()
			}
			if sent != r.Version {
				return versionEqual(in.name(), sent, r.Version, repo.Name)
			}
			return versionExists(in.name(), r.Version, repo.Name)
		}
		switch {
		case r.State == rows.StateTrashed:
			return false, versionTrashed(in.name(), r.Version, repo.Name)
		case r.State == rows.StateLive && held[r.Version]:
			if same {
				return true, nil
			}
			return false, taken()
		case same:
			// A tombstone, or a row whose archive went without the format's delete: the same bytes may return.
		case r.State == rows.StateLive || now.Sub(r.RemovedAt) < tombstoneKeeps:
			return false, taken()
		}
	}
	return false, nil
}

// shadowCheck is the shadowing check of a package's first version (R-REPO-048). It runs with no transaction open. skipped says that the
// repository held a live version, so nothing was asked: the commit must not find the publish to be the first one then.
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
			"Whether the package is served by a remote repository could not be determined; try again.", errs.WithRetryAfter(out.RetryAfter))
	}
	s := shadowing{undetermined: out.Undetermined}
	for _, x := range out.Shadowed {
		s.shadowed = append(s.shadowed, rows.ShadowPair{Virtual: x.Virtual, Remote: x.Remote})
	}
	return s, false, nil
}

// shadowing is what the shadowing check found of a first version, for the audit event of the commit.
type shadowing struct {
	undetermined bool
	shadowed     []rows.ShadowPair
}

// tooLarge is the 413 of an archive beyond pub's bound of a package (R-PUB-004).
func tooLarge() error {
	return errs.E(errs.TooLarge, errs.CodeTooLarge, "The package archive is larger than "+strconv.Itoa(archive.MaxArchiveBytes>>20)+
		" MiB, pub's bound of a package.", errs.WithCause(archive.ErrTooLarge))
}

// capped reads at most left bytes of an archive and fails the read that crosses it with the 413 of tooLarge.
type capped struct {
	r    io.Reader
	left int64
}

func (c *capped) Read(p []byte) (int, error) {
	if c.left < 0 {
		return 0, tooLarge()
	}
	if int64(len(p)) > c.left+1 {
		p = p[:c.left+1]
	}
	n, err := c.r.Read(p)
	if c.left -= int64(n); c.left < 0 {
		return 0, tooLarge()
	}
	return n, err
}

// limited reads at most left bytes, the preamble of a form; a negative left reads without a bound.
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

// discard reads a part the upload does not take past, within what the form may hold beside its archive.
func discard(part io.Reader, rest *int64) error {
	n, err := io.Copy(io.Discard, io.LimitReader(part, *rest+1))
	if *rest -= n; err == nil && *rest < 0 {
		err = errs.E(errs.TooLarge, errs.CodeTooLarge, "The parts of the upload besides the package archive are larger than 1 MiB.")
	}
	return err
}
