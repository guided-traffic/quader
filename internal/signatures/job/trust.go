package job

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/sigstore"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
	"github.com/guided-traffic/quader/internal/signatures/store"
	"github.com/guided-traffic/quader/internal/signatures/trust"
)

// scopes are the scopes of one run, built once (R-SIG-008, R-SIG-012, R-SIG-016): the installation's, and one per project with
// enabled anchors of its own while the switch is on; with the blocks, the anchor epoch they were read under, and what the integrity
// check of a keyless scheme or a bundle is handed: the public root in use and the keys and Sigstore roots of the installation's anchors
// (shipped, Helm values, administrator). A project's anchor never takes part in a verdict that is the same for every project.
type scopes struct {
	epoch    int64
	inst     *trust.Scope
	projects map[string]*trust.Scope
	// projectIDs are the keys of projects, sorted.
	projectIDs []string
	blocks     []trust.Block
	keys       scheme.Keys
	roots      []scheme.SigstoreRoot
}

// scopes reads the material of the scopes and builds them.
func (j *Job) scopes(ctx context.Context) (*scopes, error) {
	m, err := j.o.Store.TrustMaterial(ctx)
	if err != nil {
		return nil, fmt.Errorf("the anchors of the scopes: %w", err)
	}
	return buildScopes(m, j.o.Limits, j.o.Log), nil
}

// buildScopes builds the scopes from the material: each Sigstore root is parsed once (the public root in use and each anchor's own);
// an anchor whose material does not parse is skipped and logged. limits are the check's: the trust step tries no key the check would not.
func buildScopes(m store.TrustMaterial, limits scheme.Limits, log *slog.Logger) *scopes {
	sc := &scopes{epoch: m.Epoch, projects: map[string]*trust.Scope{}, blocks: m.Blocks}
	var public *sigstore.Root
	if len(m.PublicRoot) > 0 {
		r, err := sigstore.LoadRoot(m.PublicRoot)
		if err != nil {
			log.Warn("the public Sigstore root in use does not parse; bundles of the public Sigstore are not trusted", "error", err)
		} else {
			public = r
			sc.roots = append(sc.roots, scheme.SigstoreRoot{TrustedRoot: m.PublicRoot})
		}
	}
	own := map[int64]*sigstore.Root{}
	var instAnchors []anchors.Anchor
	byProject := map[string][]anchors.Anchor{}
	for _, a := range m.Anchors {
		if a.Anchor.Parsed == nil {
			log.Warn("a trust anchor's stored material does not parse; the anchor is skipped", "anchor", a.Anchor.ID, "key", a.Anchor.Key,
				"error", a.Err)
			continue
		}
		p := a.Anchor.Parsed
		if p.Sigstore != nil && len(p.Sigstore.TrustedRoot) > 0 {
			r, err := sigstore.LoadRoot(p.Sigstore.TrustedRoot)
			if err != nil {
				log.Warn("a Sigstore anchor's trust root does not parse; the anchor is skipped", "anchor", a.Anchor.ID, "error", err)
				continue
			}
			own[a.Anchor.ID] = r
		}
		if a.Project != "" {
			if m.ProjectAnchors {
				byProject[a.Project] = append(byProject[a.Project], a.Anchor)
			}
			continue // a project's anchor acts in its project's trust step only, never in the integrity check (anchors only add)
		}
		instAnchors = append(instAnchors, a.Anchor)
		sc.keys.OpenPGP = append(sc.keys.OpenPGP, p.OpenPGP...)
		sc.keys.Public = append(sc.keys.Public, p.Public...)
		if _, ok := own[a.Anchor.ID]; ok {
			sc.roots = append(sc.roots, scheme.SigstoreRoot{AnchorID: a.Anchor.ID, TrustedRoot: p.Sigstore.TrustedRoot})
		}
	}
	sc.inst = &trust.Scope{Anchors: instAnchors, PublicRoot: public, Roots: own, Limits: limits}
	for p, list := range byProject {
		sc.projects[p] = &trust.Scope{Anchors: append(slices.Clone(instAnchors), list...), PublicRoot: public, Roots: own, Limits: limits}
		sc.projectIDs = append(sc.projectIDs, p)
	}
	slices.Sort(sc.projectIDs)
	return sc
}

