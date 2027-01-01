package v1

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/bastionmain/catalogue"
	"github.com/guided-traffic/quader/internal/bastionmain/catalogue/cataloguetest"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/limits"
)

// The catalogue routes of interface version 8 (R-BAS-101 to R-BAS-103) and the handshake's configuration and contact
// (R-BAS-093). Handlers only, in process; no database.

// partnersID is the registration the requests of asBastion are recognized as.
const partnersID = "0192f1c4-0000-7000-8000-0000000000b1"

// catalogueSetup is the API with the interface's services, an empty catalogue and a configuration whose switches are the given ones.
func catalogueSetup(t *testing.T, sw iface.Switches) setup {
	t.Helper()
	return catalogueSetupWith(t, sw, cataloguetest.New())
}

// catalogueSetupWith is catalogueSetup over the catalogue store.
func catalogueSetupWith(t *testing.T, sw iface.Switches, store catalogue.Reader) setup {
	t.Helper()
	svc := BastionServices{
		Feed: stillFeed{}, AnonymousReads: func(context.Context, string) bool { return false }, Catalogue: store,
		Configuration: func(context.Context, bastionmain.Recognition) (iface.Configuration, error) {
			return newConfiguration(t, 3, sw), nil
		},
	}
	return newSetup(t, func(o *Options) { o.Bastion = svc }, nil)
}

// newConfiguration is the configuration of a new registration (R-BAS-093, R-LIM-046): the default limits and the five kind rules of
// the preset Internet, each rule named after its kind.
func newConfiguration(t *testing.T, revision int64, sw iface.Switches) iface.Configuration {
	t.Helper()
	var rules []bastionmain.PlaceRule
	for kind, profile := range bastionmain.Presets()[iface.PresetInternet].Kinds {
		rules = append(rules, bastionmain.PlaceRule{
			ID: "kind-" + kind, WhoKind: limits.WhoEvery, WhoRef: kind, Profile: profile, Builtin: true, Figures: limits.BuiltinProfiles()[profile],
		})
	}
	c, err := bastionmain.Configuration(revision, sw, bastionmain.DefaultLimits(), rules)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// asBastion serves a request as the recognized registration partners.
func asBastion(s setup, method, target, body string, hdr ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	r = r.WithContext(bastionmain.WithRecognition(r.Context(), bastionmain.Recognition{
		Bastion: "partners", BastionID: partnersID, TokenID: bastionTokenID, Route: true, Interface: iface.InterfaceVersion,
	}))
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, r)
	return w
}

