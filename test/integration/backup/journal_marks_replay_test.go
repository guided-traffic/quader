//go:build integration

package backup

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/audit"
	ansibledata "github.com/guided-traffic/quader/internal/formatdata/ansible"
	cargodata "github.com/guided-traffic/quader/internal/formatdata/cargo"
	composerdata "github.com/guided-traffic/quader/internal/formatdata/composer"
	helmdata "github.com/guided-traffic/quader/internal/formatdata/helm"
	hexdata "github.com/guided-traffic/quader/internal/formatdata/hex"
	pubdata "github.com/guided-traffic/quader/internal/formatdata/pub"
	pypidata "github.com/guided-traffic/quader/internal/formatdata/pypi"
	rubygemsdata "github.com/guided-traffic/quader/internal/formatdata/rubygems"
	ansiblerows "github.com/guided-traffic/quader/internal/formats/ansible/rows"
	cargoindex "github.com/guided-traffic/quader/internal/formats/cargo/index"
	cargorows "github.com/guided-traffic/quader/internal/formats/cargo/rows"
	composerrows "github.com/guided-traffic/quader/internal/formats/composer/rows"
	helmrows "github.com/guided-traffic/quader/internal/formats/helm/rows"
	hexrows "github.com/guided-traffic/quader/internal/formats/hex/rows"
	pubrows "github.com/guided-traffic/quader/internal/formats/pub/rows"
	pypirows "github.com/guided-traffic/quader/internal/formats/pypi/rows"
	gemindex "github.com/guided-traffic/quader/internal/formats/rubygems/index"
	gemrows "github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
)

// R-HA-054: the yanks, retirements, retractions, discontinuations and deprecations of the local repositories. An act runs through the data
// port that records it, its entry is read from the outbox, and the act and its event are taken back, which leaves what a backup taken
// before the act holds. The road from the outbox over the object store to the replay is the same for every event and is shown elsewhere
// in this package.

// marksEnv is an installation and one data port of each format that records an act.
type marksEnv struct {
	*jenv
	cargo    *cargodata.Store
	pypi     *pypidata.Store
	gems     *rubygemsdata.Store
	hex      *hexdata.Store
	pub      *pubdata.Store
	ansible  *ansibledata.Store
	composer *composerdata.Store
	helm     *helmdata.Store
}

func port[S any](t *testing.T) func(s S, err error) S {
	return func(s S, err error) S {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
}

func newMarksEnv(t *testing.T) *marksEnv {
	e := &marksEnv{jenv: newJEnv(t)}
	e.cargo = port[*cargodata.Store](t)(cargodata.New(cargodata.Options{DB: e.db, Recorder: e.rec}))
	e.pypi = port[*pypidata.Store](t)(pypidata.New(pypidata.Options{DB: e.db, Recorder: e.rec}))
	e.gems = port[*rubygemsdata.Store](t)(rubygemsdata.New(rubygemsdata.Options{DB: e.db, Recorder: e.rec}))
	e.hex = port[*hexdata.Store](t)(hexdata.New(hexdata.Options{DB: e.db, Recorder: e.rec}))
	e.pub = port[*pubdata.Store](t)(pubdata.New(pubdata.Options{DB: e.db, Recorder: e.rec}))
	e.ansible = port[*ansibledata.Store](t)(ansibledata.New(ansibledata.Options{DB: e.db, Recorder: e.rec}))
	e.composer = port[*composerdata.Store](t)(composerdata.New(composerdata.Options{DB: e.db, Recorder: e.rec}))
	e.helm = port[*helmdata.Store](t)(helmdata.New(helmdata.Options{DB: e.db, Recorder: e.rec}))
	return e
}

// at is the environment as the subtest t sees it (Q-ARCH-1327).
func (e *marksEnv) at(t *testing.T) *marksEnv {
	c := *e
	c.jenv = e.jenv.at(t)
	return &c
}

// version stores a version of a package of a local repository with the files at the paths, the first its lead, and returns the ids of the
// repository and of the version. The digest of a file is the SHA-256 of its path.
func (e *marksEnv) version(format, name, version string, paths ...string) (repo, id int64) {
	e.t.Helper()
	if e.stack.Number(`SELECT count(*) FROM repositories WHERE key = $1`, format) == 0 {
		e.stack.Repository(format, "local", format, "{}")
	}
	repo = e.stack.Number(`SELECT id FROM repositories WHERE key = $1`, format)
	e.stack.Exec(`INSERT INTO packages (repo_id, name, display_name) VALUES ($1, $2, $2) ON CONFLICT DO NOTHING`, repo, name)
	id = e.stack.Number(`INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease)
		SELECT id, $3, $3, convert_to($3, 'UTF8'), false FROM packages WHERE repo_id = $1 AND name = $2 RETURNING id`, repo, name, version)
	for _, p := range paths {
		e.stack.Exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size) VALUES (sha256(convert_to($1::text, 'UTF8')), decode(repeat('00', 20), 'hex'),
			decode(repeat('00', 16), 'hex'), decode(repeat('00', 64), 'hex'), 1)`, p)
		e.stack.Exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size, version_id)
			VALUES ($1, $2::text, '', 'file', sha256(convert_to($2::text, 'UTF8')), 1, $3)`, repo, p, id)
	}
	e.stack.Exec(`UPDATE package_versions SET lead_item_id = (SELECT min(i.id) FROM items i WHERE i.version_id = $1) WHERE id = $1`, id)
	return repo, id
}

