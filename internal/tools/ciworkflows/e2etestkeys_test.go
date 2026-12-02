package ciworkflows

import (
	"regexp"
	"strings"
	"testing"
)

// TestR_MAL_033_TheReleaseBuildsTrustOnlyClamAVsKeys: the build tag e2etestkeys, whose database task trusts the tests' keys in place of
// ClamAV's (internal/malware/database/keys_e2etestkeys.go), reaches only the image of the end-to-end legs. The release image (build.yml)
// passes no GO_TAGS and the Containerfile's default is empty; make build sets no tags and make image none by default; the image Trivy
// scans is built without it. The image of the kind legs, which carries it, is built by the job image of release.yml and of
// performance.yml with make image-e2e, saved as the artifact quader-image and never pushed. Milliseconds.
func TestR_MAL_033_TheReleaseBuildsTrustOnlyClamAVsKeys(t *testing.T) {
	t.Parallel()
	release := readRepoFile(t, ".github/workflows/build.yml")
	if strings.Contains(release, "e2etestkeys") || strings.Contains(release, "GO_TAGS") {
		t.Error("build.yml, the release image, names the build tags of the end-to-end image")
	}
	containerfile := readRepoFile(t, "Containerfile")
	if !regexp.MustCompile(`(?m)^ARG GO_TAGS=$`).MatchString(containerfile) || strings.Contains(containerfile, "e2etestkeys\n") {
		t.Error("the Containerfile's GO_TAGS has a default; a build without the argument must carry no tag")
	}
	makefile := readRepoFile(t, "Makefile")
	if !regexp.MustCompile(`(?m)^GO_TAGS \?=$`).MatchString(makefile) {
		t.Error("the Makefile's GO_TAGS has a default; make image must build without tags unless asked")
	}
	if m := regexp.MustCompile(`(?m)^build:.*\n\t(.*)$`).FindStringSubmatch(makefile); m == nil || strings.Contains(m[1], "-tags") {
		t.Errorf("make build sets build tags: %v", m)
	}
	if !regexp.MustCompile(`(?m)^image-e2e:.*\n\t\$\(MAKE\) image GO_TAGS=e2etestkeys$`).MatchString(makefile) {
		t.Error("make image-e2e does not build make image with GO_TAGS=e2etestkeys")
	}
	w := loadWorkflows(t)
	for _, s := range w["release.yml"].Jobs["container-scan"].Steps {
		if strings.Contains(s.Run, "make image") && (strings.Contains(s.Run, "image-e2e") || strings.Contains(s.Run, "GO_TAGS")) {
			t.Errorf("the image Trivy scans is built with build tags: %s", s.Run)
		}
	}
	for _, file := range []string{"release.yml", "performance.yml"} {
		img, ok := w[file].Jobs["image"]
		if !ok {
			t.Fatalf("%s has no job image", file)
		}
		built := false
		for _, s := range img.Steps {
			built = built || strings.Contains(s.Run, "make image-e2e IMAGE=guidedtraffic/quader:dev")
			if strings.Contains(s.Run, "docker push") || strings.HasPrefix(s.Uses, "docker/build-push-action@") {
				t.Errorf("%s job image pushes: step %q", file, s.Name)
			}
		}
		if !built {
			t.Errorf("%s job image does not build the kind legs' image with make image-e2e", file)
		}
	}
}
