package gomod

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
)

// The values of remote.integrity.checksumPolicy the check reads (R-REPO-041); a format names them itself, as it reaches the core only
// through its contract (R-ARCH-008).
const (
	checksumVerifyIfAvailable = "verify-if-available"
	checksumRequire           = "require"
)

// What a remote checks against its checksum database (formats/go.md R-GO-012, Q-GO-12, Q-GO-13): R-REPO-041 applied to Go, where the
// database's log announces a version's h1: hashes.
//
//	BeforeArtifact (.zip, .mod of a version, every road) ─▶ a record of the version?  yes ─▶ admitted (require refuses a recorded absence)
//	                                                     ─▶ no: ignore, pass-through, no database, a private path ─▶ admitted, notChecked at the commit
//	                                                     ─▶ no: stored already (cached) ─▶ admitted
//	                                                     ─▶ no: lookup ─▶ verified, recorded | absent: recorded, require 502 | failure 502
//	InspectFill ─▶ h1: of the bytes = the verified record's and the version's row's (an evicted zip's refetch)? else 502 integrity mismatch
//	OnCommit    ─▶ a version without a record is recorded notChecked

// sumPlan is what a remote's settings say of a version's check: the integrity policy, the database and whether the module is private.
type sumPlan struct {
	policy  string
	db      database
	hasDB   bool
	private bool
	// invalid is the error of a go.checksumDatabase that names no database.
	invalid error
}

// planOf reads the plan of a module from the settings of the request's remote.
func planOf(rq formats.Request, module string) sumPlan {
	pl := sumPlan{policy: checksumVerifyIfAvailable}
	if st, ok := rq.Repo.Remote(); ok && st.Integrity.ChecksumPolicy != "" {
		pl.policy = st.Integrity.ChecksumPolicy
	}
	s := goSettingsOf(rq.Repo.Config)
	pl.db, pl.hasDB, pl.invalid = databaseOf(s)
	pl.private = s.private(module)
	return pl
}

// checks reports whether the policy compares a fill with what the database announces: verify-if-available and require do, ignore and
// pass-through do not (R-REPO-041).
func (pl sumPlan) checks() bool {
	return pl.policy == checksumVerifyIfAvailable || pl.policy == checksumRequire
}

// looksUp reports whether a version without a record is looked up: a policy that checks, a database, a path that is not private.
func (pl sumPlan) looksUp() bool {
	return pl.checks() && (pl.hasDB || pl.invalid != nil) && !pl.private
}

// sumGate is BeforeArtifact's decision for one file of a version, over the functions that reach the store, the cache and the database.
type sumGate struct {
	plan   sumPlan
	module string
	// record reads the version's record; cached reports whether the file is stored; lookup asks the database; put records.
	record func() (rows.SumRecord, bool, error)
	cached func() (bool, error)
	lookup func() (rows.SumRecord, error)
	put    func(rows.SumRecord) error
}

// decide runs the gate (R-GO-012). Under require a remote without a database refuses every module but a private one. A recorded
// version is never looked up again; one without a record is looked up only when the plan says so and the file is not stored already. A
// lookup records what it found: the log's lines, or the database's absence, which require refuses with 502 upstream_digest_missing. A
// failure records nothing and refuses the fill.
func (g sumGate) decide() error {
	if g.plan.policy == checksumRequire && !g.plan.hasDB && g.plan.invalid == nil && !g.plan.private {
		// require is the format's own (Q-GO-32): without a database nothing announces a digest, so nothing is admitted.
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamDigestMissing, "The remote's integrity.checksumPolicy is require, and its "+
			"go.checksumDatabase names no database that announces the hashes of "+g.module+".")
	}
	if !g.plan.looksUp() {
		return nil
	}
	rec, found, err := g.record()
	if err != nil {
		return err
	}
	if found {
		if rec.State == rows.SumAbsent && g.plan.policy == checksumRequire {
			return g.refuseAbsentUnlessStored()
		}
		return nil
	}
	if stored, err := g.cached(); err != nil || stored {
		return err
	}
	if g.plan.invalid != nil {
		return g.plan.invalid
	}
	rec, err = g.lookup()
	switch {
	case errors.Is(err, errSumAbsent):
		rec = rows.SumRecord{State: rows.SumAbsent, Database: g.plan.db.Name}
	case errors.Is(err, formats.ErrOffline):
		// The caller may not contact the upstream: the engine answers the fill as it answers every one of such a caller, and a fill
		// that happens all the same finds no record and is refused (InspectFill).
		return nil
	case err != nil:
		return err
	}
	if err := g.put(rec); err != nil {
		return err
	}
	if rec.State == rows.SumAbsent && g.plan.policy == checksumRequire {
		return digestMissing(g.module, g.plan.db.Name)
	}
	return nil
}

// refuseAbsentUnlessStored refuses, under require, a file of a version the database lacks, unless it is stored already.
func (g sumGate) refuseAbsentUnlessStored() error {
	stored, err := g.cached()
	if err != nil || stored {
		return err
	}
	return digestMissing(g.module, g.plan.db.Name)
}

