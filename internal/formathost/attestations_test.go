package formathost

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/signatures/upload"
)

// fakeAttestations keeps the request the host hands the check and answers a publisher and one refusal.
type fakeAttestations struct{ got upload.Request }

func (f *fakeAttestations) Check(_ context.Context, r upload.Request) (upload.Answer, error) {
	f.got = r
	return upload.Answer{Publisher: []byte(`{"kind":"GitHub"}`), Verdicts: []upload.Verdict{{}, {Reason: "publisher_mismatch", Detail: "another job"}}}, nil
}

// TestR_SIG_081_TheHostHandsTheCheckTheUploadsCITokenAndTheRepositorysProject: the host's CheckAttestations names the CI token of the
// caller (none for a user's token, R-SIG-082) and the project of the repository the upload stores into, and answers the check's
// verdicts; a host without the check answers Checked false (Q-SIG-459). Unit, milliseconds.
func TestR_SIG_081_TheHostHandsTheCheckTheUploadsCITokenAndTheRepositorysProject(t *testing.T) {
	ref := formats.RepoRef{ID: 42, Name: qr("pypi"), Class: repository.Local, Format: "pypi"}
	rq := &formats.Request{
		Request: httptest.NewRequest(http.MethodPost, "/api/pypi/it/pypi/", nil),
		Repo:    &repository.Repository{ID: "42", Name: qr("pypi"), ProjectID: "project-uuid", Class: repository.Local, Format: "pypi"},
	}
	c := formats.AttestationCheck{Path: "packages/acme/acme-1.0.tar.gz", SubjectName: "acme-1.0.tar.gz", Attestations: [][]byte{[]byte("{}"), []byte("{}")}}

	if ans, err := newTestHost(t, &fakeDecider{}).Signatures().CheckAttestations(context.Background(), rq, ref, c); err != nil || ans.Checked {
		t.Fatalf("a host without the check answered %+v, %v", ans, err)
	}

	f := &fakeAttestations{}
	h := newTestHost(t, &fakeDecider{})
	h.o.Attestations = f
	ci := caller.Principal{Kind: caller.KindCI, ID: "mapping", Credential: caller.Credential{Method: caller.MethodBearer, TokenID: "token-1", TokenType: caller.TokenCIT}}
	ans, err := h.Signatures().CheckAttestations(caller.WithPrincipal(context.Background(), ci), rq, ref, c)
	if err != nil {
		t.Fatal(err)
	}
	if f.got.CIToken != "token-1" || f.got.ProjectID != "project-uuid" || f.got.Repository != qr("pypi") || f.got.Format != "pypi" ||
		f.got.Path != c.Path || len(f.got.Attestations) != 2 {
		t.Fatalf("the check was handed %+v", f.got)
	}
	if !ans.Checked || string(ans.Publisher) != `{"kind":"GitHub"}` || len(ans.Verdicts) != 2 || ans.Verdicts[1].Reason != "publisher_mismatch" {
		t.Fatalf("answer %+v", ans)
	}
	if i, refused := ans.Refused(); !refused || i != 1 {
		t.Fatalf("refused %v at %d", refused, i)
	}

	user := caller.Principal{Kind: caller.KindUser, ID: "alice", Credential: caller.Credential{Method: caller.MethodBearer, TokenID: "token-2", TokenType: caller.TokenPAT}}
	if _, err := h.Signatures().CheckAttestations(caller.WithPrincipal(context.Background(), user), rq, ref, c); err != nil || f.got.CIToken != "" {
		t.Fatalf("a user's token was handed as %q, %v", f.got.CIToken, err)
	}
}
