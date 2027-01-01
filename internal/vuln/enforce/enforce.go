// Package enforce applies the download policy of the vulnerability scanning (R-VULN-015, R-VULN-016): it resolves the policy of a
// repository for the item lookup, turns the lookup's blocking row into a verdict, evaluates a remote miss before it is
// fetched, and renders the refusal: the 403 with its code and text, the metric quader_vuln_downloads_blocked_total and the
// audit event vulnerability.download_blocked.
//
// Every route that serves a stored item calls it after its serve-time check; none decides on its own. A nil *Enforcer is a
// replica that has not wired the scanning: it resolves no policy, so no lookup reads a block and nothing is refused.
//
// The package reads no table on the serving path: the policy comes from the replica's snapshot of the repository, the data
// state from the replica's cache (vuln.States) and the blocking finding from the item lookup. A query runs only when a
// download is refused, to name the package and version in the text (store.Enforce), and its answer is kept for a minute.
package enforce

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/metrics"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// DedupWindow is the window of the audit deduplication (R-VULN-016, R-OPS-015): one event per repository, version and client
// address.
const DedupWindow = time.Minute

// soon is the longest wait a refusal calls "a few minutes" (R-VULN-016): the quick attempts double their wait and may reach hours.
const soon = 10 * time.Minute

// maxTracked bounds the maps of the deduplication and of the names.
const maxTracked = 4096

// NameReader names a stored version for the text of a refusal; *store.Enforce implements it.
type NameReader interface {
	VersionNames(ctx context.Context, versionID int64) (names store.VersionNames, found bool, err error)
}

// ImageReader reads the verdict of a manifest; *store.Images implements it.
type ImageReader interface {
	Verdict(ctx context.Context, repoID int64, name string, digest [32]byte, version string, blockMalicious bool) (store.ImageVerdict, error)
}

// Options configure [New].
type Options struct {
	// Enabled and Enforcement are vulnerabilities.enabled and vulnerabilities.enforcement.
	Enabled     bool
	Enforcement vuln.Enforcement
	// States answers the state of an ecosystem's data; nil is a replica that has not wired the scanning, which resolves
	// every policy as disabled.
	States vuln.States
	// Covered is the repository-level part of the scope rule (R-VULN-010): whether versions of the repository can be in
	// scope. A repository that is not covered is never refused for missing data (R-VULN-015, Q-VULN-75). Nil covers every
	// repository, which is the fail-closed answer.
	Covered func(repository.Repository) bool
	// Imports is the data the installation imports (vuln.Imports): the OSV ecosystems and the image scanning's database. A repository
	// of an ecosystem not imported is not covered, its data never comes, so it is never refused for missing data (Q-VULN-344); a
	// repository of images while the image scanning is off likewise. The zero value imports everything, the fail-closed answer.
	Imports vuln.Imports
	// NameDecides reports whether the namespace claims decide the scope of a version of the repository by its name (R-VULN-010:
	// a local repository with matchPublicAdvisories auto); nil decides none by name.
	NameDecides func(repository.Repository) bool
	// Internal reports whether a version of a package name of the format that the repository of the id stores is internal, upstream being
	// its mark (evaluate.ClaimRule.Claim): a missing-data block of a repository whose claims decide is lifted for an internal version
	// (R-VULN-015, Q-VULN-75). Nil lifts none.
	Internal func(ctx context.Context, format, name string, upstream bool, repo int64) (bool, error)
	// Evaluator evaluates a remote miss; nil evaluates none (only the missing-data rule applies).
	Evaluator vuln.Evaluator
	// Names reads the package and version of a stored version when a download is refused; nil names the path only.
	Names NameReader
	// Images answers what a pull of an image manifest needs to know; nil refuses no pull.
	Images ImageReader
	// ImageScanAttempts are the attempts in quick succession at an image's scan (vulnerabilities.images.max_attempts): while one is left
	// and minutes away the refusal sends the client back in a few minutes, otherwise later.
	ImageScanAttempts int
	// Metrics and Audit are optional.
	Metrics *metrics.Metrics
	Audit   audit.Recorder
	// Page builds the UI link in the refusal text, a page of the web interface on the origin the request resolved
	// (httpserver.RequestInfo.Page, endpoints.md Q-EP-111); "" leaves the link out. Nil gives a path-only link.
	Page func(ctx context.Context, route string) string
	Log  *slog.Logger
	// Now replaces the clock, for tests.
	Now func() time.Time
}