// entryOf runs an act and returns the entry it wrote, "" when it wrote none, and leaves the database as the backup before the act holds
// it: back undoes the act, and neither its event nor back's is kept.
func (e *marksEnv) entryOf(act, back func(tx meta.Tx) (bool, error)) string {
	e.t.Helper()
	run := func(fn func(tx meta.Tx) (bool, error)) {
		e.t.Helper()
		if err := e.db.InTx(context.Background(), func(tx meta.Tx) error {
			changed, err := fn(tx)
			if err == nil && !changed {
				err = errors.New("the act changed nothing")
			}
			return err
		}); err != nil {
			e.t.Fatal(err)
		}
	}
	run(act)
	entry := e.stack.Text(`SELECT COALESCE((SELECT entry::text FROM revocation_outbox WHERE event = $1), '')`, audit.EventPackageMetadataChanged)
	run(back)
	e.stack.Exec(`DELETE FROM revocation_outbox`)
	e.stack.Exec(`DELETE FROM audit_event WHERE action = $1`, audit.EventPackageMetadataChanged)
	return entry
}

// apply replays one entry in a transaction of its own, as the replayer does.
func (e *marksEnv) apply(entry string) journal.Result {
	e.t.Helper()
	return e.applyAs(uuid.NewString(), time.Now(), entry)
}

// applyAs replays the entry of the event with the id and time.
func (e *marksEnv) applyAs(id string, at time.Time, entry string) journal.Result {
	e.t.Helper()
	res, err := e.tryAs(id, at, entry)
	if err != nil {
		e.t.Fatal(err)
	}
	return res
}

// tryAs is applyAs with the error that would end the replay.
func (e *marksEnv) tryAs(id string, at time.Time, entry string) (res journal.Result, err error) {
	e.t.Helper()
	h, ok := journal.HandlerFor(audit.EventPackageMetadataChanged)
	if !ok {
		e.t.Fatal("no handler")
	}
	o := journal.Object{V: journal.Version, ID: id, At: at.UTC(), Event: audit.EventPackageMetadataChanged, Entry: json.RawMessage(entry)}
	err = e.db.InTx(context.Background(), func(tx meta.Tx) (err error) {
		res, err = h.Apply(context.Background(), tx, journal.Env{Now: time.Now(), RestoredTo: time.Now().Add(-time.Hour)}, o)
		return err
	})
	return res, err
}

func (e *marksEnv) revision(repo int64, name string) int64 {
	return e.stack.Number(`SELECT rev_seq FROM packages WHERE repo_id = $1 AND name = $2`, repo, name)
}

// mark is one act of a format: set and clear are the acts, state reads what they change, as marked and as unmarked.
type mark struct {
	repo             int64
	pkg              string
	set, clear       func(tx meta.Tx) (bool, error)
	state            func() string
	marked, unmarked string
	// index reads what the two replayed acts did to an index beyond the rows, and indexed is what it must read; nil for a format without.
	index   func() string
	indexed string
}

