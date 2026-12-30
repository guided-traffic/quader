package terraform

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/textproto"
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

var inventory = providerRelease{Type: "inventory", Version: "0.3.0"}

func TestR_TF_006_TheFileNamesOfAProviderVersion(t *testing.T) {
	rc := providerRelease{Type: "inventory", Version: "1.0.0-rc.1"}
	tests := []struct {
		rel      providerRelease
		name     string
		kind     providerFileKind
		os, arch string
	}{
		{inventory, "terraform-provider-inventory_0.3.0_linux_amd64.zip", providerFileZip, "linux", "amd64"},
		{inventory, "terraform-provider-inventory_0.3.0_darwin_arm64.zip", providerFileZip, "darwin", "arm64"},
		{inventory, "terraform-provider-Inventory_0.3.0_windows_386.zip", providerFileZip, "windows", "386"},
		{inventory, "terraform-provider-inventory_0.3.0_manifest.json", providerFileManifest, "", ""},
		{inventory, "terraform-provider-inventory_0.3.0_SHA256SUMS", providerFileSums, "", ""},
		{inventory, "terraform-provider-inventory_0.3.0_SHA256SUMS.sig", providerFileSumsSig, "", ""},
		{rc, "terraform-provider-inventory_1.0.0-rc.1_linux_arm.zip", providerFileZip, "linux", "arm"},
		{inventory, "terraform-provider-inventory_0.3.1_linux_amd64.zip", 0, "", ""},    // another version
		{rc, "terraform-provider-inventory_1.0.0-RC.1_linux_amd64.zip", 0, "", ""},      // the version is compared as spelled
		{inventory, "terraform-provider-other_0.3.0_linux_amd64.zip", 0, "", ""},        // another type
		{inventory, "terraform-provider-inventory_v0.3.0_linux_amd64.zip", 0, "", ""},   // a leading v
		{inventory, "terraform-provider-inventory_0.3.0_linux_amd64.tar.gz", 0, "", ""}, // not a zip
		{inventory, "terraform-provider-inventory_0.3.0_Linux_amd64.zip", 0, "", ""},    // os in upper case
		{inventory, "terraform-provider-inventory_0.3.0_linux_amd_64.zip", 0, "", ""},   // three platform words
		{inventory, "terraform-provider-inventory_0.3.0_linux.zip", 0, "", ""},          // no arch
		{inventory, "terraform-provider-inventory_0.3.0_SHA256SUMS.asc", 0, "", ""},     // an armored signature
		{inventory, "terraform-provider-inventory_0.3.0_", 0, "", ""},                   // nothing after the prefix
		{inventory, "terraform-provider-inventory_0.3.0_..%2f_amd64.zip", 0, "", ""},    // not a platform word
		{inventory, "terraform-provider-inventory_0.3.0_" + strings.Repeat("a", 33) + "_amd64.zip", 0, "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, err := tc.rel.classify(tc.name)
			if tc.kind == 0 {
				if !untrusted.IsRefused(err) || !strings.Contains(err.Error(), tc.rel.ManifestName()) {
					t.Errorf("classify = %+v, %v; want a refusal that names the files", f, err)
				}
				return
			}
			if err != nil || f.Kind != tc.kind || f.OS != tc.os || f.Arch != tc.arch || f.Name != tc.name {
				t.Errorf("classify = %+v, %v", f, err)
			}
		})
	}
}

// part is one part of a crafted multipart body: its file name ("" for none) and its body.
type part struct{ file, body string }

