package triage

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// JobRun is what the end of dismissals needs of a job's run: its result.
type JobRun interface {
	SetResult(v any) error
}

// ExpireDismissals is the handler of the task vuln-dismissal-expiry (R-VULN-031): every dismissed finding whose end has passed
// returns to the status it had before it was dismissed (vuln.StatusAfterDismissal; a block set in triage returns with it), in
// batches of MaxBulk findings per transaction. Each return writes the history row `reopened` with the change dismissal_expired and
// the audit event vulnerability.finding.reopened by the system actor, with `block: "set"` and the journal entry when the finding
// blocks its version again under the repository's current policy, in the shape of the evaluation's reopen, so the Bastions and a
// restore learn the block as they learn that one (R-HA-054, R-BAS-015). The result counts the findings returned.
func (s *Service) ExpireDismissals(ctx context.Context, run JobRun) error {
	if s.o.Runner == nil {
		return errors.New("vuln triage: the end of dismissals needs a transaction runner")
	}
	returned := 0
	for {
		if err := ctx.Err(); err != nil {
			return context.Cause(ctx)
		}
		var read, done int
		if err := s.o.Runner.InTx(ctx, func(tx meta.Tx) error {
			var err error
			read, done, err = s.expireBatch(ctx, tx)
			return err
		}); err != nil {
			return err
		}
		returned += done
		// A batch that returned nothing it read would read the same rows again: the next run finds them.
		if read < MaxBulk || done == 0 {
			return run.SetResult(map[string]int{"returned": returned})
		}
	}
}

// expireBatch returns one batch of ended dismissals in tx: it reports how many it read and how many it returned.
func (s *Service) expireBatch(ctx context.Context, tx meta.Tx) (read, done int, err error) {
	locked, err := s.o.Store.DismissalsEnded(ctx, tx, MaxBulk)
	if err != nil || len(locked) == 0 {
		return 0, 0, err
	}
	repos, err := s.o.Repositories.List(ctx)
	if err != nil {
		return 0, 0, err
	}
	policy := map[string]vuln.Policy{}
	for _, r := range repos {
		policy[r.Name.String()] = r.VulnerabilityPolicy(s.o.Enabled, s.o.Enforcement)
	}
	ev, err := store.EvalOf(tx)
	if err != nil {
		return 0, 0, err
	}
	for _, l := range locked {
		to := vuln.StatusAfterDismissal(l.BeforeDismissal)
		// The row is locked: the change holds unless the finding is no longer the one read, which the lock rules out.
		set, err := ev.SetStatus(ctx, l.ID, vuln.StatusDismissed, l.Revision, to)
		if err != nil {
			return 0, 0, err
		}
		if !set {
			continue
		}
		change := map[string]string{"change": vuln.DismissalExpired, "until": rfc3339(l.DismissedUntil)}
		if err := ev.AddEvent(ctx, l.ID, vuln.ChangeReopened, vuln.StatusDismissed, to, "", change); err != nil {
			return 0, 0, err
		}
		if s.o.FindingsChanged != nil {
			s.o.FindingsChanged(tx, l.RepoID)
		}
		if err := s.recordExpiry(ctx, tx, l, to, blockChange(policy[l.Repository], l, to)); err != nil {
			return 0, 0, err
		}
		done++
	}
	return len(locked), done, nil
}

// recordExpiry writes the audit event of one ended dismissal, in its transaction: the shape of the evaluation's reopen
// (internal/vuln/evaluate), so that mapBlock of the Bastions' feed and the journal's replay read it without a case of their own.
func (s *Service) recordExpiry(ctx context.Context, tx meta.Tx, l store.Locked, to vuln.Status, block string) error {
	data := map[string]string{
		"finding": l.ID, "advisory": l.Advisory, "change": vuln.DismissalExpired, "from": string(vuln.StatusDismissed), "to": string(to),
		"until": rfc3339(l.DismissedUntil),
	}
	ev := audit.Event{
		Type: audit.EventVulnFindingReopened, Actor: audit.Actor{Kind: "system", Name: "vulnerability-scanning"}, Outcome: audit.Success,
		Repository: l.Repository, Path: l.Package + "@" + l.Version,
	}
	if block == BlockSet {
		data["block"] = BlockSet
		entry, err := vuln.NewBlockEntry(l.ID, l.RepoID, l.Repository, l.Ecosystem, l.Package, l.Version, l.Advisory, string(l.Kind), l.Severity).JSON()
		if err != nil {
			return err
		}
		ev.Journal = entry
	}
	details, err := json.Marshal(data)
	if err != nil {
		return err
	}
	ev.Details = details
	return s.o.Recorder.RecordTx(ctx, tx, ev)
}
