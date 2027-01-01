package rpm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_RPM_018_TheConnectionTestReadsThePackageList: the stage Package list reads the primary that repomd.xml names, in the root the test
// asked, and fails where the list names another server, naming it, where it does not come, and where a remote would refuse it. A list
// past the stage's bound, whose transfer ends there, and a root that lists its packages in the SQLite form alone pass as not checked
// (Q-RPM-99680). No network; lists of under 1 KB, and one of 2 KB against a bound of 1 KB.
func TestR_RPM_018_TheConnectionTestReadsThePackageList(t *testing.T) {
	const list, root = "repodata/0a-primary.xml", "10/os/"
	const clean = `<metadata xmlns="http://linux.duke.edu/metadata/common" packages="1"><package type="rpm"><location href="Packages/a.rpm"/></package></metadata>`
	elsewhere := strings.Replace(clean, "<location ", `<location xml:base="https://packages.quader.invalid/" `, 1)
	repomd := func(typ, location string) string {
		return fmt.Sprintf(`<repomd xmlns="http://linux.duke.edu/metadata/repo"><data type=%q><checksum type="sha256">%s</checksum><location href=%q/></data></repomd>`,
			typ, strings.Repeat("0a", 32), location)
	}
	whole := []formats.ProbeFact{{Name: "size", Value: strconv.Itoa(len(clean))}}
	for name, c := range map[string]struct {
		upstream, repomd, list string
		status                 int
		fails                  error
		code, says             string
		facts                  []formats.ProbeFact
		asked                  []string
	}{
		"another server": {
			repomd: repomd("primary", list), list: elsewhere,
			code: "rpm_package_list_elsewhere", says: `"https://packages.quader.invalid/"`, asked: []string{root + list},
		},
		"a clean list": {repomd: repomd("primary", list), list: clean, facts: whole, asked: []string{root + list}},
		"a clean list of a root that is the remote": {
			upstream: remoteUpstream + "/" + root, repomd: repomd("primary", list), list: clean, facts: whole, asked: []string{list},
		},
		"past the bound": {
			repomd: repomd("primary", list), list: strings.Replace(elsewhere, "<package ", strings.Repeat(" ", 2048)+"<package ", 1),
			facts: []formats.ProbeFact{{Name: "size", Value: "> 1024"}, {Name: "checkedAgainst", Value: "not_checked"}}, asked: []string{root + list},
		},
		"the SQLite form alone": {
			repomd: repomd("primary_db", "repodata/0a-primary.sqlite.bz2"), facts: []formats.ProbeFact{{Name: "checkedAgainst", Value: "no_list_read"}},
		},
		"no such file":       {repomd: repomd("primary", list), status: http.StatusNotFound, code: "rpm_package_list_unreadable", says: "answered 404", asked: []string{root + list}},
		"no list":            {repomd: repomd("primary", list), list: "not found", code: "rpm_package_list_unreadable", says: "is not one Quader reads", asked: []string{root + list}},
		"an unread form":     {repomd: repomd("primary", list+".lzma"), list: clean, code: "rpm_package_list_unreadable", says: "a compression Quader does not read", asked: []string{root + list + ".lzma"}},
		"a failed transfer":  {repomd: repomd("primary", list), list: clean[:60], fails: io.ErrUnexpectedEOF, asked: []string{root + list}},
		"a list beyond root": {repomd: repomd("primary", "../repodata/0a-primary.xml"), code: probeRepoMDUnreadable, says: "is not a path inside the root"},
	} {
		t.Run(name, func(t *testing.T) {
			var asked []string
			ended := false
			upstream := c.upstream
			if upstream == "" {
				upstream = remoteUpstream + "/"
			}
			v := probePackageList(t.Context(), formats.ProbeRun{
				Upstream: upstream,
				Answer:   formats.ProbeAnswer{Address: remoteUpstream + "/" + root + "repodata/repomd.xml", Status: http.StatusOK, Body: []byte(c.repomd)},
				Fetch: func(_ context.Context, rel string, w io.Writer) (formats.ProbeAnswer, error) {
					asked = append(asked, rel)
					a := formats.ProbeAnswer{Address: upstream + rel, Status: max(c.status, http.StatusOK)}
					for part := range slices.Chunk([]byte(c.list), 512) {
						if _, err := w.Write(part); err != nil {
							ended = true
							return a, err
						}
					}
					return a, c.fails
				},
			}, 1024)
			if !errors.Is(v.Err, c.fails) || v.Code != c.code || !strings.Contains(v.Message, c.says) || !slices.Equal(v.Facts, c.facts) {
				t.Errorf("%q %q (%v) with %v, want %q saying %q (%v) with %v", v.Code, v.Message, v.Err, v.Facts, c.code, c.says, c.fails, c.facts)
			}
			if !slices.Equal(asked, c.asked) || (name == "past the bound") != ended && c.code == "" {
				t.Errorf("asked %q, ended by the stage %v, want %q", asked, ended, c.asked)
			}
		})
	}
	if s, ok := any(remoteAdapter{}).(formats.ProbeStager); !ok || !slices.Equal(s.ProbeStages(), []string{"packageList"}) || s.ProbeStageBytes() != probeRepoMDBytes {
		t.Error("the remote has no stage Package list that reads what the stage Signature read")
	}
}

// TestR_RPM_018_AListStillArrivingAsItsTimeEndsPasses: a list that has come in part when the time of its request ends passes as not
// checked; one of which nothing came fails as any request (Q-RPM-99680). A server on loopback and the client's own time; 0.2 s, a few bytes.
func TestR_RPM_018_AListStillArrivingAsItsTimeEndsPasses(t *testing.T) {
	for part, want := range map[string]string{"<metadata>": "not_checked", "": ""} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, part)
			_ = http.NewResponseController(w).Flush()
			<-r.Context().Done()
		}))
		t.Cleanup(srv.Close)
		client := &http.Client{Timeout: 100 * time.Millisecond}
		v := remoteAdapter{}.ProbeStage(t.Context(), StagePackageList, formats.ProbeRun{
			Upstream: srv.URL + "/",
			Answer: formats.ProbeAnswer{Address: srv.URL + "/repodata/repomd.xml", Status: http.StatusOK, Body: []byte(
				`<repomd xmlns="http://linux.duke.edu/metadata/repo"><data type="primary"><checksum type="sha256">` + strings.Repeat("0a", 32) +
					`</checksum><location href="repodata/0a-primary.xml"/></data></repomd>`)},
			Fetch: func(ctx context.Context, rel string, w io.Writer) (formats.ProbeAnswer, error) {
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/"+rel, nil)
				if err != nil {
					return formats.ProbeAnswer{}, err
				}
				resp, err := client.Do(req)
				if err != nil {
					return formats.ProbeAnswer{}, err
				}
				defer func() { _ = resp.Body.Close() }()
				_, err = io.Copy(w, resp.Body)
				return formats.ProbeAnswer{Address: req.URL.String(), Status: resp.StatusCode}, err
			},
		})
		if want == "" && !errors.Is(v.Err, context.DeadlineExceeded) ||
			want != "" && (v.Err != nil || v.Code != "" || !slices.Contains(v.Facts, formats.ProbeFact{Name: "checkedAgainst", Value: want})) {
			t.Errorf("after %q: %+v, want %q", part, v, want)
		}
	}
}
