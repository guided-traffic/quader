package rpm

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// incoming is a package read, checked and rendered: what an upload declares (R-RPM-003, R-RPM-004) and where its root lists it
// (R-RPM-002).
type incoming struct {
	pkg       *rpmfile.Package
	rp        rpmPath
	root      string
	name, evr string
	nevra     string
	sha256    []byte
	size      int64
	entries   repodata.Entries
	// depth is the folder depth the root was cut at; changeSeq the root's change sequence after the commit (R-RPM-012), set in the
	// commit's pre-commit step, 0 for a repeat, which changed nothing.
	depth     int
	changeSeq int64
}

// evrOf is a package's <EVR> as R-RPM-004 writes it: the epoch only when it is not 0.
func evrOf(p *rpmfile.Package) string {
	v := rpmver.EVR{Version: p.Version, Release: p.Release}
	if p.HasEpoch {
		v.Epoch = strconv.FormatUint(uint64(p.Epoch), 10)
	}
	return v.String()
}

// nevraOf is name-epoch:version-release.arch with the epoch always written, the key of "a <NEVRA> once per root" (R-RPM-010): two
// spellings of one epoch are one key.
func nevraOf(p *rpmfile.Package) string {
	return p.Name + "-" + strconv.FormatUint(uint64(p.Epoch), 10) + ":" + p.Version + "-" + p.Release + "." + p.Arch
}

// row is the data port's row of the package stored as item c.Item.
func (in *incoming) row(c formats.CommitEvent) rows.Package {
	r := rows.Package{
		ItemID: c.Item.ID, RepoID: c.Repo.ID, Path: in.rp.path(), Root: in.root, Name: in.name, EVR: in.evr, Arch: in.pkg.Arch,
		NEVRA: in.nevra, Source: in.pkg.Source, SourceRPM: storedtext.Clean(in.pkg.SourceRPM), Size: c.Size,
		Primary: in.entries.Primary, Filelists: in.entries.Filelists, Other: in.entries.Other,
		PrimaryBytes: in.entries.Size.Primary, FilelistsBytes: in.entries.Size.Filelists, OtherBytes: in.entries.Size.Other,
		KeptBytes: in.entries.Size.Kept, State: rows.StateLive,
	}
	copy(r.SHA256[:], c.Digests.SHA256)
	return r
}

// properties are the read-only properties of a package file (R-RPM-001): its name, <EVR> and architecture, a binary package's source
// package and the keys its header signatures name (R-RPM-030).
func (in *incoming) properties() map[string]string { return propertiesOf(in.pkg) }

func propertiesOf(pkg *rpmfile.Package) map[string]string {
	p := map[string]string{"rpm.name": pkg.Name, "rpm.evr": evrOf(pkg), "rpm.arch": pkg.Arch}
	if pkg.SourceRPM != "" {
		p["rpm.sourceRpm"] = pkg.SourceRPM
	}
	if keys := signatureKeys(pkg.Signatures); keys != "" {
		p["rpm.signatureKey"] = keys
	}
	return p
}

// Inspect reads the identity of a package that reaches the repository by a path of its layout (R-RPM-003, R-RPM-004): the header,
// within the reader's bounds and the deadline of the limits, and a valid name. The upload route reads the package itself before the
// commit; Inspect is the same reader for the conformance kit and the fuzz target. A refusal is 422.
func (f *Format) Inspect(ctx context.Context, in formats.InspectInput) (*formats.Inspection, error) {
	rp, ok := parsePath(in.Path.Path)
	if !ok || rp.kind != kindPackage {
		return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused, "The path "+in.Path.Path+" is no package file <path>/<file>.rpm.")
	}
	ctx, cancel := in.Limits.Context(ctx)
	defer cancel()
	rc, err := in.Body.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	pkg, err := rpmfile.Read(ctx, rc)
	if err != nil {
		return nil, refusal(err)
	}
	if !rpmver.ValidName(pkg.Name) {
		return nil, nameInvalid(pkg.Name)
	}
	return &formats.Inspection{Package: pkg.Name, Version: evrOf(pkg), Properties: propertiesOf(pkg)}, nil
}

