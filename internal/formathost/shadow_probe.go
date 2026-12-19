package formathost

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/proxy"
)

var (
	_ proxy.ShadowProbeReader = (*adapter)(nil)
	_ proxy.ShadowListReader  = (*adapter)(nil)
)

// ShadowProbe implements [proxy.ShadowProbeReader] over the format's [formats.ShadowProber] (ADR-731), with the parsed discovery
// document the probe bound; a format without one leaves the probe to its package document's status.
func (a *adapter) ShadowProbe(path string) (string, int64, bool) {
	if a.caps.ShadowProbe == nil {
		return "", 0, false
	}
	p, maxBody, ok := a.caps.ShadowProbe.ShadowProbe(a.remoteContext(), formats.Path{Path: path})
	return p.Path, maxBody, ok
}

// ReadShadowProbe implements [proxy.ShadowProbeReader]: the format's verdict as the engine's outcome; anything but served and not
// served is undetermined.
func (a *adapter) ReadShadowProbe(probe string, status int, body []byte, cut bool) proxy.ProbeOutcome {
	if a.caps.ShadowProbe == nil {
		return proxy.Undetermined
	}
	switch a.caps.ShadowProbe.ReadShadowProbe(a.remoteContext(), formats.Path{Path: probe}, status, body, cut) {
	case formats.ShadowServed:
		return proxy.Served
	case formats.ShadowNotServed:
		return proxy.NotServed
	}
	return proxy.Undetermined
}

// ShadowList implements [proxy.ShadowListReader] over the format's [formats.ShadowLister] (ADR-758): the page the format names, readable
// besides the upstream's hosts only at the catalogue hosts of the preset whose URL the remote has; a format without one, and a remote
// without a usable URL, list nothing.
func (a *adapter) ShadowList(ctx context.Context, path string) (proxy.ListPage, bool) {
	rc := a.remoteContext()
	if a.caps.ShadowList == nil || rc.Upstream == nil {
		return proxy.ListPage{}, false
	}
	p, ok := a.caps.ShadowList.ShadowList(ctx, rc, formats.Path{Path: path})
	if !ok {
		return proxy.ListPage{}, false
	}
	return proxy.ListPage{URL: p.URL, Accept: p.Accept, MaxBody: p.MaxBody, Hosts: presetCatalogueHosts(a.f.Descriptor().Facts, rc.Upstream)}, true
}

// ReadShadowList implements [proxy.ShadowListReader]: the format's verdict as the engine's outcome; anything but served and not served
// is undetermined.
func (a *adapter) ReadShadowList(path string, status int, body []byte) proxy.ProbeOutcome {
	if a.caps.ShadowList == nil {
		return proxy.Undetermined
	}
	switch a.caps.ShadowList.ReadShadowList(a.remoteContext(), formats.Path{Path: path}, status, body) {
	case formats.ShadowServed:
		return proxy.Served
	case formats.ShadowNotServed:
		return proxy.NotServed
	}
	return proxy.Undetermined
}
