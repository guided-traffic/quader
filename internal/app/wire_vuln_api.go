package app

import (
	"context"
	"fmt"
	"time"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/report"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// AreaVulnAPI is the services of the vulnerability scanning's operations of the management API (R-VULN-013, R-VULN-019 to
// R-VULN-021): the report over the findings, the triage, and what the caller can read.
const AreaVulnAPI Area = "vuln-api"

// vulnAPIArea is the vulnerability operations' services of a replica with a client listener.
type vulnAPIArea struct{ services v1.VulnServices }

// wireVulnAPI builds the report and the triage. The report reads what the caller can read through the decision point
// (authz.ReadScoper) and the repositories' policy from the replica's snapshot; the triage writes the history row and the audit
// event in the transaction of the change. The advisories port is optional: without it every name of a local
// repository counts as public in the evaluation state of a version.
func (a *App) wireVulnAPI(_ context.Context, in infra, az authzArea, repo repositoryArea, vr virtualArea, vz vulnArea) (vulnAPIArea, error) {
	if err := requireInputs(AreaVulnAPI, given("database", in.db), given("decision point", az.engine), given("repository reader", repo.reader),
		given("claim routing", vr.routing)); err != nil {
		return vulnAPIArea{}, err
	}
	cfg := a.cfg.Vulnerabilities
	enforcement := vuln.Enforcement(cfg.Enforcement)
	st := store.NewAPI(in.db)
	opts := report.Options{
		Store: st, Repositories: repo.reader, Advisories: vz.advisories, Rule: vz.rule, Images: store.NewImages(in.db, a.imageTool()),
		Scanners: scannerPresence{a: a},
		// What a request's examination stored is the deciders' until an allow, its findings too (remote-curation.md Q-CUR-283).
		Withheld: a.examinedReader(),
		// What a remote stored of a claimed name is its managers' (repositories-and-proxy.md Q-REPO-18850).
		Claims: vr.routing,
		Config: report.Config{
			// The deadline of the worker's call of the scanner (R-VULN-048): a mark older than it is a lost call's (Q-VULN-276).
			ScanCallBound: cfg.Images.PullTimeout + cfg.Images.Timeout + time.Minute,
			Enabled:       cfg.Enabled, Enforcement: enforcement, StaleAfter: cfg.StaleAfter, ExportMaxRows: cfg.Export.MaxRows,
			PublicUpstreams: cfg.Matching.PublicUpstreams, OSVMode: cfg.Sources.OSV.Mode, KEVMode: cfg.Sources.KEV.Mode,
			EOLMode: cfg.Sources.EOL.Mode, EPSSMode: cfg.Sources.EPSS.Mode,
			OSVRepository: cfg.Sources.OSV.Repository, KEVRepository: cfg.Sources.KEV.Repository, EOLRepository: cfg.Sources.EOL.Repository,
			EPSSRepository: cfg.Sources.EPSS.Repository,
			Imports:        vz.imports, DatabaseRepository: cfg.Images.Database.Repository, DatabaseImage: cfg.Images.Database.Image,
			ImageTool: a.imageTool(),
		},
	}
	if in.caches != nil && in.changes != nil {
		// An anonymous caller's version report is kept per replica (Q-VULN-302).
		opts.Caches, opts.Epochs = in.caches, in.changes
	}
	rep, err := report.New(opts)
	if err != nil {
		return vulnAPIArea{}, fmt.Errorf("%s: the report: %w", AreaVulnAPI, err)
	}
	if vz.triage == nil {
		return vulnAPIArea{}, fmt.Errorf("%s: the triage is not wired", AreaVulnAPI)
	}
	return vulnAPIArea{services: v1.VulnServices{Report: rep, Triage: vz.triage, Decider: az.engine, Scoper: authz.ReadScoper(az.engine)}}, nil
}
