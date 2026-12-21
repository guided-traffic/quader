package config

import (
	"slices"
	"time"
)

// Shutdown budget constants (R-ARCH-024, R-HA-011).
const (
	// DefaultShutdownTimeout applies when server.shutdown_timeout is unset and the
	// pod's grace period is unknown (outside Kubernetes).
	DefaultShutdownTimeout = 25 * time.Second
	// ShutdownMargin is what the process keeps free of the grace period for the
	// flush, the close of the pools, the ops listener and the exit.
	ShutdownMargin = 5 * time.Second
	// minShutdownTimeout is the smallest timeout worth running a drain with.
	minShutdownTimeout = time.Second
)

// Finalizer is implemented by the root: it computes values that depend on
// several sections, after every validation passed. It records where a computed
// value came from in sources.
type Finalizer interface {
	Finalize(sources map[string]Source)
}

func (l *loader) finalize() {
	if f, ok := l.root.Addr().Interface().(Finalizer); ok {
		f.Finalize(l.sources)
	}
}

// Validate checks the rules that span sections: the watched-loop cadences
// against the watchdog, the garbage collector's hand-over against the job lease
// (R-STOR-024), the shutdown budget against the pod's grace period (R-HA-011),
// the management API's handler timeout against the shutdown timeout (R-API-017)
// and the anonymous-read guard (S10).
func (c *Config) Validate(r *Report) {
	c.validateWatchedLoops(r)
	c.validateStorageCoupling(r)
	c.validateFillStages(r)
	c.validateAuthIdentity(r)
	c.ValidateAuthz(r)
	c.validateNPMCoupling(r)
	c.validateNuGetCoupling(r)
	c.validateOCICoupling(r)
	c.validateAgent(r)
	c.validateCapacityLevels(r)
	c.validateUICoupling(r)
	c.validateCI(r)
	c.validateBackupCoupling(r)
	c.validateRecoveryWindow(r)
	if g := c.Health.DatabaseOutageGrace; g >= c.Database.Retry.MaxElapsed {
		r.Add("health.database_outage_grace", "%s must be below database.retry.max_elapsed (%s): a replica must turn unready before its queries give up (R-OPS-001)",
			g, c.Database.Retry.MaxElapsed)
	}
	if p := c.Database.Preflight; p.ExpectedServingReplicas > 0 && p.ExpectedWebReplicas > 0 && p.ExpectedServingReplicas != p.ExpectedWebReplicas {
		r.Add("database.preflight.expected_web_replicas", "(%d) is the deprecated name of expected_serving_replicas (%d) and the two differ: set only expected_serving_replicas (Q-HA-77)",
			p.ExpectedWebReplicas, p.ExpectedServingReplicas)
	}
	c.validateShutdownBudget(r)
	c.validateHandlerTimeout(r)
	c.validateLinkNames(r)
	c.validateMalwareScanner(r)
	c.validateMalwareRouteName(r)
	c.validateScannerReportNames(r)
	c.validateTrivyImage(r)
}

// validateShutdownBudget checks the shutdown budget against the pod's grace period (R-HA-011).
func (c *Config) validateShutdownBudget(r *Report) {
	grace := c.Runtime.TerminationGracePeriod
	if grace <= 0 {
		return
	}
	fixed := c.Health.ShutdownDrainDelay + ShutdownMargin
	switch t := c.Server.ShutdownTimeout; {
	case t == 0 && grace-fixed < minShutdownTimeout:
		r.Add("runtime.termination_grace_period", "%s leaves no shutdown time after health.shutdown_drain_delay (%s) and the %s margin",
			grace, c.Health.ShutdownDrainDelay, ShutdownMargin)
	case t > 0 && fixed+t > grace:
		r.Add("server.shutdown_timeout", "%s plus health.shutdown_drain_delay (%s) plus the %s margin exceeds runtime.termination_grace_period (%s); the kubelet would kill the process mid-drain",
			t, c.Health.ShutdownDrainDelay, ShutdownMargin, grace)
	}
}

// validateHandlerTimeout holds api.handler_timeout to the drain's wait for in-flight requests, server.shutdown_timeout, on a role
// that serves /api/v1/ and in `config validate` (R-API-017, Q-API-581): a request that started before the listeners stopped is
// answered or cut off by its own bound before the drain gives up on it. The timeout is the explicit one, the one derived from a known
// grace period, or DefaultShutdownTimeout where neither is known: Validate runs before Finalize fills it in.
func (c *Config) validateHandlerTimeout(r *Report) {
	if role := r.Role(); role != "" && !slices.Contains(RoleFamilies(role), SurfaceAPI) {
		return
	}
	h, t := c.API.HandlerTimeout, c.Server.ShutdownTimeout
	switch grace := c.Runtime.TerminationGracePeriod; {
	case t > 0 && h > t:
		r.Add("api.handler_timeout", "%s exceeds server.shutdown_timeout (%s): a drain would cut a management request that its own bound still lets run; lower api.handler_timeout or raise server.shutdown_timeout",
			h, t)
	case t == 0 && grace > 0 && h > grace-c.Health.ShutdownDrainDelay-ShutdownMargin:
		r.Add("api.handler_timeout", "%s exceeds server.shutdown_timeout (%s, derived from runtime.termination_grace_period %s minus health.shutdown_drain_delay %s and the %s margin): a drain would cut a management request that its own bound still lets run; lower api.handler_timeout or raise the grace period",
			h, grace-c.Health.ShutdownDrainDelay-ShutdownMargin, grace, c.Health.ShutdownDrainDelay, ShutdownMargin)
	case t == 0 && grace <= 0 && h > DefaultShutdownTimeout:
		r.Add("api.handler_timeout", "%s exceeds server.shutdown_timeout (%s, the default where runtime.termination_grace_period is not announced): a drain would cut a management request that its own bound still lets run; lower api.handler_timeout, set server.shutdown_timeout or announce the grace period",
			h, DefaultShutdownTimeout)
	}
}

// Finalize adds https:// to an object-store endpoint without a scheme (Q-STOR-15) and
// derives server.shutdown_timeout when it is unset: the pod's grace
// period minus health.shutdown_drain_delay minus the 5 s margin (R-HA-011), or
// DefaultShutdownTimeout when the grace period is unknown.
func (c *Config) Finalize(sources map[string]Source) {
	c.Storage.finalizeEndpoints(sources)
	c.Server.fillEndpointDefaults()
	c.Vulnerabilities.Images.finalizeScanDir(c.Storage.Spool.Dir, sources)
	c.Vulnerabilities.Images.finalizeTool(sources)
	if c.Server.ShutdownTimeout != 0 {
		return
	}
	if grace := c.Runtime.TerminationGracePeriod; grace > 0 {
		c.Server.ShutdownTimeout = grace - c.Health.ShutdownDrainDelay - ShutdownMargin
		sources["server.shutdown_timeout"] = Source{Kind: "derived", Detail: "runtime.termination_grace_period"}
		return
	}
	c.Server.ShutdownTimeout = DefaultShutdownTimeout
}
