package ansible

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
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

// readCountingRemote is the kit's remote engine that counts the reads of a stored document's bytes.
type readCountingRemote struct {
	*formattest.MemRemote
	reads *atomic.Int32
}

func (r readCountingRemote) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	d, err := r.MemRemote.Metadata(ctx, rq, p, variant)
	if err != nil || d.Bytes == nil {
		return d, err
	}
	read := d.Bytes
	d.Bytes = func(ctx context.Context) ([]byte, error) { r.reads.Add(1); return read(ctx) }
	return d, nil
}

// TestR_ANS_035_ARemotesDocumentationIsRevalidatedFromItsStoredDocumentsDigest: a remote's docs-blob/ carries the validator of its stored
// document's digest and the Host's markup policy, so a request that holds it is answered 304 without reading or parsing the document and
// without a rendering; another policy is another validator. Unit, milliseconds, a stored document of 150 bytes.
func TestR_ANS_035_ARemotesDocumentationIsRevalidatedFromItsStoredDocumentsDigest(t *testing.T) {
	var reads, renders atomic.Int32
	doc := []byte(`{"docs_blob":{"collection_readme":{"name":"README.md","html":"<h1>tools</h1>"},"documentation_files":[],"contents":[]}}`)
	host := func(policy string) *formattest.Host {
		o := hostOptions()
		o.Class = formats.Remote
		o.Markup = countingMarkup{policy: policy, calls: &renders}
		o.Remote = readCountingRemote{MemRemote: &formattest.MemRemote{Docs: map[string][]byte{DocsDocumentPath("acme", "tools", "1.0.0"): doc}}, reads: &reads}
		return formattest.NewHost(New(), o)
	}
	const path = "v3/collections/acme/tools/versions/1.0.0/docs-blob/"
	h := host("p1")
	first := get(t, h, path)
	tag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || tag == "" || reads.Load() != 1 || renders.Load() == 0 || !strings.Contains(first.Body.String(), `"collection_readme":{"name":"README.md"`) {
		t.Fatalf("status %d, tag %q, %d reads, %d renderings: %s", first.Code, tag, reads.Load(), renders.Load(), first.Body.String())
	}
	readsBefore, rendersBefore := reads.Load(), renders.Load()
	revalidate := func(h *formattest.Host) *formattest.Response {
		r, err := h.Serve(context.Background(), http.MethodGet, path, nil, false, func(r *http.Request) { r.Header.Set("If-None-Match", tag) })
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	again := revalidate(h)
	if again.Code != http.StatusNotModified || again.Header().Get("ETag") != tag || again.Body.Len() != 0 || reads.Load() != readsBefore || renders.Load() != rendersBefore {
		t.Fatalf("revalidation: status %d, tag %q, %d bytes, %d reads, %d renderings", again.Code, again.Header().Get("ETag"), again.Body.Len(),
			reads.Load()-readsBefore, renders.Load()-rendersBefore)
	}
	if other := revalidate(host("p2")); other.Code != http.StatusOK || other.Header().Get("ETag") == tag {
		t.Fatalf("another policy: status %d, tag %q", other.Code, other.Header().Get("ETag"))
	}
	if galaxydoc.StoredDocsTag([32]byte{1}, "p1") == galaxydoc.StoredDocsTag([32]byte{2}, "p1") {
		t.Fatal("the validator does not follow the stored document")
	}
}
