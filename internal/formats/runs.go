package formats

// Run is one kind of code of a package that runs on the machine that installs the version, or that builds a project with it
// (api-and-ui.md R-UI-221, Q-UI-1363): what a person who decides whether to install it has to know. A format says it with the details
// ([ViewData.Runs]) from what Quader holds of the version, never by running or reading a script; the page has one sentence per kind.
type Run struct {
	Kind RunKind
	// Names are the files, the scripts or the tools the kind is about, as the package writes them; nil for none. The page shows them as
	// text.
	Names []string
}

// RunKind is a kind of [Run], a word of the closed list [RunKinds]. A format has its own kinds: the sentence names what the format's
// client does.
type RunKind string

// The kinds of code a package version runs, by format.
const (
	// RunInstallScript: npm runs a script of the package when it is installed (R-NPM-007).
	RunInstallScript RunKind = "install-script"
	// RunBuildLogic: MSBuild imports the named files of a NuGet package into every build of a project that references it; RunAnalyzers:
	// the compiler loads the named assemblies; RunPowerShellScripts: Visual Studio runs the named scripts for a packages.config project
	// (R-NUGET-039); RunChocolateyScripts: the Chocolatey CLI runs the named scripts (R-NUGET-049).
	RunBuildLogic        RunKind = "build-logic"
	RunAnalyzers         RunKind = "analyzers"
	RunPowerShellScripts RunKind = "powershell-scripts"
	RunChocolateyScripts RunKind = "chocolatey-scripts"
	// RunMaintainerScripts: dpkg runs the named scripts of a Debian package as root (R-DEB-3980).
	RunMaintainerScripts RunKind = "maintainer-scripts"
	// RunScriptlets: rpm runs the named scriptlets and triggers of an RPM package as root (R-RPM-8530).
	RunScriptlets RunKind = "scriptlets"
	// RunInstallScripts: apk runs the named scripts of an Alpine or OpenWrt package as root (R-APK-11560).
	RunInstallScripts RunKind = "install-scripts"
	// RunLinkScripts: conda runs the named link scripts of a Conda package when it is installed into an environment or removed from one
	// (R-CONDA-11570).
	RunLinkScripts RunKind = "link-scripts"
	// RunSourceOnly: a PyPI release of a local repository has a source distribution and no wheel, so installing it builds it;
	// RunSourceFallback: it has both, or a remote holds its source distribution, so installing builds it where no wheel fits (R-PYPI-021).
	RunSourceOnly     RunKind = "source-only"
	RunSourceFallback RunKind = "source-fallback"
	// RunSourceInstall: R runs the R code of a CRAN source package when it installs it, and compiles its sources where the names have
	// [RunCompiledCode] (R-CRAN-024).
	RunSourceInstall RunKind = "source-install"
	// RunPlugin: a Composer plugin's code runs inside Composer in every project that allows it (R-COMPOSER-025).
	RunPlugin RunKind = "plugin"
	// RunBuildFile: a Hex package is compiled where it is used, by its build file with the named build tools (R-HEX-024).
	RunBuildFile RunKind = "build-file"
	// RunRecipe: the Conan client runs the recipe, a Python file (R-CONAN-026).
	RunRecipe RunKind = "recipe"
	// RunExtensions: installing a gem builds a native extension by the named files of its specification; RunExtensionsFallback: the version
	// has a gem that lists none, or a remote holds the version, whose upstream may have one, so installing builds it where no such gem fits
	// (R-GEMS-004).
	RunExtensions         RunKind = "extensions"
	RunExtensionsFallback RunKind = "extensions-fallback"
	// RunBuildScript: Cargo compiles and runs the named build script of a crate at every build of a project that depends on it;
	// RunProcMacro: the compiler of such a project loads the crate, a procedural macro (R-CARGO-007).
	RunBuildScript RunKind = "build-script"
	RunProcMacro   RunKind = "proc-macro"
	// RunAnnotationProcessor: the main JAR of a Maven version names the classes as annotation processors, which can run in the compiler of
	// a project that has the JAR on its class path (R-MVN-023).
	RunAnnotationProcessor RunKind = "annotation-processor"
	// RunProvisioners: the named provisioners of a Terraform module's resources run commands when the module is applied (R-TF-022).
	RunProvisioners RunKind = "provisioners"
	// RunBuildHook: the Dart SDK runs the named hooks of a pub package when a project that depends on it is built (R-PUB-026).
	RunBuildHook RunKind = "build-hook"
)

// RunCompiledCode is the name a [RunSourceInstall] has for a package whose sources are compiled when it is installed.
const RunCompiledCode = "compiled code"

// RunKinds is the closed list of the kinds: the API's enum PackageRunKind, for each of which the screens have a sentence.
func RunKinds() []RunKind {
	return []RunKind{
		RunInstallScript, RunBuildLogic, RunAnalyzers, RunPowerShellScripts, RunChocolateyScripts, RunMaintainerScripts,
		RunScriptlets, RunInstallScripts, RunLinkScripts, RunSourceOnly, RunSourceFallback, RunSourceInstall, RunPlugin, RunBuildFile,
		RunRecipe, RunExtensions, RunExtensionsFallback, RunBuildScript, RunProcMacro,
		RunAnnotationProcessor, RunProvisioners, RunBuildHook,
	}
}
