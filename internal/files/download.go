package files

import (
	"cmp"
	"context"
	"io"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/malware/gate"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	rulestore "github.com/guided-traffic/quader/internal/remotecuration/rules/store"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/servefacts"
	"github.com/guided-traffic/quader/internal/sidecar"
	sgate "github.com/guided-traffic/quader/internal/signatures/gate"
	"github.com/guided-traffic/quader/internal/vuln/enforce"
)

// Resolved is the answer of Stat: what the request path resolved to, from
// PostgreSQL alone (R-STOR-012: HEAD and conditional requests never reach the
// object store).
type Resolved struct {
	Repo repository.Repository
	// Item is the file, or the folder when IsFolder.
	Item     items.Item
	IsFolder bool
	// Decided reports whether every check of a stored file that applies passed at its first decision on a decided state
	// (sgate.Serve.RunDecided), the condition of a handover per blob (storage.md R-STOR-095 step 3); false for a folder.
	Decided bool
	// Sidecar is set when the path holds no item and is the checksum file of the file Item (storage.md R-STOR-010): the answer is
	// [SidecarBody], not the file.
	Sidecar sidecar.Algorithm
	// ResolvedFrom names the member of a virtual repository whose file a read through it serves (throughMembers), as
	// Quader-Resolved-From names it (R-REPO-019); "" for a read of the repository's own item and on an endpoint with
	// exposure rules, where no answer names it (R-EP-018). Repo is the member in every case.
	ResolvedFrom string
}

// Stat resolves a GET or HEAD of /files/ (R-ARCH-011 steps 4 to 6): `read` on the
// coordinate the format gives the path (R-EP-014) is decided before the item is
// looked up, a path that the repository's patterns do not admit is a missing path
// (R-GENERIC-007, R-REPO-005), and a blob whose object is missing or damaged is
// refused (R-STOR-012). A file of a virtual repository is the file it serves, from
// what its members store (throughMembers, Q-STOR-795, Q-STOR-21500). A folder is
// returned as a folder; the caller renders its index. The root of the repository is a
// folder. A refusal by delivery rules is recorded when it is the answer.
func (s *Service) Stat(ctx context.Context, c Caller, repoKey qname.Repo, p repository.Cleaned) (Resolved, error) {
	kind := authz.KindArtifact
	if p.Folder {
		kind = authz.KindMetadata
	}
	t := s.locate(ctx, repoKey, p.Path, p.Folder)
	if _, err := c.decide(ctx, repoKey, p.Path, t.class, kind, authz.Read); err != nil {
		return Resolved{}, err
	}
	repo, err := t.resolved(true)
	if err != nil {
		return Resolved{}, err
	}
	if !admits(repo, p.Path, p.Folder, t.class) {
		return Resolved{}, notFound()
	}
	if p.Path == "" {
		return Resolved{Repo: repo, Item: items.Root(repoKey, repo.CreatedAt, repo.UpdatedAt), IsFolder: true}, nil
	}
	if p.Folder && s.mergesMembers(repo) {
		// The virtual repository holds no folder of its own: its listing asks the members, and is the 404 when none that the caller
		// may read holds the folder (R-STOR-017, Q-STOR-719).
		return Resolved{Repo: repo, Item: items.Item{Repository: repoKey, Path: p.Path, Kind: items.KindFolder}, IsFolder: true}, nil
	}
	var res Resolved
	if repo.Class == repository.Virtual && !p.Folder {
		res, err = s.throughMembers(ctx, c, repoKey, repo, p, t.class)
	} else {
		res, err = s.ownItem(ctx, c, repoKey, repo, p, t.class)
	}
	if rf, ok := rules.RefusalOf(err); ok {
		s.refusals.Refused(ctx, rf, rulestore.RefusalContext{Actor: c.Actor, Source: c.Source, Endpoint: c.Subject.Endpoint})
	}
	return res, err
}

