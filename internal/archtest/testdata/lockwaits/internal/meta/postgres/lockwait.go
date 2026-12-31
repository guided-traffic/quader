package postgres

type LockWait struct{}

func (LockWait) Take(lock func() error) error { return lock() }

func TakeRows[T any](w LockWait, lock func() ([]T, error)) ([]T, error) { return lock() }
