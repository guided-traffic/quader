#!/usr/bin/env bash
# Which e2e legs of Test and Release a change runs (owner, 2026-11-20; Q-ARCH-540 to Q-ARCH-543,
# docs/developer/releasing.md#which-e2e-legs-a-change-runs). The job e2e-scope of release.yml runs it once per run, on the
# cheapest runner class, and hands the answer to the legs as job outputs, so a leg that does not apply is a skipped job and takes
# no runner.
#
#   EVENT=<github.event_name> BEFORE=<before> HEAD=<head> e2e-legs.sh
#       writes <leg>=true|false for every leg to GITHUB_OUTPUT, and to the log and the job summary why; on a push BEFORE is
#       github.event.before and HEAD github.sha, on a pull request BEFORE is the base commit and HEAD the head commit of the pull
#       request; and screens=<formats>|none|all, the formats whose screens the UI layout checks render whole (rule 3)
#   e2e-legs.sh --classify
#       reads paths on standard input and prints "<path><TAB><format legs, shared or none>[ + <bastion, vuln>]" for each;
#       `git ls-files | .github/scripts/e2e-legs.sh --classify` shows the whole tree as the rules see it
#   e2e-legs.sh --lists
#       prints "<list><TAB><pattern>" for every pattern of every list
#   e2e-legs.sh --owner job|pin <name>...
#       prints the leg that owns each job of release.yml or pin of tools/versions.env, one line per name in their order (none or
#       shared when no leg does)
#   e2e-legs.sh --screens
#       reads paths on standard input and prints "<path><TAB><formats whose screens it renders whole, or none>" for each
#
# The legs decided here: npm, nuget, oci, deb, ansible, terraform, huggingface, ollama, pypi, helm, go, maven, rpm, apk, conda, cargo, composer, rubygems, pub, conan, cran, vsx and hex (each format's own leg), bastion and vuln. The legs push,
# access-long and ci run on every change and are not decided here.
#
# 1. A dispatch runs every leg. A push without a commit to compare with (the first push of a branch, or a BEFORE that is not in
#    the clone), a pull request whose base or head is not in the clone and any error of this script run the legs of shared code
#    (UNDECIDED: the reference leg, bastion and vuln) with a warning; every format's set runs in the nightly.
# 2. A push is judged by its changed paths (git diff --no-renames --name-only BEFORE HEAD: a renamed file counts at its old and at
#    its new place), a pull request by the paths its head changed since the merge base with its base (git merge-base), by the same
#    rules, so that a dependency bot's pull request takes the legs its change concerns and not every leg:
#    a. A format's leg runs when a path is on that format's list (format_paths).
#    b. A path on no format's list is shared code and runs the reference leg, npm, unless it is on the list of paths that start no
#       format leg (no_format_leg, less no_format_leg_except) or under web/ (web_no_format_leg). There is no third way: a path
#       that is on no list at all is shared code by this rule and starts npm, never nothing. The leg template
#       .github/workflows/e2e-leg.yml, the steps of every format's leg, is such a path (Q-ARCH-1097): the nightly runs it for every format.
#    c. Two shared files are judged per changed line, on the old and on the new side: in .github/workflows/release.yml a line
#       belongs to the job it stands in, with the comment block above the job's key (a leg's own job starts that leg; the header and
#       the jobs image and e2e-scope, which every leg depends on, are shared; every other job starts no leg), and in
#       tools/versions.env to the variable it sets or, for a comment or a blank line, to the variable below it (the pins of a
#       format's client images are that format's, every other pin is shared).
#    d. The legs bastion and vuln keep the lists their jobs had (bastion_paths, vuln_paths), each judged on its own; in release.yml
#       their own job starts them too.
# 3. The same paths decide which formats' screens the UI layout checks render whole (Q-ARCH-1096; every other format's screens
#    render as far as its budget names them, web/e2e/renders/selection.ts, and whole in the nightly): a path that starts a format's
#    leg renders that format's screens, shared code npm's; under web/ (but a unit test and the browser journeys) a file whose name
#    names a format renders that format's, any other npm's; the packages of the formats without a leg (generic and clamav) render
#    theirs. A dispatch renders every screen; an undecided change renders what shared code renders.
#
# Tested by internal/tools/ciworkflows/e2elegs_test.go, against a git repository of its own and without the network. It runs on
# the bash 3.2 of macOS (no associative arrays, no mapfile); the fail-open on an error inside a command substitution needs
# inherit_errexit (bash 4.4), which the runners have.
set -Eeuo pipefail
shopt -s inherit_errexit 2>/dev/null || true

FORMATS="npm nuget oci deb ansible terraform huggingface ollama pypi helm go maven rpm apk conda cargo composer rubygems pub conan cran vsx hex"
NON_FORMAT_LEGS="bastion vuln"
LEGS="$FORMATS $NON_FORMAT_LEGS"
REFERENCE=npm
# The formats of the render set (web/e2e/renders/selection.ts): every registered format, those without a leg among them.
SCREEN_FORMATS="ansible apk cargo clamav composer conan conda cran deb generic go helm hex huggingface maven npm nuget oci ollama pub pypi rpm rubygems terraform vsx"
# What a change that cannot be judged runs: what shared code runs, and the legs whose cost does not grow with the formats.
UNDECIDED="$REFERENCE $NON_FORMAT_LEGS"

# list: sets LIST to the patterns of the here-document on standard input, one per line, the empty lines left out. A builtin read
# and no subshell: the lists are read at every start, and a cat in a command substitution for each cost a start about 60 ms.
list() {
  local re
  LIST=""
  while IFS= read -r re; do
    if [ -n "$re" ]; then LIST="$LIST${LIST:+$'\n'}$re"; fi
  done
}

