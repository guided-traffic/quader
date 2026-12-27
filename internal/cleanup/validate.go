package cleanup

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// Input is a rule as a create or a replace writes it. An empty Action is ActionSchedule and an empty Execute.Mode ExecuteButton (the
// plain path: nothing is removed before a person looked, R-STOR-037); Enabled nil is true.
type Input struct {
	Key         string
	Description string
	Enabled     *bool
	Lifetime    string
	Schedule    string
	RunAt       *time.Time
	Action      string
	Execute     Execute
	Spec        Spec
}

// Target is the scope a rule is written in: a repository, or the instance (zero Repo).
type Target struct {
	Repo repository.Repository
}

// Instance reports whether the target is the instance.
func (t Target) Instance() bool { return t.Repo.NumericID() == 0 }

// Bounds of a rule's figures.
const (
	maxDays       = 36500
	maxKeepNewest = 10000
	maxPatterns   = 100
	maxSelectors  = 100
	maxFormats    = 50
	maxAfterDays  = 3650
	// scheduleHorizon is how far the minimum interval of a schedule is checked: four years, so 29 February occurs (R-STOR-040).
	scheduleHorizon = 1461 * 24 * time.Hour
)

var keyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{3,64}$`)

// Warning is a note the API answers with a rule: nothing wrong, but something a person should know before it runs.
type Warning struct {
	Code   string
	Detail string
}

// WarningRemoteCache is the warning of a rule that reaches a remote repository (the owner's answer to O2 of W-82, 2026-12-05): its cleanup
// removes cached content, and what the upstream has removed meanwhile can never be fetched again.
const WarningRemoteCache = "remote_cache"

// remoteCacheWarning is its text.
func remoteCacheWarning() Warning {
	return Warning{Code: WarningRemoteCache, Detail: "This rule removes content from a remote repository's cache. A removed version is " +
		"fetched again from the upstream on its next request, but a version the upstream itself no longer has is gone for good."}
}

// WarningsAt are the warnings of a rule at one repository it reaches.
func WarningsAt(repo repository.Repository) []Warning {
	if repo.Class == repository.Remote {
		return []Warning{remoteCacheWarning()}
	}
	return nil
}

// Warnings are the warnings of a rule in its scope.
func Warnings(r Rule, repo repository.Repository) []Warning {
	if r.RepoID != 0 {
		return WarningsAt(repo)
	}
	if r.Spec.Repositories == nil {
		return nil
	}
	for _, s := range r.Spec.Repositories.Include {
		sel, err := qname.ParseSelector(s, qname.Context{})
		if err == nil && (sel.Kind != qname.SelectorClass || sel.Class == "any" || sel.Class == "remote") {
			return []Warning{remoteCacheWarning()}
		}
	}
	return nil
}

// fieldErr builds one violation of invalid_value: the value breaks the rule reason names, detail says how in English.
func fieldErr(pointer string, reason errs.Reason, detail string) errs.FieldError {
	return errs.InvalidValue(pointer, reason, detail)
}

// normalize fills the defaults of an input.
func normalize(in Input) Input {
	if in.Action == "" {
		in.Action = ActionSchedule
	}
	if in.Execute.Mode == "" || in.Action == ActionDelete {
		in.Execute = Execute{Mode: ExecuteButton}
	}
	if in.Enabled == nil {
		on := true
		in.Enabled = &on
	}
	if in.Lifetime == Permanent {
		in.RunAt = nil
	}
	if rs := in.Spec.Repositories; rs != nil && rs.Exclude == nil {
		rs.Exclude = []string{}
	}
	for _, p := range []*Patterns{&in.Spec.Packages, &in.Spec.Versions, &in.Spec.Paths} {
		if p.Include == nil {
			p.Include = []string{}
		}
		if p.Exclude == nil {
			p.Exclude = []string{}
		}
	}
	return in
}

// validate checks an input in its target and returns it with its defaults, or a 422 with every violation. formats answers the facts of
// a format; minInterval is cleanup.min_schedule_interval.
func validate(in Input, t Target, formats Formats, now time.Time, minInterval time.Duration) (Input, error) {
	in = normalize(in)
	var fe []errs.FieldError
	add := func(f errs.FieldError) { fe = append(fe, f) }
	if !keyPattern.MatchString(in.Key) {
		add(fieldErr("/key", errs.ReasonRuleKey, "A key has 3 to 64 letters, digits, '_' and '-'."))
	} else if t.Instance() && in.Key == ReservedKey {
		return in, errs.E(errs.Unprocessable, errs.CodeReservedName, "The key "+strconv.Quote(ReservedKey)+" is reserved: POST /api/v1/cleanup-rules/disable-all sits where its rule would.")
	} else if in.Key == PreviewKey {
		return in, errs.E(errs.Unprocessable, errs.CodeReservedName, "The key "+strconv.Quote(PreviewKey)+" is reserved: POST …/cleanup-rules/preview sits where its rule would.")
	}
	if len([]rune(in.Description)) > 256 {
		add(errs.AtMost("/description", 256, errs.UnitCharacters))
	}
	switch in.Lifetime {
	case Permanent:
		if in.Schedule == "" {
			add(errs.Required("/schedule", "A permanent rule runs on a schedule: five fields in UTC, for example \"30 2 * * *\"."))
		} else if f, ok := checkSchedule(in.Schedule, now, minInterval); !ok {
			add(f)
		}
	case Once:
		if in.Schedule != "" {
			add(fieldErr("/schedule", errs.ReasonNotForKind, "A one-time rule has no schedule; it runs at runAt, or at once without it."))
		}
	default:
		add(errs.NotOneOf("/lifetime", Once, Permanent))
	}
	switch in.Action {
	case ActionDelete, ActionSchedule:
	default:
		add(errs.NotOneOf("/action", ActionDelete, ActionSchedule))
	}
	if in.Action == ActionSchedule {
		fe = append(fe, checkExecute(in)...)
	}
	sc, err := scopeOf(in, t, formats)
	if err != nil {
		return in, err
	}
	fe = append(fe, sc.violations...)
	// A repository's rule on a repository read as modules (R-GENERIC-012) may name versions; an instance-wide rule reaches a format's
	// repositories whatever their settings, so it may not.
	modules := !t.Instance() && formats.Known(t.Repo.Format) && formats.For(t.Repo.Format).Modules(t.Repo) != nil
	fe = append(fe, checkConditions(in.Spec, sc.formats, formats, modules)...)
	if _, err := compile(in.Spec); err != nil {
		add(fieldErr("/spec", errs.ReasonPattern, err.Error()))
	}
	for _, d := range []struct {
		p   Patterns
		ptr string
	}{{in.Spec.Packages, "/spec/packages"}, {in.Spec.Versions, "/spec/versions"}, {in.Spec.Paths, "/spec/paths"}} {
		if len(d.p.Include) > maxPatterns || len(d.p.Exclude) > maxPatterns {
			add(errs.AtMost(d.ptr, maxPatterns, errs.UnitEntries))
		}
	}
	if len(fe) > 0 {
		return in, errs.E(errs.Invalid, errs.CodeValidation, "The cleanup rule is not valid; see errors.", errs.WithFields(fe...))
	}
	return in, nil
}

// checkSchedule parses a permanent rule's schedule and checks its fire times against the minimum interval (R-STOR-040).
func checkSchedule(expr string, now time.Time, minInterval time.Duration) (errs.FieldError, bool) {
	s, err := jobs.ParseScheduleAt(expr, now)
	if err != nil {
		return fieldErr("/schedule", errs.ReasonCron, err.Error()), false
	}
	prev, ok := s.Next(now)
	if !ok {
		return fieldErr("/schedule", errs.ReasonCron, "The schedule never fires."), false
	}
	end := now.Add(scheduleHorizon)
	for prev.Before(end) {
		next, ok := s.Next(prev)
		if !ok {
			break
		}
		if next.Sub(prev) < minInterval {
			return fieldErr("/schedule", errs.ReasonTooFrequent, fmt.Sprintf(
				"The schedule runs at %s and again at %s; runs of a cleanup rule lie at least %s apart (cleanup.min_schedule_interval).",
				prev.UTC().Format(time.RFC3339), next.UTC().Format(time.RFC3339), minInterval)), false
		}
		prev = next
	}
	return errs.FieldError{}, true
}

// checkExecute checks how the marks of a rule that schedules its deletions are executed.
func checkExecute(in Input) []errs.FieldError {
	var fe []errs.FieldError
	switch in.Execute.Mode {
	case ExecuteButton:
		if in.Execute.At != nil || in.Execute.AfterDays != 0 {
			fe = append(fe, fieldErr("/execute", errs.ReasonNotForKind, "Marks executed by the button have no time."))
		}
	case ExecuteAt:
		switch {
		case in.Lifetime != Once:
			fe = append(fe, fieldErr("/execute/mode", errs.ReasonNotForKind, "A permanent rule marks again on every run; its marks are executed by the button or days after marking (afterDays)."))
		case in.Execute.At == nil:
			fe = append(fe, errs.Required("/execute/at", "The time the marks are executed is required."))
		case in.RunAt != nil && !in.Execute.At.After(*in.RunAt):
			fe = append(fe, fieldErr("/execute/at", errs.ReasonOrder, "The marks are executed after the rule ran: execute.at lies after runAt."))
		}
		if in.Execute.AfterDays != 0 {
			fe = append(fe, fieldErr("/execute/afterDays", errs.ReasonNotForKind, "Marks executed at a time have no days."))
		}
	case ExecuteAfterDays:
		switch {
		case in.Lifetime != Permanent:
			fe = append(fe, fieldErr("/execute/mode", errs.ReasonNotForKind, "A one-time rule's marks are executed by the button or at a time (at)."))
		case in.Execute.AfterDays < 1 || in.Execute.AfterDays > maxAfterDays:
			fe = append(fe, errs.Between("/execute/afterDays", 1, maxAfterDays, errs.UnitDays))
		}
		if in.Execute.At != nil {
			fe = append(fe, fieldErr("/execute/at", errs.ReasonNotForKind, "Marks executed days after marking have no time."))
		}
	default:
		fe = append(fe, errs.NotOneOf("/execute/mode", ExecuteButton, ExecuteAt, ExecuteAfterDays))
	}
	return fe
}

// scoped is the formats a rule reaches and what is wrong with its scope.
type scoped struct {
	formats    []string
	violations []errs.FieldError
}

// scopeOf decides the scope part of a rule: a repository's rule reaches its repository's format and names neither formats nor
// repositories; an instance-wide rule names at least one format and one repository selector. A repository that holds no content of
// its own (virtual) and a system repository of the project upstream have no rules.
func scopeOf(in Input, t Target, formats Formats) (scoped, error) {
	var out scoped
	add := func(f errs.FieldError) { out.violations = append(out.violations, f) }
	if !t.Instance() {
		if err := Eligible(t.Repo); err != nil {
			return out, err
		}
		if len(in.Spec.Formats) > 0 {
			add(fieldErr("/spec/formats", errs.ReasonNotForKind, "A repository's rule reaches its repository's format; only an instance-wide rule names formats."))
		}
		if in.Spec.Repositories != nil {
			add(fieldErr("/spec/repositories", errs.ReasonNotForKind, "A repository's rule reaches its repository; only an instance-wide rule names repositories."))
		}
		out.formats = []string{t.Repo.Format}
		return out, nil
	}
	if len(in.Spec.Formats) == 0 {
		add(errs.Required("/spec/formats", "An instance-wide rule names the formats it reaches, at least one."))
	}
	if len(in.Spec.Formats) > maxFormats {
		add(errs.AtMost("/spec/formats", maxFormats, errs.UnitEntries))
	}
	for i, f := range in.Spec.Formats {
		if !formats.Known(f) {
			add(fieldErr("/spec/formats/"+strconv.Itoa(i), errs.ReasonUnknown, strconv.Quote(f)+" is no format of this installation."))
		} else if !slices.Contains(out.formats, f) {
			out.formats = append(out.formats, f)
		}
	}
	rs := in.Spec.Repositories
	if rs == nil || len(rs.Include) == 0 {
		add(errs.Required("/spec/repositories/include", "An instance-wide rule names the repositories it reaches: at least one selector such as web/npm-ci, */npm-ci-* or @any-local."))
		return out, nil
	}
	if len(rs.Include) > maxSelectors || len(rs.Exclude) > maxSelectors {
		add(errs.AtMost("/spec/repositories", maxSelectors, errs.UnitEntries))
	}
	for _, l := range []struct {
		list []string
		ptr  string
	}{{rs.Include, "/spec/repositories/include/"}, {rs.Exclude, "/spec/repositories/exclude/"}} {
		for i, s := range l.list {
			sel, err := qname.ParseSelector(s, qname.Context{})
			switch {
			case err != nil:
				add(fieldErr(l.ptr+strconv.Itoa(i), errs.ReasonPattern, selectorDetail(s, err)))
			case sel.Kind == qname.SelectorClass && sel.Class == "virtual":
				add(fieldErr(l.ptr+strconv.Itoa(i), errs.ReasonVirtual, "A virtual repository holds no content of its own and has no cleanup rules."))
			}
		}
	}
	return out, nil
}

func selectorDetail(s string, err error) string {
	if errors.Is(err, qname.ErrBareKeyInInstanceContext) {
		return strconv.Quote(s) + " names no project: an instance-wide rule names repositories as <project>/<key>, <projectGlob>/<keyGlob> or a class such as @any-local."
	}
	return strconv.Quote(s) + " is no repository selector: " + err.Error()
}

// keepNewestRevisionsPointer names the condition of revisions.
const keepNewestRevisionsPointer = "/spec/conditions/keepNewestRevisions"

// checkConditions checks the conditions against the formats the rule reaches: at least one condition; the conditions of versions only
// where the unit is a version, or in a repository read as modules (modules); the conditions of release lines only where every format
// ranks release lines.
func checkConditions(s Spec, fmts []string, formats Formats, modules bool) []errs.FieldError {
	var fe []errs.FieldError
	add := func(f errs.FieldError) { fe = append(fe, f) }
	c := s.Conditions
	if !c.any() {
		add(errs.Required("/spec/conditions", "A rule selects by at least one condition (not downloaded for, older than, keep the newest, keep the newest revisions, "+
			"not in the current major, older patch of an older minor, pre-releases only), so that it never selects a whole repository by accident."))
	}
	for _, d := range []struct {
		v   int
		ptr string
		max int
	}{
		{c.NotDownloadedForDays, "/spec/conditions/notDownloadedForDays", maxDays},
		{c.OlderThanDays, "/spec/conditions/olderThanDays", maxDays},
		{c.KeepNewest, "/spec/conditions/keepNewest", maxKeepNewest},
		{c.KeepNewestRevisions, keepNewestRevisionsPointer, maxKeepNewest},
	} {
		if d.v < 0 || d.v > d.max {
			add(errs.Between(d.ptr, 1, int64(d.max), errs.UnitNumber).Saying(fmt.Sprintf("The value is 1 to %d; leave the condition out instead of 0.", d.max)))
		}
	}
	if c.revisions() && (c.KeepNewest > 0 || c.lines()) {
		add(fieldErr(keepNewestRevisionsPointer, errs.ReasonNotForKind, "A rule that keeps the newest revisions of each version selects revisions, "+
			"not versions: it goes with no condition that ranks versions (keep the newest, not in the current major, older patch of an older "+
			"minor). Create a rule of its own for those."))
	}
	for _, f := range fmts {
		if !formats.Known(f) {
			continue
		}
		if c.revisions() && !hasRevisions(f) {
			add(fieldErr(keepNewestRevisionsPointer, errs.ReasonNotForKind, "A version of the "+f+" format has no revisions to keep the newest of."))
		}
		if !formats.Versioned(f) && modules {
			// The layout ranks its versions in release lines (formats.ModuleLayout.VersionLine), and a file keeps its path.
			continue
		}
		if !formats.Versioned(f) {
			for _, x := range []struct {
				on  bool
				ptr string
			}{
				{c.KeepNewest > 0, "/spec/conditions/keepNewest"},
				{c.NotInCurrentMajor, "/spec/conditions/notInCurrentMajor"},
				{c.OlderPatchOfOlderMinor, "/spec/conditions/olderPatchOfOlderMinor"},
				{c.PrereleasesOnly, "/spec/conditions/prereleasesOnly"},
				{len(s.Packages.Include)+len(s.Packages.Exclude) > 0, "/spec/packages"},
				{len(s.Versions.Include)+len(s.Versions.Exclude) > 0, "/spec/versions"},
			} {
				if x.on {
					add(fieldErr(x.ptr, errs.ReasonNotForKind, "The "+f+" format has no versions: each file is its own unit, selected by age, downloads and path; "+
						"a repository's own rule names versions only while its module layout names a layout."))
				}
			}
			continue
		}
		if len(s.Paths.Include)+len(s.Paths.Exclude) > 0 {
			add(fieldErr("/spec/paths", errs.ReasonNotForKind, "The "+f+" format's unit is the version: it is selected by package and version patterns, not by paths."))
		}
		if ok, refusal := formats.For(f).Lines(); c.lines() && !ok {
			add(fieldErr("/spec/conditions", errs.ReasonNotForKind, f+": "+refusal))
		}
	}
	return fe
}

// Eligible reports whether a repository can have cleanup rules: a local or a remote one that is no system repository of the project
// upstream (the product cleans those itself). A virtual repository holds no content of its own. A remote repository is eligible by the
// owner's answer to O2 of W-82 (2026-12-05: the same rules on a remote's cache, none by default); this is the one place that decides it.
func Eligible(repo repository.Repository) error {
	switch {
	case repo.Upstream.System():
		return errs.E(errs.Unprocessable, errs.CodeNotApplicable, repo.Name.String()+" is a system repository of the project upstream; the product cleans it itself.")
	case repo.Class == repository.Local, repo.Class == repository.Remote:
		return nil
	}
	return errs.E(errs.Unprocessable, errs.CodeNotApplicable, repo.Name.String()+" is a "+string(repo.Class)+
		" repository, which holds no content of its own; cleanup rules apply to local and remote repositories.")
}
