//go:build integration

package ollamalocal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	ollamadata "github.com/guided-traffic/quader/internal/formatdata/ollama"
	ollamafmt "github.com/guided-traffic/quader/internal/formats/ollama"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/ollamaclient"
)

// captured records the events the data port writes outside a request.
type captured struct{ got []audit.Event }

func (c *captured) RecordTx(_ context.Context, _ meta.Tx, ev audit.Event) error {
	c.got = append(c.got, ev)
	return nil
}
func (c *captured) Record(context.Context, audit.Event) {}

// port is the data port as the administrator's command opens it (admin_ollama.go), and the database the replayer writes in.
type port struct {
	db     *postgres.DB
	store  *ollamadata.Store
	events *captured
}

func (e *env) port() port {
	e.t.Helper()
	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		e.t.Fatal(err)
	}
	db, err := postgres.Open(context.Background(), loaded.Config.Database, "ollamalocal", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(db.Close)
	p := port{db: db, events: &captured{}}
	// The reinstate notifies the replica's change log, as the administrator's command does.
	p.store, err = ollamadata.New(ollamadata.Options{DB: db, Recorder: p.events, Notifier: e.rep.App.Changes(), Blobs: noBytes{}})
	if err != nil {
		e.t.Fatal(err)
	}
	return p
}

// noBytes opens every blob as empty: the tests ask StoredFile whether it reads a file, not what the file holds.
type noBytes struct{}

func (noBytes) Open(context.Context, [32]byte, int64) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("")), nil
}

// replay applies one journal entry to the restored database the way the replayer does: in a transaction of its own, through the handler
// the format registered, with the replica's change log as the notifier.
func (e *env) replay(p port, raw string) journal.Result {
	e.t.Helper()
	return e.replayEvent(p, audit.EventOllamaManifestDeleted, raw)
}

// replayEvent is replay for an entry of the given event.
func (e *env) replayEvent(p port, event, raw string) journal.Result {
	e.t.Helper()
	h, ok := journal.HandlerFor(event)
	if !ok {
		e.t.Fatal("no replay handler for " + event)
	}
	x := testenv.RandHex(16)
	at := time.Now().Add(-time.Minute)
	o := journal.Object{
		V: journal.Version, ID: x[:8] + "-" + x[8:12] + "-4" + x[13:16] + "-8" + x[17:20] + "-" + x[20:], At: at.UTC(),
		Event: event, Entry: json.RawMessage(raw),
	}
	if _, err := o.Encode(); err != nil {
		e.t.Fatalf("object: %v", err)
	}
	var res journal.Result
	if err := p.db.InTx(context.Background(), func(tx meta.Tx) (err error) {
		res, err = h.Apply(context.Background(), tx, journal.Env{Now: time.Now(), RestoredTo: at.Add(-time.Hour), Notifier: e.rep.App.Changes()}, o)
		return err
	}); err != nil {
		e.t.Fatalf("replay: %v", err)
	}
	return res
}

// entries are the journal entries of ollama.manifest.deleted of this test's models (replay/...) the outbox holds, in their order.
func (e *env) entries() []string {
	const mine = `FROM revocation_outbox WHERE event = 'ollama.manifest.deleted' AND entry->>'name' LIKE 'replay/%'`
	var out []string
	n := e.st.Number(`SELECT count(*) ` + mine)
	for i := range n {
		out = append(out, e.st.Text(`SELECT entry::text `+mine+` ORDER BY id OFFSET $1 LIMIT 1`, i))
	}
	return out
}

