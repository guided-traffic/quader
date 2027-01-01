package app

import (
	"context"
	"errors"
	"sort"
	"strconv"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/formats"
	apkkey "github.com/guided-traffic/quader/internal/formats/apk/advisorykey"
	debkey "github.com/guided-traffic/quader/internal/formats/deb/advisorykey"
	rpmkey "github.com/guided-traffic/quader/internal/formats/rpm/advisorykey"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/evaluate"
	"github.com/guided-traffic/quader/internal/vuln/match"
)

// The wiring of the evaluation of the vulnerability scanning (docs/developer/vulnerabilities.md): the service
// behind the Evaluator port, and the kinds vuln-evaluate, vuln-rescan, vuln-findings-retention and vuln-dismissal-expiry.

// vulnKeys is what maps a stored version to the advisories of an ecosystem whose advisories name another package than the stored one:
// Debian's a source package in a release (formats/debian.md Q-DEB-149), Rocky Linux's, AlmaLinux's and openSUSE's a package in a release
// (formats/rpm.md R-RPM-027), Alpine's a source package in a release branch (formats/alpine.md R-APK-023); nil for every other ecosystem.
func vulnKeys(ecosystem string) evaluate.Keys {
	switch ecosystem {
	case debkey.Ecosystem:
		return evaluate.DebianKeys
	case rpmkey.RockyLinux, rpmkey.AlmaLinux:
		return evaluate.RPMKeys
	case rpmkey.OpenSUSE:
		return evaluate.OpenSUSEKeys
	case apkkey.Ecosystem:
		return evaluate.AlpineKeys
	}
	return nil
}

