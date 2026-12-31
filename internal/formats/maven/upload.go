package maven

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/formats/maven2/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// maxDocumentBytes bounds the body of a client's maven-metadata.xml, which is read and discarded (Q-MVN-9).
const maxDocumentBytes = 4 << 20

// upload travels from the deploy through the item store to OnCommit as the payload of the file's commit.
type upload struct {
	file layout.Path
	// facts is the JSON of a POM's facts, nil for any other file; jar what a main JAR names of its plugin and its Java, nil for none.
	facts         []byte
	jar           *jarFacts
	repoKey       string
	shadowing     shadowing
	shadowSkipped bool
	// stamped says that Quader chose file's build for a deploy of its base-version name (R-MVN-028): OnCommit chooses it again under the
	// package's lock and marks a build it opens. principal is the deploy's caller, whose builds such a file joins.
	stamped   bool
	principal string
}

// handlePut is PUT <repo><path> (R-MVN-006): a file of the layout, a checksum file beside one, or a client's maven-metadata.xml and its
// checksum files, which are taken and discarded. 201 for what it stored or took, 200 for the same bytes at a path again, 202 for a
// checksum file that waits for its file (Q-MVN-29).
func (f *Format) handlePut(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	status, _, err := f.deploy(ctx, rq, rq.Params.Get(paramPath), formats.Digests{})
	if err != nil {
		return err
	}
	w.Header().Set("Content-Length", "0")
	w.WriteHeader(status)
	return nil
}

// deploy takes what a PUT of p sends (R-MVN-006) and answers its status and the path of what it stored or declared: a document and its
// checksum files are discarded (Q-MVN-9), a file's checksum file is declared (R-MVN-012), a file is stored once (Q-MVN-6), and a file or
// a checksum file by a snapshot's base-version name is stamped as a build's (R-MVN-028). A path outside the layout, an sbt plugin's
// legacy name among them (R-MVN-029), is 400 invalid_path (Q-MVN-3), and so is the computed archetype-catalog.xml (Q-MVN-5720); a version the repository's maven.versionPolicy does not take 400
// version_policy (R-MVN-005).
func (f *Format) deploy(ctx context.Context, rq *formats.Request, p string, declared formats.Digests) (int, layout.Path, error) {
	if _, ok := archetypesPath(p); ok {
		return 0, layout.Path{}, archetypesComputed()
	}
	lp, err := layout.Parse(p)
	if err == nil && lp.Kind == layout.KindLegacyPluginName {
		err = fmt.Errorf("%w: %q is an sbt plugin's legacy name, which a remote fetches and a local does not take", layout.ErrInvalidPath, p)
	}
	if err != nil {
		return 0, lp, refusal(err)
	}
	if lp.Kind == layout.KindDocument {
		status, err := f.discard(ctx, rq, p, lp.Document)
		return status, lp, err
	}
	if err := policyRefusal(rq.Repo.Config, lp.File.Package(), lp.File.Version); err != nil {
		return 0, lp, err
	}
	if lp.Kind == layout.KindSnapshotName {
		return f.deployStamped(ctx, rq, lp, declared)
	}
	if lp.Checksum != "" {
		status, err := declareChecksum(ctx, rq, p)
		return status, lp, err
	}
	created, err := f.store(ctx, rq, lp, declared)
	switch {
	case err != nil:
		return 0, lp, err
	case created:
		return http.StatusCreated, lp, nil
	}
	return http.StatusOK, lp, nil
}

// policyRefusal is what a write of version v of pkg answers where the repository's maven.versionPolicy does not take its kind: 400
// version_policy (R-MVN-005), the same for a deploy and for a copy (Q-MVN-850); nil where it does.
func policyRefusal(config json.RawMessage, pkg, v string) error {
	if settingsOf(config).takes(v) {
		return nil
	}
	kind := "a release"
	if version.IsSnapshot(v) {
		kind = "a snapshot"
	}
	return errs.E(errs.Invalid, errs.CodeVersionPolicy, "The repository does not take "+kind+": "+pkg+" "+v+".")
}

// declareChecksum hands the checksum file at p to the format host (R-MVN-012, Q-MVN-29): 201 after its file, 202 while it waits for it.
func declareChecksum(ctx context.Context, rq *formats.Request, p string) (int, error) {
	pending, err := rq.Host.Ingest().DeclareChecksum(ctx, rq, formats.Path{Path: p}, rq.Body)
	switch {
	case err != nil:
		return 0, err
	case pending:
		// Before its file the checksum waits for it, as through /files/ (R-STOR-010); Maven sends the file first.
		return http.StatusAccepted, nil
	}
	return http.StatusCreated, nil
}

