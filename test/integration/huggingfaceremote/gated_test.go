//go:build integration

package huggingfaceremote

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/hfstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_HF_010_AGatedModelWhoseListingIsMaskedIsRefusedUntilAccepted reads a gated model through a remote whose account has not accepted
// its conditions: the Hub lists its files with masked digests, so the listing, the paths and every file, in LFS or in git, answer 403
// GatedRepo while the info answers 200; no listing and no file is stored, and the failed download says that the upstream gives no access.
// Once the account has accepted, the next request reads the real listing and the file; what is stored then stays served when the Hub masks
// the model again (Q-HF-15). Integration, shard c; two files of a few hundred bytes.
func TestR_HF_010_AGatedModelWhoseListingIsMaskedIsRefusedUntilAccepted(t *testing.T) {
	e := newEnv(t, nil)
	r := e.start()
	const model, weights = hfstub.ModelGated, "model.safetensors"
	c := e.commit(model, "main")
	listing := "api/models/" + model + "/tree/" + c.SHA
	tree := "api/models/" + model + "/tree/main?recursive=true"
	e.stub.SetMode(hfstub.Mode{Unaccepted: []string{model}})

	if a := e.get(r, rToken, "api/models/"+model); a.Status != http.StatusOK {
		t.Errorf("the info of a model not accepted: %d %s", a.Status, a.Body)
	}
	for _, s := range []step{
		{http.MethodGet, tree, 0, ""},
		{http.MethodHead, model + "/resolve/main/config.json", 0, ""},
		{http.MethodGet, model + "/resolve/main/config.json", 0, ""},
		{http.MethodHead, model + "/resolve/main/" + weights, 0, ""},
		{http.MethodGet, model + "/resolve/main/" + weights, 0, ""},
	} {
		a := e.do(r, s.method, rToken, s.path)
		if a.Status != http.StatusForbidden || errorCode(a) != "GatedRepo" || s.method == http.MethodGet && !strings.Contains(hubError(a.Body), `"`+model+`"`) {
			t.Errorf("not accepted, %s %s: %d %q %s", s.method, s.path, a.Status, errorCode(a), a.Body)
		}
	}
	a := e.st.Do(r, http.MethodPost, base(rToken)+"api/models/"+model+"/paths-info/main", e.admin, []byte(`{"paths":["`+weights+`"],"expand":false}`),
		"Content-Type", "application/json")
	if a.Status != http.StatusForbidden || errorCode(a) != "GatedRepo" {
		t.Errorf("not accepted, paths-info: %d %q %s", a.Status, errorCode(a), a.Body)
	}
	if got := e.documents(rToken, listing); got != "" || e.stored(rToken, model, c.SHA) != 0 {
		t.Errorf("a masked listing left the documents %q and %d files", got, e.stored(rToken, model, c.SHA))
	}
	const failed = `SELECT coalesce(max(d.failure->>'class'), '') FROM remote_download d JOIN repositories r ON r.id = d.repo_id
		WHERE r.key = $1 AND d.origin = 'client' AND d.failure->>'file' = $2`
	testenv.WaitFor(t, "the refused listing is a failed download", 5*time.Second, func() bool { return e.st.Text(failed, rToken, listing) != "" })
	if got := e.st.Text(failed, rToken, listing); got != "upstream_auth" {
		t.Errorf("the failed download is of class %q, want upstream_auth", got)
	}

	serves := func(when string) {
		t.Helper()
		if a := e.get(r, rToken, tree); a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(file(c, weights).LFS.SHA256)) || bytes.Contains(a.Body, []byte("**")) {
			t.Errorf("%s, the listing: %d %s", when, a.Status, a.Body)
		}
		if a := e.fetch(t, r, rToken, model, weights); a.Status != http.StatusOK || !bytes.Equal(a.Body, file(c, weights).Body) {
			t.Errorf("%s, the file: %d, %d bytes", when, a.Status, len(a.Body))
		}
	}
	e.stub.SetMode(hfstub.Mode{})
	serves("accepted")
	if e.documents(rToken, listing) == "" || !e.holdsFile(rToken, model, c.SHA, weights) {
		t.Error("the real listing or the file is not stored")
	}
	e.stub.SetMode(hfstub.Mode{Unaccepted: []string{model}})
	e.expire(rToken)
	serves("masked again")
}
