package repository

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

func docOf(t *testing.T, class Class, format, members string) *Document {
	t.Helper()
	d := &Document{Class: class, Format: format}
	if err := json.Unmarshal([]byte("{"+members+"}"), d); err != nil {
		t.Fatalf("%s: %v", members, err)
	}
	return d
}

func partsOf(s *Service, cur, nd *Document) []string {
	r := Repository{ID: "9", Name: qname.Repo{Project: "web", Key: "r"}, Class: cur.Class, Format: cur.Format}
	return s.narrowing(r, cur, nd, nil, nil).parts()
}

// TestR_REPO_061_ATightenedSettingIsAPartOfTheEntry: a change of a setting that narrows how Quader reaches an upstream or what it takes
// from an upstream or a client writes the part settingsTightened; the change back, which widens, writes none.
func TestR_REPO_061_ATightenedSettingIsAPartOfTheEntry(t *testing.T) {
	s := &Service{cat: vulnCatalog()}
	for _, c := range []struct {
		name          string
		class         Class
		format        string
		before, after string
		// back is true where the change back tightens as well: another upstream is no wider and no narrower one.
		back bool
	}{
		{"another upstream", Remote, "npm", `"remote":{"url":"https://a.test/"}`, `"remote":{"url":"https://b.test/"}`, true},
		{"an extra host gone", Remote, "npm", `"remote":{"extraHosts":[{"pattern":"a.test"},{"pattern":"b.test"}]}`, `"remote":{"extraHosts":[{"pattern":"b.test"}]}`, false},
		{
			"an extra host without the credential", Remote, "npm", `"remote":{"extraHosts":[{"pattern":"a.test","sendCredentials":true}]}`,
			`"remote":{"extraHosts":[{"pattern":"a.test"}]}`, false,
		},
		{"no credential after a redirect", Remote, "npm", `"remote":{"forwardAuthOnRedirect":true}`, `"remote":{"forwardAuthOnRedirect":false}`, false},
		{"a stricter checksum policy", Remote, "generic", `"remote":{"integrity":{"checksumPolicy":"ignore"}}`, `"remote":{"integrity":{"checksumPolicy":"require"}}`, false},
		{
			"a content type less", Remote, "generic", `"remote":{"integrity":{"allowedContentTypes":["text/html","text/xml"]}}`,
			`"remote":{"integrity":{"allowedContentTypes":["text/xml"]}}`, false,
		},
		{
			"unexpected content types blocked", Remote, "generic", `"remote":{"integrity":{"blockUnexpectedContentTypes":false}}`,
			`"remote":{"integrity":{"blockUnexpectedContentTypes":true}}`, false,
		},
		{"offline", Remote, "npm", `"remote":{"availability":{"mode":"online"}}`, `"remote":{"availability":{"mode":"offline"}}`, false},
		{"a mirror paused", Remote, "npm", `"remote":{"mode":"mirror","mirror":{"paused":false}}`, `"remote":{"mode":"mirror","mirror":{"paused":true}}`, false},
		{"a mirror's scope", Remote, "npm", `"remote":{"mode":"mirror","mirror":{"include":[]}}`, `"remote":{"mode":"mirror","mirror":{"include":["@a/*"]}}`, false},
		{
			"a mirror with fewer versions", Remote, "npm", `"remote":{"mode":"mirror","mirror":{"maxVersionsPerPackage":0}}`,
			`"remote":{"mode":"mirror","mirror":{"maxVersionsPerPackage":3}}`, false,
		},
		{"no mirror any more", Remote, "npm", `"remote":{"mode":"mirror"}`, `"remote":{"mode":"pullThrough"}`, false},
		{"a smaller artifact", Remote, "npm", `"remote":{"limits":{"maxArtifactBytes":2000}}`, `"remote":{"limits":{"maxArtifactBytes":1000}}`, false},
		{"no private addresses", Remote, "generic", `"remote":{"privateAddresses":true}`, `"remote":{"privateAddresses":false}`, false},
		{"a smaller upload", Local, "npm", ``, `"storage":{"maxUploadSize":1000}`, false},
		{"npm: removed versions", Remote, "npm", ``, `"npm":{"serveRemovedVersions":false}`, false},
		{"npm: the guard of latest", Local, "npm", `"npm":{"latestGuard":false}`, ``, false},
		{"npm: audits answered here", Remote, "npm", `"npm":{"audit":{"mode":"forward"}}`, `"npm":{"audit":{"mode":"local"}}`, false},
		{
			"npm: another audit provider", Remote, "npm", `"npm":{"audit":{"mode":"forward","providerURL":"https://a.test/"}}`,
			`"npm":{"audit":{"mode":"forward","providerURL":"https://b.test/"}}`, true,
		},
		{"npm: a smaller audit", Remote, "npm", ``, `"npm":{"audit":{"maxBodySize":"4KiB"}}`, false},
		{"nuget: no forwarded search", Remote, "nuget", ``, `"nuget":{"forwardSearch":false}`, false},
		{"nuget: no upstream advisories", Remote, "nuget", `"nuget":{"vulnerabilityInfo":"upstream"}`, `"nuget":{"vulnerabilityInfo":"off"}`, false},
		{"nuget: another delete mode", Local, "nuget", `"nuget":{"deleteMode":"delete"}`, ``, true},
		{"deb: expired keys", Remote, "deb", `"deb":{"acceptExpiredKeys":true}`, `"deb":{"acceptExpiredKeys":false}`, false},
		{"vsx: a longer wait", Remote, "vsx", ``, `"vsx":{"minimumReleaseAge":30}`, false},
		{"maven: releases only", Local, "maven", ``, `"maven":{"versionPolicy":"releases"}`, false},
		{"go: a path is checked", Remote, "go", `"go":{"privatePaths":"a.test,b.test"}`, `"go":{"privatePaths":"b.test"}`, false},
		{"rpm: a distribution named", Local, "rpm", ``, `"rpm":{"distribution":"rocky"}`, false},
		{"rpm: another distribution", Remote, "rpm", `"rpm":{"distribution":"rocky"}`, `"rpm":{"distribution":"alma"}`, true},
		{"rpm: the first key", Remote, "rpm", ``, `"rpm":{"upstreamKeys":"a key"}`, false},
		{
			"apk: a directory more, on a remote that is no mirror", Remote, "apk", `"apk":{"directories":["v3.25/main/x86_64"]}`,
			`"apk":{"directories":["v3.25/main/x86_64","v3.25/community/x86_64"]}`, true,
		},
		{
			"apk: a directory less, on a mirror", Remote, "apk", `"remote":{"mode":"mirror"},"apk":{"directories":["a/x86_64","b/x86_64"]}`,
			`"remote":{"mode":"mirror"},"apk":{"directories":["a/x86_64"]}`, true,
		},
		{"apk: the first directory", Remote, "apk", ``, `"apk":{"directories":["x86_64"]}`, true},
		{
			"apk: a directory less of those a mirror keeps whole", Remote, "apk",
			`"remote":{"mode":"mirror"},"apk":{"mirror":{"directories":["a/x86_64","b/x86_64"]}}`,
			`"remote":{"mode":"mirror"},"apk":{"mirror":{"directories":["a/x86_64"]}}`, false,
		},
		{
			"apk: the first directory a mirror keeps whole", Remote, "apk", `"remote":{"mode":"mirror"},"apk":{"mirror":{"directories":[]}}`,
			`"remote":{"mode":"mirror"},"apk":{"mirror":{"directories":["a/x86_64"]}}`, true,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			cur, nd := docOf(t, c.class, c.format, c.before), docOf(t, c.class, c.format, c.after)
			if got := partsOf(s, cur, nd); !slices.Contains(got, "settingsTightened") {
				t.Errorf("parts %v, want settingsTightened", got)
			}
			if got := partsOf(s, nd, cur); slices.Contains(got, "settingsTightened") != c.back {
				t.Errorf("the change back: parts %v, want settingsTightened %v", got, c.back)
			}
			if got := partsOf(s, nd, nd); len(got) != 0 {
				t.Errorf("no change: parts %v", got)
			}
		})
	}
}