// Enforcer applies the policy. It is safe for concurrent use.
type Enforcer struct {
	o   Options
	log *slog.Logger

	mu    sync.Mutex
	seen  map[string]time.Time
	names map[int64]namedVersion
}

type namedVersion struct {
	store.VersionNames
	at time.Time
}

// New returns the enforcer.
func New(o Options) *Enforcer {
	if o.Now == nil {
		o.Now = time.Now
	}
	log := o.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	if o.Enforcement == "" {
		o.Enforcement = vuln.EnforceBlocks
	}
	return &Enforcer{o: o, log: log, seen: map[string]time.Time{}, names: map[int64]namedVersion{}}
}

// PolicyOf is the download policy of a repository, from the replica's snapshot of it (no query). It is the zero, disabled
// policy for a nil enforcer and for one without a data state.
func (e *Enforcer) PolicyOf(r repository.Repository) vuln.Policy {
	if e == nil || e.o.States == nil {
		return vuln.Policy{}
	}
	p := r.VulnerabilityPolicy(e.o.Enabled, e.o.Enforcement)
	p.Covered = e.o.Imports.Imported(p.Ecosystem) && (e.o.Covered == nil || e.o.Covered(r))
	if e.o.NameDecides != nil && e.o.NameDecides(r) {
		p.ClaimFormat, p.ClaimRepository = r.Format, r.NumericID()
	}
	return p
}

// Decide is the verdict on a download of a stored item: the policy and blocking row the lookup returned, and the state of
// the ecosystem's data (R-VULN-015). An item that belongs to no version (versionID 0) is no download of a version.
func (e *Enforcer) Decide(ctx context.Context, p vuln.Policy, row vuln.BlockRow, versionID int64) vuln.Block {
	if e == nil || e.o.States == nil || !p.Enabled || versionID == 0 {
		return vuln.Block{}
	}
	b := e.verdict(p, row)
	if b.Reason == vuln.BlockMissingData && e.internal(ctx, p, versionID) {
		return vuln.Block{}
	}
	return b
}

// internal reports whether the version is internal in a repository whose claims decide by name: such a version is out
// of scope of public advisories and needs none of their data (R-VULN-010, R-VULN-015). It runs only on the path of a
// missing-data block, reads the name and the upstream mark once a minute per version, and answers false when it cannot tell, which keeps the block.
func (e *Enforcer) internal(ctx context.Context, p vuln.Policy, versionID int64) bool {
	if p.ClaimFormat == "" || e.o.Internal == nil {
		return false
	}
	v, ok := e.versionNames(ctx, versionID)
	if !ok {
		return false
	}
	in, err := e.o.Internal(ctx, p.ClaimFormat, v.Package, v.Upstream, p.ClaimRepository)
	if err != nil {
		e.log.WarnContext(ctx, "the claims of a version's name could not be read", "version", versionID, "error", err)
		return false
	}
	return in
}

// verdict is [vuln.Verdict] that reads the state of the ecosystem's data only when it decides: the state matters only to a
// repository whose onMissingData is block, and only when no finding blocks already, so the download of a version in a
// repository that allows missing data never touches the state cache (R-VULN-015, R-ARCH-032).
func (e *Enforcer) verdict(p vuln.Policy, row vuln.BlockRow) vuln.Block {
	if !p.Covered && p.OnMissingData == vuln.MissingBlock {
		// Not covered: the version is internal or not covered, never pending, so the missing-data rule does not apply
		// (R-VULN-015); complete data makes the rule a no-op without reading the state.
		return vuln.Verdict(p, row, advisory.DataState{Complete: true})
	}
	if p.OnMissingData != vuln.MissingBlock {
		return vuln.Verdict(p, row, advisory.DataState{})
	}
	if b := vuln.Verdict(p, row, advisory.DataState{Complete: true}); b.Active() {
		return b
	}
	return vuln.Verdict(p, row, e.o.States.State(p.Ecosystem))
}

