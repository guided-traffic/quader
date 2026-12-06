package runstoretest

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/backup"
)

// Verifications is an in-memory record of verifications ([backup.VerificationStore] and [backup.VerificationReader]). The zero
// value is ready to use.
type Verifications struct {
	mu   sync.Mutex
	rows []backup.Verification
	// Now returns the clock; nil is time.Now.
	Now func() time.Time
	// RecordErr is returned by Record instead of inserting, the case of a login that may not write the table or a database that
	// does not answer.
	RecordErr error
}

var (
	_ backup.VerificationStore  = (*Verifications)(nil)
	_ backup.VerificationReader = (*Verifications)(nil)
)

func (m *Verifications) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

// Rows returns copies of all rows, oldest first.
func (m *Verifications) Rows() []backup.Verification {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]backup.Verification(nil), m.rows...)
}

// Record implements backup.VerificationStore.
func (m *Verifications) Record(_ context.Context, v backup.NewVerification) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.RecordErr != nil {
		return m.RecordErr
	}
	now := m.now()
	m.rows = append(m.rows, backup.Verification{
		ID: v.ID, Trigger: v.Trigger, Scope: v.Scope, Deep: v.Deep, Target: v.Target, Pod: v.Pod, JobName: v.JobName,
		QuaderVersion: v.QuaderVersion, State: v.State, NewestBackupID: v.NewestBackupID, NewestSnapshotAt: v.NewestSnapshotAt,
		CompleteBackups: v.CompleteBackups, FindingsCount: v.FindingsCount, Result: v.Result, Error: v.Error,
		StartedAt: now.Add(-v.Duration), FinishedAt: now,
	})
	return nil
}

// Add inserts a row as it is, for the readers' tests.
func (m *Verifications) Add(v backup.Verification) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows = append(m.rows, v)
}

// PruneVerifications implements backup.VerificationStore.
func (m *Verifications) PruneVerifications(_ context.Context, older time.Duration) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var kept []backup.Verification
	var n int64
	for _, r := range m.rows {
		if m.now().Sub(r.FinishedAt) > older {
			n++
			continue
		}
		kept = append(kept, r)
	}
	m.rows = kept
	return n, nil
}

// newestFirst returns the rows the filter selects, newest first by (finished_at, id).
func (m *Verifications) newestFirst(f backup.VerificationFilter) []backup.Verification {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []backup.Verification
	for _, r := range m.rows {
		if (f.State == "" || string(r.State) == f.State) && (f.Trigger == "" || string(r.Trigger) == f.Trigger) {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].FinishedAt.Equal(out[j].FinishedAt) {
			return out[i].FinishedAt.After(out[j].FinishedAt)
		}
		return out[i].ID > out[j].ID
	})
	return out
}

// ListVerifications implements backup.VerificationReader.
func (m *Verifications) ListVerifications(_ context.Context, f backup.VerificationFilter) ([]backup.Verification, error) {
	var out []backup.Verification
	for _, r := range m.newestFirst(f) {
		if a := f.After; a != nil && (r.FinishedAt.After(a.FinishedAt) || (r.FinishedAt.Equal(a.FinishedAt) && r.ID >= a.ID)) {
			continue
		}
		out = append(out, r)
		if f.Limit > 0 && len(out) >= f.Limit {
			break
		}
	}
	return out, nil
}

// CountVerifications implements backup.VerificationReader.
func (m *Verifications) CountVerifications(_ context.Context, f backup.VerificationFilter) (int64, error) {
	return int64(len(m.newestFirst(f))), nil
}

// LastVerification implements backup.VerificationReader.
func (m *Verifications) LastVerification(context.Context) (backup.Verification, bool, error) {
	for _, r := range m.newestFirst(backup.VerificationFilter{}) {
		if r.State == backup.StateCompleted || r.State == backup.StateFailed {
			return r, true, nil
		}
	}
	return backup.Verification{}, false, nil
}
