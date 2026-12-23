package v1

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
)

// TestR_CUR_010_TheSectionPreviewCountsWhatTheUpstreamTells: the preview of a sub-section names the level's count of packages where the
// upstream tells one (a namespace of a Galaxy), none where it does not (a scope of the npm registry), and never versions or bytes, which
// no upstream tells of a sub-section (R-CUR-010). Unit, microseconds, no data.
func TestR_CUR_010_TheSectionPreviewCountsWhatTheUpstreamTells(t *testing.T) {
	for _, tc := range []struct {
		name  string
		total int
		want  any
	}{
		{"a level whose count the upstream tells", 3, 3},
		{"a level whose count the upstream does not tell", -1, nil},
	} {
		t.Run("R-CUR-010 "+tc.name, func(t *testing.T) {
			out := sectionPreview(map[string]any{"versions": 2, "bytes": int64(9)}, discover.LevelPage{Total: tc.total})
			if out["packages"] != tc.want || out["versions"] != nil || out["bytes"] != nil || out["note"] != previewNoteSectionUncounted {
				t.Fatalf("the preview: %v", out)
			}
		})
	}
}

// TestR_CUR_010_WhatCountsAsAPreReleaseIsTheFormatsOwnRule: a download leaves out by default what the format's view adapter calls a
// pre-release (Q-CUR-304), for every format alike, whether or not its catalogue flags one; a string that is no version (an OCI tag such
// as latest), a variant and a version of a format without pre-releases are never left out. Unit, microseconds, version strings.
func TestR_CUR_010_WhatCountsAsAPreReleaseIsTheFormatsOwnRule(t *testing.T) {
	for _, tc := range []struct {
		format string
		pre    []string
		taken  []string
	}{
		{"npm", []string{"22.0.0-rc.1"}, []string{"22.0.0"}},
		{"nuget", []string{"1.0.0-beta"}, []string{"1.0.0"}},
		{"pypi", []string{"2.0rc1", "2.0.dev1"}, []string{"2.0", "2.0.post1"}},
		{"maven", []string{"6.0.0-M1", "1.0-SNAPSHOT"}, []string{"6.0.0"}},
		{"cargo", []string{"1.0.0-alpha.1"}, []string{"1.0.0"}},
		{"composer", []string{"1.0.0-RC1", "dev-main"}, []string{"1.0.0"}},
		{"helm", []string{"1.0.0-rc.1"}, []string{"1.0.0"}},
		{"go", []string{"v1.0.0-rc.1"}, []string{"v1.0.0"}},
		{"oci", []string{"3.20-rc1"}, []string{"3.20", "3.20-alpine", "latest", "main", "5a337316c145c553847662d19cbb92f94d336a6b"}},
		{"deb", nil, []string{"1.0~rc1-1", "2.4.1-2"}},
		{"huggingface", nil, []string{"main"}},
		{"ollama", nil, []string{"latest", "1.0-rc1"}},
	} {
		t.Run("R-CUR-010 "+tc.format, func(t *testing.T) {
			o, ok := versionOrder(tc.format)
			if !ok {
				t.Fatalf("%s has no order of versions", tc.format)
			}
			pick := queue.Picker{Order: o}
			for _, v := range tc.pre {
				if take, _ := pick.Take(v, false); take {
					t.Errorf("%s is taken, want it left out as a pre-release", v)
				}
			}
			for _, v := range tc.taken {
				if take, _ := pick.Take(v, false); !take {
					t.Errorf("%s is left out, want it taken", v)
				}
			}
			if pick.Prereleases != len(tc.pre) {
				t.Errorf("%d pre-releases counted, want %d", pick.Prereleases, len(tc.pre))
			}
		})
	}
}

// TestR_CUR_010_APreviewKeepsARoundedSizeApart: the exact sizes are summed, the rounded ones of an upstream's page apart from them, once
// for every build a download stores, and a version of neither is counted as unknown (formats/ollama.md Q-OLL-73). Unit, microseconds.
func TestR_CUR_010_APreviewKeepsARoundedSizeApart(t *testing.T) {
	var got previewSizes
	for _, v := range []discover.VersionFacts{
		{Size: 19_300_000_001},
		{Size: 5, SizeApprox: 7},
		{SizeApprox: 19e9},
		{SizeApprox: 1e9, Builds: []discover.Build{{Format: "mlx"}, {Format: "gguf", Size: 4}}},
		{},
	} {
		got.add(v)
	}
	if want := (previewSizes{exact: 19_300_000_006, approx: 21e9, unknown: 1}); got != want {
		t.Errorf("sizes = %+v, want %+v", got, want)
	}
}