# The paths that are a format's alone, as extended regular expressions on the path from the repository root, and why each is the
# format's: its package (internal/formats/<format>) and its data port (internal/formatdata/<format>) hold its protocol and its
# tables; a file of a shared package under internal/ or cmd/ whose name carries the format's name as a word (its configuration,
# audit events, wiring, admin command, importer, backup fix-up, queries and migrations) exists for that format only; its counting
# test upstream (test/<format>stub) and the manifests that start the upstream, the client pods and, for OCI, the one Bastion of its
# set serve its set only; its e2e tests are named <format>_ and its client images live in their own directory. Per format besides:
# npm's client matrix image is test/e2e/clients; NuGet's golden vectors (tools/nugetvectors) and its reference solution (perf/nuget)
# are NuGet's; OCI's API is the registry root (internal/api/registry) with its token service (internal/auth/registrytoken, but the
# malware scanner's blob token, shared_inside_format), their wiring and audit event; OpenPGP (internal/openpgp) is on no list, so shared code: Debian, Helm's provenance, Terraform, the repositories
# and the signature anchors import it; Hugging Face's counting test
# upstream is test/hfstub, after the Hub's short name; Ollama's key, the credential of its handshake, is read by internal/auth/ollamakey
# alone; Helm's set runs the push plugin of its pin (HELM_PUSH_VERSION) and no client image; Go's word is its package clause gomod
# (Q-GO-1), as the word go would take nearly every file below internal/ and cmd/, and its set runs the go command of go.mod and no
# client image; Maven's one client image holds Gradle too (Q-MVN-23), so Gradle has no list of its own; RPM's word rule takes its own
# files of the shared packages (its queries, migrations, wiring, settings, presets), and its leg starts on no change of the custody of
# signing keys or the index builds it shares with Debian (internal/repokeys, internal/formats/indexbuild); apk's word matches no file of
# another format (condapkg has no separator before it); conda's word takes its own files of the shared packages (its wiring, settings,
# backup fix-up, queries and migrations, the malware scanner's case of its zip members) and no other format's; cargo's word takes Cargo's
# own files of the shared packages (its wiring, its backup fix-up, its queries and migration, the test of its bare token) and no file of
# another format; composer's word takes Composer's own files of the shared packages (its wiring, its backup fix-up, its queries and
# migrations) and no file of another format; rubygems' word takes RubyGems' own files of the shared packages (its wiring, settings,
# backup fix-up, queries and migrations) and no file of another format (Q-GEMS-1); pub's word begins after a directory or an underscore
# and never after a dot, as the public keys of apk and OpenPGP end in .pub, and takes pub's own files of the shared packages (its wiring,
# backup fix-up, queries and migration); conan's word takes Conan's own files of the shared packages (its wiring, backup fix-up, queries
# and migration) and no file of another format (Q-CONAN-1), and the scheme of Conan's signing plugin (internal/signatures/scheme/conanplugin,
# no separator after the word) stays shared code, as the set signs nothing; cran's word takes CRAN's own files of the shared packages (its
# wiring, backup fix-up, queries and migration, and the OpenPGP scheme's reader of an R package's SHA256 file) and no file of another
# format; vsx's word takes the VS Code extension format's own files of the shared packages (its wiring, backup fix-up, queries and
# migrations) and no file of another format, and the scheme of Open VSX's signature (internal/signatures/scheme/openvsx, no separator
# before the word) stays shared code, as the set checks no stored signature; hex's word takes Hex's own files of the shared packages (its
# backup fix-up, queries and migrations, the validation of its settings) and no file of another format. A format's browser
# journeys (web/e2e/formats/<format>, Q-ARCH-1095) are its leg's own tests, as its e2e tests are; the harness they run on and the
# screens they open are under web/ and start no format leg (web_no_format_leg).
format_paths() {
  case $1 in
    npm)
      list <<'EOF'
^internal/formats/npm/
^internal/formatdata/npm/
^(internal|cmd)/(.*[/_.])?npm([/_.]|$)
^test/npmstub/
^deploy/dev/npmstub\.yaml$
^test/e2e/npm_
^test/e2e/clients/
^web/e2e/formats/npm/
EOF
      ;;
    nuget)
      list <<'EOF'
^internal/formats/nuget/
^internal/formatdata/nuget/
^(internal|cmd)/(.*[/_.])?nuget([/_.]|$)
^test/nugetstub/
^deploy/dev/nugetstub\.yaml$
^deploy/dev/chocolatey-client\.yaml$
^test/e2e/nuget_
^test/e2e/nugetclients/
^tools/nugetvectors/
^perf/nuget/
^web/e2e/formats/nuget/
EOF
      ;;
    oci)
      list <<'EOF'
^internal/formats/oci/
^internal/formatdata/oci/
^(internal|cmd)/(.*[/_.])?oci([/_.]|$)
^internal/api/registry/
^internal/auth/registrytoken/
^internal/app/wire_registry\.go$
^internal/audit/events_registry_token\.go$
^test/ocistub/
^deploy/dev/(ocistub|oci-clients|oci-bastion|oci-bastion-chart)\.yaml$
^test/e2e/oci_
^test/e2e/ociclients/
EOF
      ;;
    deb)
      list <<'EOF'
^internal/formats/deb/
^internal/formatdata/deb/
^(internal|cmd)/(.*[/_.])?deb([/_.]|$)
^test/debstub/
^deploy/dev/(debstub|apt-clients)\.yaml$
^test/e2e/deb_
^test/e2e/aptclients/
^web/e2e/formats/deb/
EOF
      ;;
    ansible)
      list <<'EOF'
