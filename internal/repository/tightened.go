package repository

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The settings whose tightening a restore must not undo unseen (R-REPO-061, Q-REPO-61150): how a repository reaches its upstream and what
// it takes from an upstream or a client. An update that tightens one writes the part settingsTightened with the value it set; the replay
// compares the restored value with it by the same rule and disables the repository for an administrator's review where the restored one
// is the looser, or reports it where closing would not take it back (Q-REPO-8300, journal_replay_settings.go).

// tightenedSettings is the part settingsTightened of an entry.
type tightenedSettings struct {
	// Values are the tightened settings by their JSON pointer in the document, each with the value of the update.
	Values map[string]json.RawMessage `json:"values,omitempty"`
	// Credentials are the stored credentials the update replaced or removed, by their field (repository_secrets), each with the time of
	// the write. The entry holds nothing of a credential itself.
	Credentials map[string]time.Time `json:"credentials,omitempty"`
}

func (t *tightenedSettings) empty() bool {
	return t == nil || len(t.Values) == 0 && len(t.Credentials) == 0
}

// settingKind is how the value of a setting is read and compared.
type settingKind int

const (
	kindText   settingKind = iota // a string, "" for none
	kindSwitch                    // true or false
	kindNumber                    // a whole number
	kindSize                      // a size as text, such as 1MiB
	kindList                      // a list of strings
	kindCommas                    // a list of strings in one string, by commas
	kindLines                     // a list of strings in one string, by lines
	kindHosts                     // remote.extraHosts
	kindSet                       // whether a text is set: a remote's upstream keys, whose text no entry carries
)

// settingRule is one setting: where it stands, how it reads, its value when the document leaves it out, and which change tightens it.
type settingRule struct {
	pointer  string
	kind     settingKind
	absent   any
	tightens func(before, after any) bool
	// mirror is set for a setting that takes effect on a mirror only: a change of it on another remote tightens nothing.
	mirror bool
	// closes is set for a setting whose looser restored value a closed repository does not take back, with whether the restored
	// repository is a mirror: where it answers false the replay closes nothing and says what it found in the entry's note (Q-REPO-8300).
	// nil closes always.
	closes func(mirror bool, restored, journaled any) bool
	// reported is that note, set beside closes: the repository and the journaled list go in.
	reported string
	// emptyIsAbsent is set for a list whose empty value is the list left out, so both read as absent.
	emptyIsAbsent bool
}

const (
	pointerMode       = "/remote/mode"
	pointerExtraHosts = "/remote/extraHosts"
	// noBound is the value of a bound that is not set.
	noBound = int64(-1)
)

