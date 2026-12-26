package report

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// SummaryFilter is the filter of the summary: repositories and formats, narrowed to the open findings.
func SummaryFilter(repos []int64, hasRepos bool, formats []string) store.Filter {
	return store.Filter{Repos: repos, HasRepos: hasRepos, Formats: formats, Statuses: vuln.OpenStatuses()}
}

// Coverage counts the readable repositories by the evaluation state of their scanning. A repository that waits for its data is
// counted by what it waits for: a repository of packages for the advisory data of its ecosystem (PendingData), a repository of images
// for the vulnerability database for images (PendingDatabase), so that neither is told it waits for the other's. A repository that is
// not covered is counted again by the state that says why (NotCoveredBy, Q-VULN-343), so that the line never says "not covered" alone.
type Coverage struct {
	Evaluated, PendingData, PendingDatabase, Internal, NotCovered int64
	// NotCoveredBy splits NotCovered by the state of R-VULN-039 that says why, one entry per state that has a repository, the most
	// repositories first and a tie in the order coverOf decides the states in (sortReasons).
	NotCoveredBy []CoverageReason
}

// CoverageReason is one reason of the repositories that are not covered, with how many it holds and, for a reason the repository's
// own settings decide, the qualified names of the first reasonNames of them in byte order (Q-VULN-345).
type CoverageReason struct {
	State        vuln.CheckState
	Count        int64
	Repositories []string
}

// reasonNames is how many repositories a reason names: enough to lead a reader to the settings that change it, bounded whatever the
// installation holds (Q-VULN-345).
const reasonNames = 3

// namedReason reports whether the repository itself decides the reason, so that the summary names it: its settings (scanning switched
// off, matchPublicAdvisories never, a remote's upstream that is no public registry under auto, Q-VULN-345) or what it holds (suites that
// name no release of Debian, only artifacts that are no image, Q-VULN-346). A format without the adapter and the installation's switches
// are no matter of the repository.
func namedReason(s vuln.CheckState) bool {
	switch s {
	case vuln.CheckOffRepository, vuln.CheckNotMatched, vuln.CheckUnknownUpstream, vuln.CheckNoRelease, vuln.CheckNotAnImage:
		return true
	}
	return false
}

// notCoveredRank is the place of a state in the order in which coverOf and heldCover decide why a repository is not covered (what it is,
// the switches, the scope, what it holds): the order of a tie between two reasons, a state outside it after those in it.
func notCoveredRank(s vuln.CheckState) int {
	switch s {
	case vuln.CheckFormatNotScanned:
		return 0
	case vuln.CheckOffInstallation:
		return 1
	case vuln.CheckEcosystemNotImported:
		return 2
	case vuln.CheckOffRepository:
		return 3
	case vuln.CheckNotMatched:
		return 4
	case vuln.CheckUnknownUpstream:
		return 5
	case vuln.CheckNoRelease:
		return 6
	case vuln.CheckNotAnImage:
		return 7
	}
	return 8
}

// add counts one repository of the ecosystem by its evaluation state and, for one that is not covered, by the state that says why. It
// answers the index of that reason in NotCoveredBy, -1 for a repository that is covered.
func (c *Coverage) add(e vuln.Evaluation, state vuln.CheckState, ecosystem string) int {
	switch {
	case e == vuln.EvaluationEvaluated:
		c.Evaluated++
	case e == vuln.EvaluationPendingData && ecosystem == advisory.EcosystemOCI:
		c.PendingDatabase++
	case e == vuln.EvaluationPendingData:
		c.PendingData++
	case e == vuln.EvaluationInternal:
		c.Internal++
	default:
		c.NotCovered++
		for i := range c.NotCoveredBy {
			if c.NotCoveredBy[i].State == state {
				c.NotCoveredBy[i].Count++
				return i
			}
		}
		c.NotCoveredBy = append(c.NotCoveredBy, CoverageReason{State: state, Count: 1})
		return len(c.NotCoveredBy) - 1
	}
	return -1
}

