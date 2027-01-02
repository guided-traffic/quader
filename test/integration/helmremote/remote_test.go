//go:build integration

package helmremote

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/internal/config"
	helmdata "github.com/guided-traffic/quader/internal/formatdata/helm"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/helm"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/test/helmstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

func digest(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// Integration, area helmremote: one installation, ten remotes over the stub (one whose upstream index is above 128 MiB, one with an
// account, one a mirror, one a member of a virtual repository beside a local), 22 chart versions of about 300 bytes on three hosts
// (R-HELM-013 to R-HELM-016). The stub's counts show the index asked once per freshness period, an archive once and the account sent to
// the index host alone; the rows show a refresh writing what changed, the shadowing check's fill, the mirror's archives and the purge
// leaving nothing.
func TestR_HELM_013_ARemoteServesAnUpstreamIndex(t *testing.T) {
	e := newEnv(t)
	p100 := helmstub.Chart{Name: "podinfo", Version: "1.0.0", Body: chart(t, "podinfo", "1.0.0", "a"), Prov: []byte("a provenance file\n")}
	p110 := helmstub.Chart{Name: "podinfo", Version: "1.1.0", Body: chart(t, "podinfo", "1.1.0", "b"), Host: helmstub.CDNHost}
	redis := helmstub.Chart{Name: "redis", Version: "0.1.0", Body: chart(t, "redis", "0.1.0", "c"), NoDigest: true}
	tampered := helmstub.Chart{Name: "tampered", Version: "1.0.0", Body: chart(t, "tampered", "1.0.0", "d"), Tampered: true}
	faraway := helmstub.Chart{Name: "faraway", Version: "1.0.0", Body: chart(t, "faraway", "1.0.0", "e"), Host: helmstub.OtherHost}
	// A version Helm's SemVer does not read: left out of the rows and the index.
	fourPart := helmstub.Chart{Name: "podinfo", Version: "1.0.0.0", Body: chart(t, "podinfo", "1.0.0.0", "f")}
	e.stub.SetCharts("stable", p100, fourPart, p110, redis, tampered, faraway)
	e.stub.Huge("huge", helm.MaxDocumentBytes+1)
	e.repo("helm-remote", "stable")
	e.repo("helm-huge", "huge")
	e.repo("helm-moved", "stable")
	// R-HELM-015: an account; the archive is on the CDN host, which gets no credential.
	private := helmstub.Chart{Name: "private-app", Version: "1.0.0", Body: chart(t, "private-app", "1.0.0", "g"), Host: helmstub.CDNHost}
	e.stub.SetCharts("private", private)
	e.repo("helm-account", "private", account)
	// R-HELM-015: the shadowing check of a local beside a remote that holds no index yet, in a virtual repository.
	e.stub.SetCharts("shadow", helmstub.Chart{Name: "acme-app", Version: "99.0.0", Body: chart(t, "acme-app", "99.0.0", "h")})
	e.st.Repository("helm-local", "local", "helm", "")
	e.repo("helm-shadow", "shadow")
	e.virtual("helm-v", "helm-local", "helm-shadow")
	// R-HELM-015: a remote that holds no index and is disabled by its subtest, in front of which a local holds a chart of its upstream.
	e.stub.SetCharts("enabled", helmstub.Chart{Name: "acme-app", Version: "99.0.0", Body: chart(t, "acme-app", "99.0.0", "q")})
	e.st.Repository("helm-own", "local", "helm", "")
	e.repo("helm-off", "enabled")
	e.virtual("helm-w", "helm-own", "helm-off")
	alice := e.st.User("alice")
	e.st.Policy("alice-deploys", []string{"read", "deploy"}, []string{"helm-local"}, alice)
	tokA := e.st.Token(alice, scope.Default())
	// R-HELM-016: a mirror of tiny, beside a chart the mirror leaves alone; its first pass is started by the test.
	tiny1 := helmstub.Chart{Name: "tiny", Version: "0.1.0", Body: chart(t, "tiny", "0.1.0", "i")}
	tiny2 := helmstub.Chart{Name: "tiny", Version: "0.2.0", Body: chart(t, "tiny", "0.2.0", "j")}
	other := helmstub.Chart{Name: "other", Version: "1.0.0", Body: chart(t, "other", "1.0.0", "k")}
	e.stub.SetCharts("mirror", tiny1, tiny2, other)
	e.repo("helm-mirror", "mirror", mirrorOf("tiny"))
	e.st.Exec(`INSERT INTO mirror_state (repo_id, next_pass_at) SELECT id, now() + interval '1 hour' FROM repositories WHERE key = $1`, "helm-mirror")
	// R-HELM-012: a signed and an unsigned chart a remote holds without a .prov, copied into a local repository of their own.
	signed := helmstub.Chart{Name: "signed", Version: "0.1.0", Body: chart(t, "signed", "0.1.0", "m")}
	signed.Prov = provenance(t, signed)
	unsigned := helmstub.Chart{Name: "unsigned", Version: "0.1.0", Body: chart(t, "unsigned", "0.1.0", "n")}
	dropped := droppedCharts(t)
	e.stub.SetCharts("signed", signed, unsigned, dropped.kept, dropped.gone)
	e.repo("helm-signed", "signed")
	e.st.Repository("helm-release", "local", "helm", "")
	// R-CUR-008, Q-CUR-296: a remote the catalogue browses before any client read its index.
	e.stub.SetCharts("browse", helmstub.Chart{Name: "podinfo", Version: "6.7.1", Body: chart(t, "podinfo", "6.7.1", "o")},
		helmstub.Chart{Name: "redis", Version: "0.1.0", Description: "A key-value store", Body: chart(t, "redis", "0.1.0", "p")})
	e.repo("helm-browse", "browse")
	require := requiredCharts(t)
	e.stub.SetCharts("require", require.signed, require.unsigned, require.foreign, require.undigested)
	e.repo("helm-require", "require", requiresDigests)
	e.start()

	t.Run("the index twice is asked once and rendered from its entries", func(t *testing.T) {
		e := e.at(t)
		got := index(t, e.get("helm-remote", "index.yaml"))
		index(t, e.get("helm-remote", "index.yaml"))
		want := map[string][]string{
			"podinfo": {
				"1.1.0 charts/podinfo/podinfo-1.1.0.tgz " + digest(p110.Body), "1.0.0 charts/podinfo/podinfo-1.0.0.tgz " + digest(p100.Body),
			},
			"redis":    {"0.1.0 charts/redis/redis-0.1.0.tgz "},
			"tampered": {"1.0.0 charts/tampered/tampered-1.0.0.tgz " + digest(tampered.Body)},
			"faraway":  {"1.0.0 charts/faraway/faraway-1.0.0.tgz " + digest(faraway.Body)},
		}
		for name, vs := range want {
			if !slices.Equal(got[name], vs) {
				t.Errorf("the index lists %s as %v, want %v", name, got[name], vs)
			}
		}
		if n := e.requests(helmstub.KindIndex, "/stable/index.yaml"); n != 1 {
			t.Errorf("the stub was asked for the index %d times, want once within its 600 s", n)
		}
		if n := e.count("helm_remote_entries", "helm-remote"); n != 5 {
			t.Errorf("%d rows of the upstream's entries, want 5", n)
		}
	})

	t.Run("R-CUR-008 the lookups and the search of a remote that stores no index read it once and store nothing", func(t *testing.T) {
		e := e.at(t)
		base := "/api/v1/projects/" + project + "/repositories/helm-browse/upstream/"
		lookup := func(name string) {
			t.Helper()
			if a := e.st.Do(e.r, http.MethodGet, base+"package?name="+name, e.admin, nil); a.Status != http.StatusOK {
				t.Fatalf("the lookup of %s: %d %.300s", name, a.Status, a.Body)
			}
		}
		lookup("podinfo")
		lookup("redis")
		a := e.st.Do(e.r, http.MethodGet, base+"search?q=key-value", e.admin, nil)
		if hits, _ := a.JSON(t)["hits"].([]any); a.Status != http.StatusOK || len(hits) != 1 || hits[0].(map[string]any)["name"] != "redis" {
			t.Fatalf("the search before any client read the index: %d %.300s, want redis", a.Status, a.Body)
		}
		statuses := func() map[string]int {
			out := map[string]int{}
			for _, en := range e.stub.Counts().Entries {
				if en.Kind == helmstub.KindIndex && strings.HasSuffix(en.Path, "/browse/index.yaml") {
					for k, v := range en.Statuses {
						out[k] += v
					}
				}
			}
			return out
		}
		if got := statuses(); got["200"] != 1 {
			t.Errorf("two lookups and a search read the index %v, want one 200", got)
		}
		if n, m := e.count("remote_cache_entries", "helm-browse"), e.count("helm_remote_entries", "helm-browse"); n != 0 || m != 0 {
			t.Errorf("the catalogue stored %d cache entries and %d entry rows, want none", n, m)
		}
		// After the catalogue's period of 2 s, a lookup revalidates the kept index: 304, and the index is not read again.
		time.Sleep(2100 * time.Millisecond)
		lookup("podinfo")
		if got := statuses(); got["200"] != 1 || got["304"] < 1 {
			t.Errorf("after the period the index was asked %v, want still one 200 and a 304", got)
		}
	})

	t.Run("an archive is fetched once from its entry's address and becomes a version", func(t *testing.T) {
		e := e.at(t)
		for _, c := range []helmstub.Chart{p100, p110, redis} {
			p := helm.ArchivePath(c.Name, c.Version)
			for range 2 {
				if a := e.get("helm-remote", p); a.Status != http.StatusOK || !bytes.Equal(a.Body, c.Body) {
					t.Fatalf("%s: %d %.200s", p, a.Status, a.Body)
				}
			}
			if n := e.requests(helmstub.KindArchive, "/stable/"+c.File()); n != 1 {
				t.Errorf("the stub was asked for %s %d times, want once", c.File(), n)
			}
		}
		if n := e.stub.Counts().OnHost(helmstub.CDNHost); n != 1 {
			t.Errorf("the CDN host was asked %d times, want once, for the archive its entry names there", n)
		}
		if a := e.get("helm-remote", helm.ArchivePath("podinfo", "1.0.0")+".prov"); a.Status != http.StatusOK || !bytes.Equal(a.Body, p100.Prov) {
			t.Errorf("the .prov: %d %q", a.Status, a.Body)
		}
		if n := e.count("helm_versions", "helm-remote"); n != 3 {
			t.Errorf("%d version rows, want the three fetched archives'", n)
		}
		// Q-HELM-901: each fill read its archive's README and values into the row, in the fill's own transaction.
		if n := e.st.Number(`SELECT count(*) FROM helm_versions WHERE repo_id = $1 AND chart_files->>'values' LIKE '%replicaCount: 1%'`,
			e.repoID("helm-remote")); n != 3 {
			t.Errorf("%d version rows with their values read, want the three fetched archives'", n)
		}
	})

	t.Run("a tampered archive, a foreign host and an unlisted version are refused", func(t *testing.T) {
		e := e.at(t)
		for _, c := range []helmstub.Chart{tampered, faraway} {
			if a := e.get("helm-remote", helm.ArchivePath(c.Name, c.Version)); a.Status != http.StatusBadGateway {
				t.Errorf("%s: %d %.200s, want 502", c.Name, a.Status, a.Body)
			}
		}
		if n := e.stub.Counts().OnHost(helmstub.OtherHost); n != 0 {
			t.Errorf("the host no extra host lists was asked %d times", n)
		}
		if n := e.count("helm_versions", "helm-remote"); n != 3 {
			t.Errorf("%d version rows after the refusals, want still the three fetched archives'", n)
		}
		before := e.stub.Counts().Total()
		for range 2 {
			if a := e.get("helm-remote", helm.ArchivePath("podinfo", "9.9.9")); a.Status != http.StatusNotFound {
				t.Errorf("an unlisted version: %d, want 404", a.Status)
			}
		}
		if n := e.stub.Counts().Total() - before; n != 0 {
			t.Errorf("an unlisted version asked the stub %d times, want never", n)
		}
	})

	t.Run("a refresh writes the entry that changed and drops the one the upstream dropped", func(t *testing.T) {
		e := e.at(t)
		rebuilt := p110
		rebuilt.Description = "A rebuilt chart"
		e.stub.SetCharts("stable", p100, rebuilt, tampered, faraway)
		rev := e.st.Number(`SELECT revision FROM helm_index_revisions WHERE repo_id = $1`, e.repoID("helm-remote"))
		e.expire("helm-remote")
		got := index(t, e.get("helm-remote", "index.yaml"))
		if n := e.requests(helmstub.KindIndex, "/stable/index.yaml"); n != 2 {
			t.Errorf("the stub was asked for the index %d times, want twice", n)
		}
		// redis 0.1.0 is held by the remote: it stays listed (R-REPO-029); its entry's row is gone.
		if len(got["redis"]) != 1 || e.count("helm_remote_entries", "helm-remote") != 4 {
			t.Errorf("after the refresh redis is %v with %d entry rows, want listed as held, 4 rows", got["redis"],
				e.count("helm_remote_entries", "helm-remote"))
		}
		desc := e.st.Text(`SELECT chart->>'description' FROM helm_remote_entries WHERE repo_id = $1 AND name = 'podinfo' AND version = '1.1.0'`,
			e.repoID("helm-remote"))
		if after := e.st.Number(`SELECT revision FROM helm_index_revisions WHERE repo_id = $1`, e.repoID("helm-remote")); desc != "A rebuilt chart" || after <= rev {
			t.Errorf("the changed entry says %q at revision %d (before %d), want the rebuilt description at a raised revision", desc, after, rev)
		}
	})

	t.Run("R-HELM-014 the search's statement matches every word in any case and nothing of a word as an operator", func(t *testing.T) {
		e := e.at(t)
		db, err := postgres.Open(context.Background(), e.st.DatabaseConfig(), "helm-search", meta.RoleWeb, testenv.Quiet())
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		st, err := helmdata.New(helmdata.Options{DB: db})
		if err != nil {
			t.Fatal(err)
		}
		id := e.repoID("helm-remote")
		for _, c := range []struct {
			words     []string
			namesOnly bool
			want      []string
		}{
			{[]string{"STUB"}, false, []string{"faraway", "podinfo", "tampered"}},
			{[]string{"Pod", "rebuilt"}, false, []string{"podinfo"}},
			{[]string{"stub"}, true, nil},
			{[]string{"po%"}, false, nil},
		} {
			got, err := st.RemoteSearch(context.Background(), id, c.words, c.namesOnly, "", 10)
			if err != nil || !slices.Equal(got, c.want) {
				t.Errorf("%q names only %v: %v %v, want %v", c.words, c.namesOnly, got, err, c.want)
			}
		}
	})

	t.Run("R-HELM-015 the cache view lists the versions the remote stores and no other", func(t *testing.T) {
		e := e.at(t)
		got := index(t, e.get("helm-remote~cache", "index.yaml"))
		if len(got) != 2 || len(got["podinfo"]) != 2 || len(got["redis"]) != 1 {
			t.Errorf("the cache view lists %v, want podinfo's two and redis's one stored versions", got)
		}
	})

	t.Run("R-HELM-015 the account goes to the index host and not to the CDN host", func(t *testing.T) {
		e := e.at(t)
		index(t, e.get("helm-account", "index.yaml"))
		if a := e.get("helm-account", helm.ArchivePath(private.Name, private.Version)); a.Status != http.StatusOK || !bytes.Equal(a.Body, private.Body) {
			t.Fatalf("the archive on the CDN host: %d %.200s", a.Status, a.Body)
		}
		c := e.stub.Counts()
		withAuth := c.Sum(func(en stubkit.Entry) bool { return en.Path == "/private/index.yaml" && en.Auth == "Basic" })
		if withAuth != 1 || c.Sum(func(en stubkit.Entry) bool { return en.Path == "/private/"+private.File() && en.Auth == "" }) != 1 {
			t.Errorf("the index was asked %d times with Basic, the archive %d times without a credential, want once each", withAuth,
				c.Sum(func(en stubkit.Entry) bool { return en.Path == "/private/"+private.File() && en.Auth == "" }))
		}
		if n := c.WithAuth(helmstub.CDNHost, "Basic"); n != 0 {
			t.Errorf("the CDN host got the account %d times", n)
		}
	})

	t.Run("R-HELM-015 the checks of a fill that waits for its retry leave its run time", func(t *testing.T) {
		e := e.at(t)
		// The shadowing check queues the fill at each of its questions while it waits (R-REPO-048, Q-HELM-20). A fill that failed against
		// the upstream and waits for its retry keeps its run time, whatever the number of questions (EnqueueSpec.KeepRetry): five
		// questions, the job as it was. A repository id no other case uses, the job's row removed afterwards; milliseconds, no request.
		st, ok := e.r.App.FormatHost().FormatData(helm.ID).(helm.Store)
		if !ok {
			t.Fatalf("the data port is %T", e.r.App.FormatHost().FormatData(helm.ID))
		}
		const id = int64(1) << 40
		key := helmdata.IndexFillKey(id)
		e.st.Exec(`INSERT INTO job (id, kind, queue, state, attempt, max_attempts, run_at, dedup_key, dedup_mode)
			VALUES (gen_random_uuid(), $1, 'index', 'queued', 1, 5, now() + interval '1 hour', $2, 'coalesce')`, helmdata.IndexFillJobKind, key)
		defer e.st.Exec(`DELETE FROM job WHERE dedup_key = $1`, key)
		runAt := func() int64 {
			return e.st.Number(`SELECT (extract(epoch FROM run_at) * 1000000)::bigint FROM job WHERE dedup_key = $1 AND state = 'queued'`, key)
		}
		before := runAt()
		for range 5 {
			if err := st.QueueIndexFill(context.Background(), id); err != nil {
				t.Fatal(err)
			}
		}
		if after, n := runAt(), e.st.Number(`SELECT count(*) FROM job WHERE dedup_key = $1 AND state = 'queued' AND attempt = 1`, key); after != before || n != 1 {
			t.Errorf("after five checks the retry runs at %d (was %d), %d jobs wait with one attempt; want the run time kept and one job", after, before, n)
		}
	})

	t.Run("R-HELM-015 a local cannot shadow a chart of the remote beside it once its index is filled", func(t *testing.T) {
		e := e.at(t)
		upload := func(name string) testenv.Answer {
			return e.st.Do(e.r, http.MethodPost, "/api/helm/"+project+"/helm-local/api/charts", tokA, chart(t, name, "1.0.0", "l"),
				"Content-Type", "application/octet-stream")
		}
		// The remote holds no index: the check queues its fill and waits for it (R-REPO-048), so the first upload is decided:
		// shadows_remote_package, in Helm's error shape {"error": ...}.
		if a := upload("acme-app"); a.Status != http.StatusForbidden || !strings.Contains(string(a.Body), "a remote repository serves") {
			t.Errorf("the first upload of the remote's chart: %d %.300s, want 403 naming the remote's package", a.Status, a.Body)
		}
		// The rows were written by the job's fill: its success may commit a moment after them, and a question of the waiting check
		// that found no rows yet may have queued another, which finds the index fresh.
		if n := e.st.Number(`SELECT count(*) FROM job WHERE kind = $1`, helmdata.IndexFillJobKind); n < 1 {
			t.Errorf("%d fills of the index were queued, want the check's", n)
		}
		if n := e.requests(helmstub.KindIndex, "/shadow/index.yaml"); n != 1 {
			t.Errorf("the shadowed remote's index was asked %d times, want once", n)
		}
		if a := upload("only-local"); a.Status != http.StatusCreated {
			t.Errorf("an upload of a chart only the local has: %d %.300s", a.Status, a.Body)
		}
	})

	t.Run("R-HELM-015 R-REPO-048 enabling a remote that holds no index is answered with the charts its upstream lists", func(t *testing.T) {
		e := e.at(t)
		enablingComparesNames(t, e)
	})

	t.Run("R-HELM-016 a mirror pass stores the archives of the charts its include names", func(t *testing.T) {
		e := e.at(t)
		e.st.Exec(`UPDATE mirror_state SET next_pass_at = now() - interval '1 second' WHERE repo_id = $1`, e.repoID("helm-mirror"))
		if _, err := e.r.App.Queue().EnqueueNow(context.Background(), jobs.EnqueueSpec{Kind: mirror.KindDispatch}); err != nil {
			t.Fatal(err)
		}
		testenv.WaitFor(t, "the pass to end", 60*time.Second, func() bool {
			n, err := e.st.TryNumber(`SELECT count(*) FROM mirror_state WHERE repo_id = $1 AND last_pass->>'outcome' IS NOT NULL`, e.repoID("helm-mirror"))
			return err == nil && n == 1
		})
		if o := e.st.Text(`SELECT last_pass->>'outcome' FROM mirror_state WHERE repo_id = $1`, e.repoID("helm-mirror")); o != mirror.OutcomeComplete {
			t.Errorf("the pass ended %q, want complete", o)
		}
		for _, c := range []helmstub.Chart{tiny1, tiny2} {
			if n := e.requests(helmstub.KindArchive, "/mirror/"+c.File()); n != 1 {
				t.Errorf("the stub was asked for %s %d times, want once", c.File(), n)
			}
		}
		if n := e.requests(helmstub.KindArchive, "/mirror/"+other.File()); n != 0 {
			t.Errorf("the chart the include does not name was fetched %d times", n)
		}
		if n := e.count("helm_versions", "helm-mirror"); n != 2 {
			t.Errorf("%d version rows of the mirror, want tiny's two", n)
		}
	})

	t.Run("R-HELM-012 a chart copied out of the remote keeps its provenance file, which the remote fetches once", func(t *testing.T) {
		e := e.at(t)
		copyOut := func(c helmstub.Chart) testenv.Answer {
			return e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/helm-signed/packages/"+c.Name+"/versions/"+
				c.Version+"/copy", e.admin, map[string]any{"target": project + "/helm-release"})
		}
		for _, c := range []helmstub.Chart{signed, unsigned} {
			if a := e.get("helm-signed", helm.ArchivePath(c.Name, c.Version)); a.Status != http.StatusOK {
				t.Fatalf("%s: %d %.200s", c.Name, a.Status, a.Body)
			}
		}
		// R-STOR-019: an offline remote asks its upstream nothing, and the refusal says so.
		e.availability("helm-signed", "offline")
		var refused struct {
			Messages []struct {
				Code  string `json:"code"`
				Fetch struct {
					Side, Code string
					Retry      struct{ Reason string }
				} `json:"fetch"`
			} `json:"messages"`
		}
		a := copyOut(signed)
		if err := json.Unmarshal(a.Body, &refused); err != nil || a.Status != http.StatusOK || len(refused.Messages) == 0 {
			t.Fatalf("the copy out of the offline remote: %d %s", a.Status, a.Body)
		}
		if m := refused.Messages[0]; m.Code != "helm_provenance_unavailable" || m.Fetch.Side != "quader" ||
			m.Fetch.Code != "not_cached_offline" || m.Fetch.Retry.Reason != "repeats" {
			t.Errorf("the refusal of the offline remote: %s", a.Body)
		}
		e.availability("helm-signed", "online")
		if a := copyOut(signed); a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(`"files":2`)) {
			t.Fatalf("the copy of the signed chart: %d %s", a.Status, a.Body)
		}
		prov := helm.ArchivePath(signed.Name, signed.Version) + ".prov"
		if a := e.st.Do(e.r, http.MethodGet, "/api/helm/"+project+"/helm-release/"+prov, e.admin, nil); a.Status != http.StatusOK ||
			!bytes.Equal(a.Body, signed.Prov) {
			t.Errorf("the target's .prov: %d %q", a.Status, a.Body)
		}
		// A second copy is unchanged and asks the upstream nothing: the remote holds the .prov now.
		if a := copyOut(signed); a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(`"unchanged":2`)) {
			t.Errorf("the second copy: %d %s", a.Status, a.Body)
		}
		if n := e.requests(helmstub.KindProv, "/signed/"+signed.File()+".prov"); n != 1 {
			t.Errorf("the stub was asked for the .prov %d times, want once", n)
		}
		// An unsigned chart: the upstream answers 404 for its .prov, and the chart is copied without one.
		if a := copyOut(unsigned); a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(`"files":1`)) {
			t.Errorf("the copy of the unsigned chart: %d %s", a.Status, a.Body)
		}
		if n := e.requests(helmstub.KindProv, "/signed/"+unsigned.File()+".prov"); n != 1 {
			t.Errorf("the stub was asked for the unsigned chart's .prov %d times, want once", n)
		}
	})

	t.Run("R-HELM-012 a held chart the index dropped is copied with its provenance file, or says that its signature is not known", func(t *testing.T) {
		e := e.at(t)
		copiesDroppedCharts(t, e, dropped, signed, unsigned)
	})

	t.Run("R-REPO-041 under require a provenance file is held to the digest the index announces for its archive", func(t *testing.T) {
		e := e.at(t)
		requireHoldsProvenance(t, e, require)
	})

	t.Run("R-REPO-048 another upstream address drops the index and its rows with the update", func(t *testing.T) {
		e := e.at(t)
		index(t, e.get("helm-moved", "index.yaml"))
		id := e.repoID("helm-moved")
		e.st.NamesAfterMove(e.r, e.admin, "helm-moved", formats.NameQuery{Remote: formats.RepoRef{ID: id, Format: helm.ID}, Name: "acme-nowhere"}, testenv.NameNotServed,
			func() testenv.Answer { return e.get("helm-moved", helm.ArchivePath("podinfo", "1.0.0")) })
		if n := e.count("helm_remote_entries", "helm-moved"); n != 0 {
			t.Errorf("%d rows of the index of the address before", n)
		}
	})

	t.Run("an index above 128 MiB is refused unread", func(t *testing.T) {
		e := e.at(t)
		a := e.get("helm-huge", "index.yaml")
		if a.Status != http.StatusBadGateway || !strings.Contains(string(a.Body), "128 MiB") {
			t.Errorf("the huge index: %d %.300s, want 502 naming the bound", a.Status, a.Body)
		}
	})

	t.Run("the purge of a restore leaves nothing and the next request reads the upstream again", func(t *testing.T) {
		e := e.at(t)
		purgeAndRefetch(t, e)
	})
}

