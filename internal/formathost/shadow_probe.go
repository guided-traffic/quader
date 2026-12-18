package formathost

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/proxy"
)

var _ proxy.ShadowProbeReader = (*adapter)(nil)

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