// TestR_HA_054_AMarkSetAfterTheBackupIsRepeated: each act that marks a version or a package of a local repository, and its undoing,
// writes an entry, and the entry repeats the act on the database that does not hold it, with everything a client's index is made of and
// the package's revision; a second replay changes nothing.
func TestR_HA_054_AMarkSetAfterTheBackupIsRepeated(t *testing.T) {
	e := newMarksEnv(t)
	for name, seed := range map[string]func(e *marksEnv) mark{
		"a Cargo yank": cargoMark, "a PyPI yank": pypiMark, "a RubyGems yank of one platform": gemsMark, "a Hex retirement": hexMark,
		"a pub retraction": pubRetraction, "a pub discontinuation": pubDiscontinuation, "an Ansible deprecation": ansibleMark,
		"a Composer abandonment": composerMark, "a Helm deprecation": helmMark,
	} {
		t.Run(name, func(t *testing.T) {
			e := e.at(t)
			m := seed(e)
			if got := m.state(); got != m.unmarked {
				t.Fatalf("the seeded state is %s, want %s", got, m.unmarked)
			}
			for _, a := range []struct {
				name string
				act  func(tx meta.Tx) (bool, error)
				back func(tx meta.Tx) (bool, error)
				want string
			}{{"the act", m.set, m.clear, m.marked}, {"its undoing", m.clear, m.set, m.unmarked}} {
				entry := e.entryOf(a.act, a.back)
				if entry == "" {
					t.Fatalf("%s wrote no entry", a.name)
				}
				before := e.revision(m.repo, m.pkg)
				if res := e.apply(entry); res.Outcome != journal.Applied {
					t.Fatalf("%s: %+v, want applied; the entry is %s", a.name, res, entry)
				}
				if got := m.state(); got != a.want {
					t.Errorf("%s: the state is %s, want %s", a.name, got, a.want)
				}
				if got := e.revision(m.repo, m.pkg); got != before+1 {
					t.Errorf("%s: the package's revision went from %d to %d", a.name, before, got)
				}
				if res := e.apply(entry); res.Outcome != journal.AlreadyInEffect {
					t.Errorf("%s a second time: %+v, want already in effect", a.name, res)
				}
				if got := e.revision(m.repo, m.pkg); got != before+1 {
					t.Errorf("%s a second time moved the revision to %d", a.name, got)
				}
			}
			if m.index != nil {
				if got := m.index(); got != m.indexed {
					t.Errorf("the index: %s, want %s", got, m.indexed)
				}
			}
		})
	}
	t.Run("R-HA-054 an act the backup holds is not repeated", func(t *testing.T) {
		e := e.at(t)
		repo, _ := e.version("cargo", "held", "1.0.0", "crates/held/held-1.0.0.crate")
		e.crate(repo, "held")
		for _, yanked := range []bool{true, false} {
			if err := e.db.InTx(context.Background(), func(tx meta.Tx) error {
				_, err := e.yankCrate(tx, repo, "held", yanked, "")
				return err
			}); err != nil {
				t.Fatal(err)
			}
		}
		first := `FROM revocation_outbox WHERE event = 'package.metadata_changed' AND entry ->> 'change' = 'yank'`
		at, err := time.Parse(time.RFC3339Nano, e.stack.Text(`SELECT to_char(at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"') `+first))
		if err != nil {
			t.Fatal(err)
		}
		if res := e.applyAs(e.stack.Text(`SELECT id::text `+first), at, e.stack.Text(`SELECT entry::text `+first)); res.Outcome != journal.AlreadyInEffect {
			t.Errorf("the yank before the unyank: %+v, want already in effect", res)
		}
		if n := e.stack.Number(`SELECT count(*) FROM cargo_versions WHERE name = 'held' AND yanked`); n != 0 {
			t.Error("the replay repeated a yank that was undone before the backup")
		}
		e.stack.Exec(`DELETE FROM revocation_outbox`)
	})
	t.Run("R-HA-054 an entry older than an act the database holds is left", func(t *testing.T) {
		e := e.at(t)
		marksOlder(t, e)
	})
	t.Run("R-HA-054 a stored line that does not read leaves its version as it is", func(t *testing.T) {
		e := e.at(t)
		marksUnread(t, e)
	})
	t.Run("R-HA-054 an entry acts on what it names alone", func(t *testing.T) {
		e := e.at(t)
		marksRefused(t, e)
	})
}

