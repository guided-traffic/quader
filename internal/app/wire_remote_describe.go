package app

import (
	"context"
	"fmt"
	"io"

	"github.com/guided-traffic/quader/internal/blob"
	ansibledata "github.com/guided-traffic/quader/internal/formatdata/ansible"
	cargodata "github.com/guided-traffic/quader/internal/formatdata/cargo"
	composerdata "github.com/guided-traffic/quader/internal/formatdata/composer"
	conandata "github.com/guided-traffic/quader/internal/formatdata/conan"
	condadata "github.com/guided-traffic/quader/internal/formatdata/conda"
	crandata "github.com/guided-traffic/quader/internal/formatdata/cran"
	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	gomoddata "github.com/guided-traffic/quader/internal/formatdata/go"
	helmdata "github.com/guided-traffic/quader/internal/formatdata/helm"
	hexdata "github.com/guided-traffic/quader/internal/formatdata/hex"
	mavendata "github.com/guided-traffic/quader/internal/formatdata/maven"
	npmdata "github.com/guided-traffic/quader/internal/formatdata/npm"
	nugetdata "github.com/guided-traffic/quader/internal/formatdata/nuget"
	ocidata "github.com/guided-traffic/quader/internal/formatdata/oci"
	pubdata "github.com/guided-traffic/quader/internal/formatdata/pub"
	pypidata "github.com/guided-traffic/quader/internal/formatdata/pypi"
	rpmdata "github.com/guided-traffic/quader/internal/formatdata/rpm"
	rubygemsdata "github.com/guided-traffic/quader/internal/formatdata/rubygems"
	terraformdata "github.com/guided-traffic/quader/internal/formatdata/terraform"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/formats"
	ansibleformat "github.com/guided-traffic/quader/internal/formats/ansible"
	cargoformat "github.com/guided-traffic/quader/internal/formats/cargo"
	composerformat "github.com/guided-traffic/quader/internal/formats/composer"
	conanformat "github.com/guided-traffic/quader/internal/formats/conan"
	condaformat "github.com/guided-traffic/quader/internal/formats/conda"
	cranformat "github.com/guided-traffic/quader/internal/formats/cran"
	debformat "github.com/guided-traffic/quader/internal/formats/deb"
	gomodformat "github.com/guided-traffic/quader/internal/formats/go"
	helmformat "github.com/guided-traffic/quader/internal/formats/helm"
	hexformat "github.com/guided-traffic/quader/internal/formats/hex"
	mavenformat "github.com/guided-traffic/quader/internal/formats/maven"
	npmformat "github.com/guided-traffic/quader/internal/formats/npm"
	nugetformat "github.com/guided-traffic/quader/internal/formats/nuget"
	ociformat "github.com/guided-traffic/quader/internal/formats/oci"
	pubformat "github.com/guided-traffic/quader/internal/formats/pub"
	pypiformat "github.com/guided-traffic/quader/internal/formats/pypi"
	rpmformat "github.com/guided-traffic/quader/internal/formats/rpm"
	rubygemsformat "github.com/guided-traffic/quader/internal/formats/rubygems"
	terraformformat "github.com/guided-traffic/quader/internal/formats/terraform"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/remotedescribe"
	"github.com/guided-traffic/quader/internal/packages/reread"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
)

// The jobs that describe what a remote repository cached (npm R-NPM-050, Debian R-DEB-037, RPM R-RPM-026, the deprecation of a NuGet version
// R-NUGET-036) and what an OCI repository stored (R-OCI-040):
// their kinds are registered with the format jobs (registerFormatJobs), with handlers that find the data port's handler built here on a
// replica that claims jobs.

