package composer

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/archive"
	"github.com/guided-traffic/quader/internal/formats/composer/entry"
	"github.com/guided-traffic/quader/internal/formats/composer/minify"
	"github.com/guided-traffic/quader/internal/formats/composer/names"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// archived is an archive read and checked, ready to be decided and committed (R-COMPOSER-009, R-COMPOSER-010).
type archived struct {
	name, version, normalized string
	// entry is the JSON object of the members of composer.json the version's entry keeps, without name and with time in UTC.
	entry  []byte
	readme rows.Readme
	sp     formats.Spooled
	sha1   [20]byte
	sha256 [32]byte
}

// outcome is what an upload did: stored the version, or found it stored with the same bytes (R-COMPOSER-011).
type outcome struct {
	name, version string
	dist          dist
	repeat        bool
}

// uploaded is the body of an upload's answer (R-COMPOSER-009): the version and its dist entry.
type uploaded struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Dist    dist   `json:"dist"`
}

// handlePut is PUT <repo>/<name>/<version>.zip (R-COMPOSER-009): the archive as the body. 201 with the version and its dist for a stored
// version, 200 with the stored version's for the same bytes again (R-COMPOSER-011). An upload to a virtual repository is an upload to its
// deploy target, and its dist names the virtual's address of the version (R-COMPOSER-020).
func (f *Format) handlePut(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	trq, err := writeTarget(ctx, rq)
	if err != nil {
		return err
	}
	o, err := f.upload(ctx, trq, rq.Params.Get(paramName), rq.Params.Get(paramVersion), rq.Body, rq.ContentLength, formats.Digests{},
		rq.Host.Links(rq).Repository())
	if err != nil {
		return err
	}
	body, err := json.Marshal(uploaded{Name: o.name, Version: o.version, Dist: o.dist})
	if err != nil {
		return err
	}
	status := http.StatusCreated
	if o.repeat {
		status = http.StatusOK
	}
	h := w.Header()
	h.Set("Content-Type", mediaJSON)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	_, _ = w.Write(body)
	return nil
}

var _ formats.RawDeployer = (*Format)(nil)

// RawDeploy implements [formats.RawDeployer]: PUT /files/<project>/<composer repository>/<name>/<version>.zip is the format's upload
// (R-COMPOSER-009). Any other path answers 422 content_refused naming the path the archive belongs at: the path of the name and the
// version its composer.json names, in the detail and in the problem's canonicalPath, else the form of that path.
func (f *Format) RawDeploy(ctx context.Context, rq *formats.Request, declared formats.Digests) (formats.Deployed, error) {
	name, v, ok := parseArchivePath(rq.Path.Path)
	if rq.Path.Folder || !ok {
		return formats.Deployed{}, f.misplaced(ctx, rq, declared)
	}
	o, err := f.upload(ctx, rq, name, v, rq.Body, rq.ContentLength, declared, rq.Host.Links(rq).Repository())
	if err != nil {
		return formats.Deployed{}, err
	}
	return formats.Deployed{Path: archivePath(o.name, o.version), Created: !o.repeat}, nil
}

var _ formats.ScreenPublisher = (*Format)(nil)

// ScreenPublish names where an upload on the screen sends an archive (R-COMPOSER-009): relative to the repository's /files/ address,
// because the format is a [formats.RawDeployer]; the screen appends the path of the name and the version, follows a refusal's
// canonicalPath once, and the deploy runs every check of the upload. Composer has no symbol package.
func (f *Format) ScreenPublish() (pkg, symbols string) { return "", "" }

