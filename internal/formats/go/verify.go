package gomod

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/gomodfile"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The values of remote.integrity.checksumPolicy the check reads (R-REPO-041); a format names them itself, as it reaches the core only
// through its contract (R-ARCH-008).
const (
	checksumVerifyIfAvailable = "verify-if-available"
	checksumRequire           = "require"
)

// availabilityOffline is the value of remote.availability.mode of a remote that never asks its upstream (R-REPO-030).
const availabilityOffline = "offline"

// What a remote checks against its checksum database (formats/go.md R-GO-012, Q-GO-12, Q-GO-13): R-REPO-041 applied to Go, where the
// database's log announces a version's h1: hashes. A record stands for the plan it was taken under (Q-GO-45): a change of the database or
// the policy, or an absence older than the negative period, makes the next fetch of the version look it up again, stored or not.
//
//	BeforeArtifact (.zip, .mod of a version) ─▶ ignore, pass-through, no database, a private path ─▶ admitted, notChecked at the commit
//	                                         ─▶ a record that stands (the plan's database; an absence within its period)
//	                                              ─▶ admitted (require refuses an absence)
//	                                         ─▶ none, or one that does not stand ─▶ lookup: verified, recorded | absent: recorded,
//	                                              require 502 | failure 502, a stored file admitted but under require
//	                                              a stored file of the version whose h1: the database contradicts ─▶ 502 integrity mismatch
//	                                              a stored file whose lookup the request may not make ─▶ admitted, require 403
//	InspectFill ─▶ h1: of the bytes = the verified record's and the version's row's (an evicted zip's refetch)? else 502 integrity mismatch
//	OnCommit    ─▶ a version without a record is recorded notChecked
//	ServeCheck  ─▶ require, on every route: a .zip or .mod without the database's verified record ─▶ 403 (servecheck.go)

// sumPlan is what a remote's settings say of a version's check: the integrity policy, the database and whether the module is private.
type sumPlan struct {
	policy  string
	db      database
	hasDB   bool
	private bool
	// invalid is the error of a go.checksumDatabase that names no database.
	invalid error
	// absentFor is how long the database's answer that it lacks a version stands: the remote's cache.notFoundTtlSeconds (Q-GO-45).
	absentFor time.Duration
}

// planOf reads the plan of a module from the settings of the request's remote.
func planOf(rq formats.Request, module string) sumPlan {
	st, _ := rq.Repo.Remote()
	pl := planFrom(st.Integrity.ChecksumPolicy, goSettingsOf(rq.Repo.Config), module)
	pl.absentFor = time.Duration(st.Cache.NotFoundTTLSeconds) * time.Second
	return pl
}

// planFrom is the plan of a module under a policy, verify-if-available for one that is not set, and the go section of the remote. It
// leaves absentFor to the caller.
func planFrom(policy string, s settings, module string) sumPlan {
	pl := sumPlan{policy: policy, private: s.private(module)}
	if policy == "" {
		pl.policy = checksumVerifyIfAvailable
	}
	pl.db, pl.hasDB, pl.invalid = databaseOf(s)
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

// holds reports whether a record answers for the plan (Q-GO-45): one the plan's database gave, verified or absent. A record of another
// database, one of the same name under another key included (Q-GO-23370), and a notChecked one, which no lookup gave, do not.
func (pl sumPlan) holds(r rows.SumRecord) bool {
	return (r.State == rows.SumVerified || r.State == rows.SumAbsent) && r.Database == pl.db.ID
}

// stands reports whether the gate takes a record without asking the database again: one that holds, and of an absence one younger
// than absentFor, after which the database is asked whether it learned the version since (Q-GO-45).
func (pl sumPlan) stands(r rows.SumRecord, now time.Time) bool {
	return pl.holds(r) && (r.State != rows.SumAbsent || now.Sub(r.RecordedAt) < pl.absentFor)
}

// sumGate is BeforeArtifact's decision for one file of a version, over the functions that reach the store, the cache and the database.
type sumGate struct {
	plan sumPlan
	// file is the .zip or .mod asked for; now is when.
	file coord
	now  time.Time
	// record reads the version's record; stored reports whether a file of the version is stored and its h1: hash; lookup asks the
	// database; put records what it answered; contradicted writes the security event of a stored file the database contradicts; unasked
	// is require's refusal of a stored file whose lookup the request may not make.
	record       func() (rows.SumRecord, bool, error)
	stored       func(coord) (hash string, ok bool, err error)
	lookup       func() (rows.SumRecord, error)
	put          func(rows.SumRecord) error
	contradicted func(coord)
	unasked      func() error
}

// decide runs the gate (R-GO-012). Under require a remote without a database refuses every module but a private one. A record that
// stands is taken; require refuses an absence, stored or not. Any other version is looked up (lookUp).
func (g sumGate) decide() error {
	if g.plan.policy == checksumRequire && !g.plan.hasDB && g.plan.invalid == nil && !g.plan.private {
		// require is the format's own (Q-GO-32): without a database nothing announces a digest, so nothing is admitted.
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamDigestMissing, "The remote's integrity.checksumPolicy is require, and its "+
			"go.checksumDatabase names no database that announces the hashes of "+g.file.module+".")
	}
	if !g.plan.looksUp() {
		return nil
	}
	rec, found, err := g.record()
	if err != nil {
		return err
	}
	if found && g.plan.stands(rec, g.now) {
		if rec.State == rows.SumAbsent && g.plan.policy == checksumRequire {
			return digestMissing(g.file.module, g.plan.db.Name)
		}
		return nil
	}
	if g.plan.invalid != nil {
		return g.plan.invalid
	}
	return g.lookUp()
}

