//go:build integration

package ocilocal

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	ocidata "github.com/guided-traffic/quader/internal/formatdata/oci"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// history is one image name of the restore test: the steps before and after the restore point, and what a client sees at the end. p<X>:<tag>
// pushes the image X by tag, p<X> by digest, pI the index over A and B with both, pS a signature of A; d<tag> deletes a tag, x<X> a
// manifest; R restores what was deleted last from the trash can, U purges it; M and N move tag 1 to the other repository and back; W makes
// A an image that lost its tag longer ago than the retention keeps it, which the sweep then takes.
type history struct{ name, before, after, want string }

// TestR_OCI_033_APostRestoreServesEveryImageAsTheSourceDid: `quader admin post-restore` replays the journal into the database of a restore
// point, and a client sees there what it sees at the source: the tags list, each manifest by tag and by digest, the referrers, and every
// layer a served manifest names; the layers of an image that is not served answer 404 (Q-OCI-278). A tag or image deleted or swept
// after the backup is gone, one restored from the trash can, pushed again or moved back is served, also where the backup held it in the
// trash can and with the trash can off, and a tag names what it was pushed to last (Q-OCI-358, Q-OCI-359). The restore point is a
// copy of the installation's database, the command the binary, the view a replica's on the copy. One installation, 13 image names of a
// few hundred bytes per file.
func TestR_OCI_033_APostRestoreServesEveryImageAsTheSourceDid(t *testing.T) {
	e := newEnv(t, "QUADER_BACKUP_REVOCATION_JOURNAL_SHIP_INTERVAL=1s", "QUADER_JOBS_POLL_INTERVAL=200ms")
	worker := e.st.Start(t, testenv.ReplicaOptions{Name: "worker-1", Role: "worker"})
	names := []history{
		{"tag-deleted", "pA:1 pB:2", "d1", "2=B A B"},
		{"image-deleted", "pA:1 pB:2", "xA", "2=B B"},
		{"tag-moved", "pA:1 pB:2", "pB:1", "1=B 2=B A B"},
		{"tag-added", "pA:1", "pA:2", "1=A 2=A A"},
		{"restored", "pA:1 pS", "xA R", "1=A A A<-S S"},
		{"back-from-trash", "pI:1 pS xI", "R", "1=I A A<-S B I S"},
		{"pushed-again", "pA:1", "xA U pA:1", "1=A A"},
		{"pushed-from-trash", "pA:1 xA", "pA:1", "1=A A"},
		{"index-deleted", "pI:1 pS", "xI", ""},
		{"child-kept", "pI:1", "pA:2 xI", "2=A A"},
		{"moved-back", "pA:1", "M N", "1=A A"},
		{"swept", "pA pB:2", "W", "2=B B"},
	}
	noTrash := history{"without-trash", "pA:1 pB:2 pA:3", "xA pB:1 pA:3", "1=B 2=B 3=A A B"}
	all := append(slices.Clone(names), noTrash)
	want := make([]string, len(all))
	for i, h := range all {
		want[i] = strings.TrimSpace(h.name + ": " + h.want)
		e.history(h.name, h.before)
	}
	database, at := e.st.RestorePoint(t)
	for _, h := range names {
		e.history(h.name, h.after)
	}
	if _, err := e.untaggedSweeper(time.Now).Sweep(context.Background(), ocidata.SweepArgs{}); err != nil {
		t.Fatal(err)
	}
	e.trashOff()
	e.history(noTrash.name, noTrash.after)
	if got := e.shown(all, false); !slices.Equal(got, want) {
		t.Fatalf("the source shows\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for deadline := time.Now().Add(time.Minute); e.st.Number(`SELECT count(*) FROM revocation_outbox`) != 0; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the journal's shipping took more than a minute")
		}
	}
	must(t, e.r.Stop())
	must(t, worker.Stop())

	cmd := exec.Command(testenv.QuaderBinary(t), "admin", "post-restore", "--restored-to", at.Format(time.RFC3339)) //nolint:gosec // G204: the binary of this tree
	cmd.Env = testenv.ChildEnv(append(e.st.Environ(), "QUADER_DATABASE_NAME="+database, "QUADER_POD_NAME=post-restore")...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("quader admin post-restore: %v\n%s", err, out)
	}
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "web-restored", Role: "web", Env: []string{"QUADER_DATABASE_NAME=" + database}})
	if got := e.shown(all, true); !slices.Equal(got, want) {
		t.Errorf("the restored installation shows\n%s\nwant\n%s\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"), out)
	}
}

