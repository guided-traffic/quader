package ollama

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// describe pushes nothing: it reads the version rows of the name and asks the view for the tag's page as the core asks, with the
// repository's name and no ID, and checks that every file was read by the version's ID.
func (fx *fixture) describe(name, tag string) (formats.ViewData, bool) {
	fx.t.Helper()
	vs, _, err := fx.h.Packages().Versions(fx.t.Context(), fx.h.Ref(), name)
	if err != nil {
		fx.t.Fatal(err)
	}
	i := slices.IndexFunc(vs, func(v formats.VersionRow) bool { return v.Version == tag })
	if i < 0 {
		fx.t.Fatalf("no version %s of %s", tag, name)
	}
	ref := fx.h.Ref()
	v := formats.ViewVersion{ID: vs[i].ID, Repo: formats.RepoRef{Name: ref.Name, Format: ref.Format}, Package: name, Version: tag}
	fx.twin.fileVersions, fx.twin.filePaths = nil, nil
	got, err := viewAdapter{}.Describe(fx.t.Context(), fx.h, []formats.ViewVersion{v}, formats.ViewDetails|formats.ViewFacts, nil)
	if err != nil {
		fx.t.Fatal(err)
	}
	for _, id := range fx.twin.fileVersions {
		if id != int64(v.ID) {
			fx.t.Fatalf("a file was read by the version ID %d, want %d", id, v.ID)
		}
	}
	d, ok := got[v.ID]
	return d, ok
}

