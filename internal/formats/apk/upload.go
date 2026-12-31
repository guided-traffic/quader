package apk

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/adb"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/dirindex"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/apk/version"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/storedtext"
	"github.com/guided-traffic/quader/internal/workmem"
)

// incoming is a package file read and checked: what an upload declares (R-APK-003, R-APK-004).
type incoming struct {
	info     apkfile.Info
	format   string
	dataHash []byte
	sigs     []rows.Signature
	// scripts are the scripts apk runs as root (R-APK-11560); scriptsRead is false where nothing is known of them.
	scripts     []scripttext.Script
	scriptsRead bool
	// takes is what the package takes of its directory's indexes, which check measures: zero for a remote's fill, which has none to build.
	takes rows.Entries
	// unread is the code of the refusal an upload of the file gets for its entry, for a remote's fill; "" for a file within the rule.
	unread string
	// at is the path a remote records the package under (recordedAt); zero for an upload, whose path is the request's.
	at apkPath
}

// readPackage reads a package file from r within lim, telling the generation by its first bytes (R-APK-013): a gzip member is a v2
// package, `ADB` a v3 one. Every refusal is 422 apk_package_invalid, a crossed bound 413. It is the one reader of an upload, a check and a
// remote's fill, so what the database refuses is replaced or refused here (Q-APK-120). What a v3 package's reading holds is charged with
// charge, nil for nobody; the package refers to it, so the caller gives it back when it is done with the package (Q-APK-45340).
func readPackage(r io.Reader, lim untrusted.Limits, charge func(int64) error) (*incoming, error) {
	in, err := readGeneration(r, lim, charge)
	if err != nil {
		return nil, err
	}
	if err := storable(&in.info); err != nil {
		return nil, err
	}
	return in, nil
}

// storable cleans the descriptive facts of i and refuses a relation that is no valid UTF-8: with another character in its name it would
// name another package. An index is not held to it, since it names packages that need not be fetched.
func storable(i *apkfile.Info) error {
	for _, s := range []*string{&i.Description, &i.URL, &i.License, &i.Origin, &i.Maintainer, &i.Commit} {
		*s = storedtext.Clean(*s)
	}
	for _, list := range [][]version.Dependency{i.Depends, i.Provides, i.InstallIf, i.Replaces} {
		for _, d := range list {
			if s := d.String(); !utf8.ValidString(s) {
				return apkfile.Invalid("it names " + strconv.QuoteToASCII(s) + " among its relations, which is not valid UTF-8")
			}
		}
	}
	return nil
}

func readGeneration(r io.Reader, lim untrusted.Limits, charge func(int64) error) (*incoming, error) {
	br := bufio.NewReader(r)
	head, _ := br.Peek(3) // a file that ends sooner, and a read that failed, are refused below ([readTimed] tells the failure)
	switch {
	case bytes.HasPrefix(head, []byte{0x1f, 0x8b}):
		p, err := apkfile.Read(br, lim)
		if err != nil {
			return nil, err
		}
		in := &incoming{info: p.Info, format: rows.FormatV2, dataHash: p.DataHash, scripts: p.Scripts, scriptsRead: p.ScriptsRead}
		for _, s := range p.Signatures {
			in.sigs = append(in.sigs, rows.Signature{Type: s.Type, Key: s.KeyName})
		}
		return in, nil
	case bytes.Equal(head, []byte("ADB")):
		p, err := adb.ReadPackage(br, lim, charge)
		if err != nil {
			return nil, err
		}
		in := &incoming{info: p.Info, format: rows.FormatV3, scripts: p.Scripts, scriptsRead: p.ScriptsRead}
		for _, s := range p.Signatures {
			in.sigs = append(in.sigs, rows.Signature{Type: "ADB", Key: hex.EncodeToString(s.KeyID[:])})
		}
		return in, nil
	}
	return nil, apkfile.Invalid("the file is neither a v2 package (gzip members) nor a v3 package (an ADB file)")
}

// check holds what the package declares, a file of size bytes, to the path it was uploaded to (R-APK-013): the file name is
// `<name>-<version>.apk` of the package, its architecture is the directory's or noarch, and its entry is one every reader of the
// directory's indexes takes, apk's of its lines among them.
func (in *incoming) check(ap apkPath, size int64) error {
	if err := in.checkName(ap); err != nil {
		return err
	}
	if in.info.Arch != ap.arch && in.info.Arch != noarch {
		return archMismatch(in.info.Arch, ap.arch)
	}
	var err error
	in.takes, err = in.entry(ap.arch, size)
	return err
}