// addNamed counts the repository as add does and, for a reason the repository decides, keeps its qualified name (Q-VULN-345).
func (c *Coverage) addNamed(e vuln.Evaluation, state vuln.CheckState, ecosystem, name string) {
	if i := c.add(e, state, ecosystem); i >= 0 && namedReason(state) {
		c.NotCoveredBy[i].Repositories = append(c.NotCoveredBy[i].Repositories, name)
	}
}

// sortReasons orders NotCoveredBy: the most repositories first, a tie by notCoveredRank. A reason's names keep the first reasonNames
// in byte order.
func (c *Coverage) sortReasons() {
	for i := range c.NotCoveredBy {
		names := c.NotCoveredBy[i].Repositories
		slices.Sort(names)
		c.NotCoveredBy[i].Repositories = names[:min(len(names), reasonNames)]
	}
	slices.SortStableFunc(c.NotCoveredBy, func(a, b CoverageReason) int {
		if a.Count != b.Count {
			return cmp.Compare(b.Count, a.Count)
		}
		return cmp.Compare(notCoveredRank(a.State), notCoveredRank(b.State))
	})
}

// DataAge is the state of one ecosystem's advisory data.
type DataAge struct {
	Ecosystem string
	Complete  bool
	Stale     bool
	SyncedAt  *time.Time
}

// Summary is the open findings the caller can read (R-VULN-021).
type Summary struct {
	BySeverity      Counts
	Vulnerability   int64
	Malicious       int64
	NeedsTriage     int64
	BlockedVersions int64
	FixAvailable    int64
	Coverage        Coverage
	Data            []DataAge
}

// Summary counts the open findings in scope, the versions they block, the coverage of the readable repositories and the age
// of the advisory data. It is computed per request over what the caller can read and cached nowhere (R-VULN-019).
func (s *Service) Summary(ctx context.Context, sc Scope, f store.Filter) (Summary, error) {
	f = s.withPolicy(sc.snap, f)
	rows, err := s.st.SummaryCounts(ctx, sc.Scope, f)
	if err != nil {
		return Summary{}, err
	}
	var out Summary
	for _, r := range rows {
		out.BySeverity.Add(r.Severity, r.Total)
		if r.Kind == advisory.KindMalicious {
			out.Malicious += r.Total
		} else {
			out.Vulnerability += r.Total
		}
		out.NeedsTriage += r.NeedsTriage
		out.FixAvailable += r.FixAvailab
	}
	if out.BlockedVersions, err = s.st.BlockedVersions(ctx, sc.Scope, f); err != nil {
		return Summary{}, err
	}
	data, _, err := s.dataStates(ctx)
	if err != nil {
		return Summary{}, err
	}
	if err := s.addCoverage(ctx, sc, f, data, &out.Coverage); err != nil {
		return Summary{}, err
	}
	for _, eco := range s.ecosystems(data) {
		d := data[eco]
		out.Data = append(out.Data, DataAge{Ecosystem: eco, Complete: d.Complete, Stale: d.Stale, SyncedAt: d.SyncedAt})
	}
	return out, nil
}

// addCoverage counts the readable repositories of the filter by their coverage, refined by what each holds (heldCover, Q-VULN-346).
func (s *Service) addCoverage(ctx context.Context, sc Scope, f store.Filter, data map[string]DataInfo, c *Coverage) error {
	type cover struct {
		id    int64
		r     repository.Repository
		e     vuln.Evaluation
		state vuln.CheckState
	}
	var covers []cover
	var ids heldIDs
	for _, id := range sc.Readable {
		r, _ := sc.snap.Repository(id)
		if f.HasRepos && !slices.Contains(f.Repos, id) {
			continue
		}
		e, state := s.coverage(ctx, r, "", false, data)
		covers = append(covers, cover{id, r, e, state})
		switch {
		case !matchable(state):
		case r.Format == debFormat:
			ids.deb = append(ids.deb, id)
		case r.Format == apkFormat:
			ids.apk = append(ids.apk, id)
		case r.Format == rpmFormat:
			ids.rpm = append(ids.rpm, id)
		case r.VulnerabilityEcosystem() == advisory.EcosystemOCI:
			ids.oci = append(ids.oci, id)
		}
	}
	unreleased, noImages, err := s.held(ctx, ids, data)
	if err != nil {
		return err
	}
	for _, cv := range covers {
		e, state := cv.e, cv.state
		if matchable(state) {
			e, state = heldCover(e, state, unreleased[cv.id], noImages[cv.id])
		}
		c.addNamed(e, state, cv.r.VulnerabilityEcosystem(), cv.r.Name.String())
	}
	c.sortReasons()
	return nil
}

