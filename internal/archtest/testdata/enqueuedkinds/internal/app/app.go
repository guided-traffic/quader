package app

import "example.test/fix/internal/jobs"

// A kind enqueued outside a format's code is not the check's.
var spec = jobs.EnqueueSpec{Kind: "app-only"}