// ownItem resolves a read of an item the repository itself holds. The lookup reads the block of the version itself (R-VULN-015) and the
// rows the format's serve check decides on (R-ARCH-027). What is kept from the caller (kept) reads as a path that holds nothing: the 404
// of a missing path, before the gates, whose refusals (not allowed, malware found) would say that it is stored.
func (s *Service) ownItem(ctx context.Context, c Caller, repoKey qname.Repo, repo repository.Repository, p repository.Cleaned, class PathClass) (Resolved, error) {
	it, found, err := s.keptFrom(c, repo, nil, serves).live(ctx, s.liveRef(repo, p.Path, true), p.Path)
	switch {
	case err != nil:
		return Resolved{}, err
	case !found:
		return s.nothingAt(ctx, c, repoKey, repo, p, class)
	case p.Folder && it.Kind != items.KindFolder:
		return Resolved{}, s.noFile(ctx, c, repoKey, p, class)
	}
	return s.resolve(ctx, c, repoKey, repo, p, served{repo: repo, item: it, class: class})
}

// throughMembers resolves a read of a file through the virtual repository v: the first of the items it can answer (servingItems) that
// passes its own checks, each decided as a read through v, of what the member stores (R-STOR-012, Q-STOR-795). An item that does not
// pass lets the walk go on or ends it by the one rule of every format (memberWalk, R-REPO-019 step 7, Q-STOR-21500). When none serves,
// the answer is the first failure, then the first refusal, then the 404 of a missing path. A member's answer names the member, except to a
// caller of an endpoint with exposure rules, who reads it as the virtual repository's (Caller.asAddressed).
func (s *Service) throughMembers(ctx context.Context, c Caller, repoKey qname.Repo, v repository.Repository, p repository.Cleaned, class PathClass) (Resolved, error) {
	var walk memberWalk
	for sv, err := range s.servingItems(ctx, c, v, p.Path, true) {
		if err != nil {
			return Resolved{}, err
		}
		res, err := s.resolve(ctx, c, repoKey, v, p, sv)
		if err == nil || !walk.passes(ctx, sv.repo, err) {
			return res, c.asAddressed(repoKey, err)
		}
	}
	if err := cmp.Or(walk.failure, walk.refusal); err != nil {
		return Resolved{}, c.asAddressed(repoKey, err)
	}
	return s.nothingAt(ctx, c, repoKey, v, p, class)
}

// asAddressed words a member's refusal or failure as the answer of the virtual repository repo for a caller of an endpoint with exposure
// rules (errs.AsAddressed, R-EP-018); the refusal's record still reads the member's rule, from the cause.
func (c Caller) asAddressed(repo qname.Repo, err error) error {
	if !c.Subject.ExposureRules {
		return err
	}
	return errs.AsAddressed(err, repo.String())
}

// memberWalk is what a read through a virtual repository keeps of the members that hold the file and did not serve it: the first failure
// and the first refusal.
type memberWalk struct{ failure, refusal error }

// passes reports whether the read goes on past the member that answered err, by the lists every format's walk asks (errs.IsMemberMiss,
// errs.IsMemberFailure, errs.IsHeldBack): past a local member at a miss, past a remote one also at a failed check or a lost object of its
// stored copy, which is its upstream's again, and at an item its format holds back. A local member's failure is its answer: that is data
// loss. Any other answer ends the walk, the virtual repository's own item is no member's, and a request that ended asks no one further.
func (w *memberWalk) passes(ctx context.Context, m repository.Repository, err error) bool {
	remote := m.Class == repository.Remote
	if !remote && m.Class != repository.Local {
		return false
	}
	switch {
	case errs.IsMemberMiss(err), remote && errs.IsHeldBack(err):
		if errs.IsRuleRefusal(err) || errs.IsHeldBack(err) {
			w.refusal = cmp.Or(w.refusal, err)
		}
		return true
	case remote && errs.IsMemberFailure(err) && ctx.Err() == nil:
		w.failure = cmp.Or(w.failure, err)
		return true
	}
	return false
}

// nothingAt is the answer of a read of a path at which no item is served to the caller: the checksum file of a file (sidecarRead), else
// the 404 of a missing path.
func (s *Service) nothingAt(ctx context.Context, c Caller, repoKey qname.Repo, repo repository.Repository, p repository.Cleaned, class PathClass) (Resolved, error) {
	if res, ok, err := s.sidecarRead(ctx, c, repoKey, repo, p); ok || err != nil {
		return res, err
	}
	if repo.Class == repository.Local {
		// A local repository that holds nothing at the path holds nothing for any subject (R-BAS-013).
		bastionmain.NoteMissing(ctx)
	}
	return Resolved{}, s.noFile(ctx, c, repoKey, p, class)
}