// misplaced is the 422 of a deploy through /files/ to a path that is no archive's: it names the path of the name and the version the
// archive's composer.json names, when it names both, else the form of the path.
func (f *Format) misplaced(ctx context.Context, rq *formats.Request, declared formats.Digests) error {
	const form = "A Composer repository takes an archive through /files/ at <vendor>/<package>/<version>.zip."
	if rq.Path.Folder {
		return errs.E(errs.Unprocessable, errs.CodeContentRefused, form)
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, rq.Body, formats.IngestOptions{Expect: declared, MediaType: mediaZip, Length: rq.ContentLength})
	if err != nil {
		return err
	}
	lim := f.limits()
	ctx, cancel := lim.Context(ctx)
	defer cancel()
	ra, err := sp.ReaderAt()
	if err != nil {
		return err
	}
	data, _, err := archive.ComposerJSON(ctx, ra, sp.Size(), lim)
	if untrusted.NoRoom(err) {
		return err // it says nothing of the archive
	}
	if err != nil {
		return errs.E(errs.Unprocessable, errs.CodeContentRefused, form)
	}
	e, err := entry.Read(data, lim)
	if err != nil || e.Version == "" || names.Valid(e.Name) != nil {
		return errs.E(errs.Unprocessable, errs.CodeContentRefused, form+" The archive's composer.json names no version: deploy it there.")
	}
	p := archivePath(e.Name, e.Version)
	return errs.E(errs.Unprocessable, errs.CodeContentRefused, "The archive of "+e.Name+" "+e.Version+" belongs at "+p+"; deploy it there.",
		errs.WithExtension("canonicalPath", p))
}

// checkPath applies the rules of an upload's path before its body is read (R-COMPOSER-009): the name of R-COMPOSER-003, a version that
// normalizes, and no dev version (Q-COMPOSER-13). It returns the normalized version.
func checkPath(name, v string) (string, error) {
	if err := names.Valid(name); err != nil {
		return "", err
	}
	normalized, err := semver.Normalize(v)
	if err != nil {
		return "", err
	}
	if semver.ParseStability(v) == semver.Dev {
		return "", errs.E(errs.Unprocessable, errs.CodeComposerInvalidVersion,
			"A local repository holds tagged versions only, and "+v+" is a dev version: a dev branch's content changes while its version "+
				"stays. Upload a tagged version, or install the branch from its version-control repository.")
	}
	return normalized, nil
}

// readArchive reads the archive of name and version v in sp within the format's bounds (R-COMPOSER-010): its composer.json, checked by
// Composer's loader, must name the package and, where it names a version, one that normalizes as the path's (R-COMPOSER-009); and its README
// (R-COMPOSER-025).
func readArchive(ctx context.Context, sp formats.Spooled, name, v string, lim untrusted.Limits) (*archived, error) {
	normalized, err := checkPath(name, v)
	if err != nil {
		return nil, err
	}
	ctx, cancel := lim.Context(ctx)
	defer cancel()
	ra, err := sp.ReaderAt()
	if err != nil {
		return nil, err
	}
	data, _, err := archive.ComposerJSON(ctx, ra, sp.Size(), lim)
	if err != nil {
		return nil, err
	}
	e, err := entry.Read(data, lim)
	if err != nil {
		return nil, err
	}
	if e.Name != name {
		return nil, errs.E(errs.Unprocessable, errs.CodeComposerArchiveMismatch,
			"The archive's composer.json names the package "+e.Name+", and it is uploaded as "+name+": upload it at "+e.Name+"'s path.")
	}
	if e.Version != "" {
		if n, err := semver.Normalize(e.Version); err != nil || n != normalized {
			return nil, errs.E(errs.Unprocessable, errs.CodeComposerArchiveMismatch,
				"The archive's composer.json names the version "+e.Version+", and it is uploaded as "+v+": upload it at its own version.")
		}
	}
	kept, err := keptMembers(e.Members)
	if err != nil {
		return nil, err
	}
	readme, err := readReadme(ctx, ra, sp.Size(), lim, data)
	if err != nil {
		return nil, err
	}
	a := &archived{name: name, version: v, normalized: normalized, entry: kept, readme: readme, sp: sp}
	d := sp.Digests()
	copy(a.sha1[:], d.SHA1)
	copy(a.sha256[:], d.SHA256)
	return a, nil
}

// entryRoom is what a document adds to the members an upload keeps, at most (entryOf): the name, the version's two spellings, two times, the
// package named in an abandoned one's place, and the dist with the archive's address.
const entryRoom = 4 << 10

// maxReadmeFile bounds the README's name a version keeps: a longer one is not kept.
const maxReadmeFile = 256

