// Package merge builds the package document of a virtual npm repository from the
// documents of its members (R-NPM-030, R-NPM-031): one entry per version from the
// member that tier resolution would pick for that version's tarball, the dist-tags by
// the configured strategies, the time map, and the top-level fields of the version
// latest points to.
//
// It works on the full documents the members render or store and returns a full
// document; it knows no repository, no request and no store. Like every leaf of the
// format it imports the standard library and its siblings only. dist.tarball in the
// result is that of the member the entry came from: the caller sets it for the
// serving repository after the merge has been cached, so that the cached bytes hold
// no address of a request.
package merge

import (
	"bytes"
	"encoding/json"
	"slices"
	"sort"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/npm/remote"
	"github.com/guided-traffic/quader/internal/formats/npm/semver"
)

// The strategies of npm.latestStrategy and npm.distTagStrategy (R-NPM-031).
const (
	HighestMemberLatest = "highest-member-latest"
	NewestPublished     = "newest-published"
	MemberOrder         = "member-order"
	HighestSemver       = "highest-semver"
)

// Tier is where a part of a merge came from; the tiers are walked in this order.
type Tier uint8

// The tiers of R-REPO-019 step 6. A part of a remote member is TierRemote; the
// versions of it whose tarball is cached are in the second tier (Part.CachedVersions).
const (
	TierLocal Tier = iota + 1
	TierRemoteCached
	TierRemote
)

// Part is one member's full document.
type Part struct {
	// Member names the member for the conflict report.
	Member   string
	Tier     Tier
	Position int
	Doc      []byte
	// CachedVersions are the versions of a remote member whose tarball is cached.
	CachedVersions map[string]bool
	// Restricted says that the caller may not fill this member's cache: the part
	// supplies only CachedVersions, so that every version the document lists can be
	// downloaded (R-AUTHZ-008).
	Restricted bool
}

// Options are the settings of the virtual repository's npm section.
type Options struct {
	// Name is the package name of the request.
	Name string
	// LatestStrategy and DistTagStrategy default to highest-member-latest and
	// member-order.
	LatestStrategy, DistTagStrategy string
	// Rev, when not empty, is the _rev of the document.
	Rev string
	// LeaveOut decides whether the part at index part, whose document cannot be read (err), is left out of the merge instead
	// of failing it (ADR-325); nil leaves no part out.
	LeaveOut func(part int, err error) bool
}

// Conflict is a version that two members hold with different integrity: a sign of
// shadowing or of a confusion attempt (R-NPM-030 item 6).
type Conflict struct {
	Version string
	// Winner is the member the entry came from, Other the member that holds other bytes.
	Winner, Other string
}

// Result is a merged document with what the merge learned on the way.
type Result struct {
	Doc       []byte
	Conflicts []Conflict
	// Sources maps a version to the member its entry came from.
	Sources map[string]string
}

type member struct {
	Part
	index int
	p     *remote.Parsed
	tags  map[string]string
	times map[string]string
	// copied are the versions of a local member that are an upstream's (CopiedKey).
	copied map[string]bool
}

// eligible reports whether the part may supply a version: it holds it, and a part the
// caller may not fill supplies cached versions only.
func (m *member) eligible(v string) bool {
	if _, ok := m.p.Versions[v]; !ok {
		return false
	}
	return !m.Restricted || m.CachedVersions[v]
}

// tier is the tier the part supplies a version from.
func (m *member) tier(v string) Tier {
	if m.Tier == TierRemote && m.CachedVersions[v] {
		return TierRemoteCached
	}
	return m.Tier
}

// before orders two members for one version: the lowest tier, then the lowest position.
func before(a, b *member, v string) bool {
	if ta, tb := a.tier(v), b.tier(v); ta != tb {
		return ta < tb
	}
	if a.Position != b.Position {
		return a.Position < b.Position
	}
	return a.index < b.index
}

