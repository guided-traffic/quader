// Package files stands for the generic layer.
package files

import "example.test/fix/internal/authz"

// Access is the holder it is given.
type Access interface{ Decide(string) authz.Decision }

// Kept asks a decision as a question: refused.
func Kept(a Access) bool { return a.Decide("manage").Allowed() }
