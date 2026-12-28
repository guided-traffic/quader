package apk

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
)

// The directories a setup's repository lines name (R-APK-021, Q-APK-37450). A line names what stands above the architecture directories:
//
//	v3.24/main/x86_64, v3.25/main/x86_64  ─▶  v<the host's release>/main, once
//	edge/testing/x86_64                   ─▶  edge/testing
//	platform/tools/aarch64                ─▶  platform/tools
//	x86_64                                ─▶  the repository's address

// The facts of the setup: per client its directories, one a line, each as the text between double quotes of a shell, and the number of
// those left out.
const (
	factAlpine      = "alpine"
	factAlpineMore  = "alpineMore"
	factOpenWrt     = "openwrt"
	factOpenWrtMore = "openwrtMore"

	// topDir is the entry of packages whose architecture directory has none above it; no directory of the layout has this name.
	topDir = "."

	// alpineRelease and openwrtRelease are the host's release as its directory is named: v3.25 on Alpine 3.25.1, 25.12 on OpenWrt 25.12.6.
	alpineRelease  = `v$(cut -d. -f1,2 /etc/alpine-release)`
	openwrtRelease = `$(. /etc/openwrt_release; echo "${DISTRIB_RELEASE%.*}")`

	// maxSetupDirs bounds the lines of a snippet.
	maxSetupDirs = 16
)

// The first directories that name a release: of Alpine, its rolling ones included, and of OpenWrt.
var (
	alpineReleaseDir  = regexp.MustCompile(`^v[0-9]+\.[0-9]+$`)
	alpineRollingDir  = regexp.MustCompile(`^(edge|latest-stable)$`)
	openwrtReleaseDir = regexp.MustCompile(`^[0-9]{2}\.[0-9]{2}$`)
)

var _ formats.SetupFacter = (*Format)(nil)

// SetupRoot implements [formats.SetupFacter]: the snippets name every directory, so a request names none.
func (f *Format) SetupRoot(root string) bool { return strings.Trim(root, "/") == "" }

// SetupFacts implements [formats.SetupFacter]: the directories the snippets of each client name, of the architecture directories a local
// repository, or the local members of a virtual one, hold packages in (Q-APK-37450). A directory of a release is named by the release of
// the host that runs the snippet, and only for the distribution whose release it is; Alpine's `edge` and `latest-stable` only where no
// release has the same directory, so that no host mixes them with its release. None for a remote, whose snippet rewrites the
// distribution's lines.
func (f *Format) SetupFacts(repo formats.SetupRepo) formats.SetupFacts {
	facts := map[string]string{}
	if repo.Class == formats.Remote {
		return formats.SetupFacts{Facts: facts}
	}
	dirs := parentDirs(repo.Units)
	name := func(fact, more string, dirs []string) {
		if n := len(dirs) - maxSetupDirs; n > 0 {
			facts[more], dirs = strconv.Itoa(n), dirs[:maxSetupDirs]
		}
		if len(dirs) > 0 {
			facts[fact] = strings.Join(dirs, "\n")
		}
	}
	name(factAlpine, factAlpineMore, alpineLines(dirs))
	name(factOpenWrt, factOpenWrtMore, openwrtLines(dirs))
	return formats.SetupFacts{Facts: facts}
}

// parentDirs are the distinct directories above architecture directories, topDir for none, in the order of units. A unit outside the
// layout is left out: a snippet writes only the characters of a directory name.
func parentDirs(units []string) []string {
	var out []string
	for _, unit := range units {
		segs := strings.Split(unit, "/")
		if slices.ContainsFunc(segs, func(s string) bool { return !validDir(s) }) {
			continue
		}
		dir := topDir
		if len(segs) > 1 {
			dir = strings.Join(segs[:len(segs)-1], "/")
		}
		if !slices.Contains(out, dir) {
			out = append(out, dir)
		}
	}
	return out
}

// alpineLines are the directories of an Alpine host's lines: those of its release first, so that the bound cuts none of them before
// another, then the ones without a release.
func alpineLines(dirs []string) []string {
	released, others := byRelease(dirs, alpineReleaseDir, alpineRelease)
	for _, dir := range others {
		first, _, _ := strings.Cut(dir, "/")
		if openwrtReleaseDir.MatchString(first) ||
			alpineRollingDir.MatchString(first) && slices.Contains(released, alpineRelease+strings.TrimPrefix(dir, first)) {
			continue
		}
		released = append(released, dir)
	}
	return released
}

// openwrtLines are the directories of an OpenWrt host's lines, in the order of alpineLines.
func openwrtLines(dirs []string) []string {
	released, others := byRelease(dirs, openwrtReleaseDir, openwrtRelease)
	for _, dir := range others {
		first, _, _ := strings.Cut(dir, "/")
		if !alpineReleaseDir.MatchString(first) && !alpineRollingDir.MatchString(first) {
			released = append(released, dir)
		}
	}
	return released
}

// byRelease parts the directories below a release, each once and written with the host's release, from the others.
func byRelease(dirs []string, release *regexp.Regexp, host string) (released, others []string) {
	for _, dir := range dirs {
		first, _, _ := strings.Cut(dir, "/")
		if !release.MatchString(first) {
			others = append(others, dir)
			continue
		}
		if at := host + strings.TrimPrefix(dir, first); !slices.Contains(released, at) {
			released = append(released, at)
		}
	}
	return released, others
}
