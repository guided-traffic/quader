//go:build integration

package huggingfaceremote

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/hfstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

// The repositories of the datasets' cases beside newEnv's: one whose background download a probe starts, one whose delivery rule
// refuses the convert's commit. Both read the stub anonymously.
const (
	rProbe = "hf-probe"
	rRules = "hf-rules"
)

// holds reports whether a repository stores a file at a stored path.
func (e *tenv) holds(repo, stored string) bool {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id JOIN project p ON p.id = r.project_id
		WHERE p.key = $1 AND r.key = $2 AND i.kind = 'file' AND i.trashed_at IS NULL AND i.path = $3`, project, repo, stored) == 1
}

// packagesOf lists a repository's live packages with their versions, "<name>@<version>" in the order of the names.
func (e *tenv) packagesOf(repo string) string {
	e.t.Helper()
	return e.st.Text(`SELECT coalesce(string_agg(pk.name || '@' || pv.version, ' ' ORDER BY pk.name, pv.version), '') FROM package_versions pv
		JOIN packages pk ON pk.id = pv.package_id JOIN repositories r ON r.id = pk.repo_id JOIN project p ON p.id = r.project_id
		WHERE p.key = $1 AND r.key = $2 AND pv.trashed_at IS NULL`, project, repo)
}

// refsOf reads the refs a remote answers of the dataset: the names of its branches and its converts with their commits.
func (e *tenv) refsOf(r *testenv.Replica, repo string) (branches, converts []string) {
	e.t.Helper()
	a := e.get(r, repo, dsAPI("/refs"))
	var doc struct {
		Branches, Converts []struct{ Name, Ref, TargetCommit string }
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &doc) != nil {
		e.t.Fatalf("refs: %d %s", a.Status, a.Body)
	}
	for _, b := range doc.Branches {
		branches = append(branches, b.Name+"@"+b.TargetCommit)
	}
	for _, c := range doc.Converts {
		converts = append(converts, c.Name+" "+c.Ref+"@"+c.TargetCommit)
	}
	return branches, converts
}

// TestR_HF_043_ARemoteServesTheHubsDatasets reads the stub's datasets through remotes: a model and a dataset of one ID are two
// packages with files of their own (R-HF-040); the refs name the convert ref, and a remote whose delivery rule refuses the convert's
// commit leaves the convert out and does not serve its revision; a gated dataset's card is read by an anonymous remote and its data
// file refused with 403 GatedRepo naming the dataset, while the remote with the Hub account stores it; a probe of the dataset's info on
// a remote that downloads on probes stores the card alone and asks the upstream for no data file (R-HF-044), and the version's page shows
// that card and its licence while an older copy holds the commit without it (Q-UI-2411). Integration, shard c; the stub's datasets,
// files of 46 bytes to 825 bytes.
func TestR_HF_043_ARemoteServesTheHubsDatasets(t *testing.T) {
	e := newEnv(t, nil)
	e.repo(rProbe, map[string]any{"downloadOnProbe": true})
	e.repo(rRules, nil)
	c := e.commit(hfstub.DatasetTickets, hfstub.DefaultBranch)
	conv := e.commit(hfstub.DatasetTickets, hfstub.ConvertParquet)
	e.st.DeliveryRule(rRules, testenv.VersionRule(hfstub.DatasetTickets, conv.SHA, "block"))
	r := e.start()

	t.Run("R-HF-040 a model and a dataset of one ID are two packages", func(t *testing.T) {
		e := e.at(t)
		repo := e.fresh()
		mc := e.commit(hfstub.ModelTickets, hfstub.DefaultBranch)
		var model, dataset struct {
			ID, SHA  string
			CardData map[string]any `json:"cardData"`
		}
		if a := e.get(r, repo, "api/models/"+hfstub.ModelTickets); a.Status != http.StatusOK || json.Unmarshal(a.Body, &model) != nil ||
			model.ID != hfstub.ModelTickets || model.SHA != mc.SHA || model.CardData != nil {
			t.Fatalf("the model's info: %d %s", a.Status, a.Body)
		}
		if a := e.get(r, repo, dsAPI("")); a.Status != http.StatusOK || json.Unmarshal(a.Body, &dataset) != nil ||
			dataset.ID != ticketsID || dataset.SHA != c.SHA || dataset.CardData["license"] != "mit" {
			t.Fatalf("the dataset's info: %d %s", a.Status, a.Body)
		}
		if a := e.fetch(t, r, repo, hfstub.ModelTickets, "config.json"); a.Status != http.StatusOK || !bytes.Equal(a.Body, file(mc, "config.json").Body) {
			t.Errorf("the model's file: %d %s", a.Status, a.Body)
		}
		if a := e.fetch(t, r, repo, hfstub.DatasetTickets, hfstub.TicketsTest); a.Status != http.StatusOK ||
			!bytes.Equal(a.Body, file(c, hfstub.TicketsTest).Body) {
			t.Errorf("the dataset's file: %d, %d bytes", a.Status, len(a.Body))
		}
		if a := e.do(r, http.MethodHead, repo, dsFile("main", "config.json")); a.Status != http.StatusNotFound || errorCode(a) != "EntryNotFound" {
			t.Errorf("the model's file asked of the dataset: %d %q", a.Status, errorCode(a))
		}
		if !e.holds(repo, "models/"+hfstub.ModelTickets+"/"+mc.SHA+"/config.json") ||
			!e.holds(repo, "datasets/"+ticketsID+"/"+c.SHA+"/"+hfstub.TicketsTest) {
			t.Error("a file is not stored below its kind's folder")
		}
		if got, want := e.packagesOf(repo), hfstub.DatasetTickets+"@"+c.SHA+" "+hfstub.ModelTickets+"@"+mc.SHA; got != want {
			t.Errorf("packages %q, want %q", got, want)
		}
	})

	t.Run("the refs name the convert ref, and leave it out where a delivery rule refuses its commit", func(t *testing.T) {
		e := e.at(t)
		branches, converts := e.refsOf(r, e.fresh())
		if !slices.Equal(branches, []string{"main@" + c.SHA}) || !slices.Equal(converts, []string{"parquet " + hfstub.ConvertParquet + "@" + conv.SHA}) {
			t.Errorf("refs: branches %v, converts %v", branches, converts)
		}
		branches, converts = e.refsOf(r, rRules)
		if !slices.Equal(branches, []string{"main@" + c.SHA}) || len(converts) != 0 {
			t.Errorf("refs where the convert's commit is refused: branches %v, converts %v", branches, converts)
		}
		if a := e.get(r, rRules, dsAPI("/revision/"+url.PathEscape(hfstub.ConvertParquet))); a.Status == http.StatusOK {
			t.Errorf("the refused convert's revision: %d %s", a.Status, a.Body)
		}
	})

	t.Run("a gated dataset is read with the remote's Hub account and refused without", func(t *testing.T) {
		e := e.at(t)
		gated := e.commit(hfstub.DatasetGated, hfstub.DefaultBranch)
		repo := e.fresh()
		if a := e.fetch(t, r, repo, hfstub.DatasetGated, "README.md"); a.Status != http.StatusOK || !bytes.Equal(a.Body, file(gated, "README.md").Body) {
			t.Errorf("the gated dataset's card, anonymous remote: %d %s", a.Status, a.Body)
		}
		a := e.fetch(t, r, repo, hfstub.DatasetGated, hfstub.TicketsTrain)
		if a.Status != http.StatusForbidden || errorCode(a) != "GatedRepo" || !strings.Contains(hubError(a.Body), `the dataset "t/gated-tickets"`) {
			t.Errorf("the gated data file, anonymous remote: %d %q %s", a.Status, errorCode(a), a.Body)
		}
		if a := e.fetch(t, r, rToken, hfstub.DatasetGated, hfstub.TicketsTrain); a.Status != http.StatusOK ||
			!bytes.Equal(a.Body, file(gated, hfstub.TicketsTrain).Body) {
			t.Errorf("the gated data file, the remote with the Hub account: %d, %d bytes", a.Status, len(a.Body))
		}
		if !e.holds(rToken, "datasets/t/gated-tickets/"+gated.SHA+"/"+hfstub.TicketsTrain) || e.holds(repo, "datasets/t/gated-tickets/"+gated.SHA+"/"+hfstub.TicketsTrain) {
			t.Error("the gated data file is stored where the Hub refused it, or not where it was read")
		}
	})

	t.Run("R-HF-044 a probe of the dataset's info stores its card alone", func(t *testing.T) {
		e := e.at(t)
		// A remote without downloads on probes holds the commit first, a data file without the card: the version's page reads the card
		// from the probe's newer copy of the same commit (api-and-ui.md Q-UI-2411).
		plain := e.fresh()
		if a := e.fetch(t, r, plain, hfstub.DatasetTickets, hfstub.TicketsTest); a.Status != http.StatusOK {
			t.Fatalf("the data file through %s: %d", plain, a.Status)
		}
		e.stub.Reset()
		if a := e.get(r, rProbe, dsAPI("")); a.Status != http.StatusOK {
			t.Fatalf("the dataset's info: %d %s", a.Status, a.Body)
		}
		testenv.WaitFor(t, "the background download of the probe done", 60*time.Second, func() bool {
			_, state := e.probeRow(rProbe, hfstub.DatasetTickets, c.SHA)
			return state == "done"
		})
		stored := "datasets/" + ticketsID + "/" + c.SHA + "/"
		if !e.holds(rProbe, stored+"README.md") || e.storedBelow(rProbe, stored) != 1 {
			t.Errorf("%d files stored of the commit, want the card alone", e.storedBelow(rProbe, stored))
		}
		if n := e.stub.Counts().Sum(func(x stubkit.Entry) bool { return strings.HasSuffix(x.Path, ".parquet") || x.Kind == hfstub.KindCDN }); n != 0 {
			t.Errorf("the upstream was asked %d times for a data file", n)
		}
		if e.holds(plain, stored+"README.md") {
			t.Fatalf("%s holds the card: the case needs an older copy without it", plain)
		}
		id := view.ID("huggingface", hfstub.DatasetTickets)
		d := e.st.Do(r, http.MethodGet, "/api/v1/packages/"+id+"/versions/"+c.SHA, e.admin, nil)
		// The card's facts (R-HF-047): the licence, the tasks and the size category, read from the probe's copy.
		detail := d.JSON(t)
		md := obj(detail["metadata"])
		if d.Status != http.StatusOK || detail["hasReadme"] != true || !slices.Equal(strs(detail["licenses"]), []string{"mit"}) ||
			!slices.Equal(strs(md["tasks"]), []string{"text-classification"}) || md["sizeCategory"] != "n<1K" || md["task"] != nil {
			t.Errorf("the version: %d %s", d.Status, d.Body)
		}
		rd := e.st.Do(r, http.MethodGet, "/api/v1/packages/"+id+"/versions/"+c.SHA+"/readme", e.admin, nil)
		if html, _ := rd.JSON(t)["html"].(string); rd.Status != http.StatusOK || !strings.Contains(html, "Support tickets</h1>") {
			t.Errorf("the README: %d %s", rd.Status, rd.Body)
		}
	})
}