^internal/formats/ansible/
^internal/formatdata/ansible/
^(internal|cmd)/(.*[/_.])?ansible([/_.]|$)
^test/ansiblestub/
^deploy/dev/(ansiblestub|ansible-clients)\.yaml$
^test/e2e/ansible_
^test/e2e/ansibleclients/
^web/e2e/formats/ansible/
EOF
      ;;
    terraform)
      list <<'EOF'
^internal/formats/terraform/
^internal/formatdata/terraform/
^(internal|cmd)/(.*[/_.])?terraform([/_.]|$)
^test/terraformstub/
^deploy/dev/(terraformstub|terraform-clients)\.yaml$
^test/e2e/terraform_
^test/e2e/terraformclients/
EOF
      ;;
    huggingface)
      list <<'EOF'
^internal/formats/huggingface/
^internal/formatdata/huggingface/
^(internal|cmd)/(.*[/_.])?huggingface([/_.]|$)
^test/hfstub/
^deploy/dev/(hfstub|huggingface-clients)\.yaml$
^test/e2e/huggingface_
^test/e2e/huggingfaceclients/
EOF
      ;;
    ollama)
      list <<'EOF'
^internal/formats/ollama/
^internal/formatdata/ollama/
^(internal|cmd)/(.*[/_.])?ollama([/_.]|$)
^internal/auth/ollamakey/
^test/ollamastub/
^deploy/dev/(ollamastub|ollama-clients)\.yaml$
^test/e2e/ollama_
^test/e2e/ollamaclients/
EOF
      ;;
    pypi)
      list <<'EOF'
^internal/formats/pypi/
^internal/formatdata/pypi/
^(internal|cmd)/(.*[/_.])?pypi([/_.]|$)
^test/pypistub/
^deploy/dev/(pypistub|pypi-clients)\.yaml$
^test/e2e/pypi_
^test/e2e/pypiclients/
EOF
      ;;
    helm)
      list <<'EOF'
^internal/formats/helm/
^internal/formatdata/helm/
^(internal|cmd)/(.*[/_.])?helm([/_.]|$)
^test/helmstub/
^deploy/dev/helmstub\.yaml$
^test/e2e/helm_
EOF
      ;;
    go)
      list <<'EOF'
^internal/formats/go/
^internal/formatdata/go/
^(internal|cmd)/(.*[/_.])?gomod([/_.]|$)
^test/gostub/
^deploy/dev/gostub\.yaml$
^test/e2e/go_
EOF
      ;;
    maven)
      list <<'EOF'
^internal/formats/maven/
^internal/formatdata/maven/
^(internal|cmd)/(.*[/_.])?maven([/_.]|$)
^test/mavenstub/
^deploy/dev/(mavenstub|maven-clients)\.yaml$
^test/e2e/maven_
^test/e2e/mavenclients/
EOF
      ;;
    rpm)
      list <<'EOF'
^internal/formats/rpm/
^internal/formatdata/rpm/
^(internal|cmd)/(.*[/_.])?rpm([/_.]|$)
^test/rpmstub/
^deploy/dev/(rpmstub|rpm-clients)\.yaml$
^test/e2e/rpm_
^test/e2e/rpmclients/
EOF
      ;;
    apk)
      list <<'EOF'
^internal/formats/apk/
^internal/formatdata/apk/
^(internal|cmd)/(.*[/_.])?apk([/_.]|$)
^test/apkstub/
^deploy/dev/(apkstub|apk-clients)\.yaml$
^test/e2e/apk_
^test/e2e/apkclients/
EOF
      ;;
    conda)
      list <<'EOF'
^internal/formats/conda/
^internal/formatdata/conda/
^(internal|cmd)/(.*[/_.])?conda([/_.]|$)
^test/condastub/
^deploy/dev/(condastub|conda-clients)\.yaml$
^test/e2e/conda_
^test/e2e/condaclients/
EOF
      ;;
    cargo)
      list <<'EOF'
^internal/formats/cargo/
^internal/formatdata/cargo/
^(internal|cmd)/(.*[/_.])?cargo([/_.]|$)
^test/cargostub/
^deploy/dev/(cargostub|cargo-clients)\.yaml$
^test/e2e/cargo_
^test/e2e/cargoclients/
EOF
      ;;
    composer)
      list <<'EOF'
^internal/formats/composer/
^internal/formatdata/composer/
^(internal|cmd)/(.*[/_.])?composer([/_.]|$)
^test/composerstub/
^deploy/dev/(composerstub|composer-clients)\.yaml$
^test/e2e/composer_
^test/e2e/composerclients/
EOF
      ;;
    rubygems)
      list <<'EOF'
^internal/formats/rubygems/
^internal/formatdata/rubygems/
^(internal|cmd)/(.*[/_.])?rubygems([/_.]|$)
^test/rubygemsstub/
^deploy/dev/(rubygemsstub|rubygems-clients)\.yaml$
^test/e2e/rubygems_
^test/e2e/rubygemsclients/
EOF
      ;;
    pub)
      list <<'EOF'
^internal/formats/pub/
^internal/formatdata/pub/
^(internal|cmd)/(.*[/_])?pub([/_.]|$)
^test/pubstub/
^deploy/dev/(pubstub|pub-clients)\.yaml$
^test/e2e/pub_
^test/e2e/pubclients/
EOF
      ;;
    conan)
      list <<'EOF'
^internal/formats/conan/
^internal/formatdata/conan/
^(internal|cmd)/(.*[/_.])?conan([/_.]|$)
^test/conanstub/
^deploy/dev/(conanstub|conan-clients)\.yaml$
^test/e2e/conan_
^test/e2e/conanclients/
EOF
      ;;
    cran)
      list <<'EOF'
