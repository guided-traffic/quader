package files

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	sgate "github.com/guided-traffic/quader/internal/signatures/gate"
)

// CopyFacts is what a repository's format says about a copy (storage.md R-STOR-019, Q-STOR-741): whether it is served at /files/ and
// takes any format's items as plain files, whether it has package names, whether it has a copier (formats.ItemsCopier) or the reason
// it takes no copy (Descriptor.NoCopy), and whether its local repositories hold claims (the shadowing check). Known is false for a
// format this replica does not have.
type CopyFacts struct {
	Known, Files, PackageNames, Copier bool
	NoCopy                             string
	Claims                             bool
	// ReadToSign says that who may write to a repository of the format reads through its signature gate (signatures.md Q-SIG-211).
	ReadToSign bool
}

// Copiers is an optional interface of [Formats]: the copy facts of a repository's format. A seam without it treats every repository
// as one served at /files/.
type Copiers interface {
	CopyFacts(repo repository.Repository) CopyFacts
}

// CopyShadowing is an optional interface of [Formats]: the shadowing check of repositories-and-proxy.md R-REPO-048 for a copy into a
// local repository of a format with claims (R-STOR-019, Q-STOR-761), the same check a publish of the format runs, with the caller in
// the publisher's place. origin says whether the version that arrives is the target's own or an upstream's under its name, which decides
// what the target must hold already for the check to let it pass unasked (R-REPO-048). path is the path in the target that the write
// stores, the first file's of the unit, "" for none: a format whose indexes stand beside its packages has the upstream asked for the
// directories a publish of that path is compared with (Q-STOR-8240). A replica that contacts no upstream answers
// errs.UpstreamElsewhere for a name only an upstream can answer, and the operation becomes its job (Q-ARCH-33160). A target with claims on
// a seam without it refuses the copy (fail closed). CopyOutShadowCheck is the check of a copy, which names the repository the version is
// copied from: a remote one is not asked about its own version where the copy hides nothing of it (Q-REPO-233980). CopyShadowCheck is the
// check of a restore from the trash, which has no source.
type CopyShadowing interface {
	CopyShadowCheck(ctx context.Context, target repository.Repository, idx *authz.Index, sub authz.Subject, name, path string, origin repository.NameOrigin) (ShadowResult, error)
	CopyOutShadowCheck(ctx context.Context, source, target repository.Repository, idx *authz.Index, sub authz.Subject, name, path string, origin repository.NameOrigin) (ShadowResult, error)
}

// CopyFetching is an optional interface of [Formats]: the files a copy of versions out of a remote repository fetches through the remote
// before its transaction (R-STOR-019, Q-STOR-808), those the remote caches only once a client asked for them and without which the version
// is not whole in the target (a Helm chart's provenance file, formats.CopyFetcher). CopyFetches names them of the paths a unit holds, none
// for a format without them; where it names a listing, it is asked again once the listings were read. AsksUpstream is false on a replica that contacts no upstream, where a copy that has to fetch becomes its job
// (Q-ARCH-33160). CopyFetch reads one through the format's own route as the caller (its read and populate decisions, the
// remote's engine with its limits): found is true exactly when the remote holds the file afterwards, false when the upstream answers 404,
// which is no refusal; a *[CopyFetchRefused] is the refusal of the unit, and any other error the operation's (the caller went away, the
// host is not wired). A seam without it copies what the remote holds.
type CopyFetching interface {
	CopyFetches(ctx context.Context, source repository.Repository, paths []string) ([]CopyWant, error)
	AsksUpstream() (bool, error)
	CopyFetch(ctx context.Context, source repository.Repository, idx *authz.Index, sub authz.Subject, want CopyWant) (found bool, err error)
}

// CopyWant is what a copy fetches through its source remote (formats.CopyFetch): a file of the version, without which it is copied where
// Optional is set, or a Listing, the client's path of an upstream's document that names the version's files.
type CopyWant struct {
	Path              string
	Optional, Listing bool
}

// CopyFetchRefused refuses a unit whose file the source remote does not hold and could not fetch (Q-STOR-21860): the format's code, the
// text of its messages (what the copy lacks, why, and whether another copy can help) and the failure as a script reads it.
type CopyFetchRefused struct {
	Code, Text string
	Fetch      items.CopyFetchFailure
}

// Error implements error.
func (e *CopyFetchRefused) Error() string { return e.Code + ": " + e.Text }

// ShadowResult is the outcome of a copy's shadowing check of one package name: Proceed, or the Refusal to report for each item of the
// name (403 shadows_remote_package, 503 shadow_check_unavailable); what a write that proceeds records (Shadowed, Undetermined); and the
// membership the check read (Basis), which the auto claim's pre-commit step confirms (repository.Routing.AutoClaim).
type ShadowResult struct {
	Proceed      bool
	Refusal      error
	Shadowed     []items.ShadowPair
	Undetermined bool
	Basis        repository.ShadowBasis
	// InFront is what the caller of a write that proceeds is told of the pairs of Shadowed, nil for none.
	InFront *repository.InFront
}

// CopyBinding binds the writer of a copy's target to the caller (Q-STOR-762): the index and the subject the target's format decides
// package ownership on (PackageWriter.Claim, R-AUTHZ-018), the actor and source of its auto claim, the target repository, and the
// membership each name's shadowing check read (Bases, by normalized name; where the name was checked for an own version and for an
// upstream's, the own one's, which the auto claim confirms). Claimed takes the names whose automatic claim the copy creates. The item store
// hands it to the formats' seam untouched.
type CopyBinding struct {
	Index   *authz.Index
	Subject authz.Subject
	Actor   audit.Actor
	Source  audit.Source
	Target  repository.Repository
	Bases   map[string]repository.ShadowBasis
	Claimed map[string]bool
}

// CopyStore is the part of the item store a copy uses; *items.Store implements it.
type CopyStore interface {
	PlanCopy(ctx context.Context, spec items.PlanSpec) (items.CopyPlan, error)
	PlanVersion(ctx context.Context, repo items.RepoRef, v items.CopyVersion) (items.CopyPlan, error)
	Copy(ctx context.Context, spec items.CopySpec) (items.CopyResult, error)
	MaxSyncItems() int
	BatchSize() int
	EnqueueJob(ctx context.Context, e jobs.EnqueueSpec) (items.DeleteResult, error)
}

var _ CopyStore = (*items.Store)(nil)

