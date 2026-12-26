package v1

import (
	"context"
	"encoding/hex"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/malware"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/signatures"
	sgate "github.com/guided-traffic/quader/internal/signatures/gate"
	"github.com/guided-traffic/quader/internal/signatures/gateset"
)

// The API of the gate per repository, stage 3 of signatures.md (R-SIG-070 to R-SIG-073): the preview before the gate is switched on, the
// impact of a change of anchors, blocks or the switch, the releases of a repository's gate and the list of refused downloads. The gate
// itself (internal/signatures/gate) judges; the store (internal/signatures/store) keeps the releases and the refusals.

// SignatureGateStore is what the operations of the gate need of the store beyond SignatureStore.
type SignatureGateStore interface {
	// Releases answers the releases of the repositories, newest first, at most limit; subjects narrow to those artifacts (none: every one).
	Releases(ctx context.Context, repoIDs []int64, subjects [][32]byte, limit int) ([]signatures.GateRelease, error)
	// Release grants a release (Conflict already_released when one passes the artifact) and records signature.release.granted.
	Release(ctx context.Context, actor audit.Actor, in signatures.GateReleaseInput) (signatures.GateRelease, error)
	// Withdraw withdraws a release (NotFound when none) and records signature.release.withdrawn, journaled.
	Withdraw(ctx context.Context, actor audit.Actor, repoID int64, repository string, subject [32]byte) error
	// RefusalHolders answers the repositories with a refused download; Refusals one page of them (Limit+1 rows when more follow).
	RefusalHolders(ctx context.Context) ([]signatures.Holder, error)
	Refusals(ctx context.Context, q signatures.RefusalsQuery) ([]signatures.Refusal, error)
	// BlobItems answers the live stored files of the repositories with the blob, at most limit, by repository and path.
	BlobItems(ctx context.Context, repoIDs []int64, blob [32]byte, limit int) ([]sgate.StoredItem, error)
}

// The bounds of the gate's operations: the releases one list answers, and how long a preview reads (R-SIG-072).
const (
	maxReleasesListed = 1000
	previewTime       = 10 * time.Second
)

// gateServices answers the services of an operation of the gate: 503 without the store, 409 signatures_not_enabled while the signatures
// are off (no gate exists then, R-SIG-064).
func (s *Server) gateServices() (SignatureServices, error) {
	sv, err := s.signatureServices()
	if err != nil {
		return sv, err
	}
	if sv.GateStore == nil || sv.Repos == nil {
		return sv, unavailable("The gate of the signatures")
	}
	if !sv.Enabled || !sv.Gate.Enabled() {
		return sv, errs.E(errs.Conflict, errs.CodeSignaturesNotEnabled,
			"config.signatures.enabled is false in the Helm configuration: no repository's gate applies.")
	}
	return sv, nil
}

// gateRepository resolves a repository an operation of the gate names, and refuses one whose gate cannot be on: a Debian repository and
// a system repository of upstream (422 not_applicable, R-SIG-061).
func gateRepository(ctx context.Context, sv SignatureServices, name qname.Repo) (repository.Repository, error) {
	repo, err := sv.Repos.ByName(ctx, name)
	if err != nil {
		return repo, err
	}
	if repo.Format == "deb" || repo.Upstream.System() {
		return repo, errs.E(errs.Unprocessable, errs.CodeNotApplicable,
			"This repository has no signature gate: a Debian repository's packages carry no publisher's signature, and a system repository serves the product's own content.")
	}
	return repo, nil
}