func pemOf(t *testing.T, pub any) string {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

func p256PEM(t *testing.T) string {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pemOf(t, &k.PublicKey)
}

func ed25519PEM(t *testing.T) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pemOf(t, pub)
}

// member is a format's key setting as the text of a document.
func keyMember(format, member string, keys ...string) string {
	raw, _ := json.Marshal(map[string]any{format: map[string]string{member: strings.Join(keys, "")}})
	return strings.TrimSuffix(strings.TrimPrefix(string(raw), "{"), "}")
}

// TestR_REPO_061_ARemovedUpstreamKeyIsAPartOfTheEntryInEveryFormat: a key taken out of a remote's upstream keys writes the part
// upstreamKeysRemoved in every format with such a list; a key added writes none.
func TestR_REPO_061_ARemovedUpstreamKeyIsAPartOfTheEntryInEveryFormat(t *testing.T) {
	s := &Service{cat: vulnCatalog()}
	for _, c := range []struct {
		format, member string
		key            func(*testing.T) string
	}{
		{"apk", "upstreamKeys", p256PEM}, {"vsx", "upstreamKeys", ed25519PEM}, {"hex", "upstreamRootKeys", p256PEM},
	} {
		t.Run(c.format, func(t *testing.T) {
			a, b, third := c.key(t), c.key(t), c.key(t)
			two := docOf(t, Remote, c.format, keyMember(c.format, c.member, a, b))
			one := docOf(t, Remote, c.format, keyMember(c.format, c.member, b))
			if got := partsOf(s, two, one); !slices.Contains(got, "upstreamKeysRemoved") {
				t.Errorf("a key taken out: parts %v, want upstreamKeysRemoved", got)
			}
			three := docOf(t, Remote, c.format, keyMember(c.format, c.member, a, b, third))
			if got := partsOf(s, two, three); len(got) != 0 {
				t.Errorf("a key added: parts %v, want none", got)
			}
		})
	}
}

