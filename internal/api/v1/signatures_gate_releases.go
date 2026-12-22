package v1

import (
	"context"
	"encoding/hex"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/signatures"
	sgate "github.com/guided-traffic/quader/internal/signatures/gate"
)

// The releases across repositories (Q-SIG-424): the installation's list of releases with its filter by signer or anchor, the releases a
// block's impact lists apart, the releases a block withdraws in the same act, and how a release names its artifact.

// SignatureReleaseLister is what the installation's list of releases needs of the store beyond SignatureGateStore.
type SignatureReleaseLister interface {
	// ReleaseHolders answers the repositories with a release; ReleasePage one page of releases (Limit+1 rows when more follow).
	ReleaseHolders(ctx context.Context) ([]signatures.Holder, error)
	ReleasePage(ctx context.Context, q signatures.ReleasesQuery) ([]signatures.ListedRelease, error)
	// ReleaseItems answers the item paths of the live stored files that hold each artifact in the repositories.
	ReleaseItems(ctx context.Context, repoIDs []int64, subjects [][32]byte) (map[int64]map[[32]byte][]string, error)
}

func signatureReleasesSpec() ListSpec {
	return ListSpec{
		Filters: []string{"repository", "signerKind", "signer", "signerIssuer", "anchor"}, Sorts: []string{"releasedAt"},
		DefaultSort: "-releasedAt",
	}
}

// releaseLister answers the store's lister, 503 without one.
func releaseLister(sv SignatureServices) (SignatureReleaseLister, error) {
	l, ok := sv.GateStore.(SignatureReleaseLister)
	if !ok || sv.Repos == nil {
		return nil, unavailable("The releases of the signature gates")
	}
	return l, nil
}

