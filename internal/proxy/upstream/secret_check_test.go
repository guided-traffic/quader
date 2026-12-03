package upstream

import (
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/repository"
)

// listFunc is a RepositoryLister.
type listFunc func(ctx context.Context) ([]repository.Repository, error)

func (f listFunc) List(ctx context.Context) ([]repository.Repository, error) { return f(ctx) }

// TestR_REPO_033_AMissingReferenceFileIsFoundAfterStartNotAtFirstUse: the background check resolves a remote's secretRef and a declared
// account's files without a request; a missing file sets quader_remote_secret_unresolved{repo} to 1, logs one line however many passes
// find it, and is the repository's state on this replica; Start returns before a pass ends, so readiness never waits for it; a file that
// appears later clears the gauge and the state at the next pass; a repository whose credential is sealed, or that is disabled, is not
// checked. Unit tier, a fake clock, files of a few bytes under a temporary directory, well under a second.
func TestR_REPO_033_AMissingReferenceFileIsFoundAfterStartNotAtFirstUse(t *testing.T) {
	var clock atomic.Int64
	clock.Store(time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC).UnixNano())
	now := func() time.Time { return time.Unix(0, clock.Load()).UTC() }
	logs := &syncBuffer{}
	accountDir := t.TempDir()
	f := newFixture(t, fixtureOpts{
		now: now, log: slog.New(slog.NewTextHandler(logs, nil)),
		accounts: repository.ConfiguredAccounts{"npmjs": {AuthMode: repository.AuthBearer, PasswordFile: filepath.Join(accountDir, "token")}},
	})

	byRef := repo(41, "partner", 3)
	sealed := repo(42, "sealed", 1)
	disabled := repo(43, "off", 1)
	disabled.Disabled = true
	declared := upstreamRepo(44, "npmjs", 1)
	declared.Lifecycle, byRef.Lifecycle, sealed.Lifecycle = repository.Active, repository.Active, repository.Active
	withRef := settings("https://registry.partner.example/", repository.AuthBearer)
	withRef.Password = &repository.SecretField{Ref: &repository.SecretRef{File: "partner.example/token"}}
	remote := map[string]repository.RemoteSettings{
		"partner": withRef, "sealed": settings("https://sealed.example/", repository.AuthBearer), "off": withRef,
	}
	reg := prometheus.NewRegistry()
	check := f.clients.SecretCheck(SecretCheckOptions{
		Repos: listFunc(func(context.Context) ([]repository.Repository, error) {
			return []repository.Repository{byRef, sealed, disabled, declared}, nil
		}),
		Metrics: reg, Replica: "quader-0",
		Settings: func(r repository.Repository) (repository.RemoteSettings, bool) {
			s, ok := remote[r.Name.Key]
			return s, ok
		},
	})
	gauge := func(name string) float64 {
		var m dto.Metric
		if err := check.gauge.WithLabelValues(name).Write(&m); err != nil {
			t.Fatal(err)
		}
		return m.GetGauge().GetValue()
	}
	series := func() int {
		mfs, err := reg.Gather()
		if err != nil {
			t.Fatal(err)
		}
		for _, mf := range mfs {
			if mf.GetName() == MetricSecretUnresolved {
				return len(mf.GetMetric())
			}
		}
		return 0
	}
	warnings := func() int { return strings.Count(logs.String(), "level=WARN") }

	t.Run("R-REPO-033 a missing file: the gauge, one log line over several passes, and the repository's state", func(t *testing.T) {
		check.Pass(t.Context())
		clock.Add(int64(RefreshInterval))
		check.Pass(t.Context())
		if g := gauge("it/partner"); g != 1 {
			t.Fatalf("gauge = %v", g)
		}
		if g := gauge("upstream/npmjs"); g != 1 {
			t.Fatalf("declared account's gauge = %v", g)
		}
		if n := warnings(); n != 2 {
			t.Fatalf("%d warnings, want one per repository:\n%s", n, logs)
		}
		if !strings.Contains(logs.String(), "partner.example/token") || !strings.Contains(logs.String(), "repo=it/partner") {
			t.Fatalf("the line names neither the reference nor the repository:\n%s", logs)
		}
		st, ok := check.State(41)
		if !ok || st.Resolved || st.Version != 3 || st.Replica != "quader-0" || !strings.Contains(st.Detail, "partner.example/token") {
			t.Fatalf("state = %+v, %v", st, ok)
		}
		if !st.Since.Before(st.Checked) {
			t.Fatalf("since %v moved with the second pass (checked %v)", st.Since, st.Checked)
		}
		for _, id := range []int64{42, 43} {
			if _, ok := check.State(id); ok {
				t.Fatalf("repository %d was checked: a sealed credential and a disabled repository are not", id)
			}
		}
		if n := series(); n != 2 {
			t.Fatalf("%d series, want the two repositories with a file credential", n)
		}
	})

	t.Run("R-REPO-033 a file that appears later clears the gauge and the state at the next pass", func(t *testing.T) {
		f.writeSecretFile("partner.example/token", "dummy-token-3b7e\n")
		clock.Add(int64(RefreshInterval))
		check.Pass(t.Context())
		if g := gauge("it/partner"); g != 0 {
			t.Fatalf("gauge = %v", g)
		}
		if st, ok := check.State(41); !ok || !st.Resolved || st.Detail != "" || !st.Since.Equal(now()) {
			t.Fatalf("state = %+v", st)
		}
		if !strings.Contains(logs.String(), "resolves again") || strings.Contains(logs.String(), "dummy-token-3b7e") {
			t.Fatalf("no line for the recovery, or the value in the log:\n%s", logs)
		}
		if g := gauge("upstream/npmjs"); g != 1 {
			t.Fatalf("the declared account's file is still missing: gauge = %v", g)
		}
	})

	t.Run("R-REPO-033 a repository that leaves the snapshot leaves the state and its series", func(t *testing.T) {
		remote["partner"] = settings("https://registry.partner.example/", repository.AuthNone)
		check.Pass(t.Context())
		if _, ok := check.State(41); ok {
			t.Fatal("a repository without a file credential kept its state")
		}
		if n := series(); n != 1 {
			t.Fatalf("%d series", n)
		}
	})

	t.Run("R-REPO-033 Start returns before the first pass ends: readiness never waits for the check", func(t *testing.T) {
		release := make(chan struct{})
		listed := make(chan struct{}, 1)
		slow := f.clients.SecretCheck(SecretCheckOptions{Repos: listFunc(func(ctx context.Context) ([]repository.Repository, error) {
			select {
			case listed <- struct{}{}:
			default:
			}
			select {
			case <-release:
			case <-ctx.Done():
			}
			return nil, ctx.Err()
		})})
		if err := slow.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		select {
		case <-listed:
		case <-time.After(5 * time.Second):
			t.Fatal("no pass began after Start")
		}
		close(release)
		if err := slow.Stop(t.Context()); err != nil {
			t.Fatal(err)
		}
	})
}