// replayOf is the replay of an entry on a restored document, without a database: the parts under test need none here.
func replayOf(t *testing.T, class Class, format, members string) *replayer {
	t.Helper()
	d, set, ok := decodeStored([]byte("{" + members + "}"))
	if !ok {
		t.Fatalf("%s does not read", members)
	}
	return &replayer{id: 9, name: qname.Repo{Project: "web", Key: "r"}, subject: "web/r", class: class, format: format, doc: d, set: set, disabled: set.Disabled}
}

// TestR_REPO_061_ALooserRestoredSettingClosesTheRepository: the replay compares the restored value with the journaled one by the rule that
// wrote it. A restored value as strict or stricter leaves the entry in effect; a looser one disables the repository, but for a setting that
// closing would not take back: the directories of an Alpine remote close only a mirror that would keep one taken off since, and are
// reported in the entry's note otherwise (Q-REPO-8300), also beside a setting that closes it.
func TestR_REPO_061_ALooserRestoredSettingClosesTheRepository(t *testing.T) {
	entry := func(pointer, value string) *tightenedSettings {
		return &tightenedSettings{Values: map[string]json.RawMessage{pointer: json.RawMessage(value)}}
	}
	for _, c := range []struct {
		name, restored string
		part           *tightenedSettings
		closed, noted  bool
	}{
		{"online again", `"remote":{"availability":{"mode":"online"}}`, entry("/remote/availability/mode", `"offline"`), true, false},
		{"offline already", `"remote":{"availability":{"mode":"offline"}}`, entry("/remote/availability/mode", `"offline"`), false, false},
		{"a stricter policy", `"remote":{"integrity":{"checksumPolicy":"require"}}`, entry("/remote/integrity/checksumPolicy", `"verify-if-available"`), false, false},
		{"the old upstream", `"remote":{"url":"https://a.test/"}`, entry("/remote/url", `"https://b.test/"`), true, false},
		{"no bound", ``, entry("/storage/maxUploadSize", `1000`), true, false},
		{"a lower bound", `"storage":{"maxUploadSize":10}`, entry("/storage/maxUploadSize", `1000`), false, false},
		{"without its first key", `"vsx":{}`, entry("/vsx/upstreamKeys", `"set"`), true, false},
		{"with a key", `"vsx":{"upstreamKeys":"a key"}`, entry("/vsx/upstreamKeys", `"set"`), false, false},
		{"a pause of what is no mirror", `"remote":{"mode":"pullThrough"}`, entry("/remote/mirror/paused", `true`), false, false},
		{
			"apk in pull-through: the list before a directory was added", `"apk":{"directories":["a/x86_64"]}`,
			entry("/apk/directories", `["a/x86_64","b/x86_64"]`), false, true,
		},
		{
			"apk in pull-through: the list before a directory was taken off", `"apk":{"directories":["a/x86_64","b/x86_64"]}`,
			entry("/apk/directories", `["a/x86_64"]`), false, true,
		},
		{
			"apk, a mirror: the list before a directory was taken off",
			`"remote":{"mode":"mirror"},"apk":{"directories":["a/x86_64","b/x86_64"]}`,
			entry("/apk/directories", `["a/x86_64"]`), true, false,
		},
		{
			"apk, a mirror: the list before a directory was added", `"remote":{"mode":"mirror"},"apk":{"directories":["a/x86_64"]}`,
			entry("/apk/directories", `["a/x86_64","b/x86_64"]`), false, true,
		},
		{
			"apk, a mirror: no list, so the default directories, before the first was set", `"remote":{"mode":"mirror"},"apk":{}`,
			entry("/apk/directories", `["a/x86_64"]`), true, false,
		},
		{"apk in pull-through: no list before the first was set", `"apk":{}`, entry("/apk/directories", `["a/x86_64"]`), false, true},
		{
			"apk, a mirror: an emptied list is the default directories",
			`"remote":{"mode":"mirror"},"apk":{"directories":["latest-stable/community/x86_64","latest-stable/main/x86_64"]}`,
			entry("/apk/directories", `null`), false, false,
		},
		{
			"apk, a mirror: the list before a directory was taken off its own",
			`"remote":{"mode":"mirror"},"apk":{"mirror":{"directories":["a/x86_64","b/x86_64"]}}`,
			entry("/apk/mirror/directories", `["a/x86_64"]`), true, false,
		},
		{
			"apk, a mirror: its own list before a directory was added", `"remote":{"mode":"mirror"},"apk":{"mirror":{"directories":["a/x86_64"]}}`,
			entry("/apk/mirror/directories", `["a/x86_64","b/x86_64"]`), false, false,
		},
		{
			"apk, a mirror: no list of its own, so every directory, before the first was named", `"remote":{"mode":"mirror"},"apk":{}`,
			entry("/apk/mirror/directories", `["a/x86_64"]`), true, false,
		},
		{
			"apk, a mirror: its own list before it was emptied", `"remote":{"mode":"mirror"},"apk":{"mirror":{"directories":["a/x86_64"]}}`,
			entry("/apk/mirror/directories", `[]`), true, false,
		},
		{
			"apk: the list beside the old upstream", `"remote":{"url":"https://a.test/"},"apk":{"directories":["a/x86_64"]}`,
			&tightenedSettings{Values: map[string]json.RawMessage{
				"/remote/url": json.RawMessage(`"https://b.test/"`), "/apk/directories": json.RawMessage(`["b/x86_64"]`),
			}}, true, true,
		},
		{
			"apk: the same directories in another order", `"apk":{"directories":["b/x86_64","a/x86_64"]}`,
			entry("/apk/directories", `["a/x86_64","b/x86_64"]`), false, false,
		},
		{"apk: a list that does not read", `"apk":{"directories":["a/x86_64"]}`, entry("/apk/directories", `"x"`), true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := replayOf(t, Remote, "vsx", c.restored)
			if err := r.settingsTightened(c.part); err != nil {
				t.Fatal(err)
			}
			if r.disabled != c.closed {
				t.Errorf("disabled %v, want %v", r.disabled, c.closed)
			}
			if !c.noted {
				if len(r.notes) != 0 {
					t.Errorf("notes %q, want none", r.notes)
				}
				return
			}
			if list := string(c.part.Values["/apk/directories"]); len(r.notes) != 1 || !strings.Contains(r.notes[0], "web/r") || !strings.Contains(r.notes[0], list) {
				t.Errorf("notes %q, want one that names web/r and %s", r.notes, list)
			}
		})
	}
}