// CopyRequest is a copy or a move of a path (R-STOR-019), or the copy of a version (R-STOR-119) when Version is set.
type CopyRequest struct {
	Source     qname.Repo `json:"source"`
	SourcePath string     `json:"sourcePath,omitempty"`
	Target     qname.Repo `json:"target"`
	TargetPath string     `json:"targetPath,omitempty"`
	// Version names the version of the version route: the source's package and version, and the target's.
	Version        *items.CopyVersion `json:"version,omitempty"`
	Move           bool               `json:"move,omitempty"`
	DryRun         bool               `json:"dryRun,omitempty"`
	StopOnError    bool               `json:"stopOnError,omitempty"`
	Overwrite      bool               `json:"overwrite,omitempty"`
	CopyProperties bool               `json:"copyProperties,omitempty"`
}

// CopyOutcome is the answer of a copy: its result, or the job that runs it.
type CopyOutcome struct {
	Result items.CopyResult
	Job    items.DeleteResult
}

// copyOp is a copy after its request-level checks: both repositories, the coarse decisions and the mode.
type copyOp struct {
	req            CopyRequest
	source, target repository.Repository
	// versions cuts the units by version (a target of the source's format with package names).
	versions bool
	deploy   authz.Decision
	srcClass PathClass
	// claims says the target's format holds claims: each version's package name passes the shadowing check (Q-STOR-761).
	claims bool
	// checks is how many files' pending checks the run may still ask the source for, over all its batches (maxCopyChecks); nil for a dry
	// run, which changes nothing.
	checks *int
	// refused are the names the shadowing check refused earlier in the attempt of a job (shadowUnits), nil for a request.
	refused map[nameOf]ShadowResult
	// told are the packages the copy said to stand in front of a remote repository's (tellInFront).
	told map[string]bool
	// limit is the target's storage.maxUploadSize in bytes, 0 for none: a file above it is refused as its deploy is.
	limit int64
}

// Copy implements the copy and the move of R-STOR-019 and the version copy of R-STOR-119. The request is decided coarsely first
// (`read` on the source path, the target visible), then its units are planned from what the source shows the caller, every item is decided
// (`read` on the source, for a move `delete` too; `deploy` on the target path; the target's patterns, upload limit and quota; `overwrite`
// where asked; and what a download from the source would answer, copy_source.go), and the item store runs the allowed units in one
// transaction, each in a savepoint, reporting the refused ones per item. Above storage.delete.max_sync_items items, and on a replica that
// contacts no upstream where the operation has to ask one (Q-ARCH-33160), it queues the job `items-copy` or `items-move` (202), which
// decides again on every batch.
func (s *Service) Copy(ctx context.Context, c Caller, req CopyRequest) (CopyOutcome, error) {
	store, ok := s.items.(CopyStore)
	if !ok {
		return CopyOutcome{}, errs.E(errs.Internal, errs.CodeInternal, "files: the item store does not copy")
	}
	op, err := s.prepareCopy(ctx, c, req)
	if err != nil {
		return CopyOutcome{}, err
	}
	plan, held, err := s.planCopy(ctx, c, store, op)
	if err != nil {
		return CopyOutcome{}, err
	}
	if !held {
		return CopyOutcome{}, notFound() // nothing lies there, or nothing the source does not keep from the caller: both read alike
	}
	if plan.Items > store.MaxSyncItems() {
		job, err := s.enqueueCopy(ctx, c, store, op)
		return CopyOutcome{Job: job}, err
	}
	// The versions the plan refused (their format refused an item of the closure) stand before those the run took or refused.
	res, err := s.planned(ctx, c, op, plan)
	if err != nil {
		return CopyOutcome{}, err
	}
	out, err := s.runCopy(ctx, c, store, op, plan.Units, nil)
	switch {
	case errs.IsUpstreamElsewhere(err):
		job, err := s.enqueueCopy(ctx, c, store, op)
		return CopyOutcome{Job: job}, err
	case err != nil:
		return CopyOutcome{}, err
	}
	res.Add(out)
	return CopyOutcome{Result: res}, nil
}

// prepareCopy answers what the request alone decides: the paths, the coarse decisions, the classes of both repositories and how the
// target's format meets the source's.
func (s *Service) prepareCopy(ctx context.Context, c Caller, req CopyRequest) (copyOp, error) {
	if req.Version == nil && req.SourcePath == "" {
		return copyOp{}, errs.E(errs.Invalid, errs.CodeInvalidPath, "The repository root cannot be copied or moved as an item; name a path.")
	}
	if req.Version == nil && req.TargetPath == "" {
		req.TargetPath = req.SourcePath
	}
	if v := req.Version; v != nil {
		vv := *v
		if vv.TargetPackage == "" {
			vv.TargetPackage = vv.Package
		}
		if vv.TargetVersion == "" {
			vv.TargetVersion = vv.Version
		}
		req.Version, req.SourcePath, req.TargetPath = &vv, "", ""
	}
	st := s.locate(ctx, req.Source, req.SourcePath, false)
	tt := s.locateWrite(ctx, req.Target, req.TargetPath, false)
	if v := req.Version; v != nil && st.err == nil {
		v.Package, v.Version = s.normalized(st.repo.Format, v.Package, v.Version)
		v.TargetPackage, v.TargetVersion = s.normalized(st.repo.Format, v.TargetPackage, v.TargetVersion)
	}
	if v := req.Version; v != nil {
		// The version route is decided on the version's coordinate in both repositories (R-EP-014).
		st.class = PathClass{Package: v.Package, Version: v.Version, ByName: true}
		tt.class = PathClass{Package: v.TargetPackage, Version: v.TargetVersion, ByName: true}
	}
	if _, err := c.decide(ctx, req.Source, req.SourcePath, st.class, authz.KindMetadata, authz.Read); err != nil {
		return copyOp{}, err
	}
	at := coordinate(req.Target, req.TargetPath, tt.class, authz.KindWrite, authz.Deploy)
	dec := c.Access.Decide(ctx, at)
	if err := c.sees(ctx, at, dec); err != nil {
		// A target the caller may not know is a 404 (SR-211); one it sees and may not deploy to is reported per item.
		return copyOp{}, err
	}
	if err := s.refuseWrite(ctx); err != nil {
		return copyOp{}, err
	}
	src, err := st.resolved(true)
	if err != nil {
		return copyOp{}, err
	}
	tgt, err := tt.resolved(true)
	if err != nil {
		return copyOp{}, err
	}
	if tgt, err = writtenTo(tgt, false); err != nil {
		return copyOp{}, err
	}
	limit, err := maxUpload(tgt)
	if err != nil {
		return copyOp{}, err
	}
	op := copyOp{req: req, source: src, target: tgt, deploy: dec, srcClass: st.class, limit: limit, told: map[string]bool{}}
	if !req.DryRun {
		checks := maxCopyChecks
		op.checks = &checks
	}
	if err := s.copySources(op); err != nil {
		return copyOp{}, err
	}
	if err := s.copyMode(&op); err != nil {
		return copyOp{}, err
	}
	return op, nil
}