// dropped are two charts of a remote whose upstream leaves them out of its index after the remote fetched their archives: it keeps the
// files of one and removes those of the other.
type dropped struct{ kept, gone helmstub.Chart }

func droppedCharts(t *testing.T) dropped {
	t.Helper()
	d := dropped{
		kept: helmstub.Chart{Name: "pruned", Version: "0.1.0", Body: chart(t, "pruned", "0.1.0", "v")},
		gone: helmstub.Chart{Name: "removed", Version: "0.1.0", Body: chart(t, "removed", "0.1.0", "w")},
	}
	d.kept.Prov = provenance(t, d.kept)
	return d
}

// copiesDroppedCharts copies both charts out of helm-signed once its index, which lists the charts of listed alone, no longer names them
// (Q-HELM-15280): the one whose files the upstream keeps is refused while the remote is offline and then copied with its provenance file,
// which the upstream is asked for once; the other is copied alone, with the note that its signature is not known, in the dry run as in the
// copy, and the upstream is asked once too.
func copiesDroppedCharts(t *testing.T, e *tenv, d dropped, listed ...helmstub.Chart) {
	t.Helper()
	copyOut := func(c helmstub.Chart, dry bool) testenv.Answer {
		t.Helper()
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/helm-signed/packages/"+c.Name+"/versions/"+c.Version+
			"/copy", e.admin, map[string]any{"target": project + "/helm-release", "dryRun": dry})
		if a.Status != http.StatusOK {
			t.Fatalf("the copy of %s: %d %s", c.Name, a.Status, a.Body)
		}
		return a
	}
	holds := func(what string, a testenv.Answer, parts ...string) {
		t.Helper()
		for _, p := range parts {
			if !bytes.Contains(a.Body, []byte(p)) {
				t.Errorf("%s: %s, want %s", what, a.Body, p)
			}
		}
	}
	for _, c := range []helmstub.Chart{d.kept, d.gone} {
		if a := e.get("helm-signed", helm.ArchivePath(c.Name, c.Version)); a.Status != http.StatusOK {
			t.Fatalf("%s: %d %.200s", c.Name, a.Status, a.Body)
		}
	}
	kept := d.kept
	kept.Unlisted = true
	e.stub.SetCharts("signed", append(slices.Clone(listed), kept)...)
	e.expire("helm-signed")
	index(t, e.get("helm-signed", "index.yaml"))
	if n := e.count("helm_remote_entries", "helm-signed"); n != int64(len(listed)) {
		t.Fatalf("%d rows of the upstream's entries after the refresh, want %d", n, len(listed))
	}

	e.availability("helm-signed", "offline")
	holds("the copy out of the offline remote", copyOut(d.kept, false), `"helm_provenance_unavailable"`, `"not_cached_offline"`)
	e.availability("helm-signed", "online")
	holds("the copy of the chart whose files the upstream keeps", copyOut(d.kept, false), `"files":2`)
	prov := helm.ArchivePath(d.kept.Name, d.kept.Version) + ".prov"
	if a := e.get("helm-release", prov); a.Status != http.StatusOK || !bytes.Equal(a.Body, d.kept.Prov) {
		t.Errorf("the target's .prov: %d %q", a.Status, a.Body)
	}
	second := copyOut(d.kept, false)
	holds("the second copy", second, `"unchanged":2`)
	if bytes.Contains(second.Body, []byte("helm_provenance_unknown")) {
		t.Errorf("a chart copied with its .prov says that its signature is not known: %s", second.Body)
	}
	for _, dry := range []bool{true, false} {
		holds("the copy of the chart whose files are gone", copyOut(d.gone, dry), `"files":1`, `"helm_provenance_unknown"`)
	}
	for _, c := range []helmstub.Chart{d.kept, d.gone} {
		if n := e.requests(helmstub.KindProv, "/signed/"+c.File()+".prov"); n != 1 {
			t.Errorf("the stub was asked for the .prov of %s %d times, want once", c.Name, n)
		}
	}
}