// entryOf is an entry of repository.narrowed of the repository replayOf restores, at the n-th second.
func entryOf(n int, repositoryID, members string) journal.Object {
	return journal.Object{
		V: journal.Version, ID: fmt.Sprintf("00000000-0000-7000-8000-%012d", n), At: time.Unix(int64(n), 0).UTC(), Event: EventNarrowed,
		Entry: json.RawMessage(`{"repositoryId":"` + repositoryID + `",` + members + `}`),
	}
}

// rolledBack marks an entry whose transaction the replay rolls back after the survey took it: the database refuses a value of it, or its
// handler panics.
func rolledBack(o journal.Object) journal.Object { o.Warning = rolledBackNote; return o }

const rolledBackNote = "rolled back"

// dotted is the name rule of a format that refuses a name without a dot, as a module path's.
type dotted struct{}

func (dotted) Normalize(name string) (string, bool) { return name, strings.Contains(name, ".") }

func tightenedValues(values string) string { return `"settingsTightened":{"values":{` + values + `}}` }

// TestR_REPO_061_TheLastJournaledValueOfASettingDecides: every entry of a replay that names a setting of a repository compares the restored
// value with that of the last one, also where the replay rolls the last one back, and the result names the entry that set the value. What
// was tightened and then loosened closes the repository still, since no entry says that it was loosened. A later entry hides neither
// another setting, nor another repository, nor anything where the replay refuses it. Without a survey every value is compared.
func TestR_REPO_061_TheLastJournaledValueOfASettingDecides(t *testing.T) {
	url := func(to string) string { return tightenedValues(`"/remote/url":"https://` + to + `.test/"`) }
	const limit = `"/remote/limits/maxArtifactBytes":50`
	cat := vulnCatalog()
	cat.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "modules", Classes: []Class{Local, Remote, Virtual}, Layout: "modules", ProtocolBasePath: "/api/modules/{project}/{key}/",
		PatternSubject: SubjectName, PackageNames: true, PinsAndClaims: true,
	}, Names: dotted{}})
	for _, c := range []struct {
		name, restored string
		entries        []journal.Object
		closed         bool
	}{
		{"an address changed and changed back", `"remote":{"url":"https://a.test/"}`, []journal.Object{entryOf(1, "9", url("b")), entryOf(2, "9", url("a"))}, false},
		{"an address changed twice", `"remote":{"url":"https://a.test/"}`, []journal.Object{entryOf(1, "9", url("b")), entryOf(2, "9", url("c"))}, true},
		{"an address changed twice, the last entry rolled back", `"remote":{"url":"https://a.test/"}`, []journal.Object{entryOf(1, "9", url("b")), rolledBack(entryOf(2, "9", url("c")))}, true},
		{
			"a last entry whose pattern one kind of format takes", `"remote":{"url":"https://b.test/"}`,
			[]journal.Object{entryOf(1, "9", url("b")), entryOf(2, "9", url("c")+`,"excludeAdded":["a//b"]`)},
			true,
		},
		{"a limit lowered, then raised without an entry", `"remote":{"limits":{"maxArtifactBytes":100}}`, []journal.Object{entryOf(1, "9", tightenedValues(limit))}, true},
		{
			"a mirror paused, then resumed without an entry", `"remote":{"mode":"mirror"}`,
			[]journal.Object{entryOf(1, "9", tightenedValues(`"/remote/mirror/paused":true`))},
			true,
		},
		{"a user name emptied, then set again without an entry", `"remote":{"username":"a"}`, []journal.Object{entryOf(1, "9", tightenedValues(`"/remote/username":null`))}, true},
		{
			"another setting of the earlier entry", `"remote":{"url":"https://a.test/","limits":{"maxArtifactBytes":100}}`,
			[]journal.Object{entryOf(1, "9", tightenedValues(`"/remote/url":"https://b.test/",`+limit)), entryOf(2, "9", url("a"))},
			true,
		},
		{"a later entry of another repository", `"remote":{"url":"https://a.test/"}`, []journal.Object{entryOf(1, "9", url("b")), entryOf(2, "8", url("a"))}, true},
		{
			"a later entry that does not read", `"remote":{"url":"https://a.test/"}`,
			[]journal.Object{entryOf(1, "9", url("b")), entryOf(2, "9", tightenedValues(`"/remote/url":"https://a.test/","/remote/forwardAuthOnRedirect":"no"`))},
			true,
		},
		{
			"a later entry whose pattern is refused", `"remote":{"url":"https://a.test/"}`,
			[]journal.Object{entryOf(1, "9", url("b")), entryOf(2, "9", url("a")+`,"excludeAdded":["a//b"]`)},
			true,
		},
		{
			"a later entry whose pin rule is refused", `"remote":{"url":"https://a.test/"}`,
			[]journal.Object{entryOf(1, "9", url("b")), entryOf(2, "9", url("a")+`,"pinsAdded":[{"pattern":"a?","members":[]}]`)},
			true,
		},
		{
			"a later entry whose pin rule the format refuses", `"remote":{"url":"https://a.test/"}`,
			[]journal.Object{entryOf(1, "9", url("b")), entryOf(2, "9", url("a")+`,"pinsAdded":[{"pattern":"foo","members":[]}]`)},
			true,
		},
		{
			"differing copies of the last entry", `"remote":{"url":"https://a.test/"}`,
			[]journal.Object{entryOf(1, "9", url("b")), entryOf(2, "9", url("a")), entryOf(2, "9", url("c"))},
			true,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			replay := func(survey any) *replayer {
				r := replayOf(t, Remote, "modules", c.restored)
				r.cat, r.env.Survey = cat, survey
				r.info, r.known = cat.Lookup(r.format)
				for _, o := range c.entries {
					e, id, why := readNarrowed(o)
					if why != "" || id != r.id || r.checkPatterns(e) != "" || o.Warning == rolledBackNote {
						continue
					}
					r.o = o
					if err := r.settingsTightened(e.SettingsTightened); err != nil {
						t.Fatal(err)
					}
				}
				return r
			}
			if r := replay(surveySettings(c.entries)); r.disabled != c.closed {
				t.Errorf("disabled %v, want %v", r.disabled, c.closed)
			}
			if r := replay(nil); !r.disabled {
				t.Error("without a survey the repository stays open, want each value compared")
			}
		})
	}
	twice := []journal.Object{entryOf(1, "9", url("b")), entryOf(2, "9", url("c"))}
	for i, want := range []string{`"setBy":{"/remote/url":"` + twice[1].ID + `"}`, ""} {
		r := replayOf(t, Remote, "npm", `"remote":{"url":"https://a.test/"}`)
		r.o, r.env.Survey = twice[i], surveySettings(twice)
		e, _, _ := readNarrowed(r.o)
		if err := r.settingsTightened(e.SettingsTightened); err != nil {
			t.Fatal(err)
		}
		res := r.outcome([]string{partSettingsTightened})
		if detail := string(res.Detail); res.Outcome != journal.Suspended || !strings.Contains(detail, want) || want == "" && strings.Contains(detail, "setBy") {
			t.Errorf("entry %d: %s %s, want it suspended with %q", i+1, res.Outcome, detail, want)
		}
	}
}