// asJSON is a metadata member as the API writes it.
func asJSON(t *testing.T, v any) string {
	t.Helper()
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// TestR_OLL_018_AModelsPageReadsItsConfigAndTextLayers: the version's page of a pushed model has the four facts of the plain path in their
// order and the others after them, the template, the system prompt and the licence as text, the params as members by key, the layers by
// their roles; the config and the text layers are the content the core drops for a reader who may not read them (Q-OLL-14).
func TestR_OLL_018_AModelsPageReadsItsConfigAndTextLayers(t *testing.T) {
	fx := newFixture(t)
	const name = "team/llama3.2"
	cfg := blob{"application/vnd.docker.container.image.v1+json", []byte(`{"model_format":"gguf","model_family":"llama",` +
		`"model_families":["llama","clip"],"model_type":"3.2B","file_type":"Q4_K_M","capabilities":["completion","tools"],` +
		`"context_length":131072,"requires":"0.6.2","architecture":"amd64","os":"linux"}`)}
	layers := []blob{
		{"application/vnd.ollama.image.model", []byte("GGUF\x03\x00\x00\x00weights")},
		{"application/vnd.ollama.image.license", []byte("LLAMA 3.2 COMMUNITY LICENSE AGREEMENT\n")},
		{"application/vnd.ollama.image.template", []byte("{{ if .System }}<|start_header_id|>system{{ end }}")},
		{"application/vnd.ollama.image.system", []byte("You are a helpful assistant.")},
		{"application/vnd.ollama.image.params", []byte(`{"stop":["<|eot_id|>","<|eom_id|>"],"temperature":0.6}`)},
	}
	putBlobs(fx.h, name, append([]blob{cfg}, layers...)...)
	if r, err := pushManifest(fx.h, name, "3b", TypeModel, manifestOf(cfg, layers)); err != nil || r.Code != http.StatusCreated {
		t.Fatalf("push: %v %v", err, r)
	}
	d, ok := fx.describe(name, "3b")
	if !ok {
		t.Fatal("no data for the tag")
	}
	md := d.Metadata
	if md["kind"] != "model" {
		t.Errorf("kind = %v", md["kind"])
	}
	wantFacts := `[{"key":"parameters","value":"3.2B","plain":true},{"key":"quantization","value":"Q4_K_M","plain":true},` +
		`{"key":"format","value":"GGUF","plain":true},{"key":"architecture","value":"llama","plain":true},` +
		`{"key":"capabilities","value":"completion, tools"},{"key":"contextSize","value":"131072"},` +
		`{"key":"families","value":"llama, clip"},{"key":"requires","value":"0.6.2"}]`
	if got := asJSON(t, md[memberModelFacts]); got != wantFacts {
		t.Errorf("modelFacts = %s\nwant %s", got, wantFacts)
	}
	var texts []viewText
	if err := json.Unmarshal([]byte(asJSON(t, md[memberTexts])), &texts); err != nil {
		t.Fatal(err)
	}
	var roles []string
	for _, x := range texts {
		roles = append(roles, x.Role)
	}
	if strings.Join(roles, ",") != "template,system,license" || texts[1].Text != "You are a helpful assistant." || texts[0].Truncated {
		t.Errorf("texts = %+v, want the template, the system prompt and the licence in the order of the sections", texts)
	}
	if got := asJSON(t, md[memberParams]); got != `[{"key":"stop","values":["<|eot_id|>","<|eom_id|>"]},{"key":"temperature","values":["0.6"]}]` {
		t.Errorf("params = %s", got)
	}
	if got := asJSON(t, md["layers"]); !strings.Contains(got, `"role":"model"`) || !strings.Contains(got, `"role":"params"`) {
		t.Errorf("layers = %s, want each by its role", got)
	}
	if len(d.ContentPaths) != 5 || d.ContentPaths[0] != BlobPath(name, cfg.digest()) || !slices.Contains(d.ContentMetadata, memberModelFacts) {
		t.Errorf("content = %v %v, want the config and the four text layers", d.ContentMetadata, d.ContentPaths)
	}
}

// TestR_OLL_018_ALongTextLayerIsShownInPartAndAListByItsChildren: a template above 256 KiB is cut at the bound and says so with its whole
// size; a model list names its children by runner and format, and nothing of a blob.
func TestR_OLL_018_ALongTextLayerIsShownInPartAndAListByItsChildren(t *testing.T) {
	fx := newFixture(t)
	const name = "team/long"
	cfg := blob{"application/vnd.docker.container.image.v1+json", []byte(`{"model_format":"gguf"}`)}
	layers := []blob{{"application/vnd.ollama.image.template", []byte(strings.Repeat("x", maxTextBytes+10))}}
	putBlobs(fx.h, name, append([]blob{cfg}, layers...)...)
	child := manifestOf(cfg, layers)
	if r, err := pushManifest(fx.h, name, "1", TypeModel, child); err != nil || r.Code != http.StatusCreated {
		t.Fatalf("push: %v %v", err, r)
	}
	d, _ := fx.describe(name, "1")
	texts, _ := d.Metadata[memberTexts].([]viewText)
	if len(texts) != 1 || !texts[0].Truncated || len(texts[0].Text) != maxTextBytes || texts[0].Size != maxTextBytes+10 {
		t.Fatalf("texts = %d entries, want the template cut at %d bytes of %d", len(texts), maxTextBytes, maxTextBytes+10)
	}
	if got := asJSON(t, d.Metadata[memberModelFacts]); got != `[{"key":"format","value":"GGUF","plain":true}]` {
		t.Errorf("modelFacts = %s, want the one fact the config names", got)
	}

	fx.h.PutItem(BlobPath(name, digest(child)), blobContentType, child)
	list := listOf(child)
	if r, err := pushManifest(fx.h, name, "all", TypeList, list); err != nil || r.Code != http.StatusCreated {
		t.Fatalf("push list: %v %v", err, r)
	}
	d, _ = fx.describe(name, "all")
	if d.Metadata["kind"] != "list" || d.ContentPaths != nil {
		t.Errorf("kind = %v, content paths %v", d.Metadata["kind"], d.ContentPaths)
	}
	if got := asJSON(t, d.Metadata["children"]); got != `[{"digest":"`+digest(child)+`","mediaType":"`+TypeModel+`","runner":"llamarunner","format":"gguf"}]` {
		t.Errorf("children = %s", got)
	}

	// The size the screens show is the model's, not the tag file's: the manifest with its config and layers, and a list's children too.
	vs, _, err := fx.h.Packages().Versions(t.Context(), fx.h.Ref(), name)
	if err != nil {
		t.Fatal(err)
	}
	asked := make([]formats.ViewVersion, 0, len(vs))
	want := map[string]int64{"1": int64(len(child) + len(cfg.data) + len(layers[0].data))}
	want["all"] = int64(len(list)) + want["1"]
	for _, v := range vs {
		asked = append(asked, formats.ViewVersion{ID: v.ID, Package: name, Version: v.Version})
	}
	sizes, err := New().ViewSizes(t.Context(), fx.h, asked)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		if got := sizes[v.ID]; got.Bytes != want[v.Version] || got.Partial || got.Unknown {
			t.Errorf("size of %s = %+v, want %d bytes", v.Version, got, want[v.Version])
		}
	}
}

