package cargo

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/crate"
	"github.com/guided-traffic/quader/internal/formats/cargo/index"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
	"github.com/guided-traffic/quader/internal/qname"
)

// maxReadme bounds the README a version keeps for the screens (R-CARGO-007): a longer one is cut and marked.
const maxReadme = 64 << 10

// maxLineBytes bounds the index line a publish and a yank store: what is read back of one, for a yank, a page and a remote of another
// Quader (R-CARGO-010, R-CARGO-012). A test lowers it.
var maxLineBytes = index.MaxLineBytes

// incoming is a publish read and checked, ready to be decided and committed.
type incoming struct {
	pub index.Publish
	// canonical and versionCanon are the identity of the version (R-CARGO-004, R-CARGO-005); path is its .crate's.
	canonical, versionCanon, path string
	// cksum is the SHA-256 of the .crate; manifest what its Cargo.toml names.
	cksum    [32]byte
	manifest crate.Manifest
	// line is the version's line as the index file serves it (R-CARGO-006), facts and readme what the screens show (R-CARGO-007).
	line   []byte
	facts  []byte
	readme rows.Readme
}

// admit is admissible for the version a publish read.
func (in *incoming) admit(ctx context.Context, st Store, tx formats.Tx, repoID int64) (repeat bool, err error) {
	return admissible(ctx, st, tx, repoID, in.pub.Name, in.canonical, in.versionCanon, in.cksum)
}

// publishWarnings is the body of a publish's answer, the warnings Cargo prints (R-CARGO-010).
type publishWarnings struct {
	Warnings struct {
		InvalidCategories []string `json:"invalid_categories"`
		InvalidBadges     []string `json:"invalid_badges"`
		Other             []string `json:"other"`
	} `json:"warnings"`
}

// handlePublish is PUT api/v1/crates/new (R-CARGO-010): the body as the Cargo Book frames it. 200 with no warning for a stored version;
// 200 with the warning `<name>@<version> is published with the same file` for a repeat of the same .crate (R-CARGO-011). The version's
// line is in its index file when the answer is sent. A publish to a virtual repository is a publish to its deploy target, and a
// dependency that names the virtual repository's index is one of the same registry too (R-CARGO-020).
func (f *Format) handlePublish(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	trq, err := writeTarget(ctx, rq)
	if err != nil {
		return err
	}
	in, repeat, err := f.publish(ctx, trq, registries{links: rq.Host.Links(rq), own: []qname.Repo{trq.Repo.Name, rq.Repo.Name}})
	if err != nil {
		return err
	}
	var out publishWarnings
	out.Warnings.InvalidCategories, out.Warnings.InvalidBadges, out.Warnings.Other = []string{}, []string{}, []string{}
	if repeat {
		out.Warnings.Other = append(out.Warnings.Other, in.pub.Name+"@"+in.pub.Vers+" is published with the same file")
	}
	body, err := json.Marshal(out)
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", mediaJSON)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	_, err = w.Write(body)
	return err
}

