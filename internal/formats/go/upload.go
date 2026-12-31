package gomod

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/gomodfile"
	"github.com/guided-traffic/quader/internal/formats/go/modpath"
	"github.com/guided-traffic/quader/internal/formats/go/modzip"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
	"github.com/guided-traffic/quader/internal/formats/go/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/panics"
)

// The media types of a version's stored files (R-GO-005).
const (
	mediaZip = "application/zip"
	mediaMod = "text/plain; charset=utf-8"
)

// incoming is a module zip read and checked, ready to be decided and committed.
type incoming struct {
	m *modzip.Module
	// sp is the zip as it is stored: the one sent, or the one written anew without what the go command leaves out (Q-GO-23).
	sp formats.Spooled
	// mod is the version's .mod (R-GO-005).
	mod formats.Spooled
	// facts is the JSON of what the version's go.mod says, the version's attributes (R-GO-005).
	facts []byte
}

func (in *incoming) module() string  { return in.m.Path }
func (in *incoming) version() string { return in.m.Version }

func (in *incoming) modPath() string {
	p, _ := ModPath(in.m.Path, in.m.Version)
	return p
}

// outcome is what a publish did: stored the version, or found it stored with the same files (R-GO-007).
type outcome struct {
	module, version string
	repeat          bool
	leftOut         []string
}

// maxNamed bounds how many of the folders and files a publish left out its line names; the version's event keeps them all (Q-GO-34070).
const maxNamed = 3

// line is the one line of the answer (R-GO-006).
func (o outcome) line() string {
	if o.repeat {
		return o.module + " " + o.version + " is published with the same files\n"
	}
	s := o.module + " " + o.version + " published"
	if len(o.leftOut) > 0 {
		s += "; left out: " + strings.Join(o.leftOut[:min(len(o.leftOut), maxNamed)], ", ")
		if more := len(o.leftOut) - maxNamed; more > 0 {
			s += " and " + strconv.Itoa(more) + " more"
		}
	}
	return s + "\n"
}

// handlePut is PUT <repo><emodule>/@v/<version>.zip (R-GO-006): the module zip as the body. 201 with `<module> <version> published`
// for a stored version, 200 with `… is published with the same files` for a repeat (R-GO-007).
func (f *Format) handlePut(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	o, err := f.publish(ctx, rq, rq.Params.Get(paramModule), rq.Params.Get(paramVersion), rq.Body, rq.ContentLength, formats.Digests{})
	if err != nil {
		return err
	}
	status := http.StatusCreated
	if o.repeat {
		status = http.StatusOK
	}
	body := o.line()
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
	return nil
}

var _ formats.RawDeployer = (*Format)(nil)

// RawDeploy implements [formats.RawDeployer]: PUT /files/<project>/<go repository>/<emodule>/@v/<version>.zip is the format's publish
// (R-GO-006). Any other path answers 400 invalid_module naming the path a zip belongs at: the canonical path of the module and version
// its entries' prefix names, in the detail and in the problem's canonicalPath, else the form of that path.
func (f *Format) RawDeploy(ctx context.Context, rq *formats.Request, declared formats.Digests) (formats.Deployed, error) {
	c, ok := parse(rq.Path.Path)
	if rq.Path.Folder || !ok || c.kind != kindZip {
		return formats.Deployed{}, f.misplaced(ctx, rq, declared)
	}
	o, err := f.publish(ctx, rq, c.module, c.version, rq.Body, rq.ContentLength, declared)
	if err != nil {
		return formats.Deployed{}, err
	}
	p, _ := ZipPath(o.module, o.version)
	return formats.Deployed{Path: p, Created: !o.repeat}, nil
}

var _ formats.ScreenPublisher = (*Format)(nil)

// ScreenPublish names where an upload on the screen sends a zip (R-GO-006): relative to the repository's /files/ address, because the
// format is a [formats.RawDeployer]; the screen appends the canonical path of the module and version, follows a refusal's canonicalPath
// once, and the deploy runs every check of the publish. Go has no symbol package.
func (f *Format) ScreenPublish() (pkg, symbols string) { return "", "" }