// Do merges the parts. The result is a function of the parts alone, not of the order
// they are passed in beyond (tier, position). A merge that holds no version is
// not found, like a document of a local package without a live version.
func Do(parts []Part, o Options) (*Result, error) {
	ms := make([]*member, 0, len(parts))
	var res Result
	for i, pt := range parts {
		p, err := remote.Parse(pt.Doc)
		if err != nil {
			if o.LeaveOut != nil && o.LeaveOut(i, err) {
				continue
			}
			return nil, err
		}
		m := &member{Part: pt, index: i, p: p, tags: p.Tags(), times: p.Times()}
		if pt.Tier == TierLocal {
			m.copied = copiedOf(p)
		}
		ms = append(ms, m)
	}
	sort.SliceStable(ms, func(i, j int) bool { // resolution order
		a, b := ms[i], ms[j]
		if a.Position != b.Position {
			return a.Position < b.Position
		}
		return a.index < b.index
	})

	// The per-version source rule.
	winner := map[string]*member{}
	res.Sources = map[string]string{}
	for _, m := range ms {
		for v := range m.p.Versions {
			if !m.eligible(v) {
				continue
			}
			if w, ok := winner[v]; !ok || before(m, w, v) {
				winner[v] = m
			}
		}
	}
	if len(winner) == 0 {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The resource does not exist.")
	}
	versions := make([]string, 0, len(winner))
	for v := range winner {
		versions = append(versions, v)
	}
	versions = semver.OrderTexts(versions)
	for _, v := range versions {
		res.Sources[v] = winner[v].Member
	}
	res.Conflicts = conflicts(ms, winner, versions)

	// A member contributes when it supplies at least one version.
	var contributing []*member
	for _, m := range ms {
		for v := range winner {
			if m.eligible(v) {
				contributing = append(contributing, m)
				break
			}
		}
	}

	tags := mergeTags(contributing, winner, versions, o)
	timeObj := mergeTime(ms, winner, versions)

	var w builder
	w.str("_id", o.Name)
	if o.Rev != "" {
		w.str("_rev", o.Rev)
	}
	w.str("name", o.Name)
	tagJSON, _ := json.Marshal(sortedTags(tags))
	w.raw("dist-tags", tagJSON)
	var vo builder
	for _, v := range versions {
		vo.raw(v, winner[v].p.Versions[v])
	}
	w.raw("versions", vo.bytes())
	if timeObj != nil {
		w.raw("time", timeObj)
	}
	var described *member // whose word the package's fields are
	if lw := winner[tags["latest"]]; tags["latest"] != "" && lw != nil {
		lw = upstreamOf(ms, lw, tags["latest"], func(m *member) bool { _, ok := m.p.Versions[tags["latest"]]; return ok })
		described = lw
		for _, k := range topLevel() {
			if v, ok := lw.p.Top[k]; ok {
				w.raw(k, v)
			}
		}
		// The README is wiki content, decided on the member that supplies it (R-AUTHZ-034, Q-NPM-87). The response takes this
		// member out of the document before it is served, and never shows it.
		if _, ok := lw.p.Top["readme"]; ok {
			w.str(ReadmeMemberKey, lw.Member)
		} else if _, ok := lw.p.Top["readmeFilename"]; ok {
			w.str(ReadmeMemberKey, lw.Member)
		}
	}
	note, _ := json.Marshal(localNames(winner, versions, described)) // strings and a boolean cannot fail
	w.raw(LocalNamesKey, note)
	res.Doc = w.bytes()
	return &res, nil
}

// ReadmeMemberKey is the private member of a merged document that names the member the README comes from. It is part of the
// merged bytes the virtual engine caches and is removed from every response.
const ReadmeMemberKey = "_quaderReadmeMember"

// LocalNamesKey is the private member of a merged document that says which publishers in it are accounts of the installation
// ([LocalNames]). Like ReadmeMemberKey it is part of the merged bytes the virtual engine caches for every caller, and is removed from
// every response, with the names where the caller is not told them (Q-NPM-1832).
const LocalNamesKey = "_quaderLocalNames"

// CopiedKey is the private member of a local member's document that lists its versions that are an upstream's, brought by a copy
// ([WithCopied]). A merge reads it of local members alone and takes it into no document.
const CopiedKey = "_quaderCopied"

// WithCopied is a local member's full document with the versions that are copies of an upstream's named in it.
func WithCopied(doc []byte, versions []string) ([]byte, error) {
	if len(versions) == 0 {
		return doc, nil
	}
	note, err := json.Marshal(versions)
	rest, ok := bytes.CutPrefix(doc, []byte("{"))
	if err != nil || !ok || len(rest) < 2 {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "npm: a local member's document is no object", errs.WithCause(err))
	}
	return slices.Concat([]byte(`{"`+CopiedKey+`":`), note, []byte(","), rest), nil
}

func copiedOf(p *remote.Parsed) map[string]bool {
	var vs []string
	if json.Unmarshal(p.Top[CopiedKey], &vs) != nil {
		return nil
	}
	out := make(map[string]bool, len(vs))
	for _, v := range vs {
		out[v] = true
	}
	return out
}

