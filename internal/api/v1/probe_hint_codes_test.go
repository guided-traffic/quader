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
)

// TestEveryFormatsProbeHintCodeIsInTheAPIEnum: the codes a format's ProbeHinter answers (the constants Hint* of its probe_hint.go) are
// the formats' hints that ConnectionTestStage.reason lists, a reason of the upstream test's stage format, which the screens say in
// their language (ADR-329, R-UI-288): a code of a new format that the document does not list fails here, and so does a listed code no
// format answers. Milliseconds, the sources.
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
				ConnectionTestStage struct {
					Properties struct {
						Reason struct {
							Description string `yaml:"description"`
						} `yaml:"reason"`
					} `yaml:"properties"`
				} `yaml:"ConnectionTestStage"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	decodeEmbedded(t, &doc)
	_, hints, ok := strings.Cut(doc.Components.Schemas.ConnectionTestStage.Properties.Reason.Description, "the format's sentence naming the address asked:")
	if !ok {
		t.Fatal("ConnectionTestStage.reason does not list the formats' hints")
	}
	var listed []string
	for i, part := range strings.Split(hints, "`") {
		if i%2 == 1 {
			listed = append(listed, part)
		}
	}
	slices.Sort(listed)
	slices.Sort(codes)
	if !slices.Equal(codes, listed) {
		t.Fatalf("the formats answer the hint codes %v, ConnectionTestStage.reason lists %v: the two are one list", codes, listed)
	}
}
