package app

import (
	"fmt"
	"os"

	"github.com/guided-traffic/quader/internal/agent"
	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/outbound"
)

// agentServices builds the assistant where the management API is served (agent.md): the store of its setting over the main pool,
// the counters of agent_usage, and the runner with the outbound clients of the purposes agent_model and docs_search. A replica
// without the database answers the operations with 503.
func (a *App) agentServices() (v1.AgentServices, error) {
	in := part[infra](a.parts)
	if in.db == nil || in.out == nil {
		return v1.AgentServices{}, nil
	}
	store := agent.NewStore(agent.Options{
		DB: in.db, Ring: in.ring, Audit: in.rec, DeclaredDocsSearchURL: a.cfg.Agent.DocsSearchURL,
		SecretsDir: a.cfg.ConfigAsCode.SecretsDir, ReadFile: os.ReadFile,
	})
	model := in.out.Client(outbound.PurposeAgentModel, outbound.WithRedirectCheck(agent.NoRedirect))
	runner, err := agent.NewRunner(agent.RunnerOptions{
		Store: store, Usage: agent.NewUsage(in.db), Client: model,
		Docs:    agent.MCPDocs{Client: in.out.Client(outbound.PurposeDocsSearch)},
		Metrics: agent.NewMetrics(a.tele.metrics), Log: a.log.With("component", "agent"),
	})
	if err != nil {
		return v1.AgentServices{}, fmt.Errorf("agent: %w", err)
	}
	return v1.AgentServices{Store: store, Runner: runner, Client: model}, nil
}