// copySources refuses a source the operation cannot take from: a virtual repository holds no items (its member is named), and a move
// takes from a local repository only (R-STOR-019).
func (s *Service) copySources(op copyOp) error {
	if op.source.Class == repository.Virtual {
		return notServed(op.source, false, "A virtual repository holds no items; copy from the member repository that holds them.")
	}
	if op.req.Move && op.source.Class != repository.Local {
		return errs.E(errs.Unprocessable, errs.CodeCopyNotSupported, "A move takes from a local repository only; copy from a "+string(op.source.Class)+" repository.")
	}
	return nil
}

// facts reads the copy facts of a repository's format; a seam without them, or no seam, is a repository served at /files/.
func (s *Service) facts(repo repository.Repository) CopyFacts {
	if cp, ok := s.formats.(Copiers); ok {
		return cp.CopyFacts(repo)
	}
	return CopyFacts{Known: true, Files: true}
}

// copyMode decides how the target's format takes the source's items (Q-STOR-741, Q-STOR-742, Q-STOR-751): a repository served at
// /files/ takes any format's files one by one at the paths the request names; a repository of another format takes nothing
// (422 not_a_package); one of the same format takes whole versions at their own paths through its copier.
func (s *Service) copyMode(op *copyOp) error {
	tf := s.facts(op.target)
	sameRepo := op.source.ID == op.target.ID
	switch {
	case tf.Files && op.req.Version == nil:
		if sameRepo && (op.req.TargetPath == op.req.SourcePath || strings.HasPrefix(op.req.TargetPath, op.req.SourcePath+"/")) {
			return errs.E(errs.Invalid, errs.CodeInvalidPath, "The target path is the source path or lies below it.")
		}
		return nil
	case op.target.Format != op.source.Format:
		return errs.E(errs.Unprocessable, errs.CodeNotAPackage,
			"A repository of the format "+op.target.Format+" takes no copy from a "+op.source.Format+" repository: its packages are published there through its own protocol.")
	case !tf.Copier:
		text := "Copies into a repository of the format " + op.target.Format + " are not supported."
		if tf.NoCopy != "" {
			text = "Copies into a repository of the format " + op.target.Format + " are not supported: " + tf.NoCopy + "."
		}
		return errs.E(errs.Unprocessable, errs.CodeCopyNotSupported, text)
	case sameRepo:
		return errs.E(errs.Invalid, errs.CodeInvalidPath, "A version is copied into another repository; the source holds it already.")
	case op.req.Version == nil && op.req.TargetPath != op.req.SourcePath:
		return errs.E(errs.Unprocessable, errs.CodeTargetPathFixed,
			"In a repository of the same format a version keeps its paths: the target path is the source path ("+op.req.SourcePath+").")
	}
	op.versions, op.claims = true, tf.Claims
	return nil
}

// planCopy cuts the units of the operation from what the source shows the caller (planSight). held is false when the path holds nothing,
// or nothing but what the source keeps from the caller. A version the source keeps is answered as one it does not hold, whatever the
// source's format says of a missing version.
func (s *Service) planCopy(ctx context.Context, c Caller, store CopyStore, op copyOp) (plan items.CopyPlan, held bool, err error) {
	if v := op.req.Version; v != nil {
		missing := errs.E(errs.NotFound, errs.CodeNotFound, "The repository holds no version "+v.Version+" of "+v.Package+".")
		if kept, err := s.keptFrom(c, op.source, nil, serves).version(ctx, v.Package, v.Version); err != nil || kept {
			if err == nil {
				err = missing
			}
			return items.CopyPlan{}, false, err
		}
		named := *v
		named.Target = items.RepoOf(op.target)
		plan, err = store.PlanVersion(ctx, items.RepoOf(op.source), named)
		if errs.KindOf(err) == errs.NotFound {
			err = missing
		}
		return plan, true, err
	}
	rows := 0
	plan, err = store.PlanCopy(ctx, items.PlanSpec{
		Repo: items.RepoOf(op.source), Path: op.req.SourcePath, TargetPath: op.req.TargetPath, Target: items.RepoOf(op.target), Versions: op.versions,
		See: s.planSight(c, op, &rows),
	})
	return plan, rows > 0, err
}

// runCopy decides every item of the units and runs the allowed ones in one transaction; hold, when set, runs first in it (a job's
// credential). Where an allowed unit needs an upstream that this replica does not contact, it ends with errs.UpstreamElsewhere before it
// wrote, charged or recorded anything. What a format read of the source's stored documents for a unit is read again with the unit's plan
// where the transaction finds such a document replaced (architecture.md R-ARCH-019): the transaction is given up and the run starts over
// from there, every decision included, errs.DocumentTries times in all.
func (s *Service) runCopy(ctx context.Context, c Caller, store CopyStore, op copyOp, units []items.CopyUnit, hold func(context.Context, meta.Tx) error) (items.CopyResult, error) {
	for try := 1; ; try++ {
		res, err := s.tryCopy(ctx, c, store, op, units, hold)
		if !errs.IsDocumentChanged(err) || try == errs.DocumentTries {
			return res, err
		}
		units = slices.Clone(units)
		for i, u := range units {
			if u.Version == nil || u.Unread {
				continue
			}
			switch again, err := planAgain(ctx, store, op, u); errs.KindOf(err) {
			case errs.NotFound, errs.Conflict: // gone since, or in part: the transaction refuses this unit alone
			default:
				if err != nil {
					return items.CopyResult{}, err
				}
				units[i] = again
			}
		}
	}
}

// planAgain reads the files of a version's unit again from the source. A unit whose format refuses an item of it now stays as it was: the
// transaction holds its files to the source.
func planAgain(ctx context.Context, store CopyStore, op copyOp, u items.CopyUnit) (items.CopyUnit, error) {
	plan, err := store.PlanVersion(ctx, items.RepoOf(op.source), *u.Version)
	if err == nil && len(plan.Units) == 1 {
		u.Files = plan.Units[0].Files
	}
	return u, err
}

