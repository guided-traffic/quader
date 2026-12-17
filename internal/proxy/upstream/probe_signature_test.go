package upstream

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/repository"
)

// signedBodyBytes is the bound of the test format signedfmt: more than the 64 KiB every other stage reads.
const signedBodyBytes = 2 * maxProbeBody

// verifyByKey is the verifier of the test format signedfmt: the answer is "signed" when it ends in the member's key.
func verifyByKey(a catalog.ProbeAnswer, settings json.RawMessage) catalog.ProbeVerdict {
	var m struct {
		Key string `json:"key"`
	}
	if json.Unmarshal(settings, &m) != nil || m.Key == "" {
		return catalog.ProbeVerdict{Code: "signedfmt_no_keys", Message: "the remote has no keys"}
	}
	if !bytes.HasSuffix(a.Body, []byte(m.Key)) {
		return catalog.ProbeVerdict{Code: "signedfmt_unsigned", Message: a.Address + " is not signed by the key"}
	}
	return catalog.ProbeVerdict{Facts: []catalog.ProbeFact{{Name: "signedBy", Value: m.Key}, {Name: "read", Value: strconv.Itoa(len(a.Body))}}}
}

// TestR_REPO_024_AFormatsSignatureStageVerifiesTheWholeAnswer: a format with a verifier gets the stage Signature after Format
// (Q-ARCH-1335), which reads the answer up to the format's bound, beyond the 64 KiB of the other stages, with the format's member of
// the saved document or of the unsaved section; the format's verdict passes it or fails it with the format's code, and an answer over
// the bound fails it. A format without a verifier has no such stage.
func TestR_REPO_024_AFormatsSignatureStageVerifiesTheWholeAnswer(t *testing.T) {
	body := append(bytes.Repeat([]byte("x"), maxProbeBody+100), "key-a"...)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/big/" {
			_, _ = w.Write(bytes.Repeat([]byte("x"), signedBodyBytes+1))
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})
	saved := func(id int64, path, member string) (*recorded, bool, map[string]string, string) {
		r := repo(id, "r"+strconv.FormatInt(id, 10), 1)
		r.Format = "signedfmt"
		r.Config = []byte(`{"signedfmt":` + member + `}`)
		rec := &recorded{}
		res := f.clients.TestSaved(t.Context(), r, settings(srv.URL+path, repository.AuthNone), "", rec)
		st := res.Stages[len(res.Stages)-1]
		facts := map[string]string{}
		for _, x := range st.Facts {
			facts[x.Name] = x.Value
		}
		if st.Name != StageSignature {
			t.Fatalf("the last stage is %q: %+v", st.Name, res.Stages)
		}
		return rec, res.Passed, facts, st.Reason
	}

	rec, passed, facts, _ := saved(401, "/", `{"key":"key-a"}`)
	if !passed || facts["signedBy"] != "key-a" || facts["read"] != strconv.Itoa(len(body)) ||
		!slices.Equal(rec.planned[len(rec.planned)-2:], []string{StageFormat, StageSignature}) {
		t.Fatalf("the right key: passed %v, facts %v, planned %v", passed, facts, rec.planned)
	}
	if _, passed, _, reason := saved(402, "/", `{"key":"key-b"}`); passed || reason != "signedfmt_unsigned" {
		t.Fatalf("another key: passed %v, reason %q", passed, reason)
	}
	if _, passed, _, reason := saved(403, "/big/", `{"key":"key-a"}`); passed || reason != ReasonResponseTooLarge {
		t.Fatalf("an answer over the bound: passed %v, reason %q", passed, reason)
	}

	unsaved := func(member string) repository.UnsavedProbe {
		return repository.UnsavedProbe{Format: "signedfmt", Settings: settings(srv.URL+"/", repository.AuthNone), FormatSettings: json.RawMessage(member)}
	}
	wantPassed(t, f.clients.TestUnsaved(t.Context(), unsaved(`{"key":"key-a"}`), nil))
	wantFailure(t, f.clients.TestUnsaved(t.Context(), unsaved(``), nil), StageSignature, "signedfmt_no_keys")

	rec = &recorded{}
	other := repo(404, "r404", 1)
	other.Format = "indexfmt"
	wantPassed(t, f.clients.TestSaved(t.Context(), other, settings(srv.URL+"/", repository.AuthNone), "", rec))
	if slices.Contains(rec.planned, StageSignature) {
		t.Fatalf("a format without a verifier plans %v", rec.planned)
	}
}
