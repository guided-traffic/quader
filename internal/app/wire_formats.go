package app

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"sync"
	"sync/atomic"

	"github.com/guided-traffic/quader/internal/api/dispatch"
	"github.com/guided-traffic/quader/internal/api/edge"
	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	ansibledata "github.com/guided-traffic/quader/internal/formatdata/ansible"
	apkdata "github.com/guided-traffic/quader/internal/formatdata/apk"
	cargodata "github.com/guided-traffic/quader/internal/formatdata/cargo"
	clamavdata "github.com/guided-traffic/quader/internal/formatdata/clamav"
	composerdata "github.com/guided-traffic/quader/internal/formatdata/composer"
	conandata "github.com/guided-traffic/quader/internal/formatdata/conan"
	condadata "github.com/guided-traffic/quader/internal/formatdata/conda"
	crandata "github.com/guided-traffic/quader/internal/formatdata/cran"
	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	gomoddata "github.com/guided-traffic/quader/internal/formatdata/go"
	helmdata "github.com/guided-traffic/quader/internal/formatdata/helm"
	hexdata "github.com/guided-traffic/quader/internal/formatdata/hex"
	hfdata "github.com/guided-traffic/quader/internal/formatdata/huggingface"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formatdata/layersweep"
	mavendata "github.com/guided-traffic/quader/internal/formatdata/maven"
	"github.com/guided-traffic/quader/internal/formatdata/npm"
	nugetdata "github.com/guided-traffic/quader/internal/formatdata/nuget"
	ocidata "github.com/guided-traffic/quader/internal/formatdata/oci"
	ollamadata "github.com/guided-traffic/quader/internal/formatdata/ollama"
	pubdata "github.com/guided-traffic/quader/internal/formatdata/pub"
	pypidata "github.com/guided-traffic/quader/internal/formatdata/pypi"
	rpmdata "github.com/guided-traffic/quader/internal/formatdata/rpm"
	rubygemsdata "github.com/guided-traffic/quader/internal/formatdata/rubygems"
	terraformdata "github.com/guided-traffic/quader/internal/formatdata/terraform"
	vsxdata "github.com/guided-traffic/quader/internal/formatdata/vsx"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/formats"
	ansibleformat "github.com/guided-traffic/quader/internal/formats/ansible"
	apkformat "github.com/guided-traffic/quader/internal/formats/apk"
	cargoformat "github.com/guided-traffic/quader/internal/formats/cargo"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	clamavformat "github.com/guided-traffic/quader/internal/formats/clamav"
	composerformat "github.com/guided-traffic/quader/internal/formats/composer"
	conanformat "github.com/guided-traffic/quader/internal/formats/conan"
	condaformat "github.com/guided-traffic/quader/internal/formats/conda"
	cranformat "github.com/guided-traffic/quader/internal/formats/cran"
	debformat "github.com/guided-traffic/quader/internal/formats/deb"
	gomodformat "github.com/guided-traffic/quader/internal/formats/go"
	helmformat "github.com/guided-traffic/quader/internal/formats/helm"
	hexformat "github.com/guided-traffic/quader/internal/formats/hex"
	hfformat "github.com/guided-traffic/quader/internal/formats/huggingface"
	mavenformat "github.com/guided-traffic/quader/internal/formats/maven"
	npmformat "github.com/guided-traffic/quader/internal/formats/npm"
	nugetformat "github.com/guided-traffic/quader/internal/formats/nuget"
	ociformat "github.com/guided-traffic/quader/internal/formats/oci"
	ollamaformat "github.com/guided-traffic/quader/internal/formats/ollama"
	pubformat "github.com/guided-traffic/quader/internal/formats/pub"
	pypiformat "github.com/guided-traffic/quader/internal/formats/pypi"
	rpmformat "github.com/guided-traffic/quader/internal/formats/rpm"
	rubygemsformat "github.com/guided-traffic/quader/internal/formats/rubygems"
	terraformformat "github.com/guided-traffic/quader/internal/formats/terraform"
	vsxformat "github.com/guided-traffic/quader/internal/formats/vsx"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/packages/reread"
	"github.com/guided-traffic/quader/internal/repokeys"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/secrets"
	sigfetch "github.com/guided-traffic/quader/internal/signatures/fetch"
	sigstore "github.com/guided-traffic/quader/internal/signatures/store"
)

// The areas of the format plug-in contract (R-ARCH-008 to R-ARCH-010): the storage
// hooks of the item store, the Host the formats reach the core through, the data
// ports of the formats, the files seam of the generic layer and the dispatcher that
// serves /api/<format>/.
const (
	// AreaFormats is the shared dependencies, the data ports, the storage hooks and
	// the files seam. The item store takes the hooks, so it comes before the files
	// area, and a worker has it too: its `items-delete` job runs the hooks of the
	// files it deletes.
	AreaFormats Area = "formats"
	// AreaFormatHost is the Host and the dispatcher, built once the item store and
	// the decision point exist, and only on a replica that serves clients.
	AreaFormatHost Area = "formathost"
)

// wireFormatPorts binds the data ports of the formats and builds the view adapters over them. It
// comes before the exposure area: the rule service takes the adapters as its source of stored
// versions (R-EP-016, Q-EP-67, Q-ARCH-253), so it needs no setter afterwards.
func (a *App) wireFormatPorts(ctx context.Context, in infra) (formatPortsArea, error) {
	if err := requireInputs(AreaFormatPorts, given("database", in.db), given("audit recorder", in.rec)); err != nil {
		return formatPortsArea{}, err
	}
	ocis, err := a.ociRegistry()
	if err != nil {
		return formatPortsArea{}, err
	}
	ports, keys, err := formatPorts(in.db, in.rec, in.blobs, in.queue, in.ring, formatConfigs{
		Deb: a.cfg.Deb, OCI: a.cfg.OCI, Apk: a.cfg.Apk, RPM: a.cfg.RPM, NPM: a.cfg.NPM.Publish, NuGet: a.cfg.NuGet, Registry: ocis, Offline: a.offlineForMaintenance(in),
		Raised: packageRaised(in.signals),
	}, a.signaturePorts(), a.log, in.caches)
	if err != nil {
		return formatPortsArea{}, err
	}
	if err := bindProcessHooks(ports, keys); err != nil {
		return formatPortsArea{}, err
	}
	// A copy out of a PyPI remote renews the remote's project page and fetches the core metadata of a wheel it has not stored through
	// the remote's upstream (formats/pypi.md Q-PYPI-61, Q-PYPI-62).
	if st, ok := ports[pypiformat.ID].(*pypidata.Store); ok {
		st.BindBackground(pypiBackground{a})
	}
	// The indexes of a Debian remote are read by its job, by a mirror's pass and by a person's read of one: the counter is the store's.
	if st, ok := ports[debformat.ID].(*debdata.Store); ok {
		indexes := a.tele.metrics.NewCounterVec("quader_deb_remote_index_parses_total",
			"Package indexes of Debian remotes a parse took on by result: read, continued or superseded (R-DEB-033).", "result")
		st.CountIndexes(func(result string) { indexes.WithLabelValues(result).Inc() })
	}
	b, err := bindFormatPorts(formats.List(), ports)
	if err != nil {
		return formatPortsArea{}, err
	}
	if in.caches != nil {
		// The replica's one reading cache and its notes of the upstream catalogue: every host of the process is built over these bindings.
		readings, err := formathost.NewReadingCache(in.caches, int64(a.cfg.Cache.ReadingBytes))
		if err != nil {
			return formatPortsArea{}, err
		}
		b.KeepReadings(readings)
		folders, err := formathost.NewFolderNotes(in.caches)
		if err != nil {
			return formatPortsArea{}, err
		}
		b.KeepFolderNotes(folders)
	}
	a.registerNuGetSymbolLag(ports)
	a.bindNuGetNuspec(in, ports)
	a.bindCondaBuilds(in, ports)
	a.bindRubyGemsBuilds(in, ports)
	if a.sub.JobLoops {
		if err := a.startRemoteCacheCleanup(in); err != nil {
			return formatPortsArea{}, err
		}
		if err := a.startOCISweep(in, ports); err != nil {
			return formatPortsArea{}, err
		}
		if err := a.startOllamaSweep(in, ports); err != nil {
			return formatPortsArea{}, err
		}
		if err := a.startMavenSweep(in, ports); err != nil {
			return formatPortsArea{}, err
		}
		if err := a.startConanSweep(in, ports); err != nil {
			return formatPortsArea{}, err
		}
		if err := a.startDebRemote(ports); err != nil {
			return formatPortsArea{}, err
		}
		a.startDebIndexer(ports)
		a.startApkIndexer(ports)
		a.startRPMIndexer(ports)
		if err := a.startAnsibleReindex(in, ports); err != nil {
			return formatPortsArea{}, err
		}
		if err := a.startTerraformReindex(ports); err != nil {
			return formatPortsArea{}, err
		}
		if err := a.startRemoteDescribe(ctx, in, ports); err != nil {
			return formatPortsArea{}, err
		}
		a.startNuGetSymbols(in, ports)
		a.startHelmRemote(ports)
		a.startCranRemote(ports)
		a.startCondaIndex(ports)
		a.startRubyGemsIndex(ports)
		a.startSignatureFetch(in)
	}
	ociStore, _ := ports[ociformat.ID].(*ocidata.Store)
	ollamaStore, _ := ports[ollamaformat.ID].(*ollamadata.Store)
	return formatPortsArea{
		bindings: b, views: formathost.NewViewAdapters(formats.List(), b), scripts: formathost.NewPackageScripts(formats.List(), b, in.db),
		oci: ociStore, ollama: ollamaStore, keys: keys,
	}, nil
}

