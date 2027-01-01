import { FormatName, perFormat } from '../../shared/per-format';

/** A package-manager client the setup dialog and the install panel offer for a format. */
export interface ClientChoice {
  /** The value of the `client` parameter of R-API-030. */
  readonly id: string;
  /** A product name; it is not translated, the words beside it are ("Docker CLI (with Buildx)"). */
  readonly label: string;
  /**
   * The client's short name, the tab of the panel of a version's commands (Q-UI-1240): "Docker", "Yarn Berry", ".NET CLI", so that four
   * of npm's tabs and **Set up client** fit a panel at 390 px. A product name, not translated.
   */
  readonly tab: string;
}

/**
 * The clients per format (R-UI-016, R-UI-009). The server owns the snippets and rejects a client
 * it does not know; this table only decides what the pickers offer. A format without an entry has
 * no setup screen yet and is not offered. NuGet offers the .NET CLI, nuget.exe
 * and Visual Studio (R-UI-018, Q-UI-93), and PowerShell and the Chocolatey CLI, which read its v2 feed (formats/nuget.md R-NUGET-048). OCI offers the Docker CLI and Podman (R-OCI-030), Helm for the Helm charts it holds
 * (R-OCI-042; a chart's commands offer Helm alone, an image's never: `clientsOfKind`), and the four clients of models, Model Runner,
 * modctl, kit and ORAS (R-OCI-050; a model's commands offer the clients of its packaging); a Kubernetes cluster signs in with the image
 * pull secret of the Docker CLI's configure section. Debian offers APT: apt and apt-get read
 * one source format, so they are one client (R-DEB-029). Ansible Galaxy offers ansible-galaxy (R-ANS-025). A generic repository
 * offers curl, wget and PowerShell's Invoke-WebRequest, the clients a file is downloaded and uploaded with (R-GENERIC-017). Terraform
 * offers Terraform and OpenTofu (formats/terraform.md R-TF-001). Hugging Face offers hf with the Python library huggingface_hub it is
 * built on, the library datasets, which loads and pushes a dataset (R-HF-050), and llama.cpp, which downloads a GGUF model itself
 * (formats/huggingface.md R-HF-013; a model's commands offer hf and llama.cpp, a dataset's hf and datasets). Ollama offers its own CLI, which pulls
 * a model by a name that starts with the registry's host (formats/ollama.md R-OLL-001). PyPI offers pip with Twine, uv and Poetry
 * (formats/pypi.md R-PYPI-020). Helm offers Helm and its push plugin (formats/helm.md R-HELM-020). Go offers the go command, whose
 * publish is `git archive` and curl (formats/go.md R-GO-018). Maven offers Maven, and Gradle and sbt, which read and publish through the
 * same URL (formats/maven.md R-MVN-020, R-MVN-030). Cargo offers Cargo alone, which reads, publishes and yanks through one registry (formats/cargo.md
 * R-CARGO-022). Alpine (apk) offers apk on Alpine Linux and apk on OpenWrt (formats/alpine.md R-APK-021). Conda offers conda, mamba
 * and pixi, each of which publishes with curl (formats/conda.md R-CONDA-021). Composer offers Composer, whose upload is curl's
 * (formats/composer.md R-COMPOSER-024). RubyGems offers Bundler, which installs a project's gems, and gem, which installs, pushes and
 * yanks (formats/rubygems.md R-GEMS-022, R-GEMS-023). Dart and Flutter offers dart pub and flutter pub, which differ in the command alone
 * (formats/pub.md R-PUB-025). Conan offers conan, which reads, uploads and removes through one remote (formats/conan.md R-CONAN-025).
 * CRAN offers R, renv and pak, each of which uploads with curl (formats/cran.md R-CRAN-023).
 * Hex offers Mix, which reads and publishes, and rebar3, which reads (formats/hex.md R-HEX-022).
 * VS Code extensions offer the editors and the tool whose gallery or registry the setup can name: VSCodium, code-server, Kiro, Devin
 * Desktop (marked as not tested), Theia and ovsx; VS Code itself is none of them (formats/vsx.md R-VSX-004, R-VSX-005).
 */
export const FORMAT_CLIENTS: Readonly<Record<FormatName, readonly ClientChoice[]>> = {
  generic: [
    { id: 'curl', label: 'curl', tab: 'curl' },
    { id: 'wget', label: 'wget', tab: 'wget' },
    { id: 'powershell', label: 'PowerShell (Invoke-WebRequest)', tab: 'PowerShell' },
  ],
  npm: [
    { id: 'npm', label: 'npm', tab: 'npm' },
    { id: 'pnpm', label: 'pnpm', tab: 'pnpm' },
    { id: 'yarn', label: $localize`:@@setup.client.yarn-berry:Yarn Berry (2 and later)`, tab: 'Yarn Berry' },
    { id: 'yarn-classic', label: 'Yarn Classic (1.x)', tab: 'Yarn Classic' },
  ],
  nuget: [
    { id: 'dotnet', label: '.NET CLI (dotnet)', tab: '.NET CLI' },
    { id: 'nuget', label: 'NuGet CLI (nuget.exe)', tab: 'NuGet CLI' },
    { id: 'visual-studio', label: 'Visual Studio', tab: 'Visual Studio' },
    { id: 'powershell', label: 'PowerShell (PSResourceGet)', tab: 'PowerShell' },
    { id: 'chocolatey', label: 'Chocolatey CLI (choco)', tab: 'Chocolatey' },
  ],
  oci: [
    { id: 'docker', label: $localize`:@@setup.client.docker:Docker CLI (with Buildx)`, tab: 'Docker' },
    { id: 'podman', label: 'Podman', tab: 'Podman' },
    { id: 'helm', label: 'Helm', tab: 'Helm' },
    { id: 'docker-model', label: 'Docker Model Runner (docker model)', tab: 'Model Runner' },
    { id: 'modctl', label: 'modctl', tab: 'modctl' },
    { id: 'kit', label: 'KitOps (kit)', tab: 'kit' },
    { id: 'wkg', label: 'wkg', tab: 'wkg' },
    { id: 'oras', label: 'ORAS', tab: 'ORAS' },
  ],
  deb: [{ id: 'apt', label: 'APT (apt, apt-get)', tab: 'APT' }],
  ansible: [{ id: 'ansible-galaxy', label: 'Ansible Galaxy (ansible-galaxy)', tab: 'ansible-galaxy' }],
  clamav: [{ id: 'freshclam', label: 'freshclam', tab: 'freshclam' }],
  terraform: [
    { id: 'terraform', label: 'Terraform', tab: 'Terraform' },
    { id: 'tofu', label: 'OpenTofu (tofu)', tab: 'OpenTofu' },
  ],
  huggingface: [
    { id: 'hf', label: 'hf and huggingface_hub', tab: 'hf' },
    { id: 'datasets', label: 'datasets', tab: 'datasets' },
    { id: 'llama.cpp', label: 'llama.cpp', tab: 'llama.cpp' },
  ],
  ollama: [{ id: 'ollama', label: 'Ollama', tab: 'Ollama' }],
  // pip installs and Twine publishes, so the two are one client; uv and Poetry each do both (formats/pypi.md R-PYPI-020, Q-PYPI-35).
  pypi: [
    { id: 'pip', label: $localize`:@@setup.client.pip:pip and Twine`, tab: 'pip' },
    { id: 'uv', label: 'uv', tab: 'uv' },
    { id: 'poetry', label: 'Poetry', tab: 'Poetry' },
  ],
  // Helm reads and packages, its push plugin uploads; curl's upload is a publish snippet of Helm's (formats/helm.md R-HELM-020).
  helm: [
    { id: 'helm', label: 'Helm', tab: 'Helm' },
    { id: 'helm-push', label: $localize`:@@setup.client.helm-push:Helm push plugin (helm cm-push)`, tab: 'cm-push' },
  ],
  // The go command reads; a publish is `git archive` and curl, a publish snippet of the go command's (formats/go.md R-GO-018).
  go: [{ id: 'go', label: $localize`:@@setup.client.go:Go (go command)`, tab: 'Go' }],
  // Gradle and sbt read and publish through the same URL as Maven (formats/maven.md R-MVN-019, R-MVN-020, R-MVN-030).
  maven: [
    { id: 'maven', label: 'Maven (mvn)', tab: 'Maven' },
    { id: 'gradle', label: 'Gradle', tab: 'Gradle' },
    { id: 'sbt', label: 'sbt', tab: 'sbt' },
  ],
  // apk is one program in two distributions whose keys, lists and release paths differ (formats/alpine.md R-APK-021).
  apk: [
    { id: 'apk', label: 'apk (Alpine Linux)', tab: 'Alpine' },
    { id: 'apk-openwrt', label: 'apk (OpenWrt)', tab: 'OpenWrt' },
  ],
  // conda, mamba (micromamba reads the same configuration) and pixi each read the channel; a publish is curl's upload, a publish snippet
  // of each (formats/conda.md R-CONDA-021).
  conda: [
    { id: 'conda', label: 'conda', tab: 'conda' },
    { id: 'mamba', label: $localize`:@@setup.client.mamba:mamba and micromamba`, tab: 'mamba' },
    { id: 'pixi', label: 'pixi', tab: 'pixi' },
  ],
  // dnf and yum read one .repo file, so they are one client; zypper writes its own (formats/rpm.md R-RPM-025).
  rpm: [
    { id: 'dnf', label: 'DNF (dnf, yum)', tab: 'DNF' },
    { id: 'zypper', label: 'zypper', tab: 'zypper' },
  ],
  // Cargo reads, publishes and yanks through one registry (formats/cargo.md R-CARGO-022).
  cargo: [{ id: 'cargo', label: 'Cargo', tab: 'Cargo' }],
  // Composer reads; an upload is curl's PUT of the archive, a publish snippet of Composer's (formats/composer.md R-COMPOSER-024).
  composer: [{ id: 'composer', label: 'Composer', tab: 'Composer' }],
  // Bundler installs a project's gems from its Gemfile; gem installs, pushes and yanks (formats/rubygems.md R-GEMS-022).
  rubygems: [
    { id: 'bundler', label: 'Bundler', tab: 'Bundler' },
    { id: 'gem', label: 'RubyGems (gem)', tab: 'gem' },
  ],
  // flutter pub runs the Flutter SDK's own dart pub: the same files and tokens, another command (formats/pub.md R-PUB-025, Q-PUB-54).
  pub: [
    { id: 'dart', label: 'Dart (dart pub)', tab: 'Dart' },
    { id: 'flutter', label: 'Flutter (flutter pub)', tab: 'Flutter' },
  ],
  // conan reads, uploads and removes through one remote (formats/conan.md R-CONAN-023, R-CONAN-025).
  conan: [{ id: 'conan', label: 'Conan', tab: 'Conan' }],
  // R (with remotes for a version), renv and pak each read the repository named CRAN; an upload is curl's, a publish snippet of each
  // (formats/cran.md R-CRAN-023).
  cran: [
    { id: 'r', label: 'R', tab: 'R' },
    { id: 'renv', label: 'renv', tab: 'renv' },
    { id: 'pak', label: 'pak', tab: 'pak' },
  ],
  // The editors and the tool whose gallery or registry the setup can name (formats/vsx.md R-VSX-004, R-VSX-024, Q-VSX-71); Devin Desktop's
  // settings come from its documentation and were never run, which its label says.
  vsx: [
    { id: 'vscodium', label: 'VSCodium', tab: 'VSCodium' },
    { id: 'code-server', label: 'code-server', tab: 'code-server' },
    { id: 'kiro', label: 'Kiro', tab: 'Kiro' },
    { id: 'devin-desktop', label: $localize`:@@setup.client.devin-desktop:Devin Desktop (not tested by Quader)`, tab: 'Devin' },
    { id: 'theia', label: 'Theia', tab: 'Theia' },
    { id: 'ovsx', label: 'ovsx', tab: 'ovsx' },
  ],
  // Mix reads and publishes; rebar3 reads, its plugin's publish is Mix's request and not offered apart (formats/hex.md R-HEX-021, R-HEX-022).
  hex: [
    { id: 'mix', label: 'Mix', tab: 'Mix' },
    { id: 'rebar3', label: 'rebar3', tab: 'rebar3' },
  ],
};

