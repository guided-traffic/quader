package v1

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln/report"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// failedScan is the image scanning's store with one failed scan.
type failedScan struct {
	report.ImageReader
	last store.ImageScanFailure
}

func (f failedScan) DB(context.Context) (store.ImageDB, bool, error) {
	return store.ImageDB{}, false, nil
}

func (f failedScan) ScanStates(context.Context, string, time.Duration) ([]store.ImageScanGroup, *store.ImageScanFailure, error) {
	return []store.ImageScanGroup{{State: store.ImageScanFailed, Code: f.last.Code, N: 1}}, &f.last, nil
}

// TestR_CUR_015_TheLastFailureOfTheImageScansNamesNoWaitingImage: the image scanning's page tells a reader of the settings who does not
// decide a remote's requests no repository, image, digest or text of a failed scan whose manifest only a waiting tag holds, or whose image
// has no delivered tag; the code, the attempts and the time stay. A delivered image's failure and every failure of a caller who decides
// are told whole, and a set that cannot be read is an error, no answer. Unit, milliseconds, no data.
func TestR_CUR_015_TheLastFailureOfTheImageScansNamesNoWaitingImage(t *testing.T) {
	key := qname.Repo{Project: "upstream", Key: "images"}
	repos := packagesReader{repos: map[string]repository.Repository{"images": {
		ID: "2", Name: key, Class: repository.Remote, Format: "oci", ProjectID: "p-upstream", Upstream: &repository.UpstreamFacts{},
	}}}
	digest := func(c string) string { return "sha256:" + strings.Repeat(c, 64) }
	waiting, delivered := digest("a"), digest("b")
	withheld := func(context.Context, []int64) (map[int64]rc.Withheld, error) {
		w := rc.NewWithheld([]string{"app", "tool"}, map[string][]string{"app": {"1.0", "rc"}, "tool": {"2.0"}},
			func(name, version string) bool { return name == "app" && version != "rc" })
		return map[int64]rc.Withheld{2: w.SetContent(func(context.Context) (map[string][]string, error) {
			return map[string][]string{"app": {"app/_manifests/" + waiting}}, nil
		})}, nil
	}
	env := newSigEnv(t)
	for _, c := range []struct {
		name, caller, image, digest string
		decides, unreadable         bool
		told                        bool
		code                        int
	}{
		{name: "a waiting tag's manifest", caller: "auditor", image: "app", digest: waiting, code: http.StatusOK},
		{name: "an image without a delivered tag", caller: "auditor", image: "tool", digest: delivered, code: http.StatusOK},
		{name: "a delivered tag's manifest", caller: "auditor", image: "app", digest: delivered, told: true, code: http.StatusOK},
		{name: "a waiting tag's manifest, to who decides", caller: "admin", image: "app", digest: waiting, decides: true, told: true, code: http.StatusOK},
		{name: "a set nobody can read", caller: "auditor", image: "app", digest: waiting, unreadable: true, code: http.StatusInternalServerError},
	} {
		t.Run(c.name, func(t *testing.T) {
			const detail = "the image is too large"
			rep, err := report.New(report.Options{
				Store: &store.API{}, Repositories: repos, Config: report.Config{Enabled: true},
				Images: failedScan{last: store.ImageScanFailure{RepoID: 2, Repository: key.String(), Name: c.image, Digest: c.digest, Code: "image_too_large", Detail: detail, Attempts: 3}},
			})
			if err != nil {
				t.Fatal(err)
			}
			dec := sigDecider{manage: map[qname.Repo]bool{key: c.decides}}
			s := env.setup(t, newFakeSigStore(), sigCallers()[c.caller], func(o *Options) {
				o.Withheld = withheld
				if c.unreadable {
					o.Withheld = func(context.Context, []int64) (map[int64]rc.Withheld, error) { return nil, errors.New("unreadable") }
				}
				o.Vuln, o.Repositories.Reader = VulnServices{Report: rep, Decider: dec, Scoper: dec}, repos
			})
			w := s.get("/api/v1/vulnerabilities/image-scans")
			if w.Code != c.code {
				t.Fatalf("%d %s, want %d", w.Code, w.Body, c.code)
			}
			if c.code != http.StatusOK {
				return
			}
			var body struct {
				Failed      int64
				LastFailure map[string]any
			}
			sigBody(t, w, &body)
			f := body.LastFailure
			if body.Failed != 1 || f["code"] != "image_too_large" || f["attempts"] != float64(3) {
				t.Errorf("the failure is %v of %d, want its code and attempts", f, body.Failed)
			}
			for member, want := range map[string]string{"repository": key.String(), "image": c.image, "digest": c.digest, "detail": detail} {
				if got, has := f[member]; has != c.told || c.told && got != want {
					t.Errorf("%s is %v (told %t), want told %t", member, got, has, c.told)
				}
			}
		})
	}
}