// TestR_REPO_061_AReportedSettingIsTheEntrysNote: an entry of which a setting is reported and nothing else was done is skipped with the
// note, and the document is not written (Q-REPO-8300); beside a part that changed the repository the entry is applied, with the same
// note, and so is one whose repository a replaced credential of the same entry closes, or that was disabled before. The note holds the list
// as it reads, not the entry's text, in ASCII on one line, and a long one is cut. Of two journaled lists the last is reported.
func TestR_REPO_061_AReportedSettingIsTheEntrysNote(t *testing.T) {
	report := func(list string) *replayer {
		r := replayOf(t, Remote, "apk", `"apk":{"directories":["a/x86_64"]}`)
		if err := r.settingsTightened(&tightenedSettings{Values: map[string]json.RawMessage{"/apk/directories": json.RawMessage(list)}}); err != nil {
			t.Fatal(err)
		}
		if r.touched || len(r.notes) == 0 {
			t.Fatalf("the document is to be written: %v, notes %q; want a note alone", r.touched, r.notes)
		}
		return r
	}
	const list = `["a/x86_64","b/x86_64"]`
	for _, c := range []struct {
		name    string
		outcome journal.Outcome
		changed string
	}{{"alone", journal.Skipped, ""}, {"beside a part that applied", journal.Applied, partExcludeAdded}} {
		r := report(list)
		if c.changed != "" {
			r.applied(c.changed)
		}
		res, err := r.finish([]string{partSettingsTightened})
		if err != nil || r.touched || res.Outcome != c.outcome || !strings.HasPrefix(res.Note, "web/r: ") || !strings.Contains(res.Note, list) {
			t.Errorf("%s: %+v, %v, written %v; want %s with a note that names the list", c.name, res, err, r.touched, c.outcome)
		}
	}
	for raw, want := range map[string]string{
		"[\"a/x86_64\",\n\t\"b/x86_64\"]": list, "null": "its default directories", "[]": "its default directories", "[\"a\\nb\"]": `["a\nb"]`,
		"[\"a\u202eb\u009bc\"]": `["a\u202eb\u009bc"]`,
	} {
		if note := report(raw).notes[0]; !strings.Contains(note, " the last journaled change set: "+want+". ") || strings.ContainsAny(note, "\n\t\u202e\u009b") {
			t.Errorf("the note of %q is %q, want one line that names %s", raw, note, want)
		}
	}
	parts := []string{partSettingsTightened}
	r := replayOf(t, Remote, "apk", `"apk":{"directories":["a/x86_64"]}`)
	r.ctx, r.qs = t.Context(), q.New(oldPassword{})
	if err := r.settingsTightened(&tightenedSettings{
		Values:      map[string]json.RawMessage{"/apk/directories": json.RawMessage(list)},
		Credentials: map[string]time.Time{"password": time.UnixMicro(2)},
	}); err != nil {
		t.Fatal(err)
	}
	r.touched = false // the document is not written here: no database
	if res, err := r.finish(parts); err != nil || res.Outcome != journal.Suspended || !strings.Contains(res.Note, list) {
		t.Errorf("closed by a credential of the entry: %+v, %v, want suspended with the note", res, err)
	}
	r = replayOf(t, Remote, "apk", `"disabled":true,"apk":{"directories":["a/x86_64"]}`)
	if err := r.settingsTightened(&tightenedSettings{Values: map[string]json.RawMessage{"/apk/directories": json.RawMessage(list)}}); err != nil {
		t.Fatal(err)
	}
	if res, err := r.finish(parts); err != nil || !r.disabled || res.Outcome != journal.Skipped || !strings.Contains(res.Note, list) {
		t.Errorf("disabled before: %+v, %v, want skipped with the note", res, err)
	}
	lists := []journal.Object{
		entryOf(1, "9", tightenedValues(`"/apk/directories":["c/x86_64"]`)), entryOf(2, "9", tightenedValues(`"/apk/directories":`+list)),
	}
	r = replayOf(t, Remote, "apk", `"apk":{"directories":["a/x86_64"]}`)
	r.env.Survey = surveySettings(lists)
	var outcomes []journal.Outcome
	for _, r.o = range lists {
		e, _, _ := readNarrowed(r.o)
		if err := r.settingsTightened(e.SettingsTightened); err != nil {
			t.Fatal(err)
		}
		outcomes = append(outcomes, r.outcome(parts).Outcome)
	}
	if len(r.notes) != 1 || !strings.Contains(r.notes[0], list) || !slices.Equal(outcomes, []journal.Outcome{journal.AlreadyInEffect, journal.Skipped}) {
		t.Errorf("two lists: notes %q, outcomes %v; want the last list alone, and the entry before it already in effect", r.notes, outcomes)
	}
	long := `["` + strings.Repeat("a", 600) + `"]`
	if r := report(long); len(r.notes) != 1 || strings.Contains(r.notes[0], strings.Repeat("a", 513)) || !strings.Contains(r.notes[0], "…") {
		t.Errorf("notes %q, want the list cut", r.notes)
	}
}

