// Package ciworkflows holds the checks of the CI files under .github that are not covered by actionlint: every OS package is
// installed through .github/scripts/apt-install.sh, whose bounds keep a package index that does not answer from hanging a job
// (Test and Release 44384406557: the gating job chart waited 19 minutes on the Ubuntu archive and the release was skipped),
// and the steps of the jobs that gate Semantic Release that download something carry a step timeout. The tests run the
// script with its commands stubbed, without root and without the network. docs/developer/releasing.md#os-packages-in-the-jobs
// describes the rules. The decision of .github/actions/select-leg (which leg of "HA and Performance (nightly)" runs, and whether a
// scheduled run defers to a full run of the last hours) runs the same way, with curl stubbed:
// docs/developer/releasing.md#a-scheduled-run-after-a-full-run.
//
// What does not change between runs comes from a cache (F-156, F-158; docs/developer/releasing.md#what-the-jobs-fetch-and-what-is-cached):
// every job that builds Go restores the complete module cache and downloads what is missing in a bounded step before it builds,
// the Go tools come from .github/actions/go-tool, the client images of the acceptance suites come from
// .github/actions/client-images in every leg whose sets start client pods (read from deploy/dev/e2e.sh), and the kind legs load the
// Quader image of their run. A set-up step restores no cache, and a step that only restores one has a bound and cannot fail its job
// (Q-ARCH-72460): the npm cache comes from .github/actions/npm-cache in a step of its own. The scripts behind them, client-images.sh and go-mod-download.sh, run here with go and docker stubbed.
//
// The integration packages run in the shards of the job integration (Q-ARCH-544, Q-ARCH-565): the Makefile is asked for the packages
// of every shard of the matrix, each package runs in exactly one, no shard is empty, a letter past the matrix is refused, and the
// coverage evidence requires the report of every shard (docs/developer/build-and-test.md).
//
// Two reports the coverage evidence would otherwise miss reach it (docs/developer/coverage.md#report-formats): the web job's Go tests on
// the built UI in the artifact test-web, which the evidence job requires, and each leg of the nightly's platform matrix as one test of
// tools/step-report.sh, under a name tools/fetch-e2e-reports.sh carries; the script runs here.
//
// A failed kind leg collects its cluster state with deploy/dev/cluster-state.sh alone, so the namespaces it reads are named in
// the scripts and never in a copy of a workflow step (docs/developer/releasing.md).
//
// The release image's build context keeps every committed file a stage of the Containerfile reads: .dockerignore is applied with
// Docker's own matcher to git ls-files (R-ARCH-003, docs/developer/releasing.md).
//
// Renovate waits until a version is seven days old before it proposes a Go module, a GitHub Action, the Go version or a pin of
// tools/versions.env that has a release date, and proposes the modules of Syft and Grype on the day of their release (ADR-130,
// docs/developer/releasing.md#the-waiting-time-of-renovates-updates).
//
// No file under .github calls the GitHub CLI, which the runners' image does not have; the API is called with curl
// (docs/developer/releasing.md, job vuln-perf).
package ciworkflows