// pushed is a manifest of the restore test with its media type and the blobs it names.
type pushed struct {
	body, mediaType string
	blobs           []string
}

// pushedOf are the manifests of an image name by letter: the images A and B with a config and a layer each, the index I over both, and S,
// a signature whose subject is A.
func pushedOf(name string) map[string]pushed {
	desc := func(mediaType, body, more string) string {
		return fmt.Sprintf(`{"mediaType":%q,"digest":%q,"size":%d%s}`, mediaType, dg(sha256Of(body)), len(body), more)
	}
	out := map[string]pushed{}
	image := func(letter, more string) {
		cfg, layer := `{"architecture":"amd64","os":"linux","author":"`+name+letter+`"}`, "layer "+letter+" of "+name
		out[letter] = pushed{mediaType: manifest, blobs: []string{cfg, layer}, body: fmt.Sprintf(`{"schemaVersion":2,"mediaType":%q,"config":%s,"layers":[%s]%s}`, manifest,
			desc("application/vnd.oci.image.config.v1+json", cfg, ""), desc("application/vnd.oci.image.layer.v1.tar+gzip", layer, ""), more)}
	}
	image("A", "")
	image("B", "")
	image("S", `,"artifactType":"application/vnd.dev.cosign.artifact.sig.v1+json","subject":`+desc(manifest, out["A"].body, ""))
	out["I"] = pushed{mediaType: index, body: fmt.Sprintf(`{"schemaVersion":2,"mediaType":%q,"manifests":[%s,%s]}`, index,
		desc(manifest, out["A"].body, `,"platform":{"architecture":"amd64","os":"linux"}`), desc(manifest, out["B"].body, `,"platform":{"architecture":"arm64","os":"linux"}`))}
	return out
}

// v2 asks the registry about an image name of the local repository as the administrator.
func (e *env) v2(method, name, path, body, mediaType string) testenv.Answer {
	e.t.Helper()
	return e.v2As(e.tokAdmin, method, name, path, body, mediaType)
}

// v2As is v2 as the holder of an access token, with one registry token per caller, name and replica.
func (e *env) v2As(caller, method, name, path, body, mediaType string) testenv.Answer {
	e.t.Helper()
	key := e.r.Name + " " + name + " " + caller
	if e.registry[key] == "" {
		actions := ":pull,push,delete"
		if caller == e.tokRead {
			actions = ":pull"
		}
		q := url.Values{"scope": {"repository:" + project + "/" + repoLocal + "/" + name + actions}}
		var token struct{ Token string }
		if a := e.st.Do(e.r, http.MethodGet, "/v2/_token?"+q.Encode(), caller, nil); a.Status != 200 || json.Unmarshal(a.Body, &token) != nil {
			e.t.Fatalf("the registry token: %d %s", a.Status, a.Body)
		}
		e.registry[key] = token.Token
	}
	var b any
	if body != "" {
		b = []byte(body)
	}
	return e.st.Do(e.r, method, "/v2/"+project+"/"+repoLocal+"/"+name+"/"+path, e.registry[key], b, "Accept", manifest+", "+index, "Content-Type", mediaType)
}