^internal/formats/cran/
^internal/formatdata/cran/
^(internal|cmd)/(.*[/_.])?cran([/_.]|$)
^test/cranstub/
^deploy/dev/(cranstub|cran-clients)\.yaml$
^test/e2e/cran_
^test/e2e/cranclients/
EOF
      ;;
    vsx)
      list <<'EOF'
^internal/formats/vsx/
^internal/formatdata/vsx/
^(internal|cmd)/(.*[/_.])?vsx([/_.]|$)
^test/vsxstub/
^deploy/dev/(vsxstub|vsx-clients)\.yaml$
^test/e2e/vsx_
^test/e2e/vsxclients/
EOF
      ;;
    hex)
      list <<'EOF'
^internal/formats/hex/
^internal/formatdata/hex/
^(internal|cmd)/(.*[/_.])?hex([/_.]|$)
^test/hexstub/
^deploy/dev/(hexstub|hex-clients)\.yaml$
^test/e2e/hex_
^test/e2e/hexclients/
EOF
      ;;
  esac
}

# Inside a format's tree but every format's: the forwarder that every client image copies in, and the blob token of the registry
# token service, with which the malware scanner reads a blob of any format (R-MAL-006).
shared_inside_format() {
  list <<'EOF'
^test/e2e/clients/fwd/
^internal/auth/registrytoken/blob
EOF
}

# The paths that start no format leg, because no format leg builds, deploys or reads them: the documentation, the Markdown files
# at the root, the integration tier and the client of Ollama's request sequences it sends (test/ollamaclient; nothing outside
# test/integration imports either), Go test files (Go builds a _test.go file into its own package's test binary only, never into
# the image, the driver or the e2e tests of another package), the developer tools
# and the architecture tests (neither the binaries nor test/e2e import internal/tools or internal/archtest), the chart's render
# tests, the compatibility check, the coverage report, semantic-release's tooling (the root package.json, hack/), the doubles that
# deploy/dev/e2e.sh starts only for other sets (the test advisory source for the vuln sets, QUADER_E2E_OSVSTUB; the CI issuer for
# ci, access-long and backup, QUADER_E2E_OIDCSTUB), the Bastion's chart (deployed by deploy/dev/bastion.sh alone), the UI
# development profile of the layout checks (deploy/ui-dev and its sign-in provider test/devidp), the other workflows and the
# nightly's selection of legs and images, and the configuration and scripts of jobs that start no cluster (golangci-lint, the two Trivy scans and
# the report of the scan of the images the chart runs, Renovate, semantic-release, actionlint), and the nightly's record of a leg's
# neighbours (tools/neighbours, which only performance.yml runs). A compile error in a file here that a
# leg would build is the lint job's (golangci-lint builds every tag).
no_format_leg() {
  list <<'EOF'
^docs/
^[^/]+\.md$
^test/integration/
^test/ollamaclient/
_test\.go$
^internal/(tools|archtest)/
^test/(chart|compat|coverage)/
^(package|package-lock)\.json$
^hack/
^test/(osvstub|oidcstub|devidp)/
^deploy/dev/(osvstub|oidcstub)\.yaml$
^deploy/helm/quader-bastion/
^deploy/ui-dev/
^\.github/workflows/(performance|build|renovate)\.yml$
^\.github/actions/select-leg/
^\.github/scripts/nightly-images\.(sh|sets)$
^(\.golangci\.yml|\.trivyignore\.yaml|\.trivyignore-upstream\.yaml|renovate\.json|\.releaserc\.json|\.github/actionlint\.yaml)$
^\.github/scripts/upstream-image-report\.sh$
^tools/neighbours/
EOF
}

# The exceptions to no_format_leg: the manual is embedded in the binary, and the e2e tests are what the legs run.
no_format_leg_except() {
  list <<'EOF'
^docs/manual/
^test/e2e/
EOF
}

# The UI starts no format leg (owner, 2026-11-20; Q-ARCH-542, Q-ARCH-1095), but a format's own browser journeys, which its list names
# (web/e2e/formats/<format>/). The screens, the journeys' harness (the Playwright configs, the global setup, support.ts, the tsconfig)
# and the web workspace's package files are what access-long runs on every change, beside the UI layout checks and the web unit tests;
# what only a format's journey shows of a change of them is found in the nightly, where every format's set runs.
web_no_format_leg() {
  list <<'EOF'
^web/
EOF
}

# The list of the bastion leg, as its job had it (R-BAS-049): the Bastion's packages, its chart, its spec, its e2e profile and
# suite and its browser journey.
bastion_paths() {
  list <<'EOF'
^internal/bastion/
^internal/bastionmain/
^deploy/helm/quader-bastion/
^docs/spec/bastion\.md$
^deploy/dev/bastion
^deploy/dev/values-bastion
^test/e2e/bastion
^web/e2e/bastion
^web/e2e/playwright\.bastion
EOF
}

