package terraform

import (
	"context"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
)

// memPorts hands a twin to VersionClosure as the host's data ports.
type memPorts struct{ m *memStore }

func (p memPorts) FormatData(formats.ID) any { return p.m }

// TestR_TF_011_TheClosureOfACopiedVersion: a module version's closure is its archive at its own path; a provider version's is its files
// without the publish's signature, which the target makes again with its own keys (Q-TF-84). A remote's provider version is refused
// with copy_not_supported, a number without rows with 404. Unit, the twin, no bytes.
func TestR_TF_011_TheClosureOfACopiedVersion(t *testing.T) {
	ctx := context.Background()
	m := newMem()
	local := formats.RepoRef{ID: 1, Class: formats.Local}
	put := func(repo int64, name, ver string, files ...string) {
		v := rows.Version{RepoID: repo, Name: name, Version: ver}
		for _, f := range files {
			v.Files = append(v.Files, rows.File{Name: f})
		}
		m.versions[memKey(repo, name, ver)] = v
	}
	rel := "terraform-provider-inventory_0.3.0_"
	put(1, "acme/network/aws", "1.0.0", "archive.tar.gz")
	put(1, "acme/inventory", "0.3.0", rel+"linux_amd64.zip", rel+"SHA256SUMS", rel+"SHA256SUMS.sig", "publisher/"+rel+"SHA256SUMS")
	put(2, "acme/inventory", "0.3.0", rel+"linux_amd64.zip")
	paths := func(repo formats.RepoRef, name, ver, toName, toVer string) ([]string, error) {
		items, err := Format{}.VersionClosure(ctx, memPorts{m}, repo, formats.CopyVersion{Package: name, Version: ver, TargetPackage: toName, TargetVersion: toVer})
		var out []string
		for _, it := range items {
			if it.Source != it.Target {
				t.Errorf("%s lands at %s", it.Source, it.Target)
			}
			out = append(out, it.Source)
		}
		return out, err
	}

	if got, err := paths(local, "acme/network/aws", "1.0.0", "acme/network/aws", "1.0.0"); err != nil ||
		!slices.Equal(got, []string{"modules/acme/network/aws/1.0.0/archive.tar.gz"}) {
		t.Errorf("the module's closure: %v %v", got, err)
	}
	pv := "providers/acme/inventory/0.3.0/"
	want := []string{pv + "publisher/" + rel + "SHA256SUMS", pv + rel + "SHA256SUMS", pv + rel + "linux_amd64.zip"}
	if got, err := paths(local, "acme/inventory", "0.3.0", "acme/inventory", "0.3.0"); err != nil || !slices.Equal(got, want) {
		t.Errorf("the provider's closure: %v %v, want %v", got, err, want)
	}
	for _, c := range []struct {
		name              string
		repo              formats.RepoRef
		pkg, ver, to, toV string
		kind              errs.Kind
		code              string
	}{
		{"a remote's provider", formats.RepoRef{ID: 2, Class: formats.Remote}, "acme/inventory", "0.3.0", "acme/inventory", "0.3.0", errs.Unprocessable, errs.CodeCopyNotSupported},
		{"a number without rows", local, "acme/inventory", "9.9.9", "acme/inventory", "9.9.9", errs.NotFound, errs.CodeNotFound},
	} {
		_, err := paths(c.repo, c.pkg, c.ver, c.to, c.toV)
		if e, ok := errs.As(err); !ok || e.Kind != c.kind || e.Code != c.code {
			t.Errorf("%s: %v, want %s", c.name, err, c.code)
		}
	}
}