// lookUp asks the database for a version whose record does not stand, stored or not (Q-GO-45), and records what it answers: the log's
// lines or the database's absence, which require refuses. A verified record speaks for every stored file of the version (Q-GO-10792): one
// whose h1: hash the database contradicts refuses the request, whichever file it asks for, and nothing is recorded, so that every fetch
// asks again. A lookup that fails, or that the request may not make, records nothing: it leaves a stored file served, as the plan of its
// fill admitted it, but under require, which serves no stored file without a verified record (Q-GO-5320). A contradicted file writes the
// security event a fill the database contradicts writes (R-REPO-041).
func (g sumGate) lookUp() error {
	have, stored, err := g.stored(g.file)
	if err != nil {
		return err
	}
	rec, err := g.lookup()
	switch {
	case errors.Is(err, errSumAbsent):
		rec = rows.SumRecord{State: rows.SumAbsent, Database: g.plan.db.ID}
	case err != nil && stored && g.plan.policy != checksumRequire:
		return nil
	case errors.Is(err, formats.ErrOffline) && stored:
		return g.unasked()
	case errors.Is(err, formats.ErrOffline):
		// The caller may not contact the upstream: the engine answers the fill as it answers every one of such a caller, and a fill
		// that happens all the same finds no record that holds and is refused (InspectFill).
		return nil
	case err != nil:
		return err
	}
	if rec.State == rows.SumVerified {
		if err := g.compare(rec, have, stored); err != nil {
			return err
		}
	}
	if err := g.put(rec); err != nil {
		return err
	}
	if rec.State == rows.SumAbsent && g.plan.policy == checksumRequire {
		return digestMissing(g.file.module, g.plan.db.Name)
	}
	return nil
}

// compare holds every stored file of the version to the hashes the database announces: the file asked for, of the hash have where it is
// stored, and the version's other one.
func (g sumGate) compare(rec rows.SumRecord, have string, stored bool) error {
	if err := g.agrees(g.file, rec, have, stored); err != nil {
		return err
	}
	have, stored, err := g.stored(g.file.other())
	if err != nil {
		return err
	}
	return g.agrees(g.file.other(), rec, have, stored)
}

// agrees refuses the request over a stored file of another hash than the database announces, and has the security event written.
func (g sumGate) agrees(c coord, rec rows.SumRecord, have string, stored bool) error {
	want := c.hashIn(rec)
	if !stored || have == want {
		return nil
	}
	g.contradicted(c)
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "The stored "+c.what()+" of "+c.module+" "+c.version+
		" has the hash "+have+", not "+want+" that the checksum database "+g.plan.db.Name+" announces; the version is not served.")
}