// readableOf answers those of the repositories the caller reads, in full or in part, or all of them for a holder of
// content:metadata-read (malware's scope of finds, R-MAL-022): the read of the releases and the second half of the permission of a
// release (the triage rule of R-VULN-013). A virtual repository stores no rows of its own, so its read is the repository's read as its
// listing decides it (Q-SIG-503).
func (s *Server) readableOf(ctx context.Context, sv SignatureServices, repos []repository.Repository) (context.Context, []repository.Repository, error) {
	var holders []malware.Holder
	var virtual []qname.Repo
	for _, r := range repos {
		if r.Class == repository.Virtual {
			virtual = append(virtual, r.Name)
		} else {
			holders = append(holders, malware.Holder{RepoID: r.NumericID(), ProjectKey: r.Name.Project, RepoKey: r.Name.Key})
		}
	}
	read := map[qname.Repo]bool{}
	if len(holders) > 0 {
		var sc *malwareScope
		var err error
		if ctx, sc, err = s.malwareScopeOf(ctx, sv.Decider, sv.Repos, holders); err != nil {
			return ctx, nil, err
		}
		for _, h := range holders {
			read[qname.Repo{Project: h.ProjectKey, Key: h.RepoKey}] = sc.reads(h.RepoID)
		}
	}
	if len(virtual) > 0 {
		var acc *edge.Access
		var err error
		if ctx, acc, err = requestHolder(ctx, sv.Decider, virtual...); err != nil {
			return ctx, nil, err
		}
		if acc == nil {
			return ctx, nil, errNoDecisionPoint()
		}
		readable, err := acc.Readable(ctx, virtual)
		if err != nil {
			return ctx, nil, err
		}
		for _, k := range readable {
			read[k] = true
		}
	}
	var out []repository.Repository
	for _, r := range repos {
		if read[r.Name] {
			out = append(out, r)
		}
	}
	return ctx, out, nil
}

// requireGateRead answers 404 unless the caller reads the repository or holds content:metadata-read (readableOf).
func (s *Server) requireGateRead(ctx context.Context, sv SignatureServices, repo repository.Repository) (context.Context, error) {
	ctx, readable, err := s.readableOf(ctx, sv, []repository.Repository{repo})
	if err != nil {
		return ctx, err
	}
	if len(readable) != 1 {
		return ctx, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no repository is named "+strconv.Quote(repo.Name.String()))
	}
	return ctx, nil
}

// gateReader is a repository's gate as the API judges it for the caller (R-SIG-065): the repository and, for a virtual repository whose
// gate admits the caller, the members the caller reads in full or in part. An item counts, and a member counts for it, exactly where the caller may read the item's
// path through the repository, the question the download asks (Files.ReadsThrough), so the preview and a release of every class decide as
// the pull does (Q-SIG-502, Q-SIG-503, Q-SIG-504). A holder of content:metadata-read pulls nothing; it reads a path where its metadata read
// admits it.
type gateReader struct {
	repo    repository.Repository
	gr      sgate.Repo
	members []repository.Repository
	// metadata marks a holder of content:metadata-read; scope is the caller's read of the repository, or of a virtual one's members.
	metadata bool
	scope    *malwareScope
	files    *files.Service
	// caller is the caller as the files service decides it, resolved once at its first use.
	caller func() (files.Caller, error)
}

// gateView is the repository's gate for the caller (gateReader).
func (s *Server) gateView(ctx context.Context, r *http.Request, sv SignatureServices, repo repository.Repository) (context.Context, gateReader, error) {
	g := gateReader{repo: repo, gr: files.GateRepo(repo), files: s.o.Files}
	read := []repository.Repository{repo}
	if repo.Class == repository.Virtual {
		read = repo.Members()
	}
	holders := make([]malware.Holder, len(read))
	for i, m := range read {
		holders[i] = malware.Holder{RepoID: m.NumericID(), ProjectKey: m.Name.Project, RepoKey: m.Name.Key}
	}
	var err error
	if ctx, g.scope, err = s.malwareScopeOf(ctx, sv.Decider, sv.Repos, holders); err != nil {
		return ctx, g, err
	}
	keys := []qname.Repo{repo.Name}
	gate := true
	if repo.Class == repository.Virtual {
		// The pull asks the read of the virtual repository itself before any member (authorization.md R-AUTHZ-009 rule 1): a caller its
		// gate refuses reads no member through it (Q-SIG-509).
		var readable []repository.Repository
		if ctx, readable, err = s.readableOf(ctx, sv, []repository.Repository{repo}); err != nil {
			return ctx, g, err
		}
		gate = len(readable) == 1
	}
	for _, m := range read {
		if repo.Class == repository.Virtual && gate && g.scope.reads(m.NumericID()) {
			g.members = append(g.members, m)
			keys = append(keys, m.Name)
		}
	}
	at := ctx
	g.caller = sync.OnceValues(func() (files.Caller, error) { return s.filesCallerFor(r.WithContext(at), keys...) })
	g.metadata, err = s.holds(ctx, string(authz.ContentMetadataRead))
	return ctx, g, err
}

