package indexjob

import "example.test/fix/internal/jobs"

// DeclareKind wraps jobs.DeclareKind; its callers' constants are declared names.
func DeclareKind(name string) jobs.Kind { return jobs.DeclareKind(name, jobs.KindSpec{Queue: "index"}) }

// Spec builds the enqueue of kind: its callers' arguments are read.
func Spec(kind string, key string) jobs.EnqueueSpec { return jobs.EnqueueSpec{Kind: kind, DedupKey: key} }

// Enqueue passes its kind on to Spec.
func Enqueue(kind string) jobs.EnqueueSpec { return Spec(kind, "") }
