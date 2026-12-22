package bad

import "example.test/fix/internal/jobs"

const ReindexKind = "bad-reindex"

type store struct{ kind string }

// spec is a builder of the package's own; its parameter carries the kind through two calls.
func spec(kind string) jobs.EnqueueSpec { return jobs.EnqueueSpec{Kind: kind} }

func (s store) describe(kind string) jobs.EnqueueSpec { return spec(kind) }

func (s store) enqueue() {
	_ = jobs.EnqueueSpec{Kind: ReindexKind}
	_ = s.describe("bad-describe")
	_ = jobs.EnqueueSpec{Kind: s.kind}
}
