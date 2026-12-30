package pypi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pypi/index"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The fixtures of a remote's provenance (R-PYPI-029): six 1.17's wheel names a provenance on the upstream's integrity API, its sdist
// names none. A provenance of a few dozen bytes stands for the object; what it attests is the worker's (attestations_test.go).

const (
	provWheel = "six-1.17-py3-none-any.whl"
	provSdist = "six-1.17.tar.gz"
	// provUpstream is where pypi.org names a file's provenance.
	provUpstream = "https://pypi.org/integrity/six/1.17/" + provWheel + "/provenance"
	provBody     = `{"version":1,"attestation_bundles":[]}`
)

// provenancePage is six's upstream page in the form, the wheel's entry naming its provenance at the address.
func provenancePage(form index.Form, address string) []byte {
	return upstream(form, "six", "remote", index.File{Filename: provWheel, Provenance: address}, index.File{Filename: provSdist})
}

// TestR_PYPI_029_ARemotesPageNamesItsProvenancesAtQuadersAddress: the fill of an upstream page records the provenance its entry names
// in the URL map at `<file>.provenance`, resolved against the page's address, and none for an entry without one; Quader's page names it
// at the serving repository's absolute address in both forms, no upstream address left. In-memory host, pages of a few hundred bytes.
func TestR_PYPI_029_ARemotesPageNamesItsProvenancesAtQuadersAddress(t *testing.T) {
	a := New().Remote().(remoteAdapter)
	base, _ := url.Parse(upstreamIndex)
	rc := formats.RemoteContext{Upstream: base}
	ctx := context.Background()
	for _, c := range []struct {
		name, address, want string
	}{
		{"an absolute address", provUpstream, provUpstream},
		{"a relative address", "../../integrity/six/1.17/" + provWheel + "/provenance", provUpstream},
	} {
		for _, form := range []index.Form{index.JSON, index.HTML} {
			doc := provenancePage(form, c.address)
			p, err := a.PrepareFill(ctx, rc, pagePath("six"), "", bytes.NewReader(doc), int64(len(doc)))
			if err != nil {
				t.Fatalf("%s, form %d: %v", c.name, form, err)
			}
			var got []string
			for _, m := range p.Mappings {
				if strings.HasSuffix(m.Path.Path, suffixProvenance) {
					got = append(got, m.Path.Path+" "+m.Upstream)
				}
			}
			if want := []string{ProvenancePath("six", provWheel) + " " + c.want}; !reflect.DeepEqual(got, want) {
				t.Errorf("%s, form %d: the map's provenance rows %v, want %v", c.name, form, got, want)
			}
		}
	}

	for _, form := range []index.Form{index.JSON, index.HTML} {
		mem := &formattest.MemRemote{Docs: map[string][]byte{dirSimple + "/six": provenancePage(form, provUpstream)}}
		h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Remote, Remote: mem, Data: newTwin(), RemoteURL: upstreamIndex})
		accept := index.MediaJSON
		if form == index.HTML {
			accept = index.MediaHTML
		}
		r := get(t, h, "simple/six/", accept, "")
		if r.Code != http.StatusOK {
			t.Fatalf("form %d: the page: %d %s", form, r.Code, r.Body.String())
		}
		pg, _, err := index.Parse(r.Body.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		want := formattest.Links(formattest.DefaultBaseURL, ID, h.Repo().Name).Path(ProvenancePath("six", provWheel))
		var got []string
		for _, f := range pg.Files {
			got = append(got, f.Filename+" "+f.Provenance)
		}
		if exp := []string{provWheel + " " + want, provSdist + " "}; !reflect.DeepEqual(got, exp) {
			t.Errorf("form %d: the page names %v, want %v", form, got, exp)
		}
		if strings.Contains(r.Body.String(), "pypi.org") {
			t.Errorf("form %d: an upstream address is left:\n%s", form, r.Body.String())
		}
	}
}

