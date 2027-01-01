package ciworkflows

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// imagesOfTwoPins are the images of tools/versions.env that more than one pin names, each with the reason. A pin of its own is a second
// place where a version can stay behind: an entry here needs more than another use of the image.
var imagesOfTwoPins = []struct {
	pins   []string
	reason string
}{
	{[]string{"NUGETVECTORS_SDK_IMAGE", "E2E_NUGETCLIENTS_SDK_IMAGE"}, "Q-ARCH-279: the clients' SDK is checked against the one that wrote the golden vectors (make versions-check)"},
	{[]string{"E2E_TERRAFORMCLIENTS_BASE_IMAGE", "E2E_OLLAMACLIENTS_BASE_IMAGE", "E2E_VSXCLIENTS_BASE_IMAGE"}, "the base of a format's client follows what that client runs on; the three stand on Debian 13 today"},
	{[]string{"E2E_HUGGINGFACECLIENTS_HF_IMAGE", "E2E_PYPICLIENTS_IMAGE"}, "the base of a format's client follows the Python that client runs on, with the constraints resolved for it"},
}

// TestAnImageHasOnePin holds that no two pins of tools/versions.env name the same image, tag and digest, but those of imagesOfTwoPins.
func TestAnImageHasOnePin(t *testing.T) {
	t.Parallel()
	pins := map[string][]string{}
	for _, m := range regexp.MustCompile(`(?m)^([A-Z0-9_]+)=(\S+@sha256:[0-9a-f]{64})$`).FindAllStringSubmatch(readRepoFile(t, "tools/versions.env"), -1) {
		pins[m[2]] = append(pins[m[2]], m[1])
	}
	if len(pins) < 20 {
		t.Fatalf("tools/versions.env: %d images pinned by digest read, want the release's, the dev profile's and the clients'", len(pins))
	}
	excused := map[string]bool{}
	for _, e := range imagesOfTwoPins {
		excused[strings.Join(slices.Sorted(slices.Values(e.pins)), " ")] = false
	}
	for _, image := range slices.Sorted(maps.Keys(pins)) {
		if len(pins[image]) < 2 {
			continue
		}
		names := strings.Join(slices.Sorted(slices.Values(pins[image])), " ")
		if _, ok := excused[names]; !ok {
			t.Errorf("%s is the image of %d pins (%s): keep one and let the others' users read it", image, len(pins[image]), names)
			continue
		}
		excused[names] = true
	}
	for names, used := range excused {
		if !used {
			t.Errorf("imagesOfTwoPins excuses %s, which name one image no more: drop the entry", names)
		}
	}
}