// Download is the refused download, as the route that serves it knows it.
type Download struct {
	// Addressed is the repository the client addressed, which the caller can read: the text never names a member of a
	// virtual repository or any other repository (R-VULN-016).
	Addressed string
	// Store is the repository that stores the version, RepoID its id and Format its format; they are the audit event's
	// repository and the metric's label.
	Store  string
	RepoID string
	Format string
	// Path is the item's path; VersionID the stored version (0: the version is named by Package and Version).
	Path      string
	VersionID int64
	// Package and Version are the normalized names when the route knows them (a remote miss); a stored version's are read
	// when empty.
	Package, Version string
	// Ecosystem names the advisory page of a miss without a finding.
	Ecosystem string
	// Stored is false for a remote miss refused before the fetch. On the registry's routes it says of an image whether the
	// repository holds a row of the manifest.
	Stored bool
	Block  vuln.Block
	Actor  audit.Actor
	Source audit.Source
	// Endpoint is the endpoint the request arrived on.
	Endpoint string
	// NoClient marks a fill without a client (a mirror's pass, a download ahead): its refusal is the fill's outcome and is neither
	// counted as a refused download nor recorded as one (remote-curation.md R-CUR-014, Q-CUR-22).
	NoClient bool
}

// Refuse counts the block, records the audit event (at most once a minute per repository, version and client address) and
// returns the refusal; it returns nil when nothing blocks and in the mode report, where the block is counted and recorded
// with enforced false and the download goes on.
func (e *Enforcer) Refuse(ctx context.Context, d Download) error {
	if e == nil || !d.Block.Active() {
		return nil
	}
	pkg, version := e.named(ctx, d)
	if !d.NoClient {
		e.count(d)
		e.record(ctx, d, pkg, version)
	}
	if !d.Block.Refused() {
		return nil
	}
	return e.refusalOf(ctx, d, pkg, version)
}

// refusalOf is the refusal of a blocked download, which the client reads.
func (e *Enforcer) refusalOf(ctx context.Context, d Download, pkg, version string, opts ...errs.Option) error {
	return refusal(func(route string) string { return e.page(ctx, route) }, d, pkg, version, opts...)
}

// page is the address of a page of the web interface for the refusal's link (Options.Page).
func (e *Enforcer) page(ctx context.Context, route string) string {
	if e.o.Page == nil {
		return qname.Page("", route)
	}
	return e.o.Page(ctx, route)
}

// named returns the package and version of the refused download: those the route knows, else those of the stored version.
func (e *Enforcer) named(ctx context.Context, d Download) (pkg, version string) {
	if d.Package != "" && d.Version != "" {
		return d.Package, d.Version
	}
	if d.VersionID == 0 {
		return d.Package, d.Version
	}
	v, _ := e.versionNames(ctx, d.VersionID)
	return v.Package, v.Version
}

// versionNames reads the names and the upstream mark of a stored version, kept for a minute; ok is false when there is no reader, the
// version is gone or the read failed.
func (e *Enforcer) versionNames(ctx context.Context, versionID int64) (v store.VersionNames, ok bool) {
	if e.o.Names == nil {
		return v, false
	}
	now := e.o.Now()
	e.mu.Lock()
	n, hit := e.names[versionID]
	e.mu.Unlock()
	if hit && now.Sub(n.at) < DedupWindow {
		return n.VersionNames, true
	}
	v, found, err := e.o.Names.VersionNames(ctx, versionID)
	if err != nil {
		e.log.WarnContext(ctx, "the blocked version could not be named", "version", versionID, "error", err)
		return store.VersionNames{}, false
	}
	if !found {
		return store.VersionNames{}, false
	}
	e.mu.Lock()
	if len(e.names) >= maxTracked {
		clear(e.names)
	}
	e.names[versionID] = namedVersion{VersionNames: v, at: now}
	e.mu.Unlock()
	return v, true
}

