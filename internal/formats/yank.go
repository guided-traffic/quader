package formats

import "context"

// Yank is a version's yank (PEP 592; api-and-ui.md R-API-085, Q-UI-2016): the version is still found and its files still served, and a
// client installs it only for an exact pin and prints the reason. It is neither a deprecation, which a range still chooses, nor NuGet's
// unlist, which hides the version from search and carries no reason.
type Yank struct {
	// Reason is the publisher's reason, plain text and never markup; "" for none.
	Reason string
}

// MaxYankReason bounds the reason of a yank, in characters (R-API-085). The management operation refuses a longer one before it asks the
// format.
const MaxYankReason = 512

// Yanker is the optional interface of a format whose versions are yanked (PyPI's, Cargo's, RubyGems' and pub's retraction; architecture.md
// Q-ARCH-1178): the management operation of R-API-085 hands it a request it built for a local repository and the caller, with the format
// host as Host, and the format decides the rest as a protocol write of its own does: deploy on the package, the lock, the right a
// copied version's mark takes ([AuthorizeMark]), the rows, the package's revision and the audit event package.metadata_changed with the
// change yank or unyank, in one transaction ([Host.Write]). The view reads the state as [ViewData.Yanked]. [CapabilitiesOf] finds it.
type Yanker interface {
	// Yank yanks the version a change names with its reason, changes the reason, or unyanks it when c.Yank is nil. It returns the yank
	// the version holds afterwards (nil when none), and changed false when the change changed nothing, which then records nothing. A
	// package or a version the repository does not hold, or that the caller may not read, is errs.NotFound.
	Yank(ctx context.Context, rq *Request, c YankChange) (held *Yank, changed bool, err error)
}

// YankChange is one change of a yank: the package as the caller named it (the format normalizes it), the version, and the yank to hold
// afterwards, nil to unyank. The operation has bounded the reason by MaxYankReason.
type YankChange struct {
	Package string
	Version string
	Yank    *Yank
}