# The list of the vuln leg, as its job had it (R-VULN-029): the scanning, the parts of npm and NuGet that answer an audit, the core
# paths a blocked download goes through, its queries, its API, its test advisory source and e2e profile, the e2e harness, the
# NuGet clients its set uses, its screens and browser journeys, its spec. Two patterns of the old list matched no file
# (queries/vuln_ was anchored at the root; internal/api/v1/vuln_api names no file); they stand here as the paths they meant.
# The role scanner's paths outside internal/vuln/ follow it, each the scanner's alone, so that no shared path starts the leg
# (R-VULN-046): the program quader-grype (a module of its own, R-VULN-057), the wiring of the role and of the scanning, the scan token's file, the scan listener's routes of the image scanner's
# database, the chart template of the image scanner's unit (vuln-scanner-grype or vuln-scanner-trivy) and its chart test. The malware scanning's own paths follow, each its alone (R-MAL-030): its packages, its wiring, the templates of
# malware-scanner-clamav and malware-updater-freshclam and their chart test, the blob token with which the malware scanner reads a
# blob; its end-to-end case is in the set vuln.
vuln_paths() {
  list <<'EOF'
^internal/vuln/
^cmd/quader-grype/
^internal/app/wire_(scanner|vuln)
^internal/auth/registrytoken/scan
^internal/api/scanlisten/trivydb
^deploy/helm/quader/templates/(vuln-scanner|_vuln)
^test/chart/vuln_scanner_
^internal/malware/
^internal/app/wire_malware
^internal/auth/registrytoken/blob
^deploy/helm/quader/templates/(malware-scanner-clamav|malware-updater-freshclam|_malware)
^test/chart/malware_
^internal/formats/(npm|nuget)/(vuln|handlers_audit|errors)
^internal/formathost/
^internal/items/
^internal/files/
^internal/proxy/
^internal/meta/postgres/queries/vuln_
^internal/api/v1/vulnerabilities_
^test/osvstub/
^deploy/dev/osvstub
^deploy/dev/values-vuln
^deploy/dev/e2e\.sh$
^test/e2e/vuln
^test/e2e/nugetclients/
^web/src/app/features/vulnerabilities/
^web/e2e/vuln/
^web/e2e/playwright\.vuln
^web/e2e/npm-publish
^docs/spec/vulnerability-scanning\.md$
EOF
}

# The owner of a job of release.yml: a leg's own job starts that leg; the header and the jobs every leg depends on (image, whose
# image the legs load, and e2e-scope, this decision) are shared; every other job starts no leg.
workflow_job_owner() {
  case $1 in
    e2e-npm) echo npm ;;
    e2e-nuget) echo nuget ;;
    e2e-oci) echo oci ;;
    e2e-deb) echo deb ;;
    e2e-ansible) echo ansible ;;
    e2e-terraform) echo terraform ;;
    e2e-huggingface) echo huggingface ;;
    e2e-ollama) echo ollama ;;
    e2e-pypi) echo pypi ;;
    e2e-helm) echo helm ;;
    e2e-go) echo go ;;
    e2e-maven) echo maven ;;
    e2e-rpm) echo rpm ;;
    e2e-apk) echo apk ;;
    e2e-conda) echo conda ;;
    e2e-cargo) echo cargo ;;
    e2e-composer) echo composer ;;
    e2e-rubygems) echo rubygems ;;
    e2e-pub) echo pub ;;
    e2e-conan) echo conan ;;
    e2e-cran) echo cran ;;
    e2e-vsx) echo vsx ;;
    e2e-hex) echo hex ;;
    e2e-bastion) echo bastion ;;
    e2e-vuln) echo vuln ;;
    header|image|e2e-scope) echo shared ;;
    *) echo none ;;
  esac
}

# The owner of a pin of tools/versions.env: the pins of a format's client images (and of NuGet's golden vectors) are that
# format's, the releases of Terraform and OpenTofu too, which the acceptance tests of the Terraform provider also run
# (test/integration/tfprovider, in no e2e leg), the push plugin of Helm's set, and the releases of Maven and Gradle with their checksums,
# which only the Maven client image reads; ClamAV's image is the leg vuln's, whose set loads it into kind and runs the malware
# scanning with it (deploy/dev/values-vuln.yaml), and no other leg's. Trivy's image stays the leg vuln's although that set scans with
# Grype since R-VULN-057 (Trivy's real test is make test-analysers of the container scan): as a shared pin it would start the
# reference leg instead. The PyPI set's Python image is also the base of the Conan client image (test/e2e/conanclients), so a move of it
# starts both legs. Every other pin is shared.
pin_owner() {
  case $1 in
    TRIVY_IMAGE|CLAMAV_IMAGE) echo vuln ;;
    E2E_CLIENTS_*) echo npm ;;
    E2E_NUGETCLIENTS_*|NUGETVECTORS_*|NUGET_VERSIONING_*) echo nuget ;;
    E2E_OCICLIENTS_*) echo oci ;;
    E2E_APTCLIENTS_*) echo deb ;;
    E2E_ANSIBLECLIENTS_*) echo ansible ;;
    E2E_TERRAFORMCLIENTS_*|TERRAFORM_*|TOFU_*) echo terraform ;;
    E2E_HUGGINGFACECLIENTS_*) echo huggingface ;;
    E2E_OLLAMACLIENTS_*) echo ollama ;;
    E2E_PYPICLIENTS_IMAGE) echo pypi conan ;;
    E2E_PYPICLIENTS_*) echo pypi ;;
    HELM_PUSH_*) echo helm ;;
    E2E_MAVENCLIENTS_*|MAVEN_VERSION|MAVEN_SHA512|GRADLE_VERSION|GRADLE_SHA256) echo maven ;;
    E2E_RPMCLIENTS_*) echo rpm ;;
    E2E_APKCLIENTS_*) echo apk ;;
    E2E_CONDACLIENTS_*) echo conda ;;
    E2E_CARGOCLIENTS_*) echo cargo ;;
    E2E_COMPOSERCLIENTS_*) echo composer ;;
    E2E_RUBYGEMSCLIENTS_*) echo rubygems ;;
    E2E_PUBCLIENTS_*) echo pub ;;
    E2E_CONANCLIENTS_*) echo conan ;;
    E2E_CRANCLIENTS_*) echo cran ;;
    E2E_VSXCLIENTS_*) echo vsx ;;
    E2E_HEXCLIENTS_*) echo hex ;;
    *) echo shared ;;
  esac
}

