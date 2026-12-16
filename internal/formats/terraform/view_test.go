package terraform

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
)

// TestR_TF_013_TheDetailsOfAVersion: a module's details name its archive; a provider's its protocols, its platforms in the order of
// "<os>_<arch>" with the zip, the zh: and the h1: hash of each, and the key that signed its SHA256SUMS by fingerprint and key ID. The
// generated SHA256SUMS, its signature and the publisher's files are files of the version, never platforms. Milliseconds, no payload.
func TestR_TF_013_TheDetailsOfAVersion(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	t.Run("module", func(t *testing.T) {
		md := Metadata(rows.Version{
			Name: "acme/network/aws", Version: "1.0.0", Kind: rows.KindModule, PublishedAt: at,
			Files: []rows.File{{Name: archiveFile(ArchiveZip), Size: 300}},
		})
		if md["archive"] != ArchiveZip || md["platforms"] != nil || md["keyId"] != nil {
			t.Fatalf("a module's details: %v", md)
		}
	})
	t.Run("provider", func(t *testing.T) {
		const fp = "0123456789abcdef0123456789abcdef89ABCDEF"
		zip := func(platform string, b byte) rows.File {
			return rows.File{Name: "terraform-provider-inventory_0.3.0_" + platform + ".zip", SHA256: [32]byte{b}, Size: 10, H1: "h1:" + platform}
		}
		md := Metadata(rows.Version{
			Name: "acme/inventory", Version: "0.3.0", Kind: rows.KindProvider, PublishedAt: at, Protocols: []string{"5.0", "6.0"}, SignedBy: fp,
			Files: []rows.File{
				zip("linux_arm64", 2), zip("darwin_arm64", 1),
				{Name: "terraform-provider-inventory_0.3.0_SHA256SUMS"},
				{Name: "terraform-provider-inventory_0.3.0_SHA256SUMS.sig"},
				{Name: "publisher/terraform-provider-inventory_0.3.0_SHA256SUMS"},
				{Name: "publisher/terraform-provider-inventory_0.3.0_manifest.json"},
			},
		})
		b, err := json.Marshal(md)
		if err != nil {
			t.Fatal(err)
		}
		zh := func(b string) string { return "zh:" + b + strings.Repeat("0", 62) }
		// The key ID is the fingerprint's last 16 hexadecimal digits in upper case, as the clients print it.
		for _, part := range []string{
			`"kind":"provider"`, `"protocols":["5.0","6.0"]`, `"signedBy":"` + fp + `"`, `"keyId":"89ABCDEF89ABCDEF"`,
			`"platforms":[{"os":"darwin","arch":"arm64","file":"terraform-provider-inventory_0.3.0_darwin_arm64.zip","zh":"` + zh("01") +
				`","h1":"h1:darwin_arm64"},{"os":"linux","arch":"arm64","file":"terraform-provider-inventory_0.3.0_linux_arm64.zip","zh":"` +
				zh("02") + `","h1":"h1:linux_arm64"}]`,
		} {
			if !strings.Contains(string(b), part) {
				t.Errorf("the provider's details lack %s:\n%s", part, b)
			}
		}
		if _, ok := md["archive"]; ok {
			t.Errorf("a provider's details name an archive: %v", md["archive"])
		}
	})
	t.Run("provider without protocols or signature", func(t *testing.T) {
		b, _ := json.Marshal(Metadata(rows.Version{Name: "acme/inventory", Version: "0.3.0", Kind: rows.KindProvider, PublishedAt: at}))
		if !strings.Contains(string(b), `"protocols":[]`) || !strings.Contains(string(b), `"platforms":[]`) || strings.Contains(string(b), "keyId") {
			t.Fatalf("a provider row without protocols, zips and signature: %s", b)
		}
	})
}

// TestR_TF_017_EachHolderOfAModuleIsMarkedByItsOwnCopy: two remotes hold the same module version, one fetched over HTTP without TLS and
// one over TLS. The copy of the first is marked unencryptedSource and the copy of the second is not, whichever of them the version's
// details describe, and the details' metadata of either names no such member: the mark is a copy's, never the version's (Q-TF-109).
// Microseconds, no payload.
func TestR_TF_017_EachHolderOfAModuleIsMarkedByItsOwnCopy(t *testing.T) {
	m := newMem()
	const name, ver = "acme/net/hg", "4.0.0"
	for repo, item := range map[int64]int64{1: 11, 2: 12} {
		if err := m.PutVersion(context.Background(), nil, rows.Version{
			RepoID: repo, Name: name, Version: ver, Kind: rows.KindModule,
			Files: []rows.File{{Name: archiveFile(ArchiveTarGz), Size: 300, ItemID: item}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	m.itemProps = func(id int64) map[string]string {
		if id == 11 {
			return map[string]string{rows.PropertyUnencryptedSource: "true"}
		}
		return nil
	}
	vs := []formats.ViewVersion{
		{ID: 200, Repo: formats.RepoRef{ID: 2, Class: formats.Remote}, Package: name, Version: ver},
		{ID: 100, Repo: formats.RepoRef{ID: 1, Class: formats.Remote}, Package: name, Version: ver},
	}
	got, err := Format{}.ViewHolderMarks(context.Background(), memPorts{m}, vs)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !slices.Equal(got[100], []string{MarkUnencryptedSource}) {
		t.Fatalf("marks %v, want only the copy fetched over HTTP (100) marked %s", got, MarkUnencryptedSource)
	}
	d, err := viewAdapter{}.Describe(context.Background(), memPorts{m}, vs, formats.ViewDetails, nil)
	if err != nil {
		t.Fatal(err)
	}
	for id, data := range d {
		if _, ok := data.Metadata[MarkUnencryptedSource]; ok {
			t.Errorf("the details of %d name %s in the version's metadata", id, MarkUnencryptedSource)
		}
	}
}
