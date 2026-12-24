package jobs

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/storedtext"
)

// keepingDB keeps the first argument of each statement, the document of the three statements below, and answers one affected row or none.
type keepingDB struct{ docs []string }

func (k *keepingDB) keep(args []any) {
	if s, ok := args[0].(string); ok {
		k.docs = append(k.docs, s)
	}
}

func (k *keepingDB) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	k.keep(args)
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (k *keepingDB) Query(_ context.Context, _ string, args ...any) (pgx.Rows, error) {
	k.keep(args)
	return noRows{}, nil
}

func (k *keepingDB) QueryRow(context.Context, string, ...any) pgx.Row { return nil }

type noRows struct{ pgx.Rows }

func (noRows) Close()     {}
func (noRows) Err() error { return nil }
func (noRows) Next() bool { return false }

// TestR_ARCH_028_WhatAJobStoresIsCleaned: the checkpoint, the result and the error of a run that hold U+0000 reach their statements
// cleaned, so that a job's end is written the first time and the job does not run again (R-ARCH-016). Unit, three statements of bytes
// against a fake, under a millisecond.
func TestR_ARCH_028_WhatAJobStoresIsCleaned(t *testing.T) {
	m, err := newMetrics(prometheus.NewRegistry())
	if err != nil {
		t.Fatal(err)
	}
	text := map[string]string{"text": "a\x00b"}
	for name, write := range map[string]func(run *Run) error{
		"checkpoint": func(run *Run) error { return run.SaveCheckpoint(context.Background(), text) },
		"result": func(run *Run) error {
			err := run.SetResult(text)
			run.w.settle(run.rj, nil, nil, 0)
			return err
		},
		"error": func(run *Run) error {
			run.w.settle(run.rj, errors.New("a\x00b"), nil, 0)
			return nil
		},
	} {
		db := &keepingDB{}
		w := &Worker{o: WorkerOptions{Main: db, UID: "w"}, m: m, root: context.Background(), log: slog.New(slog.NewTextHandler(io.Discard, nil))}
		j := Job{ID: "j", Kind: "k", Attempt: 1}
		if err := write(&Run{Job: j, w: w, rj: &runningJob{job: j}}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(db.docs) != 1 || !storedtext.Storable([]byte(db.docs[0])) || !strings.Contains(db.docs[0], `"a\ufffdb"`) {
			t.Errorf("%s: the statement got %q, want one document jsonb takes with the text cleaned", name, db.docs)
		}
	}
}