// resolve is the answer of a read of addressed at the path with the item sv: the folder, or the file once every check of a stored file
// passes.
func (s *Service) resolve(ctx context.Context, c Caller, repoKey qname.Repo, addressed repository.Repository, p repository.Cleaned, sv served) (Resolved, error) {
	holder, it := sv.repo, sv.item
	if it.Kind == items.KindFolder {
		if !p.Folder {
			// A folder addressed without its slash is redirected to its listing only for a caller who may list it; for any other it
			// is the 404 of a missing path, after the same lookup and the same question (R-GENERIC-018, Q-GENERIC-6).
			if ok, err := c.mayList(ctx, repoKey, p.Path, sv.class); err != nil || !ok {
				bastionmain.NoteUnknown(ctx)
				if err != nil {
					return Resolved{}, err
				}
				c.refused()
				return Resolved{}, notFound()
			}
		}
		return Resolved{Repo: holder, Item: it, IsFolder: true}, nil
	}
	// A blob marked missing is looked for again once per interval, and served when its object is back (Q-STOR-153).
	it, err := s.items.Usable(ctx, it)
	if err != nil {
		return Resolved{}, err
	}
	// A format keeps a say about its own items on this raw view too (R-ARCH-008
	// "Serve-time check"): npm's tombstoned tarball is a 404 here as on its route.
	if s.formats != nil {
		if err := s.formats.ServeCheck(ctx, holder, it); err != nil {
			return Resolved{}, err
		}
	}
	// The checks of a stored item, after authorization and the format's own check, so that a version the caller may not read
	// stays a 404 and a tombstoned one the format's: the malware gate (R-MAL-013; every file of /files/ is a download), the block of the
	// vulnerability scanning (R-VULN-015), the delivery rules (R-CUR-003) and the gate of signatures (R-SIG-064), decided together before
	// one wait (R-SIG-069).
	srv, err := s.serveOf(ctx, c, repoKey, addressed, holder, it, sv.class)
	if err != nil {
		return Resolved{}, err
	}
	decided, err := srv.RunDecided(ctx)
	if err != nil {
		return Resolved{}, err
	}
	return Resolved{Repo: holder, Item: it, Decided: decided, ResolvedFrom: sv.from(c, addressed)}, nil
}

// Folder reports whether a path asked without its trailing slash names a folder the caller may list (R-STOR-017): a folder of the
// repository's own items, or of a virtual repository whose listing merges its members the same folder of a member the caller may list
// (Q-STOR-719, listedMembers). It is the question of a read that found no file at the path, whose answer is then the 301 to the listing,
// as Stat answers it for a local repository (formats/generic.md R-GENERIC-029). A path the caller may not list, a repository it may not
// read and one that is disabled answer false; nothing is audited or counted.
func (s *Service) Folder(ctx context.Context, c Caller, repoKey qname.Repo, path string) (bool, error) {
	if path == "" {
		return false, nil
	}
	t := s.locate(ctx, repoKey, path, true)
	repo, err := t.resolved(true)
	if errs.KindOf(err) == errs.NotFound {
		return false, nil // a missing or disabled repository, or one the caller may not read: the route's 404 stands
	}
	if err != nil || !admits(repo, path, true, t.class) {
		return false, err
	}
	if ok, err := c.mayList(ctx, repoKey, path, t.class); err != nil || !ok {
		return false, err
	}
	if s.mergesMembers(repo) {
		members, err := s.listedMembers(ctx, c, repo, path)
		return len(members) > 0, err
	}
	it, found, err := s.keptFrom(c, repo, nil, serves).live(ctx, items.RepoOf(repo), path)
	return err == nil && found && it.Kind == items.KindFolder, err
}

// noFile is the answer of a read that found no file at the path: the 404 of a missing path. A file's read that the caller may not list
// at counts as a refused request, as a refused listing does (R-LIM-008): a walk of guessed paths through an unlisted repository is
// refused requests, not misses of a readable repository (R-GENERIC-018, Q-LIM-7). The question is asked for every repository, so
// the work of a miss does not depend on the setting.
func (s *Service) noFile(ctx context.Context, c Caller, repoKey qname.Repo, p repository.Cleaned, class PathClass) error {
	if p.Folder {
		return notFound() // a listing was decided as one already
	}
	ok, err := c.mayList(ctx, repoKey, p.Path, class)
	if err != nil {
		return err
	}
	if !ok {
		c.refused()
	}
	return notFound()
}

