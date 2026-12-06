package formattest_test

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// sidecarFormat is bare that declares checksum files (storage.md R-STOR-010), with the protocol base path it is given; misclassified
// says that its Classify puts a checksum file elsewhere than its file.
type sidecarFormat struct {
	bare
	base          string
	misclassified bool
}

func (f sidecarFormat) Descriptor() formats.Descriptor {
	d := f.bare.Descriptor()
	d.ChecksumSidecars = true
	if f.base != "" {
		d.ProtocolBasePath = f.base
	}
	return d
}

func (f sidecarFormat) Classify(p formats.Path) formats.PathInfo {
	if f.misclassified && strings.HasSuffix(p.Path, ".sha1") {
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	return formats.PathInfo{Kind: formats.Content}
}

// TestR_STOR_010_KitSidecars: check 26 holds a format to its fact ChecksumSidecars. Milliseconds, a few bytes, no PostgreSQL.
func TestR_STOR_010_KitSidecars(t *testing.T) {
	check := func(f formats.Format, fx formattest.Fixture) formattest.Result {
		return formattest.Evaluate(f, fx).Result(formattest.CheckSidecars)
	}
	t.Run("R-STOR-010 a format that does not declare checksum files passes with no cases", func(t *testing.T) {
		if res := check(bare{}, formattest.Fixture{}); !res.Passed() {
			t.Fatalf("%+v", res)
		}
	})
	t.Run("R-STOR-010 a format that does not declare checksum files gives no sidecar cases", func(t *testing.T) {
		res := check(bare{}, formattest.Fixture{Sidecars: []formattest.SidecarCase{{Name: "x", Request: "a.bin", File: "a.bin"}}})
		if res.Passed() || !strings.Contains(strings.Join(res.Failures, "\n"), "does not declare ChecksumSidecars") {
			t.Fatalf("%+v", res)
		}
	})
	t.Run("R-STOR-010 a format served by /files/ is held to the shared answer", func(t *testing.T) {
		if res := check(sidecarFormat{}, formattest.Fixture{}); !res.Passed() {
			t.Fatalf("%+v", res)
		}
	})
	t.Run("R-STOR-010 a checksum file classified apart from its file fails", func(t *testing.T) {
		res := check(sidecarFormat{misclassified: true}, formattest.Fixture{})
		if res.Passed() || !strings.Contains(strings.Join(res.Failures, "\n"), "at its file's coordinate") {
			t.Fatalf("%+v", res)
		}
	})
	t.Run("R-STOR-010 a format with a protocol of its own needs sidecar cases", func(t *testing.T) {
		res := check(sidecarFormat{base: "/api/own/{project}/{key}/"}, formattest.Fixture{})
		if res.Passed() || !strings.Contains(strings.Join(res.Failures, "\n"), "no sidecar cases") {
			t.Fatalf("%+v", res)
		}
	})
	t.Run("R-STOR-010 a declaring format cannot skip check 26", func(t *testing.T) {
		res := check(sidecarFormat{}, formattest.Fixture{Skip: map[formattest.Check]string{formattest.CheckSidecars: "not applicable"}})
		if res.Passed() {
			t.Fatalf("%+v", res)
		}
	})
}
