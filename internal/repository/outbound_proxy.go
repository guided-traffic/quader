package repository

import (
	"context"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// checkReferences checks what a write's document names in other tables: the signature anchors (R-SIG-061) and the outbound proxy
// (R-REPO-037). cur is the stored document of an update, nil on a create.
func checkReferences(ctx context.Context, qs *q.Queries, v *validation, project string, cur, d *Document) error {
	if err := checkSignatureAnchors(ctx, qs, v, project, cur, d); err != nil {
		return err
	}
	return checkOutboundProxy(ctx, qs, v, d)
}

// checkOutboundProxy refuses a remote section that names an outbound proxy no definition has (422 unknown_reference at
// /remote/outboundProxy/name, R-REPO-037), in the write's transaction. It holds the proxy's row (FOR KEY SHARE) until the write
// commits: a delete of the proxy locks the row before it reads the repositories that name it (internal/outboundproxies), so it
// either sees this write's document or runs after it and finds the name in use.
func checkOutboundProxy(ctx context.Context, qs *q.Queries, v *validation, d *Document) error {
	if d.Class != Remote {
		return nil
	}
	s, err := parseStoredRemote(d.Remote)
	if err != nil || s.OutboundProxy.Mode != ProxyNamed || s.OutboundProxy.Name == nil {
		return nil //nolint:nilerr // a section that does not read is refused by its validation
	}
	name := *s.OutboundProxy.Name
	rows, err := qs.ShareOutboundProxy(ctx, name)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		v.add("/remote/outboundProxy/name", codeUnknownReference, "no outbound proxy is named "+quoteName(name)+": an administrator defines it under Settings › Outbound proxies")
	}
	return nil
}
