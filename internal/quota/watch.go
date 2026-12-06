package quota

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TaskWatch is the task quota-watch: queue maintenance, every minute by default (maintenance.tasks.quota-watch).
const TaskWatch = "quota-watch"

// WatchSchedule is the task's default schedule.
const WatchSchedule = "* * * * *"

// WatchResult is what one run of quota-watch did, the result its job records.
type WatchResult struct {
	// Repositories and Projects are the scopes with a quota the run read.
	Repositories int `json:"repositories"`
	Projects     int `json:"projects"`
	// Reached and Cleared count the transitions the run recorded.
	Reached int `json:"reached"`
	Cleared int `json:"cleared"`
	// Capacity is the capacity guard's state the run found (none, ok, warning, limit); CapacityChanged is set when it recorded a
	// transition of it.
	Capacity        string `json:"capacity"`
	CapacityChanged bool   `json:"capacityChanged"`
}

// scopeState is one scope with a quota as a run reads it.
type scopeState struct {
	scope       Scope
	id          string
	name        string
	project     string
	quota, used int64
}

func (s scopeState) reached() bool { return s.used >= s.quota }

// Watch is one run of quota-watch (R-STOR-029): it reads every repository and project with a quota and its gross size, and records
// a transition to or from the quota once, as storage.quota.reached or storage.quota.cleared, and then the capacity guard's state
// (watchCapacity). Which run records it is decided by the
// row of storage_limit_state that it inserts or deletes in the event's transaction, so two runs at once record nothing twice. A
// scope whose quota was removed, or that is gone, is cleared: with an event when it still exists, without one when it is gone.
func (s *Service) Watch(ctx context.Context) (WatchResult, error) {
	var res WatchResult
	var scopes []scopeState
	known := map[[2]string]bool{}
	var states []q.StorageLimitStatesRow
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		repos, err := qs.QuotaWatchRepositories(ctx)
		if err != nil {
			return err
		}
		for _, r := range repos {
			if r.QuotaBytes <= 0 {
				continue
			}
			scopes = append(scopes, scopeState{scope: ScopeRepository, id: r.ID, name: r.Name, project: r.ProjectKey, quota: r.QuotaBytes, used: r.Used})
		}
		projects, err := qs.QuotaWatchProjects(ctx)
		if err != nil {
			return err
		}
		for _, p := range projects {
			scopes = append(scopes, scopeState{scope: ScopeProject, id: p.ID, name: p.Key, project: p.Key, quota: p.QuotaBytes, used: p.Used})
		}
		states, err = qs.StorageLimitStates(ctx)
		return err
	})
	if err != nil {
		return res, err
	}
	for _, st := range states {
		known[[2]string{st.Scope, st.ScopeID}] = true
	}
	seen := map[[2]string]bool{}
	for _, sc := range scopes {
		key := [2]string{string(sc.scope), sc.id}
		seen[key] = true
		if sc.scope == ScopeRepository {
			res.Repositories++
		} else {
			res.Projects++
		}
		switch {
		case sc.reached() && !known[key]:
			ok, err := s.transition(ctx, sc, true)
			if err != nil {
				return res, err
			}
			if ok {
				res.Reached++
			}
		case !sc.reached() && known[key]:
			ok, err := s.transition(ctx, sc, false)
			if err != nil {
				return res, err
			}
			if ok {
				res.Cleared++
			}
		}
	}
	// A state whose scope has no quota any more: cleared, silently when the scope is gone. The run cannot tell a removed quota of a
	// living scope from a gone scope without a read of its own, so it writes no event for either; the quota's removal is its own
	// event (storage.quota.changed, repository.updated).
	for _, st := range states {
		key := [2]string{st.Scope, st.ScopeID}
		if seen[key] {
			continue
		}
		if err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
			qs, err := queries(tx)
			if err != nil {
				return err
			}
			_, err = qs.StorageLimitCleared(ctx, q.StorageLimitClearedParams(st))
			return err
		}); err != nil {
			return res, err
		}
	}
	return res, s.watchCapacity(ctx, &res)
}

// transition inserts or deletes the scope's state and records its event in one transaction; false when another run did it first.
func (s *Service) transition(ctx context.Context, sc scopeState, reached bool) (bool, error) {
	done := false
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		var n int64
		typ, outcome := audit.EventStorageQuotaCleared, audit.Success
		if reached {
			typ, outcome = audit.EventStorageQuotaReached, audit.Warning
			n, err = qs.StorageLimitReached(ctx, q.StorageLimitReachedParams{Scope: string(sc.scope), ScopeID: sc.id})
		} else {
			n, err = qs.StorageLimitCleared(ctx, q.StorageLimitClearedParams{Scope: string(sc.scope), ScopeID: sc.id})
		}
		if err != nil || n == 0 {
			return err
		}
		details, err := json.Marshal(map[string]any{"scope": sc.scope, "quota": sc.name, "limitBytes": sc.quota, "usedBytes": sc.used})
		if err != nil {
			return err
		}
		ev := audit.Event{
			Type: typ, Outcome: outcome, Actor: audit.Actor{Kind: "system", Name: "worker"}, Project: sc.project, Details: details,
		}
		if sc.scope == ScopeRepository {
			ev.Repository = sc.name
		}
		if err := s.o.Audit.RecordTx(ctx, tx, ev); err != nil {
			return err
		}
		done = true
		return nil
	})
	if err == nil && done {
		s.o.Log.Info("storage quota "+map[bool]string{true: "reached", false: "cleared"}[reached],
			"scope", string(sc.scope), "quota", sc.name, "limit_bytes", sc.quota, "used_bytes", sc.used)
	}
	return done, err
}