export function clientsOf(format: string): readonly ClientChoice[] {
  return perFormat(FORMAT_CLIENTS, format, []);
}

/**
 * A client's name where a screen names it (R-UI-272): the label of this table, whose words beside a product's name are the reader's
 * ("Docker CLI (with Buildx)"), at both applications; the server's name only for a client the table does not know.
 */
export function clientLabel(format: string, id: string, served: string): string {
  return clientsOf(format).find((c) => c.id === id)?.label ?? served;
}

/**
 * The clients of one artifact of a format (formats/oci.md R-OCI-042, R-OCI-050, Q-UI-1250, Q-OCI-303): an OCI Helm chart is pulled and
 * installed by Helm alone; a model by the clients that read its packaging (`modelPackaging`): a Docker model by Model Runner, a ModelPack by
 * Model Runner and modctl, a ModelKit by kit; a build cache by Buildx of the Docker CLI (R-OCI-053); a WebAssembly component or module by
 * wkg and ORAS (R-OCI-054); another artifact (ORAS's file, a signature, an SBOM, an attestation) by ORAS; an image, or an artifact whose
 * kind is not known, by the Docker CLI and Podman. A Hugging Face dataset (the kind `dataset`, formats/huggingface.md Q-HF-152) is read by
 * hf and datasets, a model by hf and llama.cpp. Every other format's clients are its own.
 */
export function clientsOfKind(format: string, kind: string | null, packaging: string | null = null): readonly ClientChoice[] {
  const all = clientsOf(format);
  if (format === 'huggingface') return all.filter((c) => c.id === 'hf' || c.id === (kind === 'dataset' ? 'datasets' : 'llama.cpp'));
  if (format === 'nuget') {
    // A .NET tool and a template package are installed by the .NET CLI alone, an MSBuild project SDK is named in a project file or a
    // file-based app (formats/nuget.md R-NUGET-037, Q-UI-1360): nuget.exe and Visual Studio offer no form of what they cannot install.
    // A PowerShell module or script is PowerShell's, a Chocolatey package the Chocolatey CLI's, and every other package the three
    // clients' of .NET (R-NUGET-048).
    if (kind === 'dotnet-tool' || kind === 'template') return all.filter((c) => c.id === 'dotnet');
    if (kind === 'msbuild-sdk') return all.filter((c) => c.id === 'dotnet' || c.id === 'visual-studio');
    if (kind === 'powershell-module' || kind === 'powershell-script') return all.filter((c) => c.id === 'powershell');
    if (kind === 'chocolatey') return all.filter((c) => c.id === 'chocolatey');
    return all.filter((c) => c.id !== 'powershell' && c.id !== 'chocolatey');
  }
  // An extension's page offers the clients that install from a command line (formats/vsx.md R-VSX-025, Q-VSX-71): Kiro's command line
  // ignores its policy, and Kiro, Devin Desktop and Theia install by a search of their Extensions view, which the setup page shows.
  if (format === 'vsx') return all.filter((c) => c.id === 'vscodium' || c.id === 'code-server' || c.id === 'ovsx');
  if (format !== 'oci') return all;
  const ids = ociClients(kind, packaging);
  return all.filter((c) => ids.includes(c.id));
}

/** The ids of the OCI clients of an artifact's kind and a model's packaging (`clientsOfKind`). */
function ociClients(kind: string | null, packaging: string | null): readonly string[] {
  switch (kind) {
    case 'helm-chart':
      return ['helm'];
    case 'model':
      if (packaging === 'docker') return ['docker-model'];
      if (packaging === 'modelpack') return ['docker-model', 'modctl'];
      if (packaging === 'kitops') return ['kit'];
      return ['docker-model', 'modctl', 'kit', 'oras'];
    case 'build-cache':
      return ['docker'];
    case 'wasm':
      return ['wkg', 'oras'];
    case 'other':
    case 'signature':
    case 'sbom':
    case 'attestation':
      return ['oras'];
    default:
      return ['docker', 'podman'];
  }
}

/**
 * The name of a form of installing a package, the option of the select **Form** where a client has several (formats/nuget.md
 * R-NUGET-037, Q-UI-1360): nuget.org's words for its tabs, a command or a product name as it is written; `null` for an id the page
 * does not know, which the select names by its id. `clients.spec.ts` fails for every install id of a client with several forms that is
 * not here.
 */