// itemCount is the number of live items of the private repository at the path.
func (e *env) itemCount(path string) int64 {
	return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id JOIN project p ON p.id = r.project_id
		WHERE p.key = $1 AND r.key = $2 AND i.path = $3 AND i.trashed_at IS NULL`, project, private, path)
}

// files sends a request below /files/ of the private repository with the administrator's token.
func (e *env) files(method, path string) int {
	return e.st.Do(e.rep, method, fmt.Sprintf("/files/%s/%s/%s", project, private, path), e.admin, nil).Status
}

// code is the first error code of a registry answer, "" for none.
func code(a ollamaclient.Answer) string {
	var body struct {
		Errors []struct{ Code string } `json:"errors"`
	}
	if json.Unmarshal(a.Body, &body) == nil && len(body.Errors) > 0 {
		return body.Errors[0].Code
	}
	return ""
}

func kindOf(err error) errs.Kind {
	var ee *errs.Error
	if errors.As(err, &ee) {
		return ee.Kind
	}
	return 0
}

func digestOf(m ollamaclient.Model) string { return ollamaclient.Sha(m.Manifest) }

// TestR_OLL_020_ADeletedModelIsWithheldAfterTheReplayAndReinstatedByTheCommand: the whole road of R-OLL-020. A model deleted through the
// item store journals ollama.manifest.deleted; the restore brings the snapshot's model back; the replay of the entry withholds it and
// deletes nothing: its tag and manifest answer MANIFEST_UNKNOWN, a blob only it names BLOB_UNKNOWN on /v2/ and /files/ and is not mounted
// into another name, a blob a kept model shares stays, a push of it is 409 DENIED; its tag has no page and the page's read of the files
// (R-OLL-018) refuses what the serve check refuses. The reinstate refuses a repository of another format, a manifest without a mark and
// one whose withdrawal was confirmed by a delete, and puts the model back. Integration tier on the area's shared installation, bob's
// Ollama client on the bound host, models of names of its own (replay/...), blobs of a few hundred bytes.
func TestR_OLL_020_ADeletedModelIsWithheldAfterTheReplayAndReinstatedByTheCommand(t *testing.T) {
	e := newEnv(t)
	p := e.port()
	ctx := context.Background()
	bound, bob := on(boundHost), e.ollama(e.bobKey)
	// The two models of replay/llama share their config and GGUF; the template is each one's own.
	deleted := ollamaclient.NewModel("llama", 256, []byte("{{ .Prompt }} deleted"))
	kept := ollamaclient.NewModel("llama", 256, []byte("{{ .Prompt }} kept"))
	confirmed := ollamaclient.NewModel("other", 256, []byte("{{ .Prompt }} other"))
	push := func(name, tag string, m ollamaclient.Model) {
		t.Helper()
		if a := bob.Push(bound, name, tag, m); a.Status != http.StatusCreated {
			t.Fatalf("push %s:%s: %d %s", name, tag, a.Status, a.Body)
		}
	}
	get := func(path string) ollamaclient.Answer { return bob.Call(http.MethodGet, bound+"/v2/"+path, nil, nil) }
	push("replay/llama", "1b", deleted)
	push("replay/llama", "2b", kept)
	push("replay/other", "1", confirmed)
	template, shared := ollamaclient.Sha(deleted.Blobs[2].Data), ollamaclient.Sha(deleted.Blobs[1].Data)

	if s := e.files(http.MethodDelete, "replay/llama/_tags/1b"); s/100 != 2 {
		t.Fatalf("DELETE of the tag: %d", s)
	}
	if s := e.files(http.MethodDelete, "replay/other/_tags/1"); s/100 != 2 {
		t.Fatalf("DELETE of the other tag: %d", s)
	}
	entries := e.entries()
	if len(entries) != 2 || !strings.Contains(entries[0], digestOf(deleted)) || !strings.Contains(entries[1], digestOf(confirmed)) {
		t.Fatalf("journal entries %v, want the two models'", entries)
	}
	if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'ollama.manifest.deleted' AND (details->>'unit') = 'replay/llama'`); n != 1 {
		t.Errorf("%d audit events of the deletion", n)
	}
	if e.itemCount("replay/llama/_blobs/"+template) != 0 || get("replay/llama/manifests/1b").Status != http.StatusNotFound {
		t.Fatal("the delete left the model")
	}

	// The restore: the snapshot holds both models, their tags and their rows again.
	push("replay/llama", "1b", deleted)
	push("replay/other", "1", confirmed)
	for i, d := range []ollamaclient.Model{deleted, confirmed} {
		if res := e.replay(p, entries[i]); res.Outcome != journal.Applied || !strings.Contains(string(res.Detail), digestOf(d)) {
			t.Fatalf("replay of %s: %q %s", digestOf(d), res.Outcome, res.Detail)
		}
	}

	t.Run("the withheld model is served nowhere and deletes nothing", func(t *testing.T) {
		e := e.at(t)
		bob := bob.For(t)
		for _, c := range []struct {
			what, path string
			want       int
			code       string
		}{
			{"the tag", "replay/llama/manifests/1b", http.StatusNotFound, "MANIFEST_UNKNOWN"},
			{"the manifest by digest", "replay/llama/manifests/" + digestOf(deleted), http.StatusNotFound, "MANIFEST_UNKNOWN"},
			{"the template only it names", "replay/llama/blobs/" + template, http.StatusNotFound, "BLOB_UNKNOWN"},
			{"the GGUF the kept model shares", "replay/llama/blobs/" + shared, http.StatusOK, ""},
			{"the kept model's tag", "replay/llama/manifests/2b", http.StatusOK, ""},
		} {
			if a := get(c.path); a.Status != c.want || code(a) != c.code {
				t.Errorf("%s: %d %q, want %d %q", c.what, a.Status, code(a), c.want, c.code)
			}
		}
		if s := e.files(http.MethodGet, "replay/llama/_blobs/"+template); s != http.StatusNotFound {
			t.Errorf("the template through /files/: %d", s)
		}
		if e.itemCount("replay/llama/_tags/1b") != 1 || e.itemCount("replay/llama/_blobs/"+template) != 1 {
			t.Error("the replay removed an item")
		}
		if a := bob.Call(http.MethodPost, bound+"/v2/replay/copy/blobs/uploads/?mount="+template+"&from=replay/llama", nil, nil); a.Status != http.StatusAccepted ||
			e.itemCount("replay/copy/_blobs/"+template) != 0 {
			t.Errorf("the mount of the withheld template: %d", a.Status)
		}
		if a := bob.Push(bound, "replay/llama", "again", deleted); a.Status != http.StatusConflict || code(a) != "DENIED" {
			t.Errorf("a push of the withheld model: %d %s", a.Status, a.Body)
		}
		if res := e.replay(p, entries[0]); res.Outcome != journal.AlreadyInEffect {
			t.Errorf("a second replay: %q", res.Outcome)
		}
	})

	t.Run("R-OLL-018 the withheld model has no page and its files are not read for one", func(t *testing.T) {
		e := e.at(t)
		page := func(tag string) testenv.Answer {
			return e.st.Do(e.rep, http.MethodGet, "/api/v1/packages/"+view.ID("ollama", "replay/llama")+"/versions/"+tag, e.admin, nil)
		}
		if a := page("1b"); a.Status != http.StatusNotFound {
			t.Errorf("the withheld tag's page: %d %s", a.Status, a.Body)
		}
		if a := page("2b"); a.Status != http.StatusOK || !strings.Contains(string(a.Body), "kept") || strings.Contains(string(a.Body), "deleted") {
			t.Errorf("the kept tag's page: %d %s", a.Status, a.Body)
		}
		version := func(tag string) int64 {
			return e.st.Number(`SELECT pv.id FROM package_versions pv JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
				WHERE r.key = $1 AND p.name = 'replay/llama' AND pv.version = $2 AND pv.trashed_at IS NULL`, private, tag)
		}
		withheld, kept := version("1b"), version("2b")
		for _, c := range []struct {
			what    string
			version int64
			path    string
			want    bool
		}{
			{"the withheld tag", withheld, "replay/llama/_tags/1b", false},
			{"the template only the withheld model names", kept, "replay/llama/_blobs/" + template, false},
			{"the GGUF the kept model shares", kept, "replay/llama/_blobs/" + shared, true},
			{"the kept tag", kept, "replay/llama/_tags/2b", true},
		} {
			if _, _, found, err := p.store.StoredFile(ctx, c.version, c.path, 1<<10); err != nil || found != c.want {
				t.Errorf("StoredFile of %s: found %v, %v; want %v", c.what, found, err, c.want)
			}
		}
	})

	in := func(repo, name string, m ollamaclient.Model) ollamadata.ReinstateInput {
		d, _ := ollamafmt.ParseDigest(digestOf(m))
		return ollamadata.ReinstateInput{Project: project, Repository: repo, Name: name, Digest: d, Actor: audit.Actor{Kind: "system", Name: "admin-command"}}
	}
	t.Run("the reinstate refuses what it cannot bring back", func(t *testing.T) {
		e := e.at(t)
		if _, err := p.store.Reinstate(ctx, in(oci, "replay/llama", deleted)); kindOf(err) != errs.Invalid {
			t.Errorf("a repository of another format: %v", err)
		}
		if _, err := p.store.Reinstate(ctx, in(private, "replay/llama", kept)); kindOf(err) != errs.NotFound {
			t.Errorf("a manifest without a mark: %v", err)
		}
		if s := e.files(http.MethodDelete, "replay/other/_manifests/"+digestOf(confirmed)); s/100 != 2 {
			t.Fatalf("the confirming delete: %d", s)
		}
		if _, err := p.store.Reinstate(ctx, in(private, "replay/other", confirmed)); kindOf(err) != errs.Conflict {
			t.Errorf("a confirmed withdrawal: %v", err)
		}
	})
	t.Run("the reinstate serves the same bytes again", func(t *testing.T) {
		got, err := p.store.Reinstate(ctx, in(private, "replay/llama", deleted))
		if err != nil || got.Revision == 0 {
			t.Fatalf("reinstate: %+v %v", got, err)
		}
		for _, path := range []string{"replay/llama/manifests/1b", "replay/llama/blobs/" + template} {
			if a := get(path); a.Status != http.StatusOK {
				t.Errorf("%s: %d %s", path, a.Status, a.Body)
			}
		}
		var reinstated *audit.Event
		for i := range p.events.got {
			if p.events.got[i].Type == audit.EventOllamaReinstate {
				reinstated = &p.events.got[i]
			}
		}
		if reinstated == nil || reinstated.Journal != nil || !strings.Contains(string(reinstated.Details), digestOf(deleted)) {
			t.Errorf("event %+v", reinstated)
		}
	})
}