// serveOf is the decision of the checks of a stored file of /files/ for the caller (sgate.Serve), built once for Stat, which runs it,
// and for Hold, which asks it, so that the two cannot drift apart. addressed is the repository the request names, holder the one that
// stores the item: the same, or a member of a virtual addressed. The holder's policy of the vulnerability scanning and its delivery
// rules decide (R-VULN-015, R-CUR-003); the malware gate is strict when either repository says so (Q-MAL-32), and the signature gate
// of either applies (R-SIG-065).
func (s *Service) serveOf(ctx context.Context, c Caller, repoKey qname.Repo, addressed, holder repository.Repository, it items.Item, class PathClass) (sgate.Serve, error) {
	of, err := s.vulnOf(ctx, holder, it)
	if err != nil {
		return sgate.Serve{}, err
	}
	of.Addressed, of.Actor, of.Source, of.Endpoint = repoKey.String(), c.Actor, c.Source, c.Subject.Endpoint
	srv := sgate.Serve{Enforce: s.enforce, VulnOf: of}
	if s.malware.Enabled() {
		srv.Malware = s.malware
		srv.MalwareOf = gate.Download{
			Addressed: repoKey, HolderID: holder.NumericID(), Path: it.Path, Digest: it.Digest, Size: it.Size, Generated: it.Generated,
			System: holder.Upstream.System(), Verdict: it.Malware, Strict: s.malware.Strict(holder.MalwareOnlyChecked(), addressed.MalwareOnlyChecked()),
			Arrived: c.Received, Actor: c.Actor, Source: c.Source, Endpoint: c.Subject.Endpoint,
		}
	}
	if s.sigs.Enabled() {
		ar, hr := GateRepo(addressed), GateRepo(holder)
		srv.Signatures = s.sigs
		srv.SignaturesOf = sgate.Download{
			Addressed: ar, Holder: hr, Members: []sgate.Repo{hr}, Path: it.Path, Blob: it.Digest, Generated: it.Generated, Arrived: c.Received,
			Actor: c.Actor, Source: c.Source, Endpoint: c.Subject.Endpoint,
		}
		if addressed.ID != holder.ID && ar.Setting.OnlyVerified {
			srv.SignaturesOf.Members = s.gateMembers(ctx, c, addressed, it.Path)
		}
	}
	srv.Rules = s.rulesRefusal(c, holder, it, class)
	return srv, nil
}

// vulnOf is the block of the vulnerability scanning on a stored file (R-VULN-015): the one the item lookup read with the file's version,
// and for an image's manifest, under its digest or a tag, the one of the image, which its registry route asks by the digest too: an
// image's findings name no version row (Q-VULN-16590). A layer asks nothing.
func (s *Service) vulnOf(ctx context.Context, holder repository.Repository, it items.Item) (enforce.Download, error) {
	d := enforce.Download{
		Store: holder.Name.String(), RepoID: holder.ID, Format: holder.Format, Path: it.Path, VersionID: it.VersionID, Stored: true,
		Ecosystem: it.Policy.Ecosystem,
	}
	if s.formats != nil {
		if name, ok := s.formats.ImageManifest(holder, it.Path); ok {
			b, version, err := s.enforce.DecideImage(ctx, it.Policy, holder, name, it.Digest)
			d.Package, d.Version, d.Block = name, version, b
			return d, err
		}
	}
	d.Block = s.enforce.Decide(ctx, it.Policy, it.Block, it.VersionID)
	return d, nil
}

// gateMembers are the members of the virtual repository v whose attachments its own signature gate reads for a file at the path: those
// the caller may read the path of through it (R-SIG-065), as the format's serve point names them.
func (s *Service) gateMembers(ctx context.Context, c Caller, v repository.Repository, path string) []sgate.Repo {
	var out []sgate.Repo
	for _, m := range v.Members() {
		if ok, err := s.ReadsThrough(ctx, c, v, m, path); err == nil && ok {
			out = append(out, GateRepo(m))
		}
	}
	return out
}

// ReadsThrough reports whether the caller may read the path of the member m through the virtual repository v, asked without an audit
// event: a member whose attachments v's signature gate and v's entry of a version's signatures read, whether or not it holds the path
// (signatures.md R-SIG-027, R-SIG-065, Q-SIG-500).
func (s *Service) ReadsThrough(ctx context.Context, c Caller, v, m repository.Repository, path string) (bool, error) {
	return c.mayReadThrough(ctx, v, m, path, s.classify(m, path, false), authz.KindArtifact)
}