# The lists, read once.
format_paths npm; L_npm=$LIST
format_paths nuget; L_nuget=$LIST
format_paths oci; L_oci=$LIST
format_paths deb; L_deb=$LIST
format_paths ansible; L_ansible=$LIST
format_paths terraform; L_terraform=$LIST
format_paths huggingface; L_huggingface=$LIST
format_paths ollama; L_ollama=$LIST
format_paths pypi; L_pypi=$LIST
format_paths helm; L_helm=$LIST
format_paths go; L_go=$LIST
format_paths maven; L_maven=$LIST
format_paths rpm; L_rpm=$LIST
format_paths apk; L_apk=$LIST
format_paths conda; L_conda=$LIST
format_paths cargo; L_cargo=$LIST
format_paths composer; L_composer=$LIST
format_paths rubygems; L_rubygems=$LIST
format_paths pub; L_pub=$LIST
format_paths conan; L_conan=$LIST
format_paths cran; L_cran=$LIST
format_paths vsx; L_vsx=$LIST
format_paths hex; L_hex=$LIST
shared_inside_format; L_shared_inside=$LIST
no_format_leg; L_none=$LIST
no_format_leg_except; L_none_except=$LIST
web_no_format_leg; L_web=$LIST
bastion_paths; L_bastion=$LIST
vuln_paths; L_vuln=$LIST

# matches <patterns> <path>: whether one of the patterns (one per line, none empty) matches the path. The patterns are tried as one
# expression of their alternatives, without a here-string or a loop, which cost --classify 2.6 ms a path.
matches() {
  local re
  [ -n "$1" ] || return 1
  re="(${1//$'\n'/)|(})"
  [[ $2 =~ $re ]]
}

# format_list <format>: sets LIST to the patterns of the format.
format_list() {
  case $1 in
    npm) LIST=$L_npm ;;
    nuget) LIST=$L_nuget ;;
    oci) LIST=$L_oci ;;
    deb) LIST=$L_deb ;;
    ansible) LIST=$L_ansible ;;
    terraform) LIST=$L_terraform ;;
    huggingface) LIST=$L_huggingface ;;
    ollama) LIST=$L_ollama ;;
    pypi) LIST=$L_pypi ;;
    helm) LIST=$L_helm ;;
    go) LIST=$L_go ;;
    maven) LIST=$L_maven ;;
    rpm) LIST=$L_rpm ;;
    apk) LIST=$L_apk ;;
    conda) LIST=$L_conda ;;
    cargo) LIST=$L_cargo ;;
    composer) LIST=$L_composer ;;
    rubygems) LIST=$L_rubygems ;;
    pub) LIST=$L_pub ;;
    conan) LIST=$L_conan ;;
    cran) LIST=$L_cran ;;
    vsx) LIST=$L_vsx ;;
    hex) LIST=$L_hex ;;
  esac
}

# classify <path>: sets FORMATS_OF to the format legs the path starts, "shared" or "none", and OTHERS_OF to bastion and vuln where
# their lists name it.
classify() {
  local p=$1 f
  FORMATS_OF=""
  OTHERS_OF=""
  if matches "$L_none" "$p" && ! matches "$L_none_except" "$p"; then
    FORMATS_OF=none
  elif matches "$L_shared_inside" "$p"; then
    FORMATS_OF=shared
  else
    for f in $FORMATS; do
      format_list "$f"
      if matches "$LIST" "$p"; then
        FORMATS_OF="$FORMATS_OF${FORMATS_OF:+ }$f"
      fi
    done
    if [ -z "$FORMATS_OF" ] && matches "$L_web" "$p"; then
      FORMATS_OF=none
    fi
    FORMATS_OF=${FORMATS_OF:-shared}
  fi
  if matches "$L_bastion" "$p"; then OTHERS_OF=bastion; fi
  if matches "$L_vuln" "$p"; then OTHERS_OF="$OTHERS_OF${OTHERS_OF:+ }vuln"; fi
  return 0
}

# line_names <workflow|pins> <file>: one name per line of the file, in order: in release.yml the job the line belongs to (header
# above the first), in versions.env the variable the line sets or, for a comment or a blank line, the one below it (empty for none).
line_names() {
  case $1 in
    workflow)
      awk '
        { line[NR] = $0 }
        END {
          jobs = 0
          for (i = 1; i <= NR; i++) if (line[i] ~ /^jobs:[ \t]*$/) { jobs = i; break }
          if (jobs > 0) {
            for (i = jobs + 1; i <= NR; i++) {
              if (line[i] ~ /^  [A-Za-z0-9_-]+:[ \t]*$/) {
                key = line[i]; sub(/^  /, "", key); sub(/:.*/, "", key)
                s = i
                while (s - 1 > jobs && line[s - 1] ~ /^  #/) s--
                start[s] = key
              }
            }
          }
          cur = "header"
          for (i = 1; i <= NR; i++) { if (i in start) cur = start[i]; print cur }
        }' "$2"
      ;;
    pins)
      awk '
        { line[NR] = $0 }
        END {
          below = ""
          for (i = NR; i >= 1; i--) {
            if (line[i] ~ /^[A-Za-z_][A-Za-z0-9_]*=/) { name = line[i]; sub(/=.*/, "", name); own[i] = name; below = name }
            else if (line[i] ~ /^[ \t]*(#|$)/) own[i] = below
            else { own[i] = ""; below = "" }
          }
          for (i = 1; i <= NR; i++) print own[i]
        }' "$2"
      ;;
  esac
}

# name_owner <workflow|pins> <name>: the owner of a job of release.yml or of a variable of versions.env; a line of versions.env
# that belongs to no variable is shared.
name_owner() {
  case $1 in
    workflow) workflow_job_owner "$2" ;;
    pins) if [ -n "$2" ]; then pin_owner "$2"; else echo shared; fi ;;
  esac
}

