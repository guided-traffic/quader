package nuget

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/document"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/match"
)

// The vulnerability information of the protocol's VulnerabilityInfo/6.7.0 resource. In mode local (R-VULN-018) the index at
// <feed>/vulnerabilities/index.json lists one page, <feed>/vulnerabilities/quader.json, which holds the advisories of quader's
// own NuGet data keyed by the lower-case package ID; every repository class lists and serves it while the NuGet data is
// complete. In mode upstream (R-NUGET-023, vuln_upstream.go) a remote or virtual repository serves its upstreams' pages.

// The resource and its documents.
const (
	resVulnerabilities = "vulnerabilities"
	vulnPageFile       = "quader.json"
	// vulnEcosystem is the OSV ecosystem of NuGet.
	vulnEcosystem = "NuGet"
	// vulnPageName is the @name of the one entry of the index.
	vulnPageName    = "quader"
	vulnPageComment = "Advisory data mirrored by Quader"
	// vulnCacheControl is the Cache-Control of both documents (R-VULN-018): private, because the answer is per feed.
	vulnCacheControl = "private, max-age=1800"
)

const (
	routeVulnIndex = "nuget.vulnerabilities.index"
	routeVulnPage  = "nuget.vulnerabilities.page"
)

// The values of nuget.vulnerabilityInfo (R-VULN-018, R-NUGET-023).
const (
	VulnInfoLocal    = "local"
	VulnInfoUpstream = "upstream"
	VulnInfoOff      = "off"
)

// vulnInfoModeOf resolves nuget.vulnerabilityInfo of a repository of the class (R-VULN-018, R-NUGET-023, Q-VULN-44): local
// needs the installation's vulnerabilities.enabled, upstream a remote or virtual repository (the schema refuses it on a local
// one); a document that leaves the mode out is local while the installation answers audits from its own data, else upstream on
// a remote or virtual repository and off on a local one.
func vulnInfoModeOf(d formats.VulnerabilityData, s settings, class formats.Class) string {
	switch s.VulnerabilityInfo {
	case VulnInfoLocal:
		if d.Enabled() {
			return VulnInfoLocal
		}
		return VulnInfoOff
	case VulnInfoUpstream:
		if class != formats.Local {
			return VulnInfoUpstream
		}
		return VulnInfoOff
	case VulnInfoOff:
		return VulnInfoOff
	}
	switch {
	case d.LocalByDefault():
		return VulnInfoLocal
	case class == formats.Local:
		return VulnInfoOff
	}
	return VulnInfoUpstream
}

// vulnModeOf is the mode of the repository the request acts on. Mode local is off on a remote of a gallery the format matches in no
// ecosystem (ecosystems.go): Quader's NuGet data names nuget.org's packages, not the gallery's (R-NUGET-051).
func vulnModeOf(rq *formats.Request) string {
	mode := vulnInfoModeOf(rq.Host.Vulnerabilities(), settingsOf(rq.Repo.Config), rq.Repo.Class)
	if mode == VulnInfoLocal && rq.Repo.Class == formats.Remote {
		if s, ok := rq.Repo.Remote(); ok && galleryUpstream(s.URL) {
			return VulnInfoOff
		}
	}
	return mode
}

// vulnListing says whether the service index of the repository lists VulnerabilityInfo, and returns the input of the index's
// ETag that decided it (R-NUGET-002). In mode local the NuGet data must be complete, as the protocol asks of a feed without data
// (R-VULN-018); in mode upstream an upstream must announce the resource (R-NUGET-023), and the input names the stored service
// indexes that say so. The cache view of a remote repository and an endpoint with exposure rules do not list it, as the npm
// audit is not answered there (Q-VULN-19, Q-VULN-71): the page names the packages of the installation's data minus its internal
// names, which tells a caller which names a hidden package or a claim stands for.
func (f *Format) vulnListing(ctx context.Context, rq *formats.Request) (listed bool, input string) {
	if vulnRefusedOn(rq) {
		return false, "refused"
	}
	switch vulnModeOf(rq) {
	case VulnInfoLocal:
		listed = rq.Host.Vulnerabilities().State(vulnEcosystem).Complete
		return listed, "local/" + strconv.FormatBool(listed)
	case VulnInfoUpstream:
		return f.upstreamListing(ctx, rq)
	}
	return false, VulnInfoOff
}