// discard takes a client's maven-metadata.xml or its checksum file and stores nothing: Quader computes the document from its rows
// (R-MVN-010, Q-MVN-9). It needs deploy on the document's path.
func (f *Format) discard(ctx context.Context, rq *formats.Request, p string, d layout.Document) (int, error) {
	t := formats.Target{Package: documentPackage(d), Version: d.Snapshot.Version, Path: p, Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, t); err != nil {
		return 0, err
	}
	n, err := io.Copy(io.Discard, io.LimitReader(rq.Body, maxDocumentBytes+1))
	switch {
	case err != nil:
		return 0, refusal(err)
	case n > maxDocumentBytes:
		return 0, errs.E(errs.TooLarge, errs.CodeTooLarge, "A maven-metadata.xml is taken up to 4 MiB and discarded; this one is larger.")
	}
	return http.StatusCreated, nil
}

// store checks and stores a file of the layout (R-MVN-006): deploy on its path and the ownership of its package before the body is
// read (admit), then the commit.
func (f *Format) store(ctx context.Context, rq *formats.Request, lp layout.Path, declared formats.Digests) (created bool, err error) {
	in, err := f.admit(ctx, rq, lp, declared)
	if err != nil {
		return false, err
	}
	return f.commit(ctx, rq, in, &upload{file: lp, repoKey: rq.Repo.Name.String()})
}

// admitted is a deploy's file past the checks its path's build does not change: the data port, how many own versions the package
// had (formats.OwnVersions), and the spooled body.
type admitted struct {
	st  Store
	own int
	sp  formats.Spooled
}

// admit decides deploy on lp's path and the ownership of its package, then spools the body (R-MVN-006, R-STOR-004).
func (f *Format) admit(ctx context.Context, rq *formats.Request, lp layout.Path, declared formats.Digests) (admitted, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return admitted{}, err
	}
	file := lp.File
	target := formats.Target{Package: file.Package(), Version: file.Version, Path: lp.String(), Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return admitted{}, err
	}
	live, _, err := rq.Host.Packages().Versions(ctx, rq.RepoRef(), file.Package())
	if err != nil {
		return admitted{}, err
	}
	if err := rq.Host.CheckOwnership(ctx, rq, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
		return admitted{}, err
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, rq.Body, formats.IngestOptions{Expect: declared, MediaType: mediaOf(lp), Length: rq.ContentLength})
	if err != nil {
		return admitted{}, refusal(err)
	}
	return admitted{st: st, own: formats.OwnVersions(live), sp: sp}, nil
}

// commit stores the admitted body at up.file: a POM's coordinates (R-MVN-007), the bytes the path held once (Q-MVN-6), the shadowing
// check of the package's first version, and the commit. What makes the commit safe runs again in OnCommit. created is false for the same
// bytes at the path again. For a stamped file (up.stamped) other bytes at its path mean a concurrent deploy took it: errRestamp.
func (f *Format) commit(ctx context.Context, rq *formats.Request, in admitted, up *upload) (created bool, err error) {
	lp := up.file
	file, p := lp.File, lp.String()
	if isPOM(lp) {
		rc, err := in.sp.Open()
		if err != nil {
			return false, err
		}
		up.facts, err = checkPOM(ctx, rc, file, f.limits())
		_ = rc.Close()
		if err != nil {
			return false, err
		}
	}
	if isMainJAR(lp) {
		if up.jar, err = readJAR(ctx, in.sp, file.Build.Number, f.limits()); err != nil {
			return false, err
		}
	}
	sum := in.sp.Digests().SHA256
	if same, err := held(ctx, rq, in.st, p, sum); err != nil || same {
		return false, taken(up, err)
	}
	if up.shadowing, up.shadowSkipped, err = shadowCheck(ctx, rq, file.Package(), in.own); err != nil {
		return false, err
	}
	c := formats.Commit{
		Path: formats.Path{Path: p}, MediaType: mediaOf(lp), Payload: up,
		Inspection: &formats.Inspection{Package: file.Package(), Version: file.Version, Properties: properties(file)},
	}
	done, err := rq.Host.Ingest().Commit(ctx, rq, in.sp, c)
	if err != nil {
		// Bytes another deploy stored at the path meanwhile are the rule of Q-MVN-6, not the 403 the item store gives a path that holds
		// other content; the same bytes are a repeat.
		if same, herr := held(ctx, rq, in.st, p, sum); herr != nil || same {
			return false, taken(up, herr)
		}
		return false, err
	}
	return !done.Identical, nil
}

// taken is err for a stamped file whose path holds or held other bytes: its build was chosen while the path was free, so a concurrent
// deploy took it, and the file's build is chosen again (R-MVN-028). Every other error stands.
func taken(up *upload, err error) error {
	if e, ok := errs.As(err); ok && up.stamped && e.Code == errs.CodeMavenFileExists {
		return restamp(up.file.String())
	}
	return err
}