// readReadme reads the README a version keeps for its page out of the archive in ra, size bytes long (R-COMPOSER-025): the file the
// archive's composer.json names, else README.md beside it; zero for none and for a blank one.
func readReadme(ctx context.Context, ra io.ReaderAt, size int64, lim untrusted.Limits, composerJSON []byte) (rows.Readme, error) {
	r, found, err := archive.ReadReadme(ctx, ra, size, lim, entry.ReadFacts(composerJSON).Readme)
	if err != nil || !found || len(bytes.TrimSpace(r.Text)) == 0 {
		return rows.Readme{}, err
	}
	out := rows.Readme{Text: r.Text}
	if r.File = storedtext.Clean(r.File); len(r.File) <= maxReadmeFile {
		out.File = r.File
	}
	return out, nil
}

// keptMembers is the stored form of an entry's members (Q-COMPOSER-15): every member but name, which the row holds, and time rewritten
// in UTC, as RFC 3339 to the second (R-COMPOSER-005). An entry that leaves a document no room below the most a remote reads of one is
// refused (R-COMPOSER-010).
func keptMembers(ms minify.Entry) ([]byte, error) {
	out := make(minify.Entry, 0, len(ms))
	for _, m := range ms {
		switch m.Key {
		case "name":
			continue
		case "time":
			var s string
			if err := json.Unmarshal(m.Value, &s); err != nil {
				return nil, err
			}
			t, ok := entry.Time(s)
			if !ok {
				return nil, errs.E(errs.Unprocessable, errs.CodeComposerInvalidArchive, "The archive's composer.json is refused: time : invalid value ("+s+").")
			}
			b, err := json.Marshal(timeText(t))
			if err != nil {
				return nil, err
			}
			m.Value = b
		}
		out = append(out, m)
	}
	if len(out) == 0 {
		return []byte("{}"), nil
	}
	kept := out.AppendJSON(nil)
	if len(kept) > maxEntryBytes-entryRoom {
		return nil, errs.E(errs.Unprocessable, errs.CodeComposerInvalidArchive,
			"The archive's composer.json is refused: its entry in the package's document would not stay "+strconv.Itoa(entryRoom>>10)+" KiB below "+
				strconv.Itoa(maxEntryBytes>>20)+" MiB. The characters <, > and & take six bytes each there.")
	}
	return kept, nil
}

// upload checks and stores a version (R-COMPOSER-009, R-COMPOSER-011): the name and the version of the path, deploy on the archive and the
// ownership of the package before the body is read; then the archive and its composer.json (R-COMPOSER-010), the version once, the bound
// of a package's versions, the shadowing check of the package's first version, and the commit of the archive. What makes the commit safe
// runs again in OnCommit. base is the address the answer's dist names: the repository the client addressed.
func (f *Format) upload(ctx context.Context, rq *formats.Request, name, v string, body io.Reader, length int64, declared formats.Digests,
	base string,
) (outcome, error) {
	if _, err := checkPath(name, v); err != nil {
		return outcome{}, err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return outcome{}, err
	}
	path := archivePath(name, v)
	target := formats.Target{Package: name, Version: v, Path: path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return outcome{}, err
	}
	repo := rq.RepoRef()
	live, _, err := rq.Host.Packages().Versions(ctx, repo, name)
	if err != nil {
		return outcome{}, err
	}
	if err := rq.Host.CheckOwnership(ctx, rq, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
		return outcome{}, err
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, body, formats.IngestOptions{Expect: declared, MediaType: mediaZip, Length: length})
	if err != nil {
		return outcome{}, err
	}
	a, err := readArchive(ctx, sp, name, v, f.limits())
	if err != nil {
		return outcome{}, err
	}
	o := outcome{name: name, version: v, dist: localDist(base, name, v, a.sha1)}
	if repeat, row, err := a.admit(ctx, st, nil, repo.ID); err != nil || repeat {
		return repeated(o, row, base), err
	}
	if len(live) >= MaxVersions {
		return outcome{}, tooManyVersions(name)
	}
	shadow, skipped, err := shadowCheck(ctx, rq, name, formats.OwnVersions(live))
	if err != nil {
		return outcome{}, err
	}
	up := &upload{in: a, shadowing: shadow, shadowSkipped: skipped, repoKey: rq.Repo.Name.String()}
	c := formats.Commit{
		Path: formats.Path{Path: path}, MediaType: mediaZip, Payload: up,
		Inspection: &formats.Inspection{Package: name, Version: v, Properties: properties(name, a)},
	}
	done, err := rq.Host.Ingest().Commit(ctx, rq, sp, c)
	if err != nil {
		// A version another upload stored meanwhile is the rule of R-COMPOSER-011, not the 403 the item store gives a path that holds
		// other content; the same bytes are a repeat.
		if repeat, row, terr := a.admit(ctx, st, nil, repo.ID); terr != nil || repeat {
			return repeated(o, row, base), terr
		}
		return outcome{}, err
	}
	o.repeat = done.Identical
	return o, nil
}

