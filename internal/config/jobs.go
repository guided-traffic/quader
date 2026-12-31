package config

import (
	"slices"
	"strings"
	"time"
)

// Jobs configures the queue, workers and leases (R-ARCH-016, R-ARCH-017). Only
// `worker` replicas claim jobs; `web` replicas enqueue them.
type Jobs struct {
	Workers           JobsWorkers   `yaml:"workers" doc:"Concurrent jobs per replica and queue. Of the long queues downloads, mirror, index and contents it is the maximum: an instance administrator chooses from 1 to it at run time (R-ARCH-016). The chart sets those four from worker.slots."`
	Queues            []string      `yaml:"queues" default:"[]" doc:"Queues this worker claims; empty: every queue. Mutually exclusive with exclude_queues. As an environment variable the list is written as JSON, for example QUADER_JOBS_QUEUES='[\"index\"]'."`
	ExcludeQueues     []string      `yaml:"exclude_queues" default:"[]" doc:"Queues this worker does not claim; empty: none. Mutually exclusive with queues. As an environment variable the list is written as JSON, for example QUADER_JOBS_EXCLUDE_QUEUES='[\"index\",\"mirror\"]'."`
	PollInterval      time.Duration `yaml:"poll_interval" default:"2s" validate:"min=100ms"`
	LeaseDuration     time.Duration `yaml:"lease_duration" default:"60s" validate:"min=1s"`
	HeartbeatInterval time.Duration `yaml:"heartbeat_interval" default:"15s" validate:"min=1s"`
	ScheduleTick      time.Duration `yaml:"schedule_tick" default:"10s" validate:"min=1s"`
	Retention         time.Duration `yaml:"retention" default:"720h" validate:"min=1h" doc:"How long finished jobs are kept."`
}

// JobsWorkers is the number of concurrent jobs per queue.
type JobsWorkers struct {
	Default     int `yaml:"default" default:"4" validate:"min=0"`
	Maintenance int `yaml:"maintenance" default:"1" validate:"min=0"`
	Index       int `yaml:"index" default:"2" validate:"min=0"`
	Delivery    int `yaml:"delivery" default:"8" validate:"min=0" doc:"Webhook deliveries (P1)."`
	Mirror      int `yaml:"mirror" default:"2" validate:"min=0" doc:"The passes of mirrored remote repositories and their dispatch (R-REPO-053)."`
	Vuln        int `yaml:"vuln" default:"1" validate:"min=0" doc:"The advisory sync (R-VULN-004, R-VULN-008)."`
	Malware     int `yaml:"malware" default:"1" validate:"min=0" doc:"The malware scanning's job and its database task (malware-scanning.md R-MAL-004, R-MAL-010): one job at a time in the installation, the scan controller, keeps its calls in flight to the malware scanner replicas (malware.controller.max_in_flight at most), so one slot is enough."`
	Signatures  int `yaml:"signatures" default:"1" validate:"min=0" doc:"The jobs of the signatures on artifacts, signature-verify and signature-trust, and the task signature-trust-root (signatures.md R-SIG-011, R-SIG-012, R-SIG-017): a queue of its own, so neither the malware scanning nor the advisory sync waits behind a backlog of signatures; one job keeps signatures.concurrency checks in flight, so one slot is enough."`
	Signing     int `yaml:"signing" default:"1" validate:"min=0" doc:"The job signing and its task (signatures.md R-SIG-049): a queue of its own, so that a signature of a publish never waits behind the verification of signatures; one job keeps signing.concurrency operations in flight, so one slot is enough."`
	Downloads   int `yaml:"downloads" default:"4" validate:"min=0" doc:"The runs of the download queues of remote repositories, the job remote-download (remote-curation.md R-CUR-011): a queue of its own, so that downloads ahead of a client never wait behind the default queue's work; each run takes one of its repository's background slots (R-REPO-055)."`
	Contents    int `yaml:"contents" default:"4" validate:"min=0" doc:"The reads of a stored package's contents, the jobs deb-contents (formats/debian.md R-DEB-039) and conda-link-scripts (formats/conda.md R-CONDA-11570; architecture.md Q-ARCH-1079): a queue of its own, so that many large uploads delay only other contents reads, never the default queue's work."`
	Dispatch    int `yaml:"dispatch" default:"1" validate:"min=0" doc:"The tasks that queue the work of other queues every minute, mirror-dispatch, remote-downloads-dispatch, cleanup-dispatch, deb-index-refresh and rpm-index-refresh (architecture.md Q-ARCH-1106): a queue of its own, so that an hours-long task of the queue maintenance (the orphan sweep, gc-full, a scrub) never holds back the mirror passes, the download queues, the cleanup runs and the Debian index builds they start; each run takes seconds, so one slot is enough."`
	Journal     int `yaml:"journal" default:"1" validate:"min=0" doc:"The shipper of the revocation journal, the job revocation-journal-ship (ha-and-helm.md R-HA-054, Q-HA-544): a queue of its own, so that an access removal reaches object storage within backup.revocation_journal.ship_interval and never waits behind an hours-long task of the queue maintenance (the orphan sweep, gc-full, a scrub) or behind the dispatchers; two runs never overlap, so one slot is enough."`
}

