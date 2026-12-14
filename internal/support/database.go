package support

import (
	"context"
	"encoding/json"
	"time"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The files of the cluster part that the store reads from PostgreSQL itself: the last 100 failed jobs, the table sizes and Quader's
// sessions, and with slowQueries the top 20 statements of pg_stat_statements where that extension is installed.

// clusterReads are the store's own sources of the cluster part.
type clusterReads struct{ s *Store }

// failedJob is one entry of failed-jobs.json: what ran and how it failed, never the job's arguments.
type failedJob struct {
	ID          string          `json:"id"`
	Kind        string          `json:"kind"`
	Queue       string          `json:"queue"`
	Task        string          `json:"task,omitempty"`
	Target      string          `json:"target,omitempty"`
	Attempt     int32           `json:"attempt"`
	MaxAttempts int32           `json:"maxAttempts"`
	CreatedAt   time.Time       `json:"createdAt"`
	StartedAt   *time.Time      `json:"startedAt"`
	FinishedAt  *time.Time      `json:"finishedAt"`
	Error       json.RawMessage `json:"error"`
}

func (c clusterReads) failedJobs(ctx context.Context) (any, error) {
	var rows []q.SupportFailedJobsRow
	if err := c.s.o.DB.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).SupportFailedJobs(ctx)
		return err
	}); err != nil {
		return nil, err
	}
	out := make([]failedJob, 0, len(rows))
	for _, r := range rows {
		j := failedJob{
			ID: r.ID, Kind: r.Kind, Queue: r.Queue, Task: r.Task, Attempt: r.Attempt, MaxAttempts: r.MaxAttempts,
			CreatedAt: r.CreatedAt.Time.UTC(), StartedAt: timeOf(r.StartedAt.Time, r.StartedAt.Valid),
			FinishedAt: timeOf(r.FinishedAt.Time, r.FinishedAt.Valid), Error: r.Error,
		}
		if r.TargetKind != "" {
			j.Target = r.TargetKind + ":" + r.TargetKey
		}
		out = append(out, j)
	}
	return out, nil
}

// table is one entry of the table sizes.
type table struct {
	Name         string  `json:"name"`
	Bytes        int64   `json:"bytes"`
	RowsEstimate float64 `json:"rowsEstimate"`
}

// session is one of Quader's sessions in pg_stat_activity.
type session struct {
	PID             int32      `json:"pid"`
	ApplicationName string     `json:"applicationName"`
	State           string     `json:"state"`
	WaitEventType   string     `json:"waitEventType,omitempty"`
	WaitEvent       string     `json:"waitEvent,omitempty"`
	BackendStart    *time.Time `json:"backendStart"`
	XactStart       *time.Time `json:"xactStart"`
	QueryStart      *time.Time `json:"queryStart"`
	StateChange     *time.Time `json:"stateChange"`
	Query           string     `json:"query"`
}

// databaseFile is database.json.
type databaseFile struct {
	Schema   any       `json:"schema"`
	Tables   []table   `json:"tables"`
	Sessions []session `json:"sessions"`
}

// database is the source of database.json: the schema version from the composition root's source, the table sizes and the sessions.
func (c clusterReads) database(schema Source) Source {
	return func(ctx context.Context) (any, error) {
		out := databaseFile{Tables: []table{}, Sessions: []session{}}
		if schema != nil {
			v, err := schema(ctx)
			if err != nil {
				return nil, err
			}
			out.Schema = v
		}
		var tables []q.SupportTableSizesRow
		var sessions []q.SupportSessionsRow
		if err := c.s.o.DB.Read(ctx, func(db q.DBTX) (err error) {
			qs := q.New(db)
			if tables, err = qs.SupportTableSizes(ctx); err != nil {
				return err
			}
			sessions, err = qs.SupportSessions(ctx)
			return err
		}); err != nil {
			return nil, err
		}
		for _, t := range tables {
			out.Tables = append(out.Tables, table{Name: t.Name, Bytes: t.Bytes, RowsEstimate: t.RowsEstimate})
		}
		for _, r := range sessions {
			out.Sessions = append(out.Sessions, session{
				PID: r.Pid, ApplicationName: r.ApplicationName, State: r.State, WaitEventType: r.WaitEventType, WaitEvent: r.WaitEvent,
				BackendStart: timeOf(r.BackendStart.Time, r.BackendStart.Valid), XactStart: timeOf(r.XactStart.Time, r.XactStart.Valid),
				QueryStart: timeOf(r.QueryStart.Time, r.QueryStart.Valid), StateChange: timeOf(r.StateChange.Time, r.StateChange.Valid),
				Query: r.Query,
			})
		}
		return out, nil
	}
}

// slowStatements is the top 20 of pg_stat_statements in this database by total execution time. The view belongs to the extension
// and is not in the schema the generated queries are checked against, so the statement is written here; pg_stat_statements keeps
// statements normalised, with placeholders for their constants. The columns are those of PostgreSQL 13 and later.
const slowStatements = `SELECT s.queryid::text, s.calls::int8, s.total_exec_time::float8, s.mean_exec_time::float8, s.rows::int8,
       left(s.query, 2000)::text
  FROM pg_stat_statements s
 WHERE s.dbid = (SELECT d.oid FROM pg_catalog.pg_database d WHERE d.datname = current_database())
 ORDER BY s.total_exec_time DESC
 LIMIT 20`

// statement is one entry of slow-queries.json.
type statement struct {
	QueryID       string  `json:"queryId"`
	Calls         int64   `json:"calls"`
	TotalExecMs   float64 `json:"totalExecMs"`
	MeanExecMs    float64 `json:"meanExecMs"`
	Rows          int64   `json:"rows"`
	NormalisedSQL string  `json:"query"`
}

// slowQueries is the source of slow-queries.json: absent where pg_stat_statements is not installed.
func (c clusterReads) slowQueries(ctx context.Context) (any, error) {
	out := []statement{}
	installed := false
	err := c.s.o.DB.Read(ctx, func(db q.DBTX) error {
		out = out[:0]
		var err error
		if installed, err = q.New(db).SupportStatementsInstalled(ctx); err != nil || !installed {
			return err
		}
		rows, err := db.Query(ctx, slowStatements)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var st statement
			if err := rows.Scan(&st.QueryID, &st.Calls, &st.TotalExecMs, &st.MeanExecMs, &st.Rows, &st.NormalisedSQL); err != nil {
				return err
			}
			out = append(out, st)
		}
		return rows.Err()
	})
	if err == nil && !installed {
		return nil, Absent("the extension pg_stat_statements is not installed in this database")
	}
	return out, err
}