// startTerraformReindex builds the handlers of the jobs terraform-reindex, terraform-resign and terraform-provider-docs
// (formats/terraform.md R-TF-011, R-TF-021, R-TF-024) on a replica that claims jobs; the kinds are registered earlier, with handlers that
// find these when a run starts. The documentation fetch reaches a remote's upstream as the Debian jobs do (debBackground).
func (a *App) startTerraformReindex(ports map[formats.ID]any) error {
	st, ok := ports[terraformformat.ID].(*terraformdata.Store)
	if !ok {
		return fmt.Errorf("formats: the Terraform data port is not the PostgreSQL store")
	}
	a.terraformReindex.set(terraformdata.ReindexHandler(st))
	a.terraformResign.set(terraformdata.ResignHandler(st))
	a.terraformDocs.set(terraformdata.ProviderDocsHandler(st, debBackground{a}))
	return nil
}

// startOCISweep builds the sweeper of the job oci-sweep (R-OCI-019) on a replica that claims jobs. It removes through the item
// store, which the files area builds later, so it asks for it when a run starts.
func (a *App) startOCISweep(in infra, ports map[formats.ID]any) error {
	st, ok := ports[ociformat.ID].(*ocidata.Store)
	if !ok {
		return fmt.Errorf("formats: the OCI data port is not the PostgreSQL store")
	}
	removed := a.tele.metrics.NewCounterVec("quader_oci_sweep_blobs_removed_total", "Blob items removed by oci-sweep.").WithLabelValues()
	manifests := a.tele.metrics.NewCounterVec("quader_oci_sweep_manifests_removed_total",
		"Manifests no tag reached for the untagged-manifest retention, removed by oci-sweep with their cascade.").WithLabelValues()
	sw, err := ocidata.NewSweeper(ocidata.SweepOptions{
		Store: st, DB: in.db, Grace: a.cfg.OCI.UnreferencedBlobGrace, Log: a.log.With("component", "oci-sweep"),
		Retention:        st.UntaggedRetention,
		Record:           a.RecordStored(in.db),
		ManifestsRemoved: func(n int) { manifests.Add(float64(n)) },
		Items: func() layersweep.Remover {
			if s, ok := a.itemStore.get(); ok {
				return s
			}
			return nil
		},
		Removed: func(n int) { removed.Add(float64(n)) },
	})
	if err != nil {
		return err
	}
	a.ociSweep.set(sw)
	return nil
}

// RecordStored writes the row of a stored manifest again that lost it (formats/oci.md Q-OCI-362): the format reads the bytes with the
// parser of a push. The hooks and the item store are built after the sweeps, so they are asked for when a run needs them.
func (a *App) RecordStored(db meta.Runner) layersweep.Record {
	formatOf := map[string]formathost.RecordStored{
		string(ociformat.ID): ociformat.New().RecordStored, string(ollamaformat.ID): ollamaformat.New().RecordStored,
	}
	return func(ctx context.Context, repo items.RepoRef, path string) error {
		h, okHooks := a.formatHooks.get()
		store, okItems := a.itemStore.get()
		if !okHooks || !okItems {
			return errs.E(errs.Internal, errs.CodeInternal, "this replica has not wired the item store")
		}
		return h.RecordStored(ctx, db, store, formatOf[repo.Format], repo, path)
	}
}

// startOllamaSweep builds the sweeper of the task ollama-sweep (formats/ollama.md R-OLL-020, Q-OLL-80) on a replica that claims jobs. It
// removes through the item store, which the files area builds later, so it asks for it when a run starts.
func (a *App) startOllamaSweep(in infra, ports map[formats.ID]any) error {
	st, ok := ports[ollamaformat.ID].(*ollamadata.Store)
	if !ok {
		return fmt.Errorf("formats: the Ollama data port is not the PostgreSQL store")
	}
	removed := a.tele.metrics.NewCounterVec("quader_ollama_sweep_blobs_removed_total",
		"Files no manifest of their model name names, removed by ollama-sweep.").WithLabelValues()
	sw, err := ollamadata.NewSweeper(ollamadata.SweepOptions{
		Store: st, DB: in.db, Grace: a.cfg.OCI.UnreferencedBlobGrace, Log: a.log.With("component", "ollama-sweep"),
		Removed: func(n int) { removed.Add(float64(n)) }, Record: a.RecordStored(in.db),
		Items: func() layersweep.Remover {
			if s, ok := a.itemStore.get(); ok {
				return s
			}
			return nil
		},
	})
	if err != nil {
		return err
	}
	a.ollamaSweep.set(sw)
	return nil
}

// startMavenSweep builds the sweeper of the task maven-sweep (formats/maven.md R-MVN-009) on a replica that claims jobs. It removes
// through the item store, which the files area builds later, so it asks for it when a run starts.
func (a *App) startMavenSweep(in infra, ports map[formats.ID]any) error {
	st, ok := ports[mavenformat.ID].(*mavendata.Store)
	if !ok {
		return fmt.Errorf("formats: the Maven data port is not the PostgreSQL store")
	}
	removed := a.tele.metrics.NewCounterVec("quader_maven_sweep_builds_removed_total",
		"Superseded snapshot builds removed by maven-sweep with their files.").WithLabelValues()
	sw, err := mavendata.NewSweeper(mavendata.SweepOptions{
		Store: st, DB: in.db, Log: a.log.With("component", "maven-sweep"),
		Removed: func(n int) { removed.Add(float64(n)) },
		Items: func() mavendata.Remover {
			if s, ok := a.itemStore.get(); ok {
				return s
			}
			return nil
		},
	})
	if err != nil {
		return err
	}
	a.mavenSweep.set(sw)
	return nil
}

// startConanSweep builds the sweeper of the task conan-sweep (formats/conan.md R-CONAN-014) on a replica that claims jobs. It removes
// through the item store, which the files area builds later, so it asks for it when a run starts.
func (a *App) startConanSweep(in infra, ports map[formats.ID]any) error {
	st, ok := ports[conanformat.ID].(*conandata.Store)
	if !ok {
		return fmt.Errorf("formats: the Conan data port is not the PostgreSQL store")
	}
	removed := a.tele.metrics.NewCounterVec("quader_conan_sweep_uploads_removed_total",
		"Unfinished uploads moved to the trash can by conan-sweep.").WithLabelValues()
	sw, err := conandata.NewSweeper(conandata.SweepOptions{
		Store: st, DB: in.db, Log: a.log.With("component", "conan-sweep"),
		Removed: func(n int) { removed.Add(float64(n)) },
		Items: func() conandata.Remover {
			if s, ok := a.itemStore.get(); ok {
				return s
			}
			return nil
		},
	})
	if err != nil {
		return err
	}
	a.conanSweep.set(sw)
	return nil
}