// readsAll reports whether the caller reads in full every repository whose stored files hold the repository's items: the repository, or
// each member of a virtual one.
func (g gateReader) readsAll() bool {
	for _, h := range releaseHolders(g.repo) {
		if !g.scope.all[h.NumericID()] {
			return false
		}
	}
	return true
}

// gateMembers are the members as the gate takes them.
func (g gateReader) gateMembers() []sgate.Repo {
	out := make([]sgate.Repo, len(g.members))
	for i, m := range g.members {
		out[i] = files.GateRepo(m)
	}
	return out
}

// reads reports whether the caller may read the path of the repository m through the repository g.repo (m itself for a repository that is
// not virtual).
func (g gateReader) reads(ctx context.Context, m repository.Repository, path string) (bool, error) {
	if g.metadata {
		if key, part := g.scope.part[m.NumericID()]; part {
			ok, err := g.scope.partPaths(ctx, key, []string{path})
			return err == nil && ok[0], err
		}
		return g.scope.all[m.NumericID()], nil
	}
	if g.files == nil {
		return false, unavailable("The files service")
	}
	c, err := g.caller()
	if err != nil {
		return false, err
	}
	return g.files.ReadsThrough(ctx, c, g.repo, m, path)
}

// through answers the repositories the caller may read the path in through the repository, as the download asks it: of a virtual
// repository the members whose attachments its gate reads for an item at the path (R-SIG-065), of any other the repository itself or none
// (Q-SIG-504).
func (g gateReader) through(ctx context.Context, path string) ([]sgate.Repo, error) {
	if g.repo.Class != repository.Virtual {
		ok, err := g.reads(ctx, g.repo, path)
		if err != nil || !ok {
			return nil, err
		}
		return []sgate.Repo{g.gr}, nil
	}
	var out []sgate.Repo
	for _, m := range g.members {
		ok, err := g.reads(ctx, m, path)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, files.GateRepo(m))
		}
	}
	return out, nil
}

// kept reports whether the holder keeps its item at the path from the caller, read through the repository: a request's examination stored
// it or a global claim covers its name (malware_scope_kept.go, Q-MAL-178, Q-MAL-26850). It is asked of the item and not in through, which names the
// members whose attachments the pull's gate reads.
func (g gateReader) kept(ctx context.Context, holder int64, path string) (bool, error) {
	var via *repository.Repository
	if g.repo.Class == repository.Virtual {
		via = &g.repo
	}
	return g.scope.withholds(ctx, malware.Item{RepoID: holder, Path: path}, via)
}

// itemView answers the members the gate reads for a stored item of the holder at the path (none for a repository that is not virtual),
// and whether the caller reads the item at all: when the holder is among the repositories through answers and does not keep it.
func (g gateReader) itemView(ctx context.Context, holder int64, path string) ([]sgate.Repo, bool, error) {
	ms, err := g.through(ctx, path)
	ok := slices.ContainsFunc(ms, func(m sgate.Repo) bool { return m.ID == holder })
	if ok && err == nil {
		var kept bool
		kept, err = g.kept(ctx, holder, path)
		ok = !kept
	}
	if g.repo.Class != repository.Virtual {
		ms = nil
	}
	return ms, ok, err
}