// Validate checks the cross-field rules of the section.
func (j *Jobs) Validate(r *Report) {
	if j.LeaseDuration < 3*j.HeartbeatInterval {
		r.Add("lease_duration", "must be at least 3 times heartbeat_interval (is %s, heartbeat_interval is %s)", j.LeaseDuration, j.HeartbeatInterval)
	}
	j.validateQueues(r)
}

// validateQueues checks jobs.queues and jobs.exclude_queues (R-ARCH-016, Q-ARCH-296): every name is a queue of the
// release, the two lists are not both set, and the process is left with at least one queue.
func (j *Jobs) validateQueues(r *Report) {
	known := j.Workers.Queues()
	for _, key := range []struct {
		name  string
		names []string
	}{{"queues", j.Queues}, {"exclude_queues", j.ExcludeQueues}} {
		for _, n := range key.names {
			if !slices.Contains(known, n) {
				r.Add(key.name, "names the queue %q, which does not exist (the queues are %s)", n, strings.Join(known, ", "))
			}
		}
	}
	if len(j.Queues) > 0 && len(j.ExcludeQueues) > 0 {
		r.Add("exclude_queues", "must be empty while queues is set: a process claims the listed queues or all but the excluded ones, not both")
		return
	}
	if len(j.Queues) == 0 && len(j.ExcludeQueues) > 0 && len(j.ClaimedQueues()) == 0 {
		r.Add("exclude_queues", "excludes every queue (%s), so this process would claim nothing", strings.Join(known, ", "))
	}
}

// ClaimedQueues returns the queues this process claims, in the stable order of [JobsWorkers.Queues]: the listed ones
// (jobs.queues), else every queue but the excluded ones (jobs.exclude_queues), else every queue. A name that is not a
// queue is ignored here; [Jobs.Validate] refuses it at start-up.
func (j *Jobs) ClaimedQueues() []string {
	var out []string
	for _, n := range j.Workers.Queues() {
		switch {
		case len(j.Queues) > 0:
			if slices.Contains(j.Queues, n) {
				out = append(out, n)
			}
		case !slices.Contains(j.ExcludeQueues, n):
			out = append(out, n)
		}
	}
	return out
}

// Claims reports whether this process claims the queue.
func (j *Jobs) Claims(queue string) bool { return slices.Contains(j.ClaimedQueues(), queue) }

// Queues are the queue names the worker slots are configured for, in a stable
// order. A kind registered in another queue is a programming error that the
// jobs package reports at start-up.
func (w JobsWorkers) Queues() []string {
	return []string{"default", "maintenance", "index", "delivery", "mirror", "vuln", "malware", "signatures", "signing", "downloads", "contents", "dispatch", "journal"}
}

// LongQueues are the queues whose runs take minutes to hours (R-ARCH-016, Q-HA-583): the downloads ahead of a client and the index
// step of a Debian remote (downloads), the mirror passes (mirror), the parses and builds of indexes (index) and the reads of a stored
// package's contents (contents). [JobsWorkers.Count] is the most jobs of one a worker runs; an instance administrator chooses at run
// time how many of those it uses (sysstate.WorkerSlots). Every other queue runs its count.
func LongQueues() []string { return []string{"downloads", "mirror", "index", "contents"} }

// LongSlots returns the most slots this process runs of each long queue it claims: what the replica's registry row carries
// (R-OPS-003). A queue it does not claim, or has no slot for, is left out.
func (j *Jobs) LongSlots() map[string]int {
	out := map[string]int{}
	for _, name := range LongQueues() {
		if n, _ := j.Workers.Count(name); n > 0 && j.Claims(name) {
			out[name] = n
		}
	}
	return out
}

// Count returns the concurrent jobs of a queue and whether the queue exists.
func (w JobsWorkers) Count(queue string) (int, bool) {
	switch queue {
	case "default":
		return w.Default, true
	case "maintenance":
		return w.Maintenance, true
	case "index":
		return w.Index, true
	case "delivery":
		return w.Delivery, true
	case "mirror":
		return w.Mirror, true
	case "vuln":
		return w.Vuln, true
	case "malware":
		return w.Malware, true
	case "signatures":
		return w.Signatures, true
	case "signing":
		return w.Signing, true
	case "downloads":
		return w.Downloads, true
	case "contents":
		return w.Contents, true
	case "dispatch":
		return w.Dispatch, true
	case "journal":
		return w.Journal, true
	}
	return 0, false
}