// TestR_PYPI_029_ARemoteServesTheProvenanceItsPageNames: a GET of a remote's provenance reads the page and the provenance through the
// engine and answers the stored bytes with the integrity API's type; a file whose entry names none is 404 and asks nothing beyond the
// page, as is a file the page does not list. A fetched provenance above 256 KiB or of another form is 502. In-memory host, bytes.
func TestR_PYPI_029_ARemoteServesTheProvenanceItsPageNames(t *testing.T) {
	mem := &formattest.MemRemote{Docs: map[string][]byte{
		dirSimple + "/six":               provenancePage(index.JSON, provUpstream),
		ProvenancePath("six", provWheel): []byte(provBody),
	}}
	h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Remote, Remote: mem, Data: newTwin(), RemoteURL: upstreamIndex})
	r := get(t, h, "packages/six/"+provWheel+".provenance", "", "")
	if r.Code != http.StatusOK || r.Body.String() != provBody || r.Header().Get("Content-Type") != mediaProvenance || r.Header().Get("ETag") == "" {
		t.Fatalf("the provenance: %d %q %q", r.Code, r.Header().Get("Content-Type"), r.Body.String())
	}
	if r := get(t, h, "packages/six/"+provWheel+".provenance", "", r.Header().Get("ETag")); r.Code != http.StatusNotModified {
		t.Errorf("If-None-Match: %d, want 304", r.Code)
	}
	for _, file := range []string{provSdist, "six-9.0.tar.gz"} {
		before := len(mem.Asked())
		if r := get(t, h, "packages/six/"+file+".provenance", "", ""); r.Code != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", file, r.Code)
		}
		if asked := mem.Asked()[before:]; !reflect.DeepEqual(asked, []string{"metadata " + dirSimple + "/six"}) {
			t.Errorf("%s asked %v, want the page alone", file, asked)
		}
	}

	a := New().Remote().(remoteAdapter)
	for name, doc := range map[string][]byte{
		"over 256 KiB":   []byte(`{"version":1,"attestation_bundles":[],"pad":"` + strings.Repeat("x", maxProvenanceBytes) + `"}`),
		"no object":      []byte(`[]`),
		"no bundles":     []byte(`{"version":1}`),
		"a version 2":    []byte(`{"version":2,"attestation_bundles":[]}`),
		"no JSON at all": []byte(`<html>`),
	} {
		_, err := a.PrepareFill(context.Background(), formats.RemoteContext{}, formats.Path{Path: ProvenancePath("six", provWheel)}, "", bytes.NewReader(doc), int64(len(doc)))
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeUpstreamError {
			t.Errorf("%s: %v, want upstream_error", name, err)
		}
		if _, refused := errs.RefusalOf(err); refused != (name == "no object" || name == "no JSON at all") {
			t.Errorf("%s: %v is read as Quader's reader's refusal: %t (R-CUR-034)", name, err, refused)
		}
		// R-CUR-034: the size is Quader's bound, which a download names as Quader's and does not retry; the form is the upstream's.
		if b, bounded := errs.BoundOf(err); bounded != (name == "over 256 KiB") || bounded && (b.Limit != maxProvenanceBytes || b.Value != int64(len(doc))) {
			t.Errorf("%s: the bound %+v (%t), want the bound of %d bytes only for the provenance over it", name, b, bounded, maxProvenanceBytes)
		}
	}
}

// storedUpstream is the upstream of a background run: stored pages without a request, and the documents it was asked for.
type storedUpstream struct {
	discover.Upstream
	stored map[string][]byte
	asked  []string
}

func (s *storedUpstream) StoredDocument(_ context.Context, path, _ string) ([]byte, bool, error) {
	d, ok := s.stored[path]
	return d, ok, nil
}

func (s *storedUpstream) Document(_ context.Context, path, _ string) ([]byte, bool, error) {
	s.asked = append(s.asked, path)
	return []byte(provBody), true, nil
}

// TestR_SIG_026_TheFetchOfAPyPIFileAsksForTheProvenanceItsPageNames: the background fetch of a file's provenance reads the stored page
// and asks the engine once for a provenance the file's entry names; a file whose entry names none, a file the page does not list, a
// project without a stored page and a target that is no provenance cost no request. Unit, microseconds.
func TestR_SIG_026_TheFetchOfAPyPIFileAsksForTheProvenanceItsPageNames(t *testing.T) {
	up := &storedUpstream{stored: map[string][]byte{dirSimple + "/six": provenancePage(index.HTML, provUpstream)}}
	a := New().Remote().(remoteAdapter)
	for _, target := range []string{
		ProvenancePath("six", provWheel), ProvenancePath("six", provSdist), ProvenancePath("six", "six-9.0.tar.gz"),
		ProvenancePath("seven", "seven-1.0.tar.gz"), FilePath("six", provWheel),
	} {
		if err := a.FetchSignatures(context.Background(), up, target); err != nil {
			t.Fatalf("%s: %v", target, err)
		}
	}
	if want := []string{ProvenancePath("six", provWheel)}; !reflect.DeepEqual(up.asked, want) {
		t.Errorf("asked %v, want %v", up.asked, want)
	}
}

// TestR_SIG_026_APyPIFillQueuesTheFetchOfTheFilesProvenance: a remote's fill of a distribution file queues the fetch of its provenance
// with the file's digest as the subject, whether its page names one or not (the job reads the page); a wheel's core metadata queues
// none. In-memory host, files of a few hundred bytes.
func TestR_SIG_026_APyPIFillQueuesTheFetchOfTheFilesProvenance(t *testing.T) {
	tw := newTwin()
	h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Remote, Data: tw, RemoteURL: upstreamIndex})
	ctx := context.Background()
	wheel := wheelOf("six", "1.17", "remote 1.17")
	if _, err := h.Fill(ctx, formats.Path{Path: FilePath("six", provWheel)}, "application/zip", wheel, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Fill(ctx, formats.Path{Path: MetadataPath("six", provWheel)}, "text/plain", []byte(meta("six", "1.17")), nil); err != nil {
		t.Fatal(err)
	}
	if want := []fetchQueued{{target: ProvenancePath("six", provWheel), subject: sha256.Sum256(wheel)}}; !reflect.DeepEqual(tw.fetches, want) {
		t.Errorf("queued %+v, want %+v", tw.fetches, want)
	}
}
