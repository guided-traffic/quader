package ollama

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_OLL_016_ATagsPagesRowTellsItsFacts: a row of ollama.com's page gives the size it shows in bytes of decimal units, the mark MLX, the
// context window, the inputs and the cut digest, from either of its two forms and whatever its markup; what a row does not say in a known
// form stays unknown and the tag stays. Microseconds; the pages of three models recorded on 2026-12-20 and cut to 2 to 4 KB.
func TestR_OLL_016_ATagsPagesRowTellsItsFacts(t *testing.T) {
	text, both := []string{"text"}, []string{"text", "image"}
	for name, want := range map[string][]pageTag{
		"library/muse-glimmer-1.5": {
			{Tag: "latest", Cut: "f43e38a7abe8", Size: 19e9, Context: "1M", Inputs: both},
			{Tag: "30b", Cut: "f43e38a7abe8", Size: 19e9, Context: "1M", Inputs: both},
			{Tag: "30b-gguf-bf16", Cut: "f768d50e1b7a", Size: 65e9, Context: "1M", Inputs: both},
			{Tag: "30b-mlx-bf16", Cut: "5025d318a817", Size: 65e9, MLX: true, Context: "1M", Inputs: both},
			{Tag: "30b-nvfp4", Cut: "4cf00de1d524", Size: 19e9, MLX: true, Context: "1M", Inputs: both},
			{Tag: "30b-q4_k", Cut: "3f2693b5ab12", Size: 19e9, Context: "1M", Inputs: both},
		},
		"library/gpt-oss": {
			{Tag: "latest", Cut: "f38aa0c53da5", Size: 14e9, Context: "128K", Inputs: text},
			{Tag: "20b", Cut: "f38aa0c53da5", Size: 14e9, Context: "128K", Inputs: text},
			{Tag: "120b", Cut: "714d86958b6e", Size: 65e9, Context: "128K", Inputs: text},
			{Tag: "20b-cloud", Cut: "875e8e3a629a", Context: "128K", Inputs: text},
			{Tag: "120b-cloud", Cut: "569662207105", Context: "128K", Inputs: text},
		},
		// An image model in safetensors: no mark, and a dash for the context window.
		"x/z-image-turbo": {
			{Tag: "latest", Cut: "77b78ce4e883", Size: 13e9, Inputs: text},
			{Tag: "fp8", Cut: "77b78ce4e883", Size: 13e9, Inputs: text},
			{Tag: "bf16", Cut: "a9a017f804f2", Size: 33e9, Inputs: text},
		},
	} {
		file := "ollama-com-" + strings.ReplaceAll(strings.TrimPrefix(name, "library/"), "/", "-") + "-tags.html"
		if got := tagsOfPage(readTestdata(t, file), name); !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %+v\nwant %+v", name, got, want)
		}
	}

	link := func(tag string) string { return `<a href="/team/m:` + tag + `">m:` + tag + `</a>` }
	for row, want := range map[string]pageTag{
		link("a") + `<p>638MB</p>`:                                    {Tag: "a", Size: 638e6},
		link("a") + `<p>5.2 GB</p>`:                                   {Tag: "a", Size: 5200e6},
		link("a") + `<p>19 gigabytes</p><p>many context window</p>`:   {Tag: "a"},
		link("a") + `<p>0123456789ab</p><p>MLX</p>`:                   {Tag: "a", Cut: "0123456789ab"}, // a word after the digest is no mark
		link("a") + `<p>MLX</p>` + link("a") + `<p>0123456789ab</p>`:  {Tag: "a", Cut: "0123456789ab"}, // nor one no digest follows
		link("a") + strings.Repeat("<p> </p>", 2<<10) + `<p>1GB</p>`:  {Tag: "a"},                      // past a row's bound
		link("a") + `<p>1GB</p>` + link("a") + `<p>2GB</p>`:           {Tag: "a", Size: 1e9},
		link("a") + `<script>if (a > "19GB") {}</script`:              {Tag: "a"},
		link("a") + `<p>99999999999GB</p><p>0123456789abcdef</p>text`: {Tag: "a"},
	} {
		if got := tagsOfPage([]byte(row), "team/m"); len(got) != 1 || !reflect.DeepEqual(got[0], want) {
			t.Errorf("%.90s = %+v, want %+v", row, got, want)
		}
	}
}