// settingRules are the settings of the part settingsTightened. Every other setting is named with its reason in the test
// TestR_REPO_061_EverySettingIsJournaledOrNamedAsNot, which fails for a setting that is in neither list.
func settingRules() []settingRule {
	rules := []settingRule{
		{pointer: "/remote/url", kind: kindText, tightens: replaced},
		{pointer: pointerExtraHosts, kind: kindHosts, tightens: hostsLost},
		{pointer: "/remote/authMode", kind: kindText, absent: AuthNone, tightens: sentCredentialChanged},
		{pointer: "/remote/username", kind: kindText, tightens: replaced},
		{pointer: "/remote/clientCertificate", kind: kindText, tightens: replaced},
		{pointer: "/remote/forwardAuthOnRedirect", kind: kindSwitch, absent: false, tightens: switchedOff},
		{pointer: "/remote/outboundProxy/mode", kind: kindText, absent: ProxyDefault, tightens: replaced},
		{pointer: "/remote/outboundProxy/name", kind: kindText, tightens: replaced},
		{pointer: "/remote/sourceNetwork", kind: kindText, tightens: changed},
		{pointer: "/remote/privateAddresses", kind: kindSwitch, absent: false, tightens: switchedOff},
		{
			pointer: "/remote/integrity/checksumPolicy", kind: kindText, absent: ChecksumVerifyIfAvailable,
			tightens: raised(ChecksumIgnore, ChecksumPassThrough, ChecksumVerifyIfAvailable, ChecksumRequire),
		},
		{pointer: "/remote/integrity/blockUnexpectedContentTypes", kind: kindSwitch, absent: true, tightens: switchedOn},
		{pointer: "/remote/integrity/allowedContentTypes", kind: kindList, tightens: entryLost},
		{pointer: "/remote/availability/mode", kind: kindText, absent: AvailabilityOnline, tightens: raised(AvailabilityOnline, AvailabilityOffline)},
		{pointer: "/remote/limits/maxArtifactBytes", kind: kindNumber, absent: noBound, tightens: boundLowered(noBound)},
		{pointer: "/remote/limits/maxMetadataBytes", kind: kindNumber, absent: noBound, tightens: boundLowered(noBound)},
		{pointer: pointerMode, kind: kindText, absent: ModePullThrough, tightens: raised(ModeMirror, ModePullThrough)},
		{pointer: "/remote/mirror/paused", kind: kindSwitch, absent: false, tightens: switchedOn, mirror: true},
		{pointer: "/remote/mirror/include", kind: kindList, tightens: scopeNarrowed, mirror: true},
		{pointer: "/remote/mirror/maxVersionsPerPackage", kind: kindNumber, absent: int64(0), tightens: boundLowered(0), mirror: true},
		{pointer: "/remote/mirror/includePrereleases", kind: kindSwitch, absent: true, tightens: switchedOff, mirror: true},
		{pointer: "/remote/mirror/maxBytes", kind: kindNumber, absent: noBound, tightens: boundLowered(noBound), mirror: true},
		{pointer: "/remote/sources/ssh/knownHosts", kind: kindLines, tightens: entryLost},
		{pointer: "/remote/sources/ssh/allowedRepositories", kind: kindList, tightens: allowListNarrowed},
		{pointer: "/remote/sources/s3/accessKeyId", kind: kindText, tightens: replaced},
		{pointer: "/remote/sources/s3/allowedBuckets", kind: kindList, tightens: allowListNarrowed},
		{pointer: "/remote/sources/gcs/allowedBuckets", kind: kindList, tightens: allowListNarrowed},
		{pointer: "/storage/" + storageMaxUploadSize, kind: kindNumber, absent: noBound, tightens: boundLowered(noBound)},
	}
	return append(rules, formatSettingRules()...)
}

