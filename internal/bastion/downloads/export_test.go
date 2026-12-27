package downloads

import "context"

// Flush runs one flush of the loop's at once. A test that asserts that nothing was sent runs the flush itself instead of waiting for
// one: the loop sends only through it.
func Flush(ctx context.Context, r *Reporter) { r.flush(ctx) }

// Look runs one look of the loop's at the markers of the running replicas at once.
func Look(ctx context.Context, r *Reporter) error { return r.look(ctx) }

// KickPending reports whether a full batch has asked the loop for a flush that the loop has not taken yet.
func KickPending(r *Reporter) bool { return len(r.kick) > 0 }
