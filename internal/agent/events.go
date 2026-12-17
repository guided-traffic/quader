package agent

// Sink receives a turn's events in order (R-AGENT-002), written as server-sent events by httpserver.SSE. An error ends the turn: the
// browser has gone.
type Sink interface {
	Event(name string, data any) error
}
