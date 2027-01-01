package repository

import (
	"context"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/outbound"
)

// checkReferences checks what a write's document names in other tables: the signature anchors (R-SIG-061), the outbound proxy
// (R-REPO-037) and the client certificate (R-REPO-034). cur is the stored document of an update, nil on a create.
func checkReferences(ctx context.Context, qs *q.Queries, v *validation, project string, cur, d *Document) error {
	if err := checkSignatureAnchors(ctx, qs, v, project, cur, d); err != nil {
		return err
	}
	if err := checkOutboundProxy(ctx, qs, v, d); err != nil {
		return err
	}
	return checkClientCertificate(ctx, qs, v, d)
}

// checkClientCertificate refuses a remote section that names a client certificate no row has (422 unknown_reference at
// /remote/clientCertificate, R-REPO-034), or one whose hosts the upstream's host is outside (422 certificate_host_refused, Q-REPO-593),
// in the write's transaction, and holds the row (FOR KEY SHARE) until the write commits, as checkOutboundProxy holds a proxy's: a delete
// of the certificate either sees this write's document or finds the name in use. The unsaved upstream test asks it too. An extraHosts
// entry with sendCredentials outside the hosts is not refused: the outbound client withholds the certificate from it at the request.
// A certificate the write may not name at all (remoteWriteRules, which every path runs before) is not looked up: its answer would tell
// an Owner which certificates exist and for which hosts.
func checkClientCertificate(ctx context.Context, qs *q.Queries, v *validation, d *Document) error {
	if d.Class != Remote {
		return nil
	}
	s, err := parseStoredRemote(d.Remote)
	if err != nil || s.ClientCertificate == nil || v.restricted("/remote/clientCertificate") {
		return nil //nolint:nilerr // a section that does not read is refused by its validation
	}
	name := *s.ClientCertificate
	rows, err := postgres.TakeRows(ctx, postgres.ChangeWait(postgres.WaitedForClientCertificate, "The client certificate is being changed or deleted"), func() ([]q.ShareClientCertificateRow, error) {
		return qs.ShareClientCertificate(ctx, name)
	})
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		v.add("/remote/clientCertificate", errs.ReasonUnknown, "no client certificate is named "+quoteName(name)+": an administrator stores it under Settings › Client certificates")
		return nil
	}
	u, err := url.Parse(s.URL)
	if err != nil || u.Hostname() == "" {
		return nil //nolint:nilerr // a url that does not read is refused by its validation
	}
	if hosts := rows[0].Hosts; !outbound.HostIn(hosts, u.Hostname()) {
		v.named(errs.CodeCertificateHostRefused, "/remote/clientCertificate", errs.ReasonCertificateHost, "the client certificate "+quoteName(name)+" is presented only to "+
			strings.Join(hosts, ", ")+"; the upstream host "+u.Hostname()+" is none of them")
	}
	return nil
}

// checkOutboundProxy refuses a remote section that names an outbound proxy no definition has (422 unknown_reference at
// /remote/outboundProxy/name, R-REPO-037), in the write's transaction. It holds the proxy's row (FOR KEY SHARE) until the write
// commits: a delete of the proxy locks the row before it reads the repositories that name it (internal/outboundproxies), so it
// either sees this write's document or runs after it and finds the name in use. A proxy the write may not name is not looked up, as a
// certificate.
func checkOutboundProxy(ctx context.Context, qs *q.Queries, v *validation, d *Document) error {
	if d.Class != Remote {
		return nil
	}
	s, err := parseStoredRemote(d.Remote)
	if err != nil || s.OutboundProxy.Mode != ProxyNamed || s.OutboundProxy.Name == nil || v.restricted("/remote/outboundProxy/mode") {
		return nil //nolint:nilerr // a section that does not read is refused by its validation
	}
	name := *s.OutboundProxy.Name
	rows, err := postgres.TakeRows(ctx, postgres.ChangeWait(postgres.WaitedForOutboundProxy, "The outbound proxy is being changed or deleted"), func() ([]string, error) {
		return qs.ShareOutboundProxy(ctx, name)
	})
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		v.add("/remote/outboundProxy/name", errs.ReasonUnknown, "no outbound proxy is named "+quoteName(name)+": an administrator defines it under Settings › Outbound proxies")
	}
	return nil
}
