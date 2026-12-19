package indexjob

import "example.test/fix/internal/jobs"

// DeclareKind wraps jobs.DeclareKind: its own call is no violation, its callers' are checked.
func DeclareKind(name string) jobs.Kind { return jobs.DeclareKind(name, jobs.KindSpec{Queue: "index"}) }

// declareTwice wraps the wrapper.
func declareTwice(name string) jobs.Kind { return DeclareKind(name) }

var Twice = declareTwice("twice")
