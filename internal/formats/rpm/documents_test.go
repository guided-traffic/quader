package rpm

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_RPM_011_AttachedDocuments: a root's comps.xml is taken, replaced, served as uploaded with its digest as the ETag and removed;
// each write raises the root's change sequence and answers it; a document of another kind, one outside a root of the depth and one
// whose upload a change of the depth overtook are refused, and nothing is stored. The twin; documents of a few hundred bytes.
// Milliseconds.
func TestR_RPM_011_AttachedDocuments(t *testing.T) {
	h := newHost(t, 2)
	tw := twinOf(h)
	comps := []byte(`<?xml version="1.0"?>` + "\n<comps><group><id>core</id></group></comps>\n")
	const p = "el10/x86_64/comps.xml"

	var a DocumentAnswer
	r := mustServe(t, h, http.MethodPut, p, comps, http.StatusCreated, "")
	if err := json.Unmarshal(r.Body.Bytes(), &a); err != nil || a.Root != "el10/x86_64" || a.ChangeSeq != 1 || a.Size != int64(len(comps)) {
		t.Fatalf("the answer %s; want the root el10/x86_64 at changeSeq 1 (%v)", r.Body.String(), err)
	}
	r = mustServe(t, h, http.MethodGet, p, nil, http.StatusOK, "")
	if r.Body.String() != string(comps) || r.Header().Get("ETag") != `"`+a.SHA256+`"` || r.Header().Get("Cache-Control") != cacheRevalidate {
		t.Fatalf("GET %s = %q with %v", p, r.Body.String(), r.Header())
	}
	r = mustServe(t, h, http.MethodPut, p, comps, http.StatusOK, "")
	if err := json.Unmarshal(r.Body.Bytes(), &a); err != nil || a.ChangeSeq != 2 {
		t.Fatalf("a replacement answers %s; want 200 at changeSeq 2", r.Body.String())
	}

	modules := []byte("---\ndocument: something-else\nversion: 2\n")
	mustServe(t, h, http.MethodPut, "el10/x86_64/modules.yaml", modules, http.StatusUnprocessableEntity, "rpm_document_invalid")
	mustServe(t, h, http.MethodPut, "el10/x86_64/modules.yaml", []byte("document: modulemd\ndata: {name: [a]}\n"), http.StatusUnprocessableEntity, "rpm_document_invalid")
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if err := checkDocument(ended, "modules.yaml", []byte("document: modulemd\n")); errs.KindOf(err) != errs.Unavailable {
		t.Errorf("a request that ended while its document was read: %v; want 503, no fault of the file", err)
	}
	mustServe(t, h, http.MethodPut, "el10/x86_64/updateinfo.xml", comps, http.StatusUnprocessableEntity, "rpm_document_invalid")
	mustServe(t, h, http.MethodPut, "el10/comps.xml", comps, http.StatusUnprocessableEntity, "rpm_path_depth")
	mustServe(t, h, http.MethodPut, "el10/x86_64/sub/comps.xml", comps, http.StatusUnprocessableEntity, "rpm_path_depth")

	tw.depth = 1
	mustServe(t, h, http.MethodPut, "el10/aarch64/comps.xml", comps, http.StatusConflict, "rpm_depth_conflict")
	tw.depth = 2
	if len(tw.docs) != 1 {
		t.Fatalf("the twin holds %d documents; want 1", len(tw.docs))
	}

	mustServe(t, h, http.MethodDelete, p, nil, http.StatusNoContent, "")
	mustServe(t, h, http.MethodDelete, p, nil, http.StatusNotFound, "")
	mustServe(t, h, http.MethodGet, p, nil, http.StatusNotFound, "")
	if got := tw.changes[rootKey(h.Repo().NumericID(), "el10/x86_64")]; got != 3 {
		t.Fatalf("the root's change_seq is %d; want 3 (two writes and the removal)", got)
	}
}

// TestR_RPM_012_AnUploadAnswersItsRootsChangeSeq: the answer of an upload names the change sequence its root holds after the commit,
// the number an index state read waits for; a repeat of the same bytes changed nothing and names none. An upload a change of the depth
// overtook is refused with 409. The twin; packages of a few hundred bytes. Milliseconds.
func TestR_RPM_012_AnUploadAnswersItsRootsChangeSeq(t *testing.T) {
	h := newHost(t, 2)
	body := pkg("hello", "1.0", "1", "noarch")
	const p = "el10/x86_64/hello-1.0-1.noarch.rpm"
	var a Answer
	r := mustServe(t, h, http.MethodPut, p, body, http.StatusCreated, "")
	if err := json.Unmarshal(r.Body.Bytes(), &a); err != nil || a.ChangeSeq != 1 {
		t.Fatalf("the answer %s; want changeSeq 1 (%v)", r.Body.String(), err)
	}
	r = mustServe(t, h, http.MethodPut, p, body, http.StatusOK, "")
	if strings.Contains(r.Body.String(), "changeSeq") {
		t.Fatalf("a repeat answers %s; want no changeSeq", r.Body.String())
	}
	twinOf(h).depth = 3
	mustServe(t, h, http.MethodPut, "el10/x86_64/world-1.0-1.noarch.rpm", pkg("world", "1.0", "1", "noarch"), http.StatusConflict, "rpm_depth_conflict")
}

// TestR_BAS_141_RPMThroughABastion: what a Bastion keeps of an RPM repository is what Classify says of its paths and the kinds of the
// routes that serve them (bastion.md R-BAS-141): a package file and a content-addressed metadata file are content of a download route,
// whose bytes never change at their path; a root's repomd.xml, its signature and an attached document are documents of the metadata
// period; the keys are Quader's own answers. Microseconds.
func TestR_BAS_141_RPMThroughABastion(t *testing.T) {
	f := New()
	hash := strings.Repeat("ab", 32)
	for _, c := range []struct {
		path  string
		kind  formats.PathKind
		route formats.RouteKind
	}{
		{"el10/x86_64/hello-1.0-1.el10.noarch.rpm", formats.Content, formats.Download},
		{"el10/x86_64/repodata/" + hash + "-primary.xml.zst", formats.Content, formats.Download},
		{"el10/x86_64/repodata/" + RepoMD, formats.PathMetadata, formats.Metadata},
		{"el10/x86_64/repodata/" + RepoMDSig, formats.PathMetadata, formats.Metadata},
		{"el10/x86_64/comps.xml", formats.PathMetadata, formats.Metadata},
		{"el10/x86_64/repodata/" + RepoMDKey, formats.PathComputed, formats.Computed},
		{SigningKeyFile, formats.PathComputed, formats.Computed},
	} {
		if got := f.Classify(formats.Path{Path: c.path}).Kind; got != c.kind {
			t.Errorf("Classify(%s) = %v; want %v", c.path, got, c.kind)
		}
		rt, _, err := f.Match(http.MethodGet, c.path)
		if err != nil || rt.Kind != c.route {
			t.Errorf("GET %s: route %v (%v); want the kind %v", c.path, rt, err, c.route)
		}
	}
}
