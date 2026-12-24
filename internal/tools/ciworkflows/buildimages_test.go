package ciworkflows

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestR_HA_033_EveryImageOfTheContainerfileIsPinnedByDigest holds what the release image is built with to the pins (Q-ARCH-1680): each
// FROM names an earlier stage, or a build argument whose value in tools/versions.env carries a digest. A literal image, or a tag put
// together from a version, would let the build of one commit take another toolchain tomorrow.
func TestR_HA_033_EveryImageOfTheContainerfileIsPinnedByDigest(t *testing.T) {
	from := regexp.MustCompile(`^FROM (?:--platform=\S+ )?(\S+)(?: AS (\S+))?$`)
	argument := regexp.MustCompile(`^\$\{([A-Z0-9_]+)\}$`)
	digest := regexp.MustCompile(`^[a-z0-9./_-]+:[A-Za-z0-9._-]+@sha256:[a-f0-9]{64}$`)
	var stages []string
	pinned := 0
	for line := range strings.SplitSeq(readRepoFile(t, "Containerfile"), "\n") {
		if !strings.HasPrefix(line, "FROM ") {
			continue
		}
		m := from.FindStringSubmatch(line)
		if m == nil {
			t.Errorf("%q is not read by this test", line)
			continue
		}
		if a := argument.FindStringSubmatch(m[1]); a != nil {
			pinned++
			if v := pinValue(t, a[1]); !digest.MatchString(v) {
				t.Errorf("%q: %s of tools/versions.env is %q, want <image>:<tag>@sha256:<digest>", line, a[1], v)
			}
		} else if !slices.Contains(stages, m[1]) {
			t.Errorf("%q names neither an earlier stage nor one build argument of tools/versions.env", line)
		}
		if m[2] != "" {
			stages = append(stages, m[2])
		}
	}
	if pinned == 0 || len(stages) == 0 {
		t.Errorf("%d pinned images and %d stages were read: this test checks nothing", pinned, len(stages))
	}
}