// oldPassword answers the one query of settingsTightened with a password that was written at the first microsecond.
type (
	oldPassword    struct{ q.DBTX }
	oldPasswordRow struct {
		pgx.Rows
		read bool
	}
)

func (oldPassword) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return &oldPasswordRow{}, nil
}

func (r *oldPasswordRow) Next() bool { first := !r.read; r.read = true; return first }

func (r *oldPasswordRow) Scan(dest ...any) error {
	*dest[0].(*string), *dest[1].(*int64) = "password", 1
	return nil
}

func (*oldPasswordRow) Err() error { return nil }
func (*oldPasswordRow) Close()     {}

// statements keeps the arguments of every statement it runs.
type statements struct {
	q.DBTX
	args [][]any
}

func (s *statements) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	s.args = append(s.args, args)
	return pgconn.CommandTag{}, nil
}

// TestR_REPO_061_AReplayTakesTheRemovedKeysOutAndClosesARemoteLeftWeaker: the replay of upstreamKeysRemoved keeps the other keys,
// disables a remote that would verify its upstream less strictly without the removed ones, and has the signatures the remote attaches
// checked again where their check reads the keys (R-SIG-006).
func TestR_REPO_061_AReplayTakesTheRemovedKeysOutAndClosesARemoteLeftWeaker(t *testing.T) {
	ed := []string{ed25519PEM(t), ed25519PEM(t)}
	ec := []string{p256PEM(t), p256PEM(t), p256PEM(t)}
	idsOf := func(format, members string) []string {
		return upstreamKeyIDs(docOf(t, Remote, format, members))
	}
	for _, c := range []struct {
		name, format, member string
		keys                 []string
		remove               int
		closed               bool
		rechecks             [][]any // whether no key is left and the repository, per statement
	}{
		{"one of two", "vsx", "upstreamKeys", ed, 1, false, [][]any{{false, int64(9)}}},
		{"the last one", "vsx", "upstreamKeys", ed[:1], 1, true, [][]any{{true, int64(9)}}},
		{"apk", "apk", "upstreamKeys", ec, 2, false, [][]any{{false, int64(9)}}},
		{"hex keeps two root keys", "hex", "upstreamRootKeys", ec, 1, false, nil},
		{"hex would ask for one signature in place of two", "hex", "upstreamRootKeys", ec, 2, true, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			restored := keyMember(c.format, c.member, c.keys...)
			ids := idsOf(c.format, restored)
			if len(ids) != len(c.keys) || !allOf(ids, validKeyID) {
				t.Fatalf("the keys are named %v", ids)
			}
			r, db := replayOf(t, Remote, c.format, restored), &statements{}
			r.ctx, r.qs = t.Context(), q.New(db)
			if err := r.upstreamKeysRemoved(ids[:c.remove]); err != nil {
				t.Fatal(err)
			}
			raw, err := json.Marshal(r.doc)
			if err != nil {
				t.Fatal(err)
			}
			got := idsOf(c.format, strings.TrimSuffix(strings.TrimPrefix(string(raw), "{"), "}"))
			if !slices.Equal(got, ids[c.remove:]) || r.disabled != c.closed {
				t.Errorf("%d keys left, disabled %v; want %d and %v", len(got), r.disabled, len(ids)-c.remove, c.closed)
			}
			if !slices.Equal(r.changed, []string{partUpstreamKeysRemoved}) {
				t.Errorf("changed %v", r.changed)
			}
			if !reflect.DeepEqual(db.args, c.rechecks) {
				t.Errorf("rechecks asked with %v, want %v", db.args, c.rechecks)
			}
		})
	}
}