// tryCopy is one try of runCopy.
func (s *Service) tryCopy(ctx context.Context, c Caller, store CopyStore, op copyOp, units []items.CopyUnit, hold func(context.Context, meta.Tx) error) (items.CopyResult, error) {
	k := s.keptFrom(c, op.source, nil, serves)
	mine, readMsgs, unread, err := s.readUnits(ctx, c, op, k, units)
	if err != nil {
		return items.CopyResult{}, err
	}
	whole, next, fetchMsgs, asked, err := s.fetchUnits(ctx, c, store, op, mine)
	if err != nil {
		return items.CopyResult{}, err
	}
	if asked {
		// The remote was asked meanwhile, and files may have joined a version: every one is asked with what the source keeps now.
		k = s.keptFrom(c, op.source, nil, serves)
		var again []items.CopyMessage
		var more int
		if next, again, more, err = s.readUnits(ctx, c, op, k, next); err != nil {
			return items.CopyResult{}, err
		}
		fetchMsgs, unread = append(fetchMsgs, again...), unread+more
	}
	allowed, msgs, mayOverwrite, err := s.decideUnits(ctx, c, op, k, next)
	if err != nil {
		return items.CopyResult{}, err
	}
	if err := s.asksElsewhere(ctx, op, allowed); err != nil {
		return items.CopyResult{}, err
	}
	msgs = slices.Concat(readMsgs, fetchMsgs, msgs)
	binding := &CopyBinding{Index: c.Access.Index(), Subject: c.Subject, Actor: c.Actor, Source: c.Source, Target: op.target, Claimed: map[string]bool{}}
	if op.claims {
		var refused []items.CopyMessage
		allowed, refused, err = s.shadowUnits(ctx, c, op, allowed, binding)
		if err != nil {
			return items.CopyResult{}, err
		}
		msgs = append(msgs, refused...)
	}
	res := items.CopyResult{
		Messages: msgs, Unreadable: unread, Versions: append(refusedVersions(units, mine, readMsgs), refusedVersions(whole, allowed, msgs)...),
		Stopped: op.req.StopOnError && len(msgs)+unread > 0,
	}
	items.OrderVersions(res.Versions, units)
	if len(allowed) == 0 {
		return res, nil
	}
	record := c.recorder(op.req.Target, op.req.TargetPath, PathClass{}, op.deploy, authz.Deploy)
	out, err := store.Copy(ctx, items.CopySpec{
		From: items.RepoOf(op.source), To: items.RepoOf(op.target), Units: allowed, Move: op.req.Move, DryRun: op.req.DryRun,
		StopOnError: op.req.StopOnError, Overwrite: op.req.Overwrite, MayOverwrite: mayOverwrite, CopyProperties: op.req.CopyProperties,
		Reserved: s.Reserved().Prefixes(), Keep: s.keptNamespaces(op), Actor: c.Actor, Source: c.Source, Endpoint: c.Subject.Endpoint,
		Binding: binding, WakeTrust: s.wakeTrust,
		Extra: func(ctx context.Context, tx meta.Tx) error {
			if hold != nil {
				if err := hold(ctx, tx); err != nil {
					return err
				}
			}
			if op.req.Move {
				// A move removes its sources: the source's format decides their removal as it decides a delete's, the package
				// ownership of R-AUTHZ-018 included (Q-AUTHZ-161).
				if err := s.checkRemoval(ctx, tx, op.source, sourceFiles(allowed), c.Access.Index(), c.Subject); err != nil {
					return err
				}
			}
			if op.req.DryRun || !op.deploy.Allowed() {
				return nil
			}
			return record(ctx, tx)
		},
	})
	if err != nil {
		return items.CopyResult{}, err
	}
	tellInFront(op, allowed, binding, out.Versions)
	res.Add(out)
	items.OrderVersions(res.Versions, units)
	return res, nil
}

// tellInFront notes at the first version of each package that the copy, or its dry run, took in front of a remote repository's package what
// that means for the virtual repositories the caller reads (Q-REPO-219780); the other versions of the package say nothing again.
func tellInFront(op copyOp, units []items.CopyUnit, b *CopyBinding, versions []items.CopyVersionResult) {
	shadow := make(map[string]items.ShadowNote, len(units))
	for _, u := range units {
		if u.Shadow.InFront != nil {
			shadow[u.Key] = u.Shadow
		}
	}
	for i, v := range versions {
		sh, ok := shadow[v.Unit]
		if !ok || v.Outcome == items.VersionRefused || op.told[sh.Package] {
			continue
		}
		op.told[sh.Package] = true
		f := *sh.InFront
		f.Claimed = b.Claimed[sh.Package]
		versions[i].Notes = append(versions[i].Notes, items.CopyNote{Code: items.NoteShadowsRemote, Text: f.Sentence(), InFront: &f})
	}
}

// refusedVersions reports the version units refused before the transaction: those of units that allowed does not hold.
func refusedVersions(units, allowed []items.CopyUnit, msgs []items.CopyMessage) []items.CopyVersionResult {
	ran := make(map[string]bool, len(allowed))
	for _, u := range allowed {
		ran[u.Key] = true
	}
	var out []items.CopyVersionResult
	for _, u := range units {
		if ran[u.Key] {
			continue
		}
		if v, ok := items.RefusedVersion(u, msgs); ok {
			out = append(out, v)
		}
	}
	return out
}