// history runs the steps of one image name against the replica.
func (e *env) history(name, steps string) {
	e.t.Helper()
	ms := pushedOf(name)
	digest := func(letter string) string { return dg(sha256Of(ms[letter].body)) }
	var a testenv.Answer
	ok := func(step string) {
		e.t.Helper()
		if a.Status/100 != 2 || strings.Contains(string(a.Body), `"level":"error"`) {
			e.t.Fatalf("%s: %s of %q: %d %s", name, step, steps, a.Status, a.Body)
		}
	}
	push := func(letter, at string) {
		e.t.Helper()
		for _, b := range ms[letter].blobs {
			a = e.v2("POST", name, "blobs/uploads/?digest="+dg(sha256Of(b)), b, "application/octet-stream")
			ok("a blob of " + letter)
		}
		a = e.v2("PUT", name, "manifests/"+at, ms[letter].body, ms[letter].mediaType)
	}
	operation := func() string {
		return e.st.Text(`SELECT trash_operation::text FROM items WHERE repo_id = $1 AND path LIKE $2 AND trashed_at IS NOT NULL ORDER BY trashed_at DESC LIMIT 1`,
			e.repoID(repoLocal), name+"/%")
	}
	move := func(from, to string) {
		at := func(repo string) map[string]string {
			return map[string]string{"repository": project + "/" + repo, "path": name + "/_tags/1"}
		}
		a = e.st.Do(e.r, "POST", "/api/v1/content/move", e.tokAdmin, map[string]any{"source": at(from), "target": at(to)})
	}
	for _, s := range strings.Fields(steps) {
		letter, tag, byTag := strings.Cut(s[1:], ":")
		switch s[0] {
		case 'p':
			if letter == "I" {
				push("A", digest("A"))
				ok(s)
				push("B", digest("B"))
				ok(s)
			}
			if !byTag {
				tag = digest(letter)
			}
			push(letter, tag)
		case 'd':
			a = e.v2("DELETE", name, "manifests/"+letter, "", "")
		case 'x':
			a = e.v2("DELETE", name, "manifests/"+digest(letter), "", "")
		case 'R':
			a = e.st.Do(e.r, "POST", "/api/v1/trash-can/restorations", e.tokAdmin, map[string]any{"operationId": operation()})
		case 'U':
			a = e.st.Do(e.r, "DELETE", "/api/v1/trash-can/items?operationId="+operation(), e.tokAdmin, nil)
		case 'M':
			move(repoLocal, repoOther)
		case 'N':
			move(repoOther, repoLocal)
		case 'W':
			im := image{name: name, digest: sha256Of(ms["A"].body)}
			e.age(repoLocal, 100*days, im.path(), blobPath(name, ms["A"].blobs[0]), blobPath(name, ms["A"].blobs[1]))
			e.markedLongAgo(repoLocal, 100*days, im)
			continue
		}
		ok(s)
	}
}

// shown is what a client sees of each image name: the tags with the manifest each names, the manifests served by digest, the referrers.
// A served manifest whose config, layer or child is not served, or a listed tag that is not, fails the test at any moment; withheld says
// that the layers of a manifest that is not served must answer 404.
func (e *env) shown(all []history, withheld bool) []string {
	e.t.Helper()
	out := make([]string, len(all))
	for i, h := range all {
		ms := pushedOf(h.name)
		letters := map[string]string{}
		var tags, facts []string
		for l, m := range ms {
			letters[dg(sha256Of(m.body))] = l
		}
		served := func(l string) bool {
			a := e.v2("GET", h.name, "manifests/"+dg(sha256Of(ms[l].body)), "", "")
			return a.Status == 200 && string(a.Body) == ms[l].body
		}
		for l, m := range ms {
			here := served(l)
			if here {
				facts = append(facts, l)
			}
			for _, b := range m.blobs {
				if a := e.v2("GET", h.name, "blobs/"+dg(sha256Of(b)), "", ""); (here && string(a.Body) != b) || (!here && withheld && a.Status != 404) {
					e.t.Errorf("%s: %s is served: %v, its blob answers %d", h.name, l, here, a.Status)
				}
			}
			if l == "I" && here && (!served("A") || !served("B")) {
				e.t.Errorf("%s: the index is served without its images", h.name)
			}
			var refs struct{ Manifests []struct{ Digest string } }
			if a := e.v2("GET", h.name, "referrers/"+dg(sha256Of(m.body)), "", ""); a.Status == 200 && json.Unmarshal(a.Body, &refs) != nil {
				e.t.Errorf("%s: the referrers of %s: %s", h.name, l, a.Body)
			}
			for _, r := range refs.Manifests {
				facts = append(facts, l+"<-"+letters[r.Digest])
			}
		}
		var list struct{ Tags []string }
		if a := e.v2("GET", h.name, "tags/list", "", ""); a.Status == 200 && json.Unmarshal(a.Body, &list) != nil {
			e.t.Errorf("%s: the tags: %s", h.name, a.Body)
		}
		for _, tag := range []string{"1", "2", "3"} {
			a := e.v2("GET", h.name, "manifests/"+tag, "", "")
			if (a.Status == 200) != slices.Contains(list.Tags, tag) {
				e.t.Errorf("%s: the tag %s answers %d, the list holds %v", h.name, tag, a.Status, list.Tags)
			}
			if a.Status == 200 {
				tags = append(tags, tag+"="+letters[dg(sha256Of(string(a.Body)))])
			}
		}
		slices.Sort(facts)
		out[i] = strings.TrimSpace(h.name + ": " + strings.Join(append(tags, facts...), " "))
	}
	return out
}
