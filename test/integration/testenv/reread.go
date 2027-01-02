package testenv

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/packages/reread"
)

// oldStamp is the stamp of a release older than any: a marked file that carries it is due for a second read (storage.md Q-STOR-8750).
const oldStamp = "v0.0.1 00000000"

// ReadAgain reads stored files of a remote repository of the default project a second time, as the release after the one that could not
// read them does (storage.md Q-STOR-8750): each file gets the mark of the format's properties, prefix, unless it carries one, and an older
// release's stamp; the task describe runs through the tasks API on r with the administrator's token, and the jobs it queued end. It
// returns the outcome of each path's read, and requires what such a read promises: the repository's items with their bytes and times, what
// the storage counts of it and its events of a publish are what they were. A test writes the rows of an older release before, and counts
// its upstream's requests itself.
func (s *Stack) ReadAgain(r *Replica, token, repo, prefix string, paths ...string) map[string]string {
	s.tb.Helper()
	mark, stamp := reread.Keys(prefix)
	ids := map[string]int64{}
	for _, p := range paths {
		id := s.Number(`SELECT i.id FROM items i JOIN repositories r ON r.id = i.repo_id JOIN project p ON p.id = r.project_id
			WHERE p.key = $1 AND r.key = $2 AND i.path = $3 AND i.trashed_at IS NULL`, DefaultProject, repo, p)
		ids[p] = id
		s.Exec(`INSERT INTO item_properties (item_id, key, value) SELECT $1, $2, 'refused_before'
			WHERE NOT EXISTS (SELECT 1 FROM item_properties WHERE item_id = $1 AND key = $2)`, id, mark)
		s.Exec(`DELETE FROM item_properties WHERE item_id = $1 AND key = $2`, id, stamp)
		s.Exec(`INSERT INTO item_properties (item_id, key, value) VALUES ($1, $2, $3)`, id, stamp, oldStamp)
	}
	kept := func() string {
		return s.Text(`SELECT concat_ws(' | ',
			(SELECT string_agg(concat_ws(' ', i.id, i.path, encode(i.blob_sha256, 'hex'), i.size, i.created_at, i.modified_at, i.trashed_at), ', ' ORDER BY i.id)
			   FROM items i WHERE i.repo_id = r.id),
			COALESCE((SELECT u.logical_bytes FROM repository_usage u WHERE u.repo_id = r.id), 0)
			  + COALESCE((SELECT sum(d.logical_bytes) FROM storage_usage_deltas d WHERE d.repo_id = r.id), 0),
			(SELECT count(*) FROM audit_event e WHERE e.repository = p.key || '/' || r.key AND e.action = 'package.published'))
			FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, DefaultProject, repo)
	}
	before := kept()

	s.WaitJobsOfKind(s.tb, "describe")
	a := s.Do(r, http.MethodPost, "/api/v1/system/tasks/describe/run", token, nil)
	job, _ := a.JSON(s.tb)["job"].(map[string]any)
	id, _ := job["id"].(string)
	if a.Status != http.StatusAccepted || id == "" {
		s.tb.Fatalf("the run of describe: %d %s", a.Status, a.Body)
	}
	var res struct{ State string }
	if end := s.WaitJob(s.tb, id); json.Unmarshal([]byte(end.Result), &res) != nil || res.State != "done" {
		s.tb.Fatalf("the run of describe %s: result %q", id, end.Result)
	}
	s.WaitJobsOfKind(s.tb, reread.JobKind)
	if after := kept(); after != before {
		s.tb.Errorf("the second read changed what the repository holds, counts or announced: %s\nbefore: %s", after, before)
	}

	out := map[string]string{}
	for p, item := range ids {
		s.Query(`SELECT COALESCE(result->>'outcome', '') FROM job WHERE kind = $1 AND (args->>'itemId')::bigint = $2 ORDER BY created_at DESC LIMIT 1`,
			func(rows pgx.Rows) error {
				var o string
				err := rows.Scan(&o)
				out[p] = o
				return err
			}, reread.JobKind, item)
	}
	return out
}