// ---- the preview (R-SIG-072)

// PreviewRepositorySignatureGate implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/signatures/preview.
func (s *Server) PreviewRepositorySignatureGate(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey, params gen.PreviewRepositorySignatureGateParams) {
	ctx := r.Context()
	sv, err := s.gateServices()
	var repo repository.Repository
	if err == nil {
		repo, err = gateRepository(ctx, sv, qname.Repo{Project: projectKey, Key: repoKey})
	}
	setting := repo.SignatureGate()
	if err == nil && params.Anchors != nil {
		setting.Anchors, err = previewAnchors(*params.Anchors)
	}
	var g gateReader
	if err == nil {
		ctx, g, err = s.gateView(ctx, r, sv, repo)
	}
	var p sgate.Preview
	if err == nil {
		setting.OnlyVerified = true
		g.gr.Setting = setting
		p, err = sv.Gate.Preview(ctx, sgate.PreviewRequest{
			Repo: g.gr, Members: g.gateMembers(), Limit: sv.PreviewLimit, Deadline: time.Now().Add(previewTime), Through: g.through,
			Kept: g.kept,
		})
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, s.previewRep(ctx, p))
}

// previewAnchors reads the parameter anchors: references "<scope>/<key>" separated by commas, at most gateset.MaxAnchors, none twice;
// empty is any anchor.
func previewAnchors(v string) ([]string, error) {
	out := []string{}
	if strings.TrimSpace(v) == "" {
		return out, nil
	}
	for _, ref := range strings.Split(v, ",") {
		ref = strings.TrimSpace(ref)
		if _, _, ok := gateset.ParseRef(ref); !ok {
			return nil, refusedParam(errs.InvalidValue("anchors", errs.ReasonPattern, "must be references <scope>/<key> separated by commas"))
		}
		for _, have := range out {
			if have == ref {
				return nil, refusedParam(errs.Duplicate("anchors", "names "+ref+" twice"))
			}
		}
		out = append(out, ref)
	}
	if len(out) > gateset.MaxAnchors {
		return nil, refusedParam(errs.AtMost("anchors", gateset.MaxAnchors, errs.UnitEntries))
	}
	return out, nil
}

func (s *Server) previewRep(ctx context.Context, p sgate.Preview) gen.SignatureGatePreview {
	out := gen.SignatureGatePreview{
		Examined: p.Examined, Complete: p.Complete, Artifacts: p.Artifacts, Pass: p.Pass, Pending: p.Pending,
		Refused: gen.SignatureGateRefusedCounts{
			Missing: p.Refused[sgate.ReasonMissing], Untrusted: p.Refused[sgate.ReasonUntrusted], NotChosen: p.Refused[sgate.ReasonNotChosen],
			Invalid: p.Refused[sgate.ReasonInvalid], Blocked: p.Refused[sgate.ReasonBlocked], NotChecked: p.Refused[sgate.ReasonNotChecked],
		},
		Examples: make([]gen.SignatureGateExample, 0, len(p.Examples)),
	}
	for _, e := range p.Examples {
		pkg, version := s.classifiedPath(ctx, e.Holder.Name, e.Path)
		out.Examples = append(out.Examples, gen.SignatureGateExample{
			Repository: e.Holder.Name.String(), Path: e.Path, Package: pkg, Version: version, Reason: gen.SignatureGateReason(e.Reason),
		})
	}
	return out
}

// classifiedPath is the package and the version the repository's format gives a path (the files classifier), nil for none.
func (s *Server) classifiedPath(ctx context.Context, repo qname.Repo, path string) (pkg, version *string) {
	if s.o.Files == nil || path == "" {
		return nil, nil
	}
	c := s.o.Files.Classified(ctx, authz.Coordinate{Repository: repo, Path: path})
	return optionalText(c.Package), optionalText(c.Version)
}

// ---- the releases (R-SIG-070)