// misplaced is the 400 of a deploy through /files/ to a path that is no module zip's: it names the canonical path of the zip's prefix
// when the body is a zip whose first entry names a module and a version, else the form of the path.
func (f *Format) misplaced(ctx context.Context, rq *formats.Request, declared formats.Digests) error {
	const form = "A Go repository takes a module zip through /files/ at <module>/@v/<version>.zip, the module path case-encoded."
	if rq.Path.Folder {
		return invalidModule(form)
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, rq.Body, formats.IngestOptions{Expect: declared, MediaType: mediaZip, Length: rq.ContentLength})
	if err != nil {
		return refusal(err)
	}
	module, v, ok, err := prefixOf(ctx, sp, f.limits())
	if err != nil {
		return err
	}
	if !ok {
		return invalidModule(form)
	}
	p, _ := ZipPath(module, v)
	return errs.E(errs.Invalid, errs.CodeInvalidModule, "The zip of "+module+" "+v+" belongs at "+p+"; deploy it there.",
		errs.WithExtension("canonicalPath", p))
}

// prefixOf reads the module and the version a zip's first entry names, `<module>@<version>/…`; ok is false for a body that is no zip
// or a prefix that names no module version. It reads within the bounds of a module zip, as the publish at the right path would. The error
// is the memory guard's alone, which says nothing of the zip.
func prefixOf(ctx context.Context, sp formats.Spooled, lim untrusted.Limits) (module, v string, ok bool, err error) {
	ctx, cancel := lim.Context(ctx)
	defer cancel()
	ra, err := sp.ReaderAt()
	if err != nil {
		return "", "", false, nil
	}
	z, err := untrusted.NewZipDeclared(ctx, ra, sp.Size(), modzip.Limits(lim))
	if untrusted.NoRoom(err) {
		return "", "", false, err
	}
	if err != nil {
		return "", "", false, nil
	}
	defer z.Close()
	if len(z.Entries()) == 0 {
		return "", "", false, nil
	}
	module, v, ok = strings.Cut(z.Entries()[0].Name, "@")
	v, _, _ = strings.Cut(v, "/")
	if !ok || modpath.Check(module) != nil || version.Check(module, v) != nil {
		return "", "", false, nil
	}
	return module, v, true, nil
}

func (f *Format) limits() untrusted.Limits {
	return untrusted.DefaultLimits().Tighten(f.Descriptor().Limits)
}

