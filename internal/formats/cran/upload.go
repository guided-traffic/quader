package cran

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/pkgfile"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/formats/cran/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// fieldNeedsCompilation is the field of a source package's entry that says whether it has code to compile (R-CRAN-005).
const fieldNeedsCompilation = "NeedsCompilation"

// MediaType is the media type a package file is stored and served with: R names none, and reads every kind by its extension.
const MediaType = "application/octet-stream"

// upload travels from the upload through the item store to OnCommit as the payload of the commit.
type upload struct {
	loc  location
	file rows.File
	// repoKey names the repository in the audit event, "<project>/<key>"; where names it in a sentence, by its key.
	repoKey, where string
	shadowing      shadowing
	shadowSkipped  bool
}

// outcome is what an upload did: stored the file, or found the same bytes stored (Q-CRAN-15).
type outcome struct {
	loc           location
	name, version string
	repeat        bool
}

// handlePut is PUT <repo>/<dir>/<file> with the file as the body (R-CRAN-010, R-CRAN-011, Q-CRAN-13): 201 with the sentence that says
// where the version is, for a first upload and for the same bytes again alike (Q-CRAN-15).
func (f *Format) handlePut(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	o, err := f.publish(ctx, rq, formats.Digests{})
	if err != nil {
		return err
	}
	body := uploaded(o.name, o.version, rq.Repo.Name.Key, o.loc.path()) + "\n"
	w.Header().Set("Content-Type", mediaText)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusCreated)
	_, err = w.Write([]byte(body))
	return err
}

var _ formats.RawDeployer = (*Format)(nil)

// RawDeploy implements [formats.RawDeployer]: PUT /files/<project>/<CRAN repository>/<dir>/<file> is the format's upload (R-CRAN-002),
// with every check of the route's.
func (f *Format) RawDeploy(ctx context.Context, rq *formats.Request, declared formats.Digests) (formats.Deployed, error) {
	o, err := f.publish(ctx, rq, declared)
	if err != nil {
		return formats.Deployed{}, err
	}
	return formats.Deployed{Path: o.loc.path(), Created: !o.repeat}, nil
}

