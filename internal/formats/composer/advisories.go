package composer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/names"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/match"
)

// The advisories' answer (R-COMPOSER-021, Q-COMPOSER-25). Composer posts every name of a tree to the root document's api-url and, by
// default, leaves out each version an advisory affects and lists it in composer audit. Quader answers from its own advisory data of the
// ecosystem Packagist on every class and sends nothing out; a virtual repository answers itself. The names internal for an audit through
// the addressed repository are withheld (R-VULN-010), but for the versions copied from an upstream: only the claims of the local
// repositories it reaches count.
//
//	POST <repo>/api/security-advisories  packages[0]=a/b&packages[1]=c/d (Composer's) or packages[]=a/b&packages[]=c/d
//	  ─▶ mode local and the Packagist data complete, else 404 (off) or 503 (not imported)
//	  ─▶ at most 1,000 names and 256 KiB, else 413; a name outside R-COMPOSER-003 ignored
//	  ─▶ the internal names and the names an endpoint's rules hide withheld, one query for the others, each advisory rendered with its
//	     Composer constraint, at every request as npm's local audit is (Q-COMPOSER-43); of an internal name, the affected versions copied
//	     from an upstream, one by one
//	  ◀─ {"advisories": {"a/b": [ … ]}}

// Bounds of a request (R-COMPOSER-021): Composer posts at most 500 names a request [V-doc].
const (
	maxAdvisoryNames = 1000
	maxAdvisoryBytes = 256 << 10
)

const (
	// advisoriesCacheControl is the Cache-Control of an answer: private, because it is the repository's.
	advisoriesCacheControl = "private, max-age=600"
	// reportedAtLayout is Packagist's form of reportedAt [V-live]: UTC, to the second, without a zone.
	reportedAtLayout = "2006-01-02 15:04:05"
)

// advisoriesModeOf resolves composer.securityAdvisories (R-COMPOSER-021): local answers from Quader's data and needs the installation's
// vulnerabilities.enabled, else answers as off; a document that sets none is local while the installation answers audits from its own
// data (vulnerabilities.enabled and the OSV source not off), else off.
func advisoriesModeOf(d formats.VulnerabilityData, s settings) string {
	switch s.SecurityAdvisories {
	case advisoriesLocal:
		if d.Enabled() {
			return advisoriesLocal
		}
		return advisoriesOff
	case advisoriesOff:
		return advisoriesOff
	}
	if d.LocalByDefault() {
		return advisoriesLocal
	}
	return advisoriesOff
}

// advisoriesRef is the root document's security-advisories (R-COMPOSER-002): metadata false, so that Composer asks the api-url for
// every name of a tree; the documents carry no partial advisories.
type advisoriesRef struct {
	Metadata bool   `json:"metadata"`
	APIURL   string `json:"api-url"`
}

// advisoriesMember is the root document's security-advisories while the repository answers advisories (mode local and the Packagist
// data complete), else nil: Composer then asks for none, and a direct request answers 404 or 503.
func advisoriesMember(rq *formats.Request, repo string) *advisoriesRef {
	d := rq.Host.Vulnerabilities()
	if advisoriesModeOf(d, settingsOf(rq.Repo.Config)) != advisoriesLocal || !d.State(advisoryEcosystem).Complete {
		return nil
	}
	return &advisoriesRef{APIURL: repo + pathAdvisories}
}

// handleAdvisories is POST and GET of the advisories' api-url (R-COMPOSER-021). Every answer is counted in
// quader_vuln_audit_requests_total by the repository's mode and its outcome (R-VULN-024).
func (f *Format) handleAdvisories(ctx context.Context, rq *formats.Request, w http.ResponseWriter) (err error) {
	d := rq.Host.Vulnerabilities()
	mode := advisoriesModeOf(d, settingsOf(rq.Repo.Config))
	defer func() { d.CountAudit(ID, mode, advisoriesOutcome(err)) }()
	if mode != advisoriesLocal {
		return errs.NotFoundBecause("security advisories are off for this repository")
	}
	if !d.State(advisoryEcosystem).Complete {
		return errs.E(errs.Unavailable, errs.CodeVulnerabilityDataUnavailable, "Quader's advisory data for Composer is not imported yet.")
	}
	asked, err := requestedNames(rq.Request)
	if err != nil {
		return err
	}
	body, err := answerAdvisories(ctx, d, rq, strings.TrimSuffix(rq.Host.Links(rq).Repository(), "/"), asked)
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", mediaJSON)
	h.Set("Cache-Control", advisoriesCacheControl)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, err = w.Write(body)
	return err
}