func (e *Enforcer) count(d Download) {
	if e.o.Metrics == nil {
		return
	}
	mode := string(vuln.EnforceBlocks)
	if !d.Block.Enforced {
		mode = string(vuln.EnforceReport)
	}
	e.o.Metrics.DownloadsBlocked.WithLabelValues(d.Format, string(d.Block.Reason), mode).Inc()
}

func (e *Enforcer) record(ctx context.Context, d Download, pkg, version string) {
	if e.o.Audit == nil {
		return
	}
	what := pkg + "@" + version
	if pkg == "" || version == "" {
		what = d.Path
	}
	if !e.first(d.Store + "\x00" + what + "\x00" + d.Source.ClientAddr) {
		return
	}
	details := map[string]any{
		"package": pkg, "version": version, "reason": string(d.Block.Reason), "enforced": d.Block.Enforced, "stored": d.Stored,
	}
	if d.Block.AdvisoryID != "" {
		details["advisory"] = d.Block.AdvisoryID
	}
	if d.Block.Missing != "" {
		details["missingData"] = string(d.Block.Missing)
	}
	if d.Block.ScanError != "" {
		details["scanError"] = d.Block.ScanError
	}
	body, err := json.Marshal(details)
	if err != nil { // cannot happen: strings and booleans
		return
	}
	outcome := audit.Denied
	if !d.Block.Enforced {
		outcome = audit.Success
	}
	e.o.Audit.Record(ctx, audit.Event{
		Type: audit.EventVulnDownloadBlocked, Actor: d.Actor, Outcome: outcome, Reason: string(d.Block.Reason), Source: d.Source,
		Subject:    audit.Subject{Kind: "repository", ID: d.RepoID, Name: d.Store},
		Repository: d.Store, Path: d.Path, Endpoint: d.Endpoint, Details: body,
	})
}

// first reports whether key has not been seen within the dedup window, and marks it seen.
func (e *Enforcer) first(key string) bool {
	now := e.o.Now()
	e.mu.Lock()
	defer e.mu.Unlock()
	if t, ok := e.seen[key]; ok && now.Sub(t) < DedupWindow {
		return false
	}
	if len(e.seen) > maxTracked {
		for k, t := range e.seen {
			if now.Sub(t) >= DedupWindow {
				delete(e.seen, k)
			}
		}
	}
	e.seen[key] = now
	return true
}

// ImagePull is a pull of one image manifest.
type ImagePull struct {
	Repo repository.Repository
	// Addressed is the repository the client addressed, which the refusal names (R-VULN-016); empty means Repo itself.
	Addressed string
	Name      string
	// Digest is the digest of the manifest about to be served, the version of its findings.
	Digest   [32]byte
	Path     string
	Actor    audit.Actor
	Source   audit.Source
	Endpoint string
}

// GateImage is the gate of a pull of an image manifest (R-VULN-015): a finding of the manifest that blocks refuses it, and with
// onMissingData block so does an image that has not been scanned against a database yet. A manifest that is no image to scan (an index,
// Docker's attestation manifest, a signature) is never scanned, so the missing-data rule does not hold it (Q-VULN-271): an index passes,
// and its platform images are pulled and gated one by one, each on its own findings and its own scan. Neither does it hold an image of a
// repository that is not covered (matchPublicAdvisories never), as for every other format. The refusal names the cause by the state of
// the image's scan (vuln.ImageMissingCause), not by advisory data.
//
// A refusal that awaits the scan of a manifest the repository holds no row of is returned with its count and its event still to write
// (errs.Unrecorded). A remote's read by digest finds out whether the manifest exists and asks again (formats/oci.md Q-OCI-70660); every other
// caller lets the refusal stand and has it recorded. A block that is only reported is recorded here.
func (e *Enforcer) GateImage(ctx context.Context, im ImagePull) error {
	if e == nil || e.o.States == nil || e.o.Images == nil {
		return nil
	}
	return e.gateImage(ctx, e.PolicyOf(im.Repo), im)
}

