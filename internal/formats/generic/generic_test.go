package generic

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

func TestDescriptor(t *testing.T) {
	d := Format{}.Descriptor()
	t.Run("R-GENERIC-001 the descriptor", func(t *testing.T) {
		if d.ID != "generic" || d.Layout != "generic" || d.ProtocolBasePath != "/files/{project}/{key}/" || d.PatternSubject != formats.SubjectPath {
			t.Fatalf("descriptor = %+v", d)
		}
		if len(d.Classes) != 3 || d.Classes[0] != formats.Local || d.Classes[1] != formats.Remote || d.Classes[2] != formats.Virtual {
			t.Fatalf("classes = %v: the local, the remote and the virtual class are implemented", d.Classes)
		}
		if d.DefaultMetadataTTLSeconds == nil || *d.DefaultMetadataTTLSeconds != 3600 || d.DefaultNotFoundTTLSeconds == nil ||
			*d.DefaultNotFoundTTLSeconds != 1800 || d.DefaultMaxArtifactBytes != nil {
			t.Fatalf("defaults = %+v: a name for an hour, a missing file for half an hour, the system's artifact limit (Q-GENERIC-25, Q-GENERIC-42)", d)
		}
		if d.PackageNames || d.PriorityMembers || d.PinsAndClaims || !d.ChecksumSidecars {
			t.Fatal("the generic format has no package names, priority members, pins or claims, and answers checksum files (R-STOR-010)")
		}
	})
	t.Run("R-EP-014 generic is exposed through paths alone", func(t *testing.T) {
		e := formats.CatalogEntry(Format{})
		if x := e.Exposure; !x.Exposable || x.Packages || x.Versions || x.Tags || x.Versioning != nil || d.Names != nil {
			t.Fatalf("exposure = %+v, names = %v", x, d.Names)
		}
	})
	t.Run("R-ARCH-008 the descriptor declares the contract version", func(t *testing.T) {
		if d.ContractVersion != formats.ContractVersion {
			t.Fatalf("contract version = %d", d.ContractVersion)
		}
		if err := formats.Validate(Format{}); err != nil {
			t.Fatal(err)
		}
	})
}

// TestR_GENERIC_026_ThePresets: GitHub's release downloads are the format's default preset (Q-GENERIC-41), and the Flutter SDK's downloads
// its second, whose connection test asks a file, since the storage's root is none (Q-GENERIC-11750). Neither has an extra host: a GitHub
// asset's download redirects to another host, which is followed without the credential (R-REPO-062). The Flutter SDK's preset delivers the
// two folders the SDK reads; that its connection test asks a file below one of them is held by formats.Validate.
func TestR_GENERIC_026_ThePresets(t *testing.T) {
	d := Format{}.Descriptor()
	want := []catalog.UpstreamPreset{
		{ID: "github", DisplayName: "GitHub releases", URL: "https://github.com/", Default: true},
		{
			ID: "flutter-sdk", DisplayName: "Flutter SDK", URL: "https://storage.googleapis.com/", ProbePath: "flutter_infra_release/releases/releases_linux.json",
			DeliverOnly: []string{"flutter_infra_release/**", "download.flutter.io/**"},
		},
	}
	if !reflect.DeepEqual(d.UpstreamPresets, want) {
		t.Fatalf("presets = %+v, want %+v", d.UpstreamPresets, want)
	}
	if got := d.ProbePathFor("https://github.com/") + "|" + d.ProbePathFor(FlutterStorageURL); got != "|"+want[1].ProbePath {
		t.Errorf("the connection tests ask %q", got)
	}
}

// TestR_GENERIC_020_OneRouteOfTheClassesRemoteAndVirtual: the format's one route is a file's GET of the classes remote and virtual, which
// the raw handler of /files/ hands over; a local repository has none (Q-GENERIC-7, Q-GENERIC-20). A HEAD reaches it and is the format's probe, and one
// download is one file (Q-GENERIC-26). The format has no package names, so no catalogue and no version canon (Q-REPO-545).
func TestR_GENERIC_020_OneRouteOfTheClassesRemoteAndVirtual(t *testing.T) {
	f := Format{}
	rs := f.Routes()
	if len(rs) != 1 || rs[0].Name != RouteGet || rs[0].Kind != formats.Download || rs[0].Action != formats.ActionRead ||
		!rs[0].ServesClass(formats.Remote) || !rs[0].ServesClass(formats.Virtual) || rs[0].ServesClass(formats.Local) {
		t.Fatalf("routes = %+v", rs)
	}
	for _, m := range []string{http.MethodGet, http.MethodHead} {
		if r, _, err := f.Match(m, "a%20b/c.bin"); err != nil || r.Name != RouteGet {
			t.Fatalf("Match(%s) = %v, %v", m, r, err)
		}
	}
	if _, _, err := f.Match(http.MethodPut, "a/b.bin"); err == nil {
		t.Fatal("Match found a route for a write")
	}
	d := f.Descriptor()
	if len(d.Probes) != 1 || d.Probes[0].Route != RouteGet || d.Probes[0].Method != http.MethodHead || d.DownloadUnit != formats.DownloadUnitFile {
		t.Fatalf("probes = %+v, unit = %v", d.Probes, d.DownloadUnit)
	}
	if d.Catalogue.Lookup || d.Catalogue.Search || d.VersionCanon != nil || formats.CapabilitiesOf(f).Remote.Catalogue != nil {
		t.Fatal("a format without package names declares no catalogue (Q-REPO-545)")
	}
	if _, ok := f.PackageDocumentPath("x"); ok {
		t.Fatal("generic has no package names")
	}
	if f.Remote() == nil || f.Virtual() == nil || f.Virtual().Strategy(formats.Path{Path: "a/b.bin"}) != formats.FirstMatch {
		t.Fatal("the remote and the virtual class are implemented, and a virtual repository merges nothing (Q-GENERIC-33)")
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		name string
		p    formats.Path
		want formats.PathKind
		kind formats.RequestKind
	}{
		{"a file", formats.Path{Path: "a/b.bin"}, formats.Content, formats.KindArtifact},
		{"a file that looks like metadata", formats.Path{Path: "maven-metadata.xml"}, formats.Content, formats.KindArtifact},
		{"a file that looks like a package document", formats.Path{Path: "package.json"}, formats.Content, formats.KindArtifact},
		{"a folder", formats.Path{Path: "a", Folder: true}, formats.PathComputed, formats.KindMetadata},
		{"the root", formats.Path{Folder: true}, formats.PathComputed, formats.KindMetadata},
	}
	for _, c := range cases {
		t.Run("R-GENERIC-003 R-REPO-003 "+c.name, func(t *testing.T) {
			got := Format{}.Classify(c.p)
			if got.Kind != c.want || got.Kind.RequestKind() != c.kind {
				t.Fatalf("Classify = %+v, want kind %s", got, c.want)
			}
			if got.Package != "" || got.Version != "" || got.RoutingName != "" {
				t.Fatalf("the generic format has no package identity: %+v", got)
			}
		})
	}
}
