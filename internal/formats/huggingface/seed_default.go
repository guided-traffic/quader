//go:build !integration

package huggingface

// seededCommit is false in every build without the integration tag: nothing but the commit route's payload records a local commit
// (seed_integration.go).
func seededCommit(any) (*LocalCommit, bool) { return nil, false }
