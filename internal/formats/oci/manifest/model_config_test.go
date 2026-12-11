package manifest

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

func modelConfig(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../testdata/models/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_OCI_048_ReadsAModelsConfig: the reader of a model's config reads each packaging's facts where it names them (Docker Hub's
// ai/smollm2 configs as Docker Hub serves them, and the configs of Model Runner v0.2, modctl v0.2.3 and kit pack as their sources write
// them); a string above 256 bytes is cut and marked, a list above 16 items cut and counted, a config of 2 MiB is not read (too-large), and
// a value of a type the producer would not write makes it unreadable. Unit, milliseconds, configs of a few hundred bytes.
func TestR_OCI_048_ReadsAModelsConfig(t *testing.T) {
	docker := ReadConfig(MediaTypeDockerModelConfigV01, modelConfig(t, "smollm2-latest.config.json"))
	if m := docker.Model; docker.Kind != rows.ConfigModel || m == nil || m.Packaging != PackagingDocker || m.Parameters != "361.82 M" ||
		m.Quantization != "IQ2_XXS/Q4_K_M" || m.Format != "gguf" || m.Architecture != "llama" || m.Created != "2025-03-24T12:49:41.576435+01:00" {
		t.Errorf("ai/smollm2:latest: %+v %+v", docker, docker.Model)
	}
	v02 := ReadConfig(MediaTypeDockerModelConfigV02, modelConfig(t, "docker-v02.config.json")).Model
	if v02 == nil || v02.ContextSize != 2048 || v02.Parameters != "135 M" || v02.Omitted != nil {
		t.Errorf("Model Runner v0.2 (its gguf map not read): %+v", v02)
	}
	pack := ReadConfig(MediaTypeModelPackConfig, modelConfig(t, "smollm2-360m.config.json")).Model
	if pack == nil || pack.Packaging != PackagingModelPack || pack.Format != "gguf" || fmt.Sprint(pack.Licenses) != "[Apache-2.0]" || pack.Parameters != "" {
		t.Errorf("ai/smollm2:360m: %+v", pack)
	}
	cnai := ReadConfig(MediaTypeModelPackConfigFirst, modelConfig(t, "modctl-cnai.config.json")).Model
	if cnai == nil || cnai.Parameters != "135m" || cnai.Quantization != "q4_k_m" || cnai.Precision != "int4" || cnai.Architecture != "transformer" ||
		cnai.Name != "quader-tiny" || cnai.Family != "llama" || cnai.Vendor != "Example" || cnai.DocURL != "https://example.com/docs" ||
		cnai.Capabilities == nil || fmt.Sprint(cnai.Capabilities.Languages) != "[en de]" || cnai.Capabilities.ToolUsage == nil ||
		!*cnai.Capabilities.ToolUsage || cnai.Capabilities.Reasoning == nil || *cnai.Capabilities.Reasoning {
		t.Errorf("modctl v0.2.3: %+v %+v", cnai, cnai.Capabilities)
	}
	kit := ReadConfig(MediaTypeKitOpsConfig, modelConfig(t, "kitops.config.json")).Model
	if kit == nil || kit.Packaging != PackagingKitOps || kit.Name != "tiny" || kit.Format != "gguf" || kit.Version != "1.0" ||
		kit.Description != "A model of 112 bytes." || fmt.Sprint(kit.Licenses) != "[MIT Apache-2.0]" || len(kit.Files) != 2 ||
		kit.Files[0].Path != "model" || kit.Files[1].Path != "README.md" {
		t.Errorf("kit pack: %+v", kit)
	}

	long := strings.Repeat("ü", 200)
	cut := ReadConfig(MediaTypeModelPackConfig, []byte(`{"descriptor":{"description":"`+long+`","licenses":["a","b","c","d","e","f","g","h","i","j","k","l","m","n","o","p","q","r"]},"config":{}}`)).Model
	if cut == nil || len(cut.Description) > MaxModelString || !strings.HasPrefix(long, cut.Description) || len(cut.Licenses) != MaxModelList ||
		cut.Omitted == nil || !cut.Omitted.Cut || cut.Omitted.Other != 2 {
		t.Errorf("a long string and a long list: %d bytes, %d licences, %+v", len(cut.Description), len(cut.Licenses), cut.Omitted)
	}
	if big := ReadConfig(MediaTypeDockerModelConfigV01, []byte(`{"config":{"format":"`+strings.Repeat("x", 2<<20)+`"}}`)); big.Unreadable != rows.UnreadableTooLarge || big.Model != nil {
		t.Errorf("a config of 2 MiB: %+v", big)
	}
	for _, tc := range []struct{ mediaType, doc string }{
		{MediaTypeDockerModelConfigV01, `{"config":{"parameters":361}}`},
		{MediaTypeDockerModelConfigV02, `{"config":{"context_size":"2048"}}`},
		{MediaTypeModelPackConfig, `{"config":{"capabilities":{"toolUsage":"yes"}},"descriptor":{}}`},
		{MediaTypeModelPackConfigFirst, `{"descriptor":{"licenses":"MIT"}}`},
		{MediaTypeKitOpsConfig, `{"package":{},"model":{"path":7}}`},
		{MediaTypeKitOpsConfig, `{"code":{"path":"src"}}`},
		{MediaTypeDockerModelConfigV01, `{"config":{"format":"gguf","Format":"safetensors"}}`},
	} {
		if got := ReadConfig(tc.mediaType, []byte(tc.doc)); got.Kind != rows.ConfigModel || got.Unreadable != rows.UnreadableInvalid || got.Model != nil {
			t.Errorf("%s as %s: %+v", tc.doc, tc.mediaType, got)
		}
	}
}
