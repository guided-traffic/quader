package oci

import (
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// A model's facts on the version page (formats/oci.md R-OCI-048, api-and-ui.md R-UI-287, Q-UI-2001). The facts are content of the config
// blob, read for a caller who may read it (Q-OCI-273), as the configurations are: the member modelFacts lists them in the order of the
// table of R-OCI-048, each a key the screens name and the config's text; the first four keys (parameters, quantisation, format,
// architecture) are the plain path's and carry plain. A fact the model does not name is left out.

// memberModelFacts is the member of a version's metadata that lists a model's facts for the screens.
const memberModelFacts = "modelFacts"

// modelFact is one fact of a model: its key, its value as the config states it, and whether it stands on the plain path.
type modelFact struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Plain bool   `json:"plain,omitempty"`
}

// modelConfigOf is the model config of a tag: its own manifest's, else its first platform's (an index of KitOps); nil for none read.
func modelConfigOf(tf rows.TagFacts) *rows.ModelConfig {
	src := &tf.Image
	if p := firstPlatform(tf); p != nil {
		src = p
	}
	if cf := imageConfigOf(src.ConfigFacts); cf != nil {
		return cf.Model
	}
	return nil
}

// modelFactsOf lists the facts of a tag's model in the order of R-OCI-048; the time it was created only where the annotations name none
// (the version's facts show theirs).
func modelFactsOf(tf rows.TagFacts, given map[string]string) []modelFact {
	m := modelConfigOf(tf)
	if m == nil {
		return nil
	}
	contextSize := ""
	if m.ContextSize > 0 {
		contextSize = strconv.FormatInt(m.ContextSize, 10)
	}
	created := m.Created
	if given["created"] != "" {
		created = ""
	}
	var c rows.ModelCapabilities
	if m.Capabilities != nil {
		c = *m.Capabilities
	}
	all := []modelFact{
		{Key: "parameters", Value: m.Parameters, Plain: true},
		{Key: "quantization", Value: m.Quantization, Plain: true},
		{Key: "format", Value: m.Format, Plain: true},
		{Key: "architecture", Value: m.Architecture, Plain: true},
		{Key: "contextSize", Value: contextSize},
		{Key: "precision", Value: m.Precision},
		{Key: "inputTypes", Value: strings.Join(c.InputTypes, ", ")},
		{Key: "outputTypes", Value: strings.Join(c.OutputTypes, ", ")},
		{Key: "toolUsage", Value: boolFact(c.ToolUsage)},
		{Key: "reasoning", Value: boolFact(c.Reasoning)},
		{Key: "languages", Value: strings.Join(c.Languages, ", ")},
		{Key: "name", Value: m.Name},
		{Key: "family", Value: m.Family},
		{Key: "version", Value: m.Version},
		{Key: "vendor", Value: m.Vendor},
		{Key: "created", Value: created},
	}
	out := make([]modelFact, 0, len(all))
	for _, f := range all {
		if f.Value = strings.TrimSpace(f.Value); f.Value != "" {
			out = append(out, f)
		}
	}
	return out
}

func boolFact(b *bool) string {
	if b == nil {
		return ""
	}
	return strconv.FormatBool(*b)
}

// modelLabels are a model's description, licences and links under the keys of the image specification (R-OCI-048), for what the
// manifest's annotations leave, as a chart's Chart.yaml gives its own (chartLabels).
func modelLabels(m *rows.ModelConfig) map[string]string {
	return map[string]string{
		"org.opencontainers.image.description":   m.Description,
		"org.opencontainers.image.documentation": m.DocURL,
		"org.opencontainers.image.source":        m.SourceURL,
		"org.opencontainers.image.licenses":      strings.Join(m.Licenses, ", "),
	}
}