// vulnEcosystems lists the ecosystems of the registered formats that have the vulnerability adapter, each with the IDs of the
// formats that store its packages. The adapter is the format's own, taken by structural typing (match.Adapter). A format with several
// ecosystems (formats.RepositoryEcosystems, ADR-714) names each, and each matches the repositories its RepositoryEcosystem gives it, with the
// adapter the format gives it (match.EcosystemAdapter).
func vulnEcosystems() []evaluate.Ecosystem {
	byName := map[string]*evaluate.Ecosystem{}
	for _, f := range formats.List() {
		caps := formats.CapabilitiesOf(f)
		adapter := caps.Vulnerability
		if adapter == nil {
			continue
		}
		names := []string{adapter.Ecosystem()}
		if r := caps.RepositoryEcosystems; r != nil {
			names = r.Ecosystems()
		}
		for _, name := range names {
			e := byName[name]
			if e == nil {
				e = &evaluate.Ecosystem{Name: name, Adapter: adapter, Keys: vulnKeys(name)}
				if of, ok := adapter.(match.EcosystemAdapter); ok {
					e.Adapter = of.AdapterOf(name)
				}
				if r := caps.RepositoryEcosystems; r != nil {
					e.Repositories = func(class repository.Class, upstreamURL string, document []byte) (matched, named bool) {
						eco, named := r.RepositoryEcosystem(class, upstreamURL, document)
						return eco == name, named
					}
				}
				byName[name] = e
			}
			e.Formats = append(e.Formats, string(f.Descriptor().ID))
		}
	}
	out := make([]evaluate.Ecosystem, 0, len(byName))
	for _, e := range byName {
		sort.Strings(e.Formats)
		out = append(out, *e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// wireVulnEvaluation builds the evaluation over the replica's repository snapshot and claim index and puts it in the area as
// the Evaluator. The data state is the replica's cache (vuln.States); without it a commit only adds findings.
func (a *App) wireVulnEvaluation(_ context.Context, in infra, rp repositoryArea, vr virtualArea, out *vulnArea) error {
	if rp.reader == nil || vr.routing == nil {
		return errors.New("vuln: the evaluation needs the repository snapshot and the claim index")
	}
	cfg := a.cfg.Vulnerabilities
	svc, err := evaluate.New(evaluate.Options{
		Runner: in.db, Repos: rp.reader, Claims: vr.routing, States: out.states, Recorder: in.rec, Metrics: out.metrics,
		Ecosystems: vulnEcosystems(), Imports: out.imports, Enabled: cfg.Enabled, Enforcement: vuln.Enforcement(cfg.Enforcement),
		PublicUpstreams: cfg.Matching.PublicUpstreams, Retention: cfg.Findings.ResolvedRetention,
		ImageRescan: func(ctx context.Context, repoID int64, enabled bool) error {
			if svc := part[vulnArea](a.parts).images; svc != nil {
				return svc.Rescan(ctx, repoID, enabled)
			}
			return nil
		},
		FindingsChanged: gradesFollow(findingsChanged(in.signals), out.grades),
		Log:             a.log.With("component", "vuln-evaluate"),
	})
	if err != nil {
		return err
	}
	out.evaluator = svc
	return nil
}

// findingsChanged attaches the signal vuln_findings to a transaction that wrote findings (R-VULN-054): the decimal id of the repository,
// none for a write that names no one repository. Without the replica's signals it tells nobody.
func findingsChanged(signals *cluster.Signals) func(tx meta.Tx, repoID int64) {
	if signals == nil {
		return nil
	}
	return func(tx meta.Tx, repoID int64) {
		payload := ""
		if repoID != 0 {
			payload = strconv.FormatInt(repoID, 10)
		}
		signals.Notify(tx, cluster.AreaVulnFindings, payload)
	}
}

// evaluation returns the evaluation service of the replica's area; false until the area is wired.
func (v vulnArea) evaluation() (*evaluate.Service, bool) {
	svc, ok := v.evaluator.(*evaluate.Service)
	return svc, ok && svc != nil
}

// registerVulnEvaluationJobs registers the kinds of the evaluation and the tasks of the retention and the end of dismissals. The handlers find the
// service at run time through the area, as the CI tasks do: the registry is built before the area is wired, and a job claimed
// before then is retried like any failure.
func (a *App) registerVulnEvaluationJobs(r *jobs.Registry) {
	handler := func(run func(ctx context.Context, svc *evaluate.Service, j *jobs.Run) error) jobs.Handler {
		return func(ctx context.Context, j *jobs.Run) error {
			svc, ok := part[vulnArea](a.parts).evaluation()
			if !ok {
				return errors.New("vulnerability evaluation: this replica has not wired it yet")
			}
			return run(ctx, svc, j)
		}
	}
	// Every package of the graded formats is due after an import: an evaluation changes a grade without writing a finding when a
	// package becomes checked (Q-UI-373).
	r.Register(vuln.EvaluateKind, handler(func(ctx context.Context, svc *evaluate.Service, j *jobs.Run) error {
		if err := svc.RunEvaluate(ctx, j); err != nil {
			return err
		}
		return part[vulnArea](a.parts).grades.markDue(ctx, 0)
	}))
	r.Register(vuln.RescanKind, handler(func(ctx context.Context, svc *evaluate.Service, j *jobs.Run) error {
		if err := svc.RunRescan(ctx, j, j.Args); err != nil {
			return err
		}
		if id := rescanRepository(j.Args); id != 0 {
			return part[vulnArea](a.parts).grades.markDue(ctx, id)
		}
		return nil
	}))
	r.RegisterKind(vuln.KindFindingsRetention, jobs.KindSpec{
		Queue: vuln.QueueMaintenance, DedupMode: jobs.Exclusive, MaxAttempts: 3,
		Handler: handler(func(ctx context.Context, svc *evaluate.Service, j *jobs.Run) error { return svc.RunRetention(ctx, j) }),
	})
	// The end of dismissals (R-VULN-031): the triage's service, which every role wires with the area.
	r.RegisterKind(vuln.KindDismissalExpiry, jobs.KindSpec{
		Queue: vuln.QueueMaintenance, DedupMode: jobs.Exclusive, MaxAttempts: 3,
		Handler: func(ctx context.Context, j *jobs.Run) error {
			tri := part[vulnArea](a.parts).triage
			if tri == nil {
				return errors.New("vulnerability triage: this replica has not wired it yet")
			}
			return tri.ExpireDismissals(ctx, j)
		},
	})
	for _, td := range vuln.TaskDefaults() {
		if td.Name == vuln.TaskFindingsRetention || td.Name == vuln.TaskDismissalExpiry {
			r.RegisterTask(td.Name, a.vulnTaskSpec(td))
		}
	}
}