// anyIdentity is the identity of the shipped anchor sigstore-public: every identity of the public Sigstore.
var anyIdentity = regexp.MustCompile(`.*`)

// publicRootVerifies reports whether the public Sigstore root in use verifies the bundle of ev, whatever identity signed it: the record of
// a signature invalid by publisher_mismatch alone that npm's attestations endpoint of a local repository reads (signatures.md R-SIG-084,
// Q-SIG-455). Whether sigstore-public is switched on and whether a block matches the signer are read when the endpoint answers.
func (sc *scopes) publicRootVerifies(ev *scheme.Evidence) bool {
	if sc == nil || sc.inst == nil || sc.inst.PublicRoot == nil || ev == nil || ev.Sigstore == nil {
		return false
	}
	j, err := sigstore.Judge(ev.Sigstore, sc.inst.PublicRoot, sigstore.Identity{Pattern: anyIdentity})
	return err == nil && j.Known
}

// decision is what the trust step decided of one signature: its rows, or, for a no_key signature an anchor's key decided, its
// integrity verdict (an invalid one has no rows, R-SIG-008).
type decision struct {
	rows      []store.TrustRow
	integrity signatures.State
	reason    string
	// keyIDs are the identifiers the anchors' keys that verified the signature add to its key_ids (R-SIG-066).
	keyIDs []string
}

// decide judges a signature in the installation's scope and in the scope of each project that reaches it (R-SIG-008), and only then decides
// the integrity of a no_key one, a fact of the bytes that holds for every scope (R-SIG-012): valid where a key of any of these scopes
// verified it; else invalid where a key the issuer names, which the installation's scope or the check holds, refuted it. A project's anchors
// only add (R-SIG-016, R-SIG-019): its refuting key leaves its project's row untrusted. The rows are those a later run computes from what
// this one stores: where a key added an identifier and there are blocks, every scope is judged again with it.
func decide(sig trust.Signature, sc *scopes, reach []string) decision {
	type judged struct {
		project string
		v       trust.Verdict
	}
	inst := trust.Judge(sig, sc.inst, sc.blocks)
	all := []judged{{project: "", v: inst}}
	for _, p := range reach {
		if s, ok := sc.projects[p]; ok {
			all = append(all, judged{project: p, v: trust.Judge(sig, s, sc.blocks)})
		}
	}
	var d decision
	for _, x := range all {
		if x.v.Integrity == signatures.StateValid {
			d.integrity = signatures.StateValid
		}
		for _, id := range x.v.KeyIDs {
			if !slices.Contains(d.keyIDs, id) {
				d.keyIDs = append(d.keyIDs, id)
			}
		}
	}
	if d.integrity == "" && inst.Integrity == signatures.StateInvalid {
		return decision{integrity: signatures.StateInvalid, reason: inst.Reason}
	}
	if len(d.keyIDs) > 0 && len(sc.blocks) > 0 {
		// An identifier one scope's key added is one of the signature in every scope: a block of it counts in each row (R-SIG-020).
		sig.KeyIDs = append(slices.Clone(sig.KeyIDs), d.keyIDs...)
		if d.integrity == signatures.StateValid {
			sig.State = signatures.StateValid
		}
		for i, x := range all {
			s := sc.inst
			if x.project != "" {
				s = sc.projects[x.project]
			}
			all[i].v = trust.Judge(sig, s, sc.blocks)
		}
	}
	for _, x := range all {
		d.rows = append(d.rows, store.TrustRow{
			SignatureID: sig.ID, Project: x.project, State: x.v.State, AnchorIDs: x.v.AnchorIDs, TimeAnchorIDs: x.v.TimeAnchorIDs,
			BlockID: x.v.BlockID,
		})
	}
	return d
}