// Hold is what a download of the stored file at the path of the repository would answer the caller now (sgate.Serve.Hold, formats/oci.md
// R-OCI-040): the code of the check that would refuse it or that it would wait for, "" when it would be served, decided by the checks of
// Stat and with nothing recorded and nothing waited for. A path the repository does not hold, or that the format's own serve check hides,
// answers "": there is nothing to hold. A file that is kept from the caller (kept) is the error of a missing path: "" would say that it is
// served. The caller's read of the path is the asker's own question; a screen decided it already.
func (s *Service) Hold(ctx context.Context, c Caller, repoKey qname.Repo, path string) (string, error) {
	t := s.locate(ctx, repoKey, path, false)
	repo, err := t.resolved(true)
	if err != nil {
		return "", err
	}
	ref := items.RepoOf(repo)
	ref.Vuln = s.enforce.PolicyOf(repo)
	if s.formats != nil {
		ref.Facts = s.formats.ServeFactsKey(repo, path)
	}
	it, found, hidden, err := s.keptFrom(c, repo, nil, serves).look(ctx, ref, path)
	if hidden {
		return "", notFound() // a download of it is the 404 of a missing path, so what was read from it is held
	}
	if err != nil || !found || it.Kind != items.KindFile {
		return "", err
	}
	if s.formats != nil {
		if err := s.formats.ServeCheck(ctx, repo, it); err != nil {
			if errs.KindOf(err) == errs.NotFound {
				return "", nil
			}
			return "", err
		}
	}
	srv, err := s.serveOf(ctx, c, repoKey, repo, repo, it, t.class)
	if err != nil {
		return "", err
	}
	return srv.Hold(ctx)
}

// rulesRefusal is the fourth check of a file of /files/ (remote-curation.md R-CUR-003 point 2): the refusal of a remote repository's
// delivery rules for the package and version the format classifies the path in, or for a format whose file names do not carry what its
// rules compare those the facts read with the item name (R-DEB-036), from the replica's snapshot; nil for a repository
// without rules, a path of no package and a system read.
func (s *Service) rulesRefusal(c Caller, repo repository.Repository, it items.Item, class PathClass) error {
	set := repo.Delivery()
	if set == nil || c.Subject.Kind == principal.KindSystem {
		return nil
	}
	file := servefacts.Subject{Package: class.Package, Version: class.Version, Known: true, Read: true}
	if s.formats != nil {
		file = s.formats.DeliverySubject(repo, it.Path, class.Package, it.Facts)
	}
	version, d, unknown := set.DecideFile(file, true)
	switch {
	case unknown:
		return rules.FileUnknown(repo.Name, file.Package, it.Path)
	case d.Delivered:
		return nil
	}
	n, v := set.Fold(file.Package, version)
	rf := &rules.Refusal{RepoID: repo.NumericID(), Repo: repo.Name, Name: n, Version: v, Reason: d.Reason, Kind: rules.KindArtifact, Path: it.Path}
	return rf.Err(c.Page)
}

// Open opens the content of a resolved file for streaming ([items.Store.Open]).
func (s *Service) Open(ctx context.Context, it items.Item, rng *items.Range) (io.ReadCloser, error) {
	return s.items.Open(ctx, it, rng)
}

// Served records a download that was answered with its content ([items.Store.Served]).
func (s *Service) Served(ctx context.Context, c Caller, res Resolved, countStats bool) {
	s.items.Served(ctx, items.ServedEvent{
		Item: res.Item, Actor: c.Actor, Source: c.Source, Endpoint: c.Subject.Endpoint, CountStats: countStats,
	})
}

// HandedOver records a download handed over to a Bastion ([items.Store.Served], storage.md R-STOR-095): e carries the item and
// the handover's delivery; the caller's actor, source and endpoint are added here, and countStats as for [Service.Served].
func (s *Service) HandedOver(ctx context.Context, c Caller, e items.ServedEvent, countStats bool) {
	e.Actor, e.Source, e.Endpoint, e.CountStats = c.Actor, c.Source, c.Subject.Endpoint, countStats
	s.items.Served(ctx, e)
}