// digestMissing is require's refusal of a module the database does not hold (R-REPO-041).
func digestMissing(module, db string) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamDigestMissing, "The checksum database "+db+" does not hold "+module+
		", and the remote's integrity.checksumPolicy is require.")
}

// unverified is require's refusal of a stored file whose lookup the request may not make (R-AUTHZ-008): the delivery rules' own where they
// hold the module back, which is why its name is not sent, else 403 populate_not_permitted, a member's miss in a virtual repository's walk.
func unverified(rq *formats.Request, c coord, db string) error {
	if err := formats.Undelivered(rq, c.module, c.version, rules.KindArtifact); err != nil {
		return err
	}
	why, online := "this request may not make the repository ask it", ""
	if st, ok := rq.Repo.Remote(); ok && st.Availability.Mode == availabilityOffline {
		why, online = "the repository is set to offline and does not ask it", "the repository is online and "
	}
	return errs.E(errs.Forbidden, errs.CodePopulateNotPermitted, "The "+c.what()+" of "+c.module+" "+c.version+" is stored, but the checksum "+
		"database "+db+" has not verified it, as the remote's integrity.checksumPolicy require asks, and "+why+". It is served once "+online+
		"a request that may fetch from the upstream has had it checked.")
}

// BeforeArtifact runs the check's lookup before a remote's .zip or .mod is looked at or fetched (R-GO-012), for a client's
// fetch, a virtual repository's member and a background download of a file that is not stored. It announces no digest: an h1: hash is no
// digest of the bytes, so InspectFill compares it. A virtual repository's request reaches it as its member's.
func (a remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	c, ok := parse(p.Path)
	if !ok || !c.canonical() || (c.kind != kindZip && c.kind != kindMod) || rq == nil || rq.Repo == nil || rq.Repo.Class != formats.Remote {
		return formats.Digests{}, nil
	}
	pl := planOf(*rq, c.module)
	if !pl.looksUp() {
		return formats.Digests{}, sumGate{plan: pl, file: c}.decide()
	}
	st, err := portOf(h.FormatData(ID))
	if err != nil {
		return formats.Digests{}, err
	}
	repoID := rq.RepoRef().ID
	sha256 := map[fileKind][]byte{} // the stored items', for the security event
	g := sumGate{
		plan: pl, file: c, now: time.Now(),
		record: func() (rows.SumRecord, bool, error) {
			sv, err := st.SumServed(ctx, repoID, c.module, c.version)
			return sv.Record, err == nil && c.recordedIn(sv), err
		},
		stored: func(c coord) (hash string, ok bool, err error) {
			hash, sha256[c.kind], ok, err = storedHash(ctx, h, rq, st, repoID, c)
			return hash, ok, err
		},
		lookup:       func() (rows.SumRecord, error) { return lookup(ctx, rq, st, pl.db, c.module, c.version) },
		put:          func(r rows.SumRecord) error { return st.PutSumRecord(ctx, nil, repoID, c.module, c.version, r) },
		contradicted: func(c coord) { h.Remote().IntegrityMismatch(ctx, rq, c.path(), sha256[c.kind]) },
		unasked:      func() error { return unverified(rq, c, pl.db.Name) },
	}
	return formats.Digests{}, g.decide()
}

// recordedIn reports whether the remote has a record that speaks for the file: the version's, but for a zip whose own hash is not the
// verified record's, which a lookup compares again.
func (c coord) recordedIn(sv rows.SumServed) bool {
	r := sv.Record
	return r.State != "" && (r.State != rows.SumVerified || c.kind != kindZip || sv.ZipHash == "" || sv.ZipHash == r.ZipHash)
}

