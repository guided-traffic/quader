package terraform

import (
	"slices"
	"strings"
	"testing"
)

// TestR_API_029_ASearchTextIsReadAsAResourcesName: the text names a resource or a data source as a configuration writes it, the type up
// to the first underscore (a provider's type holds none); its slugs are the page that carries the prefix and the part after the type. A
// text that is no such name asks nothing (R-API-029, Q-TF-82). Microseconds.
func TestR_API_029_ASearchTextIsReadAsAResourcesName(t *testing.T) {
	for _, c := range []struct {
		text, name string
		slugs      []string
	}{
		{"aws_s3_bucket", "aws_s3_bucket", []string{"aws_s3_bucket", "s3_bucket"}},
		{"  Inventory_Item ", "inventory_item", []string{"inventory_item", "item"}},
		{"google-beta_compute_instance", "google-beta_compute_instance", []string{"google-beta_compute_instance", "compute_instance"}},
		{"aws_" + strings.Repeat("a", 128), "aws_" + strings.Repeat("a", 128), []string{strings.Repeat("a", 128)}},
	} {
		name, slugs, ok := docNameSlugs(c.text)
		if !ok || name != c.name || !slices.Equal(slugs, c.slugs) {
			t.Errorf("%q: %q %v %v, want %q %v", c.text, name, slugs, ok, c.name, c.slugs)
		}
	}
	for _, text := range []string{"", "aws", "hashicorp/aws", "_s3", "aws_", "-aws_x", "aws_s3 bucket", "aws_s3/bucket", "aws_" + strings.Repeat("a", 129), strings.Repeat("a", 65) + "_x"} {
		if name, slugs, ok := docNameSlugs(text); ok {
			t.Errorf("%q is read as the name %q with the slugs %v", text, name, slugs)
		}
	}
}