// TestR_BAS_102_TheCatalogueRoutesAnswerByTheSwitches: while gui is off every catalogue route answers 404 not_found; with it on and
// no catalogue built the change list answers reset for a cursor of a catalogue that is gone and the public set empty, a document is
// missing, a documentation path is missing while docs is off, and a path outside the grammar is refused.
func TestR_BAS_102_TheCatalogueRoutesAnswerByTheSwitches(t *testing.T) {
	batch := `{"paths":["index/0","packages/p1/versions/v1/readme"]}`
	off := catalogueSetup(t, iface.Switches{})
	for _, c := range []struct{ method, target, body string }{
		{http.MethodGet, iface.PathCatalogue + "?after=0", ""},
		{http.MethodPost, iface.PathCatalogueDocuments, batch},
		{http.MethodGet, iface.PathCataloguePublic, ""},
	} {
		if w := asBastion(off, c.method, c.target, c.body); w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), errs.CodeNotFound) {
			t.Errorf("gui off, %s %s: %d %s", c.method, c.target, w.Code, w.Body)
		}
	}

	on := catalogueSetup(t, iface.Switches{GUI: true})
	w := asBastion(on, http.MethodGet, iface.PathCatalogue+"?after=12", "")
	var changes iface.CatalogueChanges
	if err := iface.DecodeStrict(w.Body, &changes); err != nil || w.Code != http.StatusOK || !changes.Reset || changes.Cursor != 0 || changes.Validate(12) != nil {
		t.Fatalf("the change list: %d %+v %v", w.Code, changes, err)
	}
	w = asBastion(on, http.MethodGet, iface.PathCataloguePublic, "")
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"projects":[],"repositories":[]}` {
		t.Fatalf("the public set: %d %s", w.Code, w.Body)
	}
	w = asBastion(on, http.MethodPost, iface.PathCatalogueDocuments, batch)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != iface.CatalogueBatchMediaType {
		t.Fatalf("the batch: %d %v %s", w.Code, w.Header(), w.Body)
	}
	r := bufio.NewReader(w.Body)
	for _, want := range []string{"index/0", "packages/p1/versions/v1/readme"} {
		f, _, err := iface.ReadCatalogueFrame(r, 1<<20)
		if err != nil || f.Path != want || !f.Missing {
			t.Fatalf("frame of %s: %+v %v", want, f, err)
		}
	}
	if _, _, err := iface.ReadCatalogueFrame(r, 1<<20); !errors.Is(err, io.EOF) {
		t.Fatalf("after the last frame: %v", err)
	}
	for bad, want := range map[string]int{
		`{"paths":[]}`: 422, `{"paths":["state","state"]}`: 422, `{"paths":["x"]}`: 422, `{"paths":["../x"]}`: 422,
		`{"paths":["packages/a%2Fb"]}`: 422, `{"paths":["index/01"]}`: 422, `{"paths":["state"],"x":1}`: 400,
	} {
		if w := asBastion(on, http.MethodPost, iface.PathCatalogueDocuments, bad); w.Code != want {
			t.Errorf("the batch %s: %d %s, want %d", bad, w.Code, w.Body, want)
		}
	}
}

// TestR_BAS_102_WhatIsSwitchedOffIsReportedOnce: a catalogue route while the web interface is off, and a batch that names documentation
// while the documentation is off, are reported once each for the registration, however many paths the batch names; what the switches
// allow is not.
func TestR_BAS_102_WhatIsSwitchedOffIsReportedOnce(t *testing.T) {
	const docs = `{"paths":["index/0","packages/p1/versions/v1/readme","packages/p2/versions/v1/readme"]}`
	for name, c := range map[string]struct {
		sw                   iface.Switches
		method, target, body string
		want                 string
	}{
		"the changes with gui off":           {iface.Switches{}, http.MethodGet, iface.PathCatalogue + "?after=0", "", "partners gui"},
		"the public set with gui off":        {iface.Switches{}, http.MethodGet, iface.PathCataloguePublic, "", "partners gui"},
		"a batch with gui off":               {iface.Switches{}, http.MethodPost, iface.PathCatalogueDocuments, docs, "partners gui"},
		"documentation with docs off":        {iface.Switches{GUI: true}, http.MethodPost, iface.PathCatalogueDocuments, docs, "partners docs"},
		"documentation with docs on":         {iface.Switches{GUI: true, Docs: true}, http.MethodPost, iface.PathCatalogueDocuments, docs, ""},
		"a batch without documentation":      {iface.Switches{GUI: true}, http.MethodPost, iface.PathCatalogueDocuments, `{"paths":["index/0"]}`, ""},
		"the changes with the web interface": {iface.Switches{GUI: true}, http.MethodGet, iface.PathCatalogue + "?after=0", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			var got []string
			s := newSetup(t, func(o *Options) {
				o.Bastion = BastionServices{
					Feed: stillFeed{}, AnonymousReads: func(context.Context, string) bool { return false }, Catalogue: cataloguetest.New(),
					Configuration: func(context.Context, bastionmain.Recognition) (iface.Configuration, error) {
						return newConfiguration(t, 3, c.sw), nil
					},
					SwitchedOff: func(rec bastionmain.Recognition, sw bastionmain.OffSwitch) {
						got = append(got, rec.Bastion+" "+string(sw))
					},
				}
			}, nil)
			w := asBastion(s, c.method, c.target, c.body)
			if len(got) > 1 || strings.Join(got, "") != c.want {
				t.Errorf("reported %v, want %q once; answered %d %s", got, c.want, w.Code, w.Body)
			}
		})
	}
}

// TestR_BAS_093_TheHandshakeCarriesTheConfigurationAndRecordsTheContact: the handshake answers the registration's configuration
// (a new registration's, valid and with the handover's switch), and refuses a malformed contact header.
func TestR_BAS_093_TheHandshakeCarriesTheConfigurationAndRecordsTheContact(t *testing.T) {
	s := catalogueSetup(t, iface.Switches{Handover: true, GUI: true})
	w := asBastion(s, http.MethodGet, iface.PathHandshake, "", iface.HeaderEdgeLimit, "rps=100; connections=50", iface.HeaderCatalogueKept, "true")
	var h iface.Handshake
	if err := iface.DecodeStrict(w.Body, &h); err != nil || w.Code != http.StatusOK || h.Configuration.Revision != 3 ||
		!h.Configuration.Switches.Handover || !h.Configuration.Switches.GUI || h.Configuration.Validate() != nil {
		t.Fatalf("%d %v %+v", w.Code, err, h.Configuration)
	}
	for k, v := range map[string]string{iface.HeaderEdgeLimit: "fast", iface.HeaderCatalogueKept: "yes"} {
		if w := asBastion(s, http.MethodGet, iface.PathHandshake, "", k, v); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %s answers %d", k, v, w.Code)
		}
	}
	if c := newConfiguration(t, 0, iface.Switches{}); c.Limits.Preset != iface.PresetInternet || c.Limits.Mode != iface.ModeEnforce {
		t.Fatalf("a new registration's configuration: %+v", c.Limits)
	}
}

// TestR_BAS_138_TheHandshakeCarriesTheRegistrationsLiveDeployments: the handshake's configuration carries the count of the
// registration's live deployments, asked for the recognized registration after its contact; a count that cannot be read fails the
// handshake rather than sending a guess. Handlers only, no database.
func TestR_BAS_138_TheHandshakeCarriesTheRegistrationsLiveDeployments(t *testing.T) {
	var asked string
	count, fail := 2, error(nil)
	svc := BastionServices{
		Feed: stillFeed{}, AnonymousReads: func(context.Context, string) bool { return false },
		Configuration: func(context.Context, bastionmain.Recognition) (iface.Configuration, error) {
			return newConfiguration(t, 3, iface.Switches{}), nil
		},
		Deployments: func(_ context.Context, bastionID string) (int, error) { asked = bastionID; return count, fail },
	}
	s := newSetup(t, func(o *Options) { o.Bastion = svc }, nil)
	w := asBastion(s, http.MethodGet, iface.PathHandshake, "")
	var h iface.Handshake
	if err := iface.DecodeStrict(w.Body, &h); err != nil || w.Code != http.StatusOK || h.Configuration.Deployments != 2 || asked != partnersID {
		t.Fatalf("%d %v: deployments %d asked for %q", w.Code, err, h.Configuration.Deployments, asked)
	}
	fail = errors.New("the database is away")
	if w := asBastion(s, http.MethodGet, iface.PathHandshake, ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("a count that cannot be read answers %d", w.Code)
	}
}

// TestR_BAS_101_TheCatalogueRoutesServeTheKeptDocuments: the routes serve what the builder kept: the change list after a cursor and
// clamped to its page, the batch's frames in the request's order, each with its document compressed and the SHA-256 of its raw bytes,
// a missing frame for a path not held and for documentation while docs is off, and the public set of the last build.
func TestR_BAS_101_TheCatalogueRoutesServeTheKeptDocuments(t *testing.T) {
	ctx := context.Background()
	store := cataloguetest.New()
	if err := store.Begin(ctx, partnersID, 100); err != nil {
		t.Fatal(err)
	}
	var put []catalogue.Doc
	for _, p := range []struct{ path, body string }{
		{"index/0", `{"items":[]}`}, {"packages/p1", `{"id":"p1"}`}, {"packages/p1/versions/1.0.0/readme", `{"html":"<p>hi</p>"}`},
	} {
		d, err := catalogue.NewDoc(p.path, []byte(p.body))
		if err != nil {
			t.Fatal(err)
		}
		put = append(put, d)
	}
	if _, err := store.Write(ctx, partnersID, "", put, nil, 0, &catalogue.Unit{}); err != nil {
		t.Fatal(err)
	}
	pub := iface.CataloguePublic{Projects: []iface.CatalogueProject{{Key: "acme", DisplayName: "Acme"}}, Repositories: []iface.CatalogueRepository{{Name: "acme/npm-local", Format: "npm", Class: "local"}}}
	if err := store.Finish(ctx, partnersID, nil, "https://packages.example.com", pub, true); err != nil {
		t.Fatal(err)
	}
	s := catalogueSetupWith(t, iface.Switches{GUI: true}, store)

	w := asBastion(s, http.MethodGet, iface.PathCatalogue+"?after=0&limit=2", "")
	var ch iface.CatalogueChanges
	if err := iface.DecodeStrict(w.Body, &ch); err != nil || ch.Validate(0) != nil || len(ch.Entries) != 2 || !ch.More || ch.Cursor != 101 {
		t.Fatalf("the first page: %d %+v %v", w.Code, ch, err)
	}
	w = asBastion(s, http.MethodGet, iface.PathCatalogue+"?after=101", "")
	if err := iface.DecodeStrict(w.Body, &ch); err != nil || ch.Validate(101) != nil || len(ch.Entries) != 1 || ch.More || ch.Cursor != 102 {
		t.Fatalf("after the cursor: %d %+v %v", w.Code, ch, err)
	}
	if w := asBastion(s, http.MethodGet, iface.PathCatalogue+"?after=5000", ""); !strings.Contains(w.Body.String(), `"reset":true`) {
		t.Fatalf("a cursor beyond the list: %s", w.Body)
	}

	const raw = `{"id":"p1"}`
	sum := sha256.Sum256([]byte(raw))
	w = asBastion(s, http.MethodPost, iface.PathCatalogueDocuments, `{"paths":["packages/p1/versions/1.0.0/readme","state","packages/p1"]}`)
	r := bufio.NewReader(w.Body)
	for _, want := range []struct {
		path    string
		missing bool
	}{{"packages/p1/versions/1.0.0/readme", true}, {"state", true}, {"packages/p1", false}} {
		f, gz, err := iface.ReadCatalogueFrame(r, 1<<20)
		if err != nil || f.Path != want.path || f.Missing != want.missing {
			t.Fatalf("frame of %s: %+v %v", want.path, f, err)
		}
		if f.Missing {
			continue
		}
		zr, err := gzip.NewReader(bytes.NewReader(gz))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := io.ReadAll(zr); err != nil || string(got) != raw || f.Size != int64(len(raw)) || f.SHA256 != hex.EncodeToString(sum[:]) {
			t.Fatalf("the document of %s: %s %+v %v", want.path, got, f, err)
		}
	}

	w = asBastion(s, http.MethodGet, iface.PathCataloguePublic, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"acme/npm-local"`) {
		t.Fatalf("the public set: %d %s", w.Code, w.Body)
	}
}

// TestR_BAS_101_TheBatchStopsAtItsBound: the frames stop before the one that would pass the bound of compressed bytes, but the first
// document is always answered, also behind a missing one.
func TestR_BAS_101_TheBatchStopsAtItsBound(t *testing.T) {
	store := newAskedStore(t, 4)
	paths := []string{"packages/gone", "packages/a", "packages/b"}
	docs, err := store.Batch(t.Context(), partnersID, paths, 4)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := writeCatalogueFrames(&out, paths, paths, docs); err != nil {
		t.Fatal(err)
	}
	if got := frameNames(t, &out); !slices.Equal(got, []string{"-packages/gone", "packages/a"}) {
		t.Fatalf("the frames %v", got)
	}
}