// vulnRefusedOn is whether the request addresses a view on which the resource is neither listed nor served: the cache view and
// an endpoint with exposure rules (Q-VULN-71).
func vulnRefusedOn(rq *formats.Request) bool { return rq.CacheView || rq.Endpoint.Rules }

// matchVulnIndex matches "v3/vulnerabilities/index.json".
func matchVulnIndex(escaped string) (formats.Params, bool) {
	t, ok := feedSegments(escaped, resVulnerabilities, 1)
	if !ok || t[0] != indexFile {
		return nil, false
	}
	return formats.Params{}, true
}

// matchVulnPage matches "v3/vulnerabilities/{name}.json" for a name a page can have: quader's own page in mode local, a page of
// an upstream in mode upstream (remote.VulnName). A name of that form needs no escape, so the escaped path is compared.
func matchVulnPage(escaped string) (formats.Params, bool) {
	t, ok := feedSegments(escaped, resVulnerabilities, 1)
	if !ok {
		return nil, false
	}
	name, ok := strings.CutSuffix(t[0], jsonSuffix)
	if !ok || !remote.VulnName(name) {
		return nil, false
	}
	return formats.Params{"name": name}, true
}

// vulnAvailable decides whether the documents of mode local are served: 404 when the repository does not serve quader's data
// (the resource is not listed either), 503 vulnerability_data_unavailable while the NuGet data is not complete.
func vulnAvailable(rq *formats.Request) (formats.VulnerabilityData, error) {
	d := rq.Host.Vulnerabilities()
	if vulnRefusedOn(rq) || vulnModeOf(rq) != VulnInfoLocal {
		return nil, errNoSuchResource()
	}
	if !d.State(vulnEcosystem).Complete {
		return nil, errs.E(errs.Unavailable, errs.CodeVulnerabilityDataUnavailable, "Quader's advisory data for NuGet is not imported yet.")
	}
	return d, nil
}

// etagOf is the weak validator over the fields.
func etagOf(fields ...string) string { return `W/"` + fieldsDigest(fields...) + `"` }

