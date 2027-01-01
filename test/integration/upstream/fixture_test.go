//go:build integration

package upstream

import (
	"bytes"
	"context"
	"encoding/base64"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/api/v1/apitest"
	"github.com/guided-traffic/quader/internal/app"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/secrets"
	"github.com/guided-traffic/quader/internal/wellknown"
	"github.com/guided-traffic/quader/test/integration/stack"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The area's helpers. A test of another package of the feature writes its cases in files of its own with helpers of its own.

const items = "/api/v1/upstream-repositories"

// declared counts what the product declares in the project upstream for the formats this build registers (wellknown.Declared): the
// presets of every format and, with the system repositories, all of them. A new format's presets change both counts, no case.
func declared() (presets, all int) {
	d := wellknown.Declared(nil)
	for _, x := range d {
		if x.Kind == wellknown.KindPreset {
			presets++
		}
	}
	return presets, len(d)
}

// withTerms are the keys of the presets whose provider attaches terms (R-REPO-062), which Switch all on leaves off.
func withTerms() []string {
	var out []string
	for _, e := range catalog.Or(nil).List() {
		for _, p := range e.UpstreamPresets {
			if p.Terms != nil {
				out = append(out, p.ID)
			}
		}
	}
	return out
}

// oldReleases are the keys of the presets of a distribution's old releases (Q-DEB-105280), which Switch all on leaves off.
func oldReleases() []string {
	var out []string
	for _, e := range catalog.Or(nil).List() {
		for _, p := range e.UpstreamPresets {
			if wellknown.OldReleases(p.ID) {
				out = append(out, p.ID)
			}
		}
	}
	return out
}

// fixture is a migrated database whose project upstream the reconcile filled with the catalog of the binary, two web replicas on
// it, an administrator, an auditor and two plain users.
type fixture struct {
	t              *testing.T
	e              *stack.Env
	cl             *stack.Cluster
	admin, auditor stack.Person
	alice, bob     stack.Person
	// accounts are the accounts the replicas' configuration declares (R-REPO-077); set before start.
	accounts repository.ConfiguredAccounts
}

// at is the fixture as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (f *fixture) at(t *testing.T) *fixture {
	if f == nil {
		return nil
	}
	c := *f
	c.t = t
	c.e = f.e.For(t)
	c.cl = f.cl.For(t)
	return &c
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	e := stack.New(t)
	f := &fixture{t: t, e: e}
	f.admin = e.User("up-admin")
	e.Admin(f.admin)
	f.auditor = e.User("up-auditor")
	e.Exec("INSERT INTO authz_role_binding (role, principal_id) VALUES ('auditor', $1::uuid)", f.auditor.ID)
	f.alice, f.bob = e.User("alice"), e.User("bob")
	if err := reconcile(t, e, nil); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	return f
}

// start starts the two replicas; the reconcile of a test runs before. They seal an account's value with a key ring of the test.
func (f *fixture) start() {
	f.t.Helper()
	o := stack.Options{
		Validator: apitest.New(f.t, v1.EmbeddedYAML()), UpstreamAccounts: f.accounts,
		Remote: repository.RemoteDeps{Ring: testRing(f.t)},
	}
	f.cl = stack.NewCluster(f.e.NewReplica("web-a", o), f.e.NewReplica("web-b", o))
}

func (f *fixture) do(person stack.Person, method, path string, body any, hdr ...string) stack.Response {
	f.t.Helper()
	return f.cl.Do(person.Name, method, path, body, hdr...)
}

// reconcile runs `quader migrate up` with the reconcile of the project upstream against cat (nil: the catalog of the binary), as
// the command composes it; the error is the one the command would exit with.
func reconcile(t *testing.T, e *stack.Env, cat *catalog.Registry) error {
	t.Helper()
	return migrateWith(t, e, cat, nil)
}

// migrateWith is reconcile with repositories.upstream_accounts declared (R-REPO-077).
func migrateWith(t *testing.T, e *stack.Env, cat *catalog.Registry, accounts map[string]config.UpstreamAccount) error {
	t.Helper()
	return migrateLogged(t, e, cat, accounts, testenv.Quiet())
}

