package testenv

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

// SaveDuring runs work and, while the first transaction in which work calls open is open, save: open returns once the save waits for that
// transaction, so the save commits right after it and before whatever asks for the same lock later. waiting counts the saves that wait
// ([SettingsSaves]); a save that does not wait for the transaction makes open fail. It returns what work returned.
func SaveDuring[R any](tb testing.TB, waiting func() (int64, error), save func(), work func(open func() error) (R, error)) (R, error) {
	tb.Helper()
	type end struct {
		res R
		err error
	}
	opened, done := make(chan struct{}), make(chan end, 1)
	var once sync.Once
	go func() {
		res, err := work(func() (err error) {
			once.Do(func() {
				close(opened)
				err = awaitSave(waiting)
			})
			return err
		})
		done <- end{res, err}
	}()
	select {
	case <-opened:
		save()
	case e := <-done:
		tb.Fatalf("the work ended without a transaction a save could meet: %+v, %v", e.res, e.err)
	}
	e := <-done
	return e.res, e.err
}

func awaitSave(waiting func() (int64, error)) error {
	for deadline := time.Now().Add(4 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if n, err := waiting(); err != nil || n > 0 {
			return err
		}
	}
	return fmt.Errorf("no save waits for the open transaction")
}

// SettingsSaves counts the saves of the repository key of project that wait for the lock of its settings (R-ARCH-017).
func SettingsSaves(db interface {
	TryNumber(sql string, args ...any) (int64, error)
}, project, key string,
) func() (int64, error) {
	return func() (int64, error) {
		return db.TryNumber(`SELECT count(*) FROM pg_locks l JOIN repositories r ON r.id = l.objid::bigint JOIN project p ON p.id = r.project_id
			WHERE l.locktype = 'advisory' AND l.classid::bigint = 9 AND l.objsubid = 2 AND l.mode = 'ExclusiveLock' AND NOT l.granted
			  AND l.database = (SELECT oid FROM pg_database WHERE datname = current_database()) AND p.key = $1 AND r.key = $2`, project, key)
	}
}