// answerAdvisories renders the answer: the internal names and those the request's view hides withheld (R-COMPOSER-027), the advisories
// of the others read in one query. An internal name with versions copied from an upstream that the caller is served is asked for these
// alone: one statement more, only where a claimed name is asked.
func answerAdvisories(ctx context.Context, d formats.VulnerabilityData, rq *formats.Request, repoURL string, asked []string) ([]byte, error) {
	internal, err := d.InternalNames(ctx, ID, rq.Repo.Name, asked)
	if err != nil {
		return nil, err
	}
	var claimed []string
	ask := make([]string, 0, len(asked))
	for _, n := range asked {
		switch {
		case !listedName(rq, n):
		case internal[n]:
			claimed = append(claimed, n)
		default:
			ask = append(ask, n)
		}
	}
	var copies map[string][]string
	if len(claimed) > 0 {
		if copies, err = d.UpstreamVersions(ctx, rq, ID, claimed); err != nil {
			return nil, err
		}
		ask = append(ask, slices.Sorted(maps.Keys(copies))...)
	}
	found, err := d.ForNames(ctx, advisoryEcosystem, ask)
	if err != nil {
		if e, ok := errs.As(err); ok && e.Kind == errs.TooLarge {
			// The store's bound on the entries one request reads, in this format's words.
			return nil, errs.E(errs.TooLarge, errs.CodeTooLarge, "The names asked match more advisory entries than one answer holds; ask for fewer packages.")
		}
		return nil, err
	}
	return renderAdvisories(repoURL, ask, copies, found)
}