// applyTrust computes and writes, in tx, the trust rows of the signatures named under the run's epoch ([writeTrust]). The caller holds
// them, as a check holds the one it judges, so that the stored fields and the projects that reach one stay as read until tx ends.
func applyTrust(ctx context.Context, tx meta.Tx, st Store, sc *scopes, was signatures.State, ids []int64) (invalid []int64, err error) {
	sigs, err := st.TrustOf(ctx, tx, ids)
	if err != nil || len(sigs) == 0 {
		return nil, err
	}
	ds, _, err := decideAll(ctx, tx, st, sc, sigs)
	if err != nil {
		return nil, err
	}
	return writeTrust(ctx, tx, st, sc, was, sigs, ds)
}

// decideAll decides the signatures with the projects that reach them as tx reads them now, which it answers too.
func decideAll(ctx context.Context, tx meta.Tx, st Store, sc *scopes, sigs []trust.Signature) ([]decision, map[int64][]string, error) {
	reach, err := st.ReachingProjects(ctx, tx, idsOf(sigs), sc.projectIDs)
	if err != nil {
		return nil, nil, err
	}
	out := make([]decision, len(sigs))
	for i, s := range sigs {
		out[i] = decide(s, sc, reach[s.ID])
	}
	return out, reach, nil
}

func idsOf(sigs []trust.Signature) []int64 {
	out := make([]int64, len(sigs))
	for i, s := range sigs {
		out[i] = s.ID
	}
	return out
}

// applyBatch computes and writes, in tx, the trust rows of a batch nobody holds. It decides first and holds the signatures after that, so
// that an upload that attaches one waits for the writes and not for the judgement. What was checked or reached by another project in between
// is decided again (R-SIG-008); a signature that went, or lost the state the step judges, is left out.
func applyBatch(ctx context.Context, tx meta.Tx, st Store, sc *scopes, sigs []trust.Signature) error {
	ds, before, err := decideAll(ctx, tx, st, sc, sigs)
	if err != nil {
		return err
	}
	ids := idsOf(sigs)
	held, err := st.HoldTrust(ctx, tx, ids)
	if err != nil {
		return err
	}
	now, err := st.ReachingProjects(ctx, tx, ids, sc.projectIDs)
	if err != nil {
		return err
	}
	var changed []int64
	same := 0
	for i, s := range sigs {
		checked, ok := held[s.ID]
		if !ok {
			continue
		}
		if !checked.Equal(s.CheckedAt) || !slices.Equal(before[s.ID], now[s.ID]) {
			changed = append(changed, s.ID)
			continue
		}
		sigs[same], ds[same] = s, ds[i]
		same++
	}
	if len(changed) > 0 {
		if _, err := applyTrust(ctx, tx, st, sc, "", changed); err != nil {
			return err
		}
	}
	_, err = writeTrust(ctx, tx, st, sc, "", sigs[:same], ds[:same])
	return err
}

// writeTrust writes, in tx, what was decided of the signatures under the run's epoch: the integrity verdict of a no_key signature an
// anchor's key decided is written first, an invalid one keeps no trust row and records signature.invalid. was is the state before the check
// whose write this is, "" for the trust job's: a signature that was invalid and is again records nothing. It answers the signatures it made
// invalid.
func writeTrust(ctx context.Context, tx meta.Tx, st Store, sc *scopes, was signatures.State, sigs []trust.Signature, ds []decision) (invalid []int64, err error) {
	if len(sigs) == 0 {
		return nil, nil
	}
	var rows []store.TrustRow
	written := make([]int64, 0, len(sigs))
	for i, s := range sigs {
		d := ds[i]
		if d.integrity != "" && s.State == signatures.StateNoKey {
			changed, err := st.SetIntegrity(ctx, tx, s.ID, d.integrity, d.reason)
			if err != nil {
				return nil, err
			}
			if d.integrity == signatures.StateInvalid {
				invalid = append(invalid, s.ID)
				if changed && was != signatures.StateInvalid {
					if err := st.RecordInvalid(ctx, tx, s.ID); err != nil {
						return nil, err
					}
				}
				continue
			}
		}
		if len(d.keyIDs) > 0 {
			if err := st.AddKeyIDs(ctx, tx, s.ID, d.keyIDs); err != nil {
				return nil, err
			}
		}
		rows = append(rows, d.rows...)
		written = append(written, s.ID)
	}
	if err := st.DeleteTrust(ctx, tx, invalid); err != nil {
		return nil, err
	}
	return invalid, st.WriteTrust(ctx, tx, sc.epoch, written, rows)
}

