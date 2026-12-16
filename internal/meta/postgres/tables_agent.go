package postgres

import (
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/meta"
)

// Registration of the tables of 00291_agent (agent.md R-AGENT-001, R-AGENT-009): the model endpoint is an administrator's decision,
// data a backup keeps; its key travels sealed, so a restore needs the key ring like every sealed column. The counters of a user's day
// are transient: a restore starts every user's day afresh, and the claim of a running turn with it.
func init() {
	tables.Register("agent_settings", tables.Data, tables.Options{})
	tables.Register("agent_usage", tables.Transient, tables.Options{})
	tables.Register("agent_turn", tables.Transient, tables.Options{})

	// revision is the setting's ETag (R-API-012); a restore raises it like every client-held revision (R-BAK-022).
	meta.RegisterRevisionColumn("agent_settings", "revision")
}