// ecosystems lists the ecosystems the installation imports and those that have a source row, sorted.
func (s *Service) ecosystems(data map[string]DataInfo) []string {
	set := map[string]bool{}
	for _, e := range s.cfg.Imports.Ecosystems() {
		set[e] = true
	}
	for e := range data {
		set[e] = true
	}
	out := make([]string, 0, len(set))
	for e := range set {
		out = append(out, e)
	}
	slices.Sort(out)
	return out
}

// MaxTrendDays is the longest range of the trend.
const MaxTrendDays = 400

// TrendPoint is the open findings at the end of one day.
type TrendPoint struct {
	Date   string
	Counts Counts
}

// Trend is the findings detected and not resolved at the end of each day from..to, both included (R-VULN-021, Q-VULN-16):
// the detections and the resolutions per day and severity are two aggregate queries over the findings the caller can read,
// and the day's counts are their running difference. It needs no snapshot table.
func (s *Service) Trend(ctx context.Context, sc Scope, f store.Filter, from, to time.Time) ([]TrendPoint, error) {
	from, to = from.UTC().Truncate(24*time.Hour), to.UTC().Truncate(24*time.Hour)
	if to.Before(from) {
		return nil, errs.E(errs.Invalid, errs.CodeValidation, "The query parameter \"to\" must not be before \"from\".",
			errs.WithFields(errs.InvalidValue("to", errs.ReasonOrder, "must not be before from")))
	}
	days := int(to.Sub(from).Hours()/24) + 1
	if days > MaxTrendDays {
		return nil, errs.E(errs.Invalid, errs.CodeValidation, "The range of the trend is at most "+strconv.Itoa(MaxTrendDays)+" days.",
			errs.WithFields(errs.AtMost("to", MaxTrendDays, errs.UnitDays)))
	}
	detected, resolved, err := s.st.Trend(ctx, sc.Scope, f, from.Format(time.DateOnly), to.Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	delta := map[string]*Counts{}
	at := func(day string) *Counts {
		c, ok := delta[day]
		if !ok {
			c = &Counts{}
			delta[day] = c
		}
		return c
	}
	for _, d := range detected {
		at(d.Day).Add(d.Severity, d.N)
	}
	for _, d := range resolved {
		at(d.Day).Add(d.Severity, -d.N)
	}
	run := Counts{}
	if c, ok := delta[from.AddDate(0, 0, -1).Format(time.DateOnly)]; ok {
		run = *c
	}
	out := make([]TrendPoint, 0, days)
	for i := range days {
		day := from.AddDate(0, 0, i).Format(time.DateOnly)
		if c, ok := delta[day]; ok {
			run.Critical += c.Critical
			run.High += c.High
			run.Medium += c.Medium
			run.Low += c.Low
			run.None += c.None
			run.Unknown += c.Unknown
		}
		out = append(out, TrendPoint{Date: day, Counts: run.floored()})
	}
	return out, nil
}

// floored keeps a count that rounding of the two sums could push below zero at zero.
func (c Counts) floored() Counts {
	return Counts{max(c.Critical, 0), max(c.High, 0), max(c.Medium, 0), max(c.Low, 0), max(c.None, 0), max(c.Unknown, 0)}
}