// registerFormatJobs registers the kinds of the format data ports that the composition root
// binds. Their handlers find the replica's runner at run time; the start functions build it on a
// replica that claims jobs.
func (a *App) registerFormatJobs(r *jobs.Registry) {
	r.RegisterKind(ocidata.SweepJobKind, ocidata.SweepJobSpec(
		a.ociSweep.handler("OCI sweep", func(ctx context.Context, sw *ocidata.Sweeper, run *jobs.Run) error {
			return sw.Run(ctx, run)
		})))
	spec := jobs.TaskSpec{Schedule: ocidata.SweepSchedule, Mutating: true}
	if t, ok := a.cfg.Maintenance.Tasks[ocidata.SweepJobKind]; ok && t.Schedule != "" {
		spec.Schedule, spec.Disabled = t.Schedule, !t.Enabled
	}
	r.RegisterTask(ocidata.SweepJobKind, spec)
	r.RegisterKind(mavendata.SweepJobKind, mavendata.SweepJobSpec(
		a.mavenSweep.handler("Maven sweep", func(ctx context.Context, sw *mavendata.Sweeper, run *jobs.Run) error {
			return sw.Run(ctx, run)
		})))
	r.RegisterTask(mavendata.SweepJobKind, jobs.TaskSpec{Schedule: mavendata.SweepSchedule, Mutating: true})
	r.RegisterKind(ollamadata.SweepJobKind, ollamadata.SweepJobSpec(
		a.ollamaSweep.handler("Ollama sweep", func(ctx context.Context, sw *ollamadata.Sweeper, run *jobs.Run) error {
			return sw.Run(ctx, run)
		})))
	r.RegisterTask(ollamadata.SweepJobKind, jobs.TaskSpec{Schedule: ollamadata.SweepSchedule, Mutating: true})
	r.RegisterKind(conandata.SweepJobKind, conandata.SweepJobSpec(
		a.conanSweep.handler("Conan sweep", func(ctx context.Context, sw *conandata.Sweeper, run *jobs.Run) error {
			return sw.Run(ctx, run)
		})))
	r.RegisterTask(conandata.SweepJobKind, jobs.TaskSpec{Schedule: conandata.SweepSchedule, Mutating: true})
	debdata.RegisterJobs(r, a.debHandlers())
	apkdata.RegisterJobs(r, a.ApkIndexer)
	rpmdata.RegisterJobs(r, a.RPMIndexer)
	ansibledata.RegisterJobs(r, ansibledata.Handlers{Reindex: a.ansibleReindexHandler(), DocsFill: a.ansibleDocsFillHandler(), Describe: a.ansibleDescribe.handler("Ansible Galaxy remote describe", runLate), ImportTaskKeep: a.cfg.Ansible.ImportTaskKeep})
	terraformdata.RegisterJobs(r, a.terraformReindex.handler("Terraform reindex", runLate), a.terraformResign.handler("Terraform re-signing", runLate),
		a.terraformDocs.handler("Terraform provider documentation fetch", runLate))
	npm.RegisterJobs(r, a.npmDescribe.handler("npm remote describe", runLate))
	npm.RegisterReindexJob(r, a.npmReindex.handler("npm reindex", runLate))
	debdata.RegisterDescribeJob(r, a.debDescribe.handler("Debian remote describe", runLate))
	rpmdata.RegisterDescribeJob(r, a.rpmDescribe.handler("RPM remote describe", runLate))
	debdata.RegisterContentsJob(r, a.debContents.handler("the reading of a Debian data archive", runLate))
	ocidata.RegisterDescribeJob(r, a.ociDescribe.handler("OCI describe", runLate))
	nugetdata.RegisterDescribeJob(r, a.nugetDescribe.handler("NuGet remote describe", runLate))
	nugetdata.RegisterIndexJob(r, a.nugetSymbols.handler("NuGet symbol indexing", runLate))
	nugetdata.RegisterNuspecJob(r, a.nugetNuspec.handler("NuGet .nuspec extraction", runLate))
	nugetdata.RegisterReindexJob(r, a.nugetReindex.handler("NuGet reindex", runLate))
	helmdata.RegisterIndexFillJob(r, a.helmIndexFill.handler("Helm remote index fill", runLate))
	crandata.RegisterIndexFillJob(r, a.cranIndexFill.handler("CRAN remote index fill", runLate))
	r.Register(condadata.IndexKind, a.condaIndex.handler("Conda index build", runLate))
	r.Register(condadata.LinkScriptsKind, a.condaScripts.handler("the reading of a Conda package's link scripts", runLate))
	r.Register(rubygemsdata.IndexKind, a.rubygemsIndex.handler("RubyGems index build", runLate))
	r.Register(reread.Kind, a.remoteReread.handler("the second read of a remote's stored file", runLate))
	a.registerRemoteDescribeTask(r)
	a.registerDownloadJobs(r)
	a.registerCleanupJobs(r)
	a.registerQuotaJobs(r)
	sigfetch.RegisterKind(r, a.signatureFetchHandler())
}

// formatsArea is what the hooks and the seam are made of. The seam reads the Host
// when a request needs it (a.host); the Host does not exist on a worker, which
// serves no request.
type formatsArea struct {
	deps  formathost.Deps
	hooks items.Hooks
	seam  files.Formats
	// discoverer is the discovery of the job signature-verify (signatures.md R-SIG-011), nil while the signatures are off.
	discoverer *formathost.Discoverer
}

// formatHostArea is the Host and the dispatcher of a replica with a client
// listener.
type formatHostArea struct {
	host formats.Host
	disp *dispatch.Dispatcher
}

// formatPorts returns the data port of every format that declares a DataPort, by
// format ID. The composition root alone imports a format's data package
// (internal/formatdata/<id>; archtest, Q-ARCH-193): a format with side tables adds
// its constructor here, and a missing or wrong binding is a start-up error (typed
// wiring). The npm port records its events with the replica's audit recorder and
// the source of the request in the context.
// The NuGet search reads the scan of a row-level reader through one statement when its store
// offers it (Q-NUGET-74); the PostgreSQL store must, or the scan pages by offset again.
var _ nugetformat.Scanner = (*nugetdata.Store)(nil)

// The PostgreSQL store reads the embedded files of a version (R-NUGET-024); the route of the embedded files fails without it.
var _ nugetformat.EmbeddedReader = (*nugetdata.Store)(nil)

// The PostgreSQL store reads the symbol files of a key (R-NUGET-021); the symbol server fails without it.
var _ nugetformat.SymbolReader = (*nugetdata.Store)(nil)

// The PostgreSQL store implements the Debian data port the format declares (D-1): the format cannot be checked against the store from
// either package, because neither imports the other.
var _ debformat.Store = (*debdata.Store)(nil)

// The same for the OCI data port.
var _ ociformat.Store = (*ocidata.Store)(nil)

// The same for the Ansible Galaxy data port.
var _ ansibleformat.Store = (*ansibledata.Store)(nil)

// The same for the data port of ClamAV's definitions.
var _ clamavformat.Store = (*clamavdata.Store)(nil)

// The same for the Terraform data port.
var _ terraformformat.Store = (*terraformdata.Store)(nil)

// The same for the Hugging Face data port.
var _ hfformat.Store = (*hfdata.Store)(nil)

// The same for the Ollama data port.
var _ ollamaformat.Store = (*ollamadata.Store)(nil)

// The same for the PyPI data port.
var _ pypiformat.Store = (*pypidata.Store)(nil)

// The same for the Helm data port.
var _ helmformat.Store = (*helmdata.Store)(nil)

// The same for the Go data port.
var _ gomodformat.Store = (*gomoddata.Store)(nil)

// The same for the Maven data port.
var _ mavenformat.Store = (*mavendata.Store)(nil)

// The same for the apk data port.
var _ apkformat.Store = (*apkdata.Store)(nil)

// The same for the conda data port.
var _ condaformat.Store = (*condadata.Store)(nil)

// The same for the Cargo data port.
var _ cargoformat.Store = (*cargodata.Store)(nil)

// The same for the Composer data port.
var _ composerformat.Store = (*composerdata.Store)(nil)

// The same for the RubyGems data port.
var _ rubygemsformat.Store = (*rubygemsdata.Store)(nil)

// The same for the pub data port.
var _ pubformat.Store = (*pubdata.Store)(nil)

// The same for the Conan data port.
var _ conanformat.Store = (*conandata.Store)(nil)

// The same for the CRAN data port.
var _ cranformat.Store = (*crandata.Store)(nil)

// The same for the Hex data port.
var _ hexformat.Store = (*hexdata.Store)(nil)

// The same for the VS Code extension data port.
var _ vsxformat.Store = (*vsxdata.Store)(nil)

// The same for the RPM data port, the keys the key files serve and the generations an endpoint with exposure rules filters.
var (
	_ rpmformat.Store        = (*rpmdata.Store)(nil)
	_ rpmformat.KeyStore     = (*rpmdata.Store)(nil)
	_ rpmformat.ExposedStore = (*rpmdata.Store)(nil)
)

