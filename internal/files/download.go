package files

import (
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
	// ResolvedFrom names the member of a virtual repository whose file a read through it serves (servingMember), as
	// Quader-Resolved-From names it (R-REPO-019); "" for a read of the repository's own item. Repo is then that member.
	ResolvedFrom string
}

// Stat resolves a GET or HEAD of /files/ (R-ARCH-011 steps 4 to 6): `read` on the
// coordinate the format gives the path (R-EP-014) is decided before the item is
// looked up, a path that the repository's patterns do not admit is a missing path
// (R-GENERIC-007, R-REPO-005), and a blob whose object is missing or damaged is
// refused (R-STOR-012). A file of a virtual repository is the file it serves, from
// what its members store (servingItem, Q-STOR-795). A folder is returned as a folder;
// the caller renders its index. The root of the repository is a folder.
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
	// The lookup reads the block of the version itself (R-VULN-015) and the rows the format's serve check decides on (R-ARCH-027). A
	// file of a virtual repository is the file it serves: a generated item of its own, else its serving member's, decided as a read
	// through it, of what the member stores (R-STOR-012, Q-STOR-795).
	//
	// What is kept from the caller (kept) reads as a path that holds nothing: the 404 of a missing path, before the gates, whose refusals
	// (not allowed, malware found) would say that it is stored.
	sv := served{repo: repo, class: t.class}
	var found bool
	if repo.Class == repository.Virtual && !p.Folder {
		sv, found, err = s.servingItem(ctx, c, repo, p.Path, true)
	} else {
		sv.item, found, err = s.keptFrom(c, repo, nil, serves).live(ctx, s.liveRef(repo, p.Path, true), p.Path)
	}
	if err != nil {
		return Resolved{}, err
	}
	holder, it := sv.repo, sv.item
	if !found {
		if res, ok, err := s.sidecarRead(ctx, c, repoKey, repo, p); ok || err != nil {
			return res, err
		}
	}
	if !found || (p.Folder && it.Kind != items.KindFolder) {
		if !found && repo.Class == repository.Local {
			// A local repository that holds nothing at the path holds nothing for any subject (R-BAS-013).
			bastionmain.NoteMissing(ctx)
		}
		return Resolved{}, s.noFile(ctx, c, repoKey, p, t.class)
	}
	if it.Kind == items.KindFolder {
		if !p.Folder {
			// A folder addressed without its slash is redirected to its listing only for a caller who may list it; for any other it
			// is the 404 of a missing path, after the same lookup and the same question (R-GENERIC-018, Q-GENERIC-6).
			if ok, err := c.mayList(ctx, repoKey, p.Path, t.class); err != nil || !ok {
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
	if it, err = s.items.Usable(ctx, it); err != nil {
		return Resolved{}, err
	}
	// A format keeps a say about its own items on this raw view too (R-ARCH-008
	// "Serve-time check"): npm's tombstoned tarball is a 404 here as on its route.
	if s.formats != nil {
		if err := s.formats.ServeCheck(ctx, holder, it); err != nil {
			return Resolved{}, err
		}
	}
	// The three checks of a stored item, after authorization and the format's own check, so that a version the caller may not read
	// stays a 404 and a tombstoned one the format's: the malware gate (R-MAL-013; every file of /files/ is a download), the block of the
	// vulnerability scanning (R-VULN-015) and the gate of signatures (R-SIG-064), decided together before one wait (R-SIG-069).
	srv := s.serveOf(ctx, c, repoKey, repo, holder, it, sv.class)
	decided, err := srv.RunDecided(ctx)
	if err != nil {
		if rf, ok := rules.RefusalOf(err); ok {
			s.refusals.Refused(ctx, rf, rulestore.RefusalContext{Actor: c.Actor, Source: c.Source, Endpoint: c.Subject.Endpoint})
		}
		return Resolved{}, err
	}
	return Resolved{Repo: holder, Item: it, Decided: decided, ResolvedFrom: sv.from(repo)}, nil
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
func (s *Service) serveOf(ctx context.Context, c Caller, repoKey qname.Repo, addressed, holder repository.Repository, it items.Item, class PathClass) sgate.Serve {
	srv := sgate.Serve{
		Enforce: s.enforce,
		VulnOf: enforce.Download{
			Addressed: repoKey.String(), Store: holder.Name.String(), RepoID: holder.ID, Format: holder.Format, Path: it.Path, VersionID: it.VersionID,
			Stored: true, Block: s.enforce.Decide(ctx, it.Policy, it.Block, it.VersionID), Actor: c.Actor, Source: c.Source,
			Endpoint: c.Subject.Endpoint, Ecosystem: it.Policy.Ecosystem,
		},
	}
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
	return srv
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
	return s.serveOf(ctx, c, repoKey, repo, repo, it, t.class).Hold(ctx)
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