// startRemoteDescribe builds the handlers of npm-remote-describe, nuget-remote-describe, deb-remote-describe, rpm-remote-describe,
// deb-contents, conda-link-scripts and oci-describe over the data ports, and the task describe, which it queues when a remote holds a cached
// version or file without its row (R-NPM-050, R-DEB-037, R-RPM-026), a Debian repository a package file whose data archive the current reader
// has not read (R-DEB-039), a Conda repository a package file with a link script whose text is not read (R-CONDA-11570), an OCI
// repository a stored manifest with a stored configuration or chart content layer not read (R-OCI-040, R-OCI-042), or an Ansible Galaxy
// repository a version whose
// documentation or changelog an older generator made or never read (R-ANS-044, R-ANS-053; the job is ansible-reindex), or a NuGet
// symbol package that waits for its indexing without a job (R-NUGET-021, Q-NUGET-181), or a remote Terraform provider's documentation
// set in part (R-TF-024, Q-TF-116), or a remote a file marked unread that this release has not read (Q-STOR-8750): what a job that ended
// after its attempts, a restore or a raised reader left undescribed is described without a change at the upstream.
func (a *App) startRemoteDescribe(ctx context.Context, in infra, ports map[formats.ID]any) error {
	npm, ok := ports[npmformat.ID].(*npmdata.Store)
	if !ok {
		return fmt.Errorf("formats: the npm data port is not the PostgreSQL store")
	}
	deb, ok := ports[debformat.ID].(*debdata.Store)
	if !ok {
		return fmt.Errorf("formats: the Debian data port is not the PostgreSQL store")
	}
	rpm, ok := ports[rpmformat.ID].(*rpmdata.Store)
	if !ok {
		return fmt.Errorf("formats: the RPM data port is not the PostgreSQL store")
	}
	oci, ok := ports[ociformat.ID].(*ocidata.Store)
	if !ok {
		return fmt.Errorf("formats: the OCI data port is not the PostgreSQL store")
	}
	ansible, ok := ports[ansibleformat.ID].(*ansibledata.Store)
	if !ok {
		return fmt.Errorf("formats: the Ansible Galaxy data port is not the PostgreSQL store")
	}
	nuget, ok := ports[nugetformat.ID].(*nugetdata.Store)
	if !ok {
		return fmt.Errorf("formats: the NuGet data port is not the PostgreSQL store")
	}
	terraform, ok := ports[terraformformat.ID].(*terraformdata.Store)
	if !ok {
		return fmt.Errorf("formats: the Terraform data port is not the PostgreSQL store")
	}
	conda, ok := ports[condaformat.ID].(*condadata.Store)
	if !ok {
		return fmt.Errorf("formats: the Conda data port is not the PostgreSQL store")
	}
	a.nugetDescribe.set(nugetdata.DescribeHandler(nugetBackground{a}, func(ctx context.Context, up discover.Upstream, repoID int64, id string) error {
		return nugetformat.DescribeCached(ctx, up, nuget, repoID, id)
	}))
	// Both jobs read a stored tarball with the publish limits of this replica (R-NPM-035, R-NPM-050): the reindex of a local npm repository
	// writes what a publish would, the description marks what a publish would refuse. The reindex signals the
	// packages it raised as the NuGet reindex does.
	tarballs := npmformat.StoredTarballs(a.cfg.NPM.Publish)
	a.npmDescribe.set(npmdata.DescribeHandler(npm, tarballs))
	a.npmReindex.set(npmdata.ReindexHandler(npm, tarballs, npmdata.Raised(nugetRaised(in.signals))))
	a.debDescribe.set(debdata.DescribeHandler(deb))
	a.rpmDescribe.set(rpmdata.DescribeHandler(rpm))
	a.debContents.set(debdata.ContentsHandler(deb))
	a.condaScripts.set(condadata.LinkScriptsHandler(conda))
	a.ociDescribe.set(ocidata.DescribeHandler(oci))
	registry, err := a.ociRegistry()
	if err != nil {
		return err
	}
	entries := []remotedescribe.Format{
		{Kind: npmdata.DescribeJobKind, Port: npm},
		{Kind: debdata.DescribeJobKind, Port: deb},
		{Kind: rpmdata.DescribeJobKind, Port: rpm},
		// The data archives of Debian package files a local or a remote repository holds without a row of the current reader: a job
		// that ended after its attempts, or a raised ContentsReader (R-DEB-039, Q-DEB-144).
		{Kind: debdata.ContentsJobKind, Port: debdata.ContentsPort{S: deb}},
		// The link scripts of Conda package files whose texts are not read: a job that ended after its attempts, or a restore
		// (R-CONDA-11570).
		{Kind: condadata.LinkScriptsJobKind, Port: condadata.LinkScriptsPort{S: conda}},
		// The manifests of local and remote OCI repositories whose stored configuration is not read: a job that ended after its
		// attempts (R-OCI-040, Q-OCI-271).
		{Kind: ocidata.DescribeJobKind, Port: oci},
		// The local and remote Ansible Galaxy repositories whose documentation or changelogs an older generator made, or whose cached
		// archives' changelogs were never read: the job is the repository's reindex (R-ANS-044, R-ANS-053, Q-ANS-99).
		{Kind: ansibledata.ReindexJobKind, Port: ansibledata.ReindexPort{S: ansible}},
		// Who depends on what (R-API-086): the rows of package_dependencies of every version a restore left without them (the table is
		// derived and not exported) or an extractor of an older Reader read, from the formats' stored rows. It queues no job and has no
		// kind: it writes in the run, a batch per transaction.
		{Port: dependents.Fill{DB: in.db, Sources: dependencySources(registry)}},
		// The runtimes versions declare (R-VULN-038): the rows of package_runtimes of every version a restore left without them or an
		// extractor of an older Reader read, from the formats' stored rows, as the dependencies above.
		{Port: runtimes.Fill{DB: in.db, Sources: runtimeSources()}},
		// The NuGet symbol packages that wait for their indexing without a job: their job failed after its attempts (R-NUGET-021,
		// Q-NUGET-181).
		{Kind: nugetdata.IndexJobKind, Port: nugetdata.SymbolIndexPort{S: nuget}},
		// The documentation sets of remote Terraform providers left in part: their fetch ended after its attempts (R-TF-024,
		// Q-TF-116). The job reads the upstream's documentation host, at most five take-ups without progress.
		{Kind: terraformdata.ProviderDocsJobKind, Port: terraformdata.ResumePort{S: terraform}},
	}
	task, err := remotedescribe.New(remotedescribe.Options{DB: in.db, Jobs: in.queue, Formats: append(entries, rereadEntries(in, formats.List())...)})
	if err != nil {
		return err
	}
	a.remoteDescribe.set(task)
	queued, err := task.EnqueueIfNeeded(ctx)
	if err != nil {
		return fmt.Errorf("formats: queueing %s: %w", remotedescribe.TaskName, err)
	}
	if queued {
		a.log.Info("queued the description of what remotes cached without it", "task", remotedescribe.TaskName)
	}
	return nil
}

