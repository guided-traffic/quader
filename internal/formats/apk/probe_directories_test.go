package apk

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

const plainUpstream, wrtUpstream = "https://apk.example.org/v3.25/", "https://downloads.openwrt.org/"

// directoriesMember is a settings member that names dirs, `{}` for none.
func directoriesMember(t *testing.T, dirs ...string) json.RawMessage {
	t.Helper()
	if len(dirs) == 0 {
		return json.RawMessage(`{}`)
	}
	raw, err := json.Marshal(map[string][]string{"directories": dirs})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// manyDirs are n directories of a tree.
func manyDirs(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "r" + strconv.Itoa(i) + "/main/x86_64"
	}
	return out
}

// TestR_APK_017_TheProbeAsksForTheDirectoriesInEffect: the connection test's probe asks for the indexes of the directories the settings
// name, at most eight of them, in their order; without a name for the file of the preset at the address; at another address for Alpine's
// two and then for the likely ones (Q-APK-108080). Microseconds, no data.
func TestR_APK_017_TheProbeAsksForTheDirectoriesInEffect(t *testing.T) {
	three := func(d string) []string { return []string{d + "/" + IndexV2, d + "/" + IndexV3, d + "/" + IndexOpenWrt} }
	eight := []string{}
	for _, d := range manyDirs(8) {
		eight = append(eight, three(d)...)
	}
	for what, c := range map[string]struct {
		upstream string
		dirs     []string
		want     []string
	}{
		"two named":                 {plainUpstream, []string{"main/x86_64", "x86_64"}, append(three("main/x86_64"), three("x86_64")...)},
		"nine named":                {plainUpstream, manyDirs(9), eight},
		"none, Alpine's address":    {"https://cdn.alpinelinux.org/", nil, []string{ProbePath}},
		"none, OpenWrt's":           {wrtUpstream, nil, []string{OpenWrtProbePath}},
		"one named below OpenWrt's": {wrtUpstream, []string{"snapshots/packages/x86_64/base"}, []string{"snapshots/packages/x86_64/base/" + IndexOpenWrt, "snapshots/packages/x86_64/base/" + IndexV2, "snapshots/packages/x86_64/base/" + IndexV3}},
		"none, another address": {plainUpstream, nil, []string{
			"latest-stable/main/x86_64/" + IndexV2, "latest-stable/community/x86_64/" + IndexV2, "x86_64/" + IndexV2, "main/x86_64/" + IndexV2, "community/x86_64/" + IndexV2,
		}},
	} {
		if got := (remoteAdapter{}).ProbePaths(c.upstream, directoriesMember(t, c.dirs...)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", what, got, c.want)
		}
	}
}

// probed is the run of a test's stage directories below upstream: what the probe asked before its answer, with the status of each path
// (404 for one not named), and the stage's own requests, which asked collects.
func probed(t *testing.T, upstream string, settings json.RawMessage, status map[string]int, asked *[]string) formats.ProbeRun {
	t.Helper()
	of := func(p string) int {
		if s := status[p]; s != 0 {
			return s
		}
		return http.StatusNotFound
	}
	var tried []formats.ProbeTry
	for _, p := range (remoteAdapter{}).ProbePaths(upstream, settings) {
		s := of(p)
		tried = append(tried, formats.ProbeTry{Path: p, Status: s, Refused: s == http.StatusForbidden})
		if s != http.StatusNotFound && s != http.StatusForbidden {
			break
		}
	}
	return formats.ProbeRun{
		Settings: settings, Upstream: upstream, Tried: tried,
		Ask: func(_ context.Context, u *url.URL) (formats.ProbeAnswer, error) {
			p := strings.TrimPrefix(u.String(), upstream)
			*asked = append(*asked, p)
			if s := of(p); s > 0 {
				return formats.ProbeAnswer{Address: u.String(), Status: s, Header: http.Header{}}, nil
			}
			return formats.ProbeAnswer{}, errors.New("no connection")
		},
	}
}

