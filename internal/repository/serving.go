package repository

import "slices"

// inertMember says whether no build, merge or routing reads this member of the document: a change of such members alone alters nothing the
// repository serves (R-REPO-011, Q-REPO-45790). It names what is proven inert and never what matters, so that a member added later counts
// as one that alters what is served until someone proves the opposite.
func inertMember(name string) bool { return name == "description" || name == "adminNotes" }

// changesServing says whether an update that changes these members (updateChanges) can alter what the repository serves, and so raises
// serving_version.
func changesServing(changes []string) bool {
	return slices.ContainsFunc(changes, func(m string) bool { return !inertMember(m) })
}

// ServingChanged says whether an update can have altered what a repository serves. A hook that enqueues the build of an index asks it: the
// fingerprint of the build takes the same counter, so a build that is not enqueued would have found nothing to do.
func ServingChanged(before, after Repository) bool { return before.Serving != after.Serving }
