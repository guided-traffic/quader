package tfprovider

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

// openapiSchema is the part of a schema of api/openapi.yaml the plan-time validators copy.
type openapiSchema struct {
	Pattern    string                   `yaml:"pattern"`
	MinLength  *int                     `yaml:"minLength"`
	MaxLength  *int                     `yaml:"maxLength"`
	Enum       []string                 `yaml:"enum"`
	Properties map[string]openapiSchema `yaml:"properties"`
}

func TestR_TFP_004_TheValidatorsAreTheDocuments(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Components struct {
			Schemas map[string]openapiSchema `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	s := doc.Components.Schemas
	in := s["ProjectInput"].Properties
	length := func(p *int) string {
		if p == nil {
			return "none"
		}
		return fmt.Sprint(*p)
	}
	for _, c := range []struct{ what, document, provider string }{
		{"the key's pattern", in["key"].Pattern, projectKeyPattern},
		{"the key's minimum", length(in["key"].MinLength), fmt.Sprint(projectKeyMin)},
		{"the key's maximum", length(in["key"].MaxLength), fmt.Sprint(projectKeyMax)},
		{"the display name's minimum", length(in["displayName"].MinLength), "1"},
		{"the display name's maximum", length(in["displayName"].MaxLength), fmt.Sprint(displayNameMax)},
		{"the description's maximum", length(in["description"].MaxLength), fmt.Sprint(descriptionMax)},
		{"the levels", fmt.Sprint(s["VisibilityLevel"].Enum), fmt.Sprint(visibilityLevels())},
		{"the roles", fmt.Sprint(s["ProjectRole"].Enum), fmt.Sprint(projectRoles())},
		{"the principal's maximum", length(s["MemberInput"].Properties["principal"].MaxLength), fmt.Sprint(principalMax)},
	} {
		if c.document != c.provider {
			t.Errorf("%s: the document says %s, the provider validates %s", c.what, c.document, c.provider)
		}
	}
}
