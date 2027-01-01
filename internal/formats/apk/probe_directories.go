package apk

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The connection test reads the directories in effect (formats/alpine.md R-APK-017, Q-APK-108080, api-and-ui.md R-UI-288): an apk tree has
// no file that stands at every address, so the probe asks their indexes in order, and the stage Directories names each as found, missing or
// refused. Where the remote names none and the default ones are missing, both look where an address that ends at a release or a repository
// has its indexes, and the stage offers what is there for apk.directories.
//
//	named directories       ─▶ the first eight, in their order, each by its three indexes
//	none, a preset's address ─▶ the preset's probe path
//	none, another address   ─▶ Alpine's two ─▶ x86_64 ─▶ main/x86_64 ─▶ community/x86_64, each by APKINDEX.tar.gz

// StageDirectories is the format's own stage of the test.
const StageDirectories = "directories"

// The facts of the stage: one per directory, its value the directory's path, and how many more the remote has that the test did not ask.
const (
	factDirectoryFound      = "directoryFound"
	factDirectoryMissing    = "directoryMissing"
	factDirectoryRefused    = "directoryRefused"
	factDirectoryUnanswered = "directoryUnanswered"
	factDirectoriesMore     = "directoriesMore"
)

// maxProbedDirs is how many of a remote's directories a test asks for.
const maxProbedDirs = 8

var (
	_ formats.ProbeCandidates = remoteAdapter{}
	_ formats.ProbeStager     = remoteAdapter{}
)

// likelyDirs are the directories of an address that ends at a repository of a tree or at a release.
func likelyDirs() []string { return []string{"x86_64", "main/x86_64", "community/x86_64"} }

// ProbePaths implements [formats.ProbeCandidates].
func (remoteAdapter) ProbePaths(upstreamURL string, settings json.RawMessage) []string {
	base := baseOf(upstreamURL)
	dirs, presetPath := namedDirsOf(settings, base), presetProbe(base)
	named := len(SettingsOf(settings).Directories) > 0
	var out []string
	switch {
	case named:
		for _, d := range dirs[:min(len(dirs), maxProbedDirs)] {
			out = append(out, probeIndexes(d, presetPath)...)
		}
	case presetPath != "":
		out = []string{presetPath}
	default:
		for _, d := range slices.Concat(dirs, likelyDirs()) {
			out = append(out, d+"/"+IndexV2)
		}
	}
	return out
}

// baseOf is the address of an upstream, nil for one that does not read, which is no preset's.
func baseOf(upstreamURL string) *url.URL {
	base, err := url.Parse(upstreamURL)
	if err != nil {
		return nil
	}
	return base
}

// presetProbe is the probe path of the preset at base, "" for an address of no preset.
func presetProbe(base *url.URL) string {
	for _, p := range presetFacts().UpstreamPresets {
		if discover.SameUpstream(base, p.URL) {
			return cmp.Or(p.ProbePath, ProbePath)
		}
	}
	return ""
}

// probeIndexes are the indexes of a directory, first the kind the address's preset is probed by: OpenWrt's feeds have no other.
func probeIndexes(dir, presetPath string) []string {
	all := directoryIndexes(dir)
	if first := dir + "/" + path.Base(presetPath); slices.Contains(all, first) {
		all = append([]string{first}, slices.DeleteFunc(all, func(ix string) bool { return ix == first })...)
	}
	return all
}

// ProbeStages implements [formats.ProbeStager].
func (remoteAdapter) ProbeStages() []string { return []string{StageDirectories} }

// ProbeStageBytes implements [formats.ProbeStager]: the stage reads no index.
func (remoteAdapter) ProbeStageBytes() int64 { return 0 }

// ProbeStage implements [formats.ProbeStager]. A directory that is not there fails no test: the probe found another.
func (remoteAdapter) ProbeStage(ctx context.Context, _ string, r formats.ProbeRun) formats.ProbeVerdict {
	base := baseOf(r.Upstream)
	dirs, presetPath := namedDirsOf(r.Settings, base), presetProbe(base)
	var v formats.ProbeVerdict
	for _, d := range dirs[:min(len(dirs), maxProbedDirs)] {
		state, known := triedState(r.Tried, d)
		if !known {
			var err error
			if state, err = askState(ctx, r, base, probeIndexes(d, presetPath)); err != nil {
				v.Err = err
				return v
			}
		}
		v.Facts = append(v.Facts, formats.ProbeFact{Name: state, Value: d})
	}
	if more := len(dirs) - maxProbedDirs; more > 0 {
		v.Facts = append(v.Facts, formats.ProbeFact{Name: factDirectoriesMore, Value: strconv.Itoa(more)})
	}
	if len(SettingsOf(r.Settings).Directories) > 0 || presetPath != "" || len(r.Tried) == 0 {
		return v
	}
	// The answer came from a likely directory: the default ones are missing.
	if answered := path.Dir(r.Tried[len(r.Tried)-1].Path); slices.Contains(likelyDirs(), answered) {
		offered, err := likelyFound(ctx, r, base)
		if err != nil {
			v.Err = err
			return v
		}
		v.Offer = &formats.ProbeOffer{Setting: "/" + string(ID) + "/" + settingDirectories, Values: offered}
	}
	return v
}

// triedState is what the probe learned of a directory before it had its answer, which is the last of tried; known is false for one it did
// not ask.
func triedState(tried []formats.ProbeTry, dir string) (state string, known bool) {
	for i, t := range tried {
		switch {
		case path.Dir(t.Path) != dir:
			continue
		case i == len(tried)-1:
			return factDirectoryFound, true
		case t.Refused:
			state = factDirectoryRefused
		case state == "":
			state = factDirectoryMissing
		}
		known = true
	}
	return state, known
}

// askState asks the indexes of a directory until one is there.
func askState(ctx context.Context, r formats.ProbeRun, base *url.URL, indexes []string) (state string, err error) {
	state = factDirectoryMissing
	for _, ix := range indexes {
		a, err := r.Ask(ctx, base.JoinPath(ix))
		switch {
		case err != nil:
			return "", err
		case a.Status >= http.StatusOK && a.Status < http.StatusMultipleChoices:
			return factDirectoryFound, nil
		case errs.ForbidsPath(a.Status, a.Header):
			state = factDirectoryRefused
		case a.Status != http.StatusNotFound && a.Status != http.StatusGone:
			return factDirectoryUnanswered, nil
		}
	}
	return state, nil
}

// likelyFound are the likely directories that hold an index, of which the probe found the first.
func likelyFound(ctx context.Context, r formats.ProbeRun, base *url.URL) ([]string, error) {
	var out []string
	for _, d := range likelyDirs() {
		state, known := triedState(r.Tried, d)
		if !known {
			var err error
			if state, err = askState(ctx, r, base, []string{d + "/" + IndexV2}); err != nil {
				return nil, err
			}
		}
		if state == factDirectoryFound {
			out = append(out, d)
		}
	}
	return out, nil
}