// formatSettingRules are the settings of the formats' members.
func formatSettingRules() []settingRule {
	return []settingRule{
		{pointer: "/npm/latestGuard", kind: kindSwitch, absent: true, tightens: switchedOn},
		{pointer: "/npm/serveRemovedVersions", kind: kindSwitch, absent: true, tightens: switchedOff},
		// Without a mode the installation decides (R-VULN-017), so only a stored forward is known to have been wider.
		{pointer: "/npm/audit/mode", kind: kindText, tightens: awayFrom("forward")},
		{pointer: "/npm/audit/providerURL", kind: kindText, tightens: replaced},
		{pointer: "/npm/audit/maxBodySize", kind: kindSize, absent: int64(1 << 20), tightens: boundLowered(noBound)},
		{pointer: "/nuget/forwardSearch", kind: kindSwitch, absent: true, tightens: switchedOff},
		{pointer: "/nuget/vulnerabilityInfo", kind: kindText, tightens: awayFrom("upstream")},
		{pointer: "/nuget/deleteMode", kind: kindText, absent: "unlist", tightens: changed},
		{pointer: "/nuget/symbolServerUrl", kind: kindText, tightens: replaced},
		{pointer: "/ansible/authUrl", kind: kindText, tightens: replaced},
		{pointer: "/ansible/clientId", kind: kindText, tightens: replaced},
		{pointer: "/maven/versionPolicy", kind: kindText, absent: "releasesAndSnapshots", tightens: notTo("releasesAndSnapshots")},
		{pointer: "/go/checksumDatabase", kind: kindText, tightens: setAnew},
		{pointer: "/go/privatePaths", kind: kindCommas, tightens: entryLost},
		{pointer: "/hex/upstreamRepositoryName", kind: kindText, absent: "hexpm", tightens: changed},
		{pointer: "/deb/upstreamKeys", kind: kindSet, absent: false, tightens: switchedOn},
		{pointer: "/deb/acceptExpiredKeys", kind: kindSwitch, absent: false, tightens: switchedOff},
		{pointer: "/deb/acceptExpiredReleases", kind: kindSwitch, absent: false, tightens: switchedOff},
		{pointer: "/deb/mirror/suites", kind: kindList, tightens: entryLost, mirror: true},
		{pointer: "/deb/mirror/components", kind: kindList, absent: []string{"main"}, tightens: entryLost, mirror: true},
		{pointer: "/deb/mirror/architectures", kind: kindList, absent: []string{"amd64"}, tightens: entryLost, mirror: true},
		{pointer: "/deb/mirror/translations", kind: kindList, absent: []string{"en"}, tightens: entryLost, mirror: true},
		{pointer: "/deb/mirror/sources", kind: kindSwitch, absent: false, tightens: switchedOff, mirror: true},
		{pointer: "/rpm/upstreamKeys", kind: kindSet, absent: false, tightens: switchedOn},
		{pointer: "/rpm/acceptExpiredKeys", kind: kindSwitch, absent: false, tightens: switchedOff},
		// A repository matched against no advisories, or another distribution's, holds back less (R-RPM-027).
		{pointer: "/rpm/distribution", kind: kindText, tightens: setAnew},
		{
			pointer: "/apk/" + apkDirectories, kind: kindList, absent: []string{"latest-stable/main/x86_64", "latest-stable/community/x86_64"},
			emptyIsAbsent: true, tightens: entriesDiffer, closes: mirrorKeepsMore, reported: directoriesReported,
		},
		{pointer: "/apk/mirror/directories", kind: kindList, tightens: keptDirectoriesNarrowed, mirror: true},
		{pointer: "/oci/mirror/tags", kind: kindList, absent: []string{"latest"}, tightens: entryLost, mirror: true},
		{pointer: "/oci/mirror/excludeTags", kind: kindList, tightens: entryGained, mirror: true},
		{pointer: "/vsx/upstreamKeys", kind: kindSet, absent: false, tightens: switchedOn},
		{pointer: "/vsx/minimumReleaseAge", kind: kindNumber, absent: int64(7), tightens: numberRaised},
		{pointer: "/vsx/minimumReleaseAgeExceptions", kind: kindList, tightens: entryLost},
	}
}

// The changes that tighten a setting. Each gets two values of the setting's kind.

func changed(before, after any) bool { return !reflect.DeepEqual(before, after) }

// replaced: a value that was set is another one, or none: what the restore brings back is no longer the administrator's choice.
func replaced(before, after any) bool { return before != "" && before != after }

// setAnew: another value that is set; an emptied one checks less.
func setAnew(before, after any) bool { return after != "" && before != after }

func awayFrom(wide string) func(before, after any) bool {
	return func(before, after any) bool { return before == wide && after != wide }
}

// notTo: any change but the one to the widest value.
func notTo(wide string) func(before, after any) bool {
	return func(before, after any) bool { return after != wide && before != after }
}

// sentCredentialChanged: remote.authMode of a remote that sent a credential is another one.
func sentCredentialChanged(before, after any) bool { return before != AuthNone && before != after }

func switchedOn(before, after any) bool  { return before == false && after == true }
func switchedOff(before, after any) bool { return before == true && after == false }

// raised: the value moves up the order given, from the loosest to the strictest. A value outside it counts as the loosest.
func raised(order ...string) func(before, after any) bool {
	rank := func(v any) int {
		s, _ := v.(string)
		return slices.Index(order, s)
	}
	return func(before, after any) bool { return rank(after) > rank(before) }
}

func numberRaised(before, after any) bool { return toInt(after) > toInt(before) }

// boundLowered: an upper bound that is lower, or set where there was none; none is the value that stands for no bound.
func boundLowered(none int64) func(before, after any) bool {
	return func(before, after any) bool {
		b, a := toInt(before), toInt(after)
		return a != none && (b == none || a < b)
	}
}

func toInt(v any) int64 { n, _ := v.(int64); return n }

func toList(v any) []string { l, _ := v.([]string); return l }

func entryLost(before, after any) bool {
	return slices.ContainsFunc(toList(before), func(e string) bool { return !slices.Contains(toList(after), e) })
}

func entryGained(before, after any) bool { return entryLost(after, before) }

