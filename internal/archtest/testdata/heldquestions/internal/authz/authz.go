// Package authz stands for the decision point.
package authz

// Decision is the answer to the request for an act.
type Decision struct{ Outcome int }

// Allowed reports whether it admits.
func (d Decision) Allowed() bool { return d.Outcome == 0 }

// Err is the refusal.
func (d Decision) Err() error { return nil }
