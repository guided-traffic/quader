package repository

import (
	"context"
	"net/url"
	"slices"
)

// A write that widens asks a session for a recent sign-in inside the write (R-AUTHZ-033 rule 4, Q-AUTHZ-1300), as a raised level does:
// after every other rule passed and before anything is stored, so that a stolen or forgotten session cannot move where a repository's
// packages come from, what it hands out unchecked, or who outside the network it serves. A create has no stored document to compare
// with: it asks for a level (visibility.go) and for a Bastion it names (createBastions). Every other edit asks nothing.

// widens reports whether an update of cur to nd widens: a remote fetched from another url or a further host, a gate that holds back
// less (signatures, malware, vulnerabilities), or a Bastion cur does not name.
func widens(cur, nd *Document) bool {
	return upstreamWidens(cur, nd) || weakenedSignatures(cur, nd) || weakenedMalware(cur, nd) ||
		len(weakenedVulnerabilities(cur, nd)) > 0 || weakenedDistribution(cur, nd) || namesFurtherBastion(cur.Bastions, nd.Bastions)
}

// upstreamWidens reports whether a remote reaches a host the stored one does not.
func upstreamWidens(cur, nd *Document) bool {
	return remoteDiffers(cur, nd, pathHostsWiden)
}

// anotherAddress reports whether an update of cur to nd gives a remote another upstream address: remote.url, a path on the same origin and
// the scheme included (R-REPO-048, Q-REPO-8380). No other member counts.
func anotherAddress(cur, nd *Document) bool {
	return remoteDiffers(cur, nd, func(stored, next RemoteSettings) bool { return next.URL != stored.URL })
}

// upstreamChange is the server a remote had and the one it has, each as scheme, host and port. The path of an address may hold a secret,
// so it is never part of an event: PathChanged says that it alone differs.
type upstreamChange struct {
	From        string `json:"from,omitempty"`
	To          string `json:"to"`
	PathChanged bool   `json:"pathChanged,omitempty"`
}

// createdUpstream is the member upstream of a created repository: the server of a remote, nil for another class.
func createdUpstream(d *Document) *upstreamChange {
	to := upstreamOrigin(d)
	if to == "" {
		return nil
	}
	return &upstreamChange{To: to}
}

// changedUpstream is the member upstream of an update of cur to nd that gave a remote another address ([anotherAddress]). A stored section
// that does not load names no server it had.
func changedUpstream(cur, nd *Document) *upstreamChange {
	c := createdUpstream(nd)
	if c != nil {
		c.From = upstreamOrigin(cur)
		c.PathChanged = c.From == c.To
	}
	return c
}

// upstreamOrigin is the scheme, the host and the port of a remote's address, "" where the document names none.
func upstreamOrigin(d *Document) string {
	if d.Class != Remote {
		return ""
	}
	s, err := parseStoredRemote(d.Remote)
	if err != nil {
		return ""
	}
	return originOf(s.URL)
}

// originOf is the scheme, the host and the port of an upstream address, all an audit event names of it; "" for no address.
func originOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// remoteDiffers compares the section remote of a remote's stored document cur and of nd with differs. A section that does not load compares
// with nothing, so it counts as different.
func remoteDiffers(cur, nd *Document, differs func(stored, next RemoteSettings) bool) bool {
	if nd.Class != Remote {
		return false
	}
	next, err := parseStoredRemote(nd.Remote)
	if err != nil {
		return true
	}
	stored, err := parseStoredRemote(cur.Remote)
	return err != nil || differs(*stored, *next)
}

func namesFurtherBastion(cur, nd []BastionRef) bool {
	had := bastionNames(cur)
	return slices.ContainsFunc(nd, func(b BastionRef) bool { return !slices.Contains(had, b.Name) })
}

// askRecent asks the caller's RaiseGate; a caller without one (the product's own writes, the admin command) is asked nothing.
func (c Caller) askRecent(ctx context.Context) error {
	if c.RaiseGate == nil {
		return nil
	}
	return c.RaiseGate(ctx)
}

// askIfWider asks as askRecent does when nd widens cur.
func (c Caller) askIfWider(ctx context.Context, cur, nd *Document) error {
	if !widens(cur, nd) {
		return nil
	}
	return c.askRecent(ctx)
}