// shadowUnits runs the shadowing check of R-REPO-048 once per package name and origin of the units (nameOrigin), after their permission checks and before the
// transaction (R-STOR-019, Q-STOR-761), with the caller in the publisher's place: a name the check refuses refuses every unit of it,
// reported per item with the check's code; a unit that passes carries what the copy records, and the binding the membership the
// check read. op.refused keeps the names the check refused for the later batches of a job's attempt, whose units are refused with the first
// answer and ask nothing (Q-STOR-8300); a name that passed is asked again, since what it read is bound to its batch's transaction. Under
// stopOnError the units after the first refused one are not run. An error of the check itself ends the copy.
func (s *Service) shadowUnits(ctx context.Context, c Caller, op copyOp, units []items.CopyUnit, b *CopyBinding) ([]items.CopyUnit, []items.CopyMessage, error) {
	seam, ok := s.formats.(CopyShadowing)
	if !ok {
		return nil, nil, errs.E(errs.Internal, errs.CodeInternal, "The shadowing check of a copy is not wired on this replica; the copy is refused.")
	}
	checked := map[nameOf]ShadowResult{}
	maps.Copy(checked, op.refused)
	b.Bases = map[string]repository.ShadowBasis{}
	var allowed []items.CopyUnit
	var msgs []items.CopyMessage
	for _, u := range units {
		if u.Version == nil {
			allowed = append(allowed, u)
			continue
		}
		name := u.Version.TargetPackage
		key := nameOf{name: name, origin: nameOrigin(u.Version.IsUpstreams(string(op.source.Class), u.Upstream))}
		res, ok := checked[key]
		if !ok {
			var err error
			if res, err = seam.CopyOutShadowCheck(ctx, op.source, op.target, c.Access.Index(), c.Subject, name, firstTarget(u), key.origin); err != nil {
				return nil, nil, err
			}
			checked[key] = res
			if _, known := b.Bases[name]; !known || key.origin == repository.OwnName {
				b.Bases[name] = res.Basis
			}
			if !res.Proceed && op.refused != nil {
				op.refused[key] = res
			}
		}
		if !res.Proceed {
			msgs = append(msgs, shadowRefused(u, name, res.Refusal)...)
			if op.req.StopOnError {
				break
			}
			continue
		}
		u.Shadow = items.ShadowNote{Package: name, Shadowed: res.Shadowed, Undetermined: res.Undetermined, InFront: res.InFront}
		allowed = append(allowed, u)
	}
	return allowed, msgs, nil
}

// firstTarget is the path the unit's first file takes in the target, "" for a unit of none: what the shadowing check is handed.
func firstTarget(u items.CopyUnit) string {
	if len(u.Files) == 0 {
		return ""
	}
	return u.Files[0].Target
}

// nameOf is a package name with the origin of the version that arrives under it: one question of the shadowing check.
type nameOf struct {
	name   string
	origin repository.NameOrigin
}

// nameOrigin is the origin of a version's name: an upstream's, or the repository's own.
func nameOrigin(upstreams bool) repository.NameOrigin {
	if upstreams {
		return repository.FetchedName
	}
	return repository.OwnName
}

// shadowRefused reports a unit whose package name the shadowing check refused, per item with the check's code.
func shadowRefused(u items.CopyUnit, name string, refusal error) []items.CopyMessage {
	return unitRefused(u, refusal, errs.CodeShadowCheckUnavailable, "Whether a remote repository serves "+name+" could not be determined; retry later.")
}

// unitRefused reports every item of a refused unit with the refusal's code and text, or with code and text for an error that carries
// none.
func unitRefused(u items.CopyUnit, refusal error, code, text string) []items.CopyMessage {
	if e, ok := errs.As(refusal); ok {
		code, text = e.Code, e.Detail
	}
	msgs := make([]items.CopyMessage, 0, len(u.Files))
	for _, f := range u.Files {
		msgs = append(msgs, items.CopyMessage{Level: "error", Path: f.Source, Code: code, Text: text})
	}
	return msgs
}

// fetchUnits completes the version units of a copy out of a remote repository before they are decided (R-STOR-019, Q-STOR-808): what the
// source's format names as missing from a unit (CopyFetching) is fetched through the remote as the caller's read, each file once, and a
// unit that gained one is planned again from the source's rows, so that the decisions, the quota and the transaction see it whole. What the
// target refuses a unit for without a cost comes before its first fetch (targetRefusal); the whole unit is decided after it. A path
// the caller may not read refuses its unit as forbidden, before any file of it is fetched; a fetch the upstream answers 404 leaves the unit
// as it is; any other failure to bring a file the version needs refuses the unit, per item with the format's code and the failure
// (Q-STOR-21860). It returns every unit as planned now (all), those that go on
// to the decisions (next) and the refusals; under stopOnError the units after the first refused one go nowhere. A copy that is no
// version's, or not out of a remote, is returned as it is. On a replica that contacts no upstream nothing is fetched and no charge begins:
// the units go on to the decisions as they are, and asksElsewhere hands the operation over for those that pass. asked says that a fetch
// ran, whatever it brought.
func (s *Service) fetchUnits(ctx context.Context, c Caller, store CopyStore, op copyOp, units []items.CopyUnit) (all, next []items.CopyUnit, msgs []items.CopyMessage, asked bool, err error) {
	seam, ok := s.formats.(CopyFetching)
	if !ok || !op.versions || op.source.Class != repository.Remote {
		return units, units, nil, false, nil
	}
	asks, err := seam.AsksUpstream()
	if err != nil {
		return nil, nil, nil, false, err
	}
	f := &unitFetch{s: s, c: c, store: store, op: op, seam: seam, asks: asks}
	defer func() { f.end() }()
	all = slices.Clone(units)
	for i, u := range all {
		var refused []items.CopyMessage
		if u.Version != nil {
			if all[i], refused, err = f.complete(ctx, u); err != nil {
				return nil, nil, nil, false, err
			}
		}
		if refused != nil {
			msgs = append(msgs, refused...)
			if op.req.StopOnError {
				break
			}
			continue
		}
		next = append(next, all[i])
	}
	return all, next, msgs, f.in != nil, nil
}

// unitFetch fetches what the units of one run lack. Its fetches run in the caller's charge, which begins with the first of them.
type unitFetch struct {
	s     *Service
	c     Caller
	store CopyStore
	op    copyOp
	seam  CopyFetching
	asks  bool
	in    context.Context //nolint:containedctx // the charge the fetches of the run share, nil before the first
	done  func()
}

func (f *unitFetch) end() {
	if f.done != nil {
		f.done()
	}
}

func (f *unitFetch) fetch(ctx context.Context, w CopyWant) (bool, error) {
	if f.in == nil {
		f.in = ctx
		if f.c.Upstream != nil {
			f.in, f.done = f.c.Upstream(ctx, f.op.source)
		}
	}
	return f.seam.CopyFetch(f.in, f.op.source, f.c.Access.Index(), f.c.Subject, w)
}

// wanted is what the format wants for a unit, the listings among wants read first: the caller's read of each is the route's to decide, and
// one that cannot be read leaves the format to name the files without it (Q-STOR-36070). renewed says that a listing was asked for: what the
// unit's plan read of it may be another by now.
func (f *unitFetch) wanted(ctx context.Context, u items.CopyUnit, wants []CopyWant) (_ []CopyWant, renewed bool, err error) {
	listing := func(w CopyWant) bool { return w.Listing }
	if !slices.ContainsFunc(wants, listing) {
		return wants, false, nil
	}
	if f.asks {
		for _, w := range wants {
			if !w.Listing {
				continue
			}
			if _, err := f.fetch(ctx, w); err != nil && !errors.As(err, new(*CopyFetchRefused)) {
				return nil, false, err
			}
		}
		if wants, err = f.seam.CopyFetches(ctx, f.op.source, sourceFiles([]items.CopyUnit{u})); err != nil {
			return nil, false, err
		}
	}
	return slices.DeleteFunc(wants, listing), f.asks, nil
}

