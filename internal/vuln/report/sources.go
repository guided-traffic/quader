package report

import (
	"cmp"
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/imagescan"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// Source names of the source state.
const (
	SourceOSV = "osv"
	SourceKEV = "kev"
	// SourceEOL is the end-of-life data of the runtimes (R-VULN-056); its ecosystem is "".
	SourceEOL = "eol"
	// SourceEPSS is the EPSS scores (R-VULN-030); its ecosystem is "".
	SourceEPSS = "epss"
	// SourceTrivy is the vulnerability database of the image scanning with Trivy; it has one ecosystem, OCI. SourceGrype is Grype's
	// (R-VULN-057); an installation lists the one of its tool.
	SourceTrivy = "trivy"
	SourceGrype = "grype"
)

// SourceView is one source and ecosystem as the sources operation shows it (R-VULN-021).
type SourceView struct {
	Source, Ecosystem, Mode, State string
	// Repository is the mirror repository in the mode repository, and the database's repository of the source trivy (R-VULN-045);
	// "" otherwise.
	Repository string
	// Reference is the database's image and tag in its repository, aquasec/trivy-db:2 by default; RepositoryClass is local or remote
	// for a database's repository that resolves to an OCI repository of either class, "" otherwise. The screen shows the commands that
	// fill a local one (R-VULN-045, Q-API-380).
	Reference, RepositoryClass string
	Stale                      bool
	SyncedAt, FullSyncedAt     *time.Time
	AttemptedAt, NextRunAt     *time.Time
	Failures                   int
	// LastError is the problem object of the last failed run, nil when there is none.
	LastError                      json.RawMessage
	Records, Rejected, Unevaluable int
	// FullRejected is the number of records the last full sync rejected; Rejected is that of the last run of any kind.
	FullRejected int
}

// SourceConfig is what the view of the sources reads of the configuration.
type SourceConfig struct {
	// Enabled is vulnerabilities.enabled: while false every mode is off.
	Enabled bool
	// OSVMode, KEVMode, EOLMode and EPSSMode are the modes of the sources (online, repository, off).
	OSVMode, KEVMode, EOLMode, EPSSMode string
	// Images is vulnerabilities.images.enabled: the image scanning's database is read from its repository, mode repository, exactly
	// while it is on (R-VULN-044, R-VULN-045).
	Images bool
	// ImageSource is the source of the image scanning's database, the installation's tool: SourceGrype or SourceTrivy (R-VULN-057); empty
	// is SourceGrype, the default.
	ImageSource string
	// Ecosystems are the ecosystems the OSV source imports (config EffectiveEcosystems).
	Ecosystems []string
	// StaleAfter is vulnerabilities.stale_after; zero never marks a source stale.
	StaleAfter time.Duration
}

// SourceViews is the one view of vuln_source_state, for the sources operation and the system information (A6): an entry for the
// KEV catalog, for the runtimes' end-of-life data, for the EPSS scores and for every configured ecosystem, with state empty where the source never ran (a restore removes the rows), and
// for a stored row of an ecosystem the configuration no longer names, with the mode off, because nothing syncs it; in the order of
// source and ecosystem. The mirror repository and the next run are the operation's own and are not set here.
func SourceViews(cfg SourceConfig, rows []store.SourceRow, now time.Time) []SourceView {
	have := map[string]store.SourceRow{}
	for _, r := range rows {
		have[r.Source+"\x00"+r.Ecosystem] = r
	}
	configured := map[string]bool{SourceKEV + "\x00": true, SourceEOL + "\x00": true, SourceEPSS + "\x00": true}
	for _, e := range cfg.Ecosystems {
		configured[SourceOSV+"\x00"+e] = true
	}
	image := imageSourceOf(cfg.ImageSource)
	if cfg.Images {
		configured[image+"\x00"+advisory.EcosystemOCI] = true
	}
	keys := map[string]bool{}
	for k := range configured {
		keys[k] = true
	}
	for k := range have {
		keys[k] = true
	}
	order := make([]string, 0, len(keys))
	for k := range keys {
		order = append(order, k)
	}
	sort.Strings(order)
	out := make([]SourceView, 0, len(order))
	for _, k := range order {
		r, ok := have[k]
		if !ok {
			src, eco, _ := strings.Cut(k, "\x00")
			r = store.SourceRow{Source: src, Ecosystem: eco, State: "empty"}
		}
		mode := "off"
		switch {
		case !cfg.Enabled || !configured[k]:
		case r.Source == SourceKEV:
			mode = cfg.KEVMode
		case r.Source == SourceEOL:
			mode = cfg.EOLMode
		case r.Source == SourceEPSS:
			// An operator option, off unless the configuration names a mode (R-VULN-030).
			mode = cmp.Or(cfg.EPSSMode, "off")
		case r.Source == SourceTrivy || r.Source == SourceGrype:
			mode = "repository"
		default:
			mode = cfg.OSVMode
		}
		out = append(out, SourceView{
			Source: r.Source, Ecosystem: r.Ecosystem, Mode: mode, State: r.State, SyncedAt: r.SyncedAt,
			FullSyncedAt: r.FullSyncedAt, AttemptedAt: r.AttemptedAt, Failures: r.Failures, LastError: r.LastError,
			Records: r.Records, Rejected: r.Rejected, Unevaluable: r.Unevaluable, FullRejected: r.FullRejected,
			Stale: cfg.StaleAfter > 0 && r.SyncedAt != nil && now.Sub(*r.SyncedAt) > cfg.StaleAfter,
		})
	}
	return out
}

// Sources returns the state of every configured source and ecosystem, in the order of source and ecosystem. nextRun answers the
// next scheduled run of a task by its name (vuln.TaskSyncOSV, vuln.TaskSyncKEV, vuln.TaskSyncEOL, vuln.TaskSyncTrivyDB), nil for none.
func (s *Service) Sources(ctx context.Context, nextRun func(task string) *time.Time) ([]SourceView, error) {
	rows, err := s.st.Sources(ctx)
	if err != nil {
		return nil, err
	}
	out := SourceViews(s.sourceConfig(), rows, s.now())
	for i := range out {
		v := &out[i]
		task := vuln.TaskSyncOSV
		switch {
		case v.Source == SourceTrivy:
			task = vuln.TaskSyncTrivyDB
			if v.Mode == "repository" {
				s.databaseRepository(ctx, v)
			}
		case v.Source == SourceGrype:
			task = vuln.TaskSyncGrypeDB
			if v.Mode == "repository" {
				s.grypeRepository(ctx, v)
			}
		case v.Mode != "repository":
		case v.Source == SourceKEV:
			v.Repository = s.cfg.KEVRepository
		case v.Source == SourceEOL:
			v.Repository = s.cfg.EOLRepository
		case v.Source == SourceEPSS:
			v.Repository = s.cfg.EPSSRepository
		default:
			v.Repository = s.cfg.OSVRepository
		}
		switch v.Source {
		case SourceKEV:
			task = vuln.TaskSyncKEV
		case SourceEOL:
			task = vuln.TaskSyncEOL
		case SourceEPSS:
			task = vuln.TaskSyncEPSS
		}
		if nextRun != nil && v.Mode != "off" {
			v.NextRunAt = nextRun(task)
		}
	}
	return out, nil
}

// databaseRepository names the image scanning's database on its row (R-VULN-045): the repository of the setting, the image and the
// tag, and the class of the repository when it resolves to a local or remote OCI repository, so that the screen shows the commands that
// fill a local one (Q-API-380). A repository that does not resolve leaves the class empty; the run's failure says why.
func (s *Service) databaseRepository(ctx context.Context, v *SourceView) {
	v.Repository, v.Reference = s.cfg.DatabaseRepository, s.cfg.DatabaseImage+":"+imagescan.DatabaseTag
	name, err := qname.ParseRepo(s.cfg.DatabaseRepository)
	if err != nil || s.repo == nil {
		return
	}
	r, err := s.repo.ByName(ctx, name)
	if err != nil || r.Format != "oci" {
		return
	}
	if r.Class == repository.Local || r.Class == repository.Remote {
		v.RepositoryClass = string(r.Class)
	}
}

// grypeRepository names Grype's database on its row (R-VULN-045, R-VULN-057): the repository of the setting, the listing in it and the
// class of the repository while it is a generic local one, the only kind it may be.
func (s *Service) grypeRepository(ctx context.Context, v *SourceView) {
	v.Repository, v.Reference = s.cfg.DatabaseRepository, "v6/latest.json"
	name, err := qname.ParseRepo(s.cfg.DatabaseRepository)
	if err != nil || s.repo == nil {
		return
	}
	r, err := s.repo.ByName(ctx, name)
	if err == nil && r.Format == "generic" && r.Class == repository.Local {
		v.RepositoryClass = string(r.Class)
	}
}

// imageSourceOf is the source of a configured tool: SourceGrype unless it is SourceTrivy.
func imageSourceOf(tool string) string {
	if tool == SourceTrivy {
		return SourceTrivy
	}
	return SourceGrype
}

func (s *Service) sourceConfig() SourceConfig {
	return SourceConfig{
		Enabled: s.cfg.Enabled, OSVMode: s.cfg.OSVMode, KEVMode: s.cfg.KEVMode, EOLMode: s.cfg.EOLMode, EPSSMode: s.cfg.EPSSMode, Ecosystems: s.cfg.Imports.Ecosystems(),
		StaleAfter: s.cfg.StaleAfter, Images: s.cfg.Imports.Images(), ImageSource: s.cfg.ImageTool,
	}
}

// ClaimedMatch is a public advisory that names a name a local repository claims (R-VULN-010).
type ClaimedMatch struct {
	Ecosystem, Advisory, Name string
	Kind                      advisory.Kind
	// ClaimRepository is the repository whose claim covers the name, "" when no claim does any longer.
	ClaimRepository string
	FirstSeenAt     time.Time
}

// ClaimedMatches returns at most limit matches after the position, with the repository of the claim that covers each name.
func (s *Service) ClaimedMatches(ctx context.Context, after *store.ClaimedAfter, limit int) ([]ClaimedMatch, error) {
	rows, err := s.st.ClaimedMatches(ctx, after, limit)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	repos, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	formatOf := map[string]string{}
	for _, r := range repos {
		if eco := r.VulnerabilityEcosystem(); eco != "" {
			formatOf[eco] = r.Format
		}
	}
	out := make([]ClaimedMatch, 0, len(rows))
	for _, r := range rows {
		m := ClaimedMatch{Ecosystem: r.Ecosystem, Advisory: r.Advisory, Name: r.Name, Kind: r.Kind, FirstSeenAt: r.FirstSeenAt}
		// The holder is the rule's: the most specific claim of a local repository that does not set always, wherever it is in effect
		// (R-VULN-010).
		if holder, claimed, err := s.rule.Claimant(ctx, formatOf[r.Ecosystem], r.Name); err == nil && claimed {
			m.ClaimRepository = holder
		}
		out = append(out, m)
	}
	return out, nil
}