// ollamaPage writes a tags page of the model team/m in the shape of ollama.com's rows; a row is the tag, its manifest, and the words of
// its size and its mark.
func ollamaPage(rows ...[4]string) []byte {
	var b strings.Builder
	for _, r := range rows {
		mark := ""
		if r[3] != "" {
			mark = "<span>" + r[3] + "</span>"
		}
		size := ""
		if r[2] != "" {
			size = r[2] + " • "
		}
		fmt.Fprintf(&b, `<a href="/team/m:%s"><span>m:%s</span>%s<span>%s</span> • %s128K context window • <span>Text input • yesterday</span></a>`,
			r[0], r[0], mark, cutOf(digest([]byte(r[1]))), size)
	}
	return []byte(b.String())
}

// formatModel is a small model whose manifest names a runner and a format, its blobs' bytes in size.
func formatModel(seed, runner, format, media string) (manifest []byte, size int64) {
	cfg, layer := `{"model_format":"`+format+`"}`, "weights of "+seed
	body, _ := json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": TypeModel, "runner": runner, "format": format,
		"config": map[string]any{"mediaType": mediaImageConfig, "digest": digest([]byte(cfg)), "size": len(cfg)},
		"layers": []map[string]any{{"mediaType": media, "digest": digest([]byte(layer)), "size": len(layer)}},
	})
	return body, int64(len(cfg) + len(layer))
}

const mediaImageConfig = "application/vnd.docker.container.image.v1+json"