// gateImage is GateImage for a resolved policy.
func (e *Enforcer) gateImage(ctx context.Context, p vuln.Policy, im ImagePull) error {
	block, version, held, err := e.decideImage(ctx, p, im.Repo, im.Name, im.Digest)
	if err != nil {
		return err
	}
	addressed := im.Addressed
	if addressed == "" {
		addressed = im.Repo.Name.String()
	}
	d := Download{
		Addressed: addressed, Store: im.Repo.Name.String(), RepoID: im.Repo.ID, Format: im.Repo.Format, Path: im.Path,
		Package: im.Name, Version: version, Ecosystem: p.Ecosystem, Stored: held, Block: block, Actor: im.Actor, Source: im.Source, Endpoint: im.Endpoint,
	}
	if !held && block.AwaitsScan() && block.Refused() {
		return e.refusalOf(ctx, d, im.Name, version, errs.WithUnrecorded(func() {
			e.count(d)
			e.record(ctx, d, im.Name, version)
		}))
	}
	return e.Refuse(ctx, d)
}

// DecideImage is the verdict on a download of a stored image manifest under the repository's policy, and the version its findings are
// filed under, by which a refusal names it. It is the one decision of the registry's routes (GateImage) and of the raw view of the
// repository (/files/, R-VULN-015). It costs one read of the manifest's findings, none for a repository without a policy.
func (e *Enforcer) DecideImage(ctx context.Context, p vuln.Policy, r repository.Repository, name string, digest [32]byte) (b vuln.Block, version string, err error) {
	b, version, _, err = e.decideImage(ctx, p, r, name, digest)
	return b, version, err
}

// decideImage is DecideImage, and whether the repository holds the manifest (store.ImageVerdict.Held).
func (e *Enforcer) decideImage(ctx context.Context, p vuln.Policy, r repository.Repository, name string, digest [32]byte) (b vuln.Block, version string, held bool, err error) {
	version = "sha256:" + hex.EncodeToString(digest[:])
	if e == nil || e.o.States == nil || e.o.Images == nil || !p.Enabled {
		return vuln.Block{}, version, false, nil
	}
	repoID, err := strconv.ParseInt(r.ID, 10, 64)
	if err != nil {
		return vuln.Block{}, version, false, err
	}
	v, err := e.o.Images.Verdict(ctx, repoID, name, digest, version, p.QueryBlockMalicious())
	if err != nil {
		return vuln.Block{}, version, false, err
	}
	b = vuln.Verdict(p, v.Row, advisory.DataState{Complete: v.Detected || !v.Image || !p.Covered})
	if b.Reason == vuln.BlockMissingData {
		failed := v.ScanState == store.ImageScanFailed
		b.Missing = vuln.ImageMissingCause(e.o.States.State(advisory.EcosystemOCI).Complete, failed, v.Judged)
		if failed {
			b.ScanError, b.RetrySoon = v.ErrorCode, v.Judged == "" && v.Attempts < e.o.ImageScanAttempts && v.RetryIn <= soon
		}
	}
	return b, version, v.Held, nil
}

// Miss is a remote artifact that is about to be fetched.
type Miss struct {
	Repo repository.Repository
	// Addressed is the key of the repository the client addressed, which the refusal names (R-VULN-016); empty means Repo
	// itself.
	Addressed string
	// Package and Version are the normalized names of the format's classification; a miss without a version is no
	// download of a version and is not gated, unless AtPath.
	Package, Version string
	Path             string
	// AtPath marks a file whose version the repository's rows name by its path (servefacts.Kind.VersionAtPath): it is gated whatever its
	// name says.
	AtPath   bool
	Actor    audit.Actor
	Source   audit.Source
	Endpoint string
	// NoClient marks a fill without a client: Download.NoClient (Q-CUR-22).
	NoClient bool
	// Unstored marks a body that is not stored: no stored file will be judged, so a block on an assumed version (vuln.Block.Assumed) holds.
	Unstored bool
	// Head marks a request for the header fields alone, which stores nothing: where the verdict waits for the stored file, none comes.
	Head bool
	// Unheld marks a file whose bytes nothing holds to the row of its path: no digest is announced for it, or the repository's checksum
	// policy compares none. The row's version may then be another one than the file's.
	Unheld bool
}