export function installFormLabel(id: string): string | null {
  switch (id) {
    case 'dotnet.install':
      return 'dotnet add package';
    case 'dotnet.install.paket':
      return 'Paket';
    case 'dotnet.install.script':
      return $localize`:@@setup.form.script:Script and interactive`;
    case 'dotnet.install.file-based-app':
    case 'dotnet.install.sdk-file-based-app':
      return $localize`:@@setup.form.file-based-app:File-based app`;
    case 'dotnet.install.cake-addin':
      return $localize`:@@setup.form.cake-addin:Cake add-in`;
    case 'dotnet.install.cake-tool':
      return $localize`:@@setup.form.cake-tool:Cake tool`;
    case 'dotnet.install.cake-dotnet-tool':
      return 'Cake';
    case 'dotnet.install.nuke':
      return 'NUKE';
    case 'dotnet.install.tool-global':
      return $localize`:@@setup.form.tool-global:Global tool`;
    case 'dotnet.install.tool-local':
      return $localize`:@@setup.form.tool-local:Local tool`;
    case 'dotnet.install.template':
      return 'dotnet new install';
    case 'visual-studio.install.packagereference':
      return 'PackageReference';
    case 'visual-studio.install.pmc':
      return $localize`:@@setup.form.pmc:Package Manager console`;
    case 'visual-studio.install.cpm':
      return $localize`:@@setup.form.cpm:Central Package Management`;
    case 'visual-studio.install.sdk':
      return $localize`:@@setup.form.sdk:Project SDK`;
    // PowerShell's forms (formats/nuget.md R-NUGET-048): PSResourceGet's, and PowerShellGet's for a repository readable without a
    // credential; the Chocolatey CLI's one.
    case 'powershell.install.psresource':
    case 'powershell.install.module-psresource':
    case 'powershell.install.script-psresource':
      return 'Install-PSResource';
    case 'powershell.install.powershellget':
    case 'powershell.install.module-powershellget':
      return 'Install-Module';
    case 'powershell.install.script-powershellget':
      return 'Install-Script';
    case 'chocolatey.install':
    case 'chocolatey.install.package':
      return 'choco install';
    // A build cache is read by one build and written by the next (formats/oci.md R-OCI-053).
    case 'docker.install.cache-from':
      return $localize`:@@setup.form.cache-from:Read the cache`;
    case 'docker.install.cache-to':
      return $localize`:@@setup.form.cache-to:Read and write the cache`;
    // conan's install by its reference, and the same through a lockfile (formats/conan.md R-CONAN-025).
    case 'conan.install':
      return 'conan install';
    case 'conan.install.lockfile':
      return $localize`:@@setup.form.conan-lockfile:With a lockfile`;
    default:
      return null;
  }
}

/** Who reads the page, as far as the words of a snippet depend on it (R-UI-123). */
export interface SnippetReader {
  /** Signed out, on a repository whose artifacts are public: the snippets hold no credential. */
  readonly anonymous: boolean;
}

/**
 * What the page says about a snippet (R-UI-121, Q-UI-804): at most one short sentence of what its window does not say already
 * (the window names the file and shows the command; a name of a file, a setting or a command stands between backticks and is shown
 * as code), and, for a second way of the same step, the heading of the inline fold it
 * sits behind (the image pull secret of a Kubernetes cluster, the same command in PowerShell). `signedIn` is a snippet that only
 * makes sense with a credential: an anonymous visitor does not see it.
 */
export interface SnippetText {
  readonly caption: string | null;
  readonly fold: string | null;
  readonly signedIn: boolean;
}

const text = (caption: string | null, fold: string | null = null, signedIn = false): SnippetText => ({ caption, fold, signedIn });

/**
 * The words of a snippet, by its stable id (R-API-030: the server sends ids, the text is the UI's and is translated, R-UI-045).
 * `null` is an id the page does not know: it shows the snippet without a sentence, and `clients.spec.ts` fails for every id the
 * API renders that is not here.
 */