// RunTrustStep is the handler of signature-trust (R-SIG-012): with the arguments of a project (TrustReach) the run for that project, without
// any the recomputation of every row.
func (j *Job) RunTrustStep(ctx context.Context, run Run, args json.RawMessage) error {
	var a TrustReach
	if len(args) > 0 {
		if err := json.Unmarshal(args, &a); err != nil {
			return fmt.Errorf("the arguments of %s: %w", KindTrust, err)
		}
	}
	if a.Project == "" {
		return j.RunTrust(ctx, run)
	}
	return j.RunTrustReach(ctx, run, a)
}

// RunTrustReach computes the rows of a project for the signatures it reaches and has no row of the current epoch of (R-SIG-012): those of a
// repository a virtual one of it started to list, or of one moved into it. It forgets no row, reads no blob and asks the state, so a run
// repeated or asked for twice finds nothing to do. A project whose own anchors do not apply has no row of its own, and the run ends. It
// first waits for the checks that may have read the reach before it changed (AwaitChecks), unless a run it goes on for did (Awaited), and
// with Refuted asks again about the signatures a named key refuted. After the slice, or when the anchor epoch moved, it enqueues the rest.
func (j *Job) RunTrustReach(ctx context.Context, run Run, a TrustReach) error {
	deadline := j.deadline()
	sc, err := j.scopes(ctx)
	if err != nil {
		return err
	}
	var judged int64
	more := false
	if _, ok := sc.projects[a.Project]; ok {
		repos, err := j.o.Store.ReachedRepositories(ctx, a.Project)
		if err != nil {
			return fmt.Errorf("the repositories the project reaches: %w", err)
		}
		if !a.Awaited {
			for _, repo := range repos {
				if err := j.o.Store.AwaitChecks(ctx, repo, batch); err != nil {
					return err
				}
			}
		}
		if a.Refuted {
			if err := j.o.Store.RecheckReached(ctx, a.Project); err != nil {
				return fmt.Errorf("the refuted signatures the project reaches: %w", err)
			}
		}
		for i := 0; i < len(repos) && !more; i++ {
			var n int64
			n, more, err = j.trustBatches(ctx, sc, deadline, func(tx meta.Tx, after int64) ([]trust.Signature, error) {
				return j.o.Store.TrustReachBatch(ctx, tx, a.Project, repos[i], after, sc.epoch, batch)
			})
			if err != nil {
				return err
			}
			judged += n
		}
	}
	if judged > 0 {
		j.gauges(ctx)
	}
	result := map[string]any{"project": a.Project, "judged": judged, "epoch": sc.epoch}
	if more && j.o.EnqueueTrustReach != nil {
		rest := TrustReach{Project: a.Project, Awaited: true}
		if err := j.o.DB.InTx(ctx, func(tx meta.Tx) error { return j.o.EnqueueTrustReach(ctx, tx, rest) }); err != nil {
			return err
		}
		result["continued"] = true
	}
	return run.SetResult(result)
}

// RunTrust recomputes every row that is due for it (R-SIG-012): it builds the scopes once, drops the trust rows of signatures in a state
// without a trust step, then works the valid and no_key signatures whose installation row was computed under an older epoch or is
// missing (trustBatches), and then follows the held provenances once per epoch (followHeld).
// It reads no blob, no item and no upstream. After the slice, or when the anchor epoch moved since it built its scopes, it enqueues the rest.
func (j *Job) RunTrust(ctx context.Context, run Run) error {
	deadline := j.deadline()
	sc, err := j.scopes(ctx)
	if err != nil {
		return err
	}
	var dropped int64
	for {
		n, err := j.o.Store.DropOtherTrust(ctx, batch)
		if err != nil {
			return fmt.Errorf("the trust rows of signatures without a trust step: %w", err)
		}
		dropped += n
		if n < batch {
			break
		}
	}
	judged, more, err := j.trustBatches(ctx, sc, deadline, func(tx meta.Tx, after int64) ([]trust.Signature, error) {
		return j.o.Store.TrustBatch(ctx, tx, after, sc.epoch, batch)
	})
	if err != nil {
		return err
	}
	if !more {
		switch err := j.followHeld(ctx, sc.epoch); {
		case errors.Is(err, errEpochMoved):
			more = true
		case err != nil:
			return fmt.Errorf("the held provenances: %w", err)
		}
	}
	j.gauges(ctx)
	result := map[string]any{"judged": judged, "dropped": dropped, "epoch": sc.epoch}
	if more && j.o.EnqueueTrust != nil {
		if err := j.o.DB.InTx(ctx, func(tx meta.Tx) error { return j.o.EnqueueTrust(ctx, tx) }); err != nil {
			return err
		}
		result["continued"] = true
	}
	return run.SetResult(result)
}

