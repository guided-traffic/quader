// Package other is outside the checked packages.
package other

import "example.test/fix/internal/authz"

type holder struct{}

func (holder) Decide(string) authz.Decision { return authz.Decision{} }

// Serves is accepted: the check holds two packages.
func Serves() bool { return holder{}.Decide("read").Allowed() }