// LocalNames says where a merged document names an account of the installation: in the versions a local member supplied, and in
// maintainers when the package's fields are a local member's.
type LocalNames struct {
	Versions    []string `json:"versions,omitempty"`
	Maintainers bool     `json:"maintainers,omitempty"`
}

func localNames(winner map[string]*member, versions []string, described *member) LocalNames {
	out := LocalNames{Maintainers: described != nil && described.Tier == TierLocal}
	for _, v := range versions {
		if winner[v].Tier == TierLocal {
			out.Versions = append(out.Versions, v)
		}
	}
	return out
}

// topLevel are the members that come from the member the version latest points to
// (R-NPM-030 item 4, upstreamOf); readmeFilename belongs to the readme.
func topLevel() []string {
	return []string{"description", "keywords", "license", "homepage", "repository", "bugs", "author", "maintainers", "readme", "readmeFilename"}
}

// upstreamOf is the member whose word on the version v counts: the winner w that supplies it, and where that is a local member's copy of an
// upstream's version the first remote member, in resolution order, that tells what is asked: the version and the package are the
// upstream's, and the copy says nothing of its own about them.
func upstreamOf(ms []*member, w *member, v string, tells func(*member) bool) *member {
	if !w.copied[v] {
		return w
	}
	for _, m := range ms {
		if m.Tier != TierLocal && tells(m) {
			return m
		}
	}
	return w
}

// integrityOf is what identifies the bytes of a version entry: its sha512 integrity,
// else its shasum.
func integrityOf(raw json.RawMessage) string {
	var e struct {
		Dist struct {
			Integrity string `json:"integrity"`
			Shasum    string `json:"shasum"`
		} `json:"dist"`
	}
	if json.Unmarshal(raw, &e) != nil {
		return ""
	}
	if e.Dist.Integrity != "" {
		return e.Dist.Integrity
	}
	return e.Dist.Shasum
}

// conflicts lists the versions that members the caller may use hold with other bytes
// than the winner.
func conflicts(ms []*member, winner map[string]*member, versions []string) []Conflict {
	var out []Conflict
	for _, v := range versions {
		w := winner[v]
		want := integrityOf(w.p.Versions[v])
		for _, m := range ms {
			if m == w || !m.eligible(v) {
				continue
			}
			if got := integrityOf(m.p.Versions[v]); got != "" && want != "" && got != want {
				out = append(out, Conflict{Version: v, Winner: w.Member, Other: m.Member})
			}
		}
	}
	return out
}

// mergeTags applies R-NPM-031. Only tags that point to a version the merge holds can
// be chosen: a member's value for a version nobody supplies is dropped before the
// strategy looks at it, so that it cannot take latest away from a member that points
// to a version that can be installed. Nor is a local member's value a choice that names
// a copy of an upstream's version while a remote member has one: the version is the
// upstream's, and so is the tag.
func mergeTags(contributing []*member, winner map[string]*member, versions []string, o Options) map[string]string {
	latestStrategy, tagStrategy := o.LatestStrategy, o.DistTagStrategy
	if latestStrategy == "" {
		latestStrategy = HighestMemberLatest
	}
	if tagStrategy == "" {
		tagStrategy = MemberOrder
	}
	names := map[string]bool{}
	for _, m := range contributing {
		for t := range m.tags {
			names[t] = true
		}
	}
	out := map[string]string{}
	for t := range names {
		chosen := candidates(contributing, winner, t)
		if len(chosen) == 0 {
			continue
		}
		cands := make([]string, len(chosen))
		for i, c := range chosen {
			cands[i] = c.version
		}
		strategy := tagStrategy
		if t == "latest" {
			strategy = latestStrategy
		}
		switch strategy {
		case HighestSemver, HighestMemberLatest:
			out[t] = highest(cands, t == "latest")
		case NewestPublished:
			out[t] = newest(chosen)
		default:
			out[t] = cands[0]
		}
	}
	if _, ok := out["latest"]; !ok {
		// No member's latest can be installed: the highest release stands in, so
		// that a client that asks for latest gets a version.
		if v := highest(versions, true); v != "" {
			out["latest"] = v
		}
	}
	return out
}

// candidate is a member's value of a tag.
type candidate struct {
	version string
	of      *member
}