// upload travels from the publish through the item store to OnCommit as the payload of the commit.
type upload struct {
	in            *incoming
	repoKey       string
	shadowing     shadowing
	shadowSkipped bool
}

// handlePut is PUT <repo>/<path>/<file>.rpm with the file as the body (R-RPM-009): 201 with the package's <NEVRA> and its root, 200 for
// the same bytes at the path again (R-RPM-010). `curl -T hello.rpm <repo>/el10/x86_64/` sends it under its own name.
func (f *Format) handlePut(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	in, repeat, err := f.publish(ctx, rq)
	if err != nil {
		return err
	}
	status := http.StatusCreated
	if repeat {
		status = http.StatusOK
	}
	return writeAnswer(w, status, in)
}

// publish checks and stores a package file (R-RPM-009, R-RPM-010). What needs no body runs first: the path is a package outside
// repodata/ (409 generated_item), deploy on the package and version its file name says, and the folder depth (422 rpm_path_depth). The
// body is read once, as a stream into the spool; nothing is held in a transaction while bytes arrive (R-ARCH-019). What the header
// declares decides next, outside any transaction: the file is an RPM (422 rpm_malformed), its name is valid (422 rpm_name_invalid), the
// file name is the one rpm gives it (422 rpm_file_name), the path once and the <NEVRA> once per root, the root has room for its entries
// (409 rpm_root_full), the ownership and the shadowing check of a name's first version. What makes the commit safe runs again in OnCommit
// under the package row lock.
func (f *Format) publish(ctx context.Context, rq *formats.Request) (*incoming, bool, error) {
	if rq.Repo.Class != formats.Local {
		return nil, false, notLocal()
	}
	p := rq.Path.Path
	rp, ok := parsePath(p)
	if rq.Path.Folder || !ok || (rp.kind != kindPackage && rp.kind != kindRepodata) {
		return nil, false, errs.E(errs.NotFound, errs.CodeRPMNotFound, "An RPM repository takes a package at <path>/<file>.rpm.")
	}
	if rp.kind == kindRepodata {
		if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: p, Actions: []formats.Action{formats.ActionDeploy}}); err != nil {
			return nil, false, err
		}
		return nil, false, generated(p)
	}
	// The file name says the package and its version (Q-RPM-42): deploy on them is decided before the body is read. A name of another
	// form is refused once the header says which name to use.
	info := f.Classify(rq.Path)
	named := info.Package != ""
	if named {
		t := formats.Target{Package: info.Package, Version: info.Version, Path: p, Actions: []formats.Action{formats.ActionDeploy}}
		if err := rq.Host.Authorize(ctx, rq, t); err != nil {
			return nil, false, err
		}
	}
	depth := SettingsOf(rq.Repo.Config).Depth
	root, href, ok := rootOf(rp, depth)
	if named && !ok {
		return nil, false, pathDepth(depth)
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, false, err
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, rq.Body, formats.IngestOptions{MediaType: MediaType, Length: rq.ContentLength})
	if err != nil {
		return nil, false, refusal(err)
	}
	in, err := f.read(ctx, sp, rp, root, href, time.Now().Unix())
	if err != nil {
		return nil, false, err
	}
	in.depth = depth
	if want := fileName(in.pkg.Name, in.pkg.Version, in.pkg.Release, in.pkg.Arch); !named || want != rp.file {
		return nil, false, fileNameMismatch(rp.file, want)
	}
	// The package is the one the path named, and deploy on it was decided above: a path that named none is refused, and the name splits one
	// way only (checkVersion, Q-RPM-208).
	target := formats.Target{Package: in.name, Version: in.evr, Path: p, Actions: []formats.Action{formats.ActionDeploy}}
	repo := rq.RepoRef()
	if repeat, err := admit(ctx, st, nil, repo.ID, in); err != nil || repeat {
		return in, repeat, err
	}
	// A full root is answered before the checks that ask other repositories; the commit decides (PutPackage).
	if err := st.RootTakes(ctx, repo.ID, in.root, in.entries.Sums()); err != nil {
		return nil, false, err
	}
	live, _, err := rq.Host.Packages().Versions(ctx, repo, in.name)
	if err != nil {
		return nil, false, err
	}
	if err := rq.Host.CheckOwnership(ctx, rq, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
		return nil, false, err
	}
	shadow, skipped, err := shadowCheck(ctx, rq, in.name, len(live))
	if err != nil {
		return nil, false, err
	}
	up := &upload{in: in, repoKey: rq.Repo.Name.String(), shadowing: shadow, shadowSkipped: skipped}
	c := formats.Commit{
		Path: formats.Path{Path: p}, MediaType: MediaType, CreateOnly: true, Payload: up,
		Inspection: &formats.Inspection{Package: in.name, Version: in.evr, Properties: in.properties()},
	}
	done, err := rq.Host.Ingest().Commit(ctx, rq, sp, c)
	if err != nil {
		// A package another publish stored at the path meanwhile is the rule of R-RPM-010, not the refusal the item store gives a path
		// that holds other content; the same bytes are a repeat.
		repeat, aerr := admit(ctx, st, nil, repo.ID, in)
		switch {
		case aerr != nil:
			return nil, false, aerr
		case repeat:
			return in, true, nil
		}
		return nil, false, err
	}
	return in, done.Identical, nil
}