// formatConfigs are the sections of the configuration the data ports read.
type formatConfigs struct {
	Deb config.Deb
	OCI config.OCI
	Apk config.Apk
	RPM config.RPM
	// NPM are the publish limits, with which the job npm-remote-describe reads a cached tarball.
	NPM config.NPMPublish
	// NuGet holds the archive limits within which a stored package is opened.
	NuGet config.NuGet
	// Registry reads the host of a chart's dependency against the installation's endpoints (R-API-086); nil in a command that stores no
	// chart and in a restore, whose charts the task describe reads.
	Registry ocidata.Registry
	// Offline says that the installation asks no upstream now, as the remote engine reads it (offlineForMaintenance); nil in a command and in
	// a restore, which serve no client.
	Offline func() bool
	// Replay says that the ports serve a restore: what a storage hook takes out then is missing from indexes built before the backup.
	Replay bool
	// Raised attaches the signal of a package whose revision a data port raised (packageRaised); nil in a command, which signals nothing.
	Raised packages.Raised
}

// caches is the replica's registry, nil for a restore. It binds nothing of the process: a
// replica then makes the process's hooks follow the ports (bindProcessHooks), a restore's command what the replay reaches
// (BindReplayHooks).
func formatPorts(db meta.Runner, rec audit.Recorder, blobs *blob.Store, queue nugetdata.Jobs, ring *secrets.KeyRing, cfg formatConfigs, sig signaturePorts, log *slog.Logger, caches *cache.Registry) (map[formats.ID]any, *repokeys.Custody, error) {
	debCfg, ociCfg := cfg.Deb, cfg.OCI
	// The custody of the signing keys of every format that declares them (R-REPO-080); the formats' ports read the keys through it.
	custody, err := repokeys.New(repokeys.Options{
		DB: db, Ring: ring, Recorder: rec, Source: caller.SourceFrom,
		Actor: func(ctx context.Context) audit.Actor { return edge.ActorFrom(caller.PrincipalFrom(ctx)) },
	})
	if err != nil {
		return nil, nil, fmt.Errorf("formats: signing-key custody: %w", err)
	}
	// The background fetch of a remote's signatures (signatures.md R-SIG-026), queued by the OCI, the npm and the PyPI data ports.
	fetches := signatureFetchQueue(db, queue, sig.RefreshAfter, log)
	npmOpts := npm.Options{
		DB: db, Recorder: rec, Source: caller.SourceFrom, Blobs: npmBlobs(blobs),
		Unread: npmReader(cfg.NPM), Log: log.With("component", "formats"), Raised: cfg.Raised,
		Actor: func(ctx context.Context) audit.Actor { return edge.ActorFrom(caller.PrincipalFrom(ctx)) },
	}
	// The description of the versions a remote cached (R-NPM-050), queued by a fill; a restore fills nothing.
	if queue != nil {
		npmOpts.Jobs = queue
	}
	if fetches != nil {
		npmOpts.Signatures = fetches
	}
	// The keys a remote of npm or Terraform stores have its signatures checked again (signatures.md R-SIG-006).
	var rechecks npm.KeyRechecker
	if sig.Enabled {
		rechecks = sigstore.New(sig.storeOptions(db))
	}
	npmOpts.Rechecks = rechecks
	if sig.NPMSigning != nil {
		npmOpts.Signing = sig.NPMSigning
	}
	st, err := npm.New(npmOpts)
	if err != nil {
		return nil, nil, fmt.Errorf("formats: npm data port: %w", err)
	}
	nuget, err := nugetdata.New(nugetdata.Options{
		DB: db, Recorder: rec, Blobs: nugetBlobs(blobs), Limits: nugetformat.ArchiveLimits(cfg.NuGet), Jobs: queue,
		Source: caller.SourceFrom, Raised: cfg.Raised,
		Actor: func(ctx context.Context) audit.Actor { return edge.ActorFrom(caller.PrincipalFrom(ctx)) },
	})
	if err != nil {
		return nil, nil, fmt.Errorf("formats: nuget data port: %w", err)
	}
	ociOpts := ocidata.Options{
		DB: db, Recorder: rec, Source: caller.SourceFrom,
		Actor:                     func(ctx context.Context) audit.Actor { return edge.ActorFrom(caller.PrincipalFrom(ctx)) },
		DeclaredUntaggedRetention: ociCfg.UntaggedManifestRetention, Registry: cfg.Registry, Raised: cfg.Raised,
	}
	if fetches != nil {
		ociOpts.Signatures = fetches
	}
	if blobs != nil {
		// The job oci-describe reads a stored manifest's configuration and a chart's content layer (R-OCI-040, R-OCI-042), and the first
		// bytes of the layers a manifest waits for (R-SIG-063).
		ociOpts.Blobs = rubygemsBlobReader{blobs}
	}
	// The description of a stored manifest (R-OCI-040), queued by the commit of a config blob or a manifest; a restore stores nothing.
	if queue != nil {
		ociOpts.Jobs = queue
	}
	oci, err := ocidata.New(ociOpts)
	if err != nil {
		return nil, nil, fmt.Errorf("formats: oci data port: %w", err)
	}
	debOpts := debdata.Options{
		DB: db, Recorder: rec, Source: caller.SourceFrom, Keys: custody, IndexDelay: debCfg.IndexDelay, Log: log.With("component", "deb-mirror"),
		Blobs: debBlobs(blobs), Replay: cfg.Replay, Offline: cfg.Offline, Raised: cfg.Raised,
		Actor: func(ctx context.Context) audit.Actor { return edge.ActorFrom(caller.PrincipalFrom(ctx)) },
	}
	// The index build's queue: a replica's, the replay's (jobs.DeclaredQueue, Q-ARCH-1512), or the removal of cached files', which refuses.
	if jq, ok := queue.(debdata.Jobs); ok {
		debOpts.Jobs = jq
	}
	deb, err := debdata.New(debOpts)
	if err != nil {
		return nil, nil, fmt.Errorf("formats: deb data port: %w", err)
	}
	ansibleOpts := ansibledata.Options{
		DB: db, Recorder: rec, Source: caller.SourceFrom, Blobs: ansibleBlobs(blobs), Raised: cfg.Raised,
		Actor: func(ctx context.Context) audit.Actor { return edge.ActorFrom(caller.PrincipalFrom(ctx)) },
		// A signature a client posts for a version is recorded in the signature store (signatures.md R-SIG-031) with the bounds of the
		// configuration, and wakes the job signature-verify in the post's transaction (R-SIG-011).
		Signatures: sigstore.New(sig.storeOptions(db)),
	}
	// The reindex queue; the removal of cached files' refuses every enqueue, the replay's writes declared kinds only.
	if jq, ok := queue.(ansibledata.Jobs); ok {
		ansibleOpts.Jobs = jq
	}
	// A restore and a copy write the rows and documentation of their first versions in the request (formats/ansible.md Q-ANS-166).
	if blobs != nil {
		ansibleOpts.Archives = ansibleArchives{blobs: ansibleBlobs(blobs)}
	}
	ansible, err := ansibledata.New(ansibleOpts)
	if err != nil {
		return nil, nil, fmt.Errorf("formats: ansible data port: %w", err)
	}
	clamav, err := clamavdata.New(clamavdata.Options{DB: db})
	if err != nil {
		return nil, nil, fmt.Errorf("formats: clamav data port: %w", err)
	}
	// The signing keys of the local repositories are sealed with the key ring (formats/terraform.md R-TF-008); their creation and a
	// publish are recorded in the transaction of the change. The reindex reads a provider's stored manifest (R-TF-011) and a module's
	// README out of its stored archive (R-TF-022).
	tfOpts := terraformdata.Options{
		DB: db, Ring: ring, Recorder: rec, Source: caller.SourceFrom, Blobs: ansibleBlobs(blobs), Ranges: terraformRanges(blobs),
		Rechecks: rechecks,
		Actor:    func(ctx context.Context) audit.Actor { return edge.ActorFrom(caller.PrincipalFrom(ctx)) },
	}
	// The reindex queue; the removal of cached files' refuses every enqueue, the replay's writes declared kinds only.
	if jq, ok := queue.(terraformdata.Jobs); ok {
		tfOpts.Jobs = jq
	}
	terraform, err := terraformdata.New(tfOpts)
	if err != nil {
		return nil, nil, fmt.Errorf("formats: terraform data port: %w", err)
	}
	hf, err := hfdata.New(db, caches, ansibleBlobs(blobs))
	if err != nil {
		return nil, nil, fmt.Errorf("formats: huggingface data port: %w", err)
	}
	// A model's first create that shadows a remote member's model is recorded in its transaction (formats/huggingface.md R-HF-022).
	hf.Audited(hfdata.Audit{
		Recorder: rec, Source: caller.SourceFrom,
		Actor: func(ctx context.Context) audit.Actor { return edge.ActorFrom(caller.PrincipalFrom(ctx)) },
	})
	// A push of a tag is recorded as package.published in its transaction (formats/ollama.md R-OLL-009).
	// A remote's own key is sealed with the stored-secret key ring (formats/ollama.md R-OLL-011).
	ollama, err := ollamadata.New(ollamadata.Options{
		DB: db, Recorder: rec, Source: caller.SourceFrom, Ring: ring, Blobs: ansibleBlobs(blobs),
		Actor: func(ctx context.Context) audit.Actor { return edge.ActorFrom(caller.PrincipalFrom(ctx)) },
	})
	if err != nil {
		return nil, nil, fmt.Errorf("formats: ollama data port: %w", err)
	}
	// An upload is recorded as package.published in its transaction (formats/pypi.md R-PYPI-009); a version's page reads its README from
	// the stored core metadata (R-PYPI-021).
	pypiOpts := pypidata.Options{
		DB: db, Recorder: rec, Source: caller.SourceFrom, Blobs: pypiBlobs(blobs),
		Actor: func(ctx context.Context) audit.Actor { return edge.ActorFrom(caller.PrincipalFrom(ctx)) },
	}
	// A remote file's fill queues the fetch of its provenance (R-PYPI-029).
	if fetches != nil {
		pypiOpts.Signatures = fetches
	}
	pypi, err := pypidata.New(pypiOpts)
	if err != nil {
		return nil, nil, fmt.Errorf("formats: pypi data port: %w", err)
	}
	// An upload is recorded as package.published in its transaction (formats/helm.md R-HELM-009); a copy reads the provenance file it
	// brings (R-HELM-023); the shadowing check queues the fill of a remote's index (R-HELM-015).
	helm, err := helmdata.New(helmdata.Options{
		DB: db, Recorder: rec, Source: caller.SourceFrom, Blobs: chartBlobs(blobs), Jobs: queue,
		Actor: func(ctx context.Context) audit.Actor { return edge.ActorFrom(caller.PrincipalFrom(ctx)) },
	})
	if err != nil {
		return nil, nil, fmt.Errorf("formats: helm data port: %w", err)
	}
	// A publish is recorded as package.published in its transaction (formats/go.md R-GO-006).
	// The replica's cache keeps the checksum databases' tiles (R-GO-012).
	gomod, err := gomoddata.New(gomoddata.Options{
		DB: db, Recorder: rec, Source: caller.SourceFrom, Caches: caches,
		Actor: func(ctx context.Context) audit.Actor { return edge.ActorFrom(caller.PrincipalFrom(ctx)) },
	})
	if err != nil {
		return nil, nil, fmt.Errorf("formats: go data port: %w", err)
	}
	recorded, err := recordedPorts(db, rec, blobs, queue, sig, caches)
	if err != nil {
		return nil, nil, err
	}
	// An uploaded package is recorded as package.published in its transaction (formats/alpine.md R-APK-013); the keys of the custody sign
	// the indexes the job apk-index builds (R-APK-009, R-APK-010).
	apkOpts := apkdata.Options{
		DB: db, Recorder: rec, Source: caller.SourceFrom, Keys: custody, IndexDelay: cfg.Apk.IndexDelay, Replay: cfg.Replay,
		Actor: func(ctx context.Context) audit.Actor { return edge.ActorFrom(caller.PrincipalFrom(ctx)) },
	}
	// The index build's queue: a replica's, the replay's (jobs.DeclaredQueue, Q-ARCH-1512), or the removal of cached files', which refuses.
	if jq, ok := queue.(indexjob.Queue); ok {
		apkOpts.Jobs = jq
	}
	apk, err := apkdata.New(apkOpts)
	if err != nil {
		return nil, nil, fmt.Errorf("formats: apk data port: %w", err)
	}
	// An uploaded package file is recorded as package.published in its transaction (formats/conda.md R-CONDA-008); the shadowing check
	// reads a remote's stored indexes (R-CONDA-016).
	conda, err := condadata.New(condadata.Options{
		DB: db, Recorder: rec, Source: caller.SourceFrom, Blobs: condaBlobs(blobs), Ranges: condaRanges(blobs),
		Actor: func(ctx context.Context) audit.Actor { return edge.ActorFrom(caller.PrincipalFrom(ctx)) },
	})
	if err != nil {
		return nil, nil, fmt.Errorf("formats: conda data port: %w", err)
	}
	keyed, err := keyedPorts(db, rec, queue, blobs, custody, cfg.RPM, cfg.Replay)
	if err != nil {
		return nil, nil, err
	}
	ports := map[formats.ID]any{
		npmformat.ID: st, nugetformat.ID: nuget, ociformat.ID: oci, debformat.ID: deb, ansibleformat.ID: ansible, clamavformat.ID: clamav,
		terraformformat.ID: terraform, hfformat.ID: hf, ollamaformat.ID: ollama, pypiformat.ID: pypi, helmformat.ID: helm,
		gomodformat.ID: gomod, apkformat.ID: apk, condaformat.ID: conda,
	}
	maps.Copy(ports, recorded)
	maps.Copy(ports, keyed)
	return ports, custody, nil
}

