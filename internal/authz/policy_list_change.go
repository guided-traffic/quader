package authz

import (
	"context"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/meta"
)

// PolicyListChange is a change of a policy's principal list that another area's write makes in its own transaction: a CI mapping
// that adds or removes its principal in the policies it lists, or releases them when it is deleted (R-CI-013, Q-CI-35). The policy's
// own event, authz.policy.updated with the journal entry of R-AUTHZ-031, records it as an edit of the policy would.
type PolicyListChange struct {
	name   string
	before *journalState
}

// BeginPolicyListChange reads the state of the policy with the stored name before the change, in tx. Call it before the entry is
// added or removed.
func BeginPolicyListChange(ctx context.Context, tx meta.Tx, name string) (*PolicyListChange, error) {
	qs, err := queriesOf(tx)
	if err != nil {
		return nil, err
	}
	var s Service
	p, err := s.load(ctx, qs, name)
	if err != nil {
		return nil, err
	}
	before, err := s.snapshotState(ctx, qs, p)
	if err != nil {
		return nil, err
	}
	return &PolicyListChange{name: name, before: before}, nil
}

// Record registers the policy's event behind the change log's note of tx: the state after and the policy's version are read when the
// note is written, after every change of the transaction (a principal row deleted later takes its entries with it), and the event
// carries the epoch the transaction produced. Call it after the change area authz was notified in tx. A policy whose access-bearing
// state did not change records nothing.
func (c *PolicyListChange) Record(tx meta.Tx, rec audit.Recorder, actor audit.Actor) {
	var epoch int64
	afterEpoch(tx, &epoch, func(ctx context.Context, tx meta.Tx, epoch int64) error {
		qs, err := queriesOf(tx)
		if err != nil {
			return err
		}
		var s Service
		p, err := s.load(ctx, qs, c.name)
		if err != nil {
			return err
		}
		after, err := s.snapshotState(ctx, qs, p)
		if err != nil {
			return err
		}
		if sameEntries(c.before, after) {
			return nil
		}
		return rec.RecordTx(ctx, tx, policyEventOf(EventPolicyUpdated, actor, p, c.before, after, epoch, true))
	})
}

// sameEntries reports whether two states list the same principals with the same actions; the state is sorted by principal ID.
func sameEntries(a, b *journalState) bool {
	if len(a.Entries) != len(b.Entries) {
		return false
	}
	for i := range a.Entries {
		x, y := a.Entries[i], b.Entries[i]
		if x.PrincipalID != y.PrincipalID || len(x.Actions) != len(y.Actions) {
			return false
		}
		for j := range x.Actions {
			if x.Actions[j] != y.Actions[j] {
				return false
			}
		}
	}
	return true
}
