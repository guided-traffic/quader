package formathost

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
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

// attestingFormat is namedFormat declaring that it attests every file, without a restore hook or a copier of its own (as generic).
type attestingFormat struct{ namedFormat }

type attestingSignatures struct{ formats.SignatureAdapter }

func (attestingSignatures) Declaration() formats.SignatureDeclaration {
	return formats.SignatureDeclaration{None: "a format of this test", Attests: "every file"}
}

func (attestingFormat) Signatures() formats.SignatureAdapter {
	return attestingSignatures{formats.NoSignatures("a format of this test", "")}
}

// arrivedWork records what the storage hooks tell the job signing of a restore and a copy.
type arrivedWork struct{ restored, copied []int64 }

func (*arrivedWork) Committed(context.Context, meta.Tx, int64, int64, bool) error { return nil }

func (w *arrivedWork) Restored(_ context.Context, _ meta.Tx, ids []int64) error {
	w.restored = append(w.restored, ids...)
	return nil
}

func (w *arrivedWork) Copied(_ context.Context, _ meta.Tx, ids []int64) error {
	w.copied = append(w.copied, ids...)
	return nil
}

func (*arrivedWork) SignatureTagArrived(context.Context, meta.Tx, int64, [][32]byte) ([]DisplacedReferrer, error) {
	return nil, nil
}

// TestR_SIG_053_ARestoreAndACopyTellTheJobOfTheFilesTheyBrought: the storage hooks hand the job signing the files a restore brought back
// and the files a copy linked, not one the target held with the same bytes, in a format that attests something, also one without a
// restore hook or a copier of its own; a format that attests nothing hands none (Q-SIG-507). Unit, microseconds, no data.
func TestR_SIG_053_ARestoreAndACopyTellTheJobOfTheFilesTheyBrought(t *testing.T) {
	repo := items.RepoRef{ID: 1, Name: qr("files"), Class: "local", Format: "named"}
	restored := items.RestoredEvent{Repo: repo, Items: []items.Removed{{Item: items.Ref{ID: 11, Repo: repo, Path: "a/1.bin"}}, {Item: items.Ref{ID: 12, Repo: repo, Path: "a/2.bin"}}}}
	copied := items.CopiedEvent{Source: repo, Target: repo, Items: []items.CopiedItem{
		{Target: items.Ref{ID: 21, Repo: repo, Path: "b/1.bin"}},
		{Target: items.Ref{ID: 22, Repo: repo, Path: "b/2.bin"}, Unchanged: true},
		{Target: items.Ref{ID: 23, Repo: repo, Path: "b/3.bin"}, Replaced: []byte{1}},
	}}
	for _, c := range []struct {
		name                  string
		f                     formats.Format
		wantRestored, wantCop []int64
	}{
		{"a format that attests", attestingFormat{}, []int64{11, 12}, []int64{21, 23}},
		{"a format that attests nothing", namedFormat{}, nil, nil},
	} {
		w := &arrivedWork{}
		h := NewHooks(Deps{Formats: func(string) (formats.Format, bool) { return c.f, true }, Attestations: w})
		if err := h.OnItemsRestored(t.Context(), nil, restored); err != nil {
			t.Fatal(err)
		}
		if err := h.OnItemsCopied(t.Context(), nil, copied); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(w.restored, c.wantRestored) || !slices.Equal(w.copied, c.wantCop) {
			t.Errorf("%s: restored %v, copied %v; want %v, %v", c.name, w.restored, w.copied, c.wantRestored, c.wantCop)
		}
	}
}