// keyedPorts are the data ports that read the repository's signing keys from the custody: RPM's, and Hex's, whose primary key signs every
// registry resource the format renders (formats/hex.md R-HEX-006) and whose publish is recorded as package.published in its transaction
// (R-HEX-010).
func keyedPorts(db meta.Runner, rec audit.Recorder, queue nugetdata.Jobs, blobs *blob.Store, custody *repokeys.Custody, cfg config.RPM, replay bool) (map[formats.ID]any, error) {
	rpm, err := rpmPort(db, rec, queue, blobs, custody, cfg, replay)
	if err != nil {
		return nil, err
	}
	hex, err := hexdata.New(hexdata.Options{
		DB: db, Recorder: rec, Source: caller.SourceFrom, Keys: custody,
		Actor: func(ctx context.Context) audit.Actor { return edge.ActorFrom(caller.PrincipalFrom(ctx)) },
	})
	if err != nil {
		return nil, fmt.Errorf("formats: hex data port: %w", err)
	}
	return map[formats.ID]any{rpmformat.ID: rpm, hexformat.ID: hex}, nil
}

// recordedPorts are the data ports that need the database and the audit recorder, the blob store for what a remote stored, and the
// signature store's bounds and wake-ups for a key a remote stores.
func recordedPorts(db meta.Runner, rec audit.Recorder, blobs *blob.Store, queue nugetdata.Jobs, sig signaturePorts, caches *cache.Registry) (map[formats.ID]any, error) {
	actor := func(ctx context.Context) audit.Actor { return edge.ActorFrom(caller.PrincipalFrom(ctx)) }
	// A deployed file is recorded as package.published in its transaction (formats/maven.md R-MVN-006).
	maven, err := mavendata.New(mavendata.Options{DB: db, Recorder: rec, Source: caller.SourceFrom, Actor: actor})
	if err != nil {
		return nil, fmt.Errorf("formats: maven data port: %w", err)
	}
	// A publish and a yank are recorded as package.published and package.metadata_changed in their transactions (formats/cargo.md
	// R-CARGO-010, R-CARGO-012); a remote reads the index files it stores (R-CARGO-015).
	cargo, err := cargodata.New(cargodata.Options{DB: db, Recorder: rec, Source: caller.SourceFrom, Actor: actor, Blobs: cargoBlobs(blobs)})
	if err != nil {
		return nil, fmt.Errorf("formats: cargo data port: %w", err)
	}
	// An upload is recorded as package.published in its transaction (formats/composer.md R-COMPOSER-009); a remote reads the documents
	// it stored from the blob store (R-COMPOSER-014).
	composer, err := composerdata.New(composerdata.Options{
		DB: db, Recorder: rec, Source: caller.SourceFrom, Actor: actor, Blobs: composerBlobs(blobs),
	})
	if err != nil {
		return nil, fmt.Errorf("formats: composer data port: %w", err)
	}
	// A push and a yank are recorded as package.published and package.metadata_changed in their transactions (formats/rubygems.md
	// R-GEMS-009, R-GEMS-012); a remote reads the info files it stored from the blob store (R-GEMS-017).
	rubygems, err := rubygemsdata.New(rubygemsdata.Options{
		DB: db, Recorder: rec, Source: caller.SourceFrom, Actor: actor, Blobs: rubygemsBlobs(blobs),
	})
	if err != nil {
		return nil, fmt.Errorf("formats: rubygems data port: %w", err)
	}
	// A publish is recorded as package.published in its transaction (formats/pub.md R-PUB-009); a remote's archive fill reads the
	// listing it stores (R-PUB-015).
	pub, err := pubdata.New(pubdata.Options{DB: db, Recorder: rec, Source: caller.SourceFrom, Actor: actor, Blobs: pubBlobs(blobs)})
	if err != nil {
		return nil, fmt.Errorf("formats: pub data port: %w", err)
	}
	// The completion of a revision is recorded as package.published in its transaction (formats/conan.md R-CONAN-012); a remote reads its
	// upstream's documents and manifests (R-CONAN-018).
	conan, err := conandata.New(conandata.Options{DB: db, Recorder: rec, Source: caller.SourceFrom, Actor: actor, Blobs: conanBlobs(blobs)})
	if err != nil {
		return nil, fmt.Errorf("formats: conan data port: %w", err)
	}
	// An upload is recorded as package.published in its transaction (formats/cran.md R-CRAN-010); the shadowing check reads a remote's
	// stored source index and queues its fill where none is stored (R-CRAN-019).
	cranOpts := crandata.Options{DB: db, Recorder: rec, Source: caller.SourceFrom, Actor: actor, Blobs: cranBlobs(blobs)}
	if queue != nil {
		cranOpts.Jobs = queue
	}
	cran, err := crandata.New(cranOpts)
	if err != nil {
		return nil, fmt.Errorf("formats: cran data port: %w", err)
	}
	// A remote's fill of a .vsix reads the .sigzip and the key it stored (formats/vsx.md R-VSX-015); a key it stores later makes the
	// signatures that waited for it due again (Q-VSX-70). A publish is recorded as package.published in its transaction (R-VSX-028).
	vsx, err := vsxdata.New(vsxdata.Options{
		DB: db, Blobs: vsxBlobs(blobs), Ranges: vsxRanges(blobs), Signatures: sigstore.New(sig.storeOptions(db)), Recorder: rec,
		Source: caller.SourceFrom, Actor: actor, Caches: caches,
	})
	if err != nil {
		return nil, fmt.Errorf("formats: vsx data port: %w", err)
	}
	return map[formats.ID]any{
		mavenformat.ID: maven, cargoformat.ID: cargo, composerformat.ID: composer, rubygemsformat.ID: rubygems, pubformat.ID: pub,
		conanformat.ID: conan, cranformat.ID: cran, vsxformat.ID: vsx,
	}, nil
}

