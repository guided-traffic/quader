// Package indexjob is the frame every format's index job shares (repositories-and-proxy.md R-REPO-081, Q-REPO-657): the job's key,
// arguments and registration, the reindex that upgrades a waiting build (frame.go); the raise of the units' change sequences in a
// change's pre-commit step and the build it enqueues (raise.go); the states of a unit, the wait for a published number and the build's
// snapshot (units.go); the units withheld after a restore's replay (hold.go) and those whose build a restore found outstanding
// (pending.go); the way of a build's large files through the store's spool (spool.go) and the wait for room in it (room.go); and the
// publication of a unit's generated files through the item store's port with the outcome and the delay it is counted by (publish.go).
//
// What stays the format's: its job kind, its unit rows (Debian's deb_suites, apk's apk_index_dirs) and the statements on them, the
// rendering and the signing. The rules that need no database (the time of an index, the retention, the outcomes, the wait list) are
// the leaf internal/formats/indexbuild.
package indexjob
