package v1

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestEveryFormatsProbeHintCodeIsInTheAPIEnum: the codes a format's ProbeHinter answers (the constants Hint* of its probe_hint.go) are
// the enum of UpstreamTestResult.hint.code, which the screens say in their language (ADR-329): a code of a new format that the
// document does not list fails here, and so does a listed code no format answers. Milliseconds, the sources.
func TestEveryFormatsProbeHintCodeIsInTheAPIEnum(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "formats", "*", "probe_hint.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no probe_hint.go of a format: %v", err)
	}
	var codes []string
	for _, f := range files {
		file, err := parser.ParseFile(token.NewFileSet(), f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.CONST {
				continue
			}
			for _, s := range g.Specs {
				v := s.(*ast.ValueSpec)
				for i, n := range v.Names {
					if !strings.HasPrefix(n.Name, "Hint") || i >= len(v.Values) {
						continue
					}
					if lit, ok := v.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
						c, _ := strconv.Unquote(lit.Value)
						codes = append(codes, c)
					}
				}
			}
		}
	}
	var doc struct {
		Components struct {
			Schemas struct {
				UpstreamTestResult struct {
					Properties struct {
						Hint struct {
							Properties struct {
								Code struct {
									Enum []string `yaml:"enum"`
								} `yaml:"code"`
							} `yaml:"properties"`
						} `yaml:"hint"`
					} `yaml:"properties"`
				} `yaml:"UpstreamTestResult"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(EmbeddedYAML(), &doc); err != nil {
		t.Fatal(err)
	}
	enum := slices.Sorted(slices.Values(doc.Components.Schemas.UpstreamTestResult.Properties.Hint.Properties.Code.Enum))
	slices.Sort(codes)
	if !slices.Equal(codes, enum) {
		t.Fatalf("the formats answer the hint codes %v, UpstreamTestResult.hint.code lists %v: the two are one list", codes, enum)
	}
}