// publish checks and stores a package file (R-CRAN-010, R-CRAN-011): the path's grammar and deploy on the name its file name says before
// the body is read; then the file, read as R-CRAN-004 says and held to its path (422 cran_wrong_path); the version once in its directory
// (Q-CRAN-15); the one spelling of the name (R-CRAN-003); the ownership and the shadowing check of a name's first version; and the commit.
// What makes the commit safe runs again in OnCommit.
func (f *Format) publish(ctx context.Context, rq *formats.Request, declared formats.Digests) (outcome, error) {
	loc, ok := parsePath(rq.Path.Path)
	if rq.Path.Folder || !ok || (loc.kind != kindFile && loc.kind != kindArchived && loc.kind != kindNested) {
		return outcome{}, notAPackagePath(rq.Path.Path)
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return outcome{}, err
	}
	target := formats.Target{Package: loc.name, Version: loc.version, Path: loc.path(), Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return outcome{}, err
	}
	_, _, archive, ok := splitExt(loc.file)
	if !ok {
		return outcome{}, wrongPath(short(loc.file) + " is no file name of an R package: R reads <package>_<version>.tar.gz below " +
			"src/contrib/, .zip below bin/windows/, .tgz below bin/macosx/ and .tar.xz below R 4.6's other binary directories.")
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, rq.Body, formats.IngestOptions{Expect: declared, MediaType: MediaType, Length: rq.ContentLength})
	if err != nil {
		return outcome{}, ioError(err)
	}
	p, err := f.read(ctx, sp, loc.file, archive)
	if err != nil {
		return outcome{}, err
	}
	if err := placed(loc, p); err != nil {
		return outcome{}, err
	}
	// The file is the one its path names (placed), so deploy on its name was decided above.
	repo := rq.RepoRef()
	where := rq.Repo.Name.Key
	file := fileRow(loc, p, sp)
	o := outcome{loc: loc, name: p.Name, version: file.Version}
	if o.repeat, err = admit(ctx, st, nil, repo.ID, file, where); err != nil {
		return o, err
	}
	if o.repeat {
		return o, nil
	}
	if held, err := st.Spelling(ctx, repo.ID, p.Name); err != nil {
		return outcome{}, err
	} else if held != "" && held != p.Name {
		return outcome{}, nameTaken(p.Name, held, where)
	}
	live, _, err := rq.Host.Packages().Versions(ctx, repo, p.Name)
	if err != nil {
		return outcome{}, err
	}
	if err := rq.Host.CheckOwnership(ctx, rq, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
		return outcome{}, err
	}
	shadow, skipped, err := shadowCheck(ctx, rq, p.Name, formats.OwnVersions(live))
	if err != nil {
		return outcome{}, err
	}
	up := &upload{loc: loc, file: file, repoKey: rq.Repo.Name.String(), where: where, shadowing: shadow, shadowSkipped: skipped}
	c := formats.Commit{
		Path: formats.Path{Path: loc.path()}, MediaType: MediaType, CreateOnly: true, Payload: up,
		Inspection: &formats.Inspection{Package: p.Name, Version: file.Version, Properties: propertiesOf(loc, p)},
	}
	done, err := rq.Host.Ingest().Commit(ctx, rq, sp, c)
	if err != nil {
		// A version another upload stored meanwhile is the rule of Q-CRAN-15, not the refusal the item store gives a path that holds
		// other content; the same bytes are a repeat.
		repeat, terr := admit(ctx, st, nil, repo.ID, file, where)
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

// read reads the spooled file within the format's bounds (R-CRAN-004). A file Quader does not read is 422 cran_invalid_package, one that
// crosses a bound 413.
func (f *Format) read(ctx context.Context, sp formats.Spooled, file string, a pkgfile.Archive) (*pkgfile.Package, error) {
	p, err := readSpool(ctx, sp, a, untrusted.DefaultLimits().Tighten(f.Descriptor().Limits))
	if err != nil {
		return nil, invalidPackage(file, err)
	}
	return p, nil
}

// readSpool reads a package file: a zip by its central directory, a tar in one stream.
func readSpool(ctx context.Context, sp formats.Spooled, a pkgfile.Archive, lim untrusted.Limits) (*pkgfile.Package, error) {
	if a == pkgfile.Zip {
		ra, err := sp.ReaderAt()
		if err != nil {
			return nil, err
		}
		return pkgfile.ReadZip(ctx, ra, sp.Size(), lim)
	}
	r, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return pkgfile.ReadTar(ctx, r, a, lim)
}

// fileRow is the data port's row of a read package file, without the item the commit gives it.
func fileRow(loc location, p *pkgfile.Package, sp formats.Spooled) rows.File {
	r := rows.File{
		Dir: loc.dir.String(), File: loc.file, Name: p.Name, Version: p.Version.String(), Canon: canonical(p.Version), Size: sp.Size(),
		Description: descriptionJSON(p), State: rows.StateLive,
	}
	ds := sp.Digests()
	copy(r.SHA256[:], ds.SHA256)
	copy(r.MD5[:], ds.MD5)
	if p.Built != nil {
		r.Built = p.Built.String()
	}
	return r
}

// canonical is a version as R compares it (R-CRAN-003, Q-CRAN-15): its parts as numbers, the zero parts at its end dropped, so that
// `1.0-2`, `1.0.2` and `1.0.2.0` share "1.0.2".
func canonical(v version.Version) string {
	parts := v.Parts()
	n := len(parts)
	for n > 1 && parts[n-1] == 0 {
		n--
	}
	var b strings.Builder
	for i, x := range parts[:n] {
		if i > 0 {
			b.WriteByte('.')
		}
		b.WriteString(strconv.FormatUint(uint64(x), 10))
	}
	return b.String()
}

// descriptionJSON is the DESCRIPTION's fields in their order as a JSON array of [name, value] pairs, what the index renders
// (R-CRAN-005). A source package without NeedsCompilation, one made without R CMD build, gets it last, derived from the archive as R's
// write_PACKAGES derives it: yes where the package has a src/ directory, else no (Q-CRAN-60).
func descriptionJSON(p *pkgfile.Package) []byte {
	pairs := make([][2]string, 0, len(p.Description.Fields)+1)
	for _, fd := range p.Description.Fields {
		pairs = append(pairs, [2]string{fd.Name, fd.Value})
	}
	if _, ok := p.Description.Get(fieldNeedsCompilation); !ok && p.Built == nil {
		needs := "no"
		if p.Src {
			needs = "yes"
		}
		pairs = append(pairs, [2]string{fieldNeedsCompilation, needs})
	}
	b, _ := json.Marshal(pairs) // strings alone
	return b
}

// propertiesOf are a file's properties (R-CRAN-001): its contrib directory and, for a binary, its Built.
func propertiesOf(loc location, p *pkgfile.Package) map[string]string {
	props := map[string]string{"cran.dir": loc.dir.String()}
	if p.Built != nil {
		props["cran.built"] = p.Built.String()
	}
	return props
}

// admit applies Q-CRAN-15 to a version of a directory: a version the directory holds no file of passes; the same bytes at the same path
// live again are a repeat; other bytes, a version R holds equal under another file, and a file in the trash are 409 cran_version_exists.
func admit(ctx context.Context, st Store, tx formats.Tx, repoID int64, r rows.File, where string) (repeat bool, err error) {
	held, found, err := st.VersionFile(ctx, tx, repoID, r.Dir, r.Name, r.Canon)
	switch {
	case err != nil || !found:
		return false, err
	case held.State == rows.StateTrashed:
		return false, versionTrashed(r.Name, r.Version, where)
	case held.File == r.File && held.SHA256 == r.SHA256:
		return true, nil
	}
	return false, versionExists(r.Name, r.Version, held.Version, where)
}

// shadowing is what the shadowing check found of a name's first version, for the audit event of the commit.
type shadowing struct {
	undetermined bool
	shadowed     []rows.ShadowPair
}

// shadowCheck is the shadowing check of a name's first version (R-REPO-048). It runs with no transaction open. skipped says that the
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
			"Whether a remote repository serves "+name+" could not be determined; try again.", errs.WithRetryAfter(out.RetryAfter))
	}
	s := shadowing{undetermined: out.Undetermined}
	for _, x := range out.Shadowed {
		s.shadowed = append(s.shadowed, rows.ShadowPair{Virtual: x.Virtual, Remote: x.Remote})
	}
	return s, false, nil
}

// retryLater is the 503 of an upload whose name lost its last version while it ran: the shadowing check was not asked.
func retryLater(name string) error {
	return errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
		name+" lost its last version while this upload ran; try again.", errs.WithRetryAfter(time.Second))
}