// held applies Q-MVN-6 to the bytes of a deploy before they are stored: a path the repository holds the same bytes at answers that
// they are held (a retried deploy passes); a path that holds other bytes, or held other bytes and lost them, is 409 maven_file_exists.
func held(ctx context.Context, rq *formats.Request, st Store, p string, sum []byte) (same bool, err error) {
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: p})
	if err != nil {
		return false, err
	}
	if found && !it.Folder {
		if bytes.Equal(it.Digests.SHA256, sum) {
			return true, nil
		}
		return false, fileExists(p, false)
	}
	row, found, err := st.File(ctx, nil, rq.RepoRef().ID, p)
	if err != nil || !found {
		return false, err
	}
	if !bytes.Equal(row.SHA256[:], sum) {
		return false, fileExists(p, true)
	}
	return false, nil
}

// fileExists is the 409 of a path that holds, or held, other bytes (Q-MVN-6).
func fileExists(p string, removed bool) error {
	detail := p + " is stored with other bytes; a Maven file never changes. Deploy a new version or a new snapshot build."
	if removed {
		detail = p + " was stored with other bytes and removed; it takes its own bytes only. Deploy a new version or a new snapshot build."
	}
	return errs.E(errs.Conflict, errs.CodeMavenFileExists, detail)
}

// mediaOf is the media type a file is stored with, as Maven Central serves it.
func mediaOf(lp layout.Path) string {
	switch {
	case lp.Signature:
		return "text/plain"
	case lp.File.Extension == "pom":
		return "text/xml"
	case lp.File.Extension == "jar", lp.File.Extension == "war", lp.File.Extension == "ear":
		return "application/java-archive"
	case lp.File.Extension == "module", lp.File.Extension == "json":
		return "application/json"
	case strings.HasSuffix(lp.File.Extension, "zip"):
		return "application/zip"
	}
	return "application/octet-stream"
}

func (f *Format) limits() untrusted.Limits {
	return untrusted.DefaultLimits().Tighten(f.Descriptor().Limits)
}

var _ formats.RawDeployer = (*Format)(nil)

// RawDeploy implements [formats.RawDeployer]: PUT /files/<project>/<maven repository>/<path> is the format's deploy, with every check of
// R-MVN-006 (Q-MVN-52). A file of the layout is stored; a checksum file is declared for its file (R-MVN-012) and answered as /files/
// answers one; a maven-metadata.xml and its checksum files are taken and discarded (Q-MVN-9); a base-version name is stamped and answered
// with its build's path (R-MVN-028).
func (f *Format) RawDeploy(ctx context.Context, rq *formats.Request, declared formats.Digests) (formats.Deployed, error) {
	p := rq.Path.Path
	if rq.Path.Folder {
		return formats.Deployed{}, errs.E(errs.Invalid, errs.CodeInvalidPath, "A Maven repository takes files of the Maven 2 layout, not folders.")
	}
	status, lp, err := f.deploy(ctx, rq, p, declared)
	if err != nil {
		return formats.Deployed{}, err
	}
	// The path of what was stored or declared: a base-version name's is its build's (R-MVN-028).
	p = lp.String()
	switch {
	case lp.Kind == layout.KindDocument:
		return formats.Deployed{Path: p, Discarded: true}, nil
	case lp.Checksum != "":
		return formats.Deployed{
			Path: strings.TrimSuffix(p, "."+lp.Checksum), Created: true,
			Checksum: &formats.DeployedChecksum{Algorithm: lp.Checksum, Pending: status == http.StatusAccepted},
		}, nil
	}
	return formats.Deployed{Path: p, Created: status == http.StatusCreated}, nil
}

var _ formats.ScreenPublisher = (*Format)(nil)

// ScreenPublish names where an upload on the screen sends a file (R-MVN-006): relative to the repository's /files/ address, because the
// format is a [formats.RawDeployer]; the screen appends the file's path of the layout, and the deploy runs every check. Maven has no
// symbol package.
func (f *Format) ScreenPublish() (pkg, symbols string) { return "", "" }

// shadowCheck is the shadowing check of a package's first version (R-REPO-048). It runs with no transaction open. skipped says that the
// repository held a live version, so nothing was asked: the commit must not find the deploy to be the first one then.
func shadowCheck(ctx context.Context, rq *formats.Request, pkg string, live int) (found shadowing, skipped bool, err error) {
	if live > 0 {
		return shadowing{}, true, nil
	}
	out, err := rq.Host.Resolver().ShadowCheck(ctx, rq, pkg)
	if err != nil {
		return shadowing{}, false, err
	}
	if !out.Proceed {
		if out.Refusal != nil {
			return shadowing{}, false, out.Refusal
		}
		return shadowing{}, false, errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
			"Whether the artifact is served by a remote repository could not be determined; try again.", errs.WithRetryAfter(out.RetryAfter))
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

// retryLater is the 503 of a deploy that lost the package's last version while it ran: the shadowing check was not asked.
func retryLater(pkg string) error {
	return errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
		pkg+" lost its last version while this deploy ran; try again.", errs.WithRetryAfter(time.Second))
}