# lines_of <ranges> <names>: the names at the lines of the ranges ("<first> <count>" per line, an empty count meaning 1).
lines_of() {
  awk 'NR == FNR { n = ($2 == "" ? 1 : $2); for (i = $1; i < $1 + n; i++) want[i] = 1; next } (FNR in want)' "$1" "$2"
}

# changed_line_owners <workflow|pins> <path>: the owners of the lines the change touched in <path>, old side and new side, one per
# line, each once. The names of the changed lines are mapped to owners, each name once, not every line of the file: a builtin read
# of release.yml's 3,200 lines cost a run about 400 ms.
changed_line_owners() {
  local kind=$1 path=$2 dir name
  dir=$(mktemp -d)
  git show "$BEFORE:$path" > "$dir/old" 2>/dev/null || : > "$dir/old"
  git show "$HEAD:$path" > "$dir/new" 2>/dev/null || : > "$dir/new"
  git diff --no-color --no-ext-diff -U0 "$BEFORE" "$HEAD" -- "$path" > "$dir/diff"
  sed -n -E 's/^@@ -([0-9]+)(,([0-9]+))? \+([0-9]+)(,([0-9]+))? @@.*/\1 \3/p' "$dir/diff" > "$dir/old.ranges"
  sed -n -E 's/^@@ -([0-9]+)(,([0-9]+))? \+([0-9]+)(,([0-9]+))? @@.*/\4 \6/p' "$dir/diff" > "$dir/new.ranges"
  line_names "$kind" "$dir/old" > "$dir/old.names"
  line_names "$kind" "$dir/new" > "$dir/new.names"
  { lines_of "$dir/old.ranges" "$dir/old.names"; lines_of "$dir/new.ranges" "$dir/new.names"; } | sort -u |
    while IFS= read -r name; do name_owner "$kind" "$name"; done | sort -u
  rm -rf "$dir"
}

# The packages of the formats that have no e2e leg, which render their own screens whole and start no leg of their own.
screen_format_paths() {
  list <<'EOF'
^internal/formats/generic/
^internal/formats/clamav/
^internal/formatdata/clamav/
EOF
}
screen_format_paths; L_screen_only=$LIST

# screens_of <path>: sets SCREENS_OF to the formats whose screens the path renders whole (rule 3), empty for none.
screens_of() {
  local p=$1 b f
  SCREENS_OF=""
  case $p in
    web/e2e/renders/*) ;;
    web/e2e/* | web/*.spec.ts) return 0 ;;
  esac
  case $p in
    web/*)
      b=${p##*/}
      for f in $SCREEN_FORMATS; do
        if [[ $b =~ (^|[-_])$f([-_.]|$) ]]; then SCREENS_OF="$SCREENS_OF${SCREENS_OF:+ }$f"; fi
      done
      SCREENS_OF=${SCREENS_OF:-$REFERENCE}
      return 0
      ;;
  esac
  if matches "$L_screen_only" "$p"; then
    for f in generic clamav; do
      if [[ $p =~ /$f/ ]]; then
        SCREENS_OF=$f
        return 0
      fi
    done
  fi
  classify "$p"
  case $FORMATS_OF in
    none) ;;
    shared) SCREENS_OF=$REFERENCE ;;
    *) SCREENS_OF=$FORMATS_OF ;;
  esac
  return 0
}

case "${1:-}" in
  --screens)
    while IFS= read -r p; do
      [ -n "$p" ] || continue
      screens_of "$p"
      printf '%s\t%s\n' "$p" "${SCREENS_OF:-none}"
    done
    exit 0
    ;;
  --lists)
    for f in $FORMATS; do
      format_list "$f"
      printf '%s\n' "$LIST" | sed "s/^/$f	/"
    done
    printf '%s\n' "$L_shared_inside" | sed 's/^/shared-inside-format	/'
    printf '%s\n' "$L_none" | sed 's/^/no-format-leg	/'
    printf '%s\n' "$L_none_except" | sed 's/^/no-format-leg-except	/'
    printf '%s\n' "$L_web" | sed 's/^/no-format-leg-unless-listed	/'
    printf '%s\n' "$L_bastion" | sed 's/^/bastion	/'
    printf '%s\n' "$L_vuln" | sed 's/^/vuln	/'
    printf '%s\n' "$L_screen_only" | sed 's/^/screens-without-a-leg	/'
    exit 0
    ;;
  --classify)
    while IFS= read -r p; do
      [ -n "$p" ] || continue
      case $p in
        .github/workflows/release.yml | tools/versions.env)
          printf '%s\t%s\n' "$p" "by changed line"
          continue
          ;;
      esac
      classify "$p"
      printf '%s\t%s%s\n' "$p" "$FORMATS_OF" "${OTHERS_OF:+ + $OTHERS_OF}"
    done
    exit 0
    ;;
  --owner)
    if [ $# -lt 3 ]; then echo "usage: e2e-legs.sh --owner job|pin <name>..." >&2; exit 2; fi
    case $2 in
      job) kind=workflow ;;
      pin) kind=pins ;;
      *) echo "usage: e2e-legs.sh --owner job|pin <name>..." >&2; exit 2 ;;
    esac
    shift 2
    for name in "$@"; do name_owner "$kind" "$name"; done
    exit 0
    ;;
  "") ;;
  *)
    echo "usage: e2e-legs.sh [--classify | --screens | --lists | --owner job|pin <name>...]" >&2
    exit 2
    ;;