// bindFormatPorts binds the ports and checks them against the formats: a format that
// declares a DataPort without a binding, a binding that does not implement it and a
// binding for no format stop the start-up (Q-ARCH-193).
func bindFormatPorts(fs []formats.Format, ports map[formats.ID]any) (*formathost.Bindings, error) {
	b := formathost.NewBindings()
	for id, port := range ports {
		if err := b.Bind(id, port); err != nil {
			return nil, err
		}
	}
	if err := b.Check(fs); err != nil {
		return nil, err
	}
	return b, nil
}

// ownershipSeam binds the package-ownership rule of the decision point to the seam of
// the package writer: the check and the claim in the commit transaction of a write
// (R-AUTHZ-018, R-AUTHZ-015 re-check at commit).
type ownershipSeam struct{ o *authz.Ownership }

func (s ownershipSeam) EnforceTx(ctx context.Context, tx meta.Tx, chk formathost.OwnershipCheck) error {
	_, err := s.o.EnforceTx(ctx, tx, chk.Index, chk.Subject, chk.Coordinate, authz.OwnershipWrite(chk.Write))
	return err
}

func (s ownershipSeam) Precheck(ctx context.Context, chk formathost.OwnershipCheck) error {
	return s.o.PrecheckWrite(ctx, chk.Index, chk.Subject, chk.Coordinate, authz.OwnershipWrite(chk.Write))
}

// autoClaimSeam binds the routing's namespace auto claim (R-REPO-023) to the seam of
// the package writer, which hands the publish what it did.
type autoClaimSeam struct{ r *repository.Routing }

func (s autoClaimSeam) AutoClaimTx(ctx context.Context, tx meta.Tx, repo repository.Repository, name string, origin repository.NameOrigin, by repository.Caller, checked repository.ShadowBasis) (repository.AutoClaimResult, error) {
	return s.r.AutoClaim(ctx, tx, repo, name, origin, by, checked)
}

// hostBinder is a format that keeps settings and metrics per replica: the composition
// root gives it the Host it built, the configuration and the metrics registry of
// the replica (npm.Format.Bind).
type hostBinder interface {
	Bind(h formats.Host, cfg *config.Config, m *observability.Metrics)
}

// npmReader is what reads npm's cached tarballs on this replica: its release and the bounds of a publish's reader.
func npmReader(p config.NPMPublish) reread.Reader {
	return reread.NewReader(buildVersion(), []int64{int64(p.MaxTarballSize), int64(p.MaxUnpackedSize), int64(p.MaxTarEntries)})
}

// wireFormats builds the dependencies the hooks and the Host share, binds the data
// ports and checks them against the registry, and builds the storage hooks and the
// files seam. It also ends the registration of formats: from here the catalog the
// authorization and the repository model read is read-only (R-ARCH-010). Package
// ownership (R-AUTHZ-018) and the namespace auto claim (R-REPO-023) are bound to
// the seams of the package writer; a seam that is not bound makes the writer refuse
// the claim, so a publish is never let through unchecked (fail closed).
func (a *App) wireFormats(_ context.Context, in infra, fp formatPortsArea, vr virtualArea, ow ownershipArea, vz vulnArea, mw malwareArea, sg signaturesArea, repo repositoryArea) (formatsArea, error) {
	if err := requireInputs(AreaFormats, given("format data ports", fp.bindings)); err != nil {
		return formatsArea{}, err
	}
	catalog.Default().Freeze()
	d := formathost.Deps{Bindings: fp.bindings, Signals: in.signals, Audit: a.auditRecorder(), Log: a.log.With("component", "formathost"), Remover: func() formathost.ItemRemover {
		if s, ok := a.itemStore.get(); ok {
			return s
		}
		return nil
	}}
	if sg.store != nil {
		// The signature store: the hooks record what a commit or a remote's stored document carries and the origin of an upload
		// (signatures.md R-SIG-010, R-SIG-011), and wake the job signature-verify in the commit's transaction (wire_signatures.go).
		// While signatures.enabled is false nothing is recorded (R-SIG-040).
		d.Signatures = sg.store
	}
	if in.db != nil {
		// The receipt attestations (signatures.md R-SIG-053): a committed file of a format that attests something becomes work of the job
		// signing in the commit's transaction, and an older cosign signature tag places an image's attestation again (R-SIG-054).
		d.Attestations = attestationWork{a.attestHooks()}
	}
	// A nil pointer in an interface would not be nil: a seam is set only where its
	// component exists.
	if ow.service != nil {
		d.Ownership = ownershipSeam{ow.service}
	}
	if vr.routing != nil {
		d.AutoClaim = autoClaimSeam{vr.routing}
		d.Refusal = vr.routing
	}
	seam := formathost.NewFilesSeam(a.seamHost, d)
	hooks := formathost.NewHooks(d)
	a.formatHooks.set(hooks)
	out := formatsArea{deps: d, hooks: mw.hooks(vz.hooks(hooks)), seam: seam}
	if sg.store != nil {
		out.discoverer = &formathost.Discoverer{Deps: d, Items: sg.store, DB: in.db, Blobs: in.blobs}
	}
	if a.sub.JobLoops && in.blobs != nil {
		x := &formathost.Rereader{Deps: d, DB: in.db, Files: reread.Files{DB: in.db, Raised: packageRaised(in.signals)}, Blobs: in.blobs, Repos: repo.reader, Release: buildVersion()}
		a.remoteReread.set(x.Handle)
	}
	return out, nil
}

// The routing is the link's router of a virtual source: a drift of its method would silently turn every mount from a virtual repository into a
// session (formathost.SourceRouter).
var _ formathost.SourceRouter = (*repository.Routing)(nil)