// marksOlder replays entries of before an act the database holds, as a replay that runs while the installation serves, or runs again, does:
// what that act marked stays as it left it, and the entry still acts on another version and on the files the act did not take.
func marksOlder(t *testing.T, e *marksEnv) {
	run := func(act func(tx meta.Tx) (bool, error)) {
		t.Helper()
		if err := e.db.InTx(context.Background(), func(tx meta.Tx) error { _, err := act(tx); return err }); err != nil {
			t.Fatal(err)
		}
	}
	older := func(what, entry string, want journal.Outcome) {
		t.Helper()
		if res := e.applyAs(uuid.NewString(), time.Now().Add(-time.Minute), entry); res.Outcome != want {
			t.Errorf("%s: %+v, want %s", what, res, want)
		}
	}
	project := func(version string) (set, clear func(tx meta.Tx) (bool, error)) {
		repo, id := e.version("pypi", "later", version, "later/later-"+version+".tar.gz")
		act := func(yanked bool) func(tx meta.Tx) (bool, error) {
			return func(tx meta.Tx) (bool, error) {
				return e.pypi.SetYank(context.Background(), tx, pypirows.YankChange{
					RepoID: repo, VersionID: id, RepoKey: "it/pypi", Project: "later", Version: version, Yanked: yanked,
				})
			}
		}
		return act(true), act(false)
	}
	yank, unyank := project("1.0")
	yankOther, unyankOther := project("2.0")
	other := e.entryOf(yankOther, unyankOther)
	run(yank)
	e.stack.Exec(`DELETE FROM revocation_outbox`)
	undoing := e.entryOf(unyank, yank)
	run(unyank)
	run(yank)
	older("the undoing of a yank before the last one", undoing, journal.AlreadyInEffect)
	older("a yank of another version", other, journal.Applied)
	if got := e.stack.Text(`SELECT string_agg(v.version, ',' ORDER BY v.version) FROM pypi_yanks y JOIN package_versions v ON v.id = y.version_id
		JOIN packages p ON p.id = v.package_id WHERE p.name = 'later'`); got != "1.0,2.0" {
		t.Errorf("yanked are %s, want both versions", got)
	}

	e.stack.Exec(`DELETE FROM revocation_outbox`)
	repo := e.gem("Later", "later", "")
	gem := func(yanked bool, platform string, files ...string) func(tx meta.Tx) (bool, error) {
		return func(tx meta.Tx) (bool, error) {
			return e.gems.SetYank(context.Background(), tx, gemrows.YankChange{
				RepoID: repo, RepoKey: "it/rubygems", Fold: "later", Name: "Later", Version: "1.0.0", Files: files, Platform: platform, Yanked: yanked,
			})
		}
	}
	whole := e.entryOf(gem(true, "", "java", "ruby"), gem(false, "", "java", "ruby"))
	run(gem(true, "java", "java"))
	run(gem(false, "java", "java"))
	older("a yank of a version one of whose platforms was unyanked since", whole, journal.Applied)
	if got := e.stack.Text(`SELECT string_agg(platform, ',') FROM rubygems_files WHERE repo_id = $1 AND name_fold = 'later' AND yanked`, repo); got != "ruby" {
		t.Errorf("yanked platforms are %s, want ruby alone", got)
	}
	e.stack.Exec(`DELETE FROM revocation_outbox`)
	e.stack.Exec(`DELETE FROM audit_event WHERE action = $1`, audit.EventPackageMetadataChanged)
}