// notJournaled are the settings of a remote, of storage and of the formats that no part of repository.narrowed carries, each with the
// reason (Q-REPO-61150). A restore brings them back as they were.
func notJournaled() map[string]string {
	const (
		load     = "paces or times requests; what is reached and what is taken stay"
		ahead    = "chooses what is fetched before a client asks; a client's request fetches the same"
		shown    = "chooses how content is listed, named, merged or indexed"
		kept     = "chooses how long or how much is kept"
		separate = "a part or an event of its own"
		secret   = "a credential: the part names its field and the time, never a value"
	)
	out := map[string]string{}
	for reason, pointers := range map[string][]string{
		secret: {
			"/remote/password", "/remote/headers", "/remote/sources/ssh/privateKey", "/remote/sources/s3/secretAccessKey",
			"/remote/sources/gcs/serviceAccountKey",
		},
		separate: {
			"/remote/cacheFillAction", "/remote/delivery/mode", "/storage/downloadLinks", "/apk/upstreamKeys", "/hex/upstreamRootKeys",
			"/hex/upstreamPublicKey",
		},
		load: {
			"/remote/connectTimeoutMs", "/remote/readTimeoutMs", "/remote/limits/maxConcurrentFetches",
			"/remote/limits/maxUpstreamRequestsPerMinute", "/remote/availability/failureThreshold", "/remote/availability/circuitOpenSeconds",
			"/remote/mirror/intervalSeconds", "/remote/mirror/fullPassIntervalSeconds", "/remote/mirror/concurrency", "/remote/mirror/discovery",
			"/remote/syncs/intervalSeconds", "/npm/audit/timeout",
		},
		ahead: {
			"/remote/downloadOnProbe", "/remote/delivery/examineOnRequest", "/remote/syncs/paused", "/remote/syncs/maxBytes",
			"/ansible/fetchDocumentation", "/generic/followChanges", "/huggingface/downloadFiles", "/oci/platforms",
		},
		kept: {
			"/remote/cache/storeArtifacts", "/remote/cache/metadataTtlSeconds", "/remote/cache/metadataRefreshTimeoutSeconds",
			"/remote/cache/notFoundTtlSeconds", "/remote/cache/maxStaleSeconds", "/remote/cache/unusedRetentionHours",
			"/remote/delivery/examinedRetentionDays", "/storage/quota", "/maven/snapshotBuildSweep", "/maven/snapshotBuildRetentionDays",
			"/oci/untaggedManifestRetentionDays",
		},
		shown: {
			"/composer/securityAdvisories", "/deb/architectures", "/deb/compression", "/deb/origin", "/deb/label", "/deb/suites",
			"/deb/components", "/generic/moduleLayout", "/npm/latestStrategy", "/npm/distTagStrategy", "/npm/externalDependencies",
			"/rpm/depth", "/rpm/paths",
		},
	} {
		for _, p := range pointers {
			out[p] = reason
		}
	}
	return out
}