// ListSignatureReleases implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/signatures/releases.
func (s *Server) ListSignatureReleases(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey) {
	ctx := r.Context()
	sv, err := s.signatureServices()
	if err == nil && (sv.GateStore == nil || sv.Repos == nil) {
		err = unavailable("The gate of the signatures")
	}
	var repo repository.Repository
	if err == nil {
		repo, err = sv.Repos.ByName(ctx, qname.Repo{Project: projectKey, Key: repoKey})
	}
	if err == nil {
		ctx, err = s.requireGateRead(ctx, sv, repo)
	}
	var rels []signatures.GateRelease
	if err == nil {
		rels, err = sv.GateStore.Releases(ctx, []int64{repo.NumericID()}, nil, maxReleasesListed)
	}
	held := make([]heldRelease, len(rels))
	for i, rel := range rels {
		held[i] = heldRelease{Repo: repo.Name, Release: rel}
	}
	var out gen.SignatureReleaseList
	if err == nil {
		out.Items, err = s.releaseReps(ctx, r, sv, held)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, out)
}

// releaseRep is a release without the name of its artifact, which releaseReps adds. Who released it, and the reason, are told only where
// names is set, which is internalCaller (Q-MAL-179).
func releaseRep(repo qname.Repo, rel signatures.GateRelease, names bool) gen.SignatureRelease {
	return gen.SignatureRelease{
		Repository: repo.String(), Sha256: hex.EncodeToString(rel.Subject[:]), Reason: nameFor(names, rel.Reason),
		RefusedReason: gen.SignatureGateRefusedReason(rel.RefusedReason), ReleasedBy: nameFor(names, rel.ReleasedByName), ReleasedAt: rel.ReleasedAt,
	}
}

// releaseTarget resolves the repository of a write of a release and checks the second half of its permission: vulnerabilities:triage
// is the operation's declaration, the read of the repository or content:metadata-read is asked here (404 without it).
func (s *Server) releaseTarget(ctx context.Context, projectKey, repoKey string) (context.Context, SignatureServices, repository.Repository, error) {
	sv, err := s.gateServices()
	var repo repository.Repository
	if err == nil {
		repo, err = gateRepository(ctx, sv, qname.Repo{Project: projectKey, Key: repoKey})
	}
	if err == nil {
		ctx, err = s.requireGateRead(ctx, sv, repo)
	}
	return ctx, sv, repo, err
}

