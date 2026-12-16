package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/guided-traffic/quader/internal/agent"
	"github.com/guided-traffic/quader/internal/agent/tools"
	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/outbound"
)

// agentServices builds the assistant where the management API is served (agent.md): the store of its setting over the main pool,
// the counters of agent_usage, the bucket of the anonymous callers' client addresses on the replica's cluster limiters (R-AGENT-002),
// and the runner with the tool registry over the embedded API document and the outbound clients of the purposes agent_model and
// docs_search (agentClients). A replica without the database answers the operations with 503.
func (a *App) agentServices(set *kv.LimiterSet) (v1.AgentServices, error) {
	in := part[infra](a.parts)
	if in.db == nil || in.out == nil {
		return v1.AgentServices{}, nil
	}
	store := agent.NewStore(agent.Options{
		DB: in.db, Ring: in.ring, Audit: in.rec, DeclaredDocsSearchURL: a.cfg.Agent.DocsSearchURL,
		SecretsDir: a.cfg.ConfigAsCode.SecretsDir, ReadFile: os.ReadFile, PublicAvailable: a.publicAvailable,
	})
	reg, err := tools.ForAPI(v1.EmbeddedYAML)
	if err != nil {
		return v1.AgentServices{}, fmt.Errorf("agent: %w", err)
	}
	model, docs, err := agentClients(in.out, a.cfg.Agent)
	if err != nil {
		return v1.AgentServices{}, err
	}
	usage := agent.NewUsage(in.db)
	var bucket agent.Bucket
	if set != nil {
		bucket = agent.NewLimiterBucket(set)
	}
	runner, err := agent.NewRunner(agent.RunnerOptions{
		Store: store, Usage: usage, Bucket: bucket, Client: model, Tools: reg, Docs: docs,
		Metrics: agent.NewMetrics(a.tele.metrics), Log: a.log.With("component", "agent"),
	})
	if err != nil {
		return v1.AgentServices{}, fmt.Errorf("agent: %w", err)
	}
	return v1.AgentServices{Store: store, Runner: runner, Client: model, Usage: usage}, nil
}

// registerAgentJobs registers the daily task agent-usage-cleanup (R-AGENT-009, R-OPS-019): it deletes the days of agent_usage before
// the setting's retention on a worker; the admission of a turn deletes nothing.
func (a *App) registerAgentJobs(r *jobs.Registry) {
	r.RegisterKind(agent.TaskUsageCleanup, jobs.KindSpec{
		Queue: "maintenance", DedupMode: jobs.Exclusive, MaxAttempts: 3,
		Handler: func(ctx context.Context, run *jobs.Run) error {
			db := a.database()
			if db == nil {
				return jobs.Permanent(errors.New("agent-usage-cleanup: this replica has no database"))
			}
			res, err := agent.NewUsage(db).Sweep(ctx, time.Now())
			if err != nil {
				return err
			}
			return run.SetResult(res)
		},
	})
	spec := jobs.TaskSpec{Schedule: "35 3 * * *", Mutating: true}
	if t, ok := a.cfg.Maintenance.Tasks[agent.TaskUsageCleanup]; ok && t.Schedule != "" {
		spec.Schedule, spec.Disabled = t.Schedule, !t.Enabled
	}
	r.RegisterTask(agent.TaskUsageCleanup, spec)
}

// agentClients builds the assistant's outbound clients: the model's, and the docs search's on the factory's trust. With
// agent.docs_search_ca_file the docs search gains a client of its own for agent.docs_search_url that trusts that bundle and nothing
// else, neither the system roots nor proxy.outbound.tls.ca_files (Q-AGENT-45); no other client of the factory is given the bundle. A
// bundle that does not load refuses the start.
func agentClients(out *outbound.Factory, cfg config.Agent) (*http.Client, agent.MCPDocs, error) {
	model := out.Client(outbound.PurposeAgentModel, outbound.WithRedirectCheck(agent.NoRedirect))
	docs := agent.MCPDocs{Client: out.Client(outbound.PurposeDocsSearch)}
	if cfg.DocsSearchCAFile == "" {
		return model, docs, nil
	}
	trust, err := out.TrustStore(outbound.PurposeDocsSearch, cfg.DocsSearchCAFile)
	if err != nil {
		return nil, agent.MCPDocs{}, fmt.Errorf("agent.docs_search_ca_file: %w", err)
	}
	docs.Declared, docs.DeclaredURL = out.Client(outbound.PurposeDocsSearch, outbound.WithRootCAs(trust)), cfg.DocsSearchURL
	return model, docs, nil
}