// trustBatches computes the trust rows of what next answers after an ID, in batches of at most 10,000 in id order, one transaction each
// (applyBatch). It answers how many signatures it judged, and whether it left some to a run of their own: the slice ended, or the anchor
// epoch moved since the scopes were built (the batch is then rolled back, holdEpoch).
func (j *Job) trustBatches(ctx context.Context, sc *scopes, deadline time.Time, next func(tx meta.Tx, after int64) ([]trust.Signature, error)) (judged int64, more bool, err error) {
	after := int64(0)
	for {
		if ctx.Err() != nil {
			return judged, false, context.Cause(ctx)
		}
		if j.past(deadline) {
			return judged, true, nil
		}
		var n int
		var last int64
		err := j.o.DB.InTx(ctx, func(tx meta.Tx) error {
			sigs, err := next(tx, after)
			if n = len(sigs); err != nil || n == 0 {
				return err
			}
			last = sigs[n-1].ID
			if err := j.followed(ctx, tx, idsOf(sigs), func() error { return applyBatch(ctx, tx, j.o.Store, sc, sigs) }); err != nil {
				return err
			}
			return holdEpoch(ctx, tx, j.o.Store, sc.epoch)
		})
		switch {
		case errors.Is(err, errEpochMoved):
			return judged, true, nil // the rest goes to a run that builds its scopes from the anchors of now
		case err != nil:
			return judged, false, fmt.Errorf("the trust step: %w", err)
		}
		if n > 0 && j.o.SignalAll != nil {
			j.o.SignalAll() // a batch of trust rows committed: every waiting download of a gate reads again (R-SIG-067)
		}
		judged, after = judged+int64(n), last
		if n < batch {
			return judged, false, nil
		}
	}
}

// followHeld raises, once per anchor epoch, what is rendered by the held provenances (R-SIG-028, R-SIG-084): such a provenance is invalid
// and has no trust row, and npm's attestations endpoint serves it while no block matches its signer and sigstore-public is on, read when
// it answers. A block, its removal or the switch therefore changes what the endpoint serves without a write the follower sees, so the
// trust step that the change woke calls Options.Follow with every held provenance, in one transaction whose last statement records the
// epoch (errEpochMoved when it moved: the run that the move woke does it again). A run at the epoch recorded reads one row.
func (j *Job) followHeld(ctx context.Context, epoch int64) error {
	if j.o.Follow == nil {
		return nil
	}
	done, err := j.o.Store.HeldEpoch(ctx)
	if err != nil || done == epoch {
		return err
	}
	return j.o.DB.InTx(ctx, func(tx meta.Tx) error {
		ids, err := j.o.Store.Held(ctx, tx)
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			if err := j.followed(ctx, tx, ids, func() error { return nil }); err != nil {
				return err
			}
		}
		set, err := j.o.Store.SetHeldEpoch(ctx, tx, epoch)
		if err != nil {
			return err
		}
		if !set {
			return errEpochMoved
		}
		return nil
	})
}

// askAgainAfter is how old the last run of the task signature-trust-root is when signature-verify asks for the next one.
const askAgainAfter = time.Hour