// rereadEntries are the task's entries for the files a remote stored and its format's reader refused, one per format whose fills mark them
// (formats.Descriptor.MarksUnread, storage.md Q-STOR-8750): the job remote-reread reads a file again once this release, or the limits
// this replica reads with, have not. npm's tarballs are the npm entry's.
func rereadEntries(in infra, fs []formats.Format) []remotedescribe.Format {
	var out []remotedescribe.Format
	for _, f := range fs {
		d := f.Descriptor()
		if !d.MarksUnread {
			continue
		}
		out = append(out, remotedescribe.Format{Kind: reread.JobKind, Rereads: string(d.ID), Port: reread.Port{
			DB: in.db, Jobs: in.queue, Format: string(d.ID), Prefix: d.PropertyPrefix, Reader: formathost.RereadReader(buildVersion(), f),
		}})
	}
	return out
}

// registerRemoteDescribeTask registers the kind and the task describe: once a day by default, maintenance.tasks.describe
// overrides it, and an operator runs it through the tasks API (R-OPS-019).
func (a *App) registerRemoteDescribeTask(r *jobs.Registry) {
	r.RegisterKind(remotedescribe.TaskName, remotedescribe.KindSpec(a.remoteDescribe.handler("the task describe",
		func(ctx context.Context, t *remotedescribe.Task, run *jobs.Run) error { return t.Run(ctx, run) })))
	spec := jobs.TaskSpec{Schedule: remotedescribe.Schedule}
	if t, ok := a.cfg.Maintenance.Tasks[remotedescribe.TaskName]; ok && t.Schedule != "" {
		spec.Schedule, spec.Disabled = t.Schedule, !t.Enabled
	}
	r.RegisterTask(remotedescribe.TaskName, spec)
}

// nugetBackground gives the job nuget-remote-describe the upstream of a remote repository for one run (Host.BackgroundUpstream,
// Q-REPO-272), from the mirror host's builder.
type nugetBackground struct{ a *App }

var _ nugetdata.Background = nugetBackground{}

// Upstream implements [nugetdata.Background].
func (b nugetBackground) Upstream(ctx context.Context, repoID int64, jobID string) (discover.Upstream, error) {
	return debBackground(b).Upstream(ctx, repoID, jobID)
}

// runLate runs a handler that was built after the registry was frozen.
func runLate(ctx context.Context, h jobs.Handler, run *jobs.Run) error { return h(ctx, run) }

