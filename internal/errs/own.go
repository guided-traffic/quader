package errs

import "errors"

// ownError marks an error as the answer of one request; every reader of the chain sees what it saw without it.
type ownError struct{ err error }

func (o *ownError) Error() string { return o.err.Error() }
func (o *ownError) Unwrap() error { return o.err }

// Own marks err as the answer of the request that got it and of nobody else: what the caller may do, its budget, its request ID or the
// state of its repository is in it. A caller that waited for that request's work in a joined load does the work itself (architecture.md
// Q-ARCH-1360). The error's text, kind, code and cause stay as they are; Own(nil) is nil.
func Own(err error) error {
	if err == nil || IsOwn(err) {
		return err
	}
	return &ownError{err: err}
}

// IsOwn reports whether [Own] marked err or an error of its chain.
func IsOwn(err error) bool {
	var o *ownError
	return errors.As(err, &o)
}