export function snippetText(id: string, reader: SnippetReader = { anonymous: false }): SnippetText | null {
  const inPowerShell = $localize`:@@setup.fold.powershell:In PowerShell`;
  const pushArgument = $localize`:@@setup.caption.nuget-push-argument:The API key is only an argument, which the process list shows: push where nobody else is logged in.`;
  const powerShellGet = $localize`:@@setup.fold.powershellget:With PowerShellGet`;
  switch (id) {
    case 'npm.configure.npmrc':
    case 'yarn-classic.configure.npmrc':
      return text($localize`:@@setup.caption.npmrc:Save as \`.npmrc\` in your project.`);
    case 'pnpm.configure.npmrc':
      return text($localize`:@@setup.caption.npmrc-home:Add to the \`.npmrc\` in your home directory: pnpm reads a token variable only there.`);
    case 'npm.configure.npmrc-scoped':
    case 'pnpm.configure.npmrc-scoped':
    case 'yarn-classic.configure.npmrc-scoped':
    case 'yarn.configure.yarnrc-scoped':
      return text(
        $localize`:@@setup.caption.scoped:Takes only the packages of one scope from this repository.`,
        $localize`:@@setup.fold.scoped:For one scope only`,
      );
    case 'npm.configure.cli':
      return text(
        $localize`:@@setup.caption.npm-cli:Writes the settings into \`~/.npmrc\`, where your shell stores the token.`,
        $localize`:@@setup.fold.npm-cli:For every project`,
      );
    case 'yarn.configure.yarnrc':
      return text($localize`:@@setup.caption.yarnrc:Save as \`.yarnrc.yml\` in your project.`);
    case 'npm.install':
    case 'pnpm.install':
    case 'yarn.install':
    case 'yarn-classic.install':
    case 'dotnet.install':
    case 'nuget.install':
    case 'docker.install':
    case 'podman.install':
    case 'helm.install':
    case 'docker-model.install':
    case 'modctl.install':
    case 'kit.install':
    case 'oras.install':
    case 'wkg.install':
    case 'curl.install':
    case 'apt.install':
    case 'apk.install':
    case 'apk-openwrt.install':
    case 'ansible-galaxy.install.collection':
    case 'ansible-galaxy.install.role':
    case 'hf.install':
    case 'hf.install.local':
    case 'hf.install.dataset':
    case 'hf.install.dataset.local':
    case 'datasets.install':
    case 'datasets.install.local':
    case 'datasets.install.dataset':
    case 'datasets.install.dataset.local':
    case 'llama.cpp.install':
    case 'llama.cpp.install.local':
    case 'pip.install':
    case 'uv.install':
    case 'poetry.install':
    case 'helm-push.install':
    case 'go.install':
    case 'go.install.remote':
      return text(null);
    // Maven and Gradle (formats/maven.md R-MVN-020, Q-MVN-45): one server `quader` in settings.xml for every read and deploy, the token
    // read from the environment; Gradle's from its user properties, which `credentials(PasswordCredentials)` reads by the name `quader`.
    case 'maven.configure.settings':
      return text($localize`:@@setup.caption.maven-settings:Save as \`~/.m2/settings.xml\`: Maven reads this repository beside Maven Central, with snapshots, and the token from the variable.`);
    case 'maven.configure.settings-mirror':
      return text($localize`:@@setup.caption.maven-settings-mirror:Save as \`~/.m2/settings.xml\`: every repository a build names is read through this one, with the token from the variable.`);
    case 'maven.install':
      return text($localize`:@@setup.caption.maven-get:Fetches the artifact into \`~/.m2/repository\`; in a project, name it under \`<dependencies>\` of the POM.`);
    case 'maven.publish.pom':
      return text($localize`:@@setup.caption.maven-deploy:Add to the project's POM: \`mvn deploy\` sends releases and snapshots here, with the server of \`settings.xml\`.`);
    case 'gradle.configure.properties':
      return text($localize`:@@setup.caption.gradle-properties:Gradle reads the token from \`~/.gradle/gradle.properties\`, a file only you can read.`, null, true);
    case 'gradle.configure.repositories':
      return text($localize`:@@setup.caption.gradle-repositories:Add to \`build.gradle\`, or to \`settings.gradle\` for every project of the build.`);
    case 'gradle.install':
      return text(null);
    case 'gradle.publish.publishing':
      return text($localize`:@@setup.caption.gradle-publish:Add to \`build.gradle\`: \`gradle publish\` sends releases and snapshots here.`);
    // sbt (formats/maven.md R-MVN-030, Q-MVN-59, Q-MVN-60): the token in a credentials file of its own that the global.sbt of both majors
    // names; a remote's and a virtual's repositories file with the override, a local's resolver beside the build's.
    case 'sbt.configure.credentials':
      return text($localize`:@@setup.caption.sbt-credentials:sbt reads the token from \`~/.sbt/quader.credentials\`, a file only you can read, for every build and its plugins.`, null, true);
    case 'sbt.configure.repositories':
      return text($localize`:@@setup.caption.sbt-repositories:sbt, its plugins and every build read this repository alone.`);
    case 'sbt.configure.resolvers':
      return text($localize`:@@setup.caption.sbt-resolvers:Add to \`build.sbt\`: sbt reads this repository beside Maven Central.`);
    case 'sbt.install':
      return text(null);
    case 'sbt.publish':
      return text($localize`:@@setup.caption.sbt-publish:Add to \`build.sbt\`: \`sbt publish\` sends releases and snapshots here.`);
    // Go (formats/go.md R-GO-018, Q-GO-17, Q-GO-43): the token in `~/.netrc`, one GOPROXY without `,direct`, GOSUMDB at the repository's
    // relay, GONOSUMDB for the organization's own modules, a publish by `git archive` and curl.
    case 'go.configure.netrc':
      return text($localize`:@@setup.caption.go-netrc:The go command reads this host's token from \`~/.netrc\`, a file only you can read.`, null, true);
    case 'go.configure.proxy':
      return text($localize`:@@setup.caption.go-proxy:Every module comes through this repository, for every project of your user.`);
    case 'go.configure.sumdb':
      return text($localize`:@@setup.caption.go-sumdb:The go command checks modules against sum.golang.org through this repository, never past it.`);
    case 'go.configure.nosumdb':
      return text($localize`:@@setup.caption.go-nosumdb:The go command checks your own modules against \`go.sum\` alone and never names them to sum.golang.org.`);
    case 'go.publish.zip':
      return text($localize`:@@setup.caption.go-publish:Zips the tag as the go command does and uploads it with the token from standard input.`);
    // Helm's chart repository (formats/helm.md R-HELM-020, Q-HELM-24): one URL to add, the token on standard input, never on a command line.
    case 'helm.configure.repo':
      return text($localize`:@@setup.caption.helm-repo-add:Adds this repository to Helm under the name \`quader\`.`);
    case 'helm.publish.package':
      return text($localize`:@@setup.caption.helm-package:Writes the chart's archive, named by the name and version of its \`Chart.yaml\`.`);
    case 'helm.publish.curl':
      return text($localize`:@@setup.caption.helm-curl:Uploads the archive, with the token from standard input.`, null, true);
    case 'helm-push.configure.plugin':
      return text($localize`:@@setup.caption.helm-push-plugin:Installs the push plugin once on each machine. With Helm 3, leave out \`--verify=false\`.`, null, true);
    case 'helm-push.configure.repo':
      return text($localize`:@@setup.caption.helm-push-repo:The plugin uploads to the address and with the token Helm keeps for \`quader\`.`, null, true);
    case 'helm-push.publish':
      return text($localize`:@@setup.caption.helm-cm-push:Packages the chart and uploads it with the token Helm keeps for \`quader\`.`);
    // Cargo (formats/cargo.md R-CARGO-022, Q-CARGO-21): the registry by its sparse index in `~/.cargo/config.toml`, crates-io replaced by a
    // remote or a virtual one, the token on standard input to `cargo login`, never in a file the snippet writes.
    case 'cargo.configure.config':
      return text($localize`:@@setup.caption.cargo-config:Add to \`~/.cargo/config.toml\`: Cargo knows this repository as the registry of \`[registries]\`, for every project of your user.`);
    case 'cargo.configure.config-replace':
      return text($localize`:@@setup.caption.cargo-config-replace:Add to \`~/.cargo/config.toml\`: every crate Cargo would fetch from crates.io comes through this repository.`);
    case 'cargo.configure.login':
      return text($localize`:@@setup.caption.cargo-login:Gives Cargo the token on standard input; the guide below names a safer store than \`credentials.toml\`.`, null, true);
    case 'cargo.install':
    case 'cargo.install.remote':
      return text(null);
    case 'cargo.publish.cargotoml':
      return text($localize`:@@setup.caption.cargo-toml-publish:Add to the crate's \`Cargo.toml\`: \`cargo publish\` then cannot reach crates.io by mistake.`);
    case 'cargo.publish':
      return text($localize`:@@setup.caption.cargo-publish:Packages the crate and publishes it here; the index lists the version at once.`);
    // Composer (formats/composer.md R-COMPOSER-024, Q-COMPOSER-29, Q-COMPOSER-51): the repository added to the project's composer.json,
    // Packagist disabled where everything comes through Quader; the token typed at Composer's own password prompt, never in a snippet; the
    // upload by composer archive and curl with the token from standard input.
    case 'composer.configure.repo':
    case 'composer.configure.repo-remote':
    case 'composer.configure.repo-virtual':
      return text(
        reader.anonymous
          ? $localize`:@@setup.caption.composer-repo-public:Adds this repository to your project's \`composer.json\`.`
          : $localize`:@@setup.caption.composer-repo:Adds this repository to your project's \`composer.json\`. If Composer asks for a password, type the token; any user name does.`,
      );
    case 'composer.install':
    case 'composer.install.remote':
      return text(null);
    case 'composer.publish.curl':
      return text($localize`:@@setup.caption.composer-curl:Zips the project as Composer does and uploads it as the version, with the token from standard input.`, null, true);
    // conda, mamba and pixi (formats/conda.md R-CONDA-021, Q-CONDA-61, Q-CONDA-73): the token in `~/.netrc` for all three, the repository as
    // the one channel, conda-forge and bioconda through the project upstream only while their presets are on (the file then says so, and the
    // guide explains it), the publish by curl with the token from standard input.
    case 'conda.configure.netrc':
    case 'mamba.configure.netrc':
    case 'pixi.configure.netrc':
      return text($localize`:@@setup.caption.conda-netrc:The client reads this host's token from \`~/.netrc\`, a file only you can read.`, null, true);
    case 'conda.configure.channels':
    case 'mamba.configure.channels':
      return text($localize`:@@setup.caption.condarc:Save as \`~/.condarc\`: this repository is the one channel.`);
    case 'pixi.configure.channels':
      return text($localize`:@@setup.caption.pixi-manifest:Add to the workspace's \`pixi.toml\`: pixi reads its packages from this repository.`);
    case 'pixi.configure.mirrors':
      return text($localize`:@@setup.caption.pixi-mirrors:Add to \`~/.pixi/config.toml\`: a manifest that names one of these channels reads it through Quader.`);
    case 'conda.install':
    case 'conda.install.remote':
    case 'mamba.install':
    case 'mamba.install.remote':
    case 'pixi.install':
    case 'pixi.install.remote':
      return text(null);
    case 'conda.publish.curl':
    case 'mamba.publish.curl':
    case 'pixi.publish.curl':
      return text($localize`:@@setup.caption.conda-curl:Uploads the package file to its subdir, with the token from standard input.`, null, true);
    // Bundler and gem (formats/rubygems.md R-GEMS-023, Q-GEMS-26): the Gemfile's source or Bundler's mirror of rubygems.org, the token in
    // Bundler's configuration by host; gem's only form, the token in the source's address, which ~/.gemrc keeps (H-4230).
    case 'bundler.configure.gemfile':
      return text($localize`:@@setup.caption.bundler-gemfile:The source of your \`Gemfile\`: Bundler takes every gem through this repository.`);
    case 'bundler.configure.gemfile-local':
      return text($localize`:@@setup.caption.bundler-gemfile-local:In your \`Gemfile\`: the gems of the block come from this repository, the others from rubygems.org.`);
    case 'bundler.configure.mirror':
      return text(
        $localize`:@@setup.caption.bundler-mirror:Keeps \`source "https://rubygems.org"\` in your Gemfiles and sends its requests here; the lock still names rubygems.org.`,
        $localize`:@@setup.fold.bundler-mirror:As the mirror of rubygems.org`,
      );
    case 'bundler.configure.config':
      return text($localize`:@@setup.caption.bundler-config:Keeps the token in \`~/.bundle/config\` for this host; Bundler never writes it into \`Gemfile.lock\`.`, null, true);
    case 'bundler.configure.env':
      return text(
        $localize`:@@setup.caption.bundler-env:The same credential from the environment, as a CI job gives it.`,
        $localize`:@@setup.fold.bundler-env:With an environment variable`,
        true,
      );
    case 'bundler.install':
    case 'bundler.install.local':
    case 'gem.install':
      return text(null);
    case 'gem.configure.sources':
      return text($localize`:@@setup.caption.gem-sources:Adds this repository to gem's sources; a token in the address stays in \`~/.gemrc\` in plain text.`);
    case 'gem.configure.sources-replace':
      return text($localize`:@@setup.caption.gem-sources-replace:Makes this repository gem's only source; a token in the address stays in \`~/.gemrc\` in plain text.`);
    case 'gem.publish.gemspec':
      return text($localize`:@@setup.caption.gem-gemspec:Add to your gem's \`.gemspec\`: \`gem push\` then refuses every other host, rubygems.org included.`);
    case 'gem.publish':
      return text($localize`:@@setup.caption.gem-push:Pushes the \`.gem\` that \`gem build\` made; a gem with native code is pushed once per platform.`);
    // dart pub and flutter pub (formats/pub.md R-PUB-025, Q-PUB-54, Q-PUB-55): the default host by a variable, or the host of one
    // dependency in the pubspec; the client keeps the name of the token's variable, or asks for the token.
    case 'dart.configure.env':
    case 'flutter.configure.env':
      return text($localize`:@@setup.caption.pub-env:\`pub\` takes every package without a host of its own from this repository, as long as the variable is set.`);
    case 'dart.configure.env-powershell':
    case 'flutter.configure.env-powershell':
      return text(null, inPowerShell);
    case 'dart.configure.hosted':
    case 'flutter.configure.hosted':
      return text(
        $localize`:@@setup.caption.pub-hosted:In your \`pubspec.yaml\`: this one package comes from this repository, the others from the default host.`,
        $localize`:@@setup.fold.pub-hosted:For one package only`,
      );
    case 'dart.configure.hosted-local':
    case 'flutter.configure.hosted-local':
      return text($localize`:@@setup.caption.pub-hosted:In your \`pubspec.yaml\`: this one package comes from this repository, the others from the default host.`);
    case 'dart.configure.token':
    case 'flutter.configure.token':
      return text($localize`:@@setup.caption.pub-token:Sends your token to this address alone. With a variable, \`pub\` keeps only its name; without one it asks.`, null, true);
    case 'dart.install':
    case 'dart.install.local':
    case 'flutter.install':
    case 'flutter.install.local':
      return text(null);
    case 'dart.publish.pubspec':
    case 'flutter.publish.pubspec':
      return text($localize`:@@setup.caption.pub-publish-to:Add to your package's \`pubspec.yaml\`: it is then published here and never to pub.dev.`);
    case 'dart.publish':
    case 'flutter.publish':
      return text($localize`:@@setup.caption.pub-publish:Packs the project and publishes it; with \`--dry-run\` it only checks it.`);
    // conan (formats/conan.md R-CONAN-025, Q-CONAN-35): one remote first with ConanCenter off, or a remote of its own for a local; the
    // token at conan's prompt or from the two variables it reads, never in a command; install by --requires or through a lockfile.
    case 'conan.configure.remote':
      return text($localize`:@@setup.caption.conan-remote:Makes this repository Conan's first remote and switches ConanCenter off, so every recipe comes through here.`);
    case 'conan.configure.remote-local':
      return text($localize`:@@setup.caption.conan-remote-local:Adds this repository beside Conan's other remotes, for your team's own recipes.`);
    case 'conan.configure.login':
      return text(
        $localize`:@@setup.caption.conan-login:Type the token at Conan's prompt, or set the variables from your CI's secret; Conan keeps it in \`.conan.db\`.`,
        null,
        true,
      );
    case 'conan.install':
      return text(null);
    case 'conan.install.lockfile':
      return text($localize`:@@setup.caption.conan-lockfile:Writes \`conan.lock\` with each recipe's revision, then installs exactly those revisions.`);
    // The editors (formats/vsx.md R-VSX-024, Q-VSX-71): each reads the gallery or the registry from its own place; code-server alone sends
    // a token. Kiro, Devin Desktop and Theia install by a search of their Extensions view.
    case 'vscodium.configure.env':
      return text($localize`:@@setup.caption.vscodium-env:VSCodium reads the gallery from these variables; put them in your shell's profile or the environment that starts it.`);
    case 'vscodium.configure.product':
      return text(
        $localize`:@@setup.caption.vscodium-product:\`product.json\` in your user folder, for every start of VSCodium; the guide below names the folder per system.`,
        $localize`:@@setup.fold.vscodium-product:As product.json`,
      );
    case 'code-server.configure.env':
      return text($localize`:@@setup.caption.code-server-env:Set it where code-server starts, in its service's or container's environment.`);
    case 'kiro.configure.policy':
      return text($localize`:@@setup.caption.kiro-policy:Kiro's policy on Linux; the guide below names the places on macOS and Windows. Kiro takes only an \`https\` address.`);
    case 'devin-desktop.configure.settings':
      return text($localize`:@@setup.caption.devin-settings:Add to your user \`settings.json\`, then restart Devin Desktop. Taken from Devin's documentation, not tested by Quader.`);
    case 'theia.configure.env':
      return text($localize`:@@setup.caption.theia-env:Set it where the backend of your Theia application starts.`);
    case 'ovsx.configure.env':
      return text($localize`:@@setup.caption.ovsx-env:ovsx reads the registry from this variable, or from \`--registryUrl\` of each command.`);
    case 'vscodium.install':
    case 'code-server.install':
      return text(null);
    case 'kiro.install':
      return text($localize`:@@setup.caption.kiro-install:Search Kiro's Extensions view for this ID: Kiro's command line ignores the policy.`);
    case 'devin-desktop.install':
    case 'theia.install':
      return text($localize`:@@setup.caption.extensions-view:Search the Extensions view for this ID and choose Install.`);
    case 'ovsx.install':
      return text($localize`:@@setup.caption.ovsx-get:Downloads the \`.vsix\` into the current folder.`);
    case 'ovsx.publish':
      return text($localize`:@@setup.caption.ovsx-publish:ovsx reads the token from \`OVSX_PAT\`. Add \`--skip-duplicate\` in a pipeline that may publish a version again.`, null, true);
    // The publish of a pipeline by trusted publishing (formats/vsx.md R-VSX-027, Q-VSX-108): the job's ID token becomes a short-lived
    // token for the one extension, where an administrator mapped the job to it.
    case 'ovsx.publish.github-actions':
      return text(
        $localize`:@@setup.caption.ovsx-github-actions:The job's ID token becomes a token for this extension alone, once an administrator maps the workflow to it.`,
        $localize`:@@setup.fold.ovsx-github-actions:In GitHub Actions, no token`,
        true,
      );
    case 'ovsx.publish.gitlab-ci':
      return text(
        $localize`:@@setup.caption.ovsx-gitlab-ci:The job's ID token becomes a token for this extension alone, once an administrator maps the pipeline to it.`,
        $localize`:@@setup.fold.ovsx-gitlab-ci:In GitLab CI, no token`,
        true,
      );
    case 'conan.publish.upload':
      return text($localize`:@@setup.caption.conan-upload:Uploads the recipe and its binaries that \`conan create\` built; replace the marked reference.`);
    // R, renv and pak (formats/cran.md R-CRAN-023, Q-CRAN-35, Q-CRAN-90): the token in `~/.netrc` for all three, the repository named
    // CRAN, renv's download method, pak's three options; an older version by remotes, renv and pak; the upload by curl.
    case 'r.configure.netrc':
    case 'renv.configure.netrc':
    case 'pak.configure.netrc':
      return text($localize`:@@setup.caption.cran-netrc:R 4.6, renv and pak read this host's token from \`~/.netrc\`, a file only you can read.`, null, true);
    case 'r.configure.rprofile':
      return text($localize`:@@setup.caption.cran-rprofile:Add to \`~/.Rprofile\`: R reads every package from this repository, named CRAN.`);
    case 'renv.configure.rprofile':
      return text($localize`:@@setup.caption.cran-renv-rprofile:Add to your project's \`.Rprofile\`, then run \`renv::init()\`; \`renv::snapshot()\` writes this address into \`renv.lock\`.`);
    case 'renv.configure.renviron':
      return text($localize`:@@setup.caption.cran-renviron:Add to \`~/.Renviron\`: renv then downloads with R's libcurl, which reads \`~/.netrc\`.`, null, true);
    case 'pak.configure.rprofile':
      return text($localize`:@@setup.caption.cran-pak-rprofile:Add to \`~/.Rprofile\`: pak reads from this repository alone and asks nothing of another host.`);
    case 'r.install':
    case 'r.install.remote':
      return text($localize`:@@setup.caption.cran-remotes:remotes installs the newest version, or the version given as its second argument.`);
    case 'renv.install':
    case 'renv.install.remote':
    case 'pak.install':
    case 'pak.install.remote':
      return text(null);
    case 'r.publish.curl':
    case 'renv.publish.curl':
    case 'pak.publish.curl':
      return text($localize`:@@setup.caption.cran-curl:Uploads the source package \`R CMD build\` wrote to \`src/contrib/\`, with the token from \`~/.netrc\`.`, null, true);
    // Mix and rebar3 (formats/hex.md R-HEX-022, Q-HEX-31, Q-HEX-32): the token in HEX_REPOS_KEY, Mix's hexpm set to the repository with
    // its key file and without the OAuth exchange, rebar3's global configuration with the key's text, the line of mix.exs and of
    // rebar.config, Mix's publish.
    case 'mix.configure.env':
    case 'rebar3.configure.env':
      return text($localize`:@@setup.caption.hex-env:Mix and rebar3 send this variable's token with every request and store it nowhere: set it per shell or job.`, null, true);
    case 'mix.configure.repo':
      return text($localize`:@@setup.caption.hex-mix-repo:Makes the repository Mix's \`hexpm\` for every project. Keep \`--no-oauth-exchange\`: without it Mix sends the token to hex.pm.`);
    case 'rebar3.configure.config':
      return text($localize`:@@setup.caption.hex-rebar3-config:Add to rebar3's global configuration: every project reads from this repository and checks its key.`);
    case 'mix.install':
    case 'mix.install.remote':
      return text($localize`:@@setup.caption.hex-mix-dep:Add to the deps of \`mix.exs\`, then run \`mix deps.get\`.`);
    case 'rebar3.install':
    case 'rebar3.install.remote':
      return text($localize`:@@setup.caption.hex-rebar3-dep:Add to the deps of \`rebar.config\`, then run \`rebar3 compile\`.`);
    case 'mix.publish':
      return text($localize`:@@setup.caption.hex-publish:Builds the package and its documentation and publishes both to this repository's API.`, null, true);
    // PyPI (formats/pypi.md R-PYPI-020, Q-PYPI-20): the index in each client's file, the token in its store, never in the file.
    case 'pip.configure.pipconf':
      return text($localize`:@@setup.caption.pip-conf:Save as \`pip.conf\` in pip's configuration folder; the guide below names it for each system.`);
    case 'pip.configure.netrc':
      return text($localize`:@@setup.caption.pip-netrc:pip reads the token of this host from \`~/.netrc\`. The command appends the line, which only you can read.`, null, true);
    case 'pip.publish.pypirc':
      return text($localize`:@@setup.caption.pypirc:Save as \`~/.pypirc\`: Twine then knows this repository as \`quader\`.`);
    case 'pip.publish.twine':
      return text($localize`:@@setup.caption.twine:Uploads the files \`python -m build\` wrote, with the token from the variable.`);
    case 'uv.configure.pyproject':
      return text($localize`:@@setup.caption.uv-pyproject:Add to your project's \`pyproject.toml\`: uv installs from this index and publishes to this repository.`);
    case 'uv.configure.pyproject-read':
      return text($localize`:@@setup.caption.uv-pyproject-read:Add to your project's \`pyproject.toml\`: uv installs from this index.`);
    case 'uv.configure.token-env':
      return text($localize`:@@setup.caption.uv-token-env:uv reads the token of the index \`quader\` from these variables; put them in your shell's profile.`, null, true);
    case 'uv.publish':
      return text($localize`:@@setup.caption.uv-publish:Uploads what \`uv build\` wrote, with the token of the index \`quader\`, and skips a file the repository holds.`);
    case 'poetry.configure.source':
      return text(
        reader.anonymous
          ? $localize`:@@setup.caption.poetry-source-anonymous:Run in your project: Poetry installs from this index first.`
          : $localize`:@@setup.caption.poetry-source:Run in your project. The second command asks for the token and stores it in your keyring or Poetry's auth.toml.`,
      );
    case 'poetry.publish':
      return text($localize`:@@setup.caption.poetry-publish:Uploads what \`poetry build\` wrote, with the token Poetry keeps for \`quader\`.`);
    // Ollama has no registry setting and no token: a model's name starts with the bound host, and the server's key signs in
    // (formats/ollama.md R-OLL-019). The key matters to a signed-in reader only; the proxy to a host at a private address.
    case 'ollama.configure.key':
      return text($localize`:@@setup.caption.ollama-key:Prints the key the Ollama server signs in with; register it under User settings, Ollama keys.`, null, true);
    case 'ollama.configure.proxy':
      return text($localize`:@@setup.caption.ollama-proxy:Ollama reads a model's files from a private address only through a proxy. Replace the marked address with your proxy's.`);
    case 'ollama.install':
      return text($localize`:@@setup.caption.ollama-pull:Pulls the model by its name on this repository's host; without a tag, Ollama pulls \`latest\`.`);
    case 'ollama.publish':
      return text($localize`:@@setup.caption.ollama-push:Names a model of the Ollama server on this repository's host, then pushes it. Replace the marked names.`);
    // The endpoint and the token in the environment (formats/huggingface.md R-HF-013): huggingface_hub and llama.cpp read them at every run.
    case 'hf.configure.env':
      return text($localize`:@@setup.caption.hf-env:hf and huggingface_hub read the address and the token from these variables; put them in your shell's profile.`);
    // The upload of a local or a virtual repository (formats/huggingface.md R-HF-037): one commit, by Xet or by LFS, neither with a setting.
    case 'hf.publish':
      return text($localize`:@@setup.caption.hf-publish:One commit on main; the first upload creates the model. Files go by LFS instead of Xet with HF_HUB_DISABLE_XET=1.`);
    // The client datasets (formats/huggingface.md R-HF-050): the same variables as hf, and push_to_hub in Python, which reads the token
    // from the environment Python runs in; its load is an install, which the window says.
    case 'datasets.configure.env':
      return text($localize`:@@setup.caption.datasets-env:datasets reads the address and the token from these variables; set them before Python starts.`);
    case 'datasets.publish.token':
      return text($localize`:@@setup.caption.datasets-token:\`push_to_hub\` reads the token from the environment Python runs in.`, null, true);
    case 'datasets.publish':
      return text($localize`:@@setup.caption.datasets-push:In Python: one commit of the dataset's Parquet files on main; the first push creates the dataset.`);
    case 'llama.cpp.configure.env':
      return text($localize`:@@setup.caption.llama-cpp-env:llama.cpp reads the address and the token from these variables; put them in your shell's profile.`);
    // The token of the bound host (formats/terraform.md R-TF-009, R-TF-012): the variable of each shell, or the credentials block a shell
    // writes into the CLI configuration file for a host with a port. An anonymous reader's snippet is a sentence of its own, as is the install
    // step's of a repository bound to no host.
    case 'terraform.install.unbound':
    case 'tofu.install.unbound':
    case 'terraform.install.provider-unbound':
    case 'tofu.install.provider-unbound':
      return text(null);
    // The requirement of one provider version, which its page's install command shows alone (R-TF-013).
    case 'terraform.install.required-providers':
    case 'tofu.install.required-providers':
      return text(null);
    case 'terraform.configure.token-env':
    case 'tofu.configure.token-env':
      return text(reader.anonymous ? null : $localize`:@@setup.caption.tf-token-env:Terraform and OpenTofu read the token of this host from this variable.`);
    case 'terraform.configure.token-env-powershell':
    case 'tofu.configure.token-env-powershell':
      return text(null, inPowerShell, true);
    case 'terraform.configure.token-env-cmd':
    case 'tofu.configure.token-env-cmd':
      return text(null, $localize`:@@setup.fold.cmd:In cmd`, true);
    // The client's own login (R-TF-009, Q-TF-93): the browser approves, the client keeps the token it is handed.
    case 'terraform.configure.login':
    case 'tofu.configure.login':
      return text(
        $localize`:@@setup.caption.tf-login:Approve in the browser that opens: the client keeps a read token for this host.`,
        id.startsWith('tofu.') ? $localize`:@@setup.fold.tofu-login:With tofu login` : $localize`:@@setup.fold.terraform-login:With terraform login`,
        true,
      );
    case 'terraform.configure.terraformrc':
    case 'tofu.configure.tofurc':
      return text(
        $localize`:@@setup.caption.tf-credentials-block:The way for a host with a port, which no variable can name. Only you can read the file.`,
        id.startsWith('tofu.') ? $localize`:@@setup.fold.tofurc:In .tofurc` : $localize`:@@setup.fold.terraformrc:In .terraformrc`,
        true,
      );
    case 'terraform.install.module':
    case 'tofu.install.module':
      return text($localize`:@@setup.caption.tf-module2:A module: add the call to one of your \`.tf\` files.`);
    case 'terraform.install.provider':
    case 'tofu.install.provider':
      return text($localize`:@@setup.caption.tf-provider:A provider: add the requirement to one of your \`.tf\` files.`);
    case 'terraform.install.init':
    case 'tofu.install.init':
      return text($localize`:@@setup.caption.tf-init2:Run it in the directory of your \`.tf\` files: it installs the modules and providers.`);
    // A remote repository (R-TF-012 item 5, R-TF-015): the clients install the upstream's providers through its network mirror, under their
    // origin address, with the credentials of the mirror's host.
    case 'terraform.configure.mirror':
    case 'tofu.configure.mirror':
      return text(
        $localize`:@@setup.caption.tf-mirror:Installs every provider through this repository's network mirror. Only you can read the file.`,
      );
    case 'terraform.install.mirror-provider':
    case 'tofu.install.mirror-provider':
      return text($localize`:@@setup.caption.tf-mirror-provider:A provider of the upstream: add the requirement under its own address to one of your \`.tf\` files.`);
    case 'terraform.install.mirror-required-providers':
    case 'tofu.install.mirror-required-providers':
      return text(null);
    case 'terraform.install.mirror-init':
    case 'tofu.install.mirror-init':
      return text($localize`:@@setup.caption.tf-mirror-init:Run it in the directory of your \`.tf\` files: it installs the providers through the mirror.`);
    case 'terraform.publish.module':
    case 'tofu.publish.module':
      return text($localize`:@@setup.caption.tf-publish:Packs the module's directory and uploads it as one version. Replace the marked values.`);
    case 'terraform.publish.provider':
    case 'tofu.publish.provider':
      return text($localize`:@@setup.caption.tf-publish-provider:A provider: uploads the files of its release in the directory as one version. Replace the marked values.`);
    case 'npm.publish':
    case 'pnpm.publish':
    case 'yarn-classic.publish':
      return text($localize`:@@setup.caption.publish-dir:Run in the directory of the package.`);
    case 'yarn.publish':
      return text($localize`:@@setup.caption.publish-berry:Add to \`.yarnrc.yml\`, then run \`yarn npm publish\`.`);
    case 'npm.publish.gitlab-ci.generic':
      return text($localize`:@@setup.snippet.gitlab-generic:For npm 10, pnpm 10 on npm 10 and Yarn 1. A pipeline step exchanges the job's ID token for a short-lived Quader token and revokes it again as its last step.`);
    case 'npm.publish.gitlab-ci.native':
      return text($localize`:@@setup.snippet.gitlab-native:For npm 11.5.1 and later, pnpm 11 and 12 and Yarn 4. The client exchanges the job's ID token itself.`);
    // dotnet and nuget.exe take a source's password and a push's API key only as an argument, which other users of the machine see in
    // the process list while the command runs: the page says so (Q-UI-1336); the nuget.config keeps the password in the variable.
    case 'dotnet.configure.shell':
    case 'nuget.configure.cmd':
      return text($localize`:@@setup.caption.nuget-source-argument:The client takes the token only as an argument, which the process list shows; nuget.config keeps it in the variable.`);
    case 'dotnet.publish.shell':
    case 'nuget.publish.cmd':
      return text(pushArgument);
    case 'dotnet.configure.powershell':
    case 'nuget.configure.powershell':
      return text(null, inPowerShell);
    case 'dotnet.publish.powershell':
    case 'nuget.publish.powershell':
      return text(pushArgument, inPowerShell);
    case 'dotnet.configure.nugetconfig':
    case 'nuget.configure.nugetconfig':
      return text($localize`:@@setup.caption.nuget-config:Save next to your solution. Every package then comes through this repository.`, $localize`:@@setup.fold.nuget-config:As a nuget.config file`);
    case 'visual-studio.configure.nugetconfig':
      return text($localize`:@@setup.caption.nuget-config:Save next to your solution. Every package then comes through this repository.`);
    // PowerShell and the Chocolatey CLI read the v2 feed (formats/nuget.md R-NUGET-048, Q-NUGET-228): PSResourceGet keeps the token in
    // a PSCredential of the session and its cmdlets take the API key in the process; PowerShellGet, in a fold, only where no credential
    // is asked; choco takes the password and the API key only as arguments.
    case 'powershell.configure.psresource':
      return text($localize`:@@setup.caption.psresource-register:Registers this repository for PSResourceGet under the name \`quader\`.`);
    case 'powershell.configure.powershellget':
      return text(
        $localize`:@@setup.caption.powershellget-register:For \`Install-Module\` and \`Publish-Module\`. PowerShellGet reads only repositories open without signing in.`,
        powerShellGet,
      );
    case 'powershell.install.psresource':
    case 'powershell.install.module-psresource':
    case 'powershell.install.script-psresource':
    case 'powershell.install.module-powershellget':
    case 'powershell.install.script-powershellget':
    case 'chocolatey.install':
    case 'chocolatey.install.package':
      return text(null);
    case 'powershell.install.powershellget':
    case 'powershell.publish.powershellget':
      return text(null, powerShellGet);
    case 'powershell.publish.psresource':
      return text($localize`:@@setup.caption.psresource-publish:Packs the module or script of the folder and publishes it here.`);
    case 'chocolatey.configure':
      return text(
        reader.anonymous
          ? $localize`:@@setup.caption.choco-source-anonymous:Adds this repository as the source \`quader\`.`
          : $localize`:@@setup.caption.choco-source:Adds this repository as the source \`quader\`. The token is an argument, which the process list shows.`,
      );
    case 'chocolatey.publish':
      return text(pushArgument);
    case 'dotnet.configure.paket':
      return text(
        $localize`:@@setup.caption.paket-source:Paket reads its sources from \`paket.dependencies\`: put this line there in place of another \`source\`.`,
        $localize`:@@setup.fold.paket-source:In paket.dependencies`,
      );
    case 'visual-studio.install.packagereference':
      return text($localize`:@@setup.caption.vs-packagereference:Add to the project file inside an \`ItemGroup\`, then restore.`);
    // The further forms of installing a library (formats/nuget.md R-NUGET-037): on Set up client each behind a fold of its name; in
    // a version's panel each an option of the select Form, without a sentence.
    case 'dotnet.install.paket':
      return text($localize`:@@setup.caption.paket:Paket reads its sources from \`paket.dependencies\`: add this repository there as a \`source\`.`, $localize`:@@setup.fold.paket:With Paket`);
    case 'dotnet.install.script':
      return text($localize`:@@setup.caption.script:A directive of an F# script or a .NET notebook.`, $localize`:@@setup.fold.script:In a script or a notebook`);
    case 'dotnet.install.file-based-app':
      return text($localize`:@@setup.caption.file-based-app:The first lines of a C# file that \`dotnet run\` runs on its own, from .NET 10.`, $localize`:@@setup.fold.file-based-app:In a file-based app`);
    case 'dotnet.install.cake-addin':
      return text($localize`:@@setup.caption.cake:A directive of a Cake script.`, $localize`:@@setup.fold.cake-addin:As a Cake add-in`);
    case 'dotnet.install.cake-tool':
      return text($localize`:@@setup.caption.cake:A directive of a Cake script.`, $localize`:@@setup.fold.cake-tool:As a Cake tool`);
    case 'visual-studio.install.pmc':
      return text(null, $localize`:@@setup.fold.pmc:In the Package Manager console`);
    case 'visual-studio.install.cpm':
      return text($localize`:@@setup.caption.cpm:The version goes into \`Directory.Packages.props\`, the reference into the project file.`, $localize`:@@setup.fold.cpm:With Central Package Management`);
    // The forms of a .NET tool, a template and an MSBuild SDK are asked with the version's kind only, in its panel.
    case 'dotnet.install.tool-global':
    case 'dotnet.install.tool-local':
    case 'dotnet.install.cake-dotnet-tool':
    case 'dotnet.install.nuke':
    case 'dotnet.install.template':
    case 'dotnet.install.sdk-file-based-app':
    case 'visual-studio.install.sdk':
      return text(null);
    // An anonymous reader's snippet holds no token (credentials=none), so its sentence says what the function does without one.
    case 'curl.configure.function':
      return text(
        reader.anonymous
          ? $localize`:@@setup.caption.curl-function-anonymous:Paste into the shell or the CI script that runs curl. The function sends no credential: this repository can be read without signing in.`
          : $localize`:@@setup.caption.curl-function:Paste into the shell or the CI script that runs curl. The token stays off curl's command line.`,
      );
    case 'wget.configure.function':
      return text(
        reader.anonymous
          ? $localize`:@@setup.caption.wget-function-anonymous:Paste into the shell or the CI script that runs wget. The function sends no credential: this repository can be read without signing in.`
          : $localize`:@@setup.caption.wget-function:Paste into the shell or the CI script that runs wget. The token stays off wget's command line.`,
      );
    case 'powershell.configure.headers':
      return text(
        reader.anonymous
          ? $localize`:@@setup.caption.powershell-headers-anonymous:Run in the PowerShell session or script that downloads. No credential is sent: this repository can be read without signing in.`
          : $localize`:@@setup.caption.powershell-headers:Run in the PowerShell session or script that downloads. The token stays in the session, off every command line.`,
      );
    // The line of a remote of the Flutter SDK's downloads (formats/generic.md R-GENERIC-031), the same in every tab.
    case 'curl.configure.flutter':
    case 'wget.configure.flutter':
    case 'powershell.configure.flutter':
      return text($localize`:@@setup.caption.flutter-storage:For the Flutter SDK: run where \`flutter\` runs, or set the variable in the CI job.`);
    case 'curl.install.checksum':
    case 'wget.install.checksum':
    case 'powershell.install.checksum':
      return text($localize`:@@setup.caption.file-checksum:Checks the download against the SHA-256 on the file's page.`);
    case 'wget.install':
    case 'powershell.install':
      return text(null);
    case 'curl.publish':
    case 'wget.publish':
    case 'powershell.publish':
      return text($localize`:@@setup.caption.curl-publish:Replacing a file also needs the overwrite permission.`);
    case 'docker.configure.shell':
    case 'podman.configure.shell':
    case 'helm.configure.shell':
    case 'docker-model.configure.shell':
    case 'modctl.configure.shell':
    case 'kit.configure.shell':
    case 'oras.configure.shell':
      // A pull of a public repository needs no credential: the page does not ask a visitor to sign in for it.
      return text(
        reader.anonymous
          ? $localize`:@@setup.caption.oci-login-anonymous:Not needed to pull: this repository can be read without signing in.`
          : $localize`:@@setup.caption.oci-login:Sign in once on each machine.`,
      );
    case 'docker.configure.kubernetes':
      return text(
        $localize`:@@setup.caption.oci-pull-secret:Creates an image pull secret. Name it under \`imagePullSecrets\` of your pods.`,
        $localize`:@@setup.fold.kubernetes:For a Kubernetes cluster`,
        true,
      );
    case 'docker.publish':
    case 'podman.publish':
      return text($localize`:@@setup.caption.oci-push:Name a local image below this repository, then push it.`);
    case 'helm.publish':
      return text($localize`:@@setup.caption.helm-push:Package the chart, then push it below this repository.`);
    // The clients of models (formats/oci.md R-OCI-050): Model Runner's mirror of Docker Hub's names is a remote's bound host.
    case 'docker-model.configure.mirror':
      return text(
        $localize`:@@setup.caption.model-runner-mirror:Model Runner then pulls Docker Hub's models through this repository. Set it where Model Runner runs, before it starts.`,
        $localize`:@@setup.fold.model-runner-mirror:As Model Runner's mirror`,
      );
    case 'docker-model.publish':
      return text($localize`:@@setup.caption.model-runner-push:Packs a GGUF file into a model and pushes it below this repository. The path must be absolute.`);
    case 'modctl.publish':
      return text($localize`:@@setup.caption.modctl-push:Builds the model a \`Modelfile\` names, then pushes it below this repository.`);
    case 'kit.publish':
      return text($localize`:@@setup.caption.kit-push:Packs the folder of a \`Kitfile\`, then pushes it below this repository.`);
    case 'oras.publish':
      return text($localize`:@@setup.caption.oras-push:Pushes the file as an artifact below this repository.`);
    // wkg has no login: it reads its credential from two variables of the shell (formats/oci.md R-OCI-054, Q-OCI-326).
    case 'wkg.configure.shell':
      return text(
        reader.anonymous
          ? $localize`:@@setup.caption.oci-login-anonymous:Not needed to pull: this repository can be read without signing in.`
          : $localize`:@@setup.caption.wkg-env:Run in the shell that runs wkg. The token stays in the shell, off every command line.`,
      );
    case 'wkg.publish':
      return text($localize`:@@setup.caption.wkg-push:Pushes a WebAssembly component or module below this repository.`);
    case 'docker.install.cache-from':
      return text($localize`:@@setup.caption.cache-from:Builds with the layers of this cache that still match.`);
    case 'docker.install.cache-to':
      return text(
        $localize`:@@setup.caption.cache-to:Builds with this cache and writes it back with every layer. Needs a builder of the \`docker-container\` driver.`,
      );
    case 'docker.publish.buildx':
      return text($localize`:@@setup.caption.oci-buildx:Or build for two platforms and push in one go.`);
    case 'apt.configure.shell':
    case 'apt.configure.shell-scoped':
      return text($localize`:@@setup.caption.apt-configure:Installs the signing key and adds the repository as a verified source. Run it again after a key rotation.`);
    case 'apt.configure.shell.configure':
    case 'apt.configure.shell.configure-scoped':
      return text(
        $localize`:@@setup.caption.apt-upstream:Verifies against the archive's own keyring instead of a key of Quader's.`,
        $localize`:@@setup.fold.apt-upstream:Remote without upstream keys`,
      );
    case 'apt.configure.list':
    case 'apt.configure.list-scoped':
      return text($localize`:@@setup.caption.apt-list:Install the key file as above first.`, $localize`:@@setup.fold.apt-list:As a one-line .list file`);
    case 'apt.publish.curl':
    case 'apk.publish.curl':
    case 'apk-openwrt.publish.curl':
      return text($localize`:@@setup.caption.apt-publish:The package is in the index within moments.`);
    // apk's keys are files a key rotation adds to; a remote passes the distribution's signed indexes through (formats/alpine.md R-APK-021).
    case 'apk.configure.local':
      return text($localize`:@@setup.caption.apk-local:Run as root. Installs the keys and adds the repository's lines. Repeat after a key rotation.`);
    case 'apk.configure.remote':
      return text($localize`:@@setup.caption.apk-remote:Run as root. Points the lines of Alpine's mirrors at this repository; apk keeps checking Alpine's own keys.`);
    case 'apk.configure.virtual':
      return text($localize`:@@setup.caption.apk-virtual:Run as root. Installs the keys, points Alpine's mirror lines here and adds its lines. Repeat after a key rotation.`);
    case 'apk-openwrt.configure.local':
      return text($localize`:@@setup.caption.apk-openwrt-local:Run as root. Installs the keys and adds a list file only root reads. Repeat after a key rotation.`);
    case 'apk-openwrt.configure.remote':
      return text($localize`:@@setup.caption.apk-openwrt-remote:Run as root. Points OpenWrt's feeds at this repository; apk keeps checking OpenWrt's own keys.`);
    case 'apk-openwrt.configure.virtual':
      return text($localize`:@@setup.caption.apk-openwrt-virtual:Run as root. Installs the keys, points OpenWrt's feeds here and adds its list file. Repeat after a key rotation.`);
    // dnf and zypper (formats/rpm.md R-RPM-025): one configure snippet per class, for the folder the page's field names.
    case 'dnf.configure.shell':
    case 'zypper.configure.shell':
      return text($localize`:@@setup.caption.rpm-configure:Installs the signing key and adds the folder chosen above. Run it again after a key rotation.`);
    case 'dnf.configure.remote':
    case 'zypper.configure.remote':
      return text($localize`:@@setup.caption.rpm-remote:Adds the folder chosen above. The client checks each package with the distribution's or the upstream's key.`);
    case 'dnf.install':
    case 'zypper.install':
      return text(null);
    case 'dnf.publish.curl':
    case 'zypper.publish.curl':
      return text($localize`:@@setup.caption.rpm-publish:Uploads into the folder chosen above. The package is in the folder's index within moments.`);
    case 'ansible-galaxy.configure.ansible-cfg':
      return text($localize`:@@setup.caption.ansible-cfg:Save next to your playbooks, or as \`~/.ansible.cfg\`.`);
    case 'ansible-galaxy.configure.token-env':
      return text(reader.anonymous ? null : $localize`:@@setup.caption.ansible-token-env:\`ansible.cfg\` does not expand variables, so the token comes from this one.`);
    case 'ansible-galaxy.configure.token-env-powershell':
      return text(null, inPowerShell, true);
    case 'ansible-galaxy.configure.token-env-cmd':
      return text(null, $localize`:@@setup.fold.cmd:In cmd`, true);
    case 'ansible-galaxy.configure.netrc':
      return text(
        $localize`:@@setup.caption.ansible-netrc:A role download falls back to \`~/.netrc\`. One line serves every repository on this host.`,
        $localize`:@@setup.fold.roles:To install roles`,
        true,
      );
    case 'ansible-galaxy.install.requirements':
      return text(
        $localize`:@@setup.caption.ansible-requirements:Install it with \`ansible-galaxy collection install -r requirements.yml\`.`,
        $localize`:@@setup.fold.requirements:With a requirements.yml`,
      );
    case 'freshclam.configure.conf':
      return text($localize`:@@setup.caption.freshclam-conf:Put this line into \`freshclam.conf\` of each ClamAV installation. \`PrivateMirror\` replaces ClamAV's own network.`);
    case 'freshclam.install':
      return text($localize`:@@setup.caption.freshclam-run:Run it once: it fetches each database whole, then reports each as up to date.`);
    case 'ansible-galaxy.install.role-requirements':
      // A role's requirements.yml (R-ANS-056, Q-ANS-114).
      return text(
        $localize`:@@setup.caption.ansible-role-requirements:Install it with \`ansible-galaxy role install -r requirements.yml\`.`,
        $localize`:@@setup.fold.requirements:With a requirements.yml`,
      );
    case 'ansible-galaxy.publish.collection':
      return text($localize`:@@setup.caption.ansible-publish-server:Publishes an archive built with \`ansible-galaxy collection build\` to the server of \`ansible.cfg\`, with the token in its variable.`);
    case 'npm.verify.signatures':
      return text($localize`:@@setup.caption.verify-npm-signatures:Run it in your project: checks the registry signatures of every installed package, this installation's of your own packages included.`);
    default:
      // The tab Verify of every client of a format Quader attests (signatures.md R-SIG-056): one sentence for all of them.
      if (id.endsWith('.verify.attestation')) {
        return text($localize`:@@setup.caption.verify-attestation:Checks with cosign, offline, that this installation received the artifact and what its checks found. Replace the marked values.`);
      }
      return null;
  }
}
