package store

import (
	"example.test/fix/internal/meta/postgres"
	"example.test/fix/internal/meta/postgres/q"
)

type Store struct{ qs *q.Queries }

// Worded takes both locks with their words.
func (s *Store) Worded() error {
	if _, err := postgres.TakeRows(postgres.LockWait{}, func() ([]int64, error) { return s.qs.LockRow(1) }); err != nil {
		return err
	}
	return postgres.LockWait{}.Take(func() error {
		_, err := s.qs.ShareRow()
		return err
	})
}

// Free uses the statements that wait for nobody or that write.
func (s *Store) Free() {
	_, _ = s.qs.NextRow()
	_, _ = s.qs.RemoveRow()
	_, _ = s.qs.ReadRow()
}

// Bare takes a lock without words.
func (s *Store) Bare() ([]int64, error) { return s.qs.LockRow(1) }

// Table locks a table without words.
func (s *Store) Table() error { return s.qs.LockWriters() }

// value hands the statement on.
func value(qs *q.Queries) func() ([]int64, error) { return qs.ShareRow }

// listed is on the list.
func listed(qs *q.Queries) ([]int64, error) { return qs.LockRow(1) }