// TestR_OLL_016_AVersionsRowSaysOnlyWhatIsTold: the members only some upstreams tell stand in a version's row where they are told, the
// rounded size only without an exact one. Unit, microseconds.
func TestR_OLL_016_AVersionsRowSaysOnlyWhatIsTold(t *testing.T) {
	row := map[string]any{}
	if modelFacts(row, discover.VersionFacts{Version: "1.0.0", Size: 5, SizeApprox: 7}); len(row) != 0 {
		t.Errorf("a version of another format = %v, want nothing added", row)
	}
	modelFacts(row, discover.VersionFacts{
		SizeApprox: 19e9, Builds: []discover.Build{{Format: "mlx", Size: 3}, {}}, ContextWindow: "1M", Inputs: []string{"text"}, Refused: "no",
	})
	want := map[string]any{
		"sizeApprox": int64(19e9), "builds": []map[string]any{{"format": "mlx", "size": int64(3)}, {}}, "contextWindow": "1M",
		"inputs": []string{"text"}, "refused": "no",
	}
	if !reflect.DeepEqual(row, want) {
		t.Errorf("row = %v, want %v", row, want)
	}
}

// TestR_CUR_010_AStartChecksWhatItNames: a download ahead, its preview and a sync took any name, version and section, so a control
// character or a name longer than its row holds ended in a failure of the database, and a pattern was queued as a package (SR-096). Each
// is refused at its field before anybody's right is asked and before the queue is; a name the format takes and a file's path with
// brackets pass. Unit, the handlers over a queue that counts its calls, milliseconds, strings of about a kilobyte.
func TestR_CUR_010_AStartChecksWhatItNames(t *testing.T) {
	long := func(n int) string { return strings.Repeat("a", n) }
	for _, tc := range []struct{ name, body, pointer, code string }{
		{"a name of 1,025 bytes", `"level":"package","name":"` + long(1025) + `"`, "/name", errs.CodeInvalidName},
		{"a name with a control character", `"level":"package","name":"left\u0000pad"`, "/name", errs.CodeInvalidName},
		{"a name with a wildcard", `"level":"package","name":"left-*"`, "/name", errs.CodeInvalidName},
		{"a name the format does not take", `"level":"package","name":"@acme"`, "/name", errs.CodeInvalidName},
		{"a version of 257 bytes", `"level":"version","name":"left-pad","version":"` + long(257) + `"`, "/version", errs.CodeInvalidVersion},
		{"a version with a control character", `"level":"version","name":"left-pad","version":"1.0\u001b"`, "/version", errs.CodeInvalidVersion},
		{"a section of 1,025 bytes", `"level":"section","section":"` + long(1025) + `"`, "/section", errs.CodeValidation},
		{"a section with a control character", `"level":"section","section":"@acme\u0007"`, "/section", errs.CodeValidation},
	} {
		m := &memQueue{}
		s := queueServer(t, m)
		for what, h := range map[string]func(http.ResponseWriter, *http.Request){
			"the start": func(w http.ResponseWriter, r *http.Request) {
				s.StartRemoteDownload(w, r, "it", "npm-remote", gen.StartRemoteDownloadParams{})
			},
			"the preview": func(w http.ResponseWriter, r *http.Request) { s.PreviewRemoteDownload(w, r, "it", "npm-remote") },
			"the sync": func(w http.ResponseWriter, r *http.Request) {
				s.CreateRemoteDownloadSync(w, r, "it", "npm-remote", gen.CreateRemoteDownloadSyncParams{})
			},
		} {
			if what == "the sync" && strings.Contains(tc.body, `"level":"version"`) {
				continue // a sync takes no version
			}
			t.Run("R-CUR-010 "+what+", "+tc.name, func(t *testing.T) {
				a := askQueue(t, queueCaller(t, "mia", false), http.MethodPost, "{"+tc.body+"}", h)
				fields, _ := a.doc["errors"].([]any)
				if len(fields) != 1 || a.status != http.StatusUnprocessableEntity || a.doc["code"] != tc.code || fields[0].(map[string]any)["pointer"] != tc.pointer {
					t.Errorf("%d %v, want 422 %s at %s", a.status, a.doc, tc.code, tc.pointer)
				}
				if m.calls != 0 {
					t.Errorf("the queue was asked %d times", m.calls)
				}
			})
		}
	}
	for _, ok := range []struct {
		format string
		in     downloadRequest
	}{
		{"npm", downloadRequest{Name: "@acme/a", Version: "1.0.0"}},
		{"generic", downloadRequest{Name: "builds/[nightly]/{x}.zip"}},
		{"npm", downloadRequest{Name: long(200), Version: long(256)}},
	} {
		if err := checkDownloadNames(ok.format, ok.in); err != nil {
			t.Errorf("R-CUR-010 %s %q is refused: %v", ok.format, ok.in.Name, err)
		}
	}
}
