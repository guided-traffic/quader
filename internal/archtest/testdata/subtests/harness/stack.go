// Package harness stands for testenv: a Stack keeps the test that made it.
package harness

import "testing"

type Stack struct{ tb testing.TB }

func New(tb testing.TB) *Stack { return &Stack{tb: tb} }

// For is the view of a subtest.
func (s *Stack) For(tb testing.TB) *Stack { return &Stack{tb: tb} }

// Do fails the test the stack keeps.
func (s *Stack) Do() { s.tb.Helper(); s.tb.Fatal("no") }

// Name reads no test.
func (s *Stack) Name() string { return "it" }

// Start reports against the test it is handed.
func (s *Stack) Start(tb testing.TB) { tb.Helper() }

// Use fails the test of the stack it is handed: a function of another package that a parent's stack must not reach from a subtest.
func Use(s *Stack) { s.Do() }
