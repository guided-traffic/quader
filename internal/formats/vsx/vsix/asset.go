package vsix

import (
	"context"
	"io"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The asset types of the manifest that name a document of the extension (formats/vsx.md R-VSX-008, R-VSX-025): vsce writes the readme as
// the details and the icon of package.json as the default icon.
const (
	AssetDetails   = "Microsoft.VisualStudio.Services.Content.Details"
	AssetChangelog = "Microsoft.VisualStudio.Services.Content.Changelog"
	AssetLicense   = "Microsoft.VisualStudio.Services.Content.License"
	AssetIcon      = "Microsoft.VisualStudio.Services.Icons.Default"
)

// Documents are the asset types above.
func Documents() []string { return []string{AssetDetails, AssetChangelog, AssetLicense, AssetIcon} }

// Asset is a member of a .vsix that its manifest names for an asset type, as ReadAssets read it.
type Asset struct {
	// Name is the member's name in the archive, as the manifest names it.
	Name string
	// Data is the member, at most the bound ReadAssets was given for its type; nil for a bound of 0.
	Data []byte
	// Cut says that the member is longer than Data.
	Cut bool
}

// ReadAssets opens the .vsix in ra, size bytes long, within l and reads, for each asset type of want, the member its manifest names: the
// first want[type] bytes of it, Cut where it is longer, and only its name for a bound of 0. A type is absent from the answer where the
// manifest names no such asset, and where the member it names is absent, a folder, or larger than MaxMember. An archive the zip reader
// refuses and a manifest that does not read are untrusted's TooLarge or Refused, as Read answers them; the end of ctx and a failure of the
// source pass through. Nothing but the directory, the manifest and those members is read, so that a page reads a readme by a few ranged
// reads of a large .vsix.
func ReadAssets(ctx context.Context, ra io.ReaderAt, size int64, l untrusted.Limits, want map[string]int64) (map[string]Asset, error) {
	z, err := untrusted.NewZip(ctx, ra, size, l)
	if err != nil {
		return nil, err
	}
	man, err := member(z, ManifestMember)
	if err != nil {
		return nil, err
	}
	var raw rawManifest
	if err := untrusted.UnmarshalXML(man, l, &raw); err != nil {
		return nil, err
	}
	out := map[string]Asset{}
	for kind, max := range want {
		name := strings.TrimPrefix(raw.asset(kind), "/")
		if name == "" {
			continue
		}
		a, found, err := readAsset(z, name, max)
		if err != nil {
			return nil, err
		}
		if found {
			out[kind] = a
		}
	}
	return out, nil
}

// readAsset reads the first max bytes of the member of that name; found is false for none, a folder and one above MaxMember.
func readAsset(z *untrusted.ZipReader, name string, max int64) (Asset, bool, error) {
	for _, e := range z.Entries() {
		if e.Name != name || e.Dir || e.Size > MaxMember {
			continue
		}
		if max <= 0 {
			return Asset{Name: name}, true, nil
		}
		rc, err := z.OpenEntry(e, MaxMember)
		if err != nil {
			if untrusted.IsTooLarge(err) {
				return Asset{}, false, nil
			}
			return Asset{}, false, err
		}
		defer func() { _ = rc.Close() }()
		data, err := io.ReadAll(io.LimitReader(rc, max))
		if err != nil {
			return Asset{}, false, err
		}
		return Asset{Name: name, Data: data, Cut: e.Size > max}, true, nil
	}
	return Asset{}, false, nil
}
