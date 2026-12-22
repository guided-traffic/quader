package app

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/api/dispatch"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_VSX_027_TheStageRefusesOvsxsQueryTokenExceptOnABastionsForward: the composition root hands the stage the dispatcher's reading of
// the VS Code extension format's query credential (Q-VSX-112): ovsx's ?token= below /api/vsx/ is named, the same request without it is
// not, and a request a Bastion forwards is not either, since ovsx behind a Bastion still adds it (H-4685). Unit: in-memory requests.
func TestR_VSX_027_TheStageRefusesOvsxsQueryTokenExceptOnABastionsForward(t *testing.T) {
	d, err := dispatch.New(dispatch.Options{
		Host: struct{ formats.Host }{}, Decider: struct{ authz.Decider }{}, Repos: struct{ repository.Reader }{},
		Formats: func() []formats.Format { return []formats.Format{vsx.New()} },
	})
	if err != nil {
		t.Fatal(err)
	}
	a := &App{parts: &wiring{}}
	a.parts.put(reflect.ValueOf(formatHostArea{disp: d}))
	refused := a.queryCredentialRefused()
	const publish = "/api/vsx/it/vsx-own/api/-/publish"
	if !refused(httptest.NewRequest(http.MethodPost, publish+"?token=qdr_pat_x", nil)) {
		t.Error("ovsx's ?token= is not refused")
	}
	if refused(httptest.NewRequest(http.MethodPost, publish, nil)) {
		t.Error("the publish without it is refused")
	}
	fwd := httptest.NewRequest(http.MethodPost, publish+"?token=qdr_pat_x", nil)
	fwd = fwd.WithContext(bastionmain.WithRecognition(fwd.Context(), bastionmain.Recognition{Bastion: "partners", BastionID: "b-1"}))
	if refused(fwd) {
		t.Error("a Bastion's forward is refused")
	}
	if (&App{parts: &wiring{}}).queryCredentialRefused() != nil {
		t.Error("a replica without the format host names a request")
	}
}
