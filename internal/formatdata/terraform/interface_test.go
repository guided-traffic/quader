package terraform

import (
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
)

// TestR_TF_022_TheExtractorReadsRequiredVersion: a module version declares Terraform and OpenTofu by its root's required_version, the
// constraints of several terraform blocks joined as both clients read them; none declares none, and neither does a text go-version does
// not read (Q-TF-16, R-VULN-038). The stored interface reads back as written, and none is NULL. Strings; microseconds.
func TestR_TF_022_TheExtractorReadsRequiredVersion(t *testing.T) {
	both := func(c string) []runtimes.Need {
		return []runtimes.Need{{Product: runtimeeol.ProductTerraform, Declared: c}, {Product: runtimeeol.ProductOpenTofu, Declared: c}}
	}
	for _, c := range []struct {
		in   []string
		want []runtimes.Need
	}{
		{[]string{">= 1.6"}, both(">= 1.6")},
		{[]string{"~> 1.5", "!= 1.5.3"}, both("~> 1.5, != 1.5.3")},
		{nil, nil},
		{[]string{"  "}, nil},
		{[]string{"1.x"}, nil},
	} {
		if got := Runtimes(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Runtimes(%q): %+v, want %+v", c.in, got, c.want)
		}
	}

	def := `"eu-central-1"`
	in := &rows.Interface{
		Inputs:           []rows.Input{{Name: "region", Type: "string", Default: &def, Nullable: true}},
		Outputs:          []rows.Output{{Name: "id", Sensitive: true}},
		RequiredVersions: []string{">= 1.6"},
		Skipped:          []rows.Skipped{{File: "broken.tf", Reason: "not valid HCL"}},
	}
	raw, err := interfaceJSON(in)
	if err != nil || !reflect.DeepEqual(interfaceOf(raw), in) {
		t.Errorf("the stored interface: %s %v", raw, err)
	}
	if raw, err := interfaceJSON(nil); raw != nil || err != nil || interfaceOf(nil) != nil || interfaceOf([]byte("{")) != nil {
		t.Errorf("none: %s %v", raw, err)
	}
}