// TestR_OLL_016_ALookupSaysTheSizeAndTheFormatsOfEachTag: a lookup of a name says each tag's size and formats from the most exact place it
// read: a list's are its children's, read as blobs, and their sum is what a download stores; a tag whose manifest is another's shares what
// is known of it; a marked tag is MLX and an unmarked one unread says nothing of its format; every size from the page is a rounded one
// apart from the exact. The lookup reads the page once, the asked tag, and at most four more: the cloud tags first, then a list's
// children, then unmarked tags. Microseconds; models of some bytes, no network.
func TestR_OLL_016_ALookupSaysTheSizeAndTheFormatsOfEachTag(t *testing.T) {
	const name, page = "team/m", "https://ollama.com/team/m/tags"
	gguf, ggufSize := formatModel("q4", "llamacpp", "gguf", mediaModel)
	mlx, mlxSize := formatModel("nvfp4 of the list", "mlx", "safetensors", mediaTensor)
	bf16, bf16Size := formatModel("gguf-bf16", "", "", mediaModel) // an older manifest names no format: its layer does
	other, _ := formatModel("mlx-bf16", "mlx", "safetensors", mediaTensor)
	last, _ := formatModel("last", "llamacpp", "gguf", mediaModel)
	list, err := json.Marshal(map[string]any{"schemaVersion": 2, "mediaType": TypeList, "manifests": []map[string]any{
		{"mediaType": TypeModel, "digest": digest(mlx), "runner": "mlx", "format": "safetensors"},
		{"mediaType": TypeModel, "digest": digest(gguf), "runner": "llamacpp", "format": "gguf"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	cloud, cloudConfig := readTestdata(t, "registry-ollama-glm-5.4-cloud.json"), readTestdata(t, "registry-ollama-glm-5.4-cloud-config.json")
	blob := func(d string) string { return "https://registry.ollama.ai/v2/" + name + "/blobs/" + d }
	const cloudConfigDigest = "sha256:c928addf866ee7382e1031de6347496c25b849b86defbd91218b75ea98954916"
	ok := func(b []byte) *discover.Response { return &discover.Response{Status: http.StatusOK, Body: b} }
	docs := map[string][]byte{
		TagPath(name, "latest"): list, TagPath(name, "30b"): list, TagPath(name, "q4"): gguf, TagPath(name, "gguf-bf16"): bf16,
		TagPath(name, "mlx-bf16"): other, TagPath(name, "last"): last, TagPath(name, "cloud"): cloud,
	}
	blobs := map[string]*discover.Response{blob(digest(mlx)): ok(mlx), blob(digest(gguf)): ok(gguf), blob(cloudConfigDigest): ok(cloudConfig)}
	row := func(tag, manifest, size, mark string) [4]string { return [4]string{tag, manifest, size, mark} }
	rowsOf := [][4]string{
		row("latest", string(list), "19GB", ""), row("30b", string(list), "19GB", ""), row("gguf-bf16", string(bf16), "65GB", ""),
		row("mlx-bf16", string(other), "65GB", "MLX"), row("q4", string(gguf), "19GB", ""), row("last", string(last), "638MB", ""),
	}
	lookup := func(t *testing.T, tw *twin, rs [][4]string, name string) (map[string]discover.VersionFacts, []string) {
		t.Helper()
		f := New()
		f.Bind(formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: tw}), nil, nil)
		var asked []string
		pages := map[string]*discover.Response{page: ok(ollamaPage(rs...))}
		for u, r := range blobs {
			pages[u] = r
		}
		p, err := f.Remote().(formats.Catalogue).Package(context.Background(), holdingUpstream{siteUpstream{base: ollamaBase, pages: pages, docs: docs, asked: &asked}}, name, discover.VersionsRequest{Limit: 100, Lookup: true})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]discover.VersionFacts{}
		for _, v := range p.Versions {
			out[v.Version] = v
		}
		return out, asked
	}
	build := func(format string, size int64) discover.Build { return discover.Build{Format: format, Size: size} }
	both := []discover.Build{build("mlx", mlxSize), build("gguf", ggufSize)}
	check := func(t *testing.T, got discover.VersionFacts, size, approx int64, builds ...discover.Build) {
		t.Helper()
		if got.Size != size || got.SizeApprox != approx || !slices.Equal(got.Builds, builds) {
			t.Errorf("%s = size %d, about %d, builds %+v, want %d, %d, %+v", got.Version, got.Size, got.SizeApprox, got.Builds, size, approx, builds)
		}
	}

	t.Run("a list, its children and the tags", func(t *testing.T) {
		got, asked := lookup(t, newTwin(), rowsOf, name)
		check(t, got["latest"], mlxSize+ggufSize, 0, both...)
		check(t, got["30b"], mlxSize+ggufSize, 0, both...) // the same manifest, no request
		check(t, got["q4"], ggufSize, 0, build("gguf", ggufSize))
		check(t, got["gguf-bf16"], bf16Size, 0, build("gguf", bf16Size))
		check(t, got["mlx-bf16"], 0, 65e9, build("mlx", 0)) // marked: not read
		if v := got["q4"]; v.ContextWindow != "128K" || !slices.Equal(v.Inputs, []string{"text"}) {
			t.Errorf("q4's context window and inputs = %q %v", v.ContextWindow, v.Inputs)
		}
		want := []string{
			"GET " + page, "DOC " + TagPath(name, "latest"), "GET " + blob(digest(mlx)), "GET " + blob(digest(gguf)),
			"DOC " + TagPath(name, "gguf-bf16"), "DOC " + TagPath(name, "last"),
		}
		if !slices.Equal(asked, want) {
			t.Errorf("asked\n%v, want\n%v", asked, want)
		}
	})
	t.Run("the cloud tags spend the budget first", func(t *testing.T) {
		rs := slices.Clone(rowsOf)
		for i := range 3 {
			tag := fmt.Sprintf("%d-cloud", i)
			docs[TagPath(name, tag)] = cloud
			rs = append(rs, row(tag, tag, "", "")) // three stubs of digests of their own
		}
		got, asked := lookup(t, newTwin(), rs, name)
		if v := got["2-cloud"]; !slices.Equal(v.Flags, []string{flagCloud}) || v.Size != 0 || v.SizeApprox != 0 || v.Builds != nil {
			t.Errorf("a cloud tag = %+v", v)
		}
		// One read was left: the list's first child. The list's sum is not known, so its size is the page's, of one client's pull.
		check(t, got["latest"], 0, 19e9, build("mlx", mlxSize), build("gguf", 0))
		check(t, got["q4"], 0, 19e9, build("gguf", 0)) // the list's word of its child, which is q4's manifest
		check(t, got["gguf-bf16"], 0, 65e9)            // unread and unmarked: no word of its format
		if got["latest"].StoredApprox() != 38e9 {
			t.Errorf("a download of the list stores about %d bytes, want both builds", got["latest"].StoredApprox())
		}
		if n := len(asked); n != 1+1+3*2+1 {
			t.Errorf("%d requests: %v", n, asked)
		}
	})
	t.Run("a held tag needs no request", func(t *testing.T) {
		tw := newTwin()
		child := func(b []byte, size int64) rows.HeldChild {
			return rows.HeldChild{Digest: heldOf("", b).Digest, ContentSize: size}
		}
		held := heldOf("latest", list)
		held.Children = []rows.HeldChild{child(mlx, mlxSize), child(gguf, ggufSize)}
		tw.holdTag(name, held)
		q4 := heldOf("mlx-bf16", other)
		q4.ContentSize = 7
		tw.holdTag(name, q4)
		got, asked := lookup(t, tw, rowsOf[:1], name)
		check(t, got["latest"], mlxSize+ggufSize, 0, both...)
		if got["mlx-bf16"].Size == 0 || got["mlx-bf16"].Builds[0].Format != "mlx" {
			t.Errorf("a held model = %+v", got["mlx-bf16"])
		}
		if want := []string{"GET " + page}; !slices.Equal(asked, want) {
			t.Errorf("asked %v, want the page alone", asked)
		}
	})
	t.Run("a typed tag reads no page and tells no rounded size", func(t *testing.T) {
		got, asked := lookup(t, newTwin(), rowsOf, name+":30b")
		check(t, got["30b"], mlxSize+ggufSize, 0, both...)
		if len(got) != 1 || len(asked) != 3 || slices.Contains(asked, "GET "+page) {
			t.Errorf("%d tags, asked %v", len(got), asked)
		}
	})
}

// holdingUpstream is a siteUpstream that answers what a remote holds from the same documents, apart from the requests it records.
type holdingUpstream struct{ siteUpstream }

func (u holdingUpstream) Held(_ context.Context, path, _ string) ([]byte, bool, error) {
	b, ok := u.docs[path]
	return b, ok, nil
}

// TestR_OLL_016_TheFormatOfAModel: a manifest's format and runner decide, then its layers; safetensors is MLX only with Ollama's mlx
// runner; a word Quader does not know says nothing. Microseconds.
func TestR_OLL_016_TheFormatOfAModel(t *testing.T) {
	for _, tc := range []struct{ runner, format, media, want string }{
		{"llamacpp", "gguf", mediaTensor, "gguf"},
		{"mlx", "safetensors", mediaTensor, "mlx"},
		{"", "safetensors", mediaTensor, "safetensors"},
		{"", "", mediaTensor, "safetensors"},
		{"", "", mediaModel, "gguf"},
		{"mlx", "", "application/vnd.ollama.image.license", ""},
		{"", "onnx", "application/vnd.ollama.image.license", ""},
	} {
		body, _ := formatModel("x", tc.runner, tc.format, tc.media)
		m, err := Parse(body, TypeModel)
		if err != nil {
			t.Fatal(err)
		}
		if got := formatOf(m); got != tc.want {
			t.Errorf("runner %q, format %q, layer %s = %q, want %q", tc.runner, tc.format, tc.media, got, tc.want)
		}
	}
	// The words of a model's page.
	for _, tc := range []struct{ runner, format, want string }{
		{"llamacpp", "gguf", "GGUF"}, {"mlx", "safetensors", "MLX (safetensors)"}, {"", "safetensors", "Safetensors"}, {"", "onnx", "onnx"},
	} {
		if got := formatWord(tc.runner, tc.format); got != tc.want {
			t.Errorf("runner %q, format %q reads %q, want %q", tc.runner, tc.format, got, tc.want)
		}
	}
	// What is no text names nothing and refuses nothing.
	m, err := Parse([]byte(`{"schemaVersion":2,"runner":7,"format":["gguf"],"config":{"mediaType":"a/b","digest":"`+digest(nil)+`","size":0},"layers":[]}`), TypeModel)
	if err != nil || m.Runner != "" || m.Format != "" {
		t.Errorf("a manifest whose runner is a number: %+v %v", m, err)
	}
}