// TestR_OLL_020_ARestoreFromTheTrashReplaysAfterItsDeletion: a model deleted into the trash and restored from it through the management
// API journals both (storage.md R-STOR-023, Q-OLL-60); a backup restore from before the deletion replays the deletion, which withholds
// the model, and then the restore, which lifts the mark for the same stored bytes, so the model is served again. Integration tier on the
// area's shared installation, bob's Ollama client on the bound host, one model of a name of its own (restore/back), blobs of a few
// hundred bytes; about a second.
func TestR_OLL_020_ARestoreFromTheTrashReplaysAfterItsDeletion(t *testing.T) {
	e := newEnv(t)
	p := e.port()
	bound, bob := on(boundHost), e.ollama(e.bobKey)
	m := ollamaclient.NewModel("back", 256, []byte("{{ .Prompt }} back"))
	if a := bob.Push(bound, "restore/back", "1", m); a.Status != http.StatusCreated {
		t.Fatalf("push: %d %s", a.Status, a.Body)
	}
	get := func() int { return bob.Call(http.MethodGet, bound+"/v2/restore/back/manifests/1", nil, nil).Status }
	if s := e.files(http.MethodDelete, "restore/back/_tags/1"); s/100 != 2 {
		t.Fatalf("DELETE of the tag: %d", s)
	}
	op := e.st.Text(`SELECT trash_operation::text FROM items WHERE path = 'restore/back/_tags/1' AND trashed_at IS NOT NULL`)
	a := e.st.Do(e.rep, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": op})
	var res struct{ Restored, Skipped int }
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &res) != nil || res.Restored == 0 || res.Skipped != 0 {
		t.Fatalf("restore: %d %s", a.Status, a.Body)
	}
	if s := get(); s != http.StatusOK {
		t.Fatalf("the restored model answers %d", s)
	}
	entry := func(event string) string {
		t.Helper()
		q := `FROM revocation_outbox WHERE event = $1 AND entry->>'name' = 'restore/back'`
		if n := e.st.Number(`SELECT count(*) `+q, event); n != 1 {
			t.Fatalf("%d journal entries of %s, want one", n, event)
		}
		return e.st.Text(`SELECT entry::text `+q, event)
	}
	deleted, restored := entry(audit.EventOllamaManifestDeleted), entry(audit.EventOllamaManifestRestored)
	// The backup from before the deletion holds the model as it is live now: the replay runs both entries in their order.
	if r := e.replayEvent(p, audit.EventOllamaManifestDeleted, deleted); r.Outcome != journal.Applied || get() != http.StatusNotFound {
		t.Fatalf("the replay of the deletion: %q %s, the tag answers %d", r.Outcome, r.Detail, get())
	}
	if r := e.replayEvent(p, audit.EventOllamaManifestRestored, restored); r.Outcome != journal.Applied || get() != http.StatusOK {
		t.Fatalf("the replay of the restore: %q %s, the tag answers %d", r.Outcome, r.Detail, get())
	}
	if r := e.replayEvent(p, audit.EventOllamaManifestRestored, restored); r.Outcome != journal.AlreadyInEffect {
		t.Errorf("a second replay of the restore: %q", r.Outcome)
	}
}