// storedHash is the h1: hash of a version's file where the remote stores it: a zip's from the version's row, which the zip's fill wrote
// from the same bytes, a .mod's from its bytes (at most 16 MiB). sha256 is the stored item's SHA-256; ok is false when the file is not
// stored, or no copy of it can be read: the fill that brings it back is compared as any other (checkRecorded).
func storedHash(ctx context.Context, h formats.Host, rq *formats.Request, st Store, repoID int64, c coord) (hash string, sha256 []byte, ok bool, err error) {
	defer func() {
		if errs.ContentLost(err) {
			hash, sha256, ok, err = "", nil, false, nil
		}
	}()
	it, ok, err := h.Remote().Cached(ctx, rq, c.path())
	if err != nil || !ok {
		return "", nil, false, err
	}
	sha256 = it.Digests.SHA256
	if c.kind == kindZip {
		row, held, err := st.Version(ctx, nil, repoID, c.module, c.version)
		if err != nil {
			return "", nil, false, err
		}
		if !held || row.ZipHash == "" {
			return "", nil, false, errs.E(errs.Internal, errs.CodeInternal, "go: the stored zip of "+c.module+" "+c.version+" has no version row")
		}
		return row.ZipHash, sha256, true, nil
	}
	r, err := h.Items().Open(ctx, it)
	if err != nil {
		return "", nil, false, err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, gomodfile.MaxBytes+1))
	if err != nil {
		return "", nil, false, err
	}
	sum, err := gomodfile.Hash(data)
	return sum, sha256, err == nil, err
}

// checkRecorded compares the h1: hash of a fetched .zip or .mod with what the remote recorded of the version (R-GO-012): a verified line
// of a database, where the policy checks, and the hashes of a zip the remote stored before and evicted since, whose row stays live: a
// version never changes, so a refetch of other bytes is refused (R-GO-007). A version the plan looks up and that has no record of the
// plan's database was not looked up (its caller could not contact the database) and is refused, so that nothing is stored unchecked
// that should be checked. An absence of the plan's database holds here whatever its age: its period decides only when the gate asks
// again, not whether a fill that started within it is stored.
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
	rec, found, err := st.SumRecord(ctx, nil, repoID, c.module, c.version)
	if err != nil {
		return err
	}
	switch {
	case found && rec.State == rows.SumVerified && pl.checks() && c.hashIn(rec) != sum:
		return mismatch(c, sum, c.hashIn(rec), "the checksum database "+databaseName(rec.Database)+" announces")
	case pl.looksUp() && (!found || !pl.holds(rec)):
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The remote did not look "+c.module+" "+c.version+" up in its checksum database; nothing is stored.")
	}
	row, held, err := st.Version(ctx, nil, repoID, c.module, c.version)
	if err != nil || !held {
		return err
	}
	if prior := c.hashIn(rows.SumRecord{ZipHash: row.ZipHash, ModHash: row.ModHash}); prior != sum {
		return mismatch(c, sum, prior, "the remote recorded when it stored the version before")
	}
	return nil
}

// hashIn is the hash a record holds of the file: its zip's or its go.mod's.
func (c coord) hashIn(r rows.SumRecord) string {
	if c.kind == kindZip {
		return r.ZipHash
	}
	return r.ModHash
}

// other is the version's other file: the .mod of a zip, the zip of a .mod.
func (c coord) other() coord {
	if c.kind == kindZip {
		c.kind = kindMod
	} else {
		c.kind = kindZip
	}
	return c
}

// path is the canonical path of a version's zip or .mod.
func (c coord) path() formats.Path {
	p, _ := ZipPath(c.module, c.version)
	if c.kind == kindMod {
		p, _ = ModPath(c.module, c.version)
	}
	return formats.Path{Path: p}
}

// what names the file in a refusal: zip or .mod.
func (c coord) what() string {
	if c.kind == kindMod {
		return ".mod"
	}
	return "zip"
}

// mismatch is the refusal of a fetched file whose h1: hash is not the one recorded: 502 upstream_integrity_mismatch, which the engine
// answers with the security event proxy.integrity_mismatch, and nothing is stored (R-REPO-041).
func mismatch(c coord, got, want, whose string) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "The upstream's "+c.what()+" of "+c.module+" "+c.version+" has the hash "+got+
		", not "+want+" that "+whose+"; it is not stored.")
}

// recordUnchecked records, in the fill's transaction, a version a remote stored without a record as notChecked: the policy ignored the
// database, there was none, or the path is private. A version recorded before keeps its record.
func recordUnchecked(ctx context.Context, tx formats.Tx, st Store, repoID int64, module, v string) error {
	return st.AddSumRecord(ctx, tx, repoID, module, v, rows.SumRecord{State: rows.SumUnchecked})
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
