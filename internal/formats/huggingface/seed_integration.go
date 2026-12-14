//go:build integration

package huggingface

// This file is compiled only with the integration build tag, which the integration tests use and no build of the binary does. It is the
// one door around the commit route: a test that seeds a local repository's commits through the item store, without the route's request,
// commits the first file of each with the payload SeededCommit. TestSeededCommitSurface checks that no other file is tag-gated and that
// the build without the tag exports nothing of it.

// SeededCommit is the payload of the first file of a commit in a test that seeds a local repository directly: OnCommit records the commit
// as it records a LocalCommit, and leaves out the ownership decision, which is the commit route's request's (R-AUTHZ-018).
type SeededCommit struct{ LocalCommit }

// seededCommit returns the commit of a seed's payload.
func seededCommit(payload any) (*LocalCommit, bool) {
	s, ok := payload.(*SeededCommit)
	if !ok || s == nil {
		return nil, false
	}
	return &s.LocalCommit, true
}