// publish checks and stores a crate version (R-CARGO-010, R-CARGO-011): the frame and the JSON, read in memory; deploy on the .crate's
// path and the ownership of the crate (R-AUTHZ-005, R-REPO-023); the name's spelling (R-CARGO-004); then the .crate, spooled as it
// arrives and read against the JSON (R-CARGO-007); the version once; the shadowing check of the crate's first version (R-REPO-048); and
// the commit of the .crate with its line. reg reads the registries its dependencies name (Q-CARGO-5751). What makes the commit safe runs
// again in OnCommit.
func (f *Format) publish(ctx context.Context, rq *formats.Request, reg registries) (*incoming, bool, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, false, err
	}
	total := rq.ContentLength
	if total < 0 {
		total = -1
	}
	body, err := rq.Host.Ingest().Bound(ctx, rq, rq.Body, rq.ContentLength)
	if err != nil {
		return nil, false, err
	}
	head, err := index.ReadHead(body, total)
	if err != nil {
		return nil, false, ioError(err)
	}
	pub, err := index.ParsePublish(head.JSON)
	if err != nil {
		return nil, false, err
	}
	in := &incoming{
		pub: pub, canonical: names.Canonical(pub.Name), versionCanon: semver.Canon(pub.Vers), path: names.CratePath(pub.Name, pub.Vers),
	}
	target := formats.Target{Package: in.canonical, Version: pub.Vers, Path: in.path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return nil, false, err
	}
	repo := rq.RepoRef()
	live, _, err := rq.Host.Packages().Versions(ctx, repo, in.canonical)
	if err != nil {
		return nil, false, err
	}
	if err := rq.Host.CheckOwnership(ctx, rq, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
		return nil, false, err
	}
	if held, found, err := st.Spelling(ctx, nil, repo.ID, in.canonical); err != nil {
		return nil, false, err
	} else if found && held != pub.Name {
		return nil, false, nameTaken(pub.Name, held)
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, head.Crate(body), formats.IngestOptions{MediaType: mediaCrate, Length: head.CrateSize})
	if err != nil {
		return nil, false, ioError(err)
	}
	if err := f.read(ctx, in, sp, reg); err != nil {
		return nil, false, err
	}
	if repeat, err := in.admit(ctx, st, nil, repo.ID); err != nil || repeat {
		return in, repeat, err
	}
	shadow, skipped, err := shadowCheck(ctx, rq, in.canonical, formats.OwnVersions(live))
	if err != nil {
		return nil, false, err
	}
	up := &upload{in: in, shadowing: shadow, shadowSkipped: skipped, repoKey: rq.Repo.Name.String()}
	c := formats.Commit{
		Path: formats.Path{Path: in.path}, MediaType: mediaCrate, Payload: up,
		Inspection: &formats.Inspection{Package: in.canonical, Version: pub.Vers, Properties: properties(in.manifest)},
	}
	done, err := rq.Host.Ingest().Commit(ctx, rq, sp, c)
	if err != nil {
		// A version another publish stored meanwhile is the rule of R-CARGO-011, not the 403 the item store gives a path that holds
		// other content; the same .crate is a repeat.
		repeat, terr := in.admit(ctx, st, nil, repo.ID)
		switch {
		case terr != nil:
			return nil, false, terr
		case repeat:
			return in, true, nil
		}
		return nil, false, err
	}
	return in, done.Identical, nil
}

// read reads the spooled .crate against the publish (R-CARGO-007, Q-CARGO-5750) and writes the version's line, facts and README
// (R-CARGO-010).
func (f *Format) read(ctx context.Context, in *incoming, sp formats.Spooled, reg registries) error {
	r, err := sp.Open()
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	pub := in.pub
	c, err := crate.Read(ctx, r, f.limits(), crate.Want{Name: pub.Name, Version: pub.Vers, Links: deref(pub.Links), RustVersion: deref(pub.RustVersion)})
	if err != nil {
		return err
	}
	in.cksum, in.manifest = c.SHA256, c.Manifest
	if pub.Features, err = agree(c.Manifest, pub, reg); err != nil {
		return err
	}
	// A dependency that names this repository's own index is one of the same registry, as Cargo writes it (R-CARGO-010).
	line := pub.Line(hex.EncodeToString(c.SHA256[:]), time.Now(), reg.isOwn)
	if in.line, err = line.Encode(); err != nil {
		return err
	}
	if len(in.line) > maxLineBytes {
		return errs.E(errs.Invalid, errs.CodeCargoInvalidPublish, fmt.Sprintf("The publish is refused: its index line is %d bytes, "+
			"more than %d. Publish with fewer dependencies or features.", len(in.line), maxLineBytes))
	}
	in.readme = readmeOf(pub.Readme)
	in.facts, err = json.Marshal(rows.Facts{
		Name: pub.Name, Version: pub.Vers, Description: deref(pub.Description), License: deref(pub.License),
		LicenseFile: deref(pub.LicenseFile), Keywords: pub.Keywords, Categories: pub.Categories, Authors: pub.Authors,
		Homepage: deref(pub.Homepage), Documentation: deref(pub.Documentation), Repository: deref(pub.Repository),
		RustVersion: deref(pub.RustVersion), Links: deref(pub.Links), ReadmeFile: readmeFileOf(pub.ReadmeFile, in.readme),
		BuildScripts: c.Manifest.Code.BuildScripts, ProcMacro: c.Manifest.Code.ProcMacro,
	})
	return err
}

