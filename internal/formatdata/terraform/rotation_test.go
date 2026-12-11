package terraform

import (
	"crypto/sha256"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_TF_021_TheStatesOfTheKeys: a next key is added only beside a primary key and only once; the promotion needs a next key that has
// signed every served version and retires the primary key; only the next key is removed, the primary key never, an unknown one is 404.
// Unit, microseconds.
func TestR_TF_021_TheStatesOfTheKeys(t *testing.T) {
	primary := keyState{ID: "p", Fingerprint: "P", State: rows.KeyPrimary}
	next := keyState{ID: "n", Fingerprint: "N", State: rows.KeyNext}
	code := func(err error) string {
		if e, ok := errs.As(err); ok {
			return e.Code
		}
		if err != nil {
			return err.Error()
		}
		return ""
	}
	for _, c := range []struct {
		name string
		keys []keyState
		want string
	}{
		{"a primary key alone", []keyState{primary}, ""},
		{"no key", nil, errs.CodeTerraformKeyState},
		{"a next key already", []keyState{primary, next}, errs.CodeTerraformKeyState},
	} {
		if got := code(planNext(c.keys)); got != c.want {
			t.Errorf("planNext, %s: %q, want %q", c.name, got, c.want)
		}
	}
	for _, c := range []struct {
		name          string
		keys          []keyState
		unsigned      int64
		want, retires string
	}{
		{"every version signed", []keyState{primary, next}, 0, "", "P"},
		{"no primary key", []keyState{next}, 0, "", ""},
		{"three versions unsigned", []keyState{primary, next}, 3, errs.CodeTerraformResignIncomplete, ""},
		{"no next key", []keyState{primary}, 0, errs.CodeTerraformNoNextKey, ""},
	} {
		n, old, err := planPromote(c.keys, c.unsigned)
		if got := code(err); got != c.want || old.Fingerprint != c.retires || (err == nil && n.Fingerprint != "N") {
			t.Errorf("planPromote, %s: %q promotes %q retires %q, want %q retiring %q", c.name, got, n.Fingerprint, old.Fingerprint, c.want, c.retires)
		}
	}
	for _, c := range []struct {
		name, fingerprint, want string
	}{
		{"the next key", "N", ""},
		{"the primary key", "P", errs.CodeTerraformKeyState},
		{"an unknown key", "X", errs.CodeNotFound},
	} {
		k, err := planRetire([]keyState{primary, next}, c.fingerprint)
		if got := code(err); got != c.want || (err == nil && k.ID != "n") {
			t.Errorf("planRetire, %s: %q %q, want %q", c.name, got, k.ID, c.want)
		}
	}
}

// TestR_TF_021_TheResigningSignsOnlyWhatItChecked: the job signs the SHA256SUMS its zips render when it is the stored one, and leaves a
// version alone whose stored SHA256SUMS differs or that has no zip; the publisher's files do not count. Unit, microseconds.
func TestR_TF_021_TheResigningSignsOnlyWhatItChecked(t *testing.T) {
	zip := []byte{1, 2, 3}
	rendered := rows.RenderSHA256SUMS(map[string][]byte{"terraform-provider-x_1.0.0_linux_amd64.zip": zip})
	sum := sha256Of(rendered)
	files := func(sums []byte) []q.TerraformVersionFilesRow {
		return []q.TerraformVersionFilesRow{
			{File: "publisher/terraform-provider-x_1.0.0_SHA256SUMS", Sha256: []byte{9}},
			{File: "terraform-provider-x_1.0.0_SHA256SUMS", Sha256: sums},
			{File: "terraform-provider-x_1.0.0_SHA256SUMS.sig", Sha256: []byte{8}},
			{File: "terraform-provider-x_1.0.0_linux_amd64.zip", Sha256: zip},
		}
	}
	if got, ok := checkedSums(files(sum)); !ok || string(got) != string(rendered) {
		t.Errorf("a version as published: %q %v", got, ok)
	}
	if _, ok := checkedSums(files([]byte{7})); ok {
		t.Error("a version whose stored SHA256SUMS differs is signed")
	}
	if _, ok := checkedSums(files(sum)[:3]); ok {
		t.Error("a version without a zip is signed")
	}
}

// TestR_TF_011_TheReindexGroupsAProviderVersionsFiles: the files of a version folder are one group in path order, the publisher's
// included; a path that is no version's file is a group of its own that the reindex skips. Unit, microseconds.
func TestR_TF_011_TheReindexGroupsAProviderVersionsFiles(t *testing.T) {
	var list []q.TerraformProviderItemsAfterRow
	for _, p := range []string{
		"providers/acme/inventory/0.3.0-beta/terraform-provider-inventory_0.3.0-beta_linux_amd64.zip",
		"providers/acme/inventory/0.3.0/publisher/terraform-provider-inventory_0.3.0_manifest.json",
		"providers/acme/inventory/0.3.0/terraform-provider-inventory_0.3.0_SHA256SUMS",
		"providers/acme/inventory/0.3.0/terraform-provider-inventory_0.3.0_linux_amd64.zip",
		"providers/acme/inventory/stray.txt",
	} {
		list = append(list, q.TerraformProviderItemsAfterRow{Path: p})
	}
	groups := groupProviderItems(list)
	if len(groups) != 3 || groups[0].ver != "0.3.0-beta" || groups[1].ver != "0.3.0" || len(groups[1].items) != 3 || !groups[2].foreign ||
		groups[1].items[0].file != "publisher/terraform-provider-inventory_0.3.0_manifest.json" {
		t.Fatalf("groups %+v", groups)
	}
	for _, c := range []struct {
		body string
		want []string
	}{
		{`{"version":1,"metadata":{"protocol_versions":["6.0","5.0","6.0"]}}`, []string{"6.0", "5.0"}},
		{`{"version":1}`, []string{"5.0"}},
		{`{"metadata":{"protocol_versions":[]}}`, nil},
		{`{"metadata":{"protocol_versions":["six"]}}`, nil},
	} {
		got, ok := manifestProtocols([]byte(c.body))
		if ok != (c.want != nil) || len(got) != len(c.want) || (ok && got[0] != c.want[0]) {
			t.Errorf("manifestProtocols(%s) = %v %v, want %v", c.body, got, ok, c.want)
		}
	}
}

func sha256Of(b []byte) []byte {
	s := sha256.Sum256(b)
	return s[:]
}
