package app

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/buildinfo"
	"github.com/guided-traffic/quader/internal/observability"
)

type httpHandler = http.Handler

func buildVersion() string { return buildinfo.Get().Version }

func observabilityRequestID(ctx context.Context) string { return observability.RequestID(ctx) }

// metricsHandler is GET /metrics; the Metrics handler applies metrics.enabled and
// metrics.auth itself.
func (a *App) metricsHandler() http.Handler { return a.tele.metrics.Handler() }
