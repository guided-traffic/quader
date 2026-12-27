//go:build integration

package npm

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_REPO_048_TheRoleAPIHandsTheQuestionForANameToTheWorker: a copy, a move and a restore of a name's first version, sent to a replica
// of the role api beside remotes that hold nothing of the name, are answered with their job, and the worker's check answers as the
// operation's request does on web (R-ARCH-001, R-STOR-019, R-STOR-023): a deploy holder gets shadows_remote_package for a name the upstream
// serves and moves one it does not, a manage holder's operation is done and recorded. A name a remote has stored is answered in the
// request. One web, one api and one worker replica, tarballs of a few hundred bytes, about 2 s past the stack.
func TestR_REPO_048_TheRoleAPIHandsTheQuestionForANameToTheWorker(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{})
	web := r.start(1)[0]
	api := r.st.Start(t, testenv.ReplicaOptions{Name: "api", Role: "api"})
	r.st.Start(t, testenv.ReplicaOptions{Name: "worker", Role: "worker", Env: []string{"QUADER_JOBS_POLL_INTERVAL=200ms"}})

	const asked, own, stored = "acme-asked", "acme-own", "acme-stored"
	for _, name := range []string{asked, stored} {
		if err := r.stub.Publish(name, "99.0.0", nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{asked, own, stored} {
		r.publishTo(web, rLocal3, r.tokA, pkg{Name: name, Version: "1.0.0"})
	}
	type outcome struct {
		Files, Restored int
		Messages        []struct{ Code string }
	}
	codes := func(o outcome) (out []string) {
		for _, m := range o.Messages {
			out = append(out, m.Code)
		}
		return out
	}
	job := func(kind, path, token string, body map[string]any) (out outcome) {
		t.Helper()
		a := r.st.Do(api, http.MethodPost, path, token, body)
		var queued struct{ Job struct{ ID, Kind string } }
		if err := json.Unmarshal(a.Body, &queued); a.Status != http.StatusAccepted || err != nil || queued.Job.Kind != kind {
			t.Fatalf("%s is no job %s: %d %s", path, kind, a.Status, a.Body)
		}
		if end := r.st.WaitJob(t, queued.Job.ID); json.Unmarshal([]byte(end.Result), &out) != nil {
			t.Fatalf("the job %s ended with %q", kind, end.Result)
		}
		return out
	}
	between := func(name string) map[string]any {
		return map[string]any{
			"source": map[string]string{"repository": "it/" + rLocal3, "path": name}, "target": map[string]string{"repository": "it/" + rLocal, "path": name},
		}
	}
	const copies, moves, restores = "/api/v1/content/copy", "/api/v1/content/move", "/api/v1/trash-can/restorations"
	refused := []string{"shadows_remote_package"}
	recorded := func() int64 { return r.events("repository.remote_package_shadowed", asked, "") }

	if out := job("items-copy", copies, r.tokA, between(asked)); !slices.Equal(codes(out), refused) || r.versions(rLocal, asked) != 0 {
		t.Errorf("a deploy holder's copy: %+v, %d versions stored", out, r.versions(rLocal, asked))
	}
	// npm-remote, npm-gated and npm-fast each stand beside npm-local in a virtual repository.
	if n := r.upstreamDocs(asked); n != 3 {
		t.Errorf("the upstream was asked for the name %d times, want the job's one question for each of the three remotes", n)
	}
	if out := job("items-copy", copies, r.tokL, between(asked)); len(codes(out)) != 0 || r.versions(rLocal, asked) != 1 || recorded() != 1 {
		t.Errorf("a manage holder's copy: %+v, %d versions stored, %d records of the shadowed package", out, r.versions(rLocal, asked), recorded())
	}
	if out := job("items-move", moves, r.tokA, between(own)); len(codes(out)) != 0 || r.versions(rLocal, own) != 1 || r.versions(rLocal3, own) != 0 {
		t.Errorf("the move of a name no upstream serves: %+v, %d versions in the target, %d in the source", out, r.versions(rLocal, own), r.versions(rLocal3, own))
	}

	if a := r.st.Do(web, http.MethodDelete, "/files/it/"+rLocal+"/"+asked, r.tokL, nil); a.Status != http.StatusNoContent {
		t.Fatalf("the deletion: %d %s", a.Status, a.Body)
	}
	trashed := map[string]any{"source": map[string]string{"repository": "it/" + rLocal, "path": asked}}
	if out := job("trash-restore", restores, r.tokA, trashed); !slices.Equal(codes(out), refused) || out.Restored != 0 || r.versions(rLocal, asked) != 0 {
		t.Errorf("a deploy holder's restore: %+v, %d versions", out, r.versions(rLocal, asked))
	}
	if out := job("trash-restore", restores, r.tokL, trashed); len(codes(out)) != 0 || r.versions(rLocal, asked) != 1 || recorded() != 2 {
		t.Errorf("a manage holder's restore: %+v, %d versions, %d records of the shadowed package", out, r.versions(rLocal, asked), recorded())
	}

	if a := r.view(web, rRemote, stored, r.tokA); a.Status != http.StatusOK {
		t.Fatalf("the document of %s: %d %s", stored, a.Status, a.Body)
	}
	var out outcome
	if a := r.st.Do(api, http.MethodPost, copies, r.tokA, between(stored)); a.Status != http.StatusOK || json.Unmarshal(a.Body, &out) != nil || !slices.Equal(codes(out), refused) {
		t.Errorf("a copy of a name a remote has stored: %d %s, want the refusal in the request", a.Status, a.Body)
	}
}