// candidates are the members' values of the tag t a strategy chooses from, in resolution order.
func candidates(contributing []*member, winner map[string]*member, t string) []candidate {
	var all []candidate
	upstreams := false
	for _, m := range contributing {
		if v, ok := m.tags[t]; ok && winner[v] != nil {
			all = append(all, candidate{version: v, of: m})
			upstreams = upstreams || m.Tier != TierLocal
		}
	}
	if !upstreams {
		return all
	}
	return slices.DeleteFunc(all, func(c candidate) bool { return c.of.copied[c.version] })
}

// highest is the highest of the versions by SemVer precedence; with preferRelease a
// version without a pre-release is chosen when there is one.
func highest(vs []string, preferRelease bool) string {
	best := ""
	var bestV semver.Version
	for _, s := range vs {
		v, err := semver.Parse(s)
		if err != nil {
			continue
		}
		if best != "" {
			switch {
			case preferRelease && bestV.IsPrerelease() != v.IsPrerelease():
				if v.IsPrerelease() {
					continue
				}
			case semver.CompareBuild(v, bestV) <= 0:
				continue
			}
		}
		best, bestV = s, v
	}
	if best == "" && len(vs) > 0 {
		best = vs[0]
	}
	return best
}

// newest is the version with the latest publish time, each by the member whose tag names it: a copy of the version beside it has the
// time of the copy. The earlier candidate wins a tie.
func newest(cs []candidate) string {
	best, bestAt := "", time.Time{}
	for _, c := range cs {
		at := remote.ParseTime(c.of.times[c.version])
		if best == "" || at.After(bestAt) {
			best, bestAt = c.version, at
		}
	}
	return best
}

// mergeTime is the time map: created is the earliest and modified the latest of the
// values of the members that supplied a version, and each version has the time of the
// member its entry came from, a copy of an upstream's version the one a remote member lists for it (R-NPM-030 item 3).
func mergeTime(ms []*member, winner map[string]*member, versions []string) json.RawMessage {
	var created, modified string
	var createdAt, modifiedAt time.Time
	seen := map[*member]bool{}
	for _, v := range versions {
		m := winner[v]
		if seen[m] {
			continue
		}
		seen[m] = true
		if c := remote.ParseTime(m.times["created"]); !c.IsZero() && (created == "" || c.Before(createdAt)) {
			created, createdAt = m.times["created"], c
		}
		if t := remote.ParseTime(m.times["modified"]); !t.IsZero() && (modified == "" || t.After(modifiedAt)) {
			modified, modifiedAt = m.times["modified"], t
		}
	}
	var b builder
	if created != "" {
		b.str("created", created)
	}
	if modified != "" {
		b.str("modified", modified)
	}
	for _, v := range versions {
		from := upstreamOf(ms, winner[v], v, func(m *member) bool { return m.times[v] != "" })
		if t := from.times[v]; t != "" {
			b.str(v, t)
		}
	}
	if b.n == 0 {
		return nil
	}
	return b.bytes()
}

func sortedTags(m map[string]string) *orderedStrings {
	o := &orderedStrings{}
	for k := range m {
		o.keys = append(o.keys, k)
	}
	sort.Strings(o.keys)
	for _, k := range o.keys {
		o.values = append(o.values, m[k])
	}
	return o
}

// orderedStrings is a JSON object of strings with its keys in a fixed order.
type orderedStrings struct{ keys, values []string }

func (o *orderedStrings) MarshalJSON() ([]byte, error) {
	var b builder
	for i := range o.keys {
		b.str(o.keys[i], o.values[i])
	}
	return b.bytes(), nil
}

// builder writes a JSON object member by member.
type builder struct {
	b bytes.Buffer
	n int
}

func (o *builder) key(k string) {
	if o.n == 0 {
		o.b.WriteByte('{')
	} else {
		o.b.WriteByte(',')
	}
	o.n++
	kb, _ := json.Marshal(k)
	o.b.Write(kb)
	o.b.WriteByte(':')
}

func (o *builder) raw(k string, v json.RawMessage) {
	o.key(k)
	if err := json.Compact(&o.b, v); err != nil {
		o.b.WriteString("null")
	}
}

func (o *builder) str(k, v string) {
	o.key(k)
	vb, _ := json.Marshal(v)
	o.b.Write(vb)
}

func (o *builder) bytes() []byte {
	if o.n == 0 {
		return []byte("{}")
	}
	o.b.WriteByte('}')
	return o.b.Bytes()
}
