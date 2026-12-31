package formathost

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// probeFacts is the format of the read set tests: it compares names as written and its packages have no document, as Conda's.
var probeFacts = catalog.Facts{
	ID: "probe", Classes: []catalog.Class{catalog.Remote}, Layout: "probe", PatternSubject: catalog.SubjectName, PackageNames: true,
	NoPackageDocument: "a package of the format has no document",
}

type writtenNames struct{}

func (writtenNames) Normalize(n string) (string, bool) { return n, n != "" }

type readSetFormat struct{ portFormat }

func (readSetFormat) Descriptor() formats.Descriptor {
	return formats.Descriptor{Facts: probeFacts, ContractVersion: formats.ContractVersion, Names: writtenNames{}}
}

// readSetSource is the decision point's snapshot of the remotes it/key and it/second, whose names lib* the group dev reads by one policy,
// except *-dev.
type readSetSource struct{}

func (readSetSource) Snapshot(context.Context) (*authz.Snapshot, error) {
	return &authz.Snapshot{
		Started:  time.Now(),
		Projects: []q.AuthzBuildProjectsRow{{ID: "p1", Key: "it"}},
		Repositories: []q.AuthzBuildRepositoriesRow{
			{
				ID: 42, Key: "key", Class: "remote", Format: "probe", Config: []byte(`{}`), ProjectID: "p1", ProjectKey: "it",
				VisibilityArtifacts: "private", VisibilityWiki: "private",
			},
			{
				ID: 43, Key: "second", Class: "remote", Format: "probe", Config: []byte(`{}`), ProjectID: "p1", ProjectKey: "it",
				VisibilityArtifacts: "private", VisibilityWiki: "private",
			},
		},
		Policies:  []q.AuthzBuildPoliciesRow{{ID: "libs", Name: "libs", ResourceType: "repository"}},
		Selectors: []q.AuthzBuildSelectorsRow{{PolicyID: "libs", Kind: "key", RepositoryID: 42}, {PolicyID: "libs", Kind: "key", RepositoryID: 43}},
		Patterns: []q.AuthzBuildPatternsRow{
			{PolicyID: "libs", Dimension: "package", Mode: "include", Pattern: "lib*"},
			{PolicyID: "libs", Dimension: "package", Mode: "exclude", Pattern: "*-dev"},
		},
		Entries: []q.AuthzBuildEntriesRow{{PolicyID: "libs", PrincipalID: "g-dev", PrincipalKind: "group", PrincipalName: "dev", Actions: []string{"read"}}},
	}, nil
}

func (readSetSource) Epochs(context.Context) (authz.Label, error) { return authz.Label{}, nil }

type noChanges struct{}

func (noChanges) AddListener(cluster.Listener)           {}
func (noChanges) AreaState(string) (int64, time.Time)    { return 0, time.Time{} }
func (noChanges) FreshWithin(time.Duration) bool         { return true }
func (noChanges) Notify(meta.Tx, string, int, any) error { return nil }

// readSetKey is a fixed key of the read sets' fingerprints.
type readSetKey byte

func (k readSetKey) Active() (string, []byte) {
	return "test", bytes.Repeat([]byte{byte(k)}, ReadSetKeySize)
}

// readSetHost asks the host over a real decision point for the read set of a subject on it/key.
func readSetHost(t *testing.T) func(context.Context, authz.Subject) (formats.ReadSet, bool) {
	t.Helper()
	ask := readSetsUnder(t, readSetKey(1))
	return func(ctx context.Context, sub authz.Subject) (formats.ReadSet, bool) { return ask(ctx, sub, "key") }
}

