package authz

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Source reads the inputs of the grant index from the system of record.
type Source interface {
	// Snapshot reads every input in one consistent snapshot and labels it with the
	// epochs of that moment (R-AUTHZ-028 "Consistent build").
	Snapshot(ctx context.Context) (*Snapshot, error)
	// Epochs reads the two epochs with one indexed query. It is the read behind
	// the coalesced epoch read of R-AUTHZ-028 and R-AUTHZ-032.
	Epochs(ctx context.Context) (Label, error)
}

// pgSource is the PostgreSQL implementation of Source.
type pgSource struct {
	db      meta.Runner
	timeout time.Duration
}

// NewPostgresSource returns the Source over the request pool. timeout is
// authz.cache.max_staleness: the deadline of a build and its statement timeout.
func NewPostgresSource(db meta.Runner, timeout time.Duration) Source {
	return &pgSource{db: db, timeout: timeout}
}

var errNoEpochRow = errors.New("authz: cluster_epoch has no row for the area authz or repo_config; the migrations are not applied")

func labelOf(rows []q.ClusterEpoch) (Label, error) {
	var l Label
	var haveAuthz, haveRepo bool
	for _, r := range rows {
		switch r.Area {
		case AreaAuthz:
			l.AuthzEpoch, l.AuthzAt, haveAuthz = r.Epoch, r.ChangedAt.Time, true
		case AreaRepoConfig:
			l.RepoEpoch, l.RepoAt, haveRepo = r.Epoch, r.ChangedAt.Time, true
		}
	}
	if !haveAuthz || !haveRepo {
		return Label{}, errNoEpochRow
	}
	return l, nil
}

func (s *pgSource) Epochs(ctx context.Context) (Label, error) {
	var l Label
	err := s.db.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errors.New("authz: the transaction does not come from the PostgreSQL store")
		}
		rows, err := q.New(ptx).ListClusterEpochs(ctx, []string{AreaAuthz, AreaRepoConfig})
		if err != nil {
			return err
		}
		l, err = labelOf(rows)
		return err
	})
	return l, err
}

// Snapshot is the build of R-AUTHZ-028: one REPEATABLE READ READ ONLY
// transaction on the request pool whose first query reads the epochs, so the
// index is the state of one moment labelled with that moment's epochs.
//
// The build costs four round trips whatever the number of its inputs: BEGIN, the
// isolation level, the statement timeout and the reads in one pipeline
// (q.Pipeline), and COMMIT. With a round trip per read it took nineteen, and a
// database that answered each in 0.3 to 2.4 s made the build pass its deadline of
// authz.cache.max_staleness, so a replica failed its start with "building the
// grant index: timeout".
func (s *pgSource) Snapshot(ctx context.Context) (*Snapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	var out *Snapshot
	err := s.db.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errors.New("authz: the transaction does not come from the PostgreSQL store")
		}
		// The isolation level is chosen before the first query of the
		// transaction.
		if _, err := ptx.Exec(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY"); err != nil {
			return fmt.Errorf("setting the isolation level: %w", err)
		}
		snap := &Snapshot{Started: time.Now()}
		var epochs []q.ClusterEpoch
		// Every read of the pipeline sees the snapshot the transaction took at its
		// first query, so the epochs label exactly the rows the other reads return.
		// The statement timeout is the pipeline's first statement and holds for
		// every later one. It is a step of its own: a step's statements must not
		// depend on an answer, and the pipeline's first pass answers a :one read
		// with no row.
		timeout := func(qs *q.Queries) error {
			if _, err := qs.AuthzBuildStatementTimeout(ctx, strconv.FormatInt(s.timeout.Milliseconds(), 10)); err != nil {
				return fmt.Errorf("setting the statement timeout: %w", err)
			}
			return nil
		}
		err := q.Pipeline(ctx, ptx, timeout, func(qs *q.Queries) error {
			var err error
			if epochs, err = qs.ListClusterEpochs(ctx, []string{AreaAuthz, AreaRepoConfig}); err != nil {
				return err
			}
			if snap.Policies, err = qs.AuthzBuildPolicies(ctx); err != nil {
				return err
			}
			if snap.Selectors, err = qs.AuthzBuildSelectors(ctx); err != nil {
				return err
			}
			if snap.Patterns, err = qs.AuthzBuildPatterns(ctx); err != nil {
				return err
			}
			if snap.Entries, err = qs.AuthzBuildEntries(ctx); err != nil {
				return err
			}
			if snap.Bindings, err = qs.AuthzBuildBindings(ctx); err != nil {
				return err
			}
			if snap.Repositories, err = qs.AuthzBuildRepositories(ctx); err != nil {
				return err
			}
			if snap.Projects, err = qs.AuthzBuildProjects(ctx); err != nil {
				return err
			}
			if snap.ProjectMembers, err = qs.AuthzBuildProjectMembers(ctx); err != nil {
				return err
			}
			if snap.Exposure, err = qs.EndpointsExposureBuild(ctx); err != nil {
				return err
			}
			if snap.CIMappings, err = qs.CiMappingsActive(ctx); err != nil {
				return err
			}
			if snap.AccountGrants, err = qs.AuthzBuildAccountGrants(ctx); err != nil {
				return err
			}
			if snap.Distribution, err = qs.AuthzBuildDistribution(ctx); err != nil {
				return err
			}
			// >>> M2 virtual
			if snap.VirtualMembers, err = qs.AuthzBuildVirtualMembers(ctx); err != nil {
				return err
			}
			snap.DeployTargets, err = qs.AuthzBuildDeployTargets(ctx)
			// <<< M2 virtual
			return err
		})
		if err != nil {
			return err
		}
		if snap.Label, err = labelOf(epochs); err != nil {
			return err
		}
		out = snap
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// The change areas the index depends on (R-AUTHZ-028).
const (
	// AreaAuthz is the change area of policies, role bindings, exposure rules and
	// authorization settings.
	AreaAuthz = cluster.AreaAuthz
	// AreaRepoConfig is the change area of repository rows and virtual membership.
	AreaRepoConfig = "repo_config"
)