// TestR_OLL_018_AModelsPageReadsAtMostEightTexts: of a model with more texts than the page reads, the first eight in the order of the
// page's sections are read, the licences last, and the others are named by their number; the parameters are among the eight; texts whose sizes come to more
// than 1 MiB end the read before the eighth; and a model of five texts has all of them and no number. Unit, milliseconds; layers of one
// byte, and one body of 256 KiB and a few bytes five times.
func TestR_OLL_018_AModelsPageReadsAtMostEightTexts(t *testing.T) {
	const license, params = "application/vnd.ollama.image.license", "application/vnd.ollama.image.params"
	template, system := blob{"application/vnd.ollama.image.template", []byte("t")}, blob{"application/vnd.ollama.image.system", []byte("s")}
	ones := make([]blob, 200)
	for i := range ones {
		ones[i] = blob{license, []byte{byte(i)}}
	}
	long := make([]blob, 5)
	for i := range long {
		long[i] = blob{license, []byte(strings.Repeat("x", maxTextBytes+i))}
	}
	temperature := blob{params, []byte(`{"temperature":1}`)}
	cfg := blob{"application/vnd.docker.container.image.v1+json", []byte(`{"model_format":"gguf"}`)}
	for _, c := range []struct {
		name   string
		layers []blob
		read   []blob
		left   any
	}{
		{"many", ones, ones[:8], 192},
		{"params-behind", append(slices.Clone(ones), temperature), append([]blob{temperature}, ones[:7]...), 193},
		{"params-within", append([]blob{ones[0], temperature}, ones[1:]...), append([]blob{temperature}, ones[:7]...), 193},
		{"system-behind", append(slices.Clone(ones[:8]), system), append([]blob{system}, ones[:7]...), 1},
		{"all-behind", append(slices.Clone(ones[:8]), system, temperature, template), append([]blob{temperature, template, system}, ones[:5]...), 3},
		{"long-system-behind", append(slices.Clone(long), system), append([]blob{system}, long[:3]...), 2},
		{"long", long, long[:4], 1},
		{"long-params-behind", append(slices.Clone(long), temperature), append([]blob{temperature}, long[:3]...), 2},
		{"five", append(slices.Clone(ones[:4]), temperature), append([]blob{temperature}, ones[:4]...), nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			fx := newFixture(t)
			name := "team/" + c.name
			putBlobs(fx.h, name, append([]blob{cfg}, c.layers...)...)
			if r, err := pushManifest(fx.h, name, "1", TypeModel, manifestOf(cfg, c.layers)); err != nil || r.Code != http.StatusCreated {
				t.Fatalf("push: %v %v", err, r)
			}
			d, _ := fx.describe(name, "1")
			want := make([]string, 0, len(c.read))
			for _, b := range c.read {
				want = append(want, BlobPath(name, b.digest()))
			}
			got := slices.Clone(fx.twin.filePaths[2:]) // after the tag's manifest and the config
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("read %d texts, want the %d the page shows", len(got), len(want))
			}
			if left := d.Metadata["moreTexts"]; left != c.left {
				t.Errorf("moreTexts = %v, want %v", left, c.left)
			}
			if _, ok := d.Metadata[memberParams]; ok != slices.ContainsFunc(c.layers, func(b blob) bool { return b.mediaType == params }) {
				t.Errorf("params = %v, want the model's", d.Metadata[memberParams])
			}
			texts, _ := d.Metadata[memberTexts].([]viewText)
			roles := make([]string, 0, len(texts))
			for _, x := range texts {
				roles = append(roles, x.Role)
			}
			for _, role := range []string{"template", "system"} {
				has := func(b blob) bool { return b.mediaType == layerTypePrefix+role }
				if slices.Contains(roles, role) != slices.ContainsFunc(c.layers, has) {
					t.Errorf("the page shows the texts %v, want the model's %s among them", roles, role)
				}
			}
		})
	}
}

// TestR_OLL_018_TheTextsOfAPageAreChargedToTheMemoryGuard: what a page reads of a model's texts is charged to the request before it is
// read, its parameters by the values they hold, and stays charged until the request ends; a replica without room reads none. Unit,
// milliseconds; bytes.
func TestR_OLL_018_TheTextsOfAPageAreChargedToTheMemoryGuard(t *testing.T) {
	const name = "team/charged"
	cfg, layers := model("a")
	params := []byte(`{"stop":["a","b"]}`)
	layers = append(layers, blob{"application/vnd.ollama.image.params", params})
	fx := newFixture(t)
	putBlobs(fx.h, name, append([]blob{cfg}, layers...)...)
	m, err := Parse(manifestOf(cfg, layers), TypeModel)
	if err != nil {
		t.Fatal(err)
	}
	v := formats.ViewVersion{Package: name, Version: "1"}
	c := &charger{}
	if _, err := textsOf(workmem.With(t.Context(), c), fx.twin, v, m); err != nil {
		t.Fatal(err)
	}
	template := int64(len(layers[1].data))
	if want := []int64{2 * template, 2 * int64(len(params)), workmem.JSONCost(params)}; !slices.Equal(c.asked, want) || c.held != want[0]+want[1]+want[2] {
		t.Errorf("charged %v and held %d, want %v, all of it held", c.asked, c.held, want)
	}
	fx.twin.filePaths = nil
	if _, err := textsOf(workmem.With(t.Context(), &charger{refuse: true}), fx.twin, v, m); !untrusted.NoRoom(err) || len(fx.twin.filePaths) != 0 {
		t.Errorf("without room: %v after %d reads, want the memory guard's refusal and no read", err, len(fx.twin.filePaths))
	}
}

