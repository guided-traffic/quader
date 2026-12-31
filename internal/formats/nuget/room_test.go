package nuget

import (
	"io"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/nugettest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// TestR_NUGET_005_EveryReadOfAPackagePassesTheGuardsRefusalOn: on a replica without room a push, a symbols push and the read of an icon
// answer 503 server_busy and store nothing, and a remote's fill ends with the guard's refusal in place of a judgement of the package. Unit
// over the kit's host, packages below 2 KB, milliseconds.
func TestR_NUGET_005_EveryReadOfAPackagePassesTheGuardsRefusalOn(t *testing.T) {
	h := newWriteHost(t, formattest.HostOptions{})
	pushEmbedded(t, h, embeddedOpts()...)
	full := formattest.WorkLedger{Refuse: true}
	busy := func(what, method, path string, body io.Reader, contentType string) {
		t.Helper()
		full.Refused = 0
		r, err := h.Serve(full.In(t.Context()), method, path, body, false, func(r *http.Request) { r.Header.Set("Content-Type", contentType) })
		if err != nil {
			t.Fatal(err)
		}
		if r.Code != http.StatusServiceUnavailable || code(t, r) != errs.CodeServerBusy || full.Refused == 0 {
			t.Errorf("%s: %d %s after %d refused charges, want 503 %s", what, r.Code, r.Body.String(), full.Refused, errs.CodeServerBusy)
		}
	}
	body, ct := multipartBody(t, buildNupkg(t, "Acme.Widgets", "1.3.0"))
	busy("a push", http.MethodPut, "v3/package", body, ct)
	if h.hasItem(t, "acme.widgets/1.3.0/acme.widgets.1.3.0.nupkg") || len(h.st.Published) != 1 {
		t.Error("the push stored its package")
	}
	body, ct = multipartBody(t, defaultSnupkg(t, "1.2.3"))
	busy("a symbols push", http.MethodPut, "v3/symbolpackage", body, ct)
	if h.hasItem(t, acmeSnupkg) {
		t.Error("the symbols push stored its package")
	}
	busy("an icon", http.MethodGet, leafOfWidgets+"icon", nil, "")

	f := New()
	remote := formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: nugettest.New()})
	rc := formats.RemoteContext{Repo: remote.Repo(), Data: remote.FormatData(ID)}
	got, err := f.Remote().(formats.FillInspector).InspectFill(full.In(t.Context()), rc,
		formats.Path{Path: "acme.widgets/1.3.0/acme.widgets.1.3.0.nupkg"}, spool{buildNupkg(t, "Acme.Widgets", "1.3.0")})
	if got != nil || !untrusted.NoRoom(err) {
		t.Errorf("a fill: %+v %v, want the guard's refusal", got, err)
	}
}