// GateMiss is the gate of the remote miss (R-VULN-015 "Remote miss"): the version a path maps to is evaluated before anything
// is fetched, and the rule of the item lookup applies. It returns the refusal, or nil when the fetch may go on (also in the
// mode report, after counting the would-be block). A blocked version is not fetched, stored or served. provisional says that the stored
// file may be judged otherwise (vuln.Block.Provisional): a caller that streams the fetched file to its client holds it until then. A block
// on an assumed version (vuln.Block.Assumed) is provisional too and refuses nothing here: the stored file's own version decides, and counts.
// So is a file neither its row nor its name gives a version; a body of it that is not stored is refused while the rule is enforced, and so is
// a HEAD wherever the stored file would decide. A row's version is provisional for a file nothing holds to the row ([Miss.Unheld]).
func (e *Enforcer) GateMiss(ctx context.Context, m Miss) (provisional bool, refused error) {
	if e == nil || e.o.States == nil || m.Version == "" && !m.AtPath {
		return false, nil
	}
	return e.gate(ctx, e.PolicyOf(m.Repo), m)
}

// gate is GateMiss for a resolved policy.
func (e *Enforcer) gate(ctx context.Context, p vuln.Policy, m Miss) (provisional bool, refused error) {
	if !p.Enabled {
		return false, nil
	}
	var block vuln.Block
	unnamed := false // nothing but the stored file can settle the version, and none will be
	if e.o.Evaluator != nil {
		b, err := e.o.Evaluator.EvaluateMiss(ctx, vuln.Miss{Repo: m.Repo.Name, Format: m.Repo.Format, Name: m.Package, Version: m.Version, Path: m.Path})
		if err != nil {
			return false, err
		}
		provisional = b.Provisional
		if b.Version != "" {
			m.Package, m.Version = b.Package, b.Version // the row's: what the refusal and its record name
			provisional = provisional || m.Unheld       // and the file's own may be another one
		}
		unnamed = b.Provisional && m.Version == "" && (m.Unstored || m.Head) || b.Assumed && !m.Unstored && m.Head
		switch {
		case b.Assumed && !m.Unstored:
			provisional = true
		case b.Active():
			// The evaluation names the block; whether it is enforced is the installation's mode, not the evaluation's.
			block = vuln.Block{Reason: b.Reason, FindingID: b.FindingID, AdvisoryID: b.AdvisoryID, Enforced: p.Enforcement != vuln.EnforceReport}
		}
	}
	if !block.Active() {
		block = e.verdict(p, vuln.BlockRow{})
	}
	if !block.Active() && unnamed && p.Enforcement != vuln.EnforceReport {
		return true, versionUnknown(m)
	}
	addressed := m.Addressed
	if addressed == "" {
		addressed = m.Repo.Name.String()
	}
	return provisional, e.Refuse(ctx, Download{
		Addressed: addressed, Store: m.Repo.Name.String(), RepoID: m.Repo.ID, Format: m.Repo.Format, Path: m.Path,
		Package: m.Package, Version: m.Version, Ecosystem: p.Ecosystem, Stored: false, Block: block,
		Actor: m.Actor, Source: m.Source, Endpoint: m.Endpoint, NoClient: m.NoClient,
	})
}

// versionUnknown is the answer for a file nothing read names the version of and that is not stored, so nothing ever judges it (R-RPM-027): a 404
// with Cache-Control: no-store, as the delivery rules answer such a file (rules.FileUnknown), so that the client asks again once the
// repository has read the index that lists it. It is no block and is not recorded as one.
func versionUnknown(m Miss) error {
	return errs.E(errs.NotFound, errs.CodeNotFound,
		"The version of "+m.Path+" is not known: no index "+m.Repo.Name.String()+" has read lists the file, and its vulnerability check decides "+
			"by the version. Read the repository's index first.", errs.WithHeader("Cache-Control", "no-store"))
}