// boundKeptIndexes tells the formats that hold a filtered index for its callers, Conda and RubyGems, how large a document the rendition cache
// of the budget keeps, so that they hold none the cache would drop (formats/conda.md Q-CONDA-78090, formats/rubygems.md Q-GEMS-28260).
func boundKeptIndexes(budget int64) {
	for _, id := range []formats.ID{condaformat.ID, rubygemsformat.ID} {
		if f, ok := formats.Lookup(string(id)); ok {
			if x, ok := f.(interface{ SetKeptIndex(largest int) }); ok {
				x.SetKeptIndex(int(formathost.LargestRendition(budget)))
			}
		}
	}
}

// wireFormatHost builds the Host and the dispatcher on the item store and the
// decision point.
func (a *App) wireFormatHost(_ context.Context, in infra, fm formatsArea, repo repositoryArea, ex exposureArea, fa filesArea, eng proxyEngineArea, ve virtualEngineArea, vz vulnArea, mw malwareArea, sg signaturesArea, dl downloadLinksArea) (formatHostArea, error) {
	if err := requireInputs(AreaFormatHost, given("item store", fa.items), given("decision point", fa.decider),
		given("repository reader", repo.reader), given("exposure ceiling", ex.ceiling), given("virtual engine", ve.engine),
		given("credential standing", fa.standing)); err != nil {
		return formatHostArea{}, err
	}
	pkgs, err := packages.NewStore(in.db)
	if err != nil {
		return formatHostArea{}, err
	}
	rend, err := formathost.NewRenditionCache(in.caches, int64(a.cfg.Cache.RenditionBytes))
	if err != nil {
		return formatHostArea{}, err
	}
	boundKeptIndexes(int64(a.cfg.Cache.RenditionBytes))
	// The virtual engine is the Host's Resolver (virtual resolution as a format meets it).
	resolver, err := formathost.NewResolver(ve.engine, a.readScoper(), nil, in.readSets)
	if err != nil {
		return formatHostArea{}, err
	}
	markup, err := a.hostMarkup()
	if err != nil {
		return formatHostArea{}, err
	}
	origins, err := a.endpointOrigins()
	if err != nil {
		return formatHostArea{}, err
	}
	hostOpts := formathost.Options{
		Markup: markup,
		// The addresses a client may have named this installation by (endpoints.md Q-EP-3280).
		Origins: origins,
		// npm login and logout through the format's identity routes (R-AUTH-034, R-AUTH-035, ADR-334, wire_clilogin.go).
		Logins: hostLogins{a},
		// The CI exchange of a client's trusted publishing, behind a format's own exchange route (formats/vsx.md Q-VSX-105).
		TrustedPublishing: hostTrustedPublishing{a},
		Runner:            in.db, Decider: fa.decider, Items: fa.items, Packages: pkgs, Deps: fm.deps, Renditions: rend, Engine: eng.remote(),
		// A renewal that outlives the screen's request charges what it reads to a ticket of its own (Q-REPO-625).
		Detach: a.memGuard.Flight,
		// A write's credential, authenticated again after its body (Q-AUTH-612).
		Credentials: fa.standing,
		Resolver:    resolver,
		Vuln:        vz.hostPorts(),
		Enforce:     vz.enforcer, Repos: repo.reader, Malware: mw.gate,
		// A download of a route whose clients check a digest may be answered with a signed link (storage.md R-STOR-070).
		Links:          dl.links,
		DownloadBuffer: int(a.cfg.Storage.Download.BufferSize), Log: a.log.With("component", "formats"),
		// A probe inserts the row of its version into the download queue (R-REPO-065, R-CUR-013).
		Downloads: probeDownloads{a}, ProbeMetrics: a.probeMetrics(),
		// The record of a client's refusal by the delivery rules (R-CUR-004, wire_delivery_rules.go).
		Refusals: a.deliveryRecorder(),
		// The storage quotas admit a client's upload before its body (storage.md R-STOR-029, wire_quota.go).
		Quota: a.quotaService(),
		// The checksum files a format's own route takes beside a file (storage.md R-STOR-010, formats/maven.md Q-MVN-29), kept as
		// /files/ keeps them.
		Sidecars: fa.items, SidecarTTL: a.cfg.Storage.Sidecars.PendingTTL,
	}
	// The download grants on the URLs of a route that declares them (R-EP-021, wire_grants.go), set only where the ring is.
	grants, err := a.downloadGrants()
	if err != nil {
		return formatHostArea{}, err
	}
	if grants != nil {
		hostOpts.Grants = grants
	}
	// The Xet access tokens of a Hugging Face client (R-HF-029, wire_xet.go), set only where the ring is.
	xet, err := a.xetTokens()
	if err != nil {
		return formatHostArea{}, err
	}
	if xet != nil {
		hostOpts.XetTokens = xet
	}
	// The upload grants on the URLs of a route that declares them (ADR-486, wire_grants.go), set only where the ring is.
	uploadGrants, err := a.uploadGrants()
	if err != nil {
		return formatHostArea{}, err
	}
	if uploadGrants != nil {
		hostOpts.UploadGrants = uploadGrants
	}
	// A nil pointer in an interface would not be nil: the session service is set only where it was built.
	if a.uploads != nil {
		hostOpts.Uploads = a.uploads
	}
	// The verdicts of the signatures a format asks before it serves one (R-SIG-028), set only where the signatures are on.
	if v := a.signatureVerdicts(); v != nil {
		hostOpts.Verdicts = v
	}
	// The gate per repository of the signatures (R-SIG-064), set only where the signatures are on.
	if sg.gate != nil {
		hostOpts.SignatureGate = sg.gate
	}
	// The check of an upload's attestations (R-SIG-081), set only where the signatures are on.
	if sg.upload != nil {
		hostOpts.Attestations = sg.upload
	}
	// The hand-over of a request to another repository's routes at /files/ (npm's external dependencies, R-NPM-034, ADR-525) is the
	// dispatcher's, which is built on the host below.
	var disp *dispatch.Dispatcher
	hostOpts.Files = func() formats.FileHandover {
		if disp == nil {
			return nil
		}
		return disp
	}
	host, err := formathost.New(hostOpts)
	if err != nil {
		return formatHostArea{}, err
	}
	// The gate asks the item's format what it judges of an item (R-SIG-063), through this host.
	sg.gate.SetClassifier(host.GateClassify)
	disp, err = dispatch.New(dispatch.Options{
		Host: host, Decider: fa.decider, Repos: repo.reader, Ceiling: ex.ceiling,
		Label:  func(ctx context.Context, name string) { observability.RequestInfoFrom(ctx).SetHandler(name) },
		Writes: in.sys,
	})
	if err != nil {
		return formatHostArea{}, err
	}
	var met *observability.Metrics
	if a.tele != nil {
		met = a.tele.metrics
	}
	for _, f := range formats.List() {
		if b, ok := f.(hostBinder); ok {
			b.Bind(host, a.cfg, met)
		}
	}
	a.host.set(host)
	return formatHostArea{host: host, disp: disp}, nil
}

// registerFormats mounts /api/<format>/ on a router for every format that has
// routes, with the format's error shape (R-ARCH-005, Q-ARCH-214). The shell profile
// has no Host and registers nothing: the prefixes then fall through to the 404 of
// the router, as the files routes answer 503 there.
func (a *App) registerFormats(r *httpserver.Router) error {
	disp := part[formatHostArea](a.parts).disp
	if disp == nil {
		return nil
	}
	disp.Register(r)
	return nil
}

// boundPaths are the bound paths the formats declare and the dispatcher mounts below /.well-known/ (R-EP-006, Q-EP-102): the
// host-root patterns the route-table check admits there; none on a replica without a format host.
func (a *App) boundPaths() []string {
	if disp := part[formatHostArea](a.parts).disp; disp != nil {
		return disp.BoundPaths()
	}
	return nil
}

// debHook holds the Debian repository hooks (R-DEB-020, R-DEB-025). The registry of hooks is process-wide and refuses a second
// registration, while a process may compose several replicas (the integration tests do): the hooks are registered once and follow the
// store of the replica composed last, which writes to the same database wherever the replicas share one. A new repository's first key
// is the custody's creation hook (wire_repokeys.go).
var debHook struct {
	once  sync.Once
	store atomic.Pointer[debdata.Store]
}

// bindDebHooks binds the hooks of the Debian data port to the repository service.
func bindDebHooks(s *debdata.Store) {
	debHook.store.Store(s)
	registerDebHooks()
}

