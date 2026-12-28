package v1

import (
	"context"
	"net/url"
	"slices"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
)

// screenPublishBase is the route family that serves a format's publish from the screen, and the address of the repository the publish
// path lies below: the repository's files address for a format that publishes a file deployed through /files/ (formats/npm.md
// R-NPM-036), where the screen puts the package at its canonical path, else its protocol address.
func screenPublishBase(f formats.Format, caps formats.Capabilities, repo qname.Repo) (family, base string) {
	if caps.RawDeployer != nil {
		return config.SurfaceFiles, qname.FilesBase(repo)
	}
	return config.SurfacePackages, qname.ProtocolBase(f.Descriptor().ProtocolBasePath, repo)
}

// screenUpload says whether the endpoint of the request takes a format's upload from the screen, and where it does not, which hosts of
// this installation do (endpoints.md R-EP-005, Q-EP-25990); nil for a format without one. The endpoint's configuration decides, not
// what the process's role leaves of it: the pods of role api answer this for a page whose publish another pod serves. A visitor who is
// not signed in reads no host: one endpoint tells nobody unknown what another serves.
func (s *Server) screenUpload(ctx context.Context, f formats.Format, caps formats.Capabilities) *gen.FormatScreenUpload {
	if caps.ScreenPublisher == nil {
		return nil
	}
	family, _ := screenPublishBase(f, caps, qname.Repo{})
	out := &gen.FormatScreenUpload{Served: true, Hosts: []string{}}
	ep := httpserver.EndpointFrom(ctx)
	if ep == nil || takesPublish(ep.ConfiguredSurface(), ep.ExposureMode(), family) {
		return out
	}
	out.Served = false
	if SubjectFrom(ctx).Anonymous {
		return out
	}
	for _, e := range s.o.Endpoints.Endpoints {
		if e.Name == ep.Name() || !takesPublish(e.Surface, e.Exposure, family) {
			continue
		}
		if u, err := url.Parse(e.BaseURL); err == nil && u.Host != "" && !slices.Contains(out.Hosts, u.Host) {
			out.Hosts = append(out.Hosts, u.Host)
		}
	}
	return out
}

// takesPublish reports whether an endpoint with this surface and exposure mode takes a publish of the family: an endpoint with exposure
// rules is read only (R-EP-012).
func takesPublish(surface []string, exposure, family string) bool {
	return exposure != config.ExposureRules && slices.Contains(surface, family)
}
