package npm

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CUR_029_AnNpmLookupReadsNameAtVersionAnInstallCommandAndThePackagesPage: the shapes a person copies from npmjs.com or a README
// read as the package and the version they name; a range pins no version; a text of no npm name is the shape error on /name.
func TestR_CUR_029_AnNpmLookupReadsNameAtVersionAnInstallCommandAndThePackagesPage(t *testing.T) {
	for _, c := range []struct{ in, name, version string }{
		{"lodash", "lodash", ""},
		{"lodash@4.17.21", "lodash", "4.17.21"},
		{"npm i lodash@4.17.21", "lodash", "4.17.21"},
		{"npm install --save-dev @angular/core", "@angular/core", ""},
		{"yarn add react@^18.2.0", "react", ""},
		{"pnpm add -D typescript@next", "typescript", "next"},
		{"bun add zod", "zod", ""},
		{"npx -y create-react-app my-app", "create-react-app", ""},
		{"https://www.npmjs.com/package/lodash", "lodash", ""},
		{"https://www.npmjs.com/package/@angular/core/v/17.3.0", "@angular/core", "17.3.0"},
		{"https://www.npmjs.com/package/%40angular%2Fcore", "@angular/core", ""},
	} {
		got, err := (remoteAdapter{}).ReadLookup(nil, c.in)
		if err != nil || got != (discover.Typed{Name: c.name, Version: c.version}) {
			t.Errorf("ReadLookup(%q) = %+v, %v; want %s %q", c.in, got, err, c.name, c.version)
		}
	}
	for _, in := range []string{"npm install", "left pad", "@angular"} {
		_, err := (remoteAdapter{}).ReadLookup(nil, in)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeValidation || len(e.Fields) != 1 || e.Fields[0].Pointer != "/name" {
			t.Errorf("ReadLookup(%q) = %v, want 400 validation_failed on /name", in, err)
		}
	}
}

// TestR_CUR_007_AnNpmLookupOfANameInUpperCaseFindsTheLowerCasePackage: the registry has no "Left-Pad", so the lookup asks for left-pad
// once more and answers it; a name the registry has in its case is asked once.
func TestR_CUR_007_AnNpmLookupOfANameInUpperCaseFindsTheLowerCasePackage(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join("testdata", "catalogue", "left-pad.json"))
	if err != nil {
		t.Fatal(err)
	}
	u, _, err := formattest.CatalogueUpstream(formattest.CatalogueCase{
		Base: publicRegistryUpstream, Documents: map[string][]byte{"left-pad\x00" + documentVariant: doc, "JSONStream\x00" + documentVariant: doc},
	})
	if err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]string{"Left-Pad": "left-pad", "JSONStream": "JSONStream"} {
		p, err := (remoteAdapter{}).Package(context.Background(), u, in, discover.VersionsRequest{Limit: 1})
		if err != nil || !p.Found || p.Name != want {
			t.Errorf("Package(%s) = %q found %v, %v; want %s", in, p.Name, p.Found, err, want)
		}
	}
}