// requestedNames reads the names of a request: the form fields packages[] or packages[<n>] of a POST's body, or of a GET's query, within
// the bounds of R-COMPOSER-021. Composer writes its list with PHP's http_build_query, which numbers the fields (packages[0]=…&packages[1]=…);
// packages[] is the form's other spelling. A name outside R-COMPOSER-003 has no advisory and is left out; the result is sorted and without
// repeats.
func requestedNames(r *http.Request) ([]string, error) {
	tooLarge := errs.E(errs.TooLarge, errs.CodeTooLarge,
		fmt.Sprintf("An advisories request names at most %d packages in at most %d KiB.", maxAdvisoryNames, maxAdvisoryBytes>>10))
	raw := r.URL.RawQuery
	if r.Method == http.MethodPost {
		if r.ContentLength > maxAdvisoryBytes {
			return nil, tooLarge
		}
		if ce := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Encoding"))); ce != "" && ce != "identity" {
			return nil, errs.E(errs.Unsupported, errs.CodeUnsupported, "An advisories request is sent without a content coding.")
		}
		b, err := io.ReadAll(io.LimitReader(r.Body, maxAdvisoryBytes+1))
		if err != nil {
			return nil, errs.E(errs.Invalid, errs.CodeInvalid, "The advisories request could not be read.", errs.WithCause(err))
		}
		raw = string(b)
	}
	if len(raw) > maxAdvisoryBytes {
		return nil, tooLarge
	}
	form, err := url.ParseQuery(raw)
	if err != nil {
		return nil, errs.E(errs.Invalid, errs.CodeInvalid, "The advisories request is no form of packages[] fields.")
	}
	var out []string
	count := 0
	for key, values := range form {
		if !isPackagesField(key) {
			continue
		}
		if count += len(values); count > maxAdvisoryNames {
			return nil, tooLarge
		}
		for _, n := range values {
			if names.Valid(n) == nil {
				out = append(out, n)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// isPackagesField reports whether a form field's name is packages[] or packages[<digits>].
func isPackagesField(key string) bool {
	if !strings.HasPrefix(key, "packages[") || !strings.HasSuffix(key, "]") {
		return false
	}
	for _, c := range key[len("packages[") : len(key)-1] {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// advisoriesOutcome is the outcome label of an answer: ok, refused (the repository answers no advisories), unavailable (the data is not
// complete) or error.
func advisoriesOutcome(err error) string {
	if err == nil {
		return "ok"
	}
	e, ok := errs.As(err)
	switch {
	case !ok:
		return "error"
	case e.Kind == errs.NotFound:
		return "refused"
	case e.Code == errs.CodeVulnerabilityDataUnavailable:
		return "unavailable"
	}
	return "error"
}

// composerAdvisory is one advisory of the answer, a full advisory as Composer reads it (it needs title, sources and reportedAt), in
// the members and the order Packagist writes them [V-live].
type composerAdvisory struct {
	AdvisoryID         string           `json:"advisoryId"`
	PackageName        string           `json:"packageName"`
	RemoteID           string           `json:"remoteId"`
	Title              string           `json:"title"`
	Link               string           `json:"link"`
	CVE                *string          `json:"cve"`
	AffectedVersions   string           `json:"affectedVersions"`
	Source             string           `json:"source"`
	ReportedAt         string           `json:"reportedAt"`
	ComposerRepository string           `json:"composerRepository"`
	Severity           *string          `json:"severity"`
	Sources            []advisorySource `json:"sources"`
}

// advisorySource is an element of sources: the attribution's name and the record's identifier.
type advisorySource struct {
	Name     string `json:"name"`
	RemoteID string `json:"remoteId"`
}

// renderAdvisories is the answer {"advisories": {"<name>": [ … ]}}: for each name asked its advisories, one per canonical identifier,
// newest first. A name without one is absent, and so is an advisory none of whose ranges Composer could read. Of a name in copies an
// advisory names the copies it affects and no range, which would reach the repository's own versions (R-VULN-010).
func renderAdvisories(repoURL string, ask []string, copies map[string][]string, found map[string][]advisory.Advisory) ([]byte, error) {
	out := map[string][]composerAdvisory{}
	for _, n := range ask {
		var list []composerAdvisory
		groups := groupAdvisories(found[n])
		var ofCopies []string
		if of, claimed := copies[n]; claimed {
			ofCopies = affectedCopies(groups, of)
		}
		for i, g := range groups {
			text := ""
			if ofCopies != nil {
				text = ofCopies[i]
			} else {
				text = affectedVersions(g.entries)
			}
			if text == "" {
				continue
			}
			list = append(list, renderAdvisory(n, g.head, text, repoURL))
		}
		if len(list) == 0 {
			continue
		}
		slices.SortStableFunc(list, func(a, b composerAdvisory) int {
			if c := strings.Compare(b.ReportedAt, a.ReportedAt); c != 0 {
				return c
			}
			return strings.Compare(a.AdvisoryID, b.AdvisoryID)
		})
		out[n] = list
	}
	return json.Marshal(struct {
		Advisories map[string][]composerAdvisory `json:"advisories"`
	}{out})
}

// advisoryGroup is the records of one name that share a canonical identifier: the advisory the answer lists once.
type advisoryGroup struct {
	// head is the record whose fields the answer shows: the one published under the canonical identifier, else the first.
	head advisory.Advisory
	// entries are the affected entries of the name over every record of the group.
	entries []advisory.Affected
}

// groupAdvisories groups the records of a name by canonical identifier, in the order they arrive.
func groupAdvisories(list []advisory.Advisory) []advisoryGroup {
	var out []advisoryGroup
	at := map[string]int{}
	for _, a := range list {
		i, ok := at[a.CanonicalID]
		if !ok {
			at[a.CanonicalID] = len(out)
			out = append(out, advisoryGroup{head: a, entries: slices.Clone(a.Affected)})
			continue
		}
		g := &out[i]
		if a.ID == a.CanonicalID && g.head.ID != g.head.CanonicalID {
			g.head = a
		}
		g.entries = append(g.entries, a.Affected...)
	}
	return out
}

// renderAdvisory is the answer's member of one advisory (R-COMPOSER-021's table).
func renderAdvisory(name string, a advisory.Advisory, affected, repoURL string) composerAdvisory {
	id := a.CanonicalID
	title := a.Summary
	switch {
	case title == "" && a.Kind == advisory.KindMalicious:
		title = "Malicious code in " + name
	case title == "":
		title = id
	}
	reported := a.Published
	if reported.IsZero() {
		reported = a.Modified
	}
	source := advisory.SourceIn(advisoryEcosystem, id).Name
	return composerAdvisory{
		AdvisoryID: id, PackageName: name, RemoteID: id, Title: title, Link: advisory.URLOf(id, a.Aliases), CVE: firstCVE(a),
		AffectedVersions: affected, Source: source, ReportedAt: reported.UTC().Format(reportedAtLayout), ComposerRepository: repoURL,
		Severity: composerSeverity(a), Sources: []advisorySource{{Name: source, RemoteID: id}},
	}
}

// firstCVE is the first CVE identifier of the record in sorted order, its aliases and its own identifiers among them; nil for none.
func firstCVE(a advisory.Advisory) *string {
	ids := append(slices.Clone(a.Aliases), a.ID, a.CanonicalID)
	slices.Sort(ids)
	for _, id := range ids {
		if strings.HasPrefix(id, "CVE-") {
			return &id
		}
	}
	return nil
}

// composerSeverity is the severity as Packagist writes it: critical, high, medium or low; a malicious record is critical, none and an
// unknown level are null.
func composerSeverity(a advisory.Advisory) *string {
	s := string(a.Severity)
	switch {
	case a.Kind == advisory.KindMalicious:
		s = string(advisory.SeverityCritical)
	case a.Severity == advisory.SeverityNone || a.Severity == advisory.SeverityUnknown || !a.Severity.Valid():
		return nil
	}
	return &s
}

// affectedVersions writes the entries' versions as one Composer constraint (R-COMPOSER-021): each interval of a SEMVER or ECOSYSTEM
// range as >=A,<F, >=A,<=L or >=A, an interval from "0" without its lower bound, each explicit version no range of its entry holds as
// ==V, joined by " || " in the entries' order without repeats; "*" when one entry affects every version. A part Composer's parser would refuse (a version outside
// R-COMPOSER-004) is left out, as the scanning counts such a range unevaluable: one unreadable constraint would fail Composer's whole
// request. "" when nothing is left.
func affectedVersions(entries []advisory.Affected) string {
	var parts []string
	add := func(p string) {
		if slices.Contains(parts, p) {
			return
		}
		if _, err := semver.ParseConstraints(p); err == nil {
			parts = append(parts, p)
		}
	}
	for _, e := range entries {
		if e.EveryVersion {
			return "*"
		}
		for _, r := range e.Ranges {
			if r.Type != advisory.RangeSemver && r.Type != advisory.RangeEcosystem {
				continue
			}
			for _, p := range rangeConstraints(r.Events) {
				if p == "*" {
					return "*"
				}
				add(p)
			}
		}
		// OSV lists the versions a range covers too (Drupal's records do [V-live]): only a version no range of the entry holds is
		// written apart.
		ranges := match.Prepare((*Format)(nil), advisory.Affected{Name: e.Name, Ranges: e.Ranges})
		for _, v := range e.Versions {
			if !ranges.Affects(v).Affected {
				add("==" + v)
			}
		}
	}
	return strings.Join(parts, " || ")
}

// affectedCopies writes for each advisory of a name those of the versions it affects as ==V, joined by " || "; "" for none. One Composer's
// parser would refuse is left out, as in affectedVersions.
func affectedCopies(groups []advisoryGroup, versions []string) []string {
	entries := make([][]advisory.Affected, len(groups))
	for i, g := range groups {
		entries[i] = g.entries
	}
	out := make([]string, len(groups))
	for i, prepared := range match.PrepareGroups((*Format)(nil), entries) {
		var parts []string
		for _, v := range versions {
			if !slices.ContainsFunc(prepared, func(e *match.Entry) bool { return e.Affects(v).Affected }) {
				continue
			}
			if _, err := semver.ParseConstraints("==" + v); err == nil {
				parts = append(parts, "=="+v)
			}
		}
		out[i] = strings.Join(parts, " || ")
	}
	return out
}

// zeroVersion is the introduced event's "0", which sorts before every version (R-VULN-009).
const zeroVersion = "0"

// rangeConstraints writes the intervals of one range's events, walked in R-COMPOSER-004's order as the matcher walks them (an
// introduced event opens an interval while none is open, fixed and last_affected close it, and nothing at or beyond limit is affected).
// A range with an event version Composer does not read gives nothing.
func rangeConstraints(events []advisory.Event) []string {
	type ev struct {
		advisory.Event
		norm string
	}
	sorted := make([]ev, 0, len(events))
	for _, e := range events {
		if e.Kind == advisory.EventIntroduced && e.Version == zeroVersion {
			sorted = append(sorted, ev{Event: e})
			continue
		}
		if _, ok := (*Format)(nil).AdvisoryVersion(e.Version); !ok {
			return nil
		}
		n, _ := semver.Normalize(e.Version)
		sorted = append(sorted, ev{Event: e, norm: n})
	}
	slices.SortStableFunc(sorted, func(x, y ev) int {
		xz, yz := x.Kind == advisory.EventIntroduced && x.Version == zeroVersion, y.Kind == advisory.EventIntroduced && y.Version == zeroVersion
		switch {
		case xz && !yz:
			return -1
		case yz && !xz:
			return 1
		case !xz:
			if c := semver.Compare(x.norm, y.norm); c != 0 {
				return c
			}
		}
		return introducedFirst(x.Kind) - introducedFirst(y.Kind)
	})
	var out []string
	lower, open := "", false
	emit := func(upper string) {
		switch {
		case lower == "" && upper == "":
			out = append(out, "*")
		case lower == "":
			out = append(out, upper)
		case upper == "":
			out = append(out, lower)
		default:
			out = append(out, lower+","+upper)
		}
		open = false
	}
	for _, e := range sorted {
		switch e.Kind {
		case advisory.EventIntroduced:
			if !open {
				lower, open = "", true
				if e.Version != zeroVersion {
					lower = ">=" + e.Version
				}
			}
		case advisory.EventFixed:
			if open {
				emit("<" + e.Version)
			}
		case advisory.EventLastAffected:
			if open {
				emit("<=" + e.Version)
			}
		case advisory.EventLimit:
			if open {
				emit("<" + e.Version)
			}
			return out
		}
	}
	if open {
		emit("")
	}
	return out
}

// introducedFirst orders the kinds at one version: introduced first, so that a range that introduces and fixes at the same version is
// empty.
func introducedFirst(k advisory.EventKind) int {
	if k == advisory.EventIntroduced {
		return 0
	}
	return 1
}
