package ansible

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/ansibletest"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection/collectiontest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// roomFor is a ticket of the memory guard that takes n charges and refuses every later one.
type roomFor struct {
	formattest.WorkLedger
	n, asked int
}

func (l *roomFor) ChargeWork(ctx context.Context, n int64) (func(), error) {
	l.asked++
	l.Refuse = l.asked > l.n
	return l.WorkLedger.ChargeWork(ctx, n)
}

// TestR_ANS_034_APublishWithoutRoomForItsDocumentationStoresNothing: wherever the guard refuses a charge of a publish, the client reads 503
// server_busy, no task records a failure of the archive and nothing is stored; with room for all, the version has its documentation. A
// remote's fill ends with the same refusal, and the upstream is not blamed. Unit, milliseconds; a collection of one module.
func TestR_ANS_034_APublishWithoutRoomForItsDocumentationStoresNothing(t *testing.T) {
	spec := collectionSpec("1.0.0")
	spec.Files["meta/runtime.yml"] = "requires_ansible: '>=2.15'\n"
	spec.Files["plugins/modules/m.py"] = "DOCUMENTATION = '''\nmodule: m\nextends_documentation_fragment: acme.tools.a\n'''\n"
	spec.Files["plugins/doc_fragments/a.py"] = "class ModuleDocFragment:\n    DOCUMENTATION = '''\noptions: {o: {type: str}}\n'''\n"
	archive := collectiontest.Build(spec)
	path := formats.Path{Path: ArtifactPath("acme", "tools", "1.0.0")}
	pushed, filled := false, false
	for n := range 32 {
		if !pushed {
			st := &ansibletest.Store{}
			o := hostOptions()
			o.Data = st
			h := formattest.NewHost(New(), o)
			l := &roomFor{n: n}
			r, err := h.Serve(workmem.With(t.Context(), l), http.MethodPost, "v3/artifacts/collections/", bytes.NewReader(archive), false,
				func(r *http.Request) { r.Header.Set("Content-Type", "application/octet-stream") })
			if err != nil {
				t.Fatal(err)
			}
			if pushed = l.Refused == 0; pushed {
				if r.Code != http.StatusAccepted || len(st.Audits) == 0 || len(h.LiveItems("")) == 0 {
					t.Errorf("a publish with room for its %d charges: %d %s", l.asked, r.Code, r.Body)
				}
			} else if r.Code != http.StatusServiceUnavailable || !strings.Contains(r.Body.String(), errs.CodeServerBusy) || len(st.Audits) != 0 || len(h.LiveItems("")) != 0 {
				t.Errorf("a publish with room for %d charges: %d %s, %d tasks, %d items; want 503 and nothing stored", n, r.Code, r.Body, len(st.Audits), len(h.LiveItems("")))
			}
			if (l.Held != 0) != pushed {
				t.Errorf("a publish with room for %d charges leaves %d bytes charged, want what it stores and nothing of a refused one", n, l.Held)
			}
		}
		if !filled {
			l := &roomFor{n: n}
			_, err := remoteAdapter{f: New()}.InspectFill(workmem.With(t.Context(), l), formats.RemoteContext{}, path, spooled{archive})
			if filled = l.Refused == 0; filled && err != nil || !filled && !untrusted.NoRoom(err) || (l.Held != 0) != filled {
				t.Errorf("a fill with room for %d charges: %v, %d bytes stay charged", n, err, l.Held)
			}
		}
	}
	if !pushed || !filled {
		t.Error("32 charges are not enough for a collection of one module")
	}
}
