package upstream

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/repository"
)

// MetricSecretUnresolved is the gauge of the background check (R-REPO-033, Q-REPO-497).
const MetricSecretUnresolved = "quader_remote_secret_unresolved" //nolint:gosec // G101: the name of a metric, no credential

// RepositoryLister lists the repositories of the replica's snapshot; *repository.SnapshotReader implements it.
type RepositoryLister interface {
	List(ctx context.Context) ([]repository.Repository, error)
}

// SecretCheckOptions configure [Clients.SecretCheck].
type SecretCheckOptions struct {
	Repos RepositoryLister
	// Metrics registers the gauge; nil registers nothing.
	Metrics prometheus.Registerer
	// Replica is the replica's instance name, which the state carries: the state is this replica's.
	Replica string
	// Settings reads a repository's remote section; nil is repository.Repository.Remote. A test's seam.
	Settings func(repository.Repository) (repository.RemoteSettings, bool)
}

// CredentialCheck is what the background check last found for one repository on this replica (R-REPO-033, Q-REPO-497).
type CredentialCheck struct {
	// Version is the configuration version the check read: a state of another version is not the current one's.
	Version int64
	// Resolved: every file of the credential could be read and holds a usable value.
	Resolved bool
	// Detail is the reason of an unresolved credential: the file and why, never its content.
	Detail string
	// Since is when this replica first found the current state; Checked is the last read.
	Since, Checked time.Time
	Replica        string
}

// SecretCheck resolves, in the background, the credential of every remote repository that is read from a file: a secretRef of
// /remote/password (the form <domain>/<file>) and the files of an account the configuration declares (R-REPO-077). It reads them as
// often as a client re-reads them (RefreshInterval), so a file that appears, changes or goes is found within that interval. A failure
// is logged once, sets quader_remote_secret_unresolved{repo} to 1 and is the repository's state; a file that becomes usable again
// clears all three. The check stops and fails nothing: readiness never depends on it, and a fetch still answers 502
// upstream_secret_unavailable by itself.
type SecretCheck struct {
	c     *Clients
	o     SecretCheckOptions
	gauge *prometheus.GaugeVec
	log   *slog.Logger

	mu    sync.Mutex
	state map[int64]checked

	cancel context.CancelFunc
	done   chan struct{}
}

// checked is the state of a repository and the label its series carries.
type checked struct {
	CredentialCheck
	name string
}

// SecretCheck returns the background check over the clients' resolver, accounts, clock and log.
func (c *Clients) SecretCheck(o SecretCheckOptions) *SecretCheck {
	if o.Settings == nil {
		o.Settings = repository.Repository.Remote
	}
	s := &SecretCheck{
		c: c, o: o, log: c.o.Log, state: map[int64]checked{},
		gauge: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: MetricSecretUnresolved,
			Help: "1 while the credential of a remote repository that is read from a file cannot be resolved on this replica, 0 once it can.",
		}, []string{"repo"}),
	}
	if o.Metrics != nil {
		o.Metrics.MustRegister(s.gauge)
	}
	return s
}

// Name implements the composition root's component.
func (s *SecretCheck) Name() string { return "upstream-secret-check" }

// Start begins the passes in the background and returns at once: the replica's readiness does not wait for the first one.
func (s *SecretCheck) Start(ctx context.Context) error {
	lctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	s.cancel, s.done = cancel, make(chan struct{})
	panics.Go(s.log, "the background check of the upstream credentials", func() {
		t := time.NewTicker(RefreshInterval)
		defer t.Stop()
		for {
			s.Pass(lctx)
			select {
			case <-lctx.Done():
				return
			case <-t.C:
			}
		}
	}, func(error) { close(s.done) })
	return nil
}

// Stop ends the passes.
func (s *SecretCheck) Stop(context.Context) error {
	if s.cancel != nil {
		s.cancel()
		<-s.done
	}
	return nil
}

// Forget drops the series of a repository name that left the snapshot (R-OPS-007).
func (s *SecretCheck) Forget(name string) {
	s.gauge.DeletePartialMatch(prometheus.Labels{"repo": name})
}

