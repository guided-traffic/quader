package vsix

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// assetManifest is a manifest that names a readme and an icon, as vsce writes them.
const assetManifest = `<?xml version="1.0" encoding="utf-8"?>
<PackageManifest Version="2.0.0" xmlns="http://schemas.microsoft.com/developer/vsx-schema/2011">
	<Metadata><Identity Language="en-US" Id="hello" Version="1.0.0" Publisher="acme" /></Metadata>
	<Assets>
		<Asset Type="Microsoft.VisualStudio.Code.Manifest" Path="extension/package.json" Addressable="true" />
		<Asset Type="Microsoft.VisualStudio.Services.Content.Details" Path="extension/README.md" Addressable="true" />
		<Asset Type="Microsoft.VisualStudio.Services.Icons.Default" Path="/extension/icon.png" Addressable="true" />
	</Assets>
</PackageManifest>`

// readAssets reads the assets out of an archive nothing is kept of.
func readAssets(ra *bytes.Reader, want map[string]int64) (map[string]Asset, error) {
	z, err := untrusted.NewZip(context.Background(), ra, ra.Size(), untrusted.DefaultLimits())
	if err != nil {
		return nil, err
	}
	return ReadAssets(z, untrusted.DefaultLimits(), want)
}

// R-VSX-025: the page reads the readme and the icon the manifest names, each up to its bound and cut beyond it, a bound of 0 only the
// member's name; a type the manifest does not name, or whose member is missing, is absent.
func TestR_VSX_025_ReadsTheAssetsTheManifestNames(t *testing.T) {
	readme := "# Hello\n" + strings.Repeat("x", 92)
	data := pack(t, []entry{
		{name: ManifestMember, body: assetManifest},
		{name: "extension/package.json", body: `{"publisher":"acme","name":"hello","version":"1.0.0"}`},
		{name: "extension/README.md", body: readme},
		{name: "extension/icon.png", body: "\x89PNG"},
	})
	read := func(want map[string]int64) map[string]Asset {
		t.Helper()
		got, err := readAssets(bytes.NewReader(data), want)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	got := read(map[string]int64{AssetDetails: 1 << 10, AssetIcon: 0})
	if d := got[AssetDetails]; d.Name != "extension/README.md" || string(d.Data) != readme || d.Cut {
		t.Errorf("details = %q %q cut %v", d.Name, d.Data, d.Cut)
	}
	if i := got[AssetIcon]; i.Name != "extension/icon.png" || i.Data != nil {
		t.Errorf("icon = %q %q, want the name alone", i.Name, i.Data)
	}
	if d := read(map[string]int64{AssetDetails: 8})[AssetDetails]; string(d.Data) != "# Hello\n" || !d.Cut {
		t.Errorf("bounded details = %q cut %v", d.Data, d.Cut)
	}

	plain := fixture(t, "acme.hello-1.0.0.vsix")
	none, err := readAssets(bytes.NewReader(plain), map[string]int64{AssetDetails: 1 << 10})
	if err != nil || len(none) != 0 {
		t.Errorf("a manifest without a readme: %v, %v", none, err)
	}
	missing := pack(t, []entry{{name: ManifestMember, body: assetManifest}, {name: "extension/package.json", body: "{}"}})
	none, err = readAssets(bytes.NewReader(missing), map[string]int64{AssetDetails: 1 << 10, AssetIcon: 0})
	if err != nil || len(none) != 0 {
		t.Errorf("members missing: %v, %v", none, err)
	}
}