// entry is what the package, a file of size bytes, takes of the indexes of a directory of arch, or the refusal of an entry not every
// reader of them takes: the rule of an upload, by which a remote's fill marks what it fetched (Q-APK-16631).
func (in *incoming) entry(arch string, size int64) (rows.Entries, error) {
	takes, err := dirindex.Entry(in.format, arch, size, in.info)
	if err != nil {
		return rows.Entries{}, apkfile.Invalid("no index can list it: " + err.Error())
	}
	if err := dirindex.LinesFit(in.format, in.info); err != nil {
		return rows.Entries{}, err
	}
	return takes, dirindex.EntryFits(takes, dirindex.MaxEntryBytes)
}

// named is the package with no more of what it declares than names its file: every text and list is empty, but an origin that is a
// package's name, by which the advisories find a subpackage (R-APK-023). What apk runs of it is said all the same (R-APK-11560).
func (in *incoming) named(unread string) *incoming {
	i := in.info
	out := &incoming{format: in.format, dataHash: in.dataHash, sigs: in.sigs, scripts: in.scripts, scriptsRead: in.scriptsRead, unread: unread, info: apkfile.Info{
		Name: i.Name, Version: i.Version, Arch: i.Arch, Hash: i.Hash, FileSize: i.FileSize, InstalledSize: i.InstalledSize,
	}}
	if apkfile.ValidName(i.Origin) {
		out.info.Origin = i.Origin
	}
	return out
}

// checkName holds the file name to the package: `<name>-<version>.apk` of it. A remote checks no more of the path, as an upstream's
// directory need not be named after an architecture (OpenWrt's feeds, Q-APK-51).
func (in *incoming) checkName(ap apkPath) error {
	if FileName(in.info.Name, in.info.Version) != ap.file {
		return nameMismatch(ap.file, in.info.Name, in.info.Version)
	}
	return nil
}

// noarch is the architecture of a package that runs on every one (R-APK-005).
const noarch = "noarch"

// row is the data port's row of the package stored at ap.
func (in *incoming) row(c formats.CommitEvent, ap apkPath) rows.Package {
	i := in.info
	r := rows.Package{
		ItemID: c.Item.ID, RepoID: c.Repo.ID, Path: ap.path(), Dir: ap.dir, Arch: ap.arch, Name: i.Name, Version: i.Version,
		PackageArch: i.Arch, Format: in.format, Identity: i.Hash, DataHash: in.dataHash, Size: c.Size, InstalledSize: i.InstalledSize,
		Description: i.Description, URL: i.URL, License: i.License, Origin: i.Origin, Maintainer: i.Maintainer, Commit: i.Commit,
		BuildTime: i.BuildTime, ProviderPriority: i.ProviderPriority, Depends: texts(i.Depends), Provides: texts(i.Provides),
		InstallIf: texts(i.InstallIf), Replaces: texts(i.Replaces), Signatures: in.sigs, State: rows.StateLive,
		Takes: in.takes,
	}
	copy(r.SHA256[:], c.Digests.SHA256)
	return r
}

func texts(ds []version.Dependency) []string {
	out := make([]string, len(ds))
	for i, d := range ds {
		out[i] = d.String()
	}
	return out
}

// properties are the read-only properties of a package file (R-APK-003): its name, version and origin, and the directory it stands in,
// as `apk.path` (the directories above the architecture directory) and `apk.arch` (the directory's architecture, also for a noarch
// package). A package of a remote's feed has its own architecture and no `apk.path` (recordedAt).
func properties(ap apkPath, i apkfile.Info) map[string]string {
	p := map[string]string{"apk.name": i.Name, "apk.version": i.Version, "apk.arch": ap.arch}
	if parent, _, ok := strings.Cut(ap.dir, "/"+ap.arch); ok && strings.HasSuffix(ap.dir, "/"+ap.arch) {
		p["apk.path"] = parent
	}
	if i.Origin != "" {
		p["apk.origin"] = i.Origin
	}
	return p
}

