package formathost

import "github.com/guided-traffic/quader/internal/formats"

// Markup implements [formats.Host]: the renderer the composition root wired (Options.Markup), or [formats.NoMarkup] for a replica that
// has not wired it.
func (h *Host) Markup() formats.Markup {
	if h.o.Markup == nil {
		return formats.NoMarkup()
	}
	return h.o.Markup
}

// Signatures implements [formats.Host]: the verdicts the composition root wired (Options.Verdicts; nothing is vouched for without
// them, signatures.md R-SIG-028), and the signature gate of a stored document a format serves without the item store (R-SIG-064).
func (h *Host) Signatures() formats.SignatureVerdicts { return hostSignatures{h: h} }

// Logins implements [formats.Host]: the command-line login the composition root wired (Options.Logins), or
// [formats.NoCommandLineLogins] for a replica that has not wired it (ADR-334).
func (h *Host) Logins() formats.CommandLineLogins {
	if h.o.Logins == nil {
		return formats.NoCommandLineLogins()
	}
	return h.o.Logins
}

// TrustedPublishing implements [formats.Host]: the exchange the composition root wired (Options.TrustedPublishing), or
// [formats.NoTrustedPublishing] for a replica that has not wired it (Q-ARCH-1502).
func (h *Host) TrustedPublishing() formats.TrustedPublishing {
	if h.o.TrustedPublishing == nil {
		return formats.NoTrustedPublishing()
	}
	return h.o.TrustedPublishing
}

// Files implements [formats.Host]: the hand-over the composition root wired (Options.Files), or [formats.NoFileHandover] for a replica
// that has not wired it (ADR-525).
func (h *Host) Files() formats.FileHandover {
	if h.o.Files != nil {
		if f := h.o.Files(); f != nil {
			return f
		}
	}
	return formats.NoFileHandover()
}
