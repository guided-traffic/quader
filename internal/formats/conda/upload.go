package conda

import (
	"bytes"
	"context"
	"net/http"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// MediaType is the media type a package file is stored and served with: CEP-26 names none for either kind of file.
const MediaType = "application/octet-stream"

// upload travels from the publish through the item store to OnCommit as the payload of the commit.
type upload struct {
	cp condaPath
	reading
	repoKey       string
	shadowing     shadowing
	shadowSkipped bool
}

// outcome is what a publish did: stored the file, or found the same bytes stored (Q-CONDA-6).
type outcome struct {
	cp     condaPath
	repeat bool
}

// handlePut is PUT <repo>/<subdir>/<file> with the file as the body (R-CONDA-008): 201 with no body, 200 for the same bytes again
// (Q-CONDA-6).
func (f *Format) handlePut(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	o, err := f.publish(ctx, rq, formats.Digests{})
	if err != nil {
		return err
	}
	if o.repeat {
		w.WriteHeader(http.StatusOK)
		return nil
	}
	w.WriteHeader(http.StatusCreated)
	return nil
}

var _ formats.RawDeployer = (*Format)(nil)

// RawDeploy implements [formats.RawDeployer]: PUT /files/<project>/<conda repository>/<subdir>/<file> is the format's publish
// (R-CONDA-008), with every check of the route's. Any other path answers 400 invalid_path.
func (f *Format) RawDeploy(ctx context.Context, rq *formats.Request, declared formats.Digests) (formats.Deployed, error) {
	o, err := f.publish(ctx, rq, declared)
	if err != nil {
		return formats.Deployed{}, err
	}
	return formats.Deployed{Path: o.cp.path(), Created: !o.repeat}, nil
}

var _ formats.ScreenPublisher = (*Format)(nil)

// ScreenPublish names where an upload on the screen sends a file (R-CONDA-008): relative to the repository's /files/ address, because
// the format is a [formats.RawDeployer]; the screen appends `<subdir>/<file>`, and the deploy runs every check of the publish. Conda has
// no symbol package.
func (f *Format) ScreenPublish() (pkg, symbols string) { return "", "" }

// publish checks and stores a package file (R-CONDA-008): the path and deploy on its name before the body is read; then the file, read
// and held to its path (R-CONDA-004, 400 conda_invalid_package); the path once (Q-CONDA-6); the ownership and the shadowing check of a
// name's first version; and the commit. What makes the commit safe runs again in OnCommit.
func (f *Format) publish(ctx context.Context, rq *formats.Request, declared formats.Digests) (outcome, error) {
	cp, ok := parsePath(rq.Path.Path)
	if rq.Path.Folder || !ok || cp.kind != kindFile {
		return outcome{}, errs.E(errs.Invalid, errs.CodeInvalidPath,
			"A Conda repository takes a package file at <subdir>/<name>-<version>-<build>.conda or .tar.bz2.")
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return outcome{}, err
	}
	name, v := cp.file.Name, cp.file.Version
	target := formats.Target{Package: name, Version: v, Path: cp.path(), Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return outcome{}, err
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, rq.Body, formats.IngestOptions{Expect: declared, MediaType: MediaType, Length: rq.ContentLength})
	if err != nil {
		return outcome{}, ioError(err)
	}
	up, err := f.readUpload(ctx, sp, cp)
	if err != nil {
		return outcome{}, err
	}
	rec := up.record
	// The file is the one its path names (condapkg's Check), so deploy on its name was decided above.
	o := outcome{cp: cp}
	repo := rq.RepoRef()
	if o.repeat, err = admit(ctx, st, nil, repo.ID, cp, rec.SHA256); err != nil || o.repeat {
		return o, err
	}
	live, _, err := rq.Host.Packages().Versions(ctx, repo, name)
	if err != nil {
		return outcome{}, err
	}
	if err := rq.Host.CheckOwnership(ctx, rq, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
		return outcome{}, err
	}
	shadow, skipped, err := shadowCheck(ctx, rq, name, formats.OwnVersions(live))
	if err != nil {
		return outcome{}, err
	}
	up.repoKey, up.shadowing, up.shadowSkipped = rq.Repo.Name.String(), shadow, skipped
	c := formats.Commit{
		Path: formats.Path{Path: cp.path()}, MediaType: MediaType, CreateOnly: true, Payload: up,
		Inspection: &formats.Inspection{Package: name, Version: v, Properties: rec.Properties()},
	}
	release, err := chargeShard(ctx, st, repo.ID, cp, rec)
	if err != nil {
		return outcome{}, err
	}
	defer release()
	done, err := rq.Host.Ingest().Commit(ctx, rq, sp, c)
	if err != nil {
		// A file another publish stored meanwhile is the rule of Q-CONDA-6, not the refusal the item store gives a path that holds
		// other content; the same bytes are a repeat.
		repeat, terr := admit(ctx, st, nil, repo.ID, cp, rec.SHA256)
		switch {
		case terr != nil:
			return outcome{}, terr
		case repeat:
			o.repeat = true
			return o, nil
		}
		return outcome{}, err
	}
	o.repeat = done.Identical
	return o, nil
}

// chargeShard charges what the commit of rec holds of its name's records to the replica's memory guard (Q-CONDA-20050): here, before the
// commit's transaction, which must not wait for memory while it holds a connection and the repository's lock.
func chargeShard(ctx context.Context, st Store, repoID int64, cp condaPath, rec condapkg.Record) (release func(), err error) {
	files, size, err := st.NameSize(ctx, nil, repoID, cp.subdir, cp.file.Name)
	if err != nil {
		return nil, err
	}
	return workmem.Charge(ctx, shardCharge(files+1, size+int64(len(rec.JSON()))))
}

// readUpload is read for an upload, whose record joins the channel's indexes as the file holds it: its depth and its members' contents are
// checked too (R-CONDA-005, Q-CONDA-60790, Q-CONDA-109740).
func (f *Format) readUpload(ctx context.Context, sp formats.Spooled, cp condaPath) (*upload, error) {
	rd, err := f.read(ctx, sp, cp)
	if err == nil {
		err = condapkg.CheckStored(rd.record.JSON())
	}
	if err != nil {
		return nil, err
	}
	return &upload{cp: cp, reading: rd}, nil
}

// reading is what a commit stores of a package file it read.
type reading struct {
	record  condapkg.Record
	about   condapkg.About
	scripts linkScripts
}

// read reads the spooled file within the format's bounds and makes its record from the digests of the stored bytes (R-CONDA-004,
// R-CONDA-005), the facts of its about.json the screens show (R-CONDA-022) and the names of its link scripts (R-CONDA-11570). A file Quader does not read, or whose index.json
// contradicts the path, is 400 conda_invalid_package.
func (f *Format) read(ctx context.Context, sp formats.Spooled, cp condaPath) (reading, error) {
	lim := untrusted.DefaultLimits().Tighten(f.Descriptor().Limits)
	p, err := condapkg.Read(ctx, sp, cp.file, cp.subdir, lim)
	if err != nil {
		return reading{}, err
	}
	d := condapkg.Digests{Size: sp.Size()}
	ds := sp.Digests()
	copy(d.MD5[:], ds.MD5)
	copy(d.SHA256[:], ds.SHA256)
	rec, err := p.NewRecord(d)
	return reading{record: rec, about: condapkg.ParseAbout(p.About), scripts: linkScripts{paths: p.LinkScripts, read: p.LinkScriptsRead}}, err
}

// admit applies Q-CONDA-6 to a path: a path the repository holds no record of passes; the same bytes live again are a repeat; other
// bytes, and a file in the trash, are 409 conda_file_exists.
func admit(ctx context.Context, st Store, tx formats.Tx, repoID int64, cp condaPath, sum [32]byte) (repeat bool, err error) {
	row, found, err := st.Record(ctx, tx, repoID, cp.subdir, cp.file.String())
	switch {
	case err != nil || !found:
		return false, err
	case row.State == rows.StateTrashed:
		return false, fileTrashed(cp.path())
	case bytes.Equal(row.SHA256[:], sum[:]):
		return true, nil
	}
	return false, fileExists(cp.path())
}

// shadowing is what the shadowing check found of a name's first version, for the audit event of the commit.
type shadowing struct {
	undetermined bool
	shadowed     []rows.ShadowPair
}

// shadowCheck is the shadowing check of a name's first own version (R-REPO-048, R-CONDA-017), whatever copies of an upstream's
// versions the repository holds of it ([formats.OwnVersions]). It runs with no transaction open. skipped says that the repository held a
// live version of its own, so nothing was asked: the commit must not find the publish to be the first one then.
func shadowCheck(ctx context.Context, rq *formats.Request, name string, own int) (found shadowing, skipped bool, err error) {
	if own > 0 {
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
			"Whether a remote repository serves the package name could not be determined; try again.", errs.WithRetryAfter(out.RetryAfter))
	}
	s := shadowing{undetermined: out.Undetermined}
	for _, x := range out.Shadowed {
		s.shadowed = append(s.shadowed, rows.ShadowPair{Virtual: x.Virtual, Remote: x.Remote})
	}
	return s, false, nil
}

// retryLater is the 503 of a publish whose name lost its last version while it ran: the shadowing check was not asked.
func retryLater(name string) error {
	return errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
		name+" lost its last version while this upload ran; try again.", errs.WithRetryAfter(time.Second))
}