// marksUnread replays yanks of a crate and a gem whose stored index lines do not read: nothing is written and the replay goes on.
func marksUnread(t *testing.T, e *marksEnv) {
	crates, _ := e.version("cargo", "unread", "1.0.0", "crates/unread/unread-1.0.0.crate")
	e.crate(crates, "unread")
	crate := e.entryOf(func(tx meta.Tx) (bool, error) { return e.yankCrate(tx, crates, "unread", true, "") },
		func(tx meta.Tx) (bool, error) { return e.yankCrate(tx, crates, "unread", false, "") })
	e.stack.Exec(`UPDATE cargo_versions SET line = '{ '::bytea WHERE name_canon = 'unread'`)

	gems := e.gem("Unread", "unread", "")
	yankGem := func(yanked bool) func(tx meta.Tx) (bool, error) {
		return func(tx meta.Tx) (bool, error) {
			return e.gems.SetYank(context.Background(), tx, gemrows.YankChange{
				RepoID: gems, RepoKey: "it/rubygems", Fold: "unread", Name: "Unread", Version: "1.0.0", Files: []string{"java"}, Platform: "java", Yanked: yanked,
			})
		}
	}
	gem := e.entryOf(yankGem(true), yankGem(false))
	e.stack.Exec(`UPDATE rubygems_files SET info_line = ' ' WHERE name_fold = 'unread' AND platform = 'ruby'`)

	for what, entry := range map[string]string{"a crate": crate, "a gem": gem} {
		if res, err := e.tryAs(uuid.NewString(), time.Now(), entry); err != nil || res.Outcome != journal.SubjectUnknown {
			t.Errorf("%s: %+v, %v, want subject unknown", what, res, err)
		}
	}
	if n := e.stack.Number(`SELECT (SELECT count(*) FROM cargo_versions WHERE yanked AND name_canon = 'unread')
		+ (SELECT count(*) FROM rubygems_files WHERE yanked AND name_fold = 'unread')`); n != 0 {
		t.Errorf("%d rows were written", n)
	}
}