// digestMissing is require's refusal of a module the database does not hold (R-REPO-041).
func digestMissing(module, db string) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamDigestMissing, "The checksum database "+db+" does not hold "+module+
		", and the remote's integrity.checksumPolicy is require.")
}

// BeforeArtifact runs the check's lookup before a remote's .zip or .mod is looked at or fetched (R-GO-012), on every road to it: a
// client's fetch, a virtual repository's member, a background download. It announces no digest: an h1: hash is no digest of the bytes,
// so InspectFill compares it. A virtual repository's request reaches it as its member's.
func (a remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	c, ok := parse(p.Path)
	if !ok || !c.canonical() || (c.kind != kindZip && c.kind != kindMod) || rq == nil || rq.Repo == nil || rq.Repo.Class != formats.Remote {
		return formats.Digests{}, nil
	}
	pl := planOf(*rq, c.module)
	if !pl.looksUp() {
		return formats.Digests{}, sumGate{plan: pl, module: c.module}.decide()
	}
	st, err := portOf(h.FormatData(ID))
	if err != nil {
		return formats.Digests{}, err
	}
	repoID := rq.RepoRef().ID
	g := sumGate{
		plan: pl, module: c.module,
		record: func() (rows.SumRecord, bool, error) { return st.SumRecord(ctx, repoID, c.module, c.version) },
		cached: func() (bool, error) {
			_, stored, err := h.Remote().Cached(ctx, rq, p)
			return stored, err
		},
		lookup: func() (rows.SumRecord, error) { return lookup(ctx, rq, st, pl.db, c.module, c.version) },
		put:    func(r rows.SumRecord) error { return st.PutSumRecord(ctx, nil, repoID, c.module, c.version, r) },
	}
	return formats.Digests{}, g.decide()
}

// checkRecorded compares the h1: hash of a fetched .zip or .mod with what the remote recorded of the version (R-GO-012): the database's
// verified line, where the policy checks, and the hashes of a zip the remote stored before and evicted since, whose row stays live: a
// version never changes, so a refetch of other bytes is refused (R-GO-007). A version the plan looks up and that has no record was not
// looked up (its caller could not contact the database) and is refused, so that nothing is stored unchecked that should be checked.
func checkRecorded(ctx context.Context, rc formats.RemoteContext, c coord, sum string) error {
	st, err := portOf(rc.Data)
	if err != nil {
		return err
	}
	rq := formats.Request{Repo: rc.Repo}
	repoID, err := repoIDOf(rq)
	if err != nil {
		return err
	}
	pl := planOf(rq, c.module)
	rec, found, err := st.SumRecord(ctx, repoID, c.module, c.version)
	if err != nil {
		return err
	}
	want := func(r rows.SumRecord) string {
		if c.kind == kindZip {
			return r.ZipHash
		}
		return r.ModHash
	}
	switch {
	case found && rec.State == rows.SumVerified && pl.checks() && want(rec) != sum:
		return mismatch(c, sum, want(rec), "the checksum database "+rec.Database+" announces")
	case !found && pl.looksUp():
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The remote did not look "+c.module+" "+c.version+" up in its checksum database; nothing is stored.")
	}
	row, held, err := st.Version(ctx, nil, repoID, c.module, c.version)
	if err != nil || !held {
		return err
	}
	if prior := want(rows.SumRecord{ZipHash: row.ZipHash, ModHash: row.ModHash}); prior != sum {
		return mismatch(c, sum, prior, "the remote recorded when it stored the version before")
	}
	return nil
}

// mismatch is the refusal of a fetched file whose h1: hash is not the one recorded: 502 upstream_integrity_mismatch, which the engine
// answers with the security event proxy.integrity_mismatch, and nothing is stored (R-REPO-041).
func mismatch(c coord, got, want, whose string) error {
	what := "zip"
	if c.kind == kindMod {
		what = ".mod"
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "The upstream's "+what+" of "+c.module+" "+c.version+" has the hash "+got+
		", not "+want+" that "+whose+"; it is not stored.")
}

// recordUnchecked records, in the fill's transaction, a version a remote stored without a record as notChecked: the policy ignored the
// database, there was none, or the path is private. A version recorded before keeps its record.
func recordUnchecked(ctx context.Context, tx formats.Tx, st Store, repoID int64, module, v string) error {
	return st.PutSumRecord(ctx, tx, repoID, module, v, rows.SumRecord{State: rows.SumUnchecked})
}

// repoIDOf is the numeric id of a repository, as RepoRef reads it.
func repoIDOf(rq formats.Request) (int64, error) {
	if rq.Repo == nil {
		return 0, errs.E(errs.Internal, errs.CodeInternal, "go: the remote context names no repository")
	}
	if id := rq.RepoRef().ID; id > 0 {
		return id, nil
	}
	return 0, errs.E(errs.Internal, errs.CodeInternal, "go: the repository "+rq.Repo.Name.String()+" has no numeric id")
}