// TestR_OLL_018_ARemotesFetchedTagHasTheModelPage: a tag a remote fetched is a version of the screens under a negative ID
// (ollama_remote_tags, migration 00245). The page reads its manifest from the tag's entry and its config and text layers from the remote's
// items, each by that ID, and its size is the model's, as a pushed tag's; its key is the one the view gives every tag, which the migration
// writes in SQL. Milliseconds; bytes.
func TestR_OLL_018_ARemotesFetchedTagHasTheModelPage(t *testing.T) {
	h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Remote, Data: newTwin(), Resolver: proceedResolver{}})
	tw := bind(h)
	const name, tag, id = "library/smollm2", "135m", -7
	cfg, layers := model(tag)
	body := manifestOf(cfg, layers)
	putBlobs(h, name, append([]blob{cfg}, layers...)...)
	m, err := Parse(body, TypeModel)
	if err != nil {
		t.Fatal(err)
	}
	if err := tw.PutManifest(t.Context(), nil, manifestInput(1, name, m)); err != nil {
		t.Fatal(err)
	}
	tw.listTag(id, name, tag, body)

	ref := h.Ref()
	v := formats.ViewVersion{ID: id, Repo: formats.RepoRef{Name: ref.Name, Class: formats.Remote, Format: ref.Format}, Package: name, Version: tag}
	got, err := viewAdapter{}.Describe(t.Context(), h, []formats.ViewVersion{v}, formats.ViewDetails|formats.ViewFacts, nil)
	if err != nil {
		t.Fatal(err)
	}
	d, ok := got[v.ID]
	if !ok || d.Metadata["kind"] != "model" {
		t.Fatalf("data = %v %v, want the model's page", ok, d.Metadata)
	}
	if d.ContentKey != "manifest "+m.Digest || d.Incomplete {
		t.Errorf("content key %q, incomplete %v: want the manifest's digest of a tag that holds its blobs", d.ContentKey, d.Incomplete)
	}
	if got := asJSON(t, d.Metadata[memberModelFacts]); !strings.Contains(got, `"value":"llama"`) {
		t.Errorf("modelFacts = %s, want the config's family", got)
	}
	if texts, _ := d.Metadata[memberTexts].([]viewText); len(texts) != 1 || texts[0].Role != "template" || texts[0].Text != string(layers[1].data) {
		t.Errorf("texts = %+v, want the template", texts)
	}
	for _, asked := range tw.fileVersions {
		if asked != id {
			t.Errorf("a file was read by the version ID %d, want %d", asked, id)
		}
	}

	sizes, err := New().ViewSizes(t.Context(), h, []formats.ViewVersion{v})
	if want := int64(len(body) + len(cfg.data) + len(layers[0].data) + len(layers[1].data)); err != nil || sizes[v.ID].Bytes != want {
		t.Errorf("size = %+v %v, want %d: the manifest with its config and layers", sizes, err, want)
	}
	if k := (viewAdapter{}).SortKey(tag); string(k) != "\x00"+tag+"\x00\x01" {
		t.Errorf("SortKey(%q) = %x, want 0x00, the tag and 0x00 0x01 as 00245 writes it", tag, k)
	}
}