// upload travels from the publish through the item store to OnCommit as the payload of the commit.
type upload struct {
	in            *incoming
	ap            apkPath
	repoKey       string
	shadowing     shadowing
	shadowSkipped bool
	// changeSeq is the directory's change sequence after the commit's raise (R-APK-009), set in the commit's pre-commit step.
	changeSeq int64
}

// outcome is what a publish did: stored the package, or found the same bytes stored (Q-APK-10).
type outcome struct {
	ap     apkPath
	in     *incoming
	sha256 []byte
	repeat bool
	// changeSeq is the directory's change sequence the stored package raised; 0 for a repeat, which changed nothing.
	changeSeq int64
}

// handlePut is PUT <repo>/<path>/<arch>/<name>-<version>.apk with the file as the body (R-APK-013): 201 with the package, 200 for the
// same bytes again.
func (f *Format) handlePut(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	o, err := f.publish(ctx, rq, formats.Digests{})
	if err != nil {
		return err
	}
	status := http.StatusCreated
	if o.repeat {
		status = http.StatusOK
	}
	return writeAnswer(w, status, o)
}

var _ formats.RawDeployer = (*Format)(nil)

// RawDeploy implements [formats.RawDeployer]: PUT /files/<project>/<apk repository>/<path>/<arch>/<name>-<version>.apk is the format's
// publish (R-APK-013), with every check of the route's. Any other path answers 400 invalid_path.
func (f *Format) RawDeploy(ctx context.Context, rq *formats.Request, declared formats.Digests) (formats.Deployed, error) {
	o, err := f.publish(ctx, rq, declared)
	if err != nil {
		return formats.Deployed{}, err
	}
	return formats.Deployed{Path: o.ap.path(), Created: !o.repeat}, nil
}

var _ formats.ScreenPublisher = (*Format)(nil)

// ScreenPublish names where an upload on the screen sends a package (R-APK-013): relative to the repository's /files/ address, because
// the format is a [formats.RawDeployer]; the screen appends `<path>/<arch>/<name>-<version>.apk`, and the deploy runs every check of
// the publish. apk has no symbol package.
func (f *Format) ScreenPublish() (pkg, symbols string) { return "", "" }

