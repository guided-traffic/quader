//go:build integration

package debremote

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	debformat "github.com/guided-traffic/quader/internal/formats/deb"
	"github.com/guided-traffic/quader/internal/jobs"
)

// TestR_DEB_023_AParseWritesItsGenerationInBatchesWhileReadersSeeTheEarlierOne: a parse writes the new generation of an index path in
// batches, each a transaction of its own, and swaps it in with one; between two batches the readers answer from the earlier generation
// (the gate's digest, a client's package file, the rows a reader counts), and after the swap from the new one, whose generation number
// rose, while the earlier generation's rows are gone. A run of the job yields to a parse outside the job, and takes over what an
// earlier run of the job left. What a stopped parse leaves and nobody continues (a pending generation without a batch for longer than the
// bound, with its rows) the remote's housekeeping deletes (Q-DEB-175, Q-DEB-176, Q-DEB-180). The stub's index of
// stable's main/binary-amd64, a batch per row.
func TestR_DEB_023_AParseWritesItsGenerationInBatchesWhileReadersSeeTheEarlierOne(t *testing.T) {
	e := newEnv(t)
	repo := e.fresh(true)
	want := int64(e.paragraphs("stable"))
	e.fetchIndexes(repo)
	id := e.repoID(repo)
	live := func() int64 { return e.liveRows(id, packages) }
	eventually(t, 10*time.Second, "the rows of main/binary-amd64", func() bool { return live() == want })
	e.parsesSettled(id)
	all := func() int64 {
		return e.st.Number(`SELECT count(*) FROM deb_remote_entries WHERE repo_id = $1 AND index_path = $2`, id, packages)
	}
	generation := func() int64 {
		return e.st.Number(`SELECT generation FROM deb_remote_indexes WHERE repo_id = $1 AND dir = 'dists/stable' AND path = $2`, id, packages)
	}
	first := generation()
	path, digest := e.poolFile()

	port, ok := e.r.App.FormatHost().FormatData(debformat.ID).(*debdata.Store)
	if !ok {
		t.Fatalf("the data port is %T", e.r.App.FormatHost().FormatData(debformat.ID))
	}
	base, _ := url.Parse(e.srv.URL + "/debian/")
	batches := 0
	j := &debdata.RemoteJobs{Store: port, Background: backgroundOf{base: base}, Fills: backgroundOf{base: base}, Tuning: debdata.ParseTuning{BatchRows: 1, AfterBatch: func(context.Context, string, int64) {
		batches++
		if got := live(); got != want {
			t.Errorf("after batch %d a reader counts %d rows, want the earlier generation's %d", batches, got, want)
		}
		if got := all(); got != want+int64(batches) {
			t.Errorf("after batch %d the table holds %d rows, want %d and the batches'", batches, got, want)
		}
		if d, found, err := port.EntryDigest(context.Background(), id, path); err != nil || !found || d.Size == 0 {
			t.Errorf("after batch %d the gate's digest of %s: %+v %v %v", batches, path, d, found, err)
		}
		if batches == 1 {
			if a := e.get(repo, path); a.Status != http.StatusOK || sum(a.Body) != digest {
				t.Errorf("a client's package file during the parse: %d", a.Status)
			}
		}
	}}}
	args, _ := json.Marshal(debdata.ParseArgs{RepoID: id, Dir: "dists/stable", Path: packages})
	parse := func() {
		t.Helper()
		if err := j.RunParse(context.Background(), &jobs.Run{Job: jobs.Job{ID: "it", Args: args}}); err != nil {
			t.Fatal(err)
		}
	}
	// The live generation's file is the one the release lists, so the run is made to parse it again by the recorded digest.
	sha := e.st.Text(`SELECT encode(sha256, 'hex') FROM deb_remote_indexes WHERE repo_id = $1 AND dir = 'dists/stable' AND path = $2`, id, packages)
	e.st.Exec(`UPDATE deb_remote_indexes SET sha256 = decode(repeat('00', 32), 'hex') WHERE repo_id = $1 AND path = $2`, id, packages)
	// A parse of the same file outside the job runs: the job writes nothing and leaves a job for later.
	pending := func(gen int, writer, age string) {
		e.st.Exec(`UPDATE deb_remote_indexes SET last_generation = $3 WHERE repo_id = $1 AND dir = 'dists/stable' AND path = $2`, id, packages, gen)
		e.st.Exec(`INSERT INTO deb_remote_index_generations (repo_id, dir, path, generation, state, sha256, file, writer, updated_at)
			VALUES ($1, 'dists/stable', $2, $3, 'pending', decode($4, 'hex'), $2, $5, now() - $6::text::interval)`, id, packages, gen, sha, writer, age)
	}
	pending(900, "read:01", "0 s")
	parse()
	if later := e.st.Number(`SELECT count(*) FROM job WHERE kind = 'deb-remote-parse' AND state = 'queued' AND run_at > now() + interval '30 s'
		AND target_key = $1`, strconv.FormatInt(id, 10)); batches != 0 || later != 1 {
		t.Errorf("beside a parse outside the job: %d batches, %d jobs for later, want 0 and 1", batches, later)
	}
	// What an earlier run of the job left has stopped, however fresh: the run takes it over at once, from its cursor.
	e.st.Exec(`UPDATE deb_remote_index_generations SET writer = 'job:01' WHERE repo_id = $1`, id)
	parse()
	if batches != int(want) {
		t.Errorf("%d batches for %d rows, want one each", batches, want)
	}
	if got := generation(); got != 900 || got <= first {
		t.Errorf("the live generation is %d, want 900, the one taken over (was %d)", got, first)
	}
	if live() != want || all() != want {
		t.Errorf("after the swap: %d live rows, %d in the table, want %d", live(), all(), want)
	}
	if n := e.st.Number(`SELECT count(*) FROM deb_remote_index_generations WHERE repo_id = $1`, id); n != 0 {
		t.Errorf("%d generations left", n)
	}

	// A parse that stopped with its replica and that nobody continued: a pending generation whose last batch is two days old, with a row.
	pending(999, "job:02", "2 days")
	e.st.Exec(`INSERT INTO deb_remote_entries (repo_id, dir, index_path, generation, package, version, architecture, path, sha256, size)
		VALUES ($1, 'dists/stable', $2, 999, 'stopped', '1.0-1', 'amd64', 'pool/s/stopped.deb', decode(repeat('11', 32), 'hex'), 1)`, id, packages)
	if live() != want {
		t.Errorf("a reader counts the stopped parse's row: %d", live())
	}
	if err := j.RunIndex(context.Background(), &jobs.Run{Job: jobs.Job{ID: "it", TargetKey: strconv.FormatInt(id, 10)}}); err != nil {
		t.Fatal(err)
	}
	if all() != want {
		t.Errorf("the stopped parse's row stays after the housekeeping: %d rows", all())
	}
	if n := e.st.Number(`SELECT count(*) FROM deb_remote_index_generations WHERE repo_id = $1`, id); n != 0 {
		t.Errorf("%d generations left after the housekeeping", n)
	}
}
