package files

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/enforce"
	vstore "github.com/guided-traffic/quader/internal/vuln/store"
)

// imageSeam is a format whose paths "<name>/manifests/<digest>" and "<name>/tags/<tag>" hold an image's manifest.
type imageSeam struct{ packageSeam }

func (*imageSeam) ImageManifest(_ repository.Repository, path string) (string, bool) {
	for _, dir := range []string{"/manifests/", "/tags/"} {
		if name, _, ok := strings.Cut(path, dir); ok {
			return name, true
		}
	}
	return "", false
}

// imageVerdicts answers the verdict of a manifest by the first byte of its digest and keeps what it was asked.
type imageVerdicts struct {
	of    map[byte]vstore.ImageVerdict
	asked []string
}

func (v *imageVerdicts) Verdict(_ context.Context, _ int64, name string, digest [32]byte, _ string, _ bool) (vstore.ImageVerdict, error) {
	v.asked = append(v.asked, name)
	return v.of[digest[0]], nil
}

// TestR_VULN_015_ABlockedImagesManifestIsRefusedOnFiles: the manifest of an image is refused through /files/ as the registry route refuses
// it, by its digest, as the manifest item and as the item of a tag, in a download, in what a screen asks of it and as the source of a copy;
// an image that is not blocked and a layer are served, and a layer costs no question. Unit tier, no bodies, microseconds.
func TestR_VULN_015_ABlockedImagesManifestIsRefusedOnFiles(t *testing.T) {
	const blocked, unscanned, clean = 1, 2, 3
	policy := vuln.Policy{Enabled: true, Enforcement: vuln.EnforceBlocks, OnMissingData: vuln.MissingBlock, Covered: true, Ecosystem: advisory.EcosystemOCI}
	for _, tc := range []struct {
		name, path string
		digest     byte
		version    int64
		code       string
		asked      []string
	}{
		{"a blocked manifest", "team/app/manifests/sha256:01", blocked, 0, errs.CodeVulnerabilityBlocked, []string{"team/app"}},
		{"the tag of a blocked manifest", "team/app/tags/1.0", blocked, 7, errs.CodeVulnerabilityBlocked, []string{"team/app"}},
		{"an image not scanned yet", "team/app/manifests/sha256:02", unscanned, 0, errs.CodeVulnerabilityDataMissing, []string{"team/app"}},
		{"a clean image", "team/app/manifests/sha256:03", clean, 0, "", []string{"team/app"}},
		{"a layer", "team/app/blobs/sha256:01", blocked, 0, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := &imageVerdicts{of: map[byte]vstore.ImageVerdict{
				blocked:   {Image: true, Detected: true, Row: vuln.BlockRow{FindingID: "f", AdvisoryID: "CVE-2099-1", Kind: advisory.KindVulnerability, Status: vuln.StatusBlocked}},
				unscanned: {Image: true},
				clean:     {Image: true, Detected: true},
			}}
			repo := repository.Repository{ID: "5", Name: qr("images"), Class: repository.Local, Format: "imagefmt"}
			svc, err := New(Options{
				Items: &store{found: true, live: items.Item{
					ID: 1, Kind: items.KindFile, Path: tc.path, Digest: blob.Digest{tc.digest}, VersionID: tc.version, Policy: policy,
				}},
				Formats: &imageSeam{}, Repos: repos{"images": repo},
				Enforce: enforce.New(enforce.Options{Enabled: true, States: completeData{}, Images: v}),
			})
			if err != nil {
				t.Fatal(err)
			}
			c := caller(&access{allow: true})
			_, err = svc.Stat(t.Context(), c, qr("images"), repository.Cleaned{Path: tc.path})
			if e, _ := errs.As(err); (err == nil) != (tc.code == "") || err != nil && (e == nil || e.Code != tc.code) {
				t.Errorf("a download answers %v, want the code %q", err, tc.code)
			}
			if !slices.Equal(v.asked, tc.asked) {
				t.Errorf("the download asked for the images %v, want %v", v.asked, tc.asked)
			}
			if code, err := svc.Hold(t.Context(), c, qr("images"), tc.path); err != nil || code != tc.code {
				t.Errorf("a screen reads %q, %v, want %q", code, err, tc.code)
			}
			it, _, err := svc.keptFrom(c, repo, nil, serves).live(t.Context(), svc.liveRef(repo, tc.path, true), tc.path)
			if err != nil {
				t.Fatal(err)
			}
			_, code, err := svc.asDownload(t.Context(), c, repo, tc.path, it, nil, false)
			if err != nil || code != tc.code {
				t.Errorf("a copy reads %q, %v, want %q", code, err, tc.code)
			}
		})
	}
}

// completeData is a data state in which every ecosystem's advisories are imported.
type completeData struct{}

func (completeData) State(string) advisory.DataState { return advisory.DataState{Complete: true} }