// complete fetches what one unit lacks and plans it again when the remote holds a file of it that was fetched, or when a listing of it was
// asked for; refused are the messages of a unit that cannot be completed. A unit that lacks something is asked first what the target
// refuses it for without a cost, before anything is asked of the remote.
func (f *unitFetch) complete(ctx context.Context, u items.CopyUnit) (items.CopyUnit, []items.CopyMessage, error) {
	wants, err := f.seam.CopyFetches(ctx, f.op.source, sourceFiles([]items.CopyUnit{u}))
	if err != nil || len(wants) == 0 {
		return u, nil, err
	}
	path, code, text, err := f.s.targetRefusal(ctx, f.c, f.op, u)
	if err != nil {
		return u, nil, err
	}
	if code != "" {
		return u, refusedWith(u, path, code, text), nil
	}
	wants, found, err := f.wanted(ctx, u, wants)
	if err != nil {
		return u, nil, err
	}
	if len(wants) == 0 {
		if found {
			u, err = planAgain(ctx, f.store, f.op, u)
		}
		return u, nil, err
	}
	paths := make([]string, len(wants))
	for i, w := range wants {
		paths[i] = w.Path
	}
	readable, err := f.s.readable(ctx, f.c, f.op.source, f.op.req.Source, paths)
	if err != nil {
		return u, nil, err
	}
	if slices.Contains(readable, false) {
		return u, unitRefused(u, errs.E(errs.Forbidden, errs.CodeForbidden,
			"The copy would fetch a file of the version through the remote that you may not read."), "", ""), nil
	}
	if !f.asks {
		return u, nil, nil
	}
	for _, w := range wants {
		got, err := f.fetch(ctx, w)
		refused := (*CopyFetchRefused)(nil)
		switch {
		case errors.As(err, &refused) && w.Optional:
			continue
		case refused != nil:
			msgs := unitRefused(u, nil, refused.Code, refused.Text)
			for i := range msgs {
				msgs[i].Fetch = &refused.Fetch
			}
			return u, msgs, nil
		case err != nil:
			return u, nil, err
		}
		found = found || got
	}
	if !found {
		return u, nil, nil
	}
	u, err = planAgain(ctx, f.store, f.op, u)
	return u, nil, err
}

// asksElsewhere is errs.UpstreamElsewhere where a unit that passed its decisions lacks a file its source's format fetches and this replica
// contacts no upstream (Q-ARCH-33160): the operation belongs to its job. It is asked after the decisions, so that a copy they refuse whole
// is answered in its request.
func (s *Service) asksElsewhere(ctx context.Context, op copyOp, units []items.CopyUnit) error {
	seam, ok := s.formats.(CopyFetching)
	if !ok || !op.versions || op.source.Class != repository.Remote {
		return nil
	}
	if asks, err := seam.AsksUpstream(); err != nil || asks {
		return err
	}
	for _, u := range units {
		if u.Version == nil {
			continue
		}
		wants, err := seam.CopyFetches(ctx, op.source, sourceFiles([]items.CopyUnit{u}))
		if err != nil {
			return err
		}
		if len(wants) > 0 {
			return errs.UpstreamElsewhere()
		}
	}
	return nil
}

// sourceFiles lists the source paths of the units' files.
func sourceFiles(units []items.CopyUnit) []string {
	var out []string
	for _, u := range units {
		for _, f := range u.Files {
			out = append(out, f.Source)
		}
	}
	return out
}

// decideUnits decides every item of the units the caller may read before the transaction (R-STOR-019): `delete` on each source path of a
// move, `deploy`, the patterns and the upload limit on each target path, what the source's gates answer a download of each file
// (sourceGates), the target's quota per unit, and `overwrite` on the target paths when the request asks for it. A refused item refuses its unit, reported per item; under stopOnError the units after the first refused one are not run.
func (s *Service) decideUnits(ctx context.Context, c Caller, op copyOp, k *kept, units []items.CopyUnit) ([]items.CopyUnit, []items.CopyMessage, func(string) bool, error) {
	var srcPaths, tgtPaths []string
	for _, u := range units {
		for _, f := range u.Files {
			srcPaths = append(srcPaths, f.Source)
			tgtPaths = append(tgtPaths, f.Target)
		}
		tgtPaths = append(tgtPaths, u.Folders...)
	}
	srcOK := slices.Repeat([]bool{true}, len(srcPaths))
	if op.req.Move {
		var err error
		if srcOK, err = c.allowedPaths(ctx, op.req.Source, authz.Delete, srcPaths, s.classifier(op.source)); err != nil {
			return nil, nil, nil, err
		}
	}
	tgtOK, err := c.allowedPaths(ctx, op.req.Target, authz.Deploy, tgtPaths, s.classifier(op.target))
	if err != nil {
		return nil, nil, nil, err
	}
	mayOverwrite := func(string) bool { return false }
	if op.req.Overwrite {
		ow, err := c.allowedPaths(ctx, op.req.Target, authz.Overwrite, tgtPaths, s.classifier(op.target))
		if err != nil {
			return nil, nil, nil, err
		}
		set := make(map[string]bool, len(tgtPaths))
		for i, p := range tgtPaths {
			set[p] = ow[i]
		}
		mayOverwrite = func(p string) bool { return set[p] }
	}
	var allowed []items.CopyUnit
	var msgs []items.CopyMessage
	var admitted int64
	first, files := s.refusedTargets(op, units, srcOK, tgtOK)
	gates := s.gatesOf(c, op, k)
	if err := gates.readAll(ctx, files); err != nil {
		return nil, nil, nil, err
	}
	for i, u := range units[:len(first)] {
		refused := first[i]
		if refused == nil {
			if refused, err = s.refuseUnit(ctx, op, gates, u, admitted); err != nil {
				return nil, nil, nil, err
			}
		}
		if refused != nil {
			msgs = append(msgs, refused...)
			if op.req.StopOnError {
				break
			}
			continue
		}
		admitted += unitSize(u)
		allowed = append(allowed, u)
	}
	return allowed, msgs, mayOverwrite, nil
}