// repeated is the outcome of an upload of a version stored with the same bytes: the stored version and its dist (R-COMPOSER-011).
func repeated(o outcome, row rows.Version, base string) outcome {
	if row.Version == "" {
		return o
	}
	return outcome{name: o.name, version: row.Version, dist: localDist(base, o.name, row.Version, row.SHA1), repeat: true}
}

// admit applies R-COMPOSER-011 to the archive a of a version before an upload or a copy stores it: a version the repository never took
// passes; a live one with the same bytes is a repeat, returned with its row; a live one with other bytes, one in the trash and a
// tombstone are 409, the tombstone of the same bytes naming the trash can, from which alone a deleted version comes back
// (R-COMPOSER-013).
func (a *archived) admit(ctx context.Context, st Store, tx formats.Tx, repoID int64) (repeat bool, row rows.Version, err error) {
	return admitVersion(ctx, st, tx, repoID, a.name, a.normalized, a.sha256)
}

// admitVersion is admit for the version normalized of name with an archive of the SHA-256 sum.
func admitVersion(ctx context.Context, st Store, tx formats.Tx, repoID int64, name, normalized string, sum [32]byte) (bool, rows.Version, error) {
	row, found, err := st.Version(ctx, tx, repoID, name, normalized)
	switch {
	case err != nil || !found:
		return false, rows.Version{}, err
	case row.State == rows.StateLive && row.SHA256 == sum:
		return true, row, nil
	case row.State == rows.StateLive:
		return false, rows.Version{}, versionExists(name, row.Version)
	case row.State == rows.StateTrashed:
		return false, rows.Version{}, errs.E(errs.Conflict, errs.CodeComposerVersionExists,
			name+" "+row.Version+" is in the trash can; a version is uploaded once. Restore it from the trash can, or upload a new version.")
	case row.SHA256 == sum:
		return false, rows.Version{}, errs.E(errs.Conflict, errs.CodeComposerVersionExists,
			name+" "+row.Version+" was deleted with this archive, and an upload restores nothing: a deleted version comes back only from "+
				"the trash can while it holds it. Upload a new version.")
	}
	return false, rows.Version{}, errs.E(errs.Conflict, errs.CodeComposerVersionExists,
		name+" "+row.Version+" was deleted, and a version is uploaded once: every composer.lock that pinned it names the deleted "+
			"archive's shasum. Upload a new version.")
}

func versionExists(name, v string) error {
	return errs.E(errs.Conflict, errs.CodeComposerVersionExists,
		name+" "+v+" is stored with an archive of other bytes, and a stored version is never replaced (1.2.0 and v1.2.0 are one version). "+
			"Upload a new version.")
}

func tooManyVersions(name string) error {
	return errs.E(errs.Conflict, errs.CodeComposerTooManyVersions,
		name+" holds "+strconv.Itoa(MaxVersions)+" versions, the most its metadata document lists. Delete versions it no longer needs.")
}

// shadowCheck is the shadowing check of a package's first version (R-REPO-048). It runs with no transaction open. skipped says that the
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

// retryLater is the 503 of an upload that lost the package's last version while it ran: the shadowing check was not asked.
func retryLater(name string) error {
	return errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
		name+" lost its last version while this upload ran; try again.", errs.WithRetryAfter(time.Second))
}