// bindMigrationDebHooks is bindDebHooks for `quader migrate`, whose reconcile takes out the keys a Debian preset no longer carries
// (R-REPO-067, R-DEB-020): a data port over the session that queues the re-verification as a declared kind (jobs.DeclaredQueue), which
// the first worker finds by polling. A process that runs a replica keeps the replica's.
func bindMigrationDebHooks(db meta.Runner, rec audit.Recorder) error {
	if debHook.store.Load() == nil {
		s, err := debdata.New(debdata.Options{DB: db, Recorder: rec, Jobs: jobs.DeclaredQueue{}})
		if err != nil {
			return fmt.Errorf("formats: the Debian hooks of the migration: %w", err)
		}
		debHook.store.CompareAndSwap(nil, s)
	}
	registerDebHooks()
	return nil
}

// registerDebHooks registers the hooks, once per process.
func registerDebHooks() {
	debHook.once.Do(func() {
		// A change of deb.upstreamKeys that takes fingerprints out clears verified_by of the releases they verified and enqueues the
		// remote's job that verifies them again from the stored bytes (R-DEB-020, Q-DEB-42). The restore's replay runs it too.
		repository.RegisterKeysRemovedHook(string(debformat.ID), func(ctx context.Context, tx meta.Tx, repo repository.CreatedRepo, fingerprints []string) error {
			st := debHook.store.Load()
			if st == nil {
				return fmt.Errorf("formats: the Debian data port is not composed")
			}
			if _, err := st.ClearVerifiedBy(ctx, tx, repo.ID, fingerprints); err != nil {
				return err
			}
			return st.EnqueueBuild(ctx, tx, repo.ID, 0)
		})
		// A change of a member's claims enqueues the build of the virtual repositories that list it, a change of a global claim the
		// build of every virtual Debian repository (R-REPO-023, R-DEB-025).
		repository.RegisterClaimsChangedHook(string(debformat.ID), func(ctx context.Context, tx meta.Tx, repo repository.CreatedRepo, global bool) error {
			st := debHook.store.Load()
			if st == nil {
				return fmt.Errorf("formats: the Debian data port is not composed")
			}
			return st.EnqueueVirtualBuilds(ctx, tx, repo.ID, global)
		})
	})
}

// terraformHook is the Terraform creation hook (formats/terraform.md R-TF-008, Q-REPO-520), registered once like debHook and following
// the store of the replica composed last.
var terraformHook struct {
	once  sync.Once
	store atomic.Pointer[terraformdata.Store]
}

// bindTerraformCreateHook gives every new local Terraform repository its signing key in the transaction that creates it. A remote and a
// virtual repository hold none (R-TF-016, R-TF-020).
func bindTerraformCreateHook(s *terraformdata.Store) {
	terraformHook.store.Store(s)
	terraformHook.once.Do(func() {
		repository.RegisterCreateHook(string(terraformformat.ID), func(ctx context.Context, tx meta.Tx, repo repository.CreatedRepo, class string) error {
			if class != string(repository.Local) {
				return nil
			}
			st := terraformHook.store.Load()
			if st == nil {
				return fmt.Errorf("formats: the Terraform data port is not composed")
			}
			return st.CreateFirstKey(ctx, tx, repo.ID, repo.Name.String())
		})
	})
}

// ollamaHook is the Ollama creation hook (formats/ollama.md R-OLL-011, Q-OLL-10), registered once like debHook and following the store
// of the replica composed last.
var ollamaHook struct {
	once  sync.Once
	store atomic.Pointer[ollamadata.Store]
}

// bindOllamaCreateHook gives every new Ollama remote its own key in the transaction that creates it. A remote created by quader migrate
// (a preset of the project upstream), where no data port runs, gets it at its first use (Q-OLL-29). A local and a virtual repository
// hold none.
func bindOllamaCreateHook(s *ollamadata.Store) {
	ollamaHook.store.Store(s)
	ollamaHook.once.Do(func() {
		repository.RegisterCreateHook(string(ollamaformat.ID), func(ctx context.Context, tx meta.Tx, repo repository.CreatedRepo, class string) error {
			if class != string(repository.Remote) {
				return nil
			}
			st := ollamaHook.store.Load()
			if st == nil {
				return fmt.Errorf("formats: the Ollama data port is not composed")
			}
			return st.CreateRemoteKey(ctx, tx, repo.ID)
		})
	})
}

// ollamaKeyStore is the Ollama data port's read of a remote's key for the management API, nil on a replica without the port.
func (a *App) ollamaKeyStore() v1.OllamaRemoteKeyStore {
	fp := part[formatPortsArea](a.parts)
	if fp.bindings == nil {
		return nil
	}
	if s, ok := fp.bindings.Get(ollamaformat.ID).(v1.OllamaRemoteKeyStore); ok {
		return s
	}
	return nil
}

// terraformKeyStore is the Terraform data port's key read for the management API, nil on a replica without the port.
func (a *App) terraformKeyStore() v1.TerraformKeyStore {
	fp := part[formatPortsArea](a.parts)
	if fp.bindings == nil {
		return nil
	}
	if s, ok := fp.bindings.Get(terraformformat.ID).(v1.TerraformKeyStore); ok {
		return s
	}
	return nil
}

// terraformDocStore is the Terraform data port's read of a provider's documentation (R-TF-023), nil on a replica without the port.
func (a *App) terraformDocStore() v1.TerraformDocStore {
	fp := part[formatPortsArea](a.parts)
	if fp.bindings == nil {
		return nil
	}
	if s, ok := fp.bindings.Get(terraformformat.ID).(v1.TerraformDocStore); ok {
		return s
	}
	return nil
}

// signingKeyCustody is the custody of the repositories' signing keys for the management API (R-API-089), nil on a replica without the
// format ports.
func (a *App) signingKeyCustody() v1.SigningKeyCustody {
	c := part[formatPortsArea](a.parts).keys
	if c == nil {
		return nil // a nil *Custody in the interface would not be nil
	}
	return c
}

// debContentsStore is the Debian data port's reads of what the reader of a package file's data archive kept (R-DEB-039); nil on a
// replica without the ports.
func (a *App) debContentsStore() v1.DebContentsStore {
	fp := part[formatPortsArea](a.parts)
	if fp.bindings == nil {
		return nil
	}
	if s, ok := fp.bindings.Get(debformat.ID).(v1.DebContentsStore); ok {
		return s
	}
	return nil
}

// The formats that keep an index of their own beyond a local repository's say which repositories keep one (R-REPO-016, Q-REPO-681).
var (
	_ v1.OwnIndexer = (*debdata.Store)(nil)
	_ v1.OwnIndexer = (*condadata.Store)(nil)
	_ v1.OwnIndexer = (*rubygemsdata.Store)(nil)
	_ v1.OwnIndexer = (*rpmdata.Store)(nil)
)

// reindexers are the formats with a reindex, by format ID: every data port that implements v1.Reindexer (R-REPO-016). A replica
// without the ports offers none.
func (a *App) reindexers() map[string]v1.Reindexer {
	fp := part[formatPortsArea](a.parts)
	if fp.bindings == nil {
		return nil
	}
	out := map[string]v1.Reindexer{}
	for _, f := range formats.List() {
		if rx, ok := fp.bindings.Get(f.Descriptor().ID).(v1.Reindexer); ok {
			out[string(f.Descriptor().ID)] = rx
		}
	}
	return out
}

// ociSettingsAPI is the store of GET and PUT /api/v1/settings/oci: the OCI data port of this replica, nil (503) where the format ports
// are not wired.
func (a *App) ociSettingsAPI() v1.OCISettingsStore {
	st := part[formatPortsArea](a.parts).oci
	if st == nil {
		return nil // a nil *Store in the interface would not be nil
	}
	return st
}

// pypiBackground gives a copy out of a PyPI remote the upstream of the repository (Host.BackgroundUpstream, Q-REPO-272, formats/pypi.md
// Q-PYPI-62). It asks the mirror host's builder, which every role has, when a copy needs it.
type pypiBackground struct{ a *App }

var _ pypidata.Background = pypiBackground{}

// Upstream implements [pypidata.Background].
func (b pypiBackground) Upstream(ctx context.Context, repoID int64, jobID string) (discover.Upstream, error) {
	area := part[mirrorEngineArea](b.a.parts)
	if area.b == nil {
		return nil, fmt.Errorf("formats: this process has no remote engine for the background requests of a PyPI copy")
	}
	mh, err := area.b.get()
	if err != nil {
		return nil, err
	}
	return mh.Background(formathost.WithJobID(ctx, jobID), repoID)
}