// refusedTargets answers for each unit, in order, the messages of a refusal by its rights, its target's patterns or the limit, nil for none,
// and returns the files of the units not refused, which the source's gates are asked about. It costs no statement, so it comes first.
// Under stopOnError it ends with the first unit refused.
func (s *Service) refusedTargets(op copyOp, units []items.CopyUnit, srcOK, tgtOK []bool) (refused [][]items.CopyMessage, files []items.CopyFile) {
	si, ti := 0, 0
	for _, u := range units {
		path, code, text := s.refusedTarget(op, u, srcOK[si:si+len(u.Files)], tgtOK[ti:ti+len(u.Files)+len(u.Folders)])
		si += len(u.Files)
		ti += len(u.Files) + len(u.Folders)
		if code == "" {
			refused, files = append(refused, nil), append(files, u.Files...)
			continue
		}
		refused = append(refused, refusedWith(u, path, code, text))
		if op.req.StopOnError {
			break
		}
	}
	return refused, files
}

func unitSize(u items.CopyUnit) int64 {
	var n int64
	for _, f := range u.Files {
		n += f.Size
	}
	return n
}

// refuseUnit returns the messages of a refused unit, nil for an allowed one: the first refused item names the code, every other
// item of the unit is reported as not copied with it. It asks the source's gates, whose items are read already, and the target's quota.
func (s *Service) refuseUnit(ctx context.Context, op copyOp, gates *sourceGates, u items.CopyUnit, admitted int64) ([]items.CopyMessage, error) {
	for i, f := range u.Files {
		code, text, err := gates.refusal(ctx, f)
		if err != nil {
			return nil, err
		}
		if code == "" {
			continue
		}
		if sgate.Pends(code) {
			if err := gates.askRest(ctx, u.Files[i+1:]); err != nil {
				return nil, err
			}
		}
		return refusedWith(u, f.Source, code, text), nil
	}
	if size := unitSize(u); size > 0 {
		if err := s.quota.Admit(ctx, repository.QuotaTarget(op.target), admitted+size); err != nil {
			path := u.Key
			if len(u.Files) > 0 {
				path = u.Files[0].Source
			}
			return refusedWith(u, path, errs.CodeQuotaExceeded, "A storage quota of the target does not admit the copy."), nil
		}
	}
	return nil, nil
}

// targetRefusal is refusedTarget for a unit whose source is not asked: `deploy` on its target paths and folders, the patterns and the
// upload limit for the files it holds now. It costs no statement.
func (s *Service) targetRefusal(ctx context.Context, c Caller, op copyOp, u items.CopyUnit) (path, code, text string, err error) {
	targets := make([]string, 0, len(u.Files)+len(u.Folders))
	for _, f := range u.Files {
		targets = append(targets, f.Target)
	}
	tgtOK, err := c.allowedPaths(ctx, op.req.Target, authz.Deploy, append(targets, u.Folders...), s.classifier(op.target))
	if err != nil {
		return "", "", "", err
	}
	path, code, text = s.refusedTarget(op, u, slices.Repeat([]bool{true}, len(u.Files)), tgtOK)
	return path, code, text, nil
}

// refusedTarget is the first item of the unit that the caller's rights, the target's patterns or the target's upload limit refuse: its
// source path, the code and the text; "" for none. A file that Quader generates is not measured, as its write is not.
func (s *Service) refusedTarget(op copyOp, u items.CopyUnit, srcOK, tgtOK []bool) (path, code, text string) {
	for i, f := range u.Files {
		if !srcOK[i] {
			return f.Source, errs.CodeForbidden, "The action " + string(authz.Delete) + " is not permitted on the source."
		}
	}
	targets := make([]string, 0, len(tgtOK))
	for _, f := range u.Files {
		targets = append(targets, f.Target)
	}
	targets = append(targets, u.Folders...)
	for i, p := range targets {
		src, folder := u.Key, i >= len(u.Files)
		if !folder {
			src = u.Files[i].Source
		}
		if !tgtOK[i] {
			return src, errs.CodeForbidden, "The action deploy is not permitted on " + op.req.Target.String() + "/" + p + "."
		}
		if !admits(op.target, p, folder, s.classify(op.target, p, folder)) {
			return src, errs.CodeNotAdmitted, "The target path is not admitted by the include and exclude patterns of " + op.target.Name.String() + "."
		}
	}
	for _, f := range u.Files {
		if op.limit > 0 && f.Size > op.limit && !f.Generated {
			return f.Source, errs.CodeTooLarge, "The file exceeds the upload limit of " + op.target.Name.String() + ", " + strconv.FormatInt(op.limit, 10) + " bytes."
		}
	}
	return "", "", ""
}

// refusedWith reports a unit refused for the item at path: that item with the code and the text, every other as not copied with it.
func refusedWith(u items.CopyUnit, path, code, text string) []items.CopyMessage {
	msgs := []items.CopyMessage{{Level: "error", Path: path, Code: code, Text: text}}
	for _, f := range u.Files {
		if f.Source != path {
			msgs = append(msgs, items.CopyMessage{Level: "error", Path: f.Source, Code: code, Text: "Not copied: " + path + " of the same unit was refused."})
		}
	}
	return msgs
}

// CopyJobArgs are the arguments of the jobs `items-copy` and `items-move`: the request, the repositories by their ids (a job follows
// a renamed repository), the actor of its events, and the subject that asked, decided again on every batch.
type CopyJobArgs struct {
	Request  CopyRequest     `json:"request"`
	SourceID int64           `json:"sourceId"`
	TargetID int64           `json:"targetId"`
	Actor    audit.Actor     `json:"actor"`
	Subject  json.RawMessage `json:"subject"`
}

// enqueueCopy queues the job of a copy or move that is large or has to ask an upstream elsewhere; the same request of the same caller is answered with the job that runs, any other
// gets a job of its own (Q-STOR-867).
func (s *Service) enqueueCopy(ctx context.Context, c Caller, store CopyStore, op copyOp) (items.DeleteResult, error) {
	subject, err := json.Marshal(c.Access.JobSubject())
	if err != nil {
		return items.DeleteResult{}, err
	}
	kind := items.CopyJobKind
	if op.req.Move {
		kind = items.MoveJobKind
	}
	srcID, _ := strconv.ParseInt(op.source.ID, 10, 64)
	tgtID, _ := strconv.ParseInt(op.target.ID, 10, 64)
	what := op.req.SourcePath
	if v := op.req.Version; v != nil {
		what = v.Package + "@" + v.Version
	}
	key, err := jobs.RequestKey(kind, op.req, srcID, tgtID, json.RawMessage(subject))
	if err != nil {
		return items.DeleteResult{}, err
	}
	return store.EnqueueJob(ctx, jobs.EnqueueSpec{
		Kind:       kind,
		DedupKey:   key,
		Args:       CopyJobArgs{Request: op.req, SourceID: srcID, TargetID: tgtID, Actor: c.Actor, Subject: subject},
		TargetKind: "item", TargetKey: op.source.Name.String() + "/" + what, CreatedBy: principal.IDOrEmpty(c.Actor.ID),
	})
}

