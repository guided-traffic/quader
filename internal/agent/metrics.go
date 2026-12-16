package agent

import (
	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/observability"
)

// Metrics are the assistant's families (R-AGENT-007): no label holds a user, a message or a tool's arguments.
type Metrics struct {
	turns  *prometheus.CounterVec
	tokens *prometheus.CounterVec
	calls  *prometheus.CounterVec
}

// The outcomes of a turn, the label outcome of quader_agent_turns_total.
const (
	OutcomeAnswered = "answered"
	OutcomeActions  = "actions"
	OutcomeRefused  = "refused"
	OutcomeBounded  = "bounded"
	OutcomeLimited  = "limited"
	OutcomeFailed   = "failed"
)

// NewMetrics registers the families on m; call it once per registry. A nil m counts nothing.
func NewMetrics(m *observability.Metrics) *Metrics {
	if m == nil {
		return nil
	}
	return &Metrics{
		turns: m.NewCounterVec("quader_agent_turns_total", "Turns of the assistant by how they ended.", "outcome"),
		tokens: m.NewCounterVec("quader_agent_tokens_total",
			"Tokens of the model endpoint the assistant's turns spent, by kind (prompt, completion).", "kind"),
		calls: m.NewCounterVec("quader_agent_tool_calls_total",
			"Tool calls the assistant's model asked for, by tool and outcome (ok, error, action).", "tool", "outcome"),
	}
}

func (m *Metrics) turn(outcome string) {
	if m != nil {
		m.turns.WithLabelValues(outcome).Inc()
	}
}

func (m *Metrics) spent(prompt, completion int64) {
	if m != nil {
		m.tokens.WithLabelValues("prompt").Add(float64(prompt))
		m.tokens.WithLabelValues("completion").Add(float64(completion))
	}
}

func (m *Metrics) call(tool, outcome string) {
	if m != nil {
		m.calls.WithLabelValues(tool, outcome).Inc()
	}
}
