package postgres

import (
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/meta"
)

// Registration of the tables of 00292_agent and 00293_agent_access (agent.md R-AGENT-001, R-AGENT-009): the model endpoint and who may
// use the assistant are an administrator's decisions, data a backup keeps; the endpoint's key travels sealed, so a restore needs the
// key ring like every sealed column. The counters of each caller's days are the usage an administrator reads for the retention
// (Q-AGENT-53), data like the limits' daily sums; a restore brings back the days of its backup. The claim of a running turn is
// transient: a restore ends every claim with the turns it held.
func init() {
	tables.Register("agent_settings", tables.Data, tables.Options{})
	tables.Register("agent_access", tables.Data, tables.Options{})
	tables.Register("agent_usage", tables.Data, tables.Options{})
	tables.Register("agent_turn", tables.Transient, tables.Options{})

	// revision is the setting's ETag (R-API-012); a restore raises it like every client-held revision (R-BAK-022).
	meta.RegisterRevisionColumn("agent_settings", "revision")
}
