package app

import (
	"context"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/fills"
	ocidata "github.com/guided-traffic/quader/internal/formatdata/oci"
	ollamadata "github.com/guided-traffic/quader/internal/formatdata/ollama"
	ociformat "github.com/guided-traffic/quader/internal/formats/oci"
	ollamaformat "github.com/guided-traffic/quader/internal/formats/ollama"
	"github.com/guided-traffic/quader/internal/proxy"
)

// AreaUpstreamDownloads is the overview of the downloads from the upstreams of remote repositories
// (operations-and-observability.md R-OPS-049 to R-OPS-052): the tracker every remote engine of the process reports to, the publisher of
// its running and ended downloads, and the store the API reads.
const AreaUpstreamDownloads Area = "upstream_downloads"

// upstreamDownloadsArea is the result: one tracker per process, shared by the client engine (packages, web, all) and the background
// engine (worker, api, web, all), and the store.
type upstreamDownloadsArea struct {
	tracker *fills.Tracker
	store   *fills.Store
}

// downloads is the tracker as the remote engine takes it.
func (u upstreamDownloadsArea) downloads() proxy.DownloadTracker {
	if u.tracker == nil { // a nil *fills.Tracker in the interface would not be nil
		return nil
	}
	return u.tracker
}

// reader is the store as the API takes it.
func (u upstreamDownloadsArea) reader() v1.UpstreamDownloadReader {
	if u.store == nil {
		return nil
	}
	return u.store
}

// wireUpstreamDownloads builds the tracker and the store and starts the publisher on every serving role. A role whose engines fill
// nothing (api: its engine lends the upstream catalogue its upstream) writes no live row and only sweeps the rows of replicas that
// stopped (R-OPS-051). The publisher is a component: its Flush in the close step writes the last ends and removes the live row. The OCI
// and the Ollama data ports name the version of a client's pull of an image or a model, whose blobs name no tag (R-OPS-049).
func (a *App) wireUpstreamDownloads(ctx context.Context, in infra) (upstreamDownloadsArea, error) {
	if err := requireInputs(AreaUpstreamDownloads, given("database", in.db)); err != nil {
		return upstreamDownloadsArea{}, err
	}
	tracker := fills.NewTracker(fills.TrackerOptions{
		Replica: a.id.Instance, Metrics: a.tele.metrics.Registry(), RepoLabel: a.tele.metrics.Repos().Value,
	})
	a.tele.metrics.Repos().OnForget(tracker.Forget)
	store := fills.NewStore(in.db)
	var resolver fills.Resolver
	if ports := part[formatPortsArea](a.parts); ports.bindings != nil {
		oci, _ := ports.bindings.Get(ociformat.ID).(*ocidata.Store)
		ollama, _ := ports.bindings.Get(ollamaformat.ID).(*ollamadata.Store)
		if oci != nil || ollama != nil {
			resolver = imageVersions{oci: oci, ollama: ollama}
		}
	}
	pub := fills.NewPublisher(fills.PublisherOptions{
		Tracker: tracker, Sink: store, InstanceUID: a.id.UID, Replica: a.id.Instance, Resolver: resolver,
		Interval: a.cfg.Proxy.UpstreamDownloads.PublishInterval, Log: a.log.With("component", "upstream-downloads"),
	})
	if err := a.startComponent(ctx, pub); err != nil {
		return upstreamDownloadsArea{}, err
	}
	return upstreamDownloadsArea{tracker: tracker, store: store}, nil
}

// imageVersions is the publisher's resolver of a client's pull of an image (R-OPS-049): the OCI data port names the version of an
// image's pull, the Ollama data port that of a model's (formats/ollama.md R-OLL-016). A query carries no format: each port answers ""
// for a file of a repository of the other format, so a query the first leaves open is asked of the second.
type imageVersions struct {
	oci    *ocidata.Store
	ollama *ollamadata.Store
}

// ResolveVersions implements [fills.Resolver].
func (r imageVersions) ResolveVersions(ctx context.Context, qs []fills.VersionQuery) ([]string, error) {
	out := make([]string, len(qs))
	if r.oci != nil {
		in := make([]ocidata.DownloadQuery, len(qs))
		for i, q := range qs {
			in[i] = ocidata.DownloadQuery{RepoID: q.RepoID, Name: q.Name, Path: q.Path}
		}
		vs, err := r.oci.DownloadVersions(ctx, in)
		if err != nil {
			return nil, err
		}
		copy(out, vs)
	}
	if r.ollama == nil {
		return out, nil
	}
	var open []int
	var in []ollamadata.DownloadQuery
	for i, q := range qs {
		if out[i] == "" {
			open = append(open, i)
			in = append(in, ollamadata.DownloadQuery{RepoID: q.RepoID, Name: q.Name, Path: q.Path})
		}
	}
	if len(in) == 0 {
		return out, nil
	}
	vs, err := r.ollama.DownloadVersions(ctx, in)
	if err != nil {
		return nil, err
	}
	for j, i := range open {
		out[i] = vs[j]
	}
	return out, nil
}