// required are the charts of a remote with integrity.checksumPolicy require: one signed, one not, one whose provenance file names another
// archive's digest, and one whose entry names no digest.
type required struct{ signed, unsigned, foreign, undigested helmstub.Chart }

func requiredCharts(t *testing.T) required {
	t.Helper()
	r := required{
		signed:     helmstub.Chart{Name: "held", Version: "0.1.0", Body: chart(t, "held", "0.1.0", "r")},
		unsigned:   helmstub.Chart{Name: "bare", Version: "0.1.0", Body: chart(t, "bare", "0.1.0", "s")},
		foreign:    helmstub.Chart{Name: "foreign", Version: "0.1.0", Body: chart(t, "foreign", "0.1.0", "t")},
		undigested: helmstub.Chart{Name: "undigested", Version: "0.1.0", Body: chart(t, "undigested", "0.1.0", "u"), NoDigest: true},
	}
	r.signed.Prov = provenance(t, r.signed)
	other := r.foreign
	other.Body = []byte("another archive")
	r.foreign.Prov = provenance(t, other)
	r.undigested.Prov = provenance(t, r.undigested)
	return r
}

// requiresDigests sets a remote's checksum policy require.
func requiresDigests(remote map[string]any) {
	remote["integrity"].(map[string]any)["checksumPolicy"] = "require"
}

