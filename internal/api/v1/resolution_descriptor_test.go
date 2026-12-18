package v1

import (
	"testing"

	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_019_TheResolutionExplanationDescribesAPathAsTheRequestPlansIt: the explanation's descriptor of a path carries what the
// format's Classify says of it as the request's plan does, NameFiltered included, so that the explanation decides a member of a Conda
// index or shard, a Cargo search, a Helm index or an Ansible remote's API root, role lookup or role search anywhere in it as the request
// does (formats/conda.md Q-CONDA-75, authorization.md Q-AUTHZ-456), and a package file on its package. Microseconds, no I/O.
func TestR_REPO_019_TheResolutionExplanationDescribesAPathAsTheRequestPlansIt(t *testing.T) {
	virtualOf := func(format string) repository.Repository {
		return repository.Repository{Name: qname.Repo{Project: "it", Key: format + "-all"}, Class: repository.Virtual, Format: format}
	}
	cases := []struct {
		format, path string
		filtered     bool
		pkg          string
	}{
		{"conda", "noarch/repodata_shards.msgpack.zst", true, ""},
		{"conda", "linux-64/repodata.json", true, ""},
		{"conda", "noarch/acme-hello-1.0-py_0.conda", false, "acme-hello"},
		{"cargo", "api/v1/crates", true, ""},
		{"helm", "index.yaml", true, ""},
		{"helm", "charts/nginx/nginx-1.0.0.tgz", false, "nginx"},
		{"ansible", "roles/search", true, ""},
		{"ansible", "roles/lookup.json", true, ""},
		{"ansible", "api-root.json", true, ""},
		{"ansible", "roles/16/versions.json", false, "role/16"},
	}
	for _, tc := range cases {
		t.Run("R-REPO-019 "+tc.format+" "+tc.path, func(t *testing.T) {
			d, err := resolutionDescriptor(virtualOf(tc.format), tc.path)
			if err != nil {
				t.Fatal(err)
			}
			if d.NameFiltered != tc.filtered || d.Package != tc.pkg {
				t.Fatalf("descriptor = %+v, want NameFiltered %v and package %q", d, tc.filtered, tc.pkg)
			}
		})
	}
}