// TestR_APK_017_TheStageDirectoriesNamesEachDirectory: the stage names each directory in effect as found, missing, refused or not
// answered, the first eight and the number of the rest, and asks for none the probe asked for already. It offers the likely directories
// that are there only where none is named, the address is no preset's and the default ones are missing. Microseconds, no data.
func TestR_APK_017_TheStageDirectoriesNamesEachDirectory(t *testing.T) {
	const main, community = "latest-stable/main/x86_64", "latest-stable/community/x86_64"
	v2 := func(d string) string { return d + "/" + IndexV2 }
	v3 := func(d string) string { return d + "/" + IndexV3 }
	wrt := func(d string) string { return d + "/" + IndexOpenWrt }
	nine := manyDirs(9)
	var feeds []string
	for _, d := range openwrtDirs() {
		feeds = append(feeds, "directoryMissing "+d)
	}
	feeds[0] = "directoryFound " + openwrtDirs()[0]
	for what, c := range map[string]struct {
		upstream string
		dirs     []string
		status   map[string]int
		facts    []string
		asked    []string
		offer    []string
		fails    bool
	}{
		"found, missing and refused": {
			upstream: plainUpstream, dirs: []string{"gone/x86_64", "main/x86_64", "closed/x86_64", "busy/x86_64"},
			status: map[string]int{v3("main/x86_64"): 200, v2("closed/x86_64"): 403, v2("busy/x86_64"): 503},
			facts:  []string{"directoryMissing gone/x86_64", "directoryFound main/x86_64", "directoryRefused closed/x86_64", "directoryUnanswered busy/x86_64"},
			asked:  []string{v2("closed/x86_64"), v3("closed/x86_64"), wrt("closed/x86_64"), v2("busy/x86_64")},
		},
		"nine named": {
			upstream: plainUpstream, dirs: nine, status: map[string]int{v2(nine[7]): 200, v2(nine[8]): 200},
			facts: []string{
				"directoryMissing " + nine[0], "directoryMissing " + nine[1], "directoryMissing " + nine[2], "directoryMissing " + nine[3], "directoryMissing " + nine[4],
				"directoryMissing " + nine[5], "directoryMissing " + nine[6], "directoryFound " + nine[7], "directoriesMore 1",
			},
		},
		"none named, the default ones there": {
			upstream: plainUpstream, status: map[string]int{v2(main): 200, v2(community): 200},
			facts: []string{"directoryFound " + main, "directoryFound " + community}, asked: []string{v2(community)},
		},
		"none named, a release's address": {
			upstream: plainUpstream, status: map[string]int{v2("main/x86_64"): 200, v2("community/x86_64"): 200},
			facts: []string{"directoryMissing " + main, "directoryMissing " + community}, asked: []string{v2("community/x86_64")},
			offer: []string{"main/x86_64", "community/x86_64"},
		},
		"none named, a repository's address": {
			upstream: plainUpstream, status: map[string]int{v2("x86_64"): 200},
			facts: []string{"directoryMissing " + main, "directoryMissing " + community}, asked: []string{v2("main/x86_64"), v2("community/x86_64")},
			offer: []string{"x86_64"},
		},
		"OpenWrt's preset": {
			upstream: wrtUpstream, status: map[string]int{OpenWrtProbePath: 200}, facts: feeds,
			asked: func() (out []string) {
				for _, d := range openwrtDirs()[1:] {
					out = append(out, wrt(d), v2(d), v3(d))
				}
				return out
			}(),
		},
		"no connection": {
			upstream: plainUpstream, dirs: []string{"main/x86_64", "x86_64"}, status: map[string]int{v2("main/x86_64"): 200, v2("x86_64"): -1},
			facts: []string{"directoryFound main/x86_64"}, asked: []string{v2("x86_64")}, fails: true,
		},
	} {
		t.Run(what, func(t *testing.T) {
			var asked, facts []string
			settings := directoriesMember(t, c.dirs...)
			v := remoteAdapter{}.ProbeStage(t.Context(), StageDirectories, probed(t, c.upstream, settings, c.status, &asked))
			for _, f := range v.Facts {
				facts = append(facts, f.Name+" "+f.Value)
			}
			if v.Code != "" || (v.Err != nil) != c.fails || !slices.Equal(facts, c.facts) {
				t.Errorf("the stage says %q, %q, %v; want %q", facts, v.Code, v.Err, c.facts)
			}
			if !slices.Equal(asked, c.asked) {
				t.Errorf("the stage asked for %q, want %q", asked, c.asked)
			}
			var want *formats.ProbeOffer
			if c.offer != nil {
				want = &formats.ProbeOffer{Setting: "/apk/directories", Values: c.offer}
			}
			if !reflect.DeepEqual(v.Offer, want) {
				t.Errorf("the stage offers %+v, want %+v", v.Offer, want)
			}
		})
	}
}

// TestR_APK_017_AProbeThatFindsNoIndexNamesTheSetting: an answer that says nothing is there names the setting that helps and the address
// asked; another answer is no such hint. Microseconds, no data.
func TestR_APK_017_AProbeThatFindsNoIndexNamesTheSetting(t *testing.T) {
	const address = "https://apk.example.org/v3.25/latest-stable/main/x86_64/APKINDEX.tar.gz"
	for status, want := range map[int]bool{http.StatusNotFound: true, http.StatusGone: true, http.StatusForbidden: false, http.StatusOK: false} {
		h, ok := remoteAdapter{}.ProbeHint(formats.ProbeAnswer{Address: address, Status: status})
		if ok != want || ok && (h.Code != HintDirectoryMissing || !strings.Contains(h.Message, address) || !strings.Contains(h.Message, "v3.25/main/aarch64")) {
			t.Errorf("%d: %+v, %v; want a hint %v", status, h, ok, want)
		}
	}
}