// ListAllSignatureReleases implements GET /api/v1/signatures/releases. The scope is the releases' of one repository (R-SIG-073): a holder
// of content:metadata-read reads every repository's releases, a caller with read on some repositories those of these, each as
// releaseReps names it.
func (s *Server) ListAllSignatureReleases(w http.ResponseWriter, r *http.Request, _ gen.ListAllSignatureReleasesParams) {
	ctx := r.Context()
	sv, err := s.signatureServices()
	var l SignatureReleaseLister
	if err == nil && sv.GateStore == nil {
		err = unavailable("The gate of the signatures")
	}
	if err == nil {
		l, err = releaseLister(sv)
	}
	var lq ListQuery
	if err == nil {
		lq, err = ParseList(r, signatureReleasesSpec(), s.o.API.Config)
	}
	var rq signatures.ReleasesQuery
	var by sgate.Change
	if err == nil {
		rq, by, err = releasesQuery(ctx, sv, lq)
	}
	var page Page[gen.SignatureRelease]
	if err == nil {
		page, err = s.releasesPage(ctx, r, sv, l, lq, rq, by)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	WritePage(w, r, page)
}

// releasesQuery reads the filters and the cursor (the release, the repository and the artifact of the last row read); by is the signer
// or the anchor a filter names, the zero change for none.
func releasesQuery(ctx context.Context, sv SignatureServices, lq ListQuery) (signatures.ReleasesQuery, sgate.Change, error) {
	rq := signatures.ReleasesQuery{Limit: lq.FetchLimit()}
	by, err := releasesFilterBy(lq)
	if err != nil {
		return rq, by, err
	}
	if name := lq.First("repository"); name != "" {
		key, err := qname.ParseRepo(name)
		if err != nil {
			return rq, by, refusedParam(errs.InvalidValue("repository", errs.ReasonPattern, "must be a repository name <project>/<key>"))
		}
		repo, err := sv.Repos.ByName(ctx, key)
		if err != nil {
			if errs.KindOf(err) == errs.NotFound {
				return rq, by, refusedParam(errs.InvalidValue("repository", errs.ReasonUnknown, "names no repository"))
			}
			return rq, by, err
		}
		rq.RepoID = repo.NumericID()
	}
	if lq.After != nil {
		if len(lq.After) != 3 {
			return rq, by, invalidCursor()
		}
		at, err := time.Parse(time.RFC3339Nano, lq.After[0])
		repo, ierr := strconv.ParseInt(lq.After[1], 10, 64)
		subject, herr := hex.DecodeString(lq.After[2])
		if err != nil || ierr != nil || herr != nil || len(subject) != 32 {
			return rq, by, invalidCursor()
		}
		rq.AfterAt, rq.AfterRepo, rq.AfterSubject = at, repo, [32]byte(subject)
	}
	return rq, by, nil
}

// releasesFilterBy reads the filter by signer (a kind with a value, an identity's issuer optional) or by anchor; the two exclude each other.
func releasesFilterBy(lq ListQuery) (sgate.Change, error) {
	kind, value, issuer, anchor := lq.First("signerKind"), lq.First("signer"), lq.First("signerIssuer"), lq.First("anchor")
	switch {
	case anchor != "" && (kind != "" || value != ""):
		return sgate.Change{}, refusedParam(errs.InvalidValue("anchor", errs.ReasonExactlyOne, "excludes signerKind and signer"))
	case anchor != "":
		id, err := strconv.ParseInt(anchor, 10, 64)
		if err != nil {
			return sgate.Change{}, unreadParam("anchor", errs.ReasonNumber, "must be an anchor's ID")
		}
		if id < 1 {
			return sgate.Change{}, refusedParam(errs.AtLeast("anchor", 1, errs.UnitNumber))
		}
		return sgate.Change{Anchor: id, AnchorChange: sgate.AnchorRemove}, nil
	case (kind == "") != (value == ""):
		return sgate.Change{}, refusedParam(errs.InvalidValue("signer", errs.ReasonNeedsOther, "and signerKind name a signer together"))
	case kind == "":
		if issuer != "" {
			return sgate.Change{}, refusedParam(errs.InvalidValue("signerIssuer", errs.ReasonNeedsOther, "needs signerKind identity"))
		}
		return sgate.Change{}, nil
	}
	switch gen.SignatureBlockKind(kind) {
	case gen.Fingerprint, gen.Serial, gen.Keyid, gen.Identity:
	default:
		return sgate.Change{}, refusedParam(errs.NotOneOf("signerKind", gen.Fingerprint, gen.Serial, gen.Keyid, gen.Identity))
	}
	if issuer != "" && kind != string(gen.Identity) {
		return sgate.Change{}, refusedParam(errs.InvalidValue("signerIssuer", errs.ReasonNeedsOther, "needs signerKind identity"))
	}
	return sgate.Change{Block: &sgate.Block{Kind: kind, Value: value, Issuer: issuer}}, nil
}

// releasesPage reads one page of the releases of the repositories the caller reads (readableOf). The cursor is the last row the store
// read, whether or not the caller sees it: a page of releases it reads no file of must not end the list.
func (s *Server) releasesPage(ctx context.Context, r *http.Request, sv SignatureServices, l SignatureReleaseLister, lq ListQuery, rq signatures.ReleasesQuery, by sgate.Change) (Page[gen.SignatureRelease], error) {
	holders, err := l.ReleaseHolders(ctx)
	if err != nil {
		return Page[gen.SignatureRelease]{}, err
	}
	repos := make([]repository.Repository, 0, len(holders))
	for _, h := range holders {
		repo, err := sv.Repos.ByName(ctx, qname.Repo{Project: h.ProjectKey, Key: h.RepoKey})
		if errs.KindOf(err) == errs.NotFound {
			continue
		}
		if err != nil {
			return Page[gen.SignatureRelease]{}, err
		}
		repos = append(repos, repo)
	}
	ctx, readable, err := s.readableOf(ctx, sv, repos)
	if err != nil {
		return Page[gen.SignatureRelease]{}, err
	}
	for _, repo := range readable {
		rq.RepoIDs = append(rq.RepoIDs, repo.NumericID())
	}
	slices.Sort(rq.RepoIDs)
	if (by.Block != nil || by.Anchor != 0) && len(readable) > 0 {
		if rq.Only, err = s.signedBy(ctx, sv, by, readable); err != nil {
			return Page[gen.SignatureRelease]{}, err
		}
	}
	rows, err := l.ReleasePage(ctx, rq)
	if err != nil {
		return Page[gen.SignatureRelease]{}, err
	}
	var next *string
	if len(rows) > lq.Limit {
		rows = rows[:lq.Limit]
		last := rows[len(rows)-1]
		c := lq.EncodeCursor([]string{
			last.Release.ReleasedAt.UTC().Format(time.RFC3339Nano), strconv.FormatInt(last.RepoID, 10), hex.EncodeToString(last.Release.Subject[:]),
		})
		next = &c
	}
	rels := make([]heldRelease, len(rows))
	for i, row := range rows {
		rels[i] = heldRelease{Repo: qname.Repo{Project: row.ProjectKey, Key: row.RepoKey}, Release: row.Release}
	}
	items, err := s.releaseReps(ctx, r, sv, rels)
	return Page[gen.SignatureRelease]{Items: items, NextCursor: next}, err
}

// signedBy answers the artifacts per readable repository with a release that carry a counting signature of the filter's signer or a trust
// of its anchor in the repository's view, over at most signatures.gate.preview_limit candidates.
func (s *Server) signedBy(ctx context.Context, sv SignatureServices, by sgate.Change, readable []repository.Repository) (map[int64]map[[32]byte]bool, error) {
	out := map[int64]map[[32]byte]bool{}
	if sv.Gate == nil {
		return out, nil
	}
	views := make([]sgate.Gated, 0, len(readable))
	for _, repo := range readable {
		g := sgate.Gated{Repo: files.GateRepo(repo)}
		for _, m := range repo.Members() {
			g.Members = append(g.Members, files.GateRepo(m))
		}
		views = append(views, g)
	}
	out, _, err := sv.Gate.SignedBy(ctx, by, views, sv.PreviewLimit)
	return out, err
}

// heldRelease is a release with its repository's name.
type heldRelease struct {
	Repo    qname.Repo
	Release signatures.GateRelease
}

// releaseReps answers the releases as the API shows them to the caller, each artifact named as its pages name it (Q-SIG-424): by a stored
// file of the repository (of a virtual one, of a member) that holds its bytes and whose path the caller may read in the repository, the
// question the preview and a release ask (gateReader), preferring one the format gives a version (an image's tag over its manifest by
// digest), with the package and the version of that path. A release the caller reads no such file of is left out; one no stored file holds
// any more is listed without a name to a caller who reads the repository in full (Q-SIG-505).
func (s *Server) releaseReps(ctx context.Context, r *http.Request, sv SignatureServices, rels []heldRelease) ([]gen.SignatureRelease, error) {
	out := make([]gen.SignatureRelease, 0, len(rels))
	if len(rels) == 0 {
		return out, nil
	}
	type view struct {
		ctx context.Context
		g   gateReader
	}
	views := map[qname.Repo]*view{}
	var ids []int64
	var subjects [][32]byte
	for _, rel := range rels {
		subjects = append(subjects, rel.Release.Subject)
		if _, seen := views[rel.Repo]; seen {
			continue
		}
		views[rel.Repo] = nil
		repo, err := sv.Repos.ByName(ctx, rel.Repo)
		if errs.KindOf(err) == errs.NotFound {
			continue
		}
		if err != nil {
			return nil, err
		}
		v := &view{}
		if v.ctx, v.g, err = s.gateView(ctx, r, sv, repo); err != nil {
			return nil, err
		}
		views[rel.Repo] = v
		for _, h := range releaseHolders(repo) {
			ids = append(ids, h.NumericID())
		}
	}
	var items map[int64]map[[32]byte][]string
	if l, ok := sv.GateStore.(SignatureReleaseLister); ok && len(ids) > 0 {
		var err error
		if items, err = l.ReleaseItems(ctx, ids, unique32(subjects)); err != nil {
			return nil, err
		}
	}
	for _, rel := range rels {
		v := views[rel.Repo]
		if v == nil {
			continue
		}
		rep := releaseRep(rel.Repo, rel.Release)
		rep.Format = v.g.repo.Format
		var stored bool
		var err error
		if rep.Path, rep.Package, rep.Version, stored, err = s.releaseName(v.ctx, v.g, items, rel.Release.Subject); err != nil {
			return nil, err
		}
		if rep.Path != nil || (!stored && v.g.readsAll()) {
			out = append(out, rep)
		}
	}
	return out, nil
}

// releaseHolders are the repositories whose stored files can hold a release's artifact: the repository, or a virtual one's members.
func releaseHolders(repo repository.Repository) []repository.Repository {
	if repo.Class == repository.Virtual {
		return repo.Members()
	}
	if repo.NumericID() == 0 {
		return nil
	}
	return []repository.Repository{repo}
}

// releaseName is the path, package and version that name an artifact for the caller: of the stored files that hold it and whose path the
// caller may read in the repository (gateReader.itemView), the first path a format gives a version, else the first path; nil for none.
// stored reports whether any stored file holds the artifact, read by the caller or not.
func (s *Server) releaseName(ctx context.Context, g gateReader, items map[int64]map[[32]byte][]string, subject [32]byte) (path, pkg, version *string, stored bool, err error) {
	for _, h := range releaseHolders(g.repo) {
		for _, p := range items[h.NumericID()][subject] {
			stored = true
			_, ok, err := g.itemView(ctx, h.NumericID(), p)
			if err != nil {
				return nil, nil, nil, stored, err
			}
			if !ok {
				continue
			}
			pk, v := s.classifiedPath(ctx, h.Name, p)
			if v != nil {
				return optionalText(p), pk, v, stored, nil
			}
			if path == nil {
				path, pkg = optionalText(p), pk
			}
		}
	}
	return path, pkg, nil, stored, nil
}

func unique32(ds [][32]byte) [][32]byte {
	seen := map[[32]byte]bool{}
	out := ds[:0:0]
	for _, d := range ds {
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	return out
}

// impactReleased answers the releases an impact lists apart (Q-SIG-424), each with its release, in the repositories the caller reads.
func (s *Server) impactReleased(ctx context.Context, r *http.Request, sv SignatureServices, imp sgate.Impact) ([]gen.SignatureRelease, error) {
	if len(imp.Released) == 0 {
		return []gen.SignatureRelease{}, nil
	}
	var repos []repository.Repository
	seen := map[int64]bool{}
	for _, rel := range imp.Released {
		if seen[rel.RepoID] {
			continue
		}
		seen[rel.RepoID] = true
		repo, err := sv.Repos.ByName(ctx, rel.Name)
		if errs.KindOf(err) == errs.NotFound {
			continue
		}
		if err != nil {
			return nil, err
		}
		repos = append(repos, repo)
	}
	ctx, readable, err := s.readableOf(ctx, sv, repos)
	if err != nil {
		return nil, err
	}
	read := map[int64]bool{}
	var ids []int64
	for _, repo := range readable {
		read[repo.NumericID()] = true
		ids = append(ids, repo.NumericID())
	}
	var subjects [][32]byte
	for _, rel := range imp.Released {
		if read[rel.RepoID] {
			subjects = append(subjects, rel.Subject)
		}
	}
	if len(subjects) == 0 {
		return []gen.SignatureRelease{}, nil
	}
	have, err := sv.GateStore.Releases(ctx, ids, unique32(subjects), len(ids)*len(subjects))
	if err != nil {
		return nil, err
	}
	type key struct {
		repo    int64
		subject [32]byte
	}
	byKey := map[key]signatures.GateRelease{}
	for _, rel := range have {
		byKey[key{rel.RepoID, rel.Subject}] = rel
	}
	var rels []heldRelease
	for _, ir := range imp.Released {
		if rel, ok := byKey[key{ir.RepoID, ir.Subject}]; ok && read[ir.RepoID] {
			rels = append(rels, heldRelease{Repo: ir.Name, Release: rel})
		}
	}
	return s.releaseReps(ctx, r, sv, rels)
}

// blockWithdrawals resolves the releases a block's request names for withdrawal (Q-SIG-424), each with the withdrawal's own right
// (R-SIG-070): vulnerabilities:triage (403 without it) and the read of the repository or content:metadata-read (404 without it). A
// release named twice is withdrawn once.
func (s *Server) blockWithdrawals(ctx context.Context, sv SignatureServices, body gen.NewSignatureBlock) ([]signatures.ReleaseRef, error) {
	if body.WithdrawReleases == nil || len(*body.WithdrawReleases) == 0 {
		return nil, nil
	}
	if s.o.Access == nil || sv.Repos == nil {
		return nil, errs.E(errs.Forbidden, errs.CodeForbidden, "The operation is not permitted.")
	}
	if err := s.o.Access.Require(ctx, string(authz.VulnerabilitiesTriage)); err != nil {
		return nil, err
	}
	var out []signatures.ReleaseRef
	seen := map[signatures.ReleaseRef]bool{}
	for i, w := range *body.WithdrawReleases {
		at := "/withdrawReleases/" + strconv.Itoa(i)
		key, err := qname.ParseRepo(w.Repository)
		if err != nil {
			return nil, anchorRefused(errs.InvalidValue(at+"/repository", errs.ReasonPattern, "repository must be a repository name <project>/<key>."))
		}
		d, ok := blob.ParseDigest(w.Sha256)
		if !ok {
			return nil, anchorRefused(errs.InvalidValue(at+"/sha256", errs.ReasonSHA256, "sha256 must be 64 lower-case hexadecimal digits."))
		}
		repo, err := sv.Repos.ByName(ctx, key)
		if err == nil {
			ctx, err = s.requireGateRead(ctx, sv, repo)
		}
		if err != nil {
			return nil, err
		}
		ref := signatures.ReleaseRef{RepoID: repo.NumericID(), Repository: repo.Name.String(), Subject: d}
		if !seen[ref] {
			seen[ref] = true
			out = append(out, ref)
		}
	}
	return out, nil
}