// asksForRoot reports whether a refresh of the public root and npm's keys is asked for beside the task's schedule (Q-SIG-109510): a restore
// holds one of them, the refresh is on, and the last run, failed or not, is none or older than an hour.
func asksForRoot(refresh, held bool, lastRun, now time.Time) bool {
	return refresh && held && (lastRun.IsZero() || now.Sub(lastRun) > askAgainAfter)
}

// askForRoot queues a refresh where asksForRoot says so, and reports whether it did; nothing is added while one is queued or running. It asks
// the state and not a job's history, so a run that failed, one that was lost and a hold the backup carried are all asked for. A hold that
// does not read is logged and asks for nothing: the run goes on with its checks.
func (j *Job) askForRoot(ctx context.Context) (bool, error) {
	if !j.o.TrustRoot.Refresh || j.o.EnqueueTrustRoot == nil {
		return false, nil
	}
	held, lastRun, err := j.o.Store.RootsHeld(ctx)
	if err != nil {
		j.o.Log.WarnContext(ctx, "whether a restore holds the public Sigstore root was not read", "error", err)
		return false, nil
	}
	if !asksForRoot(j.o.TrustRoot.Refresh, held, lastRun, j.o.Now()) {
		return false, nil
	}
	if err := j.o.DB.InTx(ctx, func(tx meta.Tx) error { return j.o.EnqueueTrustRoot(ctx, tx) }); err != nil {
		return false, fmt.Errorf("ask for a refresh of the held public Sigstore root: %w", err)
	}
	return true, nil
}

// The code of the event signature.trust_root.failed.
const codeRefreshFailed = "refresh_failed"

// RunTrustRoot is the handler of signature-trust-root (R-SIG-017): skipped while signatures.trust_root.refresh is off; else it fetches
// the TUF metadata through the outbound client, verifies the chain from the newest TUF root Quader knows (the last refresh's, the release's
// or the embedded one), and stores the two targets when their TUF version is newer than the stored one and the release's, or when what was
// kept does not verify any more (Q-SIG-4040; the store raises the epoch, wakes the trust job and records signature.trust_root.updated). Its
// success ends the hold of a restore (Q-SIG-8430). A failure, metadata older than what was verified before or than a restore holds the root
// for (Q-SIG-45710) included, keeps what was there, is kept in the settings and records signature.trust_root.failed at most once a day; the
// run itself ends without an error, so that the queue does not retry it: the next run is the task's next slot, or the one askForRoot asks for
// while a restore holds a document.
func (j *Job) RunTrustRoot(ctx context.Context, run Run) error {
	if !j.o.TrustRoot.Refresh {
		return run.SetResult(map[string]string{"skipped": "signatures.trust_root.refresh is off"})
	}
	url := j.o.TrustRoot.URL
	if url == "" {
		url = shipped.DefaultURL
	}
	kept, err := j.o.Store.KeptTUFRoot(ctx)
	if err != nil {
		return err
	}
	r, err := j.refresh(ctx, shipped.RefreshOptions{URL: url, Client: j.o.Client, Now: j.o.Now(), Root: shipped.NewestRoot(kept)})
	if err != nil {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		return j.refreshFailed(ctx, run, url, err)
	}
	stored, err := j.o.Store.StoreTrustRoot(ctx, r)
	var back *shipped.RollbackError
	if errors.As(err, &back) {
		return j.refreshFailed(ctx, run, url, back)
	}
	if err != nil {
		return err
	}
	j.gauges(ctx)
	return run.SetResult(map[string]any{"tufVersion": r.TUFVersion, "stored": stored})
}

// refreshFailed keeps the failure of a refresh from url and ends the run with it. The stored failure and the job's result are shown in
// answers: an address in the error keeps no value Quader did not write (R-OPS-013 rule 7), a redirect of the repository's host to a signed
// address included.
func (j *Job) refreshFailed(ctx context.Context, run Run, url string, err error) error {
	j.o.Log.WarnContext(ctx, "the public Sigstore root was not refreshed", "url", observability.ScrubAddress(url), "error", err)
	detail := observability.Scrub(err.Error())
	if err := j.o.Store.TrustRootFailed(ctx, codeRefreshFailed, detail); err != nil {
		return err
	}
	j.gauges(ctx)
	return run.SetResult(map[string]string{"failed": detail})
}