// read reads the spooled package's header and renders its entries (R-RPM-003, R-RPM-005): what the metadata of its root will list of
// it, rendered once, here, and stored with its row. A package whose entries a reader of the root's metadata would refuse is refused by
// the rendering (Q-RPM-2900). The header is read within the deadline of the limits. fileTime is the upload's time,
// the file time of the entries.
func (f *Format) read(ctx context.Context, sp formats.Spooled, rp rpmPath, root, href string, fileTime int64) (*incoming, error) {
	ctx, cancel := untrusted.DefaultLimits().Tighten(f.Descriptor().Limits).Context(ctx)
	defer cancel()
	rc, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	pkg, err := rpmfile.Read(ctx, rc)
	if err != nil {
		return nil, refusal(err)
	}
	if !rpmver.ValidName(pkg.Name) {
		return nil, nameInvalid(pkg.Name)
	}
	if err := checkVersion(pkg); err != nil {
		return nil, err
	}
	in := &incoming{
		pkg: pkg, rp: rp, root: root, name: pkg.Name, evr: evrOf(pkg), nevra: nevraOf(pkg), sha256: sp.Digests().SHA256, size: sp.Size(),
	}
	in.entries, err = repodata.Render(pkg, repodata.Facts{PkgID: hex.EncodeToString(in.sha256), Size: in.size, FileTime: fileTime, Href: href})
	if err != nil {
		return nil, refusal(err)
	}
	return in, nil
}