// npmBlobs is the blob reader of the npm data port: the stored document and the cached tarball a job reads, and the dist-tags a screen
// reads from the stored document, whole and verified against the digest (R-NPM-050).
func npmBlobs(s *blob.Store) npmdata.BlobReader {
	if s == nil {
		return nil
	}
	return npmBlobReader{s}
}

// pypiBlobs is the blob reader of the PyPI data port: a stored core metadata or source distribution a version's page reads its README
// from, whole and verified against the digest (formats/pypi.md R-PYPI-021).
func pypiBlobs(s *blob.Store) pypidata.BlobReader {
	if s == nil {
		return nil
	}
	return npmBlobReader{s}
}

// chartBlobs is the blob reader of the Helm data port: the provenance file a copy brings, verified against the digest
// (formats/helm.md R-HELM-023, Q-HELM-900).
func chartBlobs(s *blob.Store) helmdata.BlobOpener {
	if s == nil {
		return nil
	}
	return npmBlobReader{s}
}

// condaBlobs is the blob reader of the Conda data port: a remote's stored index the shadowing check reads, verified against the digest
// (formats/conda.md R-CONDA-016).
func condaBlobs(s *blob.Store) condadata.BlobReader {
	if s == nil {
		return nil
	}
	return npmBlobReader{s}
}

// cranBlobs is the blob reader of the CRAN data port: a remote's stored package lists the shadowing check reads, verified against the
// digest (formats/cran.md R-CRAN-019).
func cranBlobs(s *blob.Store) crandata.BlobReader {
	if s == nil {
		return nil
	}
	return npmBlobReader{s}
}

type npmBlobReader struct{ s *blob.Store }

// debBlobs is the blob reader of the Debian data port: the control archive of a stored package file (R-DEB-037) and its data archive
// (R-DEB-039), with ranged reads; the data archive's reader asks for 4 MiB at a time.
func debBlobs(s *blob.Store) debdata.BlobRanges {
	if s == nil {
		return nil
	}
	return blobRanges{s}
}

func (b npmBlobReader) Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error) {
	return b.s.Open(ctx, blob.Digest(sha256), size, blob.OpenOptions{})
}

// dependencySources are the readers of the task describe's entry for the table package_dependencies (R-API-086), one per format whose
// versions name dependencies: exactly the formats that declare formats.DependencyRanges, which
// TestR_API_086_EveryFormatWithDependenciesHasItsRangeAndItsSource holds.
// runtimeSources are the extractors of the runtimes a format's versions declare in the table of internal/packages/runtimes, by format.
func runtimeSources() map[string]runtimes.Source {
	return map[string]runtimes.Source{
		string(npmformat.ID): npmdata.RuntimeSource, string(nugetformat.ID): nugetdata.RuntimeSource,
		string(ansibleformat.ID): ansibledata.RuntimeSource, string(pypiformat.ID): pypidata.RuntimeSource,
		string(helmformat.ID): helmdata.RuntimeSource, string(mavenformat.ID): mavendata.RuntimeSource,
		string(terraformformat.ID): terraformdata.RuntimeSource, string(condaformat.ID): condadata.RuntimeSource,
		string(rubygemsformat.ID): rubygemsdata.RuntimeSource,
		string(composerformat.ID): composerdata.RuntimeSource,
	}
}

// dependencySources are the readers of the dependencies of every format that names them (Q-API-490); registry reads the address of an OCI
// chart's dependency (Q-OCI-13060).
func dependencySources(registry ocidata.Registry) map[string]dependents.Source {
	return map[string]dependents.Source{
		string(npmformat.ID): npmdata.DependencySource, string(nugetformat.ID): nugetdata.DependencySource,
		string(debformat.ID): debdata.DependencySource, string(ansibleformat.ID): ansibledata.DependencySource,
		string(pypiformat.ID): pypidata.DependencySource, string(helmformat.ID): helmdata.DependencySource,
		string(gomodformat.ID): gomoddata.DependencySource, string(mavenformat.ID): mavendata.DependencySource,
		string(cargoformat.ID): cargodata.DependencySource, string(condaformat.ID): condadata.DependencySource,
		string(rubygemsformat.ID): rubygemsdata.DependencySource,
		string(composerformat.ID): composerdata.DependencySource,
		string(pubformat.ID):      pubdata.DependencySource,
		string(conanformat.ID):    conandata.DependencySource,
		string(cranformat.ID):     crandata.DependencySource,
		string(hexformat.ID):      hexdata.DependencySource,
		string(ociformat.ID):      ocidata.DependencySource(registry),
	}
}
