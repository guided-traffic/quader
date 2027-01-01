//go:build integration

package npm

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_STOR_019_ACopyJobOnAWorkerChecksANameAsTheRequestDoes: above storage.delete.max_sync_items a copy, and the restore of what was
// deleted after it, run as jobs on a replica of the role worker alone and answer the shadowing check of R-REPO-048 as the same operation
// in its request does (R-STOR-019, R-STOR-023, Q-ARCH-26810): the job asks the upstream for the name, a deploy holder gets
// shadows_remote_package for each version and nothing is stored, a manage holder's operation is done and recorded. Two web replicas, one
// of them with the bound at one item, and one worker; two tarballs of a few hundred bytes, about 2 s past the stack.
func TestR_STOR_019_ACopyJobOnAWorkerChecksANameAsTheRequestDoes(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{})
	rep := r.start(1)[0]
	bounded := r.st.Start(t, testenv.ReplicaOptions{Name: "web-bounded", Env: []string{"QUADER_STORAGE_DELETE_MAX_SYNC_ITEMS=1"}})
	r.st.Start(t, testenv.ReplicaOptions{Name: "worker", Role: "worker", Env: []string{"QUADER_JOBS_POLL_INTERVAL=200ms"}})

	const name = "acme-large"
	if err := r.stub.Publish(name, "99.0.0", nil); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"1.0.0", "1.1.0"} {
		r.publishTo(rep, rLocal3, r.tokA, pkg{Name: name, Version: v})
	}
	type outcome struct {
		Files, Restored, Skipped int
		Messages                 []struct{ Level, Path, Code string }
		InFront                  []repository.InFront
	}
	job := func(kind, path, token string, body map[string]any) outcome {
		t.Helper()
		a := r.st.Do(bounded, http.MethodPost, path, token, body)
		var queued struct{ Job struct{ ID, Kind string } }
		if err := json.Unmarshal(a.Body, &queued); a.Status != http.StatusAccepted || err != nil || queued.Job.Kind != kind {
			t.Fatalf("%s is no job %s: %d %s", path, kind, a.Status, a.Body)
		}
		end, out := r.st.WaitJob(t, queued.Job.ID), outcome{}
		if err := json.Unmarshal([]byte(end.Result), &out); err != nil {
			t.Fatalf("the result %q: %v", end.Result, err)
		}
		return out
	}
	codes := func(o outcome) (out []string) {
		for _, m := range o.Messages {
			out = append(out, m.Code)
		}
		return out
	}
	refused := []string{"shadows_remote_package", "shadows_remote_package"}
	copied := map[string]any{
		"source": map[string]string{"repository": "it/" + rLocal3, "path": name}, "target": map[string]string{"repository": "it/" + rLocal, "path": name},
	}
	recorded := func() int64 { return r.events("repository.remote_package_shadowed", name, "") }

	if out := job("items-copy", "/api/v1/content/copy", r.tokA, copied); !slices.Equal(codes(out), refused) || out.Files != 0 || r.versions(rLocal, name) != 0 {
		t.Errorf("a deploy holder's copy: %+v, %d versions stored", out, r.versions(rLocal, name))
	}
	// npm-remote, npm-gated and npm-fast each stand beside npm-local in a virtual repository.
	if n := r.upstreamDocs(name); n != 3 {
		t.Errorf("the upstream was asked for the name %d times, want the job's one question for each of the three remotes", n)
	}
	if out := job("items-copy", "/api/v1/content/copy", r.tokL, copied); len(codes(out)) != 0 || out.Files != 2 || r.versions(rLocal, name) != 2 || recorded() == 0 {
		t.Errorf("a manage holder's copy: %+v, %d versions stored, %d records of the shadowed package", out, r.versions(rLocal, name), recorded())
	}

	if a := r.st.Do(rep, http.MethodDelete, "/files/it/"+rLocal+"/"+name, r.tokL, nil); a.Status != http.StatusNoContent {
		t.Fatalf("the deletion: %d %s", a.Status, a.Body)
	}
	before := recorded()
	restore := map[string]any{"source": map[string]string{"repository": "it/" + rLocal, "path": name}}
	if out := job("trash-restore", "/api/v1/trash-can/restorations", r.tokA, restore); !slices.Equal(codes(out), refused) || out.Restored != 0 || r.versions(rLocal, name) != 0 {
		t.Errorf("a deploy holder's restore: %+v, %d versions", out, r.versions(rLocal, name))
	}
	if out := job("trash-restore", "/api/v1/trash-can/restorations", r.tokL, restore); len(codes(out)) != 0 || r.versions(rLocal, name) != 2 || recorded() == before ||
		len(out.InFront) != 1 || out.InFront[0].Repository != "it/"+rLocal || out.InFront[0].Claimed || len(out.InFront[0].Pairs) == 0 {
		t.Errorf("a manage holder's restore: %+v, %d versions, %d records of the shadowed package before and %d after", out, r.versions(rLocal, name), before, recorded())
	}
}
