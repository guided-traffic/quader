package formats

import (
	"bytes"
	"testing"
	"text/template"
)

// TestR_TF_009_TheTokenVariableOfAHost: the variable Terraform and OpenTofu read a host's token from, as their collectCredentialsFromEnv
// reads it back (formats/terraform.md R-TF-009): "." as "_", "-" as "__", lower case, a label outside ASCII in its punycode form; no
// name for a host with a port, an empty host or a name that is no host.
func TestR_TF_009_TheTokenVariableOfAHost(t *testing.T) {
	for _, tc := range []struct{ host, want string }{
		{"quader.example.com", "TF_TOKEN_quader_example_com"},
		{"tf-registry.example.com", "TF_TOKEN_tf__registry_example_com"},
		{"TF-Registry.Example.COM", "TF_TOKEN_tf__registry_example_com"},
		{"registry.bücher.example", "TF_TOKEN_registry_xn____bcher__kva_example"},
		{"tf-registry.quader.localhost", "TF_TOKEN_tf__registry_quader_localhost"},
		{"quader.example.com.", "TF_TOKEN_quader_example_com"},
		{"quader.example.com:8443", ""},
		{"", ""},
		{"no host!", ""},
	} {
		if got := HostVariable("TF_TOKEN_", tc.host); got != tc.want {
			t.Errorf("HostVariable(%q) = %q, want %q", tc.host, got, tc.want)
		}
	}
	// the setup templates and the guides reach it as hostvar
	var b bytes.Buffer
	tm := template.Must(template.New("t").Funcs(SetupFuncs()).Parse(`{{hostvar "TF_TOKEN_" .}}`))
	if err := tm.Execute(&b, "tf-registry.example.com"); err != nil || b.String() != "TF_TOKEN_tf__registry_example_com" {
		t.Errorf("hostvar: %q, %v", b.String(), err)
	}
}
