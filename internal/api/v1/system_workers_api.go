package v1

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/jobs"
)

// The load of the workers and the slots an instance administrator chooses (operations-and-observability.md R-OPS-003, architecture.md
// R-ARCH-016, Q-HA-583): the workers from the replica registry and the job table behind internal/jobs, the choice from system_state
// behind internal/sysstate. Read for settings:read, written for settings:write.

// WorkerLoadReader reads what the workers run; jobs.LoadReader implements it.
type WorkerLoadReader interface {
	WorkerLoad(ctx context.Context) (jobs.Load, error)
}

// workerLoad reads the load, or answers 503 on a replica without a reader.
func (s *Server) workerLoad(ctx context.Context) (jobs.Load, error) {
	if s.o.Workers == nil {
		return jobs.Load{}, unavailable("The load of the workers")
	}
	return s.o.Workers.WorkerLoad(ctx)
}

// slotsInForce is what a worker with the maximum most runs of a queue.
func slotsInForce(chosen map[string]int, queue string, most int) int {
	if n, ok := chosen[queue]; ok {
		return min(n, most)
	}
	return most
}

// workerLoadBody renders the load with the choice.
func workerLoadBody(l jobs.Load, chosen map[string]int) gen.WorkerLoad {
	most, busy := l.Maxima(), map[string]int{}
	out := gen.WorkerLoad{Queues: make([]gen.WorkerQueue, 0, len(config.LongQueues())), Workers: make([]gen.Worker, 0, len(l.Workers))}
	for _, w := range l.Workers {
		body := gen.Worker{
			Name: w.Name, Node: nz(w.Node), Pool: nz(w.Pool), State: w.State, BytesPerSecond: w.BytesPerSecond, Downloads: w.Downloads,
			Queues: []gen.WorkerQueueSlots{},
		}
		for _, name := range config.LongQueues() {
			m, claims := w.Max[name]
			if !claims {
				continue
			}
			busy[name] += w.Busy[name]
			body.Queues = append(body.Queues, gen.WorkerQueueSlots{
				Queue: gen.WorkerQueueSlotsQueue(name), Maximum: m, Slots: slotsInForce(chosen, name, m), Busy: w.Busy[name],
			})
		}
		out.Workers = append(out.Workers, body)
	}
	for _, name := range config.LongQueues() {
		out.Queues = append(out.Queues, gen.WorkerQueue{
			Queue: gen.WorkerQueueQueue(name), Maximum: most[name], Slots: slotsInForce(chosen, name, most[name]), Busy: busy[name],
			Waiting: l.Waiting[name],
		})
	}
	return out
}

// GetWorkerLoad implements GET /api/v1/system/workers (R-OPS-003).
func (s *Server) GetWorkerLoad(w http.ResponseWriter, r *http.Request) {
	store, err := s.systemState()
	var load jobs.Load
	var chosen map[string]int
	if err == nil {
		load, err = s.workerLoad(r.Context())
	}
	if err == nil {
		chosen, err = store.WorkerSlots(r.Context())
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getWorkerLoad"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, r, http.StatusOK, workerLoadBody(load, chosen))
}

// workerSlotsBody is gen.WorkerSlots with the queues as a map: the body of PUT /api/v1/system/workers/slots and its answer.
type workerSlotsBody struct {
	Slots *map[string]int `json:"slots"`
}

// PutWorkerSlots implements PUT /api/v1/system/workers/slots (R-ARCH-016); settings:write was decided by the shared step.
func (s *Server) PutWorkerSlots(w http.ResponseWriter, r *http.Request) {
	store, err := s.systemState()
	var in workerSlotsBody
	if err == nil {
		err = DecodeJSON(w, r, &in, s.bodyLimit())
	}
	if err == nil && in.Slots == nil {
		err = errs.E(errs.Invalid, errs.CodeValidation, "The request is invalid.",
			errs.WithFields(errs.FieldError{Pointer: "/slots", Code: "required", Detail: "The number of slots by queue is required; {} runs every maximum."}))
	}
	var load jobs.Load
	if err == nil {
		load, err = s.workerLoad(r.Context())
	}
	var out map[string]int
	if err == nil {
		out, err = store.SetWorkerSlots(r.Context(), s.sysCaller(r), *in.Slots, load.Maxima())
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.putWorkerSlots"))
		return
	}
	writeJSON(w, r, http.StatusOK, workerSlotsBody{Slots: &out})
}