// TestR_OLL_018_ATagWithoutTheBlobsItsPageReadsIsIncomplete: a remote's tag whose client fetched the manifest without its template, or
// without its config, names the manifest's content and is incomplete, so the page takes the facts from another copy of the same
// manifest (api-and-ui.md R-API-029, ADR-805); the model layer, which the page never reads, does not count. Milliseconds; bytes.
func TestR_OLL_018_ATagWithoutTheBlobsItsPageReadsIsIncomplete(t *testing.T) {
	cfg, layers := model("135m")
	for _, c := range []struct {
		name   string
		stored []blob
	}{
		{"no template", []blob{cfg, layers[0]}},
		{"no config", []blob{layers[0], layers[1]}},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Remote, Data: newTwin(), Resolver: proceedResolver{}})
			tw := bind(h)
			const name, tag, id = "library/smollm2", "135m", -7
			body := manifestOf(cfg, layers)
			putBlobs(h, name, c.stored...)
			m, err := Parse(body, TypeModel)
			if err != nil {
				t.Fatal(err)
			}
			tw.listTag(id, name, tag, body)
			ref := h.Ref()
			v := formats.ViewVersion{ID: id, Repo: formats.RepoRef{Name: ref.Name, Class: formats.Remote, Format: ref.Format}, Package: name, Version: tag}
			got, err := viewAdapter{}.Describe(t.Context(), h, []formats.ViewVersion{v}, formats.ViewDetails|formats.ViewFacts, nil)
			if err != nil {
				t.Fatal(err)
			}
			if d := got[v.ID]; d.ContentKey != "manifest "+m.Digest || !d.Incomplete {
				t.Errorf("content key %q, incomplete %v: want the manifest's digest of an incomplete copy", d.ContentKey, d.Incomplete)
			}
		})
	}
}

// TestR_OLL_018_ACloudModelsPageNamesWhereItRunsAndNoSize: a remote's tag of a cloud model (glm-5.4:cloud as registry.ollama.ai serves
// it, a config of 302 bytes and no layer) names on its page the host it runs at, as content of its config, and shows no size, never the
// config's bytes (Q-OLL-66). A small model with a layer keeps its size. Milliseconds; the recorded manifest and config.
func TestR_OLL_018_ACloudModelsPageNamesWhereItRunsAndNoSize(t *testing.T) {
	h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Remote, Data: newTwin(), Resolver: proceedResolver{}})
	tw := bind(h)
	const name, tag, id = "library/glm-5.4", "cloud", -9
	body, config := readTestdata(t, "registry-ollama-glm-5.4-cloud.json"), readTestdata(t, "registry-ollama-glm-5.4-cloud-config.json")
	putBlobs(h, name, blob{"application/vnd.docker.container.image.v1+json", config})
	m, err := Parse(body, TypeModel)
	if err != nil {
		t.Fatal(err)
	}
	if err := tw.PutManifest(t.Context(), nil, manifestInput(1, name, m)); err != nil {
		t.Fatal(err)
	}
	tw.listTag(id, name, tag, body)
	ref := h.Ref()
	v := formats.ViewVersion{ID: id, Repo: formats.RepoRef{Name: ref.Name, Class: formats.Remote, Format: ref.Format}, Package: name, Version: tag}
	got, err := viewAdapter{}.Describe(t.Context(), h, []formats.ViewVersion{v}, formats.ViewDetails|formats.ViewFacts, nil)
	if err != nil {
		t.Fatal(err)
	}
	d := got[v.ID]
	if c := asJSON(t, d.Metadata[memberCloud]); c != `{"host":"ollama.com","model":"glm-5.4"}` {
		t.Errorf("cloud = %s, want the host and the model", c)
	}
	if !slices.Contains(d.ContentMetadata, memberCloud) || !slices.Contains(d.ContentPaths, BlobPath(name, m.Config.Digest)) {
		t.Errorf("content %v %v, want cloud as the config's content", d.ContentMetadata, d.ContentPaths)
	}
	if sizes, err := New().ViewSizes(t.Context(), h, []formats.ViewVersion{v}); err != nil || !sizes[v.ID].Unknown || sizes[v.ID].Bytes != 0 {
		t.Errorf("size = %+v %v, want none", sizes, err)
	}

	const small, smallID = "1b", -10
	cfg, layers := model(small)
	putBlobs(h, name, append([]blob{cfg}, layers...)...)
	sm := manifestOf(cfg, layers)
	mm, err := Parse(sm, TypeModel)
	if err != nil {
		t.Fatal(err)
	}
	if err := tw.PutManifest(t.Context(), nil, manifestInput(1, name, mm)); err != nil {
		t.Fatal(err)
	}
	tw.listTag(smallID, name, small, sm)
	sv := formats.ViewVersion{ID: smallID, Repo: v.Repo, Package: name, Version: small}
	if sizes, err := New().ViewSizes(t.Context(), h, []formats.ViewVersion{sv}); err != nil || sizes[sv.ID].Unknown || sizes[sv.ID].Bytes == 0 {
		t.Errorf("size of a small model with a layer = %+v %v, want its bytes", sizes, err)
	}
}