// maxReadmeFile bounds the README's path a version keeps: a longer one is not kept.
const maxReadmeFile = 256

// readmeFileOf is the README's path a version keeps beside its text (R-CARGO-007): "" for a version without a README and for a path
// longer than maxReadmeFile.
func readmeFileOf(name *string, readme rows.Readme) string {
	if len(readme.Text) == 0 || name == nil || len(*name) > maxReadmeFile {
		return ""
	}
	return *name
}

// readmeOf is the README a version keeps: the publish's text, cut at 64 KiB on a character's boundary and marked.
func readmeOf(text *string) rows.Readme {
	if text == nil || *text == "" {
		return rows.Readme{}
	}
	t, cut := crate.Cut(*text, maxReadme)
	return rows.Readme{Text: []byte(t), Cut: cut}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// admissible applies R-CARGO-004 and R-CARGO-011 to a version of the crate name, whose canonical name and version are canonical and
// versionCanon and whose .crate has the checksum cksum, before a publish stores it. A name the repository holds in another spelling is
// 409 cargo_name_taken; a version it never took passes; a live one with the same .crate is a repeat; a live one with another .crate,
// one in the trash and a tombstone of another .crate are 409 cargo_version_exists.
func admissible(ctx context.Context, st Store, tx formats.Tx, repoID int64, name, canonical, versionCanon string, cksum [32]byte) (bool, error) {
	held, found, err := st.Spelling(ctx, tx, repoID, canonical)
	switch {
	case err != nil:
		return false, err
	case found && held != name:
		return false, nameTaken(name, held)
	}
	row, found, err := st.Version(ctx, tx, repoID, canonical, versionCanon)
	if err != nil || !found {
		return false, err
	}
	same := row.Cksum == cksum
	switch {
	case row.State == rows.StateLive && same:
		return true, nil
	case row.State == rows.StateLive:
		return false, versionExists(row.Name, row.Version)
	case row.State == rows.StateTrashed:
		return false, errs.E(errs.Conflict, errs.CodeCargoVersionExists,
			"crate "+row.Name+"@"+row.Version+" is in the trash; restore it, or publish a new version.")
	case !same:
		return false, errs.E(errs.Conflict, errs.CodeCargoVersionExists, "crate "+row.Name+"@"+row.Version+
			" was published with another .crate and deleted; a deleted version comes back with its own .crate only. Publish a new version.")
	}
	return false, nil
}

// shadowCheck is the shadowing check of a crate's first version (R-REPO-048). It runs with no transaction open. skipped says that the
// repository held a live version, so nothing was asked: the commit must not find the publish to be the first one then.
func shadowCheck(ctx context.Context, rq *formats.Request, canonical string, live int) (found shadowing, skipped bool, err error) {
	if live > 0 {
		return shadowing{}, true, nil
	}
	out, err := rq.Host.Resolver().ShadowCheck(ctx, rq, canonical)
	if err != nil {
		return shadowing{}, false, err
	}
	if !out.Proceed {
		if out.Refusal != nil {
			return shadowing{}, false, out.Refusal
		}
		return shadowing{}, false, errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
			"Whether the crate is served by a remote repository could not be determined; try again.", errs.WithRetryAfter(out.RetryAfter))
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

// retryLater is the 503 of a publish that lost the crate's last version while it ran: the shadowing check was not asked.
func retryLater(name string) error {
	return errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
		name+" lost its last version while this publish ran; try again.", errs.WithRetryAfter(time.Second))
}

// ioError is the answer of a request that ended before its body was read.
func ioError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The request ended before the publish was complete.",
			errs.WithCause(err), errs.WithRetryAfter(time.Second))
	}
	return err
}