// State answers the state of a repository on this replica, false when its credential is not read from a file or was not checked yet.
func (s *SecretCheck) State(repoID int64) (CredentialCheck, bool) {
	if s == nil {
		return CredentialCheck{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.state[repoID]
	return st.CredentialCheck, ok
}

// Pass checks every remote repository of the snapshot once. A repository that no longer has a file credential, is disabled or is
// being deleted leaves the state and its series goes.
func (s *SecretCheck) Pass(ctx context.Context) {
	repos, err := s.o.Repos.List(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.log.Debug("upstream: the background check of the credentials could not list the repositories; the next pass tries again", "error", err)
		}
		return
	}
	seen := map[int64]bool{}
	for _, r := range repos {
		id, read, ok := s.reads(r)
		if !ok {
			continue
		}
		seen[id] = true
		s.record(id, r, read())
	}
	s.mu.Lock()
	var gone []string
	for id, st := range s.state {
		if !seen[id] {
			delete(s.state, id)
			gone = append(gone, st.name)
		}
	}
	s.mu.Unlock()
	for _, name := range gone {
		s.Forget(name)
	}
}

// reads answers how a repository's credential is read from files, false when it is not: another class, disabled, being deleted, no
// credential, or a sealed value (whose key the start's canary check already vouches for).
func (s *SecretCheck) reads(r repository.Repository) (int64, func() error, bool) {
	if r.Class != repository.Remote || r.Disabled || r.Lifecycle != repository.Active {
		return 0, nil, false
	}
	id, err := strconv.ParseInt(r.ID, 10, 64)
	if err != nil {
		return 0, nil, false
	}
	if a, ok := s.c.o.Accounts.For(r.Name.Project, r.Name.Key); ok {
		return id, func() error { return accountFiles(s.c.o.ReadFile, a) }, true
	}
	rs, ok := s.o.Settings(r)
	if !ok || rs.AuthMode == repository.AuthNone || rs.Password == nil || rs.Password.Ref == nil {
		return 0, nil, false
	}
	ref := *rs.Password.Ref
	return id, func() error {
		_, err := s.c.res.resolve(ref)
		return err
	}, true
}

// accountFiles reads the files of a declared account under the rules of R-REPO-077, the username first.
func accountFiles(read func(string) ([]byte, error), a repository.ConfiguredAccount) error {
	if a.AuthMode == repository.AuthBasic {
		if _, err := repository.AccountFileValue(read, a.UsernameFile, true); err != nil {
			return err
		}
	}
	_, err := repository.AccountFileValue(read, a.PasswordFile, false)
	return err
}

// record keeps the outcome of a read, logs a new failure once (and a changed reason), logs the recovery, and sets the gauge.
func (s *SecretCheck) record(id int64, r repository.Repository, err error) {
	now := s.c.o.Now()
	name := r.Name.String()
	next := CredentialCheck{Version: r.Version, Resolved: err == nil, Checked: now, Since: now, Replica: s.o.Replica}
	if err != nil {
		next.Detail = err.Error()
	}
	s.mu.Lock()
	prev, had := s.state[id]
	if had && prev.Resolved == next.Resolved && prev.Detail == next.Detail {
		next.Since = prev.Since
	}
	s.state[id] = checked{CredentialCheck: next, name: name}
	s.mu.Unlock()

	switch {
	case err != nil && (!had || prev.Detail != next.Detail):
		s.log.Warn("upstream: the credential of a remote repository cannot be resolved on this replica; its fetches fail with 502 upstream_secret_unavailable until it can",
			"repo", name, "error", err)
	case err == nil && had && !prev.Resolved:
		s.log.Info("upstream: the credential of a remote repository resolves again on this replica", "repo", name)
	}
	if had && prev.name != name {
		s.Forget(prev.name) // the repository moved: its series goes with the old name
	}
	v := 0.0
	if err != nil {
		v = 1
	}
	s.gauge.WithLabelValues(name).Set(v)
}