// checkVersion refuses a version, release or architecture that would make the file name split at another place than the header's
// (R-RPM-004, Q-RPM-208): empty, starting with a dot, or holding a hyphen or a slash, and an architecture of anything but letters, digits
// and underscores, since the name's last dot is where its architecture begins. It also refuses one longer than the reader of a primary
// takes (Q-RPM-209): the root's metadata would not read back. The bounds of an entry and of a token are repodata.Render's.
func checkVersion(pkg *rpmfile.Package) error {
	for _, f := range []struct {
		tag, v string
		max    int
	}{
		{"VERSION", pkg.Version, repodata.MaxVersionBytes}, {"RELEASE", pkg.Release, repodata.MaxVersionBytes}, {"ARCH", pkg.Arch, repodata.MaxArchBytes},
	} {
		if len(f.v) > f.max {
			return errs.E(errs.Unprocessable, errs.CodeRPMMalformed,
				"The file is not an RPM package Quader reads: rpm package: header: the "+f.tag+" has "+strconv.Itoa(len(f.v))+" bytes, more than "+strconv.Itoa(f.max)+".")
		}
		if f.v == "" || strings.ContainsAny(f.v, "-/") || strings.HasPrefix(f.v, ".") {
			return errs.E(errs.Unprocessable, errs.CodeRPMMalformed,
				"The file is not an RPM package Quader reads: rpm package: header: the "+f.tag+" "+strconv.Quote(f.v)+" is empty, starts with a dot or holds a hyphen or a slash.")
		}
	}
	if slices.ContainsFunc([]byte(pkg.Arch), func(b byte) bool { return !alnum(b) && b != '_' }) {
		return errs.E(errs.Unprocessable, errs.CodeRPMMalformed,
			"The file is not an RPM package Quader reads: rpm package: header: the ARCH "+strconv.Quote(pkg.Arch)+
				" holds a character other than a letter, a digit or an underscore.")
	}
	return nil
}

// admit applies R-RPM-010 to a package: a path that holds the same bytes is a repeat; other bytes, and a package in the trash, are 409
// rpm_package_exists; a <NEVRA> another live path of the root holds is 409 rpm_nevra_exists naming that path.
func admit(ctx context.Context, st Store, tx formats.Tx, repoID int64, in *incoming) (repeat bool, err error) {
	p := in.rp.path()
	row, found, err := st.Package(ctx, tx, repoID, p)
	switch {
	case err != nil:
		return false, err
	case found && row.State == rows.StateTrashed:
		return false, packageTrashed(p)
	case found && bytes.Equal(row.SHA256[:], in.sha256):
		return true, nil
	case found:
		return false, packageExists(p)
	}
	other, found, err := st.NEVRAPath(ctx, tx, repoID, in.root, in.nevra)
	switch {
	case err != nil:
		return false, err
	case found && other != p:
		return false, nevraExists(in.nevra, other)
	}
	return false, nil
}

// shadowing is what the shadowing check found of a name's first version, for the audit event of the commit.
type shadowing struct {
	undetermined bool
	shadowed     []rows.ShadowPair
}

// shadowCheck is the shadowing check of a name's first version (R-REPO-048). It runs with no transaction open. skipped says that the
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

// ScreenPublish implements [formats.ScreenPublisher] (R-RPM-026, Q-RPM-73): an upload on the screen goes to the client's publish route,
// the repository's address with the folder and the file's name appended, which the dialog adds; no symbols.
func (f *Format) ScreenPublish() (pkg, symbols string) { return "", "" }

// Answer is the body of a publish (R-RPM-009): the stored package and the root whose metadata list it; root is "" for a repository of
// depth 0, whose top is its one root. changeSeq is the root's change sequence after the commit, which
// `GET …/index?waitFor=<root>:<changeSeq>` waits for (R-RPM-012, R-API-090); absent for the same bytes again.
type Answer struct {
	Path      string `json:"path"`
	Root      string `json:"root"`
	NEVRA     string `json:"nevra"`
	Name      string `json:"name"`
	EVR       string `json:"evr"`
	Arch      string `json:"arch"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
	ChangeSeq int64  `json:"changeSeq,omitempty"`
}

func writeAnswer(w http.ResponseWriter, status int, in *incoming) error {
	body, err := json.Marshal(Answer{
		Path: in.rp.path(), Root: in.root, NEVRA: in.nevra, Name: in.name, EVR: in.evr, Arch: in.pkg.Arch,
		SHA256: hex.EncodeToString(in.sha256), Size: in.size, ChangeSeq: in.changeSeq,
	})
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, err = w.Write(body)
	return err
}