// requireHoldsProvenance reads the provenance files of a remote with the policy require: the one that names the announced digest is served
// as the upstream sent it, an absent one is the upstream's 404, and one that names another digest leaves no item and no cache entry; an
// entry without a digest is refused with no request. A chart is copied out of the remote with its provenance file, or without one where
// the upstream has none; the refusal of one whose entry names no digest says it was the policy.
func requireHoldsProvenance(t *testing.T, e *tenv, c required) {
	t.Helper()
	prov := func(c helmstub.Chart) string { return helm.ArchivePath(c.Name, c.Version) + ".prov" }
	if a := e.get("helm-require", prov(c.signed)); a.Status != http.StatusOK || !bytes.Equal(a.Body, c.signed.Prov) {
		t.Errorf("the .prov of the signed chart: %d %.300s, want the upstream's file", a.Status, a.Body)
	}
	if a := e.get("helm-require", prov(c.unsigned)); a.Status != http.StatusNotFound {
		t.Errorf("the .prov of the unsigned chart: %d %.300s, want 404", a.Status, a.Body)
	}
	if a := e.get("helm-require", prov(c.foreign)); a.Status != http.StatusBadGateway || !strings.Contains(string(a.Body), "the archive's SHA-256 is") {
		t.Errorf("a .prov that names another digest: %d %.300s, want 502 that says so", a.Status, a.Body)
	}
	if n := e.st.Number(`SELECT (SELECT count(*) FROM items WHERE repo_id = $1 AND path = $2) +
		(SELECT count(*) FROM remote_cache_entries WHERE repo_id = $1 AND path = $2)`, e.repoID("helm-require"), prov(c.foreign)); n != 0 {
		t.Errorf("the refused .prov left %d rows", n)
	}
	for _, p := range []string{prov(c.undigested), helm.ArchivePath(c.undigested.Name, c.undigested.Version)} {
		if a := e.get("helm-require", p); a.Status != http.StatusBadGateway {
			t.Errorf("%s, whose entry names no digest: %d %.300s, want 502", p, a.Status, a.Body)
		}
	}
	if n := e.stub.Counts().Sum(func(en stubkit.Entry) bool { return strings.Contains(en.Path, "/require/"+c.undigested.Name) }); n != 0 {
		t.Errorf("the stub was asked %d times for a chart whose entry names no digest, want never", n)
	}
	for _, out := range []struct {
		c     helmstub.Chart
		files string
	}{{c.signed, `"files":2`}, {c.unsigned, `"files":1`}} {
		if a := e.get("helm-require", helm.ArchivePath(out.c.Name, out.c.Version)); a.Status != http.StatusOK {
			t.Fatalf("%s: %d %.200s", out.c.Name, a.Status, a.Body)
		}
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/helm-require/packages/"+out.c.Name+"/versions/"+
			out.c.Version+"/copy", e.admin, map[string]any{"target": project + "/helm-release"})
		if a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(out.files)) {
			t.Errorf("the copy of %s: %d %.600s, want %s", out.c.Name, a.Status, a.Body, out.files)
		}
	}
}

