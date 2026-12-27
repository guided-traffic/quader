package config

// Maintenance schedules the maintenance tasks (R-OPS-019, R-STOR-025). The
// task names are map keys, so the whole map is one key: in the environment it
// is JSON (QUADER_MAINTENANCE_TASKS). The default names only tasks that a
// replica registers; a replica refuses a key that names any other at its start,
// except a task the specification names ahead of its registration
// (Q-OPS-418, checkTaskNames and tasksNotBuilt of package app).
type Maintenance struct {
	Tasks map[string]MaintenanceTask `yaml:"tasks" default:"{\"gc\":{\"enabled\":true,\"schedule\":\"*/30 * * * *\"},\"gc-full\":{\"enabled\":true,\"schedule\":\"0 2 * * 0\"},\"orphan-sweep\":{\"enabled\":true,\"schedule\":\"0 5 * * 6\"},\"scrub\":{\"enabled\":true,\"schedule\":\"7 * * * *\"},\"storage-reconcile\":{\"enabled\":true,\"schedule\":\"* * * * *\"},\"storage-summary\":{\"enabled\":true,\"schedule\":\"17 * * * *\"},\"backup-check\":{\"enabled\":true,\"schedule\":\"40 5 * * *\"},\"vuln-sync-osv\":{\"enabled\":true,\"schedule\":\"*/15 * * * *\"},\"vuln-sync-osv-full\":{\"enabled\":true,\"schedule\":\"17 3 * * 0\"},\"vuln-sync-kev\":{\"enabled\":true,\"schedule\":\"41 */6 * * *\"},\"vuln-sync-eol\":{\"enabled\":true,\"schedule\":\"29 */6 * * *\"},\"vuln-sync-epss\":{\"enabled\":true,\"schedule\":\"37 */6 * * *\"},\"vuln-findings-retention\":{\"enabled\":true,\"schedule\":\"50 3 * * *\"},\"vuln-image-scan\":{\"enabled\":true,\"schedule\":\"*/5 * * * *\"},\"vuln-sync-trivy-db\":{\"enabled\":true,\"schedule\":\"23 */6 * * *\"},\"vuln-sync-grype-db\":{\"enabled\":true,\"schedule\":\"53 */6 * * *\"},\"vuln-dismissal-expiry\":{\"enabled\":true,\"schedule\":\"13 * * * *\"},\"oci-sweep\":{\"enabled\":true,\"schedule\":\"0 * * * *\"},\"maven-sweep\":{\"enabled\":true,\"schedule\":\"30 * * * *\"},\"ollama-sweep\":{\"enabled\":true,\"schedule\":\"45 * * * *\"},\"conan-sweep\":{\"enabled\":true,\"schedule\":\"35 3 * * *\"},\"limits-cleanup\":{\"enabled\":true,\"schedule\":\"25 3 * * *\"},\"remote-downloads-dispatch\":{\"enabled\":true,\"schedule\":\"* * * * *\"},\"remote-examination-cleanup\":{\"enabled\":true,\"schedule\":\"0 4 * * *\"},\"cleanup-dispatch\":{\"enabled\":true,\"schedule\":\"* * * * *\"},\"quota-watch\":{\"enabled\":true,\"schedule\":\"* * * * *\"},\"sidecar-sweep\":{\"enabled\":true,\"schedule\":\"*/10 * * * *\"}}"`
}

// MaintenanceTask is the schedule of one task.
type MaintenanceTask struct {
	Enabled  bool   `yaml:"enabled"`
	Schedule string `yaml:"schedule"` // five-field cron, UTC
}

// Validate checks that every task has a five-field schedule. The full schedule
// grammar is checked by the scheduler of the jobs package when it registers
// the task.
func (m *Maintenance) Validate(r *Report) {
	for name, t := range m.Tasks {
		if t.Enabled && len(splitFields(t.Schedule)) != 5 {
			r.Add("tasks", "task %q: schedule %q must have five cron fields", name, t.Schedule)
		}
	}
}

func splitFields(s string) []string {
	var out []string
	field := false
	start := 0
	for i := 0; i <= len(s); i++ {
		sep := i == len(s) || s[i] == ' ' || s[i] == '\t'
		switch {
		case !sep && !field:
			field, start = true, i
		case sep && field:
			field = false
			out = append(out, s[start:i])
		}
	}
	return out
}
