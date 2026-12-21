package v1

import (
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/jobs"
)

// R-OPS-003, Q-HA-583: the answer names every long queue with the chosen number, at most the maximum of each worker, and adds the busy
// slots up; a queue no worker runs has the maximum 0. Unit tier, milliseconds, no data.
func TestR_OPS_003_TheLoadOfTheWorkers(t *testing.T) {
	load := jobs.Load{
		Workers: []jobs.WorkerLoad{
			{Name: "quader-worker-a", Node: "node-1", State: "ready", Max: map[string]int{"downloads": 4, "mirror": 2}, Busy: map[string]int{"downloads": 3}, BytesPerSecond: 1000, Downloads: 3},
			{Name: "quader-worker-big-b", Pool: "big", State: "ready", Max: map[string]int{"downloads": 2, "index": 2}, Busy: map[string]int{"downloads": 1, "index": 1}},
		},
		Waiting: map[string]int64{"downloads": 12},
	}
	got, err := json.Marshal(workerLoadBody(load, map[string]int{"downloads": 3, "index": 1}))
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"queues":[` +
		`{"busy":4,"maximum":4,"queue":"downloads","slots":3,"waiting":12},` +
		`{"busy":0,"maximum":2,"queue":"mirror","slots":2,"waiting":0},` +
		`{"busy":1,"maximum":2,"queue":"index","slots":1,"waiting":0},` +
		`{"busy":0,"maximum":0,"queue":"contents","slots":0,"waiting":0}],"workers":[` +
		`{"bytesPerSecond":1000,"downloads":3,"name":"quader-worker-a","node":"node-1","pool":null,"queues":[` +
		`{"busy":3,"maximum":4,"queue":"downloads","slots":3},{"busy":0,"maximum":2,"queue":"mirror","slots":2}],"state":"ready"},` +
		`{"bytesPerSecond":0,"downloads":0,"name":"quader-worker-big-b","node":null,"pool":"big","queues":[` +
		`{"busy":1,"maximum":2,"queue":"downloads","slots":2},{"busy":1,"maximum":2,"queue":"index","slots":1}],"state":"ready"}]}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