// enablingComparesNames disables the remote helm-off, which holds no index, publishes two charts beside it and enables it: the check's
// fill reads the upstream's index while the remote is stored disabled, so the change is refused with the one chart the upstream lists and
// nothing unchecked, at the first try or the second. A client is refused as before, and the upstream is asked once.
func enablingComparesNames(t *testing.T, e *tenv) {
	t.Helper()
	save := func(disabled bool) testenv.Answer {
		return e.st.Do(e.r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/helm-off", e.admin, map[string]any{"disabled": disabled},
			"Content-Type", "application/merge-patch+json", "If-Match", "*")
	}
	if a := save(true); a.Status != http.StatusOK {
		t.Fatalf("the disabling: %d %s", a.Status, a.Body)
	}
	for _, name := range []string{"acme-app", "acme-own"} {
		if a := e.st.Do(e.r, http.MethodPost, "/api/helm/"+project+"/helm-own/api/charts", e.admin, chart(t, name, "1.0.0", "r"),
			"Content-Type", "application/octet-stream"); a.Status != http.StatusCreated {
			t.Fatalf("the upload of %s: %d %.300s", name, a.Status, a.Body)
		}
	}
	const asks = "/enabled/index.yaml"
	if n := e.requests(helmstub.KindIndex, asks); n != 0 {
		t.Fatalf("the index was asked %d times before the enabling, want never", n)
	}
	var got struct {
		Code      string   `json:"code"`
		Shadowed  []string `json:"shadowed"`
		Unchecked []string `json:"unchecked"`
		Late      int      `json:"uncheckedLate"`
	}
	for range 2 {
		a := save(false)
		got.Shadowed, got.Unchecked, got.Late = nil, nil, 0
		if err := json.Unmarshal(a.Body, &got); err != nil || a.Status != http.StatusConflict {
			t.Fatalf("the enabling: %d %s", a.Status, a.Body)
		}
		if len(got.Unchecked) == 0 {
			break
		}
	}
	if got.Code != "shadowing_unconfirmed" || !slices.Equal(got.Shadowed, []string{"acme-app"}) || len(got.Unchecked) != 0 {
		t.Errorf("the enabling answers %+v; want the chart the upstream lists and nothing unchecked", got)
	}
	if n := e.requests(helmstub.KindIndex, asks); n != 1 {
		t.Errorf("the index was asked %d times, want once", n)
	}
	if a := e.get("helm-off", "index.yaml"); a.Status != http.StatusNotFound || !strings.Contains(string(a.Body), "disabled") {
		t.Errorf("a client's read of the disabled remote: %d %.200s, want 404", a.Status, a.Body)
	}
}