// entriesDiffer: a list that is journaled in either direction and mode. An apk remote's directories are what a name's first publish beside
// the remote is compared with (formats/alpine.md R-APK-019), and what a mirror without a list of its own stores its names from; whether a
// difference closes the remote is mirrorKeepsMore's.
func entriesDiffer(before, after any) bool {
	return entryLost(before, after) || entryGained(before, after)
}

// mirrorKeepsMore: a mirror whose restored list holds a directory the journaled one lacks would store its names from it again. It closes
// also where a list of the mirror's own bounds what it stores: a rule reads one setting.
func mirrorKeepsMore(mirror bool, restored, journaled any) bool {
	return mirror && entryLost(restored, journaled)
}

// directoriesReported is the note of an apk remote whose directories are others than the last journaled ones. A second replay compares the
// list an administrator set meanwhile, so the note says neither whose list the remote has nor that the entry's is the one to set.
const directoriesReported = "%s: its directories (apk.directories) are not the list the last journaled change set: %s. " +
	"Compare them with the directories the remote should name."

// keptDirectoriesNarrowed: the directories an apk mirror keeps whole. An empty list keeps none whole and stores the names of the include
// patterns from every directory, so naming the first narrows as a scope does; taking one out, the last too, keeps fewer whole.
func keptDirectoriesNarrowed(before, after any) bool {
	return scopeNarrowed(before, after) || entryLost(before, after)
}

// scopeNarrowed: a list whose emptiness means everything lost a pattern that no pattern of the new one covers.
func scopeNarrowed(before, after any) bool {
	b, a := toList(before), toList(after)
	if len(a) == 0 {
		return false
	}
	return len(b) == 0 || slices.ContainsFunc(b, func(p string) bool {
		return !slices.ContainsFunc(a, func(q string) bool { return patternCovers(q, p) })
	})
}

// allowListNarrowed: the list of what a credential may read admits less (source_lists.go).
func allowListNarrowed(before, after any) bool { return widened(toList(after), toList(before)) != "" }

// hostsLost: an extra host is gone, or receives the credential no more.
func hostsLost(before, after any) bool {
	b, _ := before.([]ExtraHost)
	a, _ := after.([]ExtraHost)
	return slices.ContainsFunc(b, func(h ExtraHost) bool {
		return !slices.ContainsFunc(a, func(o ExtraHost) bool {
			return o.Pattern == h.Pattern && (o.SendCredentials || !h.SendCredentials)
		})
	})
}

// read reads a value of the setting; none is the value of a setting left out, ok is false for one of another type.
func (r settingRule) read(raw json.RawMessage) (v any, ok bool) {
	if len(emptyToNil(raw)) == 0 {
		return r.none(), true
	}
	switch r.kind {
	case kindSwitch:
		return readAs[bool](raw)
	case kindNumber:
		return readAs[int64](raw)
	case kindList:
		v, ok := readAs[[]string](raw)
		if r.emptyIsAbsent && ok && len(toList(v)) == 0 {
			return r.none(), true
		}
		return v, ok
	case kindHosts:
		return readAs[[]ExtraHost](raw)
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return nil, false
	}
	s = strings.TrimSpace(s)
	switch r.kind {
	case kindSize:
		return sizeOf(s)
	case kindCommas:
		return splitList(s, ","), true
	case kindLines:
		return splitList(s, "\n"), true
	case kindSet:
		return s != "", true
	}
	if s == "" {
		return r.none(), true
	}
	return s, true
}

func (r settingRule) none() any {
	switch {
	case r.absent != nil:
		return r.absent
	case r.kind == kindText:
		return ""
	case r.kind == kindHosts:
		return []ExtraHost(nil)
	}
	return []string(nil)
}

func readAs[T any](raw json.RawMessage) (any, bool) {
	var v T
	err := json.Unmarshal(raw, &v)
	return v, err == nil
}

// sizeOf reads a size as npm.audit.maxBodySize writes it.
func sizeOf(s string) (any, bool) {
	for suffix, unit := range map[string]int64{"KiB": 1 << 10, "MiB": 1 << 20} {
		if digits, ok := strings.CutSuffix(s, suffix); ok {
			n, err := strconv.ParseInt(digits, 10, 32)
			return n * unit, err == nil && n > 0
		}
	}
	return nil, false
}