// fieldsDigest is a digest over the fields, length-prefixed so that two field lists never share a hash.
func fieldsDigest(fields ...string) string {
	h := sha256.New()
	for _, s := range fields {
		var n [8]byte
		binary.BigEndian.PutUint64(n[:], uint64(len(s)))
		h.Write(n[:])
		h.Write([]byte(s))
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

// vulnIndexETag covers the render version, the feed the entry's @id names and the data's state: its epoch and the time of
// its last sync, which @updated shows (Q-NUGET-9).
func vulnIndexETag(feed string, st advisory.DataState) string {
	return etagOf("nuget-vulnerability-index", strconv.Itoa(RenderVersion), feed,
		strconv.FormatInt(st.Epoch, 10), strconv.FormatInt(st.SyncedAt.Unix(), 10))
}

// vulnPageETag covers the render version and the page's inputs: the data epoch, the applied epochs of the claims and
// repo_config areas, the claim holders the repository reaches (key, formats.VulnerabilityData.PageKey), and the upstream's copies under
// their claims that the caller may read (copiesKey).
func vulnPageETag(d formats.VulnerabilityData, key string) string {
	return etagOf("nuget-vulnerability-page", strconv.Itoa(RenderVersion), strconv.FormatInt(d.State(vulnEcosystem).Epoch, 10), key)
}

// replyVuln sends a document of the resource, or its 304.
func replyVuln(rq *formats.Request, w http.ResponseWriter, etag string, body func() ([]byte, error)) error {
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", vulnCacheControl)
	if document.IfNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	b, err := body()
	if err != nil {
		return err
	}
	h.Set("Content-Type", document.ContentType)
	h.Set("Content-Length", strconv.Itoa(len(b)))
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, err = w.Write(b)
	return err
}

// handleVulnIndex serves <feed>/vulnerabilities/index.json: in mode upstream the upstreams' (R-NUGET-023), else an array of one
// entry, the page of quader's data (R-VULN-018).
func (f *Format) handleVulnIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if !vulnRefusedOn(rq) && vulnModeOf(rq) == VulnInfoUpstream {
		return f.upstreamVulnIndex(ctx, rq, w)
	}
	d, err := vulnAvailable(rq)
	if err != nil {
		return err
	}
	feed := rq.Host.Links(rq).Registry(servingName(rq)) + FeedSegment + "/"
	st := d.State(vulnEcosystem)
	return replyVuln(rq, w, vulnIndexETag(feed, st), func() ([]byte, error) {
		return document.Marshal([]vulnIndexEntry{{
			Name: vulnPageName, ID: feed + resVulnerabilities + "/" + vulnPageFile, Updated: document.Timestamp(st.SyncedAt), Comment: vulnPageComment,
		}})
	})
}

type vulnIndexEntry struct {
	Name    string `json:"@name"`
	ID      string `json:"@id"`
	Updated string `json:"@updated"`
	Comment string `json:"comment"`
}

// handleVulnPage serves a page: in mode upstream an upstream's (R-NUGET-023), else <feed>/vulnerabilities/quader.json from the
// replica's page cache, rendered on a miss (R-VULN-018).
func (f *Format) handleVulnPage(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if !vulnRefusedOn(rq) && vulnModeOf(rq) == VulnInfoUpstream {
		return f.upstreamVulnPage(ctx, rq, w)
	}
	if rq.Params.Get("name") != vulnPageName {
		return errNoSuchResource()
	}
	return f.localVulnPage(ctx, rq, w)
}

// localVulnPage serves quader's page (R-VULN-018).
func (f *Format) localVulnPage(ctx context.Context, rq *formats.Request, w http.ResponseWriter) (err error) {
	// The page is the audit's data request: it is counted with npm's audits in quader_vuln_audit_requests_total (R-VULN-024).
	defer func() { rq.Host.Vulnerabilities().CountAudit(ID, VulnInfoLocal, vulnOutcome(err)) }()
	d, err := vulnAvailable(rq)
	if err != nil {
		return err
	}
	// The page withholds the names that the claims of the local repositories this one reaches cover (R-VULN-010), so it is
	// one per set of those holders, and its key and ETag name the set.
	repo := rq.Repo.Name
	key, err := d.PageKey(ctx, vulnEcosystem, ID, repo)
	if err != nil {
		return err
	}
	cached := func(key string, copies map[string][]string) (claimed, page []byte, err error) {
		b, err := d.Page(ctx, strconv.Itoa(RenderVersion)+"/"+key, func(ctx context.Context) ([]byte, error) { return renderVulnPage(ctx, d, repo, copies) })
		claimed, page, _ = bytes.Cut(b, []byte("\n"))
		return claimed, page, err
	}
	// Of the names withheld, the versions copied from an upstream are named to a caller who may read them. They are the caller's, so they
	// are read for every request, and before the key: a page is cached and validated per set of them, and no caller gets another's. A copy no
	// advisory affects is on no page, so it is not in the set.
	claimed, page, err := cached(key, nil)
	if err != nil {
		return err
	}
	copies, err := copiesOnPage(ctx, rq, claimed)
	if err != nil {
		return err
	}
	if len(copies) > 0 {
		key += copiesKey(copies)
		return replyVuln(rq, w, vulnPageETag(d, key), func() ([]byte, error) {
			_, page, err := cached(key, copies)
			return page, err
		})
	}
	return replyVuln(rq, w, vulnPageETag(d, key), func() ([]byte, error) { return page, nil })
}

// copiesOnPage returns, of the internal names the first line of a rendered page lists (renderVulnPage), the versions copied from an upstream
// that the caller of rq is served and an advisory affects. It costs one statement where there is such a name, none else.
func copiesOnPage(ctx context.Context, rq *formats.Request, line []byte) (map[string][]string, error) {
	var claimed map[string][]advisory.Affected
	if err := json.Unmarshal(line, &claimed); err != nil {
		return nil, internalError(err)
	}
	if len(claimed) == 0 {
		return nil, nil
	}
	held, err := rq.Host.Vulnerabilities().UpstreamVersions(ctx, rq, ID, slices.Sorted(maps.Keys(claimed)))
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for name, versions := range held {
		hit := map[string]bool{}
		for _, e := range claimed[name] {
			m := match.Prepare((*Format)(nil), e)
			for _, v := range versions {
				hit[v] = hit[v] || m.Affects(v).Affected
			}
		}
		if on := slices.DeleteFunc(slices.Clone(versions), func(v string) bool { return !hit[v] }); len(on) > 0 {
			out[name] = on
		}
	}
	return out, nil
}

// copiesKey is the part of a key or a validator that names a set of versions copied from an upstream, by name: a digest of the sorted
// pairs, "" for none.
func copiesKey(copies map[string][]string) string {
	if len(copies) == 0 {
		return ""
	}
	var fields []string
	for _, n := range slices.Sorted(maps.Keys(copies)) {
		for _, v := range copies[n] {
			fields = append(fields, n, v)
		}
	}
	return "/copies/" + fieldsDigest(fields...)
}

// vulnOutcome is the outcome label of a page request: ok, refused (the repository does not serve quader's data),
// unavailable (the NuGet data is not complete) or error.
func vulnOutcome(err error) string {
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

// vulnEntry is one entry of a package's list on the page.
type vulnEntry struct {
	Severity int    `json:"severity"`
	URL      string `json:"url"`
	Versions string `json:"versions"`
}

// renderVulnPage renders the page of the repository: every non-withdrawn advisory of the NuGet data that is not about a name
// internal for an audit through it (R-VULN-010), keyed by the lower-case package ID, one entry per affected range or explicit
// version. Of an internal name in copies there is one entry "[V]" per version of these an advisory affects, and no range, which would
// reach the repository's own versions. The line before the page is a JSON object of the internal names the data has an advisory of, each with
// what its advisories affect, from which copiesOnPage tells the copies that reach a page.
func renderVulnPage(ctx context.Context, d formats.VulnerabilityData, repo qname.Repo, copies map[string][]string) ([]byte, error) {
	list, err := d.All(ctx, vulnEcosystem)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var names []string
	for _, a := range list {
		for _, e := range a.Affected {
			if !seen[e.Name] {
				seen[e.Name] = true
				names = append(names, e.Name)
			}
		}
	}
	sort.Strings(names)
	internal, err := d.InternalNames(ctx, ID, repo, names)
	if err != nil {
		return nil, err
	}
	page := map[string][]vulnEntry{}
	claimed := map[string][]advisory.Affected{}
	dup := map[string]bool{}
	for _, a := range list {
		sev, url := nugetSeverity(a), advisory.URLOf(a.CanonicalID, a.Aliases)
		for _, e := range a.Affected {
			intervals := affectedIntervals
			if internal[e.Name] {
				claimed[e.Name] = append(claimed[e.Name], e)
				intervals = func(e advisory.Affected) []string { return affectedCopies(e, copies[e.Name]) }
			}
			id := strings.ToLower(e.Name)
			for _, iv := range intervals(e) {
				entry := vulnEntry{Severity: sev, URL: url, Versions: iv}
				if k := id + "\x00" + url + "\x00" + iv; !dup[k] {
					dup[k] = true
					page[id] = append(page[id], entry)
				}
			}
		}
	}
	b, err := document.Marshal(page)
	if err != nil {
		return nil, err
	}
	line, err := json.Marshal(claimed)
	if err != nil {
		return nil, internalError(err)
	}
	return slices.Concat(line, []byte("\n"), b), nil
}

// affectedCopies renders those of the versions the entry affects, each as "[V]".
func affectedCopies(e advisory.Affected, versions []string) []string {
	if len(versions) == 0 {
		return nil
	}
	var out []string
	m := match.Prepare((*Format)(nil), e)
	for _, v := range versions {
		if p, err := version.Parse(v); err == nil && m.Affects(v).Affected {
			out = append(out, "["+p.Normalized()+"]")
		}
	}
	return out
}

// nugetSeverity maps the level to the integers of the protocol: 0 low, 1 medium, 2 high, 3 critical; unknown is 2, a
// malicious record 3 and none 0 (R-VULN-018).
func nugetSeverity(a advisory.Advisory) int {
	if a.Kind == advisory.KindMalicious {
		return 3
	}
	switch a.Severity {
	case advisory.SeverityCritical:
		return 3
	case advisory.SeverityHigh, advisory.SeverityUnknown:
		return 2
	case advisory.SeverityMedium:
		return 1
	}
	return 0
}

// affectedIntervals renders the entry as NuGet version intervals: "[A, F)", "[A, L]", "[A, )", "(, F)" and "(, L]" for an
// interval that starts at introduced "0", "(, )" for every version and "[V]" per explicit version.
func affectedIntervals(e advisory.Affected) []string {
	if e.EveryVersion {
		return []string{"(, )"}
	}
	var out []string
	for _, r := range e.Ranges {
		out = append(out, rangeIntervals(r)...)
	}
	for _, v := range e.Versions {
		if p, err := version.Parse(v); err == nil {
			out = append(out, "["+p.Normalized()+"]")
		}
	}
	return out
}

// rangeIntervals renders the intervals of one OSV range over NuGet's order. A range that is not SEMVER or ECOSYSTEM, or one
// of whose event versions does not parse, renders nothing: it matches nothing either (R-VULN-009).
func rangeIntervals(r advisory.Range) []string {
	if r.Type != advisory.RangeSemver && r.Type != advisory.RangeEcosystem {
		return nil
	}
	type event struct {
		kind advisory.EventKind
		zero bool
		v    version.Version
	}
	events := make([]event, 0, len(r.Events))
	for _, ev := range r.Events {
		if ev.Kind == advisory.EventIntroduced && ev.Version == "0" {
			events = append(events, event{kind: ev.Kind, zero: true})
			continue
		}
		v, err := version.Parse(ev.Version)
		if err != nil {
			return nil
		}
		events = append(events, event{kind: ev.Kind, v: v})
	}
	sort.SliceStable(events, func(i, j int) bool {
		a, b := events[i], events[j]
		if a.zero != b.zero {
			return a.zero
		}
		if !a.zero {
			if c := version.Compare(a.v, b.v); c != 0 {
				return c < 0
			}
		}
		return a.kind == advisory.EventIntroduced && b.kind != advisory.EventIntroduced
	})
	var out []string
	open, lower := false, event{}
	emit := func(upper string) {
		lo := "(, "
		if !lower.zero {
			lo = "[" + lower.v.Normalized() + ", "
		}
		if upper == "" {
			upper = ")"
		}
		out = append(out, lo+upper)
		open = false
	}
	for _, ev := range events {
		switch ev.kind {
		case advisory.EventIntroduced:
			if !open {
				open, lower = true, ev
			}
		case advisory.EventFixed:
			if open {
				emit(ev.v.Normalized() + ")")
			}
		case advisory.EventLastAffected:
			if open {
				emit(ev.v.Normalized() + "]")
			}
		case advisory.EventLimit:
			if open {
				emit(ev.v.Normalized() + ")")
			}
			return out
		}
	}
	if open {
		emit("")
	}
	return out
}