// CreateSignatureRelease implements POST /api/v1/projects/{projectKey}/repositories/{repoKey}/signatures/releases.
func (s *Server) CreateSignatureRelease(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey) {
	ctx, sv, repo, err := s.releaseTarget(r.Context(), projectKey, repoKey)
	var body gen.SignatureReleaseRequest
	if err == nil {
		err = DecodeJSON(w, r, &body, s.bodyLimit())
	}
	var d blob.Digest
	if err == nil {
		var ok bool
		if d, ok = blob.ParseDigest(body.Sha256); !ok {
			err = errs.E(errs.Invalid, errs.CodeValidation, "sha256 must be 64 lower-case hexadecimal digits.",
				errs.WithFields(errs.InvalidValue("/sha256", errs.ReasonSHA256, "64 lower-case hexadecimal digits")))
		}
	}
	if err == nil && !validReleaseReason(body.Reason) {
		err = errs.E(errs.Invalid, errs.CodeValidation, "reason must be 1 to 1000 characters of text.",
			errs.WithFields(releaseReasonField(body.Reason)))
	}
	var refused string
	if err == nil {
		refused, err = s.releasable(ctx, r, sv, repo, d)
	}
	var rel signatures.GateRelease
	if err == nil {
		rel, err = sv.GateStore.Release(ctx, signatureActor(r), signatures.GateReleaseInput{
			RepoID: repo.NumericID(), Repository: repo.Name.String(), Subject: d, Reason: body.Reason, RefusedReason: refused,
		})
	}
	var reps []gen.SignatureRelease
	if err == nil {
		reps, err = s.releaseReps(ctx, r, sv, []heldRelease{{Repo: repo.Name, Release: rel}})
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	// The check found a file the caller reads; one removed since names the release by nothing.
	out := releaseRep(repo.Name, rel, internalCaller(ctx))
	out.Format = repo.Format
	if len(reps) == 1 {
		out = reps[0]
	}
	writeJSON(w, r, http.StatusCreated, out)
}

// releasable decides whether the repository's gate passes the artifact (R-SIG-070): it judges the stored items with the digest that the
// caller reads, each as the gate switched on with the stored anchors (Q-SIG-196) and, through a virtual repository, over the members the
// caller reads its path through (Q-SIG-503), and answers the reason of the first that does not pass, "pending" for one that waits
// (Q-SIG-197). 404 when the repository holds no item with the digest that the caller reads, 409 already_released when a release passes
// it, 409 nothing_to_release when the gate passes every such item.
func (s *Server) releasable(ctx context.Context, r *http.Request, sv SignatureServices, repo repository.Repository, d blob.Digest) (string, error) {
	have, err := sv.GateStore.Releases(ctx, []int64{repo.NumericID()}, [][32]byte{d}, 1)
	if err != nil {
		return "", err
	}
	if len(have) > 0 {
		return "", errs.E(errs.Conflict, errs.CodeAlreadyReleased,
			"A release already passes this artifact in this repository; withdraw it first to grant another.")
	}
	ctx, g, err := s.gateView(ctx, r, sv, repo)
	if err != nil {
		return "", err
	}
	holders := map[int64]repository.Repository{repo.NumericID(): repo}
	if repo.Class == repository.Virtual {
		holders = map[int64]repository.Repository{}
		for _, m := range g.members {
			holders[m.NumericID()] = m
		}
	}
	its, err := sv.GateStore.BlobItems(ctx, slices.Collect(maps.Keys(holders)), d, maxReleaseItems)
	if err != nil {
		return "", err
	}
	g.gr.Setting.OnlyVerified = true
	read := false
	for _, it := range its {
		members, ok, err := g.itemView(ctx, it.RepoID, it.Path)
		if err != nil {
			return "", err
		}
		if !ok {
			continue
		}
		read = true
		item := sgate.AssessItem{Holder: files.GateRepo(holders[it.RepoID]), Path: it.Path, Blob: d}
		got, err := sv.Gate.Assess(ctx, sgate.Assessment{Repo: g.gr, Members: members, Items: []sgate.AssessItem{item}})
		if err != nil {
			return "", err
		}
		switch a := got[0]; {
		case !a.Artifact || a.Outcome == sgate.Pass:
		case a.Outcome == sgate.Pending:
			return refusedPending, nil
		default:
			return string(a.Reason), nil
		}
	}
	if !read {
		return "", errs.E(errs.NotFound, errs.CodeNotFound, "The repository holds no stored file with this SHA-256.")
	}
	return "", errs.E(errs.Conflict, errs.CodeNothingToRelease,
		"The repository's signature gate passes this artifact: a release is for an artifact the gate refuses or holds pending.")
}

// maxReleaseItems bounds the stored items with an artifact's digest that a release judges (Q-SIG-503).
const maxReleaseItems = 100

// refusedPending is the reason of an artifact that waits for a check (R-SIG-068, R-SIG-073).
const refusedPending = "pending"

// DeleteSignatureRelease implements DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/signatures/releases/{sha256}.
func (s *Server) DeleteSignatureRelease(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey, sha256 string) {
	ctx, sv, repo, err := s.releaseTarget(r.Context(), projectKey, repoKey)
	var d blob.Digest
	if err == nil {
		d, err = parseMalwareDigest(sha256)
	}
	if err == nil {
		err = sv.GateStore.Withdraw(ctx, signatureActor(r), repo.NumericID(), repo.Name.String(), d)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