// publish checks and stores a module version (R-GO-006, R-GO-007): the path, which is not the toolchain's (Q-GO-3600), and the version,
// deploy on both files and the ownership of the module before the body is read; then the zip and its go.mod (R-GO-005), the version once, the path's case (Q-GO-2), the shadowing
// check of the module's first version, and the commit of the zip with its .mod. What makes the commit safe runs again in OnCommit.
func (f *Format) publish(ctx context.Context, rq *formats.Request, module, v string, body io.Reader, length int64, declared formats.Digests) (outcome, error) {
	if err := modpath.Check(module); err != nil {
		return outcome{}, refusal(err)
	}
	if err := version.Check(module, v); err != nil {
		return outcome{}, refusal(err)
	}
	if module == modpath.Toolchain {
		return outcome{}, invalidModule(toolchainNotPublished)
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return outcome{}, err
	}
	zipPath, _ := ZipPath(module, v)
	modPath, _ := ModPath(module, v)
	target := formats.Target{Package: module, Version: v, Path: zipPath, Actions: []formats.Action{formats.ActionDeploy}}
	for _, p := range []string{zipPath, modPath} {
		t := target
		t.Path = p
		if err := rq.Host.Authorize(ctx, rq, t); err != nil {
			return outcome{}, err
		}
	}
	repo := rq.RepoRef()
	live, _, err := rq.Host.Packages().Versions(ctx, repo, module)
	if err != nil {
		return outcome{}, err
	}
	if err := rq.Host.CheckOwnership(ctx, rq, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
		return outcome{}, err
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, body, formats.IngestOptions{Expect: declared, MediaType: mediaZip, Length: length})
	if err != nil {
		return outcome{}, refusal(err)
	}
	in, err := f.read(ctx, rq, sp, module, v)
	if err != nil {
		return outcome{}, err
	}
	o := outcome{module: module, version: v, leftOut: in.m.LeftOut()}
	if o.repeat, err = in.admit(ctx, st, nil, repo.ID); err != nil || o.repeat {
		return o, err
	}
	shadow, skipped, err := shadowCheck(ctx, rq, module, formats.OwnVersions(live))
	if err != nil {
		return outcome{}, err
	}
	up := &upload{in: in, shadowing: shadow, shadowSkipped: skipped, repoKey: rq.Repo.Name.String()}
	c := formats.Commit{
		Path: formats.Path{Path: zipPath}, MediaType: mediaZip, Payload: up,
		Inspection: &formats.Inspection{Package: module, Version: v, Properties: properties(in.m)},
		// The .mod is an ordinary item, not a generated one (Q-GO-25): a module's folder holding it can be deleted in one request, and
		// OnCommit refuses any write of it but this one, delete.go its removal without its zip.
		Companions: []formats.Companion{{
			Spooled: in.mod, Path: formats.Path{Path: modPath}, MediaType: mediaMod, Payload: &modCommit{up: up},
		}},
	}
	done, err := rq.Host.Ingest().Commit(ctx, rq, in.sp, c)
	if err != nil {
		// A version another publish stored meanwhile is the rule of R-GO-007, not the 403 the item store gives a path that holds other
		// content; the same files are a repeat.
		repeat, terr := in.admit(ctx, st, nil, repo.ID)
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

// read reads the zip of module@v in sp within the format's bounds (R-GO-005), writes it anew when the go command would leave something
// out of it or it holds folder entries (Q-GO-23), and spools the version's .mod.
func (f *Format) read(ctx context.Context, rq *formats.Request, sp formats.Spooled, module, v string) (*incoming, error) {
	lim := f.limits()
	ctx, cancel := lim.Context(ctx)
	defer cancel()
	m, err := readZip(ctx, sp, module, v, lim)
	if err != nil {
		return nil, err
	}
	defer m.Close()
	in := &incoming{m: m, sp: sp}
	if m.Rewritten() {
		if in.sp, err = rewrite(ctx, rq, m); err != nil {
			return nil, err
		}
	}
	if in.mod, err = rq.Host.Ingest().Spool(ctx, rq, bytes.NewReader(m.Mod), formats.IngestOptions{MediaType: mediaMod, Length: int64(len(m.Mod))}); err != nil {
		return nil, refusal(err)
	}
	if in.facts, err = factsOf(m); err != nil {
		return nil, err
	}
	return in, nil
}

// readZip reads the zip of module@v in sp by the rules of a module zip (R-GO-005); a refusal is 400 invalid_module naming the file
// and the rule (Q-GO-8).
func readZip(ctx context.Context, sp formats.Spooled, module, v string, lim untrusted.Limits) (*modzip.Module, error) {
	ra, err := sp.ReaderAt()
	if err != nil {
		return nil, err
	}
	m, err := modzip.Read(ctx, ra, sp.Size(), module, v, lim)
	if err != nil {
		return nil, refusal(err)
	}
	return m, nil
}

// rewrite spools the zip of the kept files (modzip.Module.WriteZip) as it is written. A panic of the writer is logged and fails the
// spool's read.
func rewrite(ctx context.Context, rq *formats.Request, m *modzip.Module) (formats.Spooled, error) {
	pr, pw := io.Pipe()
	done := make(chan struct{})
	var werr error
	panics.Go(observability.LoggerFrom(ctx), "the rewrite of a published Go module zip", func() {
		werr = m.WriteZip(pw)
	}, func(panicked error) {
		if panicked != nil {
			werr = panicked
		}
		_ = pw.CloseWithError(werr)
		close(done)
	})
	sp, err := rq.Host.Ingest().Spool(ctx, rq, pr, formats.IngestOptions{MediaType: mediaZip, Length: -1})
	_ = pr.Close() // ends the writer when the spool stopped reading early
	<-done
	if err != nil {
		return nil, refusal(err)
	}
	return sp, nil
}

// factsOf is what a version keeps of its go.mod (R-GO-005), the version's attributes: the lines the screens, the dependencies and the
// retractions read, and the two h1: hashes of go.sum (rows.Facts).
func factsOf(m *modzip.Module) ([]byte, error) {
	return modFacts(m.Path, m.Version, m.GoMod, m.ZipHash, m.ModHash)
}

// modFacts is the JSON of a version's facts from its go.mod (nil for a zip without one) and its two h1: hashes; a remote that stored the
// version's .mod alone knows no zipHash yet.
func modFacts(module, v string, g *gomodfile.File, zipHash, modHash string) ([]byte, error) {
	fx := rows.Facts{Module: module, Version: v, ZipHash: zipHash, ModHash: modHash}
	if g != nil {
		fx.Go, fx.Toolchain, fx.Deprecated = g.Go, g.Toolchain, g.Deprecated
		for _, r := range g.Requires {
			fx.Requires = append(fx.Requires, rows.Require{Path: r.Path, Version: r.Version, Indirect: r.Indirect})
		}
		for _, r := range g.Retracts {
			fx.Retracts = append(fx.Retracts, rows.Retract{Low: r.Low, High: r.High, Rationale: r.Rationale})
		}
	}
	return json.Marshal(fx)
}

// admissible applies R-GO-007 and Q-GO-2 to the version version of module, whose files and .mod have the h1: hashes zipHash and
// modHash, before a publish or a copy stores it. A version the repository never took passes; a live one with the same h1: hashes is a
// repeat; a live one with other files, one in the trash and a tombstone of other files are 409; so is a module path that differs from
// one with a live version only by case.
func admissible(ctx context.Context, st Store, tx formats.Tx, repoID int64, module, version, zipHash, modHash string) (repeat bool, err error) {
	row, found, err := st.Version(ctx, tx, repoID, module, version)
	if err != nil {
		return false, err
	}
	if found {
		same := row.ZipHash == zipHash && row.ModHash == modHash
		switch {
		case row.State == rows.StateLive && same:
			return true, nil
		case row.State == rows.StateLive:
			return false, versionExists(module, version)
		case row.State == rows.StateTrashed:
			return false, errs.E(errs.Conflict, errs.CodeGoVersionExists,
				module+" "+version+" is in the trash; restore it, or publish a new version.")
		case !same:
			return false, errs.E(errs.Conflict, errs.CodeGoVersionExists,
				module+" "+version+" was published with other files and deleted; a deleted version comes back with its own files only. Publish a new version.")
		}
	}
	held, found, err := st.Confused(ctx, tx, repoID, module, modpath.Fold(module))
	switch {
	case err != nil:
		return false, err
	case found:
		return false, errs.E(errs.Conflict, errs.CodeGoPathConfused,
			"The repository holds the module "+held+", whose path differs from "+module+" only by case; publish it as "+held+".")
	}
	return false, nil
}

// admit is admissible for the version a publish read.
func (in *incoming) admit(ctx context.Context, st Store, tx formats.Tx, repoID int64) (repeat bool, err error) {
	return admissible(ctx, st, tx, repoID, in.module(), in.version(), in.m.ZipHash, in.m.ModHash)
}

func versionExists(module, v string) error {
	return errs.E(errs.Conflict, errs.CodeGoVersionExists, module+" "+v+" is published; a published version is never replaced. Publish a new version.")
}

// shadowCheck is the shadowing check of a module's first version (R-REPO-048). It runs with no transaction open. skipped says that the
// repository held a live version, so nothing was asked: the commit must not find the publish to be the first one then.
func shadowCheck(ctx context.Context, rq *formats.Request, module string, live int) (found shadowing, skipped bool, err error) {
	if live > 0 {
		return shadowing{}, true, nil
	}
	out, err := rq.Host.Resolver().ShadowCheck(ctx, rq, module)
	if err != nil {
		return shadowing{}, false, err
	}
	if !out.Proceed {
		if out.Refusal != nil {
			return shadowing{}, false, out.Refusal
		}
		return shadowing{}, false, errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
			"Whether the module is served by a remote repository could not be determined; try again.", errs.WithRetryAfter(out.RetryAfter))
	}
	s := shadowing{undetermined: out.Undetermined}
	for _, x := range out.Shadowed {
		s.shadowed = append(s.shadowed, rows.ShadowPair{Virtual: x.Virtual, Remote: x.Remote})
	}
	return s, false, nil
}

// toolchainNotPublished is the refusal of a publish of modpath.Toolchain (Q-GO-3600).
const toolchainNotPublished = modpath.Toolchain + " is not published: the go command checks every toolchain against the checksum database, " +
	"and a local repository relays none, so it would refuse the download. Add a remote repository of the public proxy; a version it has " +
	"fetched can be copied into a local repository."

// shadowing is what the shadowing check found of a first version, for the audit event of the commit.
type shadowing struct {
	undetermined bool
	shadowed     []rows.ShadowPair
}

// retryLater is the 503 of a publish that lost the module's last version while it ran: the shadowing check was not asked.
func retryLater(module string) error {
	return errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
		module+" lost its last version while this publish ran; try again.", errs.WithRetryAfter(time.Second))
}