// purgeAndRefetch is the purge of a restore that left the remote caches out (R-BAK-008, R-HELM-013): the cached archives, the stored
// index, the URL map's rows, the entries' rows and the version rows are gone, a second purge finds nothing, and the index afterwards is
// fetched again and lists the upstream's entries: an archive asked first, as by a client that kept its index, makes the remote read the
// index once and then the archive once (HELM-P1).
func purgeAndRefetch(t *testing.T, e *tenv) {
	t.Helper()
	tables := []string{"remote_cache_entries", "helm_remote_entries", "helm_versions"}
	for _, tb := range tables {
		if e.count(tb, "helm-remote") == 0 {
			t.Fatalf("no rows of %s before the purge", tb)
		}
	}
	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	db, err := postgres.Open(context.Background(), loaded.Config.Database, "helm-purge", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	purge := func() {
		t.Helper()
		for _, p := range fixup.Purgers() {
			if p.Name == "helm-remote" {
				if err := p.Purge(context.Background(), db, fixup.Env{ExcludeRemoteCaches: true, Items: e.r.App.Items()}); err != nil {
					t.Fatalf("purge: %v", err)
				}
				return
			}
		}
		t.Fatal("no purger helm-remote")
	}
	purge()
	for _, tb := range tables {
		if n := e.count(tb, "helm-remote"); n != 0 {
			t.Errorf("%d rows of %s left after the purge", n, tb)
		}
	}
	purge() // repeatable

	e.stub.Reset()
	if a := e.get("helm-remote", helm.ArchivePath("podinfo", "1.0.0")); a.Status != http.StatusOK {
		t.Fatalf("the archive asked first after the purge: %d %.200s", a.Status, a.Body)
	}
	if i, n := e.requests(helmstub.KindIndex, "/stable/index.yaml"), e.requests(helmstub.KindArchive, "/podinfo-1.0.0.tgz"); i != 1 || n != 1 {
		t.Errorf("the archive asked first made the remote ask the index %d and the archive %d times, want once each", i, n)
	}
	got := index(t, e.get("helm-remote", "index.yaml"))
	if n := e.requests(helmstub.KindIndex, "/stable/index.yaml"); n != 1 || len(got["podinfo"]) != 2 || got["redis"] != nil {
		t.Errorf("after the purge the index was asked %d times and lists %v, want once, podinfo's two versions and no redis", n, got)
	}
}