// refusal builds the 403 of R-VULN-016: the code, a text that names the package, version, repository, reason and where to
// look, the advisory and finding as extension members of the problem, and Cache-Control: no-store so that no cache keeps the
// refusal after a dismissal.
func refusal(page func(route string) string, d Download, pkg, version string, more ...errs.Option) error {
	name := pkg
	if pkg != "" && version != "" {
		name = pkg + "@" + version
	}
	if name == "" {
		name = d.Path
	}
	opts := append([]errs.Option{errs.WithHeader("Cache-Control", "no-store")}, more...)
	if d.Block.AdvisoryID != "" {
		opts = append(opts, errs.WithExtension("advisory", d.Block.AdvisoryID))
	}
	if d.Block.FindingID != "" {
		// The finding is a row of this installation: a caller of a Bastion reads the advisory, which is public, and not the finding
		// (bastion.md R-BAS-114).
		opts = append(opts, errs.WithInstallationExtension("findingId", d.Block.FindingID))
	}
	if d.Block.AwaitsScan() {
		opts = append(opts, errs.WithAwaitsScan())
	}
	text := fmt.Sprintf("Quader blocked %s in %s: %s.", name, d.Addressed, reasonText(d.Block, d.Ecosystem))
	// A caller of a Bastion reads the sentence without the link into this installation's web interface (R-BAS-114, Q-BAS-387).
	opts = append(opts, errs.WithForwardDetail(oneLine(text)))
	if l := link(page, d); l != "" {
		text += " Details: " + l
	}
	return errs.E(errs.Forbidden, d.Block.Code(), oneLine(text), opts...)
}

func reasonText(b vuln.Block, ecosystem string) string {
	var s string
	switch b.Reason {
	case vuln.BlockMalicious:
		s = "malicious package"
	case vuln.BlockTriage:
		s = "blocked in triage"
	default:
		return missingText(b, ecosystem)
	}
	if b.AdvisoryID != "" {
		s += " (" + b.AdvisoryID + ")"
	}
	return s
}

// missingText words a missing_data block by its cause (R-VULN-016): what is missing and what the client does next. An image is
// told the state of its scan, a package that its ecosystem's advisory data is not there yet.
func missingText(b vuln.Block, ecosystem string) string {
	code := ""
	if b.ScanError != "" {
		code = " (" + b.ScanError + ")"
	}
	switch b.Missing {
	case vuln.MissingImageNotScanned:
		return "the image has not been scanned for vulnerabilities yet, and the repository refuses unscanned images; try again in a minute"
	case vuln.MissingImageScanRetried:
		when := "later"
		if b.RetrySoon {
			when = "in a few minutes"
		}
		return "the vulnerability scan of the image did not finish" + code + " and is tried again, and the repository refuses unscanned images; " +
			"try again " + when + ", and ask an administrator if it stays refused"
	case vuln.MissingImageOverLimits:
		return "the image cannot be scanned for vulnerabilities, it exceeds the scanning's limits" + code +
			", and the repository refuses unscanned images; ask an administrator"
	case vuln.MissingImageUnreadable:
		return "the image cannot be scanned for vulnerabilities, its content could not be read" + code +
			", and the repository refuses unscanned images; ask an administrator"
	case vuln.MissingImageDatabase:
		return "no vulnerability database for images has been imported yet, and the repository refuses unscanned images; " +
			"try again later, and ask an administrator if it stays refused"
	}
	of := "its ecosystem"
	if ecosystem != "" {
		of = ecosystem
	}
	return "no advisory data for " + of + " has been imported yet, and the repository refuses what it cannot check; " +
		"try again later, and ask an administrator if it stays refused"
}

// link is the page the text points to: the finding when there is one; for a miss without a finding the advisory's record at its
// source, because the installation's advisory page answers the 404 of a missing advisory to whoever reads no finding of it
// (Q-VULN-341, Q-VULN-342); the report otherwise.
func link(page func(route string) string, d Download) string {
	switch {
	case d.Block.FindingID != "":
		return page("vulnerabilities/findings/" + url.PathEscape(d.Block.FindingID))
	case d.Block.AdvisoryID != "":
		return advisory.SourceIn(d.Ecosystem, d.Block.AdvisoryID).URL
	}
	return page("vulnerabilities")
}

// oneLine replaces control characters, so that a package name cannot split a header or a line of a body.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
}
