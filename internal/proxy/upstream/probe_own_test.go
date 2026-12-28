package upstream

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/workmem"
)

// stagedBodyBytes is the bound of the test format stagedfmt's own stages: more than the 64 KiB of the stage Format.
const stagedBodyBytes = 2 * maxProbeBody

// stagedStage runs the own stages of the test format stagedfmt, an index of lines "<file> <sha256>": count reads the whole index, names
// its lines and carries the first; fetch asks that file and holds it to its sum.
func stagedStage(ctx context.Context, name string, r catalog.ProbeRun) catalog.ProbeVerdict {
	switch name {
	case "count":
		release, err := workmem.Charge(ctx, int64(len(r.Answer.Body)))
		if err != nil {
			return catalog.ProbeVerdict{Err: err}
		}
		defer release()
		lines := strings.Split(strings.TrimSpace(string(r.Answer.Body)), "\n")
		return catalog.ProbeVerdict{Facts: []catalog.ProbeFact{{Name: "entries", Value: strconv.Itoa(len(lines))}}, Carry: lines[0]}
	case "fetch":
		file, sum, _ := strings.Cut(r.Carry.(string), " ")
		h := sha256.New()
		a, err := r.Fetch(ctx, file+"?from=index", h)
		if err != nil {
			return catalog.ProbeVerdict{Code: "stagedfmt_unreachable", Message: err.Error()}
		}
		facts := []catalog.ProbeFact{{Name: "read", Value: strconv.Itoa(len(a.Body))}, {Name: "reached", Value: a.Reached}}
		if hex.EncodeToString(h.Sum(nil)) != sum {
			return catalog.ProbeVerdict{Facts: facts, Code: "stagedfmt_mismatch", Message: a.Address + " is not the file its index names"}
		}
		return catalog.ProbeVerdict{Facts: facts}
	}
	return catalog.ProbeVerdict{Code: "stagedfmt_unknown", Message: name}
}

// TestR_REPO_024_AFormatsOwnStagesFollowTheProbe: a format's own stages run after Format, in order (Q-ARCH-1462): the first reads the
// probe's whole answer, beyond the 64 KiB of the stage Format and within the format's bound, and carries what it read to the next, which
// asks a path below the URL with a query through the test's client, follows its redirect and streams the whole body; its failure fails the test there
// with its exchange and leaves nothing after it. The probe asks the format's fallback path when its own answers 404, and not otherwise.
// Milliseconds; answers of 64 KiB at most beside one of 128 KiB.
func TestR_REPO_024_AFormatsOwnStagesFollowTheProbe(t *testing.T) {
	file := bytes.Repeat([]byte("f"), 3*maxProbeBody)
	sum := sha256.Sum256(file)
	index := "files/a " + hex.EncodeToString(sum[:]) + "\n" + strings.Repeat("files/b 00\n", maxProbeBody/11)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/files/a") && r.URL.RawQuery != "from=index" {
			http.Error(w, "the stage's query is missing", http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/gz/index.gz", "/plain/index", "/bad/index.gz":
			_, _ = w.Write([]byte(index))
		case "/big/index.gz":
			_, _ = w.Write(bytes.Repeat([]byte("x"), stagedBodyBytes+1))
		case "/gz/files/a", "/plain/files/a":
			http.Redirect(w, r, "/blobs/a", http.StatusFound)
		case "/blobs/a":
			_, _ = w.Write(file)
		case "/bad/files/a":
			_, _ = w.Write(file[1:])
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})
	test := func(id int64, path string) (outbound.TestResult, *recorded) {
		r := repo(id, "r"+strconv.FormatInt(id, 10), 1)
		r.Format = "stagedfmt"
		rec := &recorded{}
		return f.clients.TestSaved(t.Context(), r, settings(srv.URL+path, repository.AuthNone), "", rec), rec
	}
	facts := func(st outbound.Stage) map[string][]string {
		out := map[string][]string{}
		for _, x := range st.Facts {
			out[x.Name] = append(out[x.Name], x.Value)
		}
		return out
	}

	res, rec := test(501, "/gz/")
	wantPassed(t, res)
	if !slices.Equal(rec.planned[len(rec.planned)-3:], []string{StageFormat, "count", "fetch"}) {
		t.Fatalf("planned %v, want the format's stages after Format", rec.planned)
	}
	count, fetch := facts(res.Stages[len(res.Stages)-2]), facts(res.Stages[len(res.Stages)-1])
	if want := strconv.Itoa(1 + maxProbeBody/11); count["entries"][0] != want {
		t.Errorf("the stage count read %v entries, want %s: the whole answer", count["entries"], want)
	}
	if fetch["read"][0] != strconv.Itoa(maxProbeBody) || !strings.HasSuffix(fetch["reached"][0], "/blobs/a") ||
		!strings.HasSuffix(fetch["request"][0], "/gz/files/a") || fetch["status"][0] != "200 OK" {
		t.Errorf("the stage fetch: %v, want the redirect's file streamed whole, its first 64 KiB kept", fetch)
	}
	if http := facts(res.Stages[4]); len(http["request"]) != 1 {
		t.Errorf("the probe path answered, and the stage HTTP asked %v", http["request"])
	}

	res, _ = test(502, "/plain/")
	wantPassed(t, res)
	if http := facts(res.Stages[4]); len(http["request"]) != 2 || !strings.HasSuffix(http["request"][1], "/plain/index") ||
		http["status"][0] != "404 Not Found" {
		t.Errorf("the stage HTTP of a probe path that answers 404: %v, want the fallback asked after it", http)
	}
	if f := facts(res.Stages[6]); len(f["probePath"]) != 1 || f["probePath"][0] != "index" {
		t.Errorf("the stage Format after the fallback: %v, want it to name the fallback as the probe path", f)
	}

	res, _ = test(503, "/bad/")
	st := wantFailure(t, res, "fetch", "stagedfmt_mismatch")
	if st.Exchange == nil || !strings.HasSuffix(st.Exchange.URL, "/bad/files/a?from=index") {
		t.Errorf("the failed stage shows %+v, want its own request", st.Exchange)
	}

	res, _ = test(504, "/big/")
	wantFailure(t, res, "count", ReasonResponseTooLarge)
	if last := res.Stages[len(res.Stages)-1]; last.Name != "fetch" || last.State != outbound.StageNotReached {
		t.Errorf("the stage after a failed one: %+v, want not reached", last)
	}

	res, _ = test(505, "/none/")
	wantFailure(t, res, StageFormat, ReasonProbeNotFound)
}
