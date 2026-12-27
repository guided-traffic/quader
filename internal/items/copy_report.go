package items

import (
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/remotecuration"
)

// The outcome of a copy by version (R-STOR-019, R-STOR-119): what the dialog of R-UI-013 reports, one line per version, where the
// per-item messages name only the files that were not simply taken.

// Outcomes of a version of a copy or a move.
const (
	VersionDone      = "done"
	VersionUnchanged = "unchanged"
	VersionRefused   = "refused"
)

// CopyVersionResult is what a copy or a move did with one version it took whole: done, unchanged (a copy whose target held every file
// with the same bytes) or refused, with the refusal's code and text. Unit is the unit's key, which orders the results as the units.
type CopyVersionResult struct {
	Package       string `json:"package"`
	Version       string `json:"version"`
	TargetPackage string `json:"targetPackage"`
	TargetVersion string `json:"targetVersion"`
	Outcome       string `json:"outcome"`
	Code          string `json:"code,omitempty"`
	Text          string `json:"text,omitempty"`
	// Fetch is the refusal's failed fetch, as its messages carry it.
	Fetch *CopyFetchFailure `json:"fetch,omitempty"`
	Files int               `json:"files"`
	// Note is what the target's format says of a version that is done or unchanged (Q-GO-16941); nil for none.
	Note *CopyNote `json:"note,omitempty"`
	Unit string    `json:"-"`
}

// CopyFetchFailure is why a copy could not fetch a file of a version through its source remote (R-STOR-019, Q-STOR-21860): the members of
// a remote download's failure every reader of the repository gets (remote-curation.md R-CUR-036), under their names; its sentence is the
// message's text. It holds no address, host, header or excerpt of the upstream: whoever may copy reads it, and a job's result keeps it.
type CopyFetchFailure struct {
	Class remotecuration.FailureClass `json:"class"`
	Side  remotecuration.FailureSide  `json:"side"`
	Step  remotecuration.FailureStep  `json:"step"`
	// Code is the cause's, not the refusal's.
	Code   string `json:"code"`
	Status int    `json:"status,omitempty"`
	// RetryAfter is the seconds after which a copy may pass, 0 where no time is known.
	RetryAfter int                          `json:"retryAfter,omitempty"`
	Retry      CopyFetchRetry               `json:"retry"`
	Bound      *remotecuration.FailureBound `json:"bound,omitempty"`
	Trace      string                       `json:"trace,omitempty"`
}

// CopyFetchRetry says whether copying again can end otherwise (Reason: RetryMayPass or RetryRepeats). Decision is RetryNone and At is nil:
// neither a request nor a job repeats a failed fetch by itself (Q-STOR-21880).
type CopyFetchRetry struct {
	Decision remotecuration.RetryDecision `json:"decision"`
	Reason   remotecuration.RetryReason   `json:"reason"`
	At       *time.Time                   `json:"at"`
}

// CopyNote is what the target's copier says of a version it took, which is no refusal (formats.CopyNote).
type CopyNote struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

// VersionResult is the result of a version unit that ran: refused when it was reported refused, else done, or unchanged for a copy that
// linked nothing new, with the note its format made of it. ok is false for a unit that is no version's.
func VersionResult(u CopyUnit, out CopyResult, move bool) (CopyVersionResult, bool) {
	if u.Version == nil {
		return CopyVersionResult{}, false
	}
	r := versionResult(u)
	for _, m := range out.Messages {
		if m.Level == "error" {
			r.Outcome, r.Code, r.Text, r.Fetch = VersionRefused, m.Code, m.Text, m.Fetch
			return r, true
		}
	}
	r.Note = out.Note
	if out.Files == 0 && out.Unchanged > 0 && !move {
		r.Outcome = VersionUnchanged
	}
	return r, true
}

// RefusedVersion is the result of a version unit refused before the transaction (its permissions, patterns, quota or the shadowing
// check): the first of msgs that names one of its files gives the code and the text. ok is false for a unit that is no version's and for
// one no message names, which stopOnError did not run.
func RefusedVersion(u CopyUnit, msgs []CopyMessage) (CopyVersionResult, bool) {
	if u.Version == nil {
		return CopyVersionResult{}, false
	}
	files := make(map[string]bool, len(u.Files))
	for _, f := range u.Files {
		files[f.Source] = true
	}
	for _, m := range msgs {
		if m.Level == "error" && files[m.Path] {
			r := versionResult(u)
			r.Outcome, r.Code, r.Text, r.Fetch = VersionRefused, m.Code, m.Text, m.Fetch
			return r, true
		}
	}
	return CopyVersionResult{}, false
}

// ClosureRefused is the result of a version whose closure its format refused an item of (formats.ClosureItem.Refusal), which no unit
// runs: msgs are the plan's messages of it, the refused items first, one per source path.
func ClosureRefused(v *CopyVersion, msgs []CopyMessage) CopyVersionResult {
	r := CopyVersionResult{
		Package: v.Package, Version: v.Version, TargetPackage: v.TargetPackage, TargetVersion: v.TargetVersion, Outcome: VersionRefused,
		Files: len(msgs),
	}
	if len(msgs) > 0 {
		r.Code, r.Text, r.Fetch = msgs[0].Code, msgs[0].Text, msgs[0].Fetch
	}
	return r
}

func versionResult(u CopyUnit) CopyVersionResult {
	v := u.Version
	return CopyVersionResult{
		Package: v.Package, Version: v.Version, TargetPackage: v.TargetPackage, TargetVersion: v.TargetVersion, Outcome: VersionDone,
		Files: len(u.Files), Unit: u.Key,
	}
}

// OrderVersions orders the version results as units orders the units: a refusal before the transaction and a unit the store ran are
// reported in the order of the source's paths.
func OrderVersions(rs []CopyVersionResult, units []CopyUnit) {
	at := make(map[string]int, len(units))
	for i, u := range units {
		at[u.Key] = i
	}
	slices.SortStableFunc(rs, func(a, b CopyVersionResult) int { return at[a.Unit] - at[b.Unit] })
}