// migrateLogged is migrateWith whose reconcile logs what it wrote to log.
func migrateLogged(t *testing.T, e *stack.Env, cat *catalog.Registry, accounts map[string]config.UpstreamAccount, log *slog.Logger) error {
	t.Helper()
	cfg := &config.Config{Database: e.Cfg}
	cfg.Repositories.UpstreamAccounts = accounts
	cfg.Cluster = config.Cluster{EpochPollInterval: time.Second, EpochMaxStaleness: 20 * time.Second, ChangeRetention: time.Hour}
	cfg.Health.WatchdogTimeout = 30 * time.Second
	cfg.Audit = config.Audit{AsyncBuffer: 100, RetentionDays: 365}
	if cat == nil {
		cat = catalog.Default()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	_, err := postgres.Migrate(ctx, e.Cfg, postgres.MigrateOptions{
		Instance: "it-migrate", Version: "0.1.0", Log: testenv.Quiet(), AuditRetentionDays: &cfg.Audit.RetentionDays,
		Migrate:  config.Migrate{AdvisoryLockWait: 20 * time.Second, DDLLockTimeout: 2 * time.Second, DDLLockRetries: 3},
		Declared: app.UpstreamStep(cfg, cat, "it-migrate", log),
	})
	return err
}

// testRing is a key ring of one key in a file of the test.
func testRing(t *testing.T) *secrets.KeyRing {
	t.Helper()
	path := filepath.Join(t.TempDir(), "k1.key")
	if err := os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))), 0o600); err != nil {
		t.Fatal(err)
	}
	ring, err := secrets.Load(config.Secrets{EncryptionKeyFiles: []string{path}, ActiveKeyID: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	return ring
}

// catalogWith is a copy of the binary's catalog whose presets change edits.
func catalogWith(t *testing.T, change func(id catalog.ID, presets []catalog.UpstreamPreset) []catalog.UpstreamPreset) *catalog.Registry {
	t.Helper()
	r := catalog.NewRegistry()
	for _, e := range catalog.Default().List() {
		e.UpstreamPresets = change(e.ID, slices.Clone(e.UpstreamPresets))
		r.Register(e)
	}
	return r
}

// wantStatus asserts the status and the code of an answer; a 422 names the field code in errors[], the top-level code being
// validation_failed (R-API-009).
// wantTermsRequired holds r to the refusal of a write that lets a remote use an upstream whose provider's terms it does not confirm
// (R-REPO-062): 422 upstream_terms_required, a code of its own and not a field's.
func wantTermsRequired(t *testing.T, r stack.Response) {
	t.Helper()
	if r.Status != 422 || r.Code() != "upstream_terms_required" {
		t.Fatalf("answered %d %q, want 422 upstream_terms_required\n%s", r.Status, r.Code(), r.Body)
	}
}

func wantStatus(t *testing.T, r stack.Response, status int, code string) {
	t.Helper()
	if status == 422 && code != "" && code != "validation_failed" {
		if r.Status != 422 || r.Code() != "validation_failed" || !hasFieldCode(t, r, code) {
			t.Fatalf("answered %d %q, want 422 validation_failed with %q in errors[]\n%s", r.Status, r.Code(), code, r.Body)
		}
		return
	}
	if r.Status != status || (code != "" && r.Code() != code) {
		t.Fatalf("answered %d %q, want %d %q\n%s", r.Status, r.Code(), status, code, r.Body)
	}
}

func hasFieldCode(t *testing.T, r stack.Response, code string) bool {
	list, _ := r.JSON(t)["errors"].([]any)
	for _, e := range list {
		if testenv.FieldRule(e.(map[string]any)) == code {
			return true
		}
	}
	return false
}

// hasField reports whether errors[] holds the code at the pointer.
func hasField(t *testing.T, r stack.Response, pointer, code string) bool {
	t.Helper()
	list, _ := r.JSON(t)["errors"].([]any)
	for _, e := range list {
		m := e.(map[string]any)
		if m["pointer"] == pointer && testenv.FieldRule(m) == code {
			return true
		}
	}
	return false
}

// events counts the audit events of an action on a repository of the project upstream; detail reads a member of the newest one's
// details.
func (f *fixture) events(action, key string) int64 {
	return f.e.Number("SELECT count(*) FROM audit_event WHERE action = $1 AND repository = $2", action, "upstream/"+key)
}

func (f *fixture) detail(action, key, member string) string {
	return f.e.Text(`SELECT coalesce((SELECT details->>$3 FROM audit_event WHERE action = $1 AND repository = $2
	                 ORDER BY occurred_at DESC, id DESC LIMIT 1), '<none>')`, action, "upstream/"+key, member)
}

// config reads a member of the stored configuration of upstream/<key> by a JSON path.
func (f *fixture) config(key, path string) string {
	return f.e.Text(`SELECT coalesce(r.config #>> $2::text[], '<none>') FROM repositories r JOIN project p ON p.id = r.project_id
	                 WHERE p.key = 'upstream' AND r.key = $1`, key, path)
}

// delivery is the delivery mode of a repository of the project upstream with its rules in the order of their subjects.
func (f *fixture) delivery(key string) string {
	return f.config(key, "{remote,delivery,mode}") + "; " + f.e.Text(`SELECT coalesce(string_agg(d.kind || ' ' || coalesce(d.name, d.pattern) || ' ' || d.effect, ', '
	                   ORDER BY coalesce(d.name, d.pattern) COLLATE "C"), '') FROM remote_delivery_rules d WHERE d.repo_id = $1`, f.id(key))
}

// trivyScope says whether a repository of the project upstream delivers what scanner-trivy is for and nothing else: the mode onlyAllowed
// with the product's one rule "package aquasec/trivy-db allow" and no include pattern (R-REPO-070, remote-curation.md R-CUR-002).
func (f *fixture) trivyScope(key string) (string, bool) {
	got := f.delivery(key) + "; " + f.config(key, "{includePatterns}")
	// The stored row may keep an empty list; a remote's document reads back without it.
	return got, got == "onlyAllowed; package aquasec/trivy-db allow; <none>" || got == "onlyAllowed; package aquasec/trivy-db allow; []"
}

// jobRow is the one job of kind for upstream/<key>, every column its enqueue writes but the ID and the times: what the reconcile of
// quader migrate writes with the declared kind (R-ARCH-016, Q-ARCH-1392).
func (f *fixture) jobRow(kind, key string) string {
	return f.e.Text(`SELECT concat_ws(' | ', queue, priority, max_attempts, attempt, state, COALESCE(dedup_mode, '-'), COALESCE(dedup_key, '-'),
			args::text, COALESCE(target_kind, '-'), COALESCE(task, '-'), COALESCE(created_by::text, '-'), COALESCE(traceparent, '-'))
		  FROM job WHERE kind = $1 AND target_key = 'upstream/' || $2`, kind, key)
}

func (f *fixture) id(key string) int64 {
	return f.e.Number("SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = 'upstream' AND r.key = $1", key)
}

// listVirtual makes a virtual repository of the project web list upstream/<key>, straight in the member table (the guard AI006 admits
// a member of upstream); the member naming of the API is another package's.
func (f *fixture) listVirtual(project, virtual, format, key string) {
	f.t.Helper()
	f.e.RepoIn(project, virtual, "virtual", format)
	f.e.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
	          SELECT v.id, 0, m.id FROM repositories v JOIN project vp ON vp.id = v.project_id, repositories m JOIN project mp ON mp.id = m.project_id
	           WHERE vp.key = $1 AND v.key = $2 AND mp.key = 'upstream' AND m.key = $3`, project, virtual, key)
}

// within polls cond until it holds, for at most five seconds: a change reaches the other replica within the bound of the change log.
func within(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("the condition did not hold within 5 s")
		}
		time.Sleep(100 * time.Millisecond)
	}
}
