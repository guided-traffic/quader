package ansible

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/ansible/collection/collectiontest"
	"github.com/guided-traffic/quader/internal/formats/ansible/galaxydoc"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// countingMarkup is the kit's stand-in that counts its renderings, under a policy of the test's choosing.
type countingMarkup struct {
	formattest.StandInMarkup
	policy string
	calls  *atomic.Int32
}

func (m countingMarkup) Markdown(src string) (string, bool) {
	m.calls.Add(1)
	return m.StandInMarkup.Markdown(src)
}

func (m countingMarkup) SanitizeHTML(h string) string {
	m.calls.Add(1)
	return m.StandInMarkup.SanitizeHTML(h)
}

func (m countingMarkup) Policy() string { return m.policy }

// TestR_ANS_035_ARevalidationOfTheDocumentationRendersNothing: the validator of docs-blob/ is known before the rendering, so a request that
// holds it is answered 304 without a call of the renderer; the validator follows the rows and the Host's markup policy, so a changed policy
// is a changed validator and no stale answer is confirmed. Bytes, milliseconds.
func TestR_ANS_035_ARevalidationOfTheDocumentationRendersNothing(t *testing.T) {
	var calls atomic.Int32
	opts := hostOptions()
	opts.Markup = countingMarkup{policy: "p1", calls: &calls}
	h := formattest.NewHost(New(), opts)
	if r, err := publish(h, collectiontest.Build(docsSpec()), true, ""); err != nil || r.Code != http.StatusAccepted {
		t.Fatalf("publish: %v %v", r, err)
	}
	const path = "v3/collections/acme/tools/versions/1.0.0/docs-blob/"
	first := get(t, h, path)
	tag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || tag == "" || calls.Load() == 0 {
		t.Fatalf("status %d, tag %q, %d renderings", first.Code, tag, calls.Load())
	}
	rendered := calls.Load()
	again, err := h.Serve(context.Background(), http.MethodGet, path, nil, false, func(r *http.Request) { r.Header.Set("If-None-Match", tag) })
	if err != nil {
		t.Fatal(err)
	}
	if again.Code != http.StatusNotModified || again.Header().Get("ETag") != tag || again.Body.Len() != 0 || calls.Load() != rendered {
		t.Fatalf("revalidation: status %d, tag %q, %d bytes, %d renderings after %d", again.Code, again.Header().Get("ETag"), again.Body.Len(), calls.Load(), rendered)
	}
	set := rows.DocSet{Readme: &rows.DocFile{Name: "README.md", Format: rows.DocFormatMarkdown, Body: "# x\n"}}
	if galaxydoc.DocsTag(set, "p1") == galaxydoc.DocsTag(set, "p2") {
		t.Fatal("the validator does not follow the policy")
	}
	other := set
	other.Readme = &rows.DocFile{Name: "README.md", Format: rows.DocFormatMarkdown, Body: "# y\n"}
	if galaxydoc.DocsTag(set, "p1") == galaxydoc.DocsTag(other, "p1") {
		t.Fatal("the validator does not follow the rows")
	}
}