// CopyJobAccess begins the decisions of one batch of a copy job for the subject it carries, on the index installed now; the
// composition root binds the entry points' (edge.Begin).
type CopyJobAccess func(ctx context.Context, sub authz.Subject, names ...qname.Repo) (Access, error)

// CopyJobCharge gives the [Caller.Upstream] of a copy's job (Q-STOR-15190): what the job fetches through a remote is charged to sub, the
// subject the job carries, on its standing now and on the index the job decides on, as the request's own fetches are. The composition
// root binds the download limits.
type CopyJobCharge func(sub authz.Subject, now authz.Standing, idx *authz.Index) func(ctx context.Context, repo repository.Repository) (context.Context, func())

// CopyJob returns the handler of the jobs `items-copy` and `items-move` (R-STOR-019): every attempt finds both repositories by their
// ids, reads what the subject that asked holds now, plans the units again and runs them in batches of storage.delete.batch_size items,
// each decided again on that standing in a transaction of its own that holds the subject's credential. A copy that ran before is found
// unchanged and a moved source is gone, so a repeated attempt continues where the last one stopped. A refusal of the whole request or a
// withdrawn credential ends the job without a further attempt; a repository that is gone ends it as done. charge charges what the job
// fetches through a remote to that subject; nil charges nobody (a replica without the limits).
func (s *Service) CopyJob(begin CopyJobAccess, st Standings, charge CopyJobCharge) jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		var a CopyJobArgs
		if err := json.Unmarshal(run.Args, &a); err != nil {
			return jobs.Permanent(fmt.Errorf("items-copy: arguments: %w", err))
		}
		var j authz.JobSubject
		if len(a.Subject) == 0 || json.Unmarshal(a.Subject, &j) != nil {
			return jobs.Permanent(errors.New("items-copy: the job names no subject that asked for it; it copies nothing"))
		}
		res, err := s.runCopyJob(ctx, run, a, j, begin, st, charge)
		switch {
		case errors.Is(err, items.ErrRepositoryGone):
			return nil
		case err != nil:
			if k := errs.KindOf(err); k == errs.Forbidden || k == errs.Unauthenticated || k == errs.NotFound || k == errs.Unprocessable || k == errs.Invalid {
				return jobs.Permanent(err)
			}
			return err
		}
		return run.SetResult(res)
	}
}

// runCopyJob is one attempt of the job. A name the shadowing check refused stays refused for the attempt: its versions in later batches are
// refused with the first answer (Q-STOR-8300).
func (s *Service) runCopyJob(ctx context.Context, run progressWriter, a CopyJobArgs, j authz.JobSubject, begin CopyJobAccess, st Standings, charge CopyJobCharge) (items.CopyResult, error) {
	store, ok := s.items.(CopyStore)
	if !ok {
		return items.CopyResult{}, jobs.Permanent(errors.New("items-copy: the item store does not copy"))
	}
	for _, id := range []int64{a.SourceID, a.TargetID} {
		repo, err := s.repos.ByID(ctx, id)
		switch {
		case errs.KindOf(err) == errs.NotFound, err == nil && repo.Lifecycle == repository.Deleting:
			return items.CopyResult{}, items.ErrRepositoryGone
		case err != nil:
			return items.CopyResult{}, err
		case id == a.SourceID:
			a.Request.Source = repo.Name
		default:
			a.Request.Target = repo.Name
		}
	}
	now, err := st.Standing(ctx, j)
	if err != nil {
		return items.CopyResult{}, err
	}
	sub := j.Subject(now)
	acc, err := begin(ctx, sub, a.Request.Source, a.Request.Target)
	if err != nil {
		return items.CopyResult{}, err
	}
	c := Caller{Access: acc, Subject: sub, Actor: a.Actor}
	if charge != nil {
		c.Upstream = charge(sub, now, acc.Index())
	}
	op, err := s.prepareCopy(ctx, c, a.Request)
	if err != nil {
		return items.CopyResult{}, err
	}
	op.refused = map[nameOf]ShadowResult{}
	// A path that holds nothing any more is done: an attempt before this one moved it.
	plan, _, err := s.planCopy(ctx, c, store, op)
	if err != nil {
		return items.CopyResult{}, err
	}
	res, err := s.planned(ctx, c, op, plan)
	if err != nil {
		return items.CopyResult{}, err
	}
	hold := func(ctx context.Context, tx meta.Tx) error { return st.Hold(ctx, tx, j) }
	batch, done := store.BatchSize(), 0
	for i := 0; i < len(plan.Units); {
		if err := ctx.Err(); err != nil {
			return items.CopyResult{}, context.Cause(ctx)
		}
		n, end := 0, i
		for end < len(plan.Units) && (n == 0 || n+unitItems(plan.Units[end]) <= batch) {
			n += unitItems(plan.Units[end])
			end++
		}
		out, err := s.runCopy(ctx, c, store, op, plan.Units[i:end], hold)
		if err != nil {
			return items.CopyResult{}, err
		}
		res.Add(out)
		done += n
		if err := run.SaveProgress(ctx, int64(done), int64(plan.Items), jobs.UnitItems); err != nil {
			return items.CopyResult{}, err
		}
		if out.Stopped {
			break
		}
		i = end
	}
	return res, nil
}

func unitItems(u items.CopyUnit) int { return len(u.Files) + len(u.Folders) }

// normalized is the name as the format stores it, the rows of a version being found by its normalized name; the version is taken as
// written, as the version page names it.
func (s *Service) normalized(format, name, version string) (string, string) {
	if n, ok := s.catalog.NormalizeName(format, name); ok {
		name = n
	}
	return name, version
}

// keptNamespaces are the property namespaces a copy takes whatever copyProperties says: the format's own, in a copy between
// repositories of the format, where they describe the same bytes the format would describe in the target.
func (s *Service) keptNamespaces(op copyOp) []string {
	if !op.versions {
		return nil
	}
	if p := s.catalog.PropertyPrefixes()[op.source.Format]; p != "" {
		return []string{p}
	}
	return nil
}