// readSetsUnder is readSetHost under the keys, for a repository of the project it by its key.
func readSetsUnder(t *testing.T, keys ReadSetKeys) func(context.Context, authz.Subject, string) (formats.ReadSet, bool) {
	t.Helper()
	reg := catalog.NewRegistry()
	reg.Register(catalog.Entry{Facts: probeFacts, Names: writtenNames{}})
	e, err := authz.New(authz.Options{
		Source: readSetSource{}, Changes: noChanges{}, Formats: reg, Config: config.Authz{Cache: config.AuthzCache{MaxStaleness: 10 * time.Second}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	res, err := NewResolver(struct{ VirtualEngine }{}, e, func(id string) (formats.Format, bool) { return readSetFormat{}, id == "probe" }, keys)
	if err != nil {
		t.Fatal(err)
	}
	return func(ctx context.Context, sub authz.Subject, key string) (formats.ReadSet, bool) {
		rq := testRequest(formats.Metadata)
		rq.Repo.Name = qr(key)
		rq.Repo.Class, rq.Subject, rq.Index = formats.Remote, sub, e.Index()
		s, err := res.ReadScope(ctx, rq, []qname.Repo{rq.Repo.Name})
		if err != nil {
			t.Fatal(err)
		}
		return s.ReadSet(rq.Repo.Name)
	}
}

func devUser(id string) authz.Subject {
	return authz.Subject{Kind: principal.KindUser, ID: id, Name: id, Groups: []principal.GroupRef{{ID: "g-dev", Name: "dev"}}}
}

// TestR_ARCH_012_TheReadSetOfACallerIsAValue: two callers of the same grants have one fingerprint, a token scope that narrows the read
// has another, and the set reads what the decision point decides. A CI identity whose mapping grants the same packages has the users'
// fingerprint, one that grants others another. The product's own subject, whose rows are not compiled, has none.
func TestR_ARCH_012_TheReadSetOfACallerIsAValue(t *testing.T) {
	ask := readSetHost(t)
	set := func(sub authz.Subject) formats.ReadSet {
		t.Helper()
		s, ok := ask(t.Context(), sub)
		if !ok {
			t.Fatalf("%s has no read set", sub.ID)
		}
		return s
	}
	mia, tom, scoped := set(devUser("mia")), set(devUser("tom")), devUser("mia")
	scoped.Scope = &scope.Scope{Repositories: []scope.Grant{{
		Repositories: []string{"it/key"}, Packages: scope.Patterns{Include: []string{"libssl"}}, Actions: []string{"read"},
	}}}
	narrow := set(scoped)
	if mia.Fingerprint() != tom.Fingerprint() {
		t.Error("two users of one group have two fingerprints")
	}
	if narrow.Fingerprint() == mia.Fingerprint() {
		t.Error("a token of a narrower scope has its owner's fingerprint")
	}
	for name, want := range map[string][2]bool{
		"libssl": {true, true}, "libxml2": {true, false}, "libssl-dev": {}, "numpy": {}, "LIBSSL": {}, "": {},
	} {
		if got := [2]bool{mia.Reads(name), narrow.Reads(name)}; got != want {
			t.Errorf("%q: the user and the token read %v, want %v", name, got, want)
		}
	}
	job := func(pkgs claims.PatternSet) formats.ReadSet {
		return set(authz.Subject{Kind: principal.KindCI, ID: "ci", CI: &claims.Frozen{AuthzEpoch: 1, Contributions: []claims.FrozenMapping{{
			Ref:    "ci:gitlab/acme",
			Inline: []claims.InlineGrant{{Repositories: []string{"it/key"}, Packages: &pkgs, Actions: []claims.Action{claims.Read}}},
		}}}})
	}
	if same := job(claims.PatternSet{Include: []string{"lib*"}, Exclude: []string{"*-dev"}}); same.Fingerprint() != mia.Fingerprint() || !same.Reads("libssl") {
		t.Error("a CI identity of the same packages has another read set than the users of the group")
	}
	if ssl := job(claims.PatternSet{Include: []string{"libssl"}}); ssl.Fingerprint() == mia.Fingerprint() || ssl.Reads("libxml2") || !ssl.Reads("libssl") {
		t.Error("a CI identity of one package does not read that one alone")
	}
	if _, ok := ask(t.Context(), authz.Subject{Kind: principal.KindSystem}); ok {
		t.Error("a subject whose rows are not compiled has a read set")
	}
}

// writtenKey is the key of a test that looks for it.
type writtenKey []byte

func (k writtenKey) Active() (string, []byte) { return "test", k }

// TestR_ARCH_012_AReadSetNeverPrintsItsKey: no print of a read set, whose fingerprint is made with the installation's key, holds the key,
// as text, as numbers or in hexadecimal. Unit tier, one repository, milliseconds.
func TestR_ARCH_012_AReadSetNeverPrintsItsKey(t *testing.T) {
	key := writtenKey("the key of a read set, in letters")[:ReadSetKeySize]
	set, ok := readSetsUnder(t, key)(t.Context(), devUser("mia"), "key")
	if !ok {
		t.Fatal("no read set")
	}
	part := []byte(key[:4])
	forms := map[string]string{
		"text": string(part), "numbers": strings.Trim(fmt.Sprintf("%d", part), "[]"), "hexadecimal": hex.EncodeToString(part),
		"Go's hexadecimal": strings.TrimSuffix(strings.TrimPrefix(fmt.Sprintf("%#v", part), "[]byte{"), "}"),
	}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%x"} {
		text := fmt.Sprintf(verb, set)
		for name, form := range forms {
			if strings.Contains(text, form) {
				t.Errorf("%s prints the key as %s", verb, name)
			}
		}
	}
}

// TestR_ARCH_012_AReadSetsFingerprintIsKeyed: a fingerprint is a fixed function of the key, the repository and the decision, so every
// replica of one key ring makes the same one; another key or another repository of the same grants has another, the digest of the
// compiled rows is none, and a host without a key hands out no read set. Unit tier, two repositories and one policy, milliseconds.
func TestR_ARCH_012_AReadSetsFingerprintIsKeyed(t *testing.T) {
	of := func(keys ReadSetKeys, repo string) formats.ReadSet {
		t.Helper()
		s, ok := readSetsUnder(t, keys)(t.Context(), devUser("mia"), repo)
		if !ok {
			t.Fatalf("no read set of %s", repo)
		}
		return s
	}
	set := of(readSetKey(1), "key")
	const want = "9861850178b4077e19e044bbae095ab3ce6a0a04803b6ad7f13aec811da405b0"
	if got := set.Fingerprint(); got != want {
		t.Errorf("the fingerprint is %s, want %s", got, want)
	}
	rows := set.(readSet).filter.Fingerprint()
	for name, other := range map[string]string{
		"another key": of(readSetKey(2), "key").Fingerprint(), "another repository": of(readSetKey(1), "second").Fingerprint(),
		"the digest of the rows": hex.EncodeToString(rows[:]),
	} {
		if other == set.Fingerprint() {
			t.Errorf("%s has the same fingerprint", name)
		}
	}
	if second := of(readSetKey(1), "second").(readSet).filter.Fingerprint(); second != rows {
		t.Error("the two repositories are read by two filters: the case shows nothing of the repository")
	}
	if _, ok := readSetsUnder(t, nil)(t.Context(), devUser("mia"), "key"); ok {
		t.Error("a host without a key hands out a read set")
	}
}

// TestR_BAS_081_ReadSetsAreNotedAsTheRowsTheyStandFor: on a recognized Bastion request a name asked of a read set is noted as a row of
// the read scope, a hidden one makes a 404 mean less, and the fingerprint, which stands for every name, is a decision without a package.
func TestR_BAS_081_ReadSetsAreNotedAsTheRowsTheyStandFor(t *testing.T) {
	ask := readSetHost(t)
	for _, c := range []struct {
		name   string
		use    func(formats.ReadSet)
		pkg    string
		absent bool
	}{
		{"one name", func(s formats.ReadSet) { s.Reads("libssl") }, "libssl", true},
		{"a hidden name", func(s formats.ReadSet) { s.Reads("numpy") }, "numpy", false},
		{"two names", func(s formats.ReadSet) { s.Reads("libssl"); s.Reads("libxml2") }, "", true},
		{"the fingerprint", func(s formats.ReadSet) { _ = s.Fingerprint() }, "", true},
		{"the fingerprint and a name", func(s formats.ReadSet) { _ = s.Fingerprint(); s.Reads("libssl") }, "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, rec := bastionmain.WithAbsence(t.Context())
			bastionmain.NoteMissing(ctx)
			s, ok := ask(ctx, devUser("mia"))
			if !ok {
				t.Fatal("no read set")
			}
			c.use(s)
			if got := rec.Package(); got != c.pkg {
				t.Errorf("package %q, want %q", got, c.pkg)
			}
			if got := rec.Absent(); got != c.absent {
				t.Errorf("absent %v, want %v", got, c.absent)
			}
		})
	}
}

// TestR_ARCH_012_AFormatsMarksAreSealedWithTheKeyOfTheReadSets: the marks a format makes of its own are sealed under the installation's key: one
// text under one key is one written-down value, another text or key another, and without a key nothing is sealed.
func TestR_ARCH_012_AFormatsMarksAreSealedWithTheKeyOfTheReadSets(t *testing.T) {
	seal := func(keys ReadSetKeys, text string) (string, bool) {
		t.Helper()
		res, err := NewResolver(struct{ VirtualEngine }{}, rowScoper{}, nil, keys)
		if err != nil {
			t.Fatal(err)
		}
		s, err := res.ReadScope(t.Context(), testRequest(formats.Metadata), nil)
		if err != nil {
			t.Fatal(err)
		}
		return s.Seal(text)
	}
	const want = "03ff92562094df8671da319a49f9f09d6283e38931079692acb99301a5f92dbb"
	got, ok := seal(readSetKey(1), "marks")
	if !ok || got != want {
		t.Errorf("the seal is %q, %v; want %q", got, ok, want)
	}
	if plain := sha256.Sum256([]byte("marks")); got == hex.EncodeToString(plain[:]) {
		t.Error("the seal is the text's plain digest")
	}
	if other, _ := seal(readSetKey(2), "marks"); other == got {
		t.Error("another key makes the same seal")
	}
	if other, _ := seal(readSetKey(1), "other marks"); other == got {
		t.Error("another text has the same seal")
	}
	if s, ok := seal(nil, "marks"); ok || s != "" {
		t.Errorf("a host without the key sealed %q", s)
	}
}