esac

: "${GITHUB_OUTPUT:?GITHUB_OUTPUT is not set}"
EVENT=${EVENT:-}
BEFORE=${BEFORE:-}
HEAD=${HEAD:-}

say() {
  echo "$1"
  if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then echo "$1" >> "$GITHUB_STEP_SUMMARY"; fi
}

# finish <legs that run> <reason> <screens>: the outputs, written once, and the summary; then the script ends. <screens> is "all"
# or the formats whose screens render whole, in any order and repeated, empty for none.
finish() {
  local started=" $1 " leg value screens="" f
  trap - ERR
  for leg in $LEGS; do
    case $started in *" $leg "*) value=true ;; *) value=false ;; esac
    echo "$leg=$value" >> "$GITHUB_OUTPUT"
  done
  if [ "${3:-}" = all ]; then
    screens=all
  else
    for f in $SCREEN_FORMATS; do
      case " ${3:-} " in *" $f "*) screens="$screens${screens:+,}$f" ;; esac
    done
    screens=${screens:-none}
  fi
  echo "screens=$screens" >> "$GITHUB_OUTPUT"
  say "$2"
  say ""
  say "The UI layout checks render the screens of no format, every format's budget and the whole of: $screens."
  say ""
  say "| e2e leg | runs |"
  say "|---|---|"
  for leg in $LEGS; do
    case $started in *" $leg "*) value=yes ;; *) value=no ;; esac
    say "| $leg | $value |"
  done
  exit 0
}

# An error anywhere runs the legs of an undecided change. Inside a command substitution the subshell only fails, so that the shell
# around it fails open once.
# shellcheck disable=SC2329 # called by the ERR trap below, whose command is a string
fail_open() {
  if [ "${BASHPID:-$$}" != "$$" ]; then
    exit 1
  fi
  echo "::warning::the decision which e2e legs run failed ($1): the legs $UNDECIDED run, every format's set in the nightly"
  finish "$UNDECIDED" "The decision which e2e legs run failed ($1), so the legs $UNDECIDED run, as for shared code; every format's set runs in the nightly." "$REFERENCE"
}
trap 'fail_open "line $LINENO: $BASH_COMMAND"' ERR

case $EVENT in
  push | pull_request) ;;
  *) finish "$LEGS" "A run of the event ${EVENT:-<none>} runs every e2e leg: only a push and a pull request are judged by their paths." all ;;
esac
if [ -z "$BEFORE" ] || [ "$BEFORE" = "0000000000000000000000000000000000000000" ] || ! git cat-file -e "${BEFORE}^{commit}" 2>/dev/null; then
  echo "::warning::the $EVENT has no commit to compare with (before: ${BEFORE:-<none>}): the legs $UNDECIDED run, every format's set in the nightly"
  finish "$UNDECIDED" "The $EVENT has no commit to compare with (before: ${BEFORE:-<none>}), so the legs $UNDECIDED run, as for shared code; every format's set runs in the nightly." "$REFERENCE"
fi
git cat-file -e "${HEAD}^{commit}"
if [ "$EVENT" = pull_request ]; then
  # What the pull request changed: its head against the merge base with its base, not the base branch's own commits since.
  base=$BEFORE
  BEFORE=$(git merge-base "$base" "$HEAD")
  echo "The pull request is judged from the merge base ${BEFORE:0:12} of its base ${base:0:12} and its head ${HEAD:0:12}."
fi

paths=$(git diff --no-renames --name-only "$BEFORE" "$HEAD")
started=""
screens=""
log=""

# start <legs> <what started them>
start() {
  local leg these=""
  for leg in $1; do
    case " $these " in *" $leg "*) ;; *) these="$these${these:+ }$leg" ;; esac
    case " $started " in *" $leg "*) ;; *) started="$started${started:+ }$leg" ;; esac
  done
  log="$log$2 -> ${these:-no leg}"$'\n'
}

count=0
while IFS= read -r p; do
  [ -n "$p" ] || continue
  count=$((count + 1))
  case $p in
    .github/workflows/release.yml) kind=workflow ;;
    tools/versions.env) kind=pins ;;
    *) kind="" ;;
  esac
  if [ -n "$kind" ]; then
    owners=$(changed_line_owners "$kind" "$p")
    legs=""
    for o in $owners; do
      case $o in
        none) ;;
        shared) legs="$legs $REFERENCE"; screens="$screens $REFERENCE" ;;
        bastion | vuln) legs="$legs $o" ;;
        *) legs="$legs $o"; screens="$screens $o" ;;
      esac
    done
    start "$legs" "$p (changed lines of: ${owners//$'\n'/ })"
    continue
  fi
  screens_of "$p"
  screens="$screens $SCREENS_OF"
  classify "$p"
  case $FORMATS_OF in
    none) start "$OTHERS_OF" "$p" ;;
    shared) start "$REFERENCE $OTHERS_OF" "$p (shared code)" ;;
    *) start "$FORMATS_OF $OTHERS_OF" "$p" ;;
  esac
done <<< "$paths"

echo "The changed paths and the legs they start:"
printf '%s' "$log"
ordered=""
for leg in $LEGS; do
  case " $started " in *" $leg "*) ordered="$ordered${ordered:+ }$leg" ;; esac
done
finish "$started" "The $EVENT changed $count paths from ${BEFORE:0:12} to ${HEAD:0:12}. The e2e legs that run: ${ordered:-none}. The log of this step names the legs each path starts." "$screens"