// publish checks and stores a package file (R-APK-013): the path and deploy on it before the body is read; then the package, its name
// against the file name and its architecture against the directory; the name and version once per directory (Q-APK-10); the room the
// directory's indexes have for it (409 apk_directory_full); the shadowing check of a name's first version; and the commit. What makes the commit safe runs again in OnCommit.
func (f *Format) publish(ctx context.Context, rq *formats.Request, declared formats.Digests) (outcome, error) {
	ap, ok := parsePath(rq.Path.Path)
	if rq.Path.Folder || !ok || ap.kind != kindPackage {
		return outcome{}, errs.E(errs.Invalid, errs.CodeInvalidPath,
			"An apk repository takes a package at <path>/<arch>/<name>-<version>.apk, with zero to six directories above the architecture directory.")
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return outcome{}, err
	}
	target := formats.Target{Package: ap.name, Version: ap.version, Path: ap.path(), Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return outcome{}, err
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, rq.Body, formats.IngestOptions{Expect: declared, MediaType: MediaType, Length: rq.ContentLength})
	if err != nil {
		return outcome{}, ioError(err)
	}
	work := workmem.NewMeter(ctx, workStep)
	defer work.Release() // the commit below reads the package
	in, err := f.read(ctx, sp, work.Add)
	if err != nil {
		return outcome{}, err
	}
	if err := in.check(ap, sp.Size()); err != nil {
		return outcome{}, err
	}
	// The file name splits at one dash only (splitFile), so a package that passed check is the one the path named and deploy on it was
	// decided above.
	o := outcome{ap: ap, in: in, sha256: sp.Digests().SHA256}
	repo := rq.RepoRef()
	if o.repeat, err = admit(ctx, st, nil, repo.ID, ap, in, o.sha256); err != nil || o.repeat {
		return o, err
	}
	if err := st.DirTakes(ctx, nil, repo.ID, ap.dir, in.takes); err != nil {
		return outcome{}, err
	}
	live, _, err := rq.Host.Packages().Versions(ctx, repo, in.info.Name)
	if err != nil {
		return outcome{}, err
	}
	if err := rq.Host.CheckOwnership(ctx, rq, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
		return outcome{}, err
	}
	shadow, skipped, err := shadowCheck(ctx, rq, in.info.Name, len(live))
	if err != nil {
		return outcome{}, err
	}
	up := &upload{in: in, ap: ap, repoKey: rq.Repo.Name.String(), shadowing: shadow, shadowSkipped: skipped}
	c := formats.Commit{
		Path: formats.Path{Path: ap.path()}, MediaType: MediaType, CreateOnly: true, Payload: up,
		Inspection: &formats.Inspection{Package: in.info.Name, Version: in.info.Version, Properties: properties(ap, in.info)},
	}
	done, err := rq.Host.Ingest().Commit(ctx, rq, sp, c)
	if err != nil {
		// A package another publish stored meanwhile is the rule of Q-APK-10, not the refusal the item store gives a path that holds
		// other content; the same bytes are a repeat.
		repeat, terr := admit(ctx, st, nil, repo.ID, ap, in, o.sha256)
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
	if !o.repeat {
		o.changeSeq = up.changeSeq
	}
	return o, nil
}

// read reads the spooled package within the format's bounds, charging what it holds with charge.
func (f *Format) read(ctx context.Context, sp formats.Spooled, charge func(int64) error) (*incoming, error) {
	rc, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	return readTimed(ctx, rc, untrusted.DefaultLimits().Tighten(f.Descriptor().Limits), charge)
}

// readTimed is readPackage within the time of lim (R-ARCH-028). What ended the read, the time or the request, is its error, not what the
// readers of the format made of a file cut short.
func readTimed(ctx context.Context, r io.Reader, lim untrusted.Limits, charge func(int64) error) (*incoming, error) {
	ctx, cancel := lim.Context(ctx)
	defer cancel()
	rd := &readerCtx{ctx: ctx, r: r}
	in, err := readPackage(rd, lim, charge)
	if err != nil && rd.ended != nil {
		return nil, rd.ended
	}
	return in, err
}

// readerCtx ends a read when the context of the bounds ends, and keeps why.
type readerCtx struct {
	ctx   context.Context
	r     io.Reader
	ended error
}

func (r *readerCtx) Read(b []byte) (int, error) {
	if r.ended == nil {
		r.ended = untrusted.Ended(r.ctx)
	}
	if r.ended != nil {
		return 0, r.ended
	}
	return r.r.Read(b)
}

// admit applies Q-APK-10 to a package for a directory: a path the repository holds no row of passes; the same bytes live again are a
// repeat; other bytes, and a file in the trash, are 409 apk_package_exists.
func admit(ctx context.Context, st Store, tx formats.Tx, repoID int64, ap apkPath, in *incoming, sum []byte) (repeat bool, err error) {
	row, found, err := st.Package(ctx, tx, repoID, ap.path())
	switch {
	case err != nil || !found:
		return false, err
	case row.State == rows.StateTrashed:
		return false, packageTrashed(ap.dir, in.info.Name, in.info.Version)
	case bytes.Equal(row.SHA256[:], sum):
		return true, nil
	}
	return false, packageExists(ap.dir, in.info.Name, in.info.Version)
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

// Answer is the body of a publish (R-APK-013): the stored package as the indexes will list it, and the change sequence of its directory,
// which `GET …/index?waitFor=<directory>:<changeSeq>` waits for (R-APK-009, R-API-090); absent for the same bytes again.
type Answer struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Arch      string `json:"arch"`
	Format    string `json:"format"`
	Checksum  string `json:"checksum"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
	Directory string `json:"directory"`
	ChangeSeq int64  `json:"changeSeq,omitempty"`
}

func writeAnswer(w http.ResponseWriter, status int, o outcome) error {
	body, err := json.Marshal(Answer{
		Path: o.ap.path(), Name: o.in.info.Name, Version: o.in.info.Version, Arch: o.in.info.Arch, Format: o.in.format,
		Checksum: o.in.info.Checksum(), SHA256: hex.EncodeToString(o.sha256), Size: o.in.info.FileSize, Directory: o.ap.dir,
		ChangeSeq: o.changeSeq,
	})
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, err = w.Write(body)
	return err
}
