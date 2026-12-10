package terraform

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

func sha(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

const (
	zipLinux  = "terraform-provider-inventory_0.3.0_linux_amd64.zip"
	zipDarwin = "terraform-provider-inventory_0.3.0_darwin_arm64.zip"
	manifest  = "terraform-provider-inventory_0.3.0_manifest.json"
)

func TestR_TF_007_SHA256SUMSIsRenderedFromQuadersDigests(t *testing.T) {
	got := string(renderSHA256SUMS(map[string][]byte{zipLinux: sha("linux"), zipDarwin: sha("darwin")}))
	// The digests of "darwin" and "linux" as shasum -a 256 prints them.
	const want = "26ce1a1580f693873b6268fef54c5f0d0607f2896cad02ce2894c0c899a11575  terraform-provider-inventory_0.3.0_darwin_arm64.zip\n" +
		"caf90169eefa5f807d577486b9f795ab86ae2983c5c20806cff959117e90af18  terraform-provider-inventory_0.3.0_linux_amd64.zip\n"
	if got != want {
		t.Errorf("SHA256SUMS =\n%q\nwant\n%q", got, want)
	}
}

func hexOf(b []byte) string { return hex.EncodeToString(b) }

func TestR_TF_006_AnUploadedSHA256SUMSMustDescribeTheUploadedFiles(t *testing.T) {
	digests := map[string][]byte{zipLinux: sha("linux"), zipDarwin: sha("darwin"), manifest: sha("{}")}
	zips := []string{zipLinux, zipDarwin}
	line := func(sum []byte, file string) string { return hexOf(sum) + "  " + file + "\n" }
	both := line(sha("darwin"), zipDarwin) + line(sha("linux"), zipLinux)
	tests := []struct {
		name, sums, fault string
	}{
		{"the zips", both, ""},
		{"the zips and the manifest, CRLF, upper-case hex, the binary mark", strings.ToUpper(hexOf(sha("{}"))) + "  " + manifest + "\r\n" +
			hexOf(sha("linux")) + " *" + zipLinux + "\r\n" + line(sha("darwin"), zipDarwin), ""},
		{"no trailing newline", strings.TrimSuffix(both, "\n"), ""},
		{"empty", "", "empty"},
		{"a zip missing", line(sha("linux"), zipLinux), "does not name"},
		{"a file not uploaded", both + line(sha("x"), "terraform-provider-inventory_0.3.0_freebsd_amd64.zip"), "not uploaded"},
		{"another digest", line(sha("darwin"), zipDarwin) + line(sha("linuz"), zipLinux), "another SHA-256"},
		{"a file twice", both + line(sha("linux"), zipLinux), "twice"},
		{"one space", hexOf(sha("linux")) + " " + zipLinux + "\n" + line(sha("darwin"), zipDarwin), "Line 1"},
		{"short hex", hexOf(sha("linux"))[:62] + "  " + zipLinux + "\n", "Line 1"},
		{"not hex", strings.Repeat("g", 64) + "  " + zipLinux + "\n", "Line 1"},
		{"an empty line", both + "\n\n", "Line 3"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := checkUploadedSums([]byte(tc.sums), digests, zips)
			if tc.fault == "" {
				if err != nil {
					t.Errorf("checkUploadedSums = %v", err)
				}
				return
			}
			e, ok := errs.As(err)
			if !ok || e.Kind != errs.Unprocessable || e.Code != CodeChecksumsMismatch || !strings.Contains(e.Detail, tc.fault) {
				t.Errorf("checkUploadedSums = %v, want 422 terraform_checksums_mismatch naming %q", err, tc.fault)
			}
		})
	}
}