// marksRefused replays entries that name what the repository does not hold: another repository's format, other bytes, a version in the
// trash can, a package without a version.
func marksRefused(t *testing.T, e *marksEnv) {
	repo, id := e.version("cargo", "refused", "1.0.0", "crates/refused/refused-1.0.0.crate")
	e.crate(repo, "refused")
	yankIt := func(yanked bool) func(tx meta.Tx) (bool, error) {
		return func(tx meta.Tx) (bool, error) { return e.yankCrate(tx, repo, "refused", yanked, "") }
	}
	yank := e.entryOf(yankIt(true), yankIt(false))
	other, _ := e.version("pypi", "refused", "1.0.0", "refused/refused-1.0.0.tar.gz")
	composer, cid := e.version("composer", "acme/refused", "1.0.0.0", "acme/refused/1.0.0.zip")
	abandonIt := func(a *composerrows.Abandoned) func(tx meta.Tx) (bool, error) {
		return func(tx meta.Tx) (bool, error) {
			return e.composer.SetAbandoned(context.Background(), tx, composer, "it/composer", "acme/refused", a, "")
		}
	}
	abandon := e.entryOf(abandonIt(&composerrows.Abandoned{}), abandonIt(nil))
	edit := func(entry, member string, value any) string {
		m := map[string]any{}
		if err := json.Unmarshal([]byte(entry), &m); err != nil {
			t.Fatal(err)
		}
		m[member] = value
		b, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	refused := func(what, entry string) {
		t.Helper()
		if res := e.apply(entry); res.Outcome != journal.SubjectUnknown {
			t.Errorf("%s: %+v, want subject unknown", what, res)
		}
	}
	refused("a repository of another format", edit(yank, "repository", other))
	refused("a repository that is gone", edit(yank, "repository", 999999999))
	refused("other bytes", edit(yank, "files", []any{map[string]any{"sha256": strings.Repeat("0", 64)}}))
	refused("another version", edit(yank, "version", "2.0.0"))
	e.stack.Exec(`UPDATE items SET trashed_at = now() WHERE version_id = $1`, id)
	refused("a version whose file is in the trash can", yank)
	e.stack.Exec(`UPDATE package_versions SET trashed_at = now() WHERE id = $1`, id)
	refused("a version in the trash can", yank)
	e.stack.Exec(`UPDATE package_versions SET trashed_at = now() WHERE id = $1`, cid)
	refused("a package without a version", abandon)
	if n := e.stack.Number(`SELECT (SELECT count(*) FROM cargo_versions WHERE yanked AND name_canon = 'refused') + (SELECT count(*) FROM composer_abandoned)
		+ (SELECT count(*) FROM packages WHERE name LIKE '%refused' AND rev_seq <> 1)`); n != 0 {
		t.Errorf("a refused entry changed %d rows or revisions", n)
	}
}

func (e *marksEnv) crate(repo int64, name string) {
	e.stack.Exec(`INSERT INTO cargo_versions (repo_id, name_canon, name, version_canon, version, cksum, line, facts)
		VALUES ($1, $2, $2, '1.0.0', '1.0.0', decode(repeat('00', 32), 'hex'), convert_to($3::text, 'UTF8'), '{}')`, repo, name, crateLine(e.t, name, false))
}

func crateLine(t *testing.T, name string, yanked bool) string {
	t.Helper()
	b, err := cargoindex.Line{Name: name, Vers: "1.0.0", Deps: []cargoindex.LineDependency{}, Features: map[string][]string{}, Yanked: yanked}.Encode()
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (e *marksEnv) yankCrate(tx meta.Tx, repo int64, name string, yanked bool, reason string) (bool, error) {
	return e.cargo.SetYank(context.Background(), tx, cargorows.YankChange{
		RepoID: repo, RepoKey: "it/cargo", Canonical: name, Name: name, VersionCanon: "1.0.0", Version: "1.0.0", Yanked: yanked, Reason: reason,
		Line: []byte(crateLine(e.t, name, yanked)),
	})
}

func cargoMark(e *marksEnv) mark {
	repo, _ := e.version("cargo", "acme", "1.0.0", "crates/acme/acme-1.0.0.crate")
	e.crate(repo, "acme")
	act := func(yanked bool, reason string) func(tx meta.Tx) (bool, error) {
		return func(tx meta.Tx) (bool, error) { return e.yankCrate(tx, repo, "acme", yanked, reason) }
	}
	return mark{
		repo: repo, pkg: "acme", set: act(true, "broken"), clear: act(false, ""),
		state: func() string {
			return e.stack.Text(`SELECT concat(yanked, ' ', yank_reason, ' ', convert_from(line, 'UTF8')) FROM cargo_versions WHERE repo_id = $1 AND name = 'acme'`, repo)
		},
		marked: "t broken " + crateLine(e.t, "acme", true), unmarked: "f  " + crateLine(e.t, "acme", false),
	}
}

func pypiMark(e *marksEnv) mark {
	repo, id := e.version("pypi", "acme", "1.0", "acme/acme-1.0-py3-none-any.whl", "acme/acme-1.0.tar.gz")
	act := func(yanked bool, reason string) func(tx meta.Tx) (bool, error) {
		return func(tx meta.Tx) (bool, error) {
			return e.pypi.SetYank(context.Background(), tx, pypirows.YankChange{
				RepoID: repo, VersionID: id, RepoKey: "it/pypi", Project: "acme", Version: "1.0", Yanked: yanked, Reason: reason,
			})
		}
	}
	return mark{
		repo: repo, pkg: "acme", set: act(true, "broken"), clear: act(false, ""),
		state: func() string {
			return e.stack.Text(`SELECT COALESCE((SELECT 'yanked ' || reason FROM pypi_yanks WHERE version_id = $1), '-')`, id)
		},
		marked: "yanked broken", unmarked: "-",
	}
}

// gem stores version 1.0.0 of a gem with a pure file and one for java, and returns the repository.
func (e *marksEnv) gem(name, fold string, md5 string) int64 {
	e.t.Helper()
	repo, _ := e.version("rubygems", name, "1.0.0", "gems/"+name+"-1.0.0.gem", "gems/"+name+"-1.0.0-java.gem")
	sum := strings.Repeat("0", 64)
	e.stack.Exec(`INSERT INTO rubygems_gems (repo_id, name_fold, name, info_md5) VALUES ($1, $2, $3, $4)`, repo, fold, name, md5)
	for platform, suffix := range map[string]string{"ruby": "", "java": "-java"} {
		e.stack.Exec(`INSERT INTO rubygems_files (repo_id, name_fold, version, platform, sha256, size, prerelease, spec, info_line, published_at)
			VALUES ($1, $2, '1.0.0', $3, sha256(convert_to($4::text, 'UTF8')), 1, false, '{}', $5, now())`,
			repo, fold, platform, "gems/"+name+"-1.0.0"+suffix+".gem", "1.0.0"+suffix+" |checksum:"+sum)
	}
	return repo
}

// gemsMark yanks one of a version's two files. The state holds the MD5 of the info file the files that stay listed give; the index is the
// build of the virtual repository above, which waits once.
func gemsMark(e *marksEnv) mark {
	sum := strings.Repeat("0", 64)
	pure, java := "1.0.0 |checksum:"+sum, "1.0.0-java |checksum:"+sum
	both, one := gemindex.MD5([]byte("---\n"+pure+"\n"+java+"\n")), gemindex.MD5([]byte("---\n"+pure+"\n"))
	repo := e.gem("Acme", "acme", both)
	e.stack.Repository("rubygems-all", "virtual", "rubygems", "{}")
	e.stack.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id) SELECT id, 0, $1 FROM repositories WHERE key = 'rubygems-all'`, repo)
	act := func(yanked bool, reason string) func(tx meta.Tx) (bool, error) {
		return func(tx meta.Tx) (bool, error) {
			return e.gems.SetYank(context.Background(), tx, gemrows.YankChange{
				RepoID: repo, RepoKey: "it/rubygems", Fold: "acme", Name: "Acme", Version: "1.0.0", Files: []string{"java"}, Platform: "java", Yanked: yanked, Reason: reason,
			})
		}
	}
	return mark{
		repo: repo, pkg: "Acme", set: act(true, "broken"), clear: act(false, ""),
		state: func() string {
			return e.stack.Text(`SELECT concat((SELECT string_agg(concat(platform, ' ', yanked, ' ', yank_reason), ', ' ORDER BY platform) FROM rubygems_files WHERE repo_id = $1),
				' ', (SELECT info_md5 FROM rubygems_gems WHERE repo_id = $1))`, repo)
		},
		marked: "java t broken, ruby f  " + one, unmarked: "java f , ruby f  " + both,
		index: func() string {
			return e.stack.Text(`SELECT concat(count(*), ' ', max(state)) FROM job WHERE kind = 'rubygems-index' AND dedup_key = 'index:' || (SELECT id FROM repositories WHERE key = 'rubygems-all')`)
		},
		indexed: "1 queued",
	}
}

func hexMark(e *marksEnv) mark {
	repo, _ := e.version("hex", "acme", "1.0.0", "tarballs/acme-1.0.0.tar")
	e.stack.Exec(`INSERT INTO hex_releases (repo_id, name, version, precedence, item_id, inner_checksum, outer_checksum)
		SELECT $1, 'acme', '1.0.0', '\x01', id, blob_sha256, blob_sha256 FROM items WHERE repo_id = $1`, repo)
	act := func(r *hexrows.Retirement) func(tx meta.Tx) (bool, error) {
		return func(tx meta.Tx) (bool, error) {
			return true, e.hex.SetRetirement(context.Background(), tx, hexrows.RetireChange{RepoID: repo, RepoKey: "it/hex", Name: "acme", Version: "1.0.0", Retired: r})
		}
	}
	return mark{
		repo: repo, pkg: "acme", set: act(&hexrows.Retirement{Reason: 2, Message: "broken"}), clear: act(nil),
		state: func() string {
			return e.stack.Text(`SELECT concat(retired_reason, ' ', retired_msg) FROM hex_releases WHERE repo_id = $1`, repo)
		},
		marked: "2 broken", unmarked: " ",
	}
}

func (e *marksEnv) pubPackage(name string) int64 {
	repo, _ := e.version("pub", name, "1.0.0", "archives/"+name+"-1.0.0.tar.gz")
	e.stack.Exec(`INSERT INTO pub_packages (repo_id, name_fold, name) VALUES ($1, $2, $2)`, repo, name)
	e.stack.Exec(`INSERT INTO pub_versions (repo_id, name_fold, version_canon, version, sort_key, sha256, size, pubspec, published_at)
		VALUES ($1, $2, '1.0.0', '1.0.0', '\x01', decode(repeat('00', 32), 'hex'), 1, '{}', now())`, repo, name)
	return repo
}

func pubRetraction(e *marksEnv) mark {
	repo := e.pubPackage("acme")
	act := func(retracted bool, reason string) func(tx meta.Tx) (bool, error) {
		return func(tx meta.Tx) (bool, error) {
			return e.pub.SetRetracted(context.Background(), tx, pubrows.Retraction{
				RepoID: repo, RepoKey: "it/pub", Fold: "acme", Name: "acme", Version: "1.0.0", Canonical: "1.0.0", Retracted: retracted, Reason: reason,
			})
		}
	}
	return mark{
		repo: repo, pkg: "acme", set: act(true, "broken"), clear: act(false, ""),
		state: func() string {
			return e.stack.Text(`SELECT concat(retracted, ' ', retract_reason) FROM pub_versions WHERE repo_id = $1 AND name_fold = 'acme'`, repo)
		},
		marked: "t broken", unmarked: "f ",
	}
}

func pubDiscontinuation(e *marksEnv) mark {
	repo := e.pubPackage("ended")
	act := func(ended bool, by string) func(tx meta.Tx) (bool, error) {
		return func(tx meta.Tx) (bool, error) {
			return e.pub.SetDiscontinued(context.Background(), tx, pubrows.Discontinuation{
				RepoID: repo, RepoKey: "it/pub", Fold: "ended", Name: "ended", Discontinued: ended, ReplacedBy: by,
			})
		}
	}
	return mark{
		repo: repo, pkg: "ended", set: act(true, "acme_next"), clear: act(false, ""),
		state: func() string {
			return e.stack.Text(`SELECT concat(discontinued, ' ', replaced_by) FROM pub_packages WHERE repo_id = $1 AND name_fold = 'ended'`, repo)
		},
		marked: "t acme_next", unmarked: "f ",
	}
}

func ansibleMark(e *marksEnv) mark {
	repo, _ := e.version("ansible", "acme.tools", "1.0.0", "acme-tools-1.0.0.tar.gz")
	act := func(d *ansiblerows.CollectionDeprecation) func(tx meta.Tx) (bool, error) {
		return func(tx meta.Tx) (bool, error) {
			return e.ansible.SetCollectionDeprecation(context.Background(), tx, repo, "acme.tools", d, ansiblerows.Audit{RepoKey: "it/ansible"})
		}
	}
	return mark{
		repo: repo, pkg: "acme.tools", set: act(&ansiblerows.CollectionDeprecation{By: "someone", Message: "Use acme.kit."}), clear: act(nil),
		state: func() string {
			return e.stack.Text(`SELECT COALESCE((SELECT concat('deprecated ', message, ' ', deprecated_by) FROM ansible_collection_deprecations WHERE repo_id = $1), '-')`, repo)
		},
		marked: "deprecated Use acme.kit. ", unmarked: "-",
	}
}

func composerMark(e *marksEnv) mark {
	repo, _ := e.version("composer", "acme/lib", "1.0.0.0", "acme/lib/1.0.0.zip")
	act := func(a *composerrows.Abandoned) func(tx meta.Tx) (bool, error) {
		return func(tx meta.Tx) (bool, error) {
			return e.composer.SetAbandoned(context.Background(), tx, repo, "it/composer", "acme/lib", a, "")
		}
	}
	return mark{
		repo: repo, pkg: "acme/lib", set: act(&composerrows.Abandoned{Replacement: "acme/next", By: "someone"}), clear: act(nil),
		state: func() string {
			return e.stack.Text(`SELECT COALESCE((SELECT concat('abandoned ', replacement, ' ', abandoned_by) FROM composer_abandoned WHERE repo_id = $1), '-')`, repo)
		},
		marked: "abandoned acme/next ", unmarked: "-",
	}
}

// helmMark's index is the repository's index revision, under which a client's index is rendered: each replayed act raises it once.
func helmMark(e *marksEnv) mark {
	repo, _ := e.version("helm", "acme", "1.0.0", "acme-1.0.0.tgz")
	e.stack.Exec(`INSERT INTO helm_versions (repo_id, name, name_folded, version, display_version, sha256, size, chart)
		VALUES ($1, 'acme', 'acme', '1.0.0', '1.0.0', decode(repeat('00', 32), 'hex'), 1, '{"name": "acme"}')`, repo)
	act := func(deprecated bool) func(tx meta.Tx) (bool, error) {
		return func(tx meta.Tx) (bool, error) {
			return e.helm.SetDeprecation(context.Background(), tx, helmrows.DeprecationChange{
				RepoID: repo, RepoKey: "it/helm", Name: "acme", Version: "1.0.0", Display: "1.0.0", Deprecated: deprecated,
			})
		}
	}
	return mark{
		repo: repo, pkg: "acme", set: act(true), clear: act(false),
		state:  func() string { return e.stack.Text(`SELECT chart::text FROM helm_versions WHERE repo_id = $1`, repo) },
		marked: `{"name": "acme", "deprecated": true}`, unmarked: `{"name": "acme"}`,
		index: func() string {
			return e.stack.Text(`SELECT revision::text FROM helm_index_revisions WHERE repo_id = $1`, repo)
		},
		indexed: "2",
	}
}