// TestR_REPO_061_EverySettingIsJournaledOrNamedAsNot: every member of remote and storage and every setting of a format's schema is a rule
// of settingRules or named with its reason, so a new setting is decided when it is added; no rule names a setting that is gone.
func TestR_REPO_061_EverySettingIsJournaledOrNamedAsNot(t *testing.T) {
	settings := map[string]bool{"/storage/" + storageMaxUploadSize: true, "/storage/" + storageQuota: true, "/storage/" + storageDownloadLinks: true}
	section, err := json.Marshal(RemoteSettings{Sources: &RemoteSources{}, OutboundProxy: OutboundProxy{Name: new(string)}})
	if err != nil {
		t.Fatal(err)
	}
	leaves(section, "/remote", settings)
	files, err := filepath.Glob("../formats/*/settings.schema.json")
	if err != nil || len(files) < 10 {
		t.Fatalf("%d settings schemas: %v", len(files), err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var s schemaNode
		if err := json.Unmarshal(raw, &s); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		s.leaves("/"+filepath.Base(filepath.Dir(f)), settings)
	}
	journaled := map[string]bool{}
	for _, r := range settingRules() {
		journaled[r.pointer] = true
	}
	named := notJournaled()
	for p := range settings {
		if _, ok := named[p]; ok == journaled[p] {
			t.Errorf("%s: a rule %v and a reason against one %v; it needs exactly one", p, journaled[p], ok)
		}
	}
	for p := range journaled {
		if !settings[p] {
			t.Errorf("the rule %s names no setting", p)
		}
	}
	for p, reason := range named {
		if !settings[p] {
			t.Errorf("%s is no setting (%s)", p, reason)
		}
	}
}

// leaves adds the pointers of an object's members that are no objects themselves.
func leaves(raw json.RawMessage, at string, out map[string]bool) {
	for k, v := range objectMembers(raw) {
		if m := objectMembers(v); m != nil {
			leaves(v, at+"/"+k, out)
			continue
		}
		out[at+"/"+k] = true
	}
}

type schemaNode struct {
	Properties map[string]schemaNode `json:"properties"`
}

func (s schemaNode) leaves(at string, out map[string]bool) {
	if len(s.Properties) == 0 {
		out[at] = true
		return
	}
	for k, p := range s.Properties {
		p.leaves(at+"/"+k, out)
	}
}

// TestR_REPO_061_AnEntryOfSettingsAndKeysIsReadStrictly: a setting no update journals, a value of another type and a key named by anything
// but its identifier make the entry malformed.
func TestR_REPO_061_AnEntryOfSettingsAndKeysIsReadStrictly(t *testing.T) {
	for entry, ok := range map[string]bool{
		`{"settingsTightened":{"values":{"/remote/availability/mode":"offline"}}}`:          true,
		`{"settingsTightened":{"credentials":{"/remote/password":"2026-12-28T10:00:00Z"}}}`: true,
		`{"settingsTightened":{"values":{"/remote/connectTimeoutMs":10}}}`:                  false,
		`{"settingsTightened":{"values":{"/remote/forwardAuthOnRedirect":"no"}}}`:           false,
		`{"upstreamKeysRemoved":["` + strings.Repeat("0a", 16) + `"]}`:                      true,
		`{"upstreamKeysRemoved":["` + strings.Repeat("0a", 17) + `"]}`:                      false,
		`{"upstreamKeysRemoved":["` + strings.Repeat("0A", 32) + `"]}`:                      false,
	} {
		var e narrowedEntry
		if err := json.Unmarshal([]byte(entry), &e); err != nil {
			t.Fatal(err)
		}
		if why := checkSettingsParts(e); (why == "") != ok {
			t.Errorf("%s: %q", entry, why)
		}
	}
}