func splitList(s, sep string) []string {
	var out []string
	for e := range strings.SplitSeq(s, sep) {
		if e = strings.TrimSpace(e); e != "" {
			out = append(out, e)
		}
	}
	return out
}

// settingAt is the raw value at a pointer of a document's members, nil where a member on the way is missing.
func settingAt(members map[string]json.RawMessage, pointer string) json.RawMessage {
	path := strings.Split(strings.TrimPrefix(pointer, "/"), "/")
	for _, name := range path[:len(path)-1] {
		members = objectMembers(members[name])
	}
	return members[path[len(path)-1]]
}

// tightenings returns the settings that nd tightens against cur, each with nd's value, nil for none. Both are the members of a document.
func tightenings(cur, nd map[string]json.RawMessage) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for _, r := range settingRules() {
		after := settingAt(nd, r.pointer)
		if !r.tightened(cur, after) {
			continue
		}
		if r.kind == kindSet { // the keys' text stays out of the entry
			after = json.RawMessage(`"set"`)
		}
		if after = emptyToNil(after); after == nil {
			after = json.RawMessage("null")
		}
		out[r.pointer] = after
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// tightened reports whether the value after is stricter than the one members hold. A value that does not read cannot be compared and
// counts as stricter, the careful side.
func (r settingRule) tightened(members map[string]json.RawMessage, after json.RawMessage) bool {
	if r.mirror && !isMirror(members) {
		return false
	}
	before := settingAt(members, r.pointer)
	if len(before) > 0 && sameJSON(before, after) {
		return false
	}
	b, okB := r.read(before)
	a, okA := r.read(after)
	return !okA || !okB || r.tightens(b, a)
}

// isMirror reports whether the members are those of a mirror (remote.mode).
func isMirror(members map[string]json.RawMessage) bool {
	var mode string
	return json.Unmarshal(settingAt(members, pointerMode), &mode) == nil && mode == ModeMirror
}

// closesAt reports whether a replay closes the repository with the restored members, whose setting is looser than the journaled value
// after. A value that does not read closes it, the careful side.
func (r settingRule) closesAt(members map[string]json.RawMessage, after json.RawMessage) bool {
	if r.closes == nil {
		return true
	}
	b, okB := r.read(settingAt(members, r.pointer))
	a, okA := r.read(after)
	return !okA || !okB || r.closes(isMirror(members), b, a)
}

// maxReportedValue is how many characters of a journaled list a note holds.
const maxReportedValue = 512

// note is what the replay of an entry says of a setting it reports: the repository and the journaled list as it reads, in ASCII on one
// line whatever the entry holds.
func (r settingRule) note(repo string, after json.RawMessage) string {
	var list []string
	if json.Unmarshal(after, &list) != nil || len(list) == 0 { // a value that does not read closes the repository (closesAt)
		return fmt.Sprintf(r.reported, repo, "its default directories")
	}
	quoted := make([]string, len(list))
	for i, e := range list {
		quoted[i] = strconv.QuoteToASCII(e)
	}
	text := "[" + strings.Join(quoted, ",") + "]"
	if len(text) > maxReportedValue {
		text = text[:maxReportedValue] + "…"
	}
	return fmt.Sprintf(r.reported, repo, text)
}

// tightenedPart is the part of an update, nil when it tightens no setting. Both documents were read or written by the update, so their
// members always read.
func tightenedPart(cur, nd *Document) *tightenedSettings {
	before, _ := documentMembers(cur) //nolint:errcheck // see above
	after, _ := documentMembers(nd)   //nolint:errcheck // see above
	if v := tightenings(before, after); v != nil {
		return &tightenedSettings{Values: v}
	}
	return nil
}

// recorded is the part as the update of c records it, with the credentials it replaced or removed. What the binary's catalog or a declared
// account writes is no part of an entry: `quader migrate` writes it again before a replica serves the restored database (Q-REPO-61150).
func (t *tightenedSettings) recorded(c Caller, credentials map[string]time.Time) *tightenedSettings {
	if c.product.reason == ReasonCatalog || c.product.account != nil {
		return nil
	}
	if len(credentials) == 0 {
		return t
	}
	if t == nil {
		t = &tightenedSettings{}
	}
	t.Credentials = credentials
	return t
}
