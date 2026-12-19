package bad

import (
	"example.test/fix/internal/indexjob"
	j "example.test/fix/internal/jobs"
)

type wiring struct{}

// register declares the kind where it registers it: a violation.
func register() { k := j.DeclareKind("in-a-function", j.KindSpec{}); _ = k }

func init() { _ = indexjob.DeclareKind("in-init") }

func (wiring) kind() j.Kind { return j.DeclareKind("in-a-method", j.KindSpec{}) }

var lazy = func() j.Kind { return j.DeclareKind("in-a-literal", j.KindSpec{}) }

// factory wraps the declaration and is no violation itself; its call inside wire is.
func factory() j.Kind { return j.DeclareKind("factory", j.KindSpec{}) }

func wire() { _ = factory() }