func multipartBody(t *testing.T, parts ...part) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for i, p := range parts {
		h := textproto.MIMEHeader{}
		disp := fmt.Sprintf(`form-data; name="f%d"`, i)
		if p.file != "" {
			disp += fmt.Sprintf(`; filename=%q`, p.file)
		}
		h.Set("Content-Disposition", disp)
		pw, err := w.CreatePart(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(pw, p.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf, w.Boundary()
}

// zipsOf reads the parts, keeping what the zip callback is handed.
func zipsOf(t *testing.T, parts ...part) (*providerParts, map[string]string, error) {
	t.Helper()
	body, boundary := multipartBody(t, parts...)
	got := map[string]string{}
	pp, err := readProviderParts(body, boundary, inventory, func(f providerFile, r io.Reader) error {
		b, err := io.ReadAll(r)
		got[f.Platform()] = string(b)
		return err
	})
	return pp, got, err
}

func TestR_TF_006_TheMultipartBodyOfAProviderPublish(t *testing.T) {
	pp, zips, err := zipsOf(t,
		part{"terraform-provider-inventory_0.3.0_manifest.json", `{"version":1,"metadata":{"protocol_versions":["6.0"]}}`},
		part{"terraform-provider-inventory_0.3.0_linux_amd64.zip", "zip of linux"},
		part{"terraform-provider-inventory_0.3.0_darwin_arm64.zip", "zip of darwin"},
		part{"terraform-provider-inventory_0.3.0_SHA256SUMS", "sums"},
		part{"terraform-provider-inventory_0.3.0_SHA256SUMS.sig", "sig"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"linux_amd64": "zip of linux", "darwin_arm64": "zip of darwin"}; !reflect.DeepEqual(zips, want) {
		t.Errorf("zips handed on = %v", zips)
	}
	if len(pp.Zips) != 2 || pp.Zips[0].Platform() != "linux_amd64" || !reflect.DeepEqual(pp.Protocols, []string{"6.0"}) ||
		string(pp.Sums) != "sums" || string(pp.Sig) != "sig" || pp.Manifest == nil {
		t.Errorf("parts = %+v", pp)
	}

	pp, _, err = zipsOf(t, part{"terraform-provider-inventory_0.3.0_linux_amd64.zip", "z"})
	if err != nil || !reflect.DeepEqual(pp.Protocols, []string{"5.0"}) || pp.Sums != nil || pp.Sig != nil {
		t.Errorf("a zip alone: %+v, %v; want protocol 5.0 and no sums", pp, err)
	}
}

func TestR_TF_006_AMultipartBodyThatIsNoReleaseIsRefused(t *testing.T) {
	const z = "terraform-provider-inventory_0.3.0_linux_amd64.zip"
	many := make([]part, 0, maxProviderZips+1)
	for i := range maxProviderZips + 1 {
		many = append(many, part{fmt.Sprintf("terraform-provider-inventory_0.3.0_linux_arch%d.zip", i), "z"})
	}
	tests := []struct {
		name  string
		parts []part
		kind  errs.Kind
		text  string
	}{
		{"no part", nil, errs.Unprocessable, "at least one platform"},
		{"a part without a file name", []part{{"", "x"}, {z, "z"}}, errs.Unprocessable, "filename"},
		{"a file of another version", []part{{"terraform-provider-inventory_0.4.0_linux_amd64.zip", "z"}}, errs.Unprocessable, "not a file of this version"},
		{"a file sent twice", []part{{z, "z"}, {z, "z"}}, errs.Unprocessable, "sent twice"},
		{"only the manifest", []part{{"terraform-provider-inventory_0.3.0_manifest.json", `{}`}}, errs.Unprocessable, "at least one platform"},
		{"a signature without sums", []part{{z, "z"}, {"terraform-provider-inventory_0.3.0_SHA256SUMS.sig", "s"}}, errs.Unprocessable, "only with the SHA256SUMS"},
		{"a manifest that is no JSON", []part{{"terraform-provider-inventory_0.3.0_manifest.json", "6.0"}, {z, "z"}}, errs.Unprocessable, "JSON"},
		{"too many platforms", many, errs.TooLarge, "at most 64 platforms"},
		{"sums above their bound", []part{{z, "z"}, {"terraform-provider-inventory_0.3.0_SHA256SUMS", strings.Repeat("a", maxProviderSumsBytes+1)}}, errs.TooLarge, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := zipsOf(t, tc.parts...)
			var e *errs.Error
			if !errors.As(err, &e) || e.Kind != tc.kind || !strings.Contains(e.Detail, tc.text) {
				t.Errorf("readProviderParts = %v, want kind %v naming %q", err, tc.kind, tc.text)
			}
		})
	}

	t.Run("a body that is no multipart", func(t *testing.T) {
		_, err := readProviderParts(strings.NewReader(strings.Repeat("x", maxProviderPreamble+1)), "b", inventory, nil)
		if e, ok := errs.As(err); !ok || e.Kind != errs.Invalid {
			t.Errorf("readProviderParts = %v, want 400", err)
		}
	})
	t.Run("a body that ends inside a part", func(t *testing.T) {
		body := "--b\r\nContent-Disposition: form-data; name=\"f\"; filename=\"terraform-provider-inventory_0.3.0_SHA256SUMS\"\r\n\r\nsums"
		_, err := readProviderParts(strings.NewReader(body), "b", inventory, nil)
		if e, ok := errs.As(err); !ok || e.Kind != errs.Invalid {
			t.Errorf("readProviderParts = %v, want 400", err)
		}
	})
}

func TestR_TF_006_TheManifestNamesTheProtocols(t *testing.T) {
	tests := []struct {
		manifest string
		want     []string
	}{
		{`{"version":1,"metadata":{"protocol_versions":["6.0"]}}`, []string{"6.0"}},
		{`{"version":1,"metadata":{"protocol_versions":["5.0","6.0","5.0"]}}`, []string{"5.0", "6.0"}},
		{`{"version":1,"metadata":{}}`, []string{"5.0"}},
		{`{"version":1}`, []string{"5.0"}},
		{`{"version":1,"metadata":{"protocol_versions":[]}}`, nil},
		{`{"version":1,"metadata":{"protocol_versions":["6"]}}`, nil},
		{`{"version":1,"metadata":{"protocol_versions":"6.0"}}`, nil},
		{`{"version":1} {}`, nil},
	}
	for _, tc := range tests {
		got, err := parseProviderManifest([]byte(tc.manifest))
		if tc.want == nil {
			if !untrusted.IsRefused(err) {
				t.Errorf("%s: %v, %v; want a refusal", tc.manifest, got, err)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %v, %v; want %v", tc.manifest, got, err, tc.want)
		}
	}
}
