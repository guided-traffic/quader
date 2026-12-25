package v1

import (
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/signatures"
)

// TestR_STOR_016_R_SIG_010_WhoUploadedAFileIsNamedToInternalCallersOnly: a file's description and the origin of its signatures name who
// uploaded it, and a CI job's claims, to an internal caller at the main installation's own door; for every other caller those members are
// present and null, and that it was an upload and when stays. The origin is the recorded one and, for a file without a record, the one of
// the principal the file names. Every answer validates against the API document. Unit, milliseconds.
func TestR_STOR_016_R_SIG_010_WhoUploadedAFileIsNamedToInternalCallersOnly(t *testing.T) {
	const at = "2026-11-21T09:12:44Z"
	repo := qname.Repo{Project: "web", Key: "npm-local"}
	st := newFakeSigStore()
	st.origins[71] = signatures.StoredOrigin{PrincipalKind: "user", PrincipalName: "alice", UploadedAt: sigT0()}
	st.origins[72] = signatures.StoredOrigin{
		PrincipalKind: "ci", PrincipalName: "web-release", UploadedAt: sigT0(),
		CI: json.RawMessage(`{"issuer":"gitlab","repository_path":"web/ui","actor_login":"alice"}`),
	}
	s := New(Options{})
	sv := SignatureServices{Store: st, Enabled: true, Repos: sigRepos()}
	schema := specDocument(t).Components.Schemas["SignatureOrigin"].Value
	for _, caller := range namesFor {
		ctx := caller.ctx(t.Context())
		for id, by := range map[int64]string{71: "alice", 72: "web-release", 73: "alice"} {
			it := items.Item{
				ID: id, Repository: repo, Path: "ui/-/ui-1.0.0.tgz", Kind: items.KindFile, CreatedBy: "user:alice", ModifiedBy: "user:alice",
				CreatedAt: sigT0(), ModifiedAt: sigT0(),
			}
			read := func(v any) (doc map[string]any) {
				t.Helper()
				b, err := json.Marshal(v)
				if err == nil {
					err = json.Unmarshal(b, &doc)
				}
				if err != nil {
					t.Fatal(err)
				}
				return doc
			}
			member := func(what string, doc map[string]any, key string, want any) {
				t.Helper()
				if !caller.names {
					want = nil
				}
				if got, present := doc[key]; !present || got != want {
					t.Errorf("%s, file %d: %s's %s is %v (present: %v), want %v", caller.name, id, what, key, got, present, want)
				}
			}
			view := read(s.describeItem(ctx, it, edge.Links{Base: "https://quader.example.com"}))
			for _, stamp := range []string{"created", "modified"} {
				doc := view[stamp].(map[string]any)
				if doc["at"] != at {
					t.Errorf("%s: %s.at is %v, want %s for every caller", caller.name, stamp, doc["at"], at)
				}
				member(stamp, doc, "by", "user:alice")
			}
			rep, err := s.fileSignatureReport(ctx, sv, repo, it)
			if err != nil {
				t.Fatal(err)
			}
			origin := read(rep.Origin)
			if err := schema.VisitJSON(origin); err != nil {
				t.Errorf("%s, file %d: the origin does not validate: %v", caller.name, id, err)
			}
			if origin["kind"] != "uploaded" || origin["at"] != at {
				t.Errorf("%s, file %d: the origin is %v, want uploaded at %s", caller.name, id, origin, at)
			}
			kind := "user"
			if id == 72 {
				kind = "ci"
			}
			member("the origin", origin, "principalKind", kind)
			member("the origin", origin, "principalName", by)
			if ci, present := origin["ci"]; !present || (ci != nil) != (caller.names && id == 72) {
				t.Errorf("%s, file %d: the origin's ci is %v (present: %v)", caller.name, id, ci, present)
			}
		}
	}
}

// TestR_ANS_009_AnImportTaskNamesWhoPublishedToInternalCallersOnly: the principal's id of an import task goes to an internal caller; the
// member is null for every other and for a task of nobody. Unit, microseconds.
func TestR_ANS_009_AnImportTaskNamesWhoPublishedToInternalCallersOnly(t *testing.T) {
	const id = "0190c3e2-7a1b-7c3d-8e4f-5a6b7c8d9e01"
	for _, c := range []struct {
		by    string
		names bool
		want  string
	}{{id, true, `"` + id + `"`}, {id, false, "null"}, {"", true, "null"}} {
		b, err := json.Marshal(ansibleTaskRep(rows.Task{State: rows.TaskCompleted, CreatedBy: c.by}, c.names))
		var doc map[string]json.RawMessage
		if err != nil || json.Unmarshal(b, &doc) != nil || string(doc["createdBy"]) != c.want {
			t.Errorf("by %q, names %v: createdBy %s, want %s (%v)", c.by, c.names, doc["createdBy"], c.want, err)
		}
	}
}
