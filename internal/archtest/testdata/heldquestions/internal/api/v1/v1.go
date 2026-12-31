// Package v1 stands for the management API.
package v1

import "example.test/fix/internal/authz"

type holder struct{}

func (holder) Decide(string) authz.Decision { return authz.Decision{} }

type rule struct{}

func (rule) Decide(string) verdict { return verdict{} }

type verdict struct{ Outcome int }

func (verdict) Allowed() bool { return true }

// Shows asks two decisions as questions: refused.
func Shows(h holder) bool {
	return h.Decide("manage").Allowed() || (h.Decide("read")).Outcome == 0
}

// Acts returns one decision, keeps another and asks a rule, which is no decision point: accepted.
func Acts(h holder, r rule) error {
	if d := h.Decide("deploy"); !d.Allowed() {
		return d.Err()
	}
	if r.Decide("x").Allowed() {
		return nil
	}
	return h.Decide("manage").Err()
}
