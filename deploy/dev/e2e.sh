#!/usr/bin/env bash
# End-to-end tests of the dev cluster: E0.3, E0.4, E0.6, E0.7, E0.11 to E0.16 and, for the access core,
# E1.1, E1.8, E1.11 (API part), E1.13 and E1.14.
# The quader release must be installed (make dev-up). The suite is Go (test/e2e, build tag e2e); this
# script prepares what it needs and runs it:
#
#   1. builds the driver (test/e2e/cmd/driver) and loads its image into the cluster,
#   2. starts the driver pod next to the release (same ConfigMap, Secrets and security contexts as a
#      worker pod; it only writes changes and enqueues jobs, it claims nothing),
#   3. checks that the pinned k6 image is present,
#   4. runs `go test -tags e2e`, writes the machine-readable report to .out/test-e2e.json (QUADER_E2E_REPORT names another file below .out/) and the
#      artifacts (k6 logs and summaries, pod watch, events, driver output) to .out/e2e/.
#
#   e2e.sh              every test except the profile switch of E0.11 (the default profile)
#   e2e.sh push         the set CI runs on every change: E0.3, E0.4, E0.6, E0.7, E0.12, E0.14 (with the upload and download
#                       loop of E1.13), E0.15, E0.16, the exposure of E1.14, then E0.11
#   e2e.sh full         everything, in the order of the milestone, ending with E0.11
#   e2e.sh failover     the E0.13 failover set and the limits of E1.8 (CI: nightly and on dispatch, HA and Performance)
#   e2e.sh access-long  the sign-in of E1.1, the replica scatter of E1.11, the 500 MB transfers of E1.13 (CI, every change)
#   e2e.sh access       the M1 tests alone: E1.1, E1.8, E1.11, E1.13, E1.14 (they switch to the scatter profile and back)
#   e2e.sh drain        E0.14 only (this is `make dev-drain`)
#   e2e.sh drain-roles  the drain per role of R-HA-059 (E6a.6): api, packages, the worker and the pool vuln evicted pod by pod under load,
#                       the npm load of npm-ha among it (three client pods, the counting test upstream, the scatter profile; Q-HA-94)
#                       (CI: job e2e of the nightly HA and Performance workflow; a long leg)
#   e2e.sh clients      the smoke test of the npm client pods (R-NPM-045: every gate row runs --version, the base URL
#                       reaches the cluster); builds the clients image and starts the pods, which stay up
#   e2e.sh clients-down removes the client pods
#   e2e.sh npm-ha       drain variant A and the failovers of R-HA-052 under the npm load (E2.11, TestNPMHA), and the HA of the mirror's worker pool (TestNPMHA_R_REPO_...:
#                       the status from every replica, two claimants, Valkey stopped for a whole pass, the drain of the node of a pass, the failure suite of R-HA-052 on a pass; R-REPO-053,
#                       R-REPO-054, R-REPO-058, R-REPO-059; Q-REPO-306)
#   e2e.sh npm-ha-crash the pod crash of R-HA-052 under the npm load, three force-deletes (E2.11)
#   e2e.sh npm-ha-soak  the pod crash with ten force-deletes over 20 minutes, then the npm load scripts of R-ARCH-027
#                       (perf/k6/npm.js, reported), and the clients-first measurement of a mirror (TestNPMMirror_R_REPO_055_ClientsFirst, R-REPO-055,
#                       with its install-time ratio enforced when the job sets QUADER_PERF_GATE=1); the nightly Performance workflow runs it. npm-ha-closing
#                       runs TestNPMHA (with its 5-minute Valkey outage), the pod crash and TestNPMPerf in one go
#   e2e.sh ha-suite    the failure scenarios of R-HA-052 that npm-ha does not run, under the npm load (TestHASuite_...): the audit forward of
#                       R-NPM-038 cut by a pod deletion, the object-store outage (30 s, and 5 min with a replica deleted), the PostgreSQL
#                       and the Valkey primary loss and the loss of a node (docker stop); the scatter profile, three client pods, the counting
#                       npm test upstream (nightly, dispatch, locally)
#   e2e.sh cold-crash   a packages replica force-deleted during a cold `npm ci` and a cold `dotnet restore` of three clients each (E5.2,
#                       TestColdCrash), then `quader admin storage verify` in a pod of the installation; the scatter profile, three npm and
#                       three NuGet client pods, both counting test upstreams (nightly, dispatch, locally)
#   e2e.sh ha-faults   the failure scenarios E5.10 adds, under the same npm load (TestHAFaults_...): the database at 0 instances for 2 minutes, the
#                       Sentinel quorum loss, FLUSHALL and a slow Valkey of R-HA-057 and a Valkey credential mismatch
#                       (R-HA-007); the scatter profile, three client pods, the counting npm test upstream (nightly, dispatch, locally)
#   e2e.sh ha-pooler   an instance of the request pooler and of the control pooler deleted, gracefully and forced, under the npm load (TestHAPooler_...,
#                       R-HA-058, R-HA-007): the scatter profile with the poolers (QUADER_POOLER=1); the cluster stays in the pooler overlay until the next `make dev-up`
#   e2e.sh nuget-clients  the smoke test of the NuGet client pods (R-NUGET-027: dotnet and nuget.exe run, the base URL reaches the
#                       cluster with a verified certificate); builds the clients image and starts the pods, which stay up
#   e2e.sh nuget-clients-down  removes the NuGet client pods
#   e2e.sh nuget        the NuGet acceptance tests (every TestNuGet... except TestNuGetClosing... and TestNuGetHA...), the counting
#                       NuGet test upstream, three client pods and the Chocolatey client pod of the v2 cases; CI: job e2e-nuget
#   e2e.sh nuget-closing  TestNuGetClosing...: the additions of the run that closes the phase (CI: job e2e-closing, closing=true)
#   e2e.sh nuget-ha     TestNuGetHA...: drain variant A under the npm and NuGet load together, and the status of a NuGet mirror from every replica (R-REPO-058)
#   e2e.sh drain-load-b, drain-load-c, drain-load-e  one variant of TestDrainLoad each (CI)
#   e2e.sh drain-load   TestDrainLoad: drain variants B, C and E of R-HA-059 under that load, the long-transfer probes and R-STOR-046's gc-full (E5.9)
#   e2e.sh drain-load-pooler  TestDrainLoadPooler: drain variant D (an instance of the request pooler) under the same load, in the pooler profile
#                       (CI: job e2e-nuget in the nightly HA and Performance workflow); starts the npm and the NuGet client pods
#                       and both counting test upstreams. A set may name no test (nuget-closing today): then it passes with a notice (Q-ARCH-276)
#   e2e.sh ci           the reference pipeline of GitLab CI OIDC (TestCI..., not TestCIHA...) against the issuer double with the npm and
#                       NuGet client pods, E4.1 and E4.4 to E4.6; CI: job e2e-ci
#   e2e.sh ci-ha        TestCIHA...: the pipeline under a drained node, with Valkey stopped, across a forced Sentinel failover and FLUSHALL,
#                       and under a deleted api pod, E4.7 (CI: job e2e-ci in the nightly HA and Performance workflow)
#   e2e.sh bastion      the short scenarios of R-BAS-049: the chart quader-bastion (volume backend; bucket backend with Valkey) in
#                       front of the main installation, npm, pnpm, Yarn 4 and dotnet restore from the client pods; CI: job
#                       e2e-bastion (a change to the Bastion) and the nightly HA and Performance workflow
#   e2e.sh bastion-long the long scenarios of R-BAS-049: the drain, the failure suite under client load (a replica lost, the main
#                       installation failing over, a rolling upgrade of either side), the flood and the anonymous flood (nightly, dispatch, locally)
#   e2e.sh vuln         the short scenarios of R-VULN-029: the chart in the `vuln` profile (three api and three packages replicas, the main worker and the pool vuln with two replicas each, the scatter
#                       edge, the scanning reading the test advisory source) with the npm, pnpm, Yarn 4 and dotnet clients, the audits,
#                       the blocked installs and restores, the replicas with Valkey stopped and the browser journeys; CI: job e2e-vuln
#                       (a change to the scanning) and the nightly HA and Performance workflow
#   e2e.sh vuln-long    the long scenarios of R-VULN-029: a full synchronization drained mid-run and one whose worker is killed, the client tests once
#                       more with Valkey stopped, a PostgreSQL switchover during an evaluation, and the block of four versions through a node
#                       drain and the failovers of Valkey and PostgreSQL, through drain variants B, C and E, and the restore drill of the vulnerability
#                       data (E5.13; nightly, dispatch, locally)
#   e2e.sh vuln-pooler  the block of a malicious version through drain variant D (E5.13): the `vuln` profile with the poolers of R-HA-058
#                       (QUADER_POOLER=1), no client pods; the cluster stays in the pooler overlay until the next `make dev-up`
#                       (CI: job e2e-vuln, nightly)
#   e2e.sh oci          the OCI acceptance tests (every TestOCI... but TestOCIClosing... and TestOCILong...): the counting OCI test upstream and three
#                       client pods, each with the Docker Engine (Buildx) and Podman in a privileged pod of the namespace quader-e2e-clients; the profile
#                       oci (the scatter profile with the main installation's side of the set's Bastion); login, push and pull through local, remote
#                       (pull-through and mirror), virtual and bound-host repositories, multi-platform images, an image pull secret, the setup snippets,
#                       an image through a Bastion (bastion.sh install oci); CI: job e2e-oci
#   e2e.sh oci-closing  TestOCIClosing...: the additions of the run that closes the phase (CI: job e2e-closing, closing=true)
#   e2e.sh oci-long     TestOCILong...: a push whose upload is cut by the drain of a packages pod (R-OCI-011, R-HA-052) and the drain of the node of the process that runs an OCI
#                       mirror's pass (R-REPO-058); nightly, dispatch, locally
#   e2e.sh oci-clients  the smoke test of the OCI client pods (the pinned Docker Engine and Podman run, the CA is trusted, the registry answers);
#                       builds the client images and starts the pods, which stay up
#   e2e.sh oci-clients-down  removes the OCI client pods and their namespace
#   e2e.sh deb          the Debian (APT) acceptance tests (every TestDeb... and TestAPTClients): the counting Debian archive test upstream and one client pod per image
#                       (Debian 13, Debian 12, Ubuntu 24.04, Ubuntu 22.04, each a real APT in the namespace quader-e2e-apt); the scatter profile (three packages
#                       replicas, two workers); apt-get update --error-on=any and apt-get install through local, remote, mirror and virtual repositories,
#                       an anonymous read, a wrong keyring, the key rotation of R-DEB-017 and the flat root; CI: job e2e-deb
#   e2e.sh deb-closing  TestDebClosing...: the additions of the run that closes the phase (CI: job e2e-closing, closing=true): uploads, update and install
#                       through local, remote and virtual repositories with Valkey stopped, and the read-only check against https://deb.debian.org/debian/
#   e2e.sh apt-clients  the smoke test of the APT client pods (every image runs the release and the verifier its pin names, the CA is trusted, the
#                       edge answers); builds the four images and starts the pods, which stay up
#   e2e.sh apt-clients-down  removes the APT client pods and their namespace
#   e2e.sh ansible      the Ansible Galaxy acceptance tests (every TestAnsible... and TestAnsibleClients): the counting Galaxy test upstream and one client pod per
#                       image (ansible-core 2.17 and 2.21, each a real ansible-galaxy in the namespace quader-e2e-ansible); the scatter profile; publish and install
#                       through local, remote, mirror and virtual repositories, the credentials of R-ANS-006, a changed digest; CI: job e2e-ansible
#   e2e.sh ansible-closing  TestAnsibleClosing: the addition of the run that closes the phase: publish and install with Valkey stopped
#   e2e.sh ansible-clients  the smoke test of the Ansible client pods (every image runs the ansible-core release and the Python its pin names, the CA is
#                       trusted, the edge answers); builds the two images and starts the pods, which stay up
#   e2e.sh ansible-clients-down  removes the Ansible client pods and their namespace
#   e2e.sh terraform    the Terraform registry acceptance tests (every TestTerraform... and TestTerraformClients): one client pod per image (Terraform
#                       1.5.7, the newest Terraform, the newest OpenTofu in the namespace quader-e2e-terraform); the scatter profile; modules and a
#                       two-platform provider published with curl and installed by each client from the bound host tf-registry.quader.localhost,
#                       with TF_TOKEN_<host> or the credentials block, as the setup snippets render them; what each client prints when a
#                       download limit refuses it, on the second bound host tf-limits.quader.localhost; CI: job e2e-terraform
#   e2e.sh terraform-clients  the smoke test of the Terraform client pods (every image runs the release its pin names, the CA is trusted, the
#                       bound host and the edge answer); builds the three images and starts the pods, which stay up
#   e2e.sh terraform-clients-down  removes the Terraform client pods and their namespace
#   e2e.sh huggingface  the Hugging Face acceptance tests (every TestHuggingFace...): the counting Hub test upstream and one client pod per image
#                       (hf of huggingface_hub with hf_xet, llama.cpp's llama-cli, in the namespace quader-e2e-huggingface); the default profile;
#                       hf download of a model and of one file through a remote repository, a second download from the client's cache, llama-cli -hf
#                       of a GGUF, hf upload into a local repository by LFS and by Xet, a branch and a tag, a download by Xet and through a
#                       virtual repository, with the environment the setup snippets render; a dataset read through a remote by hf and HfFileSystem,
#                       and one uploaded and read back through a virtual repository; CI: job e2e-huggingface
#   e2e.sh huggingface-clients  the smoke test of the Hugging Face client pods (every image runs the release its pin names, the CA is trusted,
#                       the edge answers); builds the two images and starts the pods, which stay up
#   e2e.sh huggingface-clients-down  removes the Hugging Face client pods and their namespace
#   e2e.sh ollama       the Ollama acceptance tests (every TestR_OLL_021_...): the counting Ollama test upstream with its CONNECT proxy and one
#                       client pod (`ollama serve` of the pinned release in the namespace quader-e2e-ollama, HTTPS_PROXY to the proxy); the
#                       default profile; ollama pull through a remote, ollama cp and push to a local repository with the server's key registered,
#                       ollama pull of the pushed model through a virtual repository, each on the repository's bound host; CI: job e2e-ollama
#   e2e.sh ollama-clients  the smoke test of the Ollama client pod (it runs the release its pin names); builds the image and starts the pod,
#                       which stays up
#   e2e.sh ollama-clients-down  removes the Ollama client pod and its namespace
#   e2e.sh pypi         the PyPI acceptance tests (every TestR_PYPI_019_...): the counting Python package index test upstream and one client pod
#                       (pip, uv, Poetry and Twine in the namespace quader-e2e-pypi); the default profile; a local, a remote of the stub
#                       and a virtual repository over both; twine upload and its 409, poetry publish through the virtual repository
#                       and poetry install from it, uv publish with its check URL and uv pip install over the remote, pip install
#                       --require-hashes with the credential in .netrc and without one; CI: job e2e-pypi
#   e2e.sh pypi-clients  the smoke test of the PyPI client pod (every client is the release its pin names, the CA is trusted, the edge
#                       answers); builds the image and starts the pod, which stays up
#   e2e.sh pypi-clients-down  removes the PyPI client pod and its namespace
#   e2e.sh helm         the Helm acceptance tests (every TestR_HELM_019_...): the counting Helm chart repository test upstream and the
#                       pinned helm with the pinned push plugin on the host (no client pod); the default profile; helm cm-push, repo add,
#                       search, pull --verify, verify and template against a local repository, repo add and template over a remote of the
#                       stub, cm-push through a virtual repository over both and dependency update from it, and what helm prints on
#                       Quader's 403 and 503; CI: job e2e-helm
#   e2e.sh go           the Go acceptance tests (every TestR_GO_017_...): the counting Go module proxy test upstream with its checksum
#                       database and the go command of go.mod on the host (no client pod); the default profile; go get through a virtual
#                       repository over a local and a remote of the stub, verified through the virtual's checksum-database relay, and
#                       what the go command prints on Quader's 401; CI: job e2e-go
#   e2e.sh maven        the Maven acceptance tests (every TestR_MVN_026_... and TestR_MVN_031_...): the counting Maven repository test
#                       upstream and one client pod (Maven, Gradle and sbt on a JDK 21 in the namespace quader-e2e-maven); the default
#                       profile; a local, a remote of the stub and a virtual repository over both; mvn deploy through the virtual
#                       repository and a resolve with --strict-checksums from both members, a snapshot deployed twice and resolved, a
#                       release deployed again with other bytes and what Maven prints, gradle publish with its .module and a resolve of
#                       `1.+`, sbt's snapshot published twice and resolved with an sbt plugin by its legacy name; CI: job e2e-maven
#   e2e.sh maven-clients  the smoke test of the Maven client pod (each client is the release its pin names, the dev CA is the one Java
#                       trusts, the edge answers); builds the image and starts the pod, which stays up
#   e2e.sh maven-clients-down  removes the Maven client pod and its namespace
#   e2e.sh rpm          the RPM acceptance tests (every TestR_RPM_032_...): the counting RPM tree test upstream and one client pod per image
#                       (AlmaLinux 10 with dnf 4, Fedora with dnf5, openSUSE Leap 16 with zypper, in the namespace quader-e2e-rpm); the default
#                       profile; a local, a remote of the stub and a virtual repository over both, each client configured by the setup
#                       snippets: dnf install of both packages, what dnf prints without the credential, dnf5's install, zypper's
#                       install with credentials.d; CI: job e2e-rpm
#   e2e.sh rpm-clients  the smoke test of the RPM client pods (each image runs the release and the client its pin names, the CA is trusted,
#                       the edge answers); builds the three images and starts the pods, which stay up
#   e2e.sh rpm-clients-down  removes the RPM client pods and their namespace
#   e2e.sh apk          the apk acceptance tests (every TestR_APK_020_...): the counting apk tree test upstream and one client pod per image
#                       (Alpine 3.25, Alpine 3.22 and OpenWrt 25.12 in the namespace quader-e2e-apk); the default profile; a virtual
#                       repository over a local one and a remote of the stub, configured by the setup snippets: apk add of the local's and
#                       the remote's package from the v2 and the v3 index, apk 2.14's v2 index, OpenWrt's v3 line with the token in the
#                       URL, and what apk prints of Quader's 401; CI: job e2e-apk
#   e2e.sh apk-clients  the smoke test of the apk client pods (each image is the release its pin names, the CA is trusted, the edge
#                       answers); builds the three images and starts the pods, which stay up
#   e2e.sh apk-clients-down  removes the apk client pods and their namespace
#   e2e.sh conda        the conda acceptance tests (every TestR_CONDA_025_...): the counting conda channel test upstream and one client
#                       pod (Miniforge with conda and mamba, and pixi, in the namespace quader-e2e-conda); the default profile; a virtual
#                       repository over a local one and a remote of the stub, configured by the setup snippets: conda create from the
#                       shards and from the classic index, mamba create, pixi add, and what conda prints without the credential;
#                       CI: job e2e-conda
#   e2e.sh conda-clients  the smoke test of the conda client pod (the image runs the clients its pins name, both CA bundles trust the
#                       CA, the edge answers); builds the image and starts the pod, which stays up
#   e2e.sh conda-clients-down  removes the conda client pod and its namespace
#   e2e.sh cargo        the Cargo acceptance tests (every TestR_CARGO_021_...): the counting Cargo registry test upstream and one client pod
#                       (cargo and rustc of the official Rust image in the namespace quader-e2e-cargo); the default profile; a virtual
#                       repository over a local one and a remote of the stub that also replaces crates-io, configured by the setup snippets:
#                       cargo publish through it, cargo run of a crate that depends on the published crate and on the stub's, the lock's
#                       sources and checksums, cargo yank and a locked build, what Cargo prints of Quader's 401 for a revoked token, and
#                       Cargo's refusal of a .crate altered behind a signed link; CI: job e2e-cargo
#   e2e.sh cargo-clients  the smoke test of the Cargo client pod (cargo and rustc are the release the pin names, the CA is trusted, the
#                       edge answers); builds the image and starts the pod, which stays up
#   e2e.sh cargo-clients-down  removes the Cargo client pod and its namespace
#   e2e.sh composer     the Composer acceptance tests (every TestR_COMPOSER_023_...): the counting Composer repository test upstream and one
#                       client pod (Composer, PHP and curl of the official Composer image in the namespace quader-e2e-composer); the default
#                       profile; a virtual repository over a local one and a remote of the stub, configured by the setup snippets: an archive
#                       uploaded with curl, composer require of it and of the stub's package it requires, the lock's dist URLs and SHA-1, a
#                       304 for every document on a second update, an install from the lock with an empty cache, Composer's stop on Quader's
#                       401 for a revoked token, and Composer's refusal of an archive altered behind a signed link; CI: job e2e-composer
#   e2e.sh composer-clients  the smoke test of the Composer client pod (Composer is the release the pin names, the CA is trusted, the
#                       edge answers); builds the image and starts the pod, which stays up
#   e2e.sh composer-clients-down  removes the Composer client pod and its namespace
#   e2e.sh rubygems     the RubyGems acceptance tests (every TestR_GEMS_022_...): the counting RubyGems test upstream and one client pod
#                       (gem and bundle of the official Ruby image in the namespace quader-e2e-rubygems); the default profile; a virtual
#                       repository over a local one and a remote of the stub, configured by the setup snippets: two gems built and pushed
#                       with gem, gem sources and gem install of a native gem, bundle add through the virtual with the lock's CHECKSUMS and a
#                       304 for versions, gem yank and Bundler's failed locked install, and both clients' stop on Quader's 401 for a revoked
#                       token; CI: job e2e-rubygems
#   e2e.sh rubygems-clients  the smoke test of the RubyGems client pod (Ruby is the release the pin names, the CA is trusted, the edge
#                       answers); builds the image and starts the pod, which stays up
#   e2e.sh rubygems-clients-down  removes the RubyGems client pod and its namespace
#   e2e.sh pub          the pub acceptance tests (every TestR_PUB_024_...): the counting pub repository test upstream and one client pod
#                       (dart pub of the official Dart image in the namespace quader-e2e-pub); the default profile; a virtual repository
#                       over a local one and a remote of the stub, configured by the setup snippets: dart pub publish through the virtual,
#                       dart pub get of the package and of the stub's package it requires, the lock without a token and with the archives'
#                       SHA-256, a retracted version that the lock still installs, dart pub's stop on Quader's 401 for a revoked token, and
#                       its refusal of an archive altered behind a signed link; CI: job e2e-pub
#   e2e.sh pub-clients  the smoke test of the pub client pod (Dart is the release the pin names, the CA is trusted, the edge answers);
#                       builds the image and starts the pod, which stays up
#   e2e.sh pub-clients-down  removes the pub client pod and its namespace
#   e2e.sh conan        the Conan acceptance tests (every TestR_CONAN_023_...): the counting Conan remote test upstream and one client pod
#                       (conan of the PyPI set's Python image in the namespace quader-e2e-conan); the default profile; a virtual repository
#                       over a local one and a remote of the stub: conan create of a header-only recipe that requires the stub's through a
#                       range, conan upload through the virtual, a lockfile, the install from it with an empty cache, a second revision
#                       that --update takes and the lockfile does not, and conan's stop on Quader's 401 for a revoked token; CI: job e2e-conan
#   e2e.sh conan-clients  the smoke test of the Conan client pod (Conan is the release the pin names, the CA is trusted, the edge answers);
#                       builds the image and starts the pod, which stays up
#   e2e.sh conan-clients-down  removes the Conan client pod and its namespace
#   e2e.sh cran         the CRAN acceptance tests (every TestR_CRAN_022_...): the counting CRAN-like test upstream and one client pod (R
#                       of the r-base image with renv, remotes and pak in the namespace quader-e2e-cran, which only reaches the edge); the
#                       default profile; a virtual repository over a local one and a remote of the stub: install.packages of an uploaded
#                       package that imports the stub's, R's stop on Quader's 401 for a revoked token, remotes' install_version of an
#                       archived version, renv's lockfile and its restore, pak's install and its 304; CI: job e2e-cran
#   e2e.sh cran-clients  the smoke test of the CRAN client pod (R and its clients are the releases the pins name, the CA is trusted, the edge
#                       answers, nothing else is reached); builds the image and starts the pod, which stays up
#   e2e.sh cran-clients-down  removes the CRAN client pod and its namespace
#   e2e.sh vsx          the VS Code extension acceptance tests (every TestR_VSX_026_...): the counting Open VSX test upstream and one client
#                       pod (code-server in the namespace quader-e2e-vsx, which only reaches the edge); the default profile; a remote of the
#                       stub: code-server's install of the newest version and of a pinned one with the token, a blocked publisher's
#                       extension refused, an install without a credential from the remote at public and its refusal at private; CI: job
#                       e2e-vsx
#   e2e.sh vsx-clients  the smoke test of the VS Code extension client pod (code-server is the release the pin names, the CA is trusted,
#                       the edge answers, nothing else is reached); builds the image and starts the pod, which stays up
#   e2e.sh vsx-clients-down  removes the VS Code extension client pod and its namespace
#   e2e.sh hex          the Hex acceptance tests (every TestR_HEX_021_...): the counting Hex repository test upstream and one client pod (Mix
#                       with the Hex client and rebar3 in the namespace quader-e2e-hex, which only reaches the edge); the default profile; a
#                       virtual repository over a local one and a remote of the stub: mix hex.publish to the deploy target, mix hex.info,
#                       mix deps.get with mix.lock checked, mix hex.retire and mix hex.audit, a release the stub replaced taken after
#                       mix deps.unlock; rebar3 get-deps with rebar.lock checked; CI: job e2e-hex
#   e2e.sh hex-clients  the smoke test of the Hex client pod (Elixir, Hex and rebar3 are the releases the pins name, the CA is trusted, the
#                       edge answers, nothing else is reached); builds the image and starts the pod, which stays up
#   e2e.sh hex-clients-down  removes the Hex client pod and its namespace
#   e2e.sh backup    the backup and restore suite (R-BAK-029, E5.11, E5.12): a backup during a publishing, deleting and collecting load restored into
#                       the namespace quader-restore, the drain and kill -9 of a backup and of a restore, the journal across a restore with E5.12's CI
#                       bullets (the issuer double, QUADER_E2E_OIDCSTUB=1) (nightly, dispatch, locally)
#   e2e.sh backup-pitr  the point-in-time restore drill (R-HA-025, E5.1): the platform layer of R-HA-023 (QUADER_PITR=1) recovered into a new PostgreSQL
#                       cluster up to a time t, the post-restore Job with the journal replay, the object versions rolled back (nightly, dispatch, locally)
#   e2e.sh upgrade      the rolling upgrade of the commit (R-HA-020): the working tree from its second UI bundle (make image-marked)
#                       to the image under test under npm, NuGet and browser loops; it replaces the installation and returns the
#                       cluster to the current dev release (nightly, dispatch, locally)
#   e2e.sh upgrade-release  the upgrade and rollback from the newest published release before the commit (R-HA-020, R-HA-052) under the
#                       same loops; it replaces the installation the same way (dispatch and locally until the first stable release)
#   e2e.sh edge         R-HA-039 through the chart's Ingress and through an HTTPRoute on a platform Gateway (Envoy Gateway, profile `edge`): a 6 GiB upload, a
#                       download of 17 minutes at 2 MiB/s, a 1 GiB NuGet push and the scoped npm package, and R-HA-038's criteria (E5.5); nightly, dispatch, locally
#   e2e.sh alerts       the alerts of R-HA-045 in their R-HA-052 scenarios against the Prometheus of the profile `alerts` (R-OPS-045, R-OPS-046, E5.5): Valkey
#                       outage, failover flapping, a replica cut off from Valkey, a role below two replicas, a failed and an overdue backup, and "Maintenance
#                       stays quiet" (a node drain, a planned failover, a rolling restart); nightly, dispatch, locally
#   e2e.sh <regex>      any other argument is a `go test -run` expression
#
# Environment: QUADER_DEV_HTTP_PORT (the port the cluster was created with; read back from the node),
# QUADER_E2E_OUT (artifact directory, default .out/e2e), QUADER_E2E_TIMEOUT (go test timeout, default 90m),
# QUADER_E2E_DRIVER_BIN (a prebuilt linux driver binary instead of building one),
# QUADER_E2E_SCATTER_RETURN=0 (leave the cluster in the scatter profile after E0.11 and the M1 tests).
# QUADER_E2E_CLIENTS_IMAGE_BUILD=0: the clients images the set loads are in the local Docker already (the pipeline's legs, a rerun);
# without it the set builds them. QUADER_E2E_REUSE_CLIENTS=1 keeps client pods that already run in the right number (a test under
# development). The client pods of a format: QUADER_E2E_<KIND>_CLIENTS_TARGET (host:port the forwarder in each pod relays to, default the
# in-cluster HAProxy Ingress HTTPS port) for KIND NPM, NUGET, OCI, APT, ANSIBLE, TERRAFORM, HUGGINGFACE, PYPI, MAVEN, RPM, APK, CONDA, CARGO, COMPOSER, RUBYGEMS, PUB, CONAN, CRAN, VSX and HEX, and for OLLAMA the CONNECT
# proxy its server's HTTPS_PROXY names (default the Ollama test upstream's); QUADER_E2E_<KIND>_CLIENTS_PODS (how many)
# for NPM, NUGET and OCI (default the set's, 1 without one). The counting test upstream of a format: QUADER_E2E_<NAME>STUB=1 for NPM, NUGET, OCI,
# DEB, ANSIBLE, TERRAFORM, HF, OLLAMA, PYPI, HELM, GO, MAVEN, RPM, APK, CONDA, CARGO, COMPOSER, RUBYGEMS, PUB, CONAN, CRAN, VSX and HEX.
set -euo pipefail
# shellcheck source=deploy/dev/lib.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
# The tests read the images under test from these (test/e2e/upgrade_env_test.go, upgrade_bundles_test.go, bastion_upgrade_test.go):
# the checkout's tag, as `make image`, `make image-marked` and `make image-bastion` build them (deploy/dev/dev-tag.sh); bastion.sh runs
# QUADER_BASTION_IMAGE.
export QUADER_IMAGE="${QUADER_IMAGE:-$DEV_IMAGE}" QUADER_IMAGE_MARKED="${QUADER_IMAGE_MARKED:-guidedtraffic/quader:$DEV_TAG-marked}"
export QUADER_BASTION_IMAGE="${QUADER_BASTION_IMAGE:-$DEV_BASTION_IMAGE}"
for tool in docker jq go helm kubectl; do command -v "$tool" >/dev/null 2>&1 || die "$tool is required"; done

set_name="${1:-default}"
case "$set_name" in
  default) run='^Test(E03|E04|E06|E07|E12|E13|E14|E15|E16)' ;;
  push) run='^Test(E03|E04|E06|E07|E12|E14|E15|E16|E1_14|E99)' ;;
  full) run='^Test(E03|E04|E06|E07|E12|E13|E14|E15|E16|E1_|E99)'; export QUADER_E2E_OIDCSTUB=1 QUADER_E2E_NPMSTUB=1 ;;
  failover) run='^Test(E13|E1_08)' ;;
  # the journeys include 13-ci, which registers the issuer double and exchanges an ID token (docs/developer/e2e.md#the-ci-tests), and 14-mirror, which types the address of the npm test upstream into the wizard (QUADER_E2E_NPMSTUB_HOST)
  access-long) run='^Test(E1_(01|11|13)|ExternalUser_)'; export QUADER_E2E_OIDCSTUB=1 QUADER_E2E_NPMSTUB=1 ;;
  access) run='^Test(E1_|ExternalUser_)'; export QUADER_E2E_OIDCSTUB=1 QUADER_E2E_NPMSTUB=1 ;;
  drain) run='^TestE14' ;;
  # The drain per role runs the npm load of npm-ha beside its own (Q-HA-94): the client pods and the test upstream of the npm sets.
  drain-roles) run='^TestDrainRoles$'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_NPMSTUB=1 ;;
  # >>> M2 npm-clients
  clients) run='^TestNPMClients$'; NPM_CLIENTS=1 ;;
  clients-down) NPM_CLIENTS=down ;;
  # The npm acceptance matrix and the criteria E2.1 to E2.12 (test/e2e/npm_*_test.go), and the npm mirror of R-REPO-059 (TestNPMMirror..., a pool of two
  # processes that claim the queue `mirror` beside the scatter profile, added by the tests, Q-REPO-306), and `npm audit signatures` against
  # Quader's registry signature (TestNPMSignatures..., signatures.md R-SIG-050), and npm's case of the curation of a remote (TestNPMCuration...,
  # remote-curation.md R-CUR-022), and npm's browser journeys (TestNPMJourneys..., web/e2e/formats/npm, Q-ARCH-1095; npm ci in web/ first): the
  # counting test upstream, three client pods (one per packages replica), the scatter profile. CI runs it as the job e2e-npm on every change.
  # npm's trusted publishing (TestNPMTrustedPublishing, formats/npm.md R-NPM-022) adds the issuer double (QUADER_E2E_OIDCSTUB=1).
  npm) run='^TestNPM(Clients|Matrix|Replicas|Collapse|Upstream|Endpoint|Project|Mirror|Visibility|ExternalUser|Limits|Signatures|Curation|Journeys|TrustedPublishing)'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_NPMSTUB=1 QUADER_E2E_OIDCSTUB=1 ;;
  # The additions of the run that closes the phase: the matrix again with Valkey stopped, the read-only subset against
  # the public registry. Started by the workflow only when it is dispatched with closing=true (Q-NPM-46).
  npm-closing) run='^TestNPMClosing'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_NPMSTUB=1 QUADER_E2E_NPM_CLOSING=1 ;;
  # <<< M2 npm-clients
  # >>> M3 nuget-clients
  # The NuGet client pods (R-NUGET-027, docs/developer/e2e.md#the-nuget-clients): the smoke test of the clients alone, and
  # the NuGet acceptance tests (test/e2e/nuget_*_test.go, every test named TestNuGet..., the NuGet mirror among them) with the counting test upstream and
  # three client pods, and the Chocolatey client pod of the v2 cases (marker NV2-8 chocolatey-client, Q-NUGET-231). The closing and
  # nightly tests (TestNuGetClosing..., TestNuGetHA...) are sets of their own and are skipped by `nuget` (Q-NUGET-34). CI runs `nuget`
  # as the job e2e-nuget when NuGet's paths change.
  nuget-clients) run='^TestNuGetClients$'; NUGET_CLIENTS=1 ;;
  nuget-clients-down) NUGET_CLIENTS=down ;;
  nuget) run='^TestNuGet'; skip='^TestNuGet(Closing|HA)'; NUGET_CLIENTS=1; NUGET_CLIENTS_DEFAULT_PODS=3; CHOCOLATEY_CLIENT=1; export QUADER_E2E_NUGETSTUB=1 ;;
  # empty_ok: the set may name no test yet (Q-ARCH-276); see the check after the case statement.
  nuget-closing) run='^TestNuGetClosing'; empty_ok=1; NUGET_CLIENTS=1; NUGET_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_NUGETSTUB=1 QUADER_E2E_NUGET_CLOSING=1 ;;
  # E5.2: the cold install of three clients with a packages replica force-deleted meanwhile; both client kinds and both test upstreams.
  cold-crash) run='^TestColdCrash$'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=3; NUGET_CLIENTS=1; NUGET_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_NPMSTUB=1 QUADER_E2E_NUGETSTUB=1 ;;
  # The drain runs the npm load and the NuGet load together (R-HA-059): both client pods and both test upstreams, the scatter profile.
  # The scatter profile with garbage collection without a grace period (QUADER_E2E_SCATTER_PROFILE=drain, deploy/dev/values-drain.yaml): the drain
  # test starts a full collection run that has blobs to delete (R-STOR-046's drain criterion, E5.9).
  nuget-ha) run='^TestNuGetHA'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=3; NUGET_CLIENTS=1; NUGET_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_NPMSTUB=1 QUADER_E2E_NUGETSTUB=1 QUADER_E2E_SCATTER_PROFILE=drain ;;
  # Drain variants B, C and E of R-HA-059 under the whole load, the long-transfer probes and the full collection run of R-STOR-046 (E5.9,
  # docs/developer/e2e.md#the-drain-under-the-full-load): TestDrainLoad. `drain-load-pooler` runs variant D in the pooler profile (R-HA-058).
  # Both start both client pods and both test upstreams; nightly, on dispatch and locally.
  drain-load) run='^TestDrainLoad$'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=3; NUGET_CLIENTS=1; NUGET_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_NPMSTUB=1 QUADER_E2E_NUGETSTUB=1 QUADER_E2E_SCATTER_PROFILE=drain ;;
  # One variant per cluster (CI runs them as three legs: the runner of the single leg for B, C and E was lost three times in a row, Q-HA-242).
  drain-load-b) run='^TestDrainLoad$/drain_variant_B_'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=3; NUGET_CLIENTS=1; NUGET_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_NPMSTUB=1 QUADER_E2E_NUGETSTUB=1 QUADER_E2E_SCATTER_PROFILE=drain ;;
  drain-load-c) run='^TestDrainLoad$/drain_variant_C_'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=3; NUGET_CLIENTS=1; NUGET_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_NPMSTUB=1 QUADER_E2E_NUGETSTUB=1 QUADER_E2E_SCATTER_PROFILE=drain ;;
  drain-load-e) run='^TestDrainLoad$/drain_variant_E_'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=3; NUGET_CLIENTS=1; NUGET_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_NPMSTUB=1 QUADER_E2E_NUGETSTUB=1 QUADER_E2E_SCATTER_PROFILE=drain ;;
  drain-load-pooler) run='^TestDrainLoadPooler$'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=3; NUGET_CLIENTS=1; NUGET_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_NPMSTUB=1 QUADER_E2E_NUGETSTUB=1 QUADER_E2E_SCATTER_PROFILE=drain QUADER_POOLER=1 ;;
  # <<< M3 nuget-clients
  # Drain and failover under npm load (E2.11, test/e2e/npm_ha_test.go): drain variant A of R-HA-059, the PostgreSQL
  # switchover and the Valkey failover of R-HA-052 under eight npm ci loops, a publish loop and k6, and the HA of the mirror's worker pool
  # (TestNPMHA_..., test/e2e/npm_ha_worker_pool*_test.go; CI: e2e-npm leg npm-ha of the nightly HA and Performance workflow); the pod crash in a set of its own (npm-ha-crash, three force-deletes,
  # run by hand). The soak
  # (nightly) runs the pod crash with ten force-deletes, then perf/k6/npm.js against one replica (TestNPMPerf, reported,
  # not gated) and the clients-first measurement of a mirror, whose install-time ratio the job enforces (QUADER_PERF_GATE=1 in performance.yml, Q-REPO-197). npm-ha-closing runs TestNPMHA (its 5-minute Valkey outage with a packages pod deleted among them), the crash and TestNPMPerf on the closing commit.
  npm-ha) run='^TestNPMHA($|_)'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_NPMSTUB=1 ;;
  npm-ha-crash) run='^TestNPMHACrash$'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_NPMSTUB=1 ;;
  npm-ha-soak) run='^TestNPM(HACrash|Perf|Mirror_R_REPO_055_ClientsFirst)$'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_NPMSTUB=1 QUADER_E2E_NPM_CRASH_SOAK=1 ;;
  npm-ha-closing) run='^TestNPM(HA|HACrash|Perf)$'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_NPMSTUB=1 QUADER_E2E_NPM_CLOSING=1 QUADER_E2E_NPM_CRASH_SOAK=1 ;;
  # The failure suite under npm load (test/e2e/ha_suite_test.go, docs/developer/e2e.md#the-failure-suite-under-npm-load): the
  # scenarios of R-HA-052 that npm-ha and npm-ha-crash leave out, with the same load (eight npm ci loops, a publish loop, k6).
  # A long set (about 50 minutes): nightly, on dispatch and locally, like the closing run's Valkey outage.
  ha-suite) run='^TestHASuite_'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_NPMSTUB=1 ;;
  # The failure scenarios E5.10 adds (test/e2e/ha_faults_test.go, docs/developer/e2e.md#the-failure-suite-ha-faults), under the same npm load: the database at
  # 0 instances for 2 minutes, R-HA-057's Sentinel quorum loss, FLUSHALL and slow Valkey, and a Valkey credential mismatch
  # (about 45 minutes). `ha-pooler` runs a pooler instance deleted, gracefully and forced, in the pooler profile (QUADER_POOLER=1,
  # R-HA-058; about 25 minutes). Both are long sets: nightly, on dispatch and locally.
  ha-faults) run='^TestHAFaults_'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_NPMSTUB=1 ;;
  ha-pooler) run='^TestHAPooler_'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_NPMSTUB=1 QUADER_POOLER=1 ;;
  # >>> M4 ci
  # GitLab CI OIDC (R-CI-028, roadmap M4 E4.1 to E4.7, docs/developer/e2e.md#the-ci-tests): the reference pipeline's steps
  # with the real npm and .NET clients of the client pods against the issuer double, in the scatter profile. `ci` runs on
  # every change (CI: job e2e-ci); `ci-ha` is the long leg (a drained node, Valkey stopped, a forced failover, a deleted
  # pod under 50 jobs) and runs in the nightly HA and Performance workflow and by hand (owner, 2026-11-01).
  ci) run='^TestCI'; skip='^TestCIHA'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=2; NUGET_CLIENTS=1; NUGET_CLIENTS_DEFAULT_PODS=2; export QUADER_E2E_OIDCSTUB=1 ;;
  ci-ha) run='^TestCIHA'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=2; NUGET_CLIENTS=1; NUGET_CLIENTS_DEFAULT_PODS=2; export QUADER_E2E_OIDCSTUB=1 QUADER_E2E_OIDCSTUB_SINGLE=1 ;;
  # <<< M4 ci
  # >>> M5b bastion
  # The Bastions of R-BAS-049 (docs/developer/e2e.md#the-bastion-tests): the main installation in the `bastion` profile, the
  # chart quader-bastion twice in the namespace quader-bastion (deploy/dev/bastion.sh), and the npm and NuGet client pods
  # outside it. `bastion` is the short scenarios (CI: job e2e-bastion on a change to the Bastion, and nightly);
  # `bastion-long` the drain, the failure suite under client load, the flood and the anonymous flood (nightly, on dispatch,
  # locally: a red long leg is a finding, not a blocker, owner 2026-11-01). QUADER_E2E_BASTION_KEEP=1 leaves the Bastions installed.
  bastion) run='^TestBastion_'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=2; NUGET_CLIENTS=1; NUGET_CLIENTS_DEFAULT_PODS=2 ;;
  bastion-long) run='^TestBastionLong_'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=2; NUGET_CLIENTS=1; NUGET_CLIENTS_DEFAULT_PODS=2 ;;
  # <<< M5b bastion
  # >>> M4b vuln
  # The vulnerability scanning (R-VULN-029, docs/developer/e2e.md#the-vulnerability-tests): the `vuln` profile (up.sh, values-vuln.yaml),
  # the three test upstreams (npm, NuGet, advisory source) and three client pods of each kind. `vuln` is the short scenarios
  # (CI: job e2e-vuln on a change to the scanning, and nightly); `vuln-long` the drain of a full synchronization and the client tests
  # with Valkey stopped, the scanning under the failure suite of E5.13 (the blocks through drain variants A, B, C and E) and the restore drill of R-VULN-026 into the
  # namespace quader-restore (nightly, on dispatch, locally: a red long leg is a finding, not a blocker, owner 2026-11-01).
  vuln) run='^TestVuln_'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=3; NUGET_CLIENTS=1; NUGET_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_NPMSTUB=1 QUADER_E2E_NUGETSTUB=1 QUADER_E2E_OSVSTUB=1 ;;
  vuln-long) run='^TestVulnLong_'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=3; NUGET_CLIENTS=1; NUGET_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_NPMSTUB=1 QUADER_E2E_NUGETSTUB=1 QUADER_E2E_OSVSTUB=1 ;;
  # `vuln-pooler` runs the blocks through drain variant D of R-HA-059 (E5.13, Q-VULN-128): the cluster in the profile `vuln` with the poolers of R-HA-058
  # (QUADER_POOLER=1, up.sh), the three test upstreams, no client pods (the tests probe through port-forwards). After a local run the cluster stays in the
  # pooler overlay until the next `make dev-up`.
  vuln-pooler) run='^TestVulnPooler_'; export QUADER_E2E_NPMSTUB=1 QUADER_E2E_NUGETSTUB=1 QUADER_E2E_OSVSTUB=1 QUADER_POOLER=1 ;;
  # <<< M4b vuln
  # >>> T16 oci
  # The OCI acceptance tests (R-OCI-035, docs/developer/e2e.md#the-oci-tests): the counting OCI test upstream, three client pods (the Docker Engine with
  # Buildx and Podman in the namespace quader-e2e-clients, one per packages replica), the scatter profile. CI runs `oci` as the job e2e-oci on every change
  # that touches the format or the registry root; the closing and nightly tests (TestOCIClosing..., TestOCILong...) are sets of their own.
  # The set `oci` runs in the profile oci: the scatter profile with the main installation's side of the one Bastion its case
  # TestOCI_R_BAS_051_ThroughABastion installs (R-BAS-060, docs/developer/e2e.md#the-bastion-case-of-the-set-oci).
  oci-clients) run='^TestOCIClients$'; OCI_CLIENTS=1 ;;
  oci-clients-down) OCI_CLIENTS=down ;;
  oci) run='^TestOCI'; skip='^TestOCI(Closing|Long)'; OCI_CLIENTS=1; OCI_CLIENTS_DEFAULT_PODS=3; OCI_TOOLS=1; export QUADER_E2E_OCISTUB=1 QUADER_E2E_SCATTER_PROFILE=oci ;;
  oci-closing) run='^TestOCIClosing'; OCI_CLIENTS=1; OCI_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_OCISTUB=1 QUADER_E2E_OCI_CLOSING=1 ;;
  oci-long) run='^TestOCILong'; OCI_CLIENTS=1; OCI_CLIENTS_DEFAULT_PODS=3; export QUADER_E2E_OCISTUB=1 ;;
  # <<< T16 oci
  # >>> T17 deb
  # The Debian (APT) acceptance tests (R-DEB-035, docs/developer/e2e.md#the-debian-tests): the counting Debian archive test upstream, one client pod per
  # image (Debian 13, Debian 12, Ubuntu 24.04, Ubuntu 22.04 in the namespace quader-e2e-apt), the scatter profile. CI runs `deb` as the job e2e-deb on
  # every change that touches the format or the registry root.
  apt-clients) run='^TestAPTClients$'; APT_CLIENTS=1 ;;
  apt-clients-down) APT_CLIENTS=down ;;
  deb) run='^Test(Deb|APTClients)'; skip='^TestDebClosing'; APT_CLIENTS=1; export QUADER_E2E_DEBSTUB=1 ;;
  # The additions of the run that closes the phase: the set deb with Valkey stopped, and the read-only check against the Debian archive (R-DEB-031, R-DEB-035).
  deb-closing) run='^TestDebClosing'; APT_CLIENTS=1; export QUADER_E2E_DEBSTUB=1 QUADER_E2E_DEB_CLOSING=1 ;;
  # <<< T17 deb
  # >>> F0 ansible
  # The Ansible Galaxy acceptance tests (R-ANS-032, docs/developer/e2e.md#the-ansible-tests): the counting Galaxy test upstream, one client pod per
  # image (ansible-core 2.17 and 2.21 in the namespace quader-e2e-ansible), the scatter profile. CI runs `ansible` as the job e2e-ansible.
  ansible-clients) run='^TestAnsibleClients$'; ANSIBLE_CLIENTS=1 ;;
  ansible-clients-down) ANSIBLE_CLIENTS=down ;;
  ansible) run='^TestAnsible'; skip='^TestAnsibleClosing'; ANSIBLE_CLIENTS=1; export QUADER_E2E_ANSIBLESTUB=1 ;;
  # The addition of the run that closes the phase: the set ansible with Valkey stopped.
  ansible-closing) run='^TestAnsibleClosing'; ANSIBLE_CLIENTS=1; export QUADER_E2E_ANSIBLESTUB=1 QUADER_E2E_ANSIBLE_CLOSING=1 ;;
  # <<< F0 ansible
  # >>> TF-5 terraform
  # The Terraform registry acceptance tests (formats/terraform.md R-TF-014, docs/developer/e2e.md#the-terraform-tests): one client pod per image
  # (Terraform 1.5.7, the newest Terraform, the newest OpenTofu in the namespace quader-e2e-terraform), the scatter profile, the repository
  # e2e/terraform on the bound host tf-registry.quader.localhost and e2e/terraform-limits on tf-limits.quader.localhost (values-dev.yaml
  # endpoints.default.hostRoots). CI runs `terraform` as the job e2e-terraform.
  terraform-clients) run='^TestTerraformClients$'; TERRAFORM_CLIENTS=1 ;;
  terraform-clients-down) TERRAFORM_CLIENTS=down ;;
  terraform) run='^TestTerraform'; TERRAFORM_CLIENTS=1; export QUADER_E2E_TERRAFORMSTUB=1 ;;
  # <<< TF-5 terraform
  # >>> HF-5 huggingface
  # The Hugging Face acceptance tests (formats/huggingface.md R-HF-017, docs/developer/e2e.md#the-hugging-face-tests): the counting Hub test
  # upstream, one client pod per image (hf of huggingface_hub with hf_xet, llama.cpp's llama-cli in the namespace quader-e2e-huggingface), the
  # default profile. CI runs `huggingface` as the job e2e-huggingface.
  huggingface-clients) run='^TestHuggingFaceClients$'; HUGGINGFACE_CLIENTS=1 ;;
  huggingface-clients-down) HUGGINGFACE_CLIENTS=down ;;
  huggingface) run='^TestHuggingFace'; HUGGINGFACE_CLIENTS=1; export QUADER_E2E_HFSTUB=1 ;;
  # <<< HF-5 huggingface
  # >>> OL-6 ollama
  # The Ollama acceptance tests (formats/ollama.md R-OLL-021, docs/developer/e2e.md#the-ollama-tests): the counting Ollama test upstream with its
  # CONNECT proxy, one client pod (`ollama serve` in the namespace quader-e2e-ollama), the default profile, the repositories e2e/ollama-remote,
  # e2e/ollama-local and e2e/ollama-virtual on their bound hosts (values-dev.yaml endpoints.default.hostRoots). CI runs `ollama` as the job
  # e2e-ollama.
  ollama-clients) run='^TestR_OLL_021_OllamaClient$'; OLLAMA_CLIENTS=1 ;;
  ollama-clients-down) OLLAMA_CLIENTS=down ;;
  ollama) run='^TestR_OLL_021_'; OLLAMA_CLIENTS=1; export QUADER_E2E_OLLAMASTUB=1 ;;
  # <<< OL-6 ollama
  # >>> PY-9 pypi
  # The PyPI acceptance tests (formats/pypi.md R-PYPI-019, R-PYPI-025, docs/developer/e2e.md#the-pypi-tests): the counting Python package
  # index test upstream, one client pod (pip, uv, Poetry and Twine in the namespace quader-e2e-pypi), the default profile. CI runs `pypi` as
  # the job e2e-pypi.
  pypi-clients) run='^TestR_PYPI_019_PyPIClients$'; PYPI_CLIENTS=1 ;;
  pypi-clients-down) PYPI_CLIENTS=down ;;
  pypi) run='^TestR_PYPI_019_'; PYPI_CLIENTS=1; export QUADER_E2E_PYPISTUB=1 ;;
  # <<< PY-9 pypi
  # >>> HELM-9 helm
  # The Helm acceptance tests (formats/helm.md R-HELM-019, R-HELM-024, docs/developer/e2e.md#the-helm-tests): the counting Helm chart
  # repository test upstream, helm and its push plugin on the host, the default profile. CI runs `helm` as the job e2e-helm.
  helm) run='^TestR_HELM_019_'; export QUADER_E2E_HELMSTUB=1 ;;
  # <<< HELM-9 helm
  # >>> GO-10 go
  # The Go acceptance tests (formats/go.md R-GO-017, R-GO-023, docs/developer/e2e.md#the-go-tests): the counting Go module proxy test
  # upstream, the go command on the host, the default profile. CI runs `go` as the job e2e-go.
  go) run='^TestR_GO_017_'; export QUADER_E2E_GOSTUB=1 ;;
  # <<< GO-10 go
  # >>> MVN-11 maven
  # The Maven acceptance tests (formats/maven.md R-MVN-019, R-MVN-026, R-MVN-031, docs/developer/e2e.md#the-maven-tests): the counting
  # Maven repository test upstream, one client pod (Maven, Gradle and sbt in the namespace quader-e2e-maven), the default profile. CI runs `maven` as
  # the job e2e-maven.
  maven-clients) run='^TestR_MVN_026_MavenClients$'; MAVEN_CLIENTS=1 ;;
  maven-clients-down) MAVEN_CLIENTS=down ;;
  maven) run='^TestR_MVN_0(26|31)_'; MAVEN_CLIENTS=1; export QUADER_E2E_MAVENSTUB=1 ;;
  # <<< MVN-11 maven
  # >>> RPM-12 rpm
  # The RPM acceptance tests (formats/rpm.md R-RPM-023, R-RPM-024, R-RPM-032, docs/developer/e2e.md#the-rpm-tests): the counting RPM tree
  # test upstream, one client pod per image (AlmaLinux 10, Fedora, openSUSE Leap 16 in the namespace quader-e2e-rpm), the default profile.
  # CI runs `rpm` as the job e2e-rpm.
  rpm-clients) run='^TestR_RPM_032_RPMClients$'; RPM_CLIENTS=1 ;;
  rpm-clients-down) RPM_CLIENTS=down ;;
  rpm) run='^TestR_RPM_032_'; RPM_CLIENTS=1; export QUADER_E2E_RPMSTUB=1 ;;
  # <<< RPM-12 rpm
  # >>> APK-10 apk
  # The apk acceptance tests (formats/alpine.md R-APK-020, R-APK-026, docs/developer/e2e.md#the-apk-tests): the counting apk tree test
  # upstream, one client pod per image (Alpine 3.25, Alpine 3.22, OpenWrt 25.12 in the namespace quader-e2e-apk), the default profile. CI
  # runs `apk` as the job e2e-apk.
  apk-clients) run='^TestR_APK_020_ApkClients$'; APK_CLIENTS=1 ;;
  apk-clients-down) APK_CLIENTS=down ;;
  apk) run='^TestR_APK_020_'; APK_CLIENTS=1; export QUADER_E2E_APKSTUB=1 ;;
  # <<< APK-10 apk
  # >>> CONDA-13 conda
  # The conda acceptance tests (formats/conda.md R-CONDA-020, R-CONDA-025, docs/developer/e2e.md#the-conda-tests): the counting conda
  # channel test upstream, one client pod (Miniforge with conda and mamba, and pixi, in the namespace quader-e2e-conda), the default
  # profile. CI runs `conda` as the job e2e-conda.
  conda-clients) run='^TestR_CONDA_025_CondaClients$'; CONDA_CLIENTS=1 ;;
  conda-clients-down) CONDA_CLIENTS=down ;;
  conda) run='^TestR_CONDA_025_'; CONDA_CLIENTS=1; export QUADER_E2E_CONDASTUB=1 ;;
  # <<< CONDA-13 conda
  # >>> CARGO-10 cargo
  # The Cargo acceptance tests (formats/cargo.md R-CARGO-021, R-CARGO-027, docs/developer/e2e.md#the-cargo-tests): the counting Cargo
  # registry test upstream, one client pod (cargo and rustc of the official Rust image in the namespace quader-e2e-cargo), the default
  # profile. CI runs `cargo` as the job e2e-cargo.
  cargo-clients) run='^TestR_CARGO_021_CargoClients$'; CARGO_CLIENTS=1 ;;
  cargo-clients-down) CARGO_CLIENTS=down ;;
  cargo) run='^TestR_CARGO_021_'; CARGO_CLIENTS=1; export QUADER_E2E_CARGOSTUB=1 ;;
  # <<< CARGO-10 cargo
  # >>> COMPOSER-10 composer
  # The Composer acceptance tests (formats/composer.md R-COMPOSER-023, R-COMPOSER-029, docs/developer/e2e.md#the-composer-tests): the
  # counting Composer repository test upstream, one client pod (Composer of the official Composer image in the namespace
  # quader-e2e-composer), the default profile. CI runs `composer` as the job e2e-composer.
  composer-clients) run='^TestR_COMPOSER_023_ComposerClients$'; COMPOSER_CLIENTS=1 ;;
  composer-clients-down) COMPOSER_CLIENTS=down ;;
  composer) run='^TestR_COMPOSER_023_'; COMPOSER_CLIENTS=1; export QUADER_E2E_COMPOSERSTUB=1 ;;
  # <<< COMPOSER-10 composer
  # >>> GEMS-11 rubygems
  # The RubyGems acceptance tests (formats/rubygems.md R-GEMS-022, R-GEMS-028, docs/developer/e2e.md#the-rubygems-tests): the counting
  # RubyGems test upstream, one client pod (gem and bundle of the official Ruby image in the namespace quader-e2e-rubygems), the default
  # profile. CI runs `rubygems` as the job e2e-rubygems.
  rubygems-clients) run='^TestR_GEMS_022_RubyGemsClients$'; RUBYGEMS_CLIENTS=1 ;;
  rubygems-clients-down) RUBYGEMS_CLIENTS=down ;;
  rubygems) run='^TestR_GEMS_022_'; RUBYGEMS_CLIENTS=1; export QUADER_E2E_RUBYGEMSSTUB=1 ;;
  # <<< GEMS-11 rubygems
  # >>> PUB-11 pub
  # The pub acceptance tests (formats/pub.md R-PUB-024, R-PUB-027, docs/developer/e2e.md#the-pub-tests): the counting pub repository test
  # upstream, one client pod (dart pub of the official Dart image in the namespace quader-e2e-pub), the default profile. CI runs `pub` as
  # the job e2e-pub.
  pub-clients) run='^TestR_PUB_024_PubClients$'; PUB_CLIENTS=1 ;;
  pub-clients-down) PUB_CLIENTS=down ;;
  pub) run='^TestR_PUB_024_'; PUB_CLIENTS=1; export QUADER_E2E_PUBSTUB=1 ;;
  # <<< PUB-11 pub
  # >>> CONAN-11 conan
  # The Conan acceptance tests (formats/conan.md R-CONAN-023, R-CONAN-030, docs/developer/e2e.md#the-conan-tests): the counting Conan remote
  # test upstream, one client pod (conan of the PyPI set's Python image in the namespace quader-e2e-conan), the default profile. CI runs
  # `conan` as the job e2e-conan.
  conan-clients) run='^TestR_CONAN_023_ConanClients$'; CONAN_CLIENTS=1 ;;
  conan-clients-down) CONAN_CLIENTS=down ;;
  conan) run='^TestR_CONAN_023_'; CONAN_CLIENTS=1; export QUADER_E2E_CONANSTUB=1 ;;
  # <<< CONAN-11 conan
  # >>> CRAN-12 cran
  # The CRAN acceptance tests (formats/cran.md R-CRAN-022, R-CRAN-028, docs/developer/e2e.md#the-cran-tests): the counting CRAN-like test
  # upstream, one client pod (R of the r-base image with renv, remotes and pak in the namespace quader-e2e-cran), the default profile. CI
  # runs `cran` as the job e2e-cran.
  cran-clients) run='^TestR_CRAN_022_CRANClients$'; CRAN_CLIENTS=1 ;;
  cran-clients-down) CRAN_CLIENTS=down ;;
  cran) run='^TestR_CRAN_022_'; CRAN_CLIENTS=1; export QUADER_E2E_CRANSTUB=1 ;;
  # <<< CRAN-12 cran
  # >>> VSX-10 vsx
  # The VS Code extension acceptance tests (formats/vsx.md R-VSX-026, docs/developer/e2e.md#the-vs-code-extension-tests): the counting Open
  # VSX test upstream, one client pod (code-server in the namespace quader-e2e-vsx), the default profile. CI runs `vsx` as the job e2e-vsx.
  vsx-clients) run='^TestR_VSX_026_VSXClients$'; VSX_CLIENTS=1 ;;
  vsx-clients-down) VSX_CLIENTS=down ;;
  vsx) run='^TestR_VSX_026_'; VSX_CLIENTS=1; export QUADER_E2E_VSXSTUB=1 ;;
  # <<< VSX-10 vsx
  # >>> HEX-13 hex
  # The Hex acceptance tests (formats/hex.md R-HEX-021, R-HEX-027, docs/developer/e2e.md#the-hex-tests): the counting Hex repository test
  # upstream, one client pod (Mix with the Hex client and rebar3 in the namespace quader-e2e-hex), the default profile. CI runs `hex` as the
  # job e2e-hex.
  hex-clients) run='^TestR_HEX_021_HexClients$'; HEX_CLIENTS=1 ;;
  hex-clients-down) HEX_CLIENTS=down ;;
  hex) run='^TestR_HEX_021_'; HEX_CLIENTS=1; export QUADER_E2E_HEXSTUB=1 ;;
  # <<< HEX-13 hex
  # >>> M6a upgrade
  # The upgrade tests (R-HA-020, docs/developer/e2e.md#the-upgrade-tests): the release is removed, the database, Valkey and the
  # installation's object-store locations are emptied, a release is installed, upgraded to the chart of the working tree and the image under test under npm ci, npm publish
  # and dotnet restore loops through a virtual repository over a remote and a local repository, and a browser journey; the cluster
  # ends with the current dev release again. Two client pods of each kind, the two counting test upstreams, and the browser tier on
  # the host (npm ci in web/, npx playwright install chromium). The sets are cut by what they test (Q-HA-314):
  # - upgrade: the rolling upgrade of the commit, from the image of `make image-marked` (QUADER_IMAGE_MARKED, the working tree with
  #   its second UI bundle) to the image under test (Q-HA-124). No published artifact; nightly, on dispatch, locally.
  # - upgrade-release: the upgrade and rollback from the newest published release before the commit (Q-HA-311), which a commit that
  #   needs a new database skips before the first stable release (Q-HA-312). The release tags must be in the checkout (git fetch
  #   --tags) and the cluster needs access to Docker Hub and https://guided-traffic.github.io/quader/. On dispatch and locally until
  #   the first stable release (Q-ARCH-340).
  # Long legs: a red one is a finding, not a blocker (owner, 2026-11-01).
  upgrade) run='^TestUpgrade_R_HA_020_AcrossTwoBundles$'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=2; NUGET_CLIENTS=1; NUGET_CLIENTS_DEFAULT_PODS=2; export QUADER_E2E_NPMSTUB=1 QUADER_E2E_NUGETSTUB=1 ;;
  upgrade-release) run='^TestUpgrade_R_HA_020_RollingFromThePreviousRelease$'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=2; NUGET_CLIENTS=1; NUGET_CLIENTS_DEFAULT_PODS=2; export QUADER_E2E_NPMSTUB=1 QUADER_E2E_NUGETSTUB=1 ;;
  # <<< M6a upgrade
  # >>> M5 backup
  # The backup and restore suite (R-BAK-029, R-HA-052 "Restore drill, quader backup", docs/developer/e2e.md#the-backup-tests): the `backup`
  # profile (garbage collection without a grace period, values-backup.yaml), a second installation in the namespace quader-restore
  # (deploy/dev/restore-ns.sh) with a database, a Valkey and a blob bucket of its own, and one npm client pod (`npm view`, `npm unpublish`). The drill
  # backs up while a load publishes, deletes and collects, restores into the second installation and judges it. A long leg: nightly,
  # on dispatch, locally (a red long leg is a finding, not a blocker, owner 2026-11-01).
  # The double of the CI issuer (QUADER_E2E_OIDCSTUB=1) is for E5.12's CI bullets in TestBackupJournal (Q-BAK-60): a disabled mapping and a single-use token across a restore.
  backup) run='^TestBackup'; skip='^TestBackupPITR'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=1; export QUADER_E2E_OIDCSTUB=1 ;;
  # The point-in-time restore drill (R-HA-025, R-HA-023, R-HA-054, E5.1, docs/developer/e2e.md#the-point-in-time-restore-drill): the `backup` profile on a
  # cluster whose PostgreSQL archives its WAL through the Barman Cloud plugin (QUADER_PITR=1, up.sh), so the profile switch of the test installs the
  # plugin. The cluster stays archiving until it is recreated. A long leg: nightly (step of the job e2e-backup), on dispatch, locally.
  backup-pitr) run='^TestBackupPITR'; export QUADER_PITR=1 ;;
  # <<< M5 backup
  # >>> M5 edge
  # The edge requirements of R-HA-039 and the Gateway API of R-HA-038 (docs/developer/e2e.md#the-edge-and-alert-tests, exit criterion E5.5): the profile
  # `edge` (Envoy Gateway with the Gateway `shared`, an HTTPRoute beside the Ingress, spool and upload limit for 6 GiB; up.sh installs it), one npm and one
  # NuGet client pod whose forwarders the test points at the Ingress and at the Gateway in turn. The 6 GiB and 2 GiB bodies are streamed from /dev/urandom, no file of them is written.
  # A long leg: nightly (job e2e-edge), on dispatch, locally (a red long leg is a finding, not a blocker, owner 2026-11-01).
  edge) run='^TestEdge_'; NPM_CLIENTS=1; NPM_CLIENTS_DEFAULT_PODS=1; NUGET_CLIENTS=1; NUGET_CLIENTS_DEFAULT_PODS=1; export QUADER_E2E_TIMEOUT="${QUADER_E2E_TIMEOUT:-160m}" ;;
  # The alerts of R-HA-045 in their R-HA-052 scenarios (R-OPS-045, R-OPS-046): the profile `alerts` (kube-prometheus-stack in the namespace monitoring,
  # the ServiceMonitor and the PrometheusRule rendered) on the cluster without the poolers, as the chart installs by default (drain variant D
  # is not part of "Maintenance stays quiet", Q-HA-509), no client pods.
  alerts) run='^TestAlerts_'; export QUADER_E2E_TIMEOUT="${QUADER_E2E_TIMEOUT:-190m}" ;;
  # <<< M5 edge
  *) run="$set_name" ;;
esac

# QUADER_E2E_RUN replaces the expression of any set (a single subtest while developing: QUADER_E2E_RUN='^TestNPMMatrix/rows/R-NPM-045_E2.1_npm11').
run="${QUADER_E2E_RUN:-${run:-}}"
# A set may skip tests (go test -skip); QUADER_E2E_RUN names the tests itself, so it drops the skip.
skip="${skip:-}"
[ -z "${QUADER_E2E_RUN:-}" ] || skip=

# A set declared empty_ok (Q-ARCH-276) passes with a notice while its expression names no test in test/e2e. The names are
# read from the sources (func Test... in *_test.go): the check needs neither a cluster nor a compile, because TestMain of
# the package needs both. Once a test of the name exists, the set runs it and the rule below applies (a run that ran
# nothing fails).
if [ "${empty_ok:-}" = 1 ] && [ -z "${QUADER_E2E_RUN:-}" ]; then
  named="$(grep -h -o '^func Test[A-Za-z0-9_]*' "$REPO_ROOT"/test/e2e/*_test.go | sed 's/^func //' | grep -c -E "$run" || true)"
  if [ "$named" = 0 ]; then
    log "e2e set '$set_name' names no test yet ('$run' matches nothing in test/e2e): nothing to run (Q-ARCH-276)"
    exit 0
  fi
fi
require_cluster

EDGE_PORT="$(docker port "${CLUSTER}-control-plane" 30443/tcp 2>/dev/null | head -1 | sed 's/.*://' || true)"
EDGE_PORT="${EDGE_PORT:-$DEV_HTTP_PORT}"
OUT="${QUADER_E2E_OUT:-$REPO_ROOT/.out/e2e}"
mkdir -p "$OUT" "$REPO_ROOT/.out"

helm --kube-context "$CTX" -n "$NS" status quader >/dev/null 2>&1 || die "the quader release is not installed; run make dev-up"

# ── the evidence of a stalled cluster ────────────────────────────────────────
# Beside every set, green or red: the pressure of the host and of each kind node, HAProxy's connection counters, the Secrets
# and the events, and the logs of the pods that were deleted or evicted (deploy/dev/e2e-evidence.sh, docs/developer/e2e.md#reading-a-stall).
# It ends with this script, whatever the result, and never fails the set.
if [ "${QUADER_E2E_EVIDENCE:-1}" = 1 ] && [ "${set_name%-down}" = "$set_name" ]; then
  "$DEV_DIR/e2e-evidence.sh" start "$OUT/evidence" || log "the evidence recorders did not start"
  trap '"$DEV_DIR/e2e-evidence.sh" stop "$OUT/evidence" || true' EXIT
fi

# ── k6 ───────────────────────────────────────────────────────────────────────
[ "${K6_IMAGE#*:}" != "$K6_IMAGE" ] || die "K6_IMAGE is not set in tools/versions.env"
tag="${K6_IMAGE#*:}"; tag="${tag%%@*}"
[ "v$tag" = "$K6_VERSION" ] || die "K6_IMAGE tag $tag does not match K6_VERSION $K6_VERSION in tools/versions.env"
# Every pull and image build of this script runs through .github/scripts/fetch.sh: each attempt bounded, three attempts, the
# failure named (2026-11-23: a mirror that trickles held builds until their step's limit). The driver's and the test upstreams'
# builds fetch only their base image ($RUNTIME_BASE_IMAGE, about 2 MB), so the bound of the whole build is the bound of that pull.
FETCH="$REPO_ROOT/.github/scripts/fetch.sh"
# require_images SWITCH IMAGE...: with the build switched off (QUADER_E2E_CLIENTS_IMAGE_BUILD=0, the pipeline's legs and a
# local rerun), every image must be in the local Docker already; a missing one fails here with its name and the switch, not later in
# a `docker create` or `kind load` that names neither (F-078).
require_images() {
  local switch="$1" image missing=()
  shift
  for image in "$@"; do docker image inspect "$image" >/dev/null 2>&1 || missing+=("$image"); done
  [ "${#missing[@]}" -eq 0 ] || die "$switch=0 says the images are built, but ${missing[*]} is not in the local Docker; build it (unset $switch) or load it"
}
docker image inspect "$K6_IMAGE" >/dev/null 2>&1 || { log "pulling $K6_IMAGE"; "$FETCH" "the pull of $K6_IMAGE" 180 3 docker pull --quiet "$K6_IMAGE" >/dev/null || die "$K6_IMAGE could not be pulled"; }
# the helper container of the clients-first readings (test/e2e/mirror_readings_test.go) reads the cgroup of the kind nodes
docker image inspect "$INTEGRATION_TOOLS_IMAGE" >/dev/null 2>&1 || { log "pulling $INTEGRATION_TOOLS_IMAGE"; "$FETCH" "the pull of $INTEGRATION_TOOLS_IMAGE" 180 3 docker pull --quiet "$INTEGRATION_TOOLS_IMAGE" >/dev/null || log "$INTEGRATION_TOOLS_IMAGE not pulled: the readings record the nodes' cgroup as absent"; }

# ── the driver ───────────────────────────────────────────────────────────────
ARCH="$(arch)"
DRIVER_IMAGE="quader-e2e-driver:$DEV_TAG"
BUILD="$REPO_ROOT/.out/e2e-driver"
rm -rf "$BUILD"; mkdir -p "$BUILD"
if [ -n "${QUADER_E2E_DRIVER_BIN:-}" ]; then
  log "using the prebuilt driver $QUADER_E2E_DRIVER_BIN"
  cp "$QUADER_E2E_DRIVER_BIN" "$BUILD/driver-linux-$ARCH"
else
  log "building the driver for linux/$ARCH"
  (cd "$REPO_ROOT" && CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" go build -trimpath -o "$BUILD/driver-linux-$ARCH" ./test/e2e/cmd/driver)
fi
"$FETCH" "the build of $DRIVER_IMAGE on $RUNTIME_BASE_IMAGE" 120 3 docker buildx build --load --platform "linux/$ARCH" --build-arg RUNTIME_BASE_IMAGE="$RUNTIME_BASE_IMAGE" \
  --label quader.build=e2e-image -f "$REPO_ROOT/test/e2e/Dockerfile" -t "$DRIVER_IMAGE" "$BUILD" >"$OUT/driver-image.log" 2>&1 || { tail -20 "$OUT/driver-image.log" >&2; die "driver image build failed"; }
# the image this tag named before is untagged now; the label is the Makefile's E2E_IMAGE_BUILD_LABEL, so nothing else is pruned
docker image prune --force --filter dangling=true --filter label=quader.build=e2e-image >/dev/null 2>&1 || log "the prune of the untagged e2e images failed; it fails nothing"
kind load docker-image "$DRIVER_IMAGE" --name "$CLUSTER" >"$OUT/driver-load.log" 2>&1 || { tail -20 "$OUT/driver-load.log" >&2; die "kind load failed"; }

# The pod is the worker pod's template with another command: the same ConfigMap and Secrets, the same
# security contexts, no probes and no ports. It carries the labels the Valkey NetworkPolicy admits, a
# component label no Service, PodDisruptionBudget or spread constraint selects, and runs on the control-
# plane node so a drain of a worker node never evicts it.
log "starting the driver pod"
kn delete pod quader-e2e-driver --ignore-not-found --wait=true >/dev/null
kn get deployment quader-worker -o json | jq --arg image "$DRIVER_IMAGE" --arg ns "$NS" '
  .spec.template as $t
  | { apiVersion: "v1", kind: "Pod",
      metadata: { name: "quader-e2e-driver", namespace: $ns,
                  labels: ($t.metadata.labels | .["app.kubernetes.io/component"] = "e2e-driver") },
      spec: ($t.spec
        | del(.topologySpreadConstraints)
        | .terminationGracePeriodSeconds = 5
        | .nodeSelector = {"node-role.kubernetes.io/control-plane": ""}
        | .tolerations = [{"key": "node-role.kubernetes.io/control-plane", "operator": "Exists", "effect": "NoSchedule"}]
        | .containers[0] |= (.image = $image | .imagePullPolicy = "IfNotPresent" | .args = ["idle"] | del(.ports, .startupProbe, .livenessProbe, .readinessProbe))) }' \
  | kn apply -f - >/dev/null
kn wait --for=condition=Ready pod/quader-e2e-driver --timeout=120s >/dev/null || { kn describe pod quader-e2e-driver >&2; die "the driver pod did not become ready"; }

# ── the test upstreams ───────────────────────────────────────────────────────
# stub_image <stub> <title> builds the image of test/<stub> (make <name>-stub-image for the stub <name>stub) for linux/$ARCH and loads it
# into kind as quader-e2e-<stub>:$DEV_TAG. stub_start <stub> <title> [<manifest>] applies deploy/dev/<manifest> (default <stub>.yaml; a
# ${STUB} in it is <stub>) and (re)starts its Deployment quader-<stub> once its Certificate quader-<stub>-tls from the dev CA is ready.
# stub_up <stub> <title> is both: the whole block of a format's test upstream is its switch, this call and the hosts it exports.
stub_image() {
  local stub="$1" title="$2"
  log "building the $title image for linux/$ARCH"
  (cd "$REPO_ROOT" && make --no-print-directory "${stub%stub}-stub-image" IMAGE_ARCH="$ARCH") >"$OUT/$stub-image.log" 2>&1 || { tail -20 "$OUT/$stub-image.log" >&2; die "$title image build failed"; }
  kind load docker-image "quader-e2e-$stub:$DEV_TAG" --name "$CLUSTER" >"$OUT/$stub-load.log" 2>&1 || { tail -20 "$OUT/$stub-load.log" >&2; die "kind load of the $title failed"; }
}

stub_start() {
  local stub="$1" title="$2" manifest="${3:-$1.yaml}"
  log "starting the $title"
  render "$DEV_DIR/$manifest" | sed -e "s|\${STUB}|$stub|g" | kn apply -f - >/dev/null
  kn wait --for=condition=Ready "certificate/quader-$stub-tls" --timeout=3m >/dev/null
  kn rollout restart "deployment/quader-$stub" >/dev/null  # same tag, new image content
  kn rollout status "deployment/quader-$stub" --timeout=3m >/dev/null || { kn describe pod -l "app.kubernetes.io/name=quader-$stub" >&2; die "the $title did not become ready"; }
}

stub_up() {
  stub_image "$1" "$2"
  stub_start "$1" "$2"
}

# >>> M2 npm-stub
# ── the counting npm test upstream ───────────────────────────────────────────
# QUADER_E2E_NPMSTUB=1 builds the image of test/npmstub (make npm-stub-image), loads it into kind and (re)starts
# the stub of deploy/dev/npmstub.yaml: Service npmstub.<ns>.svc:443, TLS from the dev CA, control token in Secret
# quader-npmstub. The tests that need it read QUADER_E2E_NPMSTUB_HOST. Nothing here runs without the switch.
if [ "${QUADER_E2E_NPMSTUB:-0}" = "1" ]; then
  stub_up npmstub "npm test upstream"
  export QUADER_E2E_NPMSTUB_HOST="npmstub.$NS.svc"
fi
# <<< M2 npm-stub

# >>> M3 nuget-stub
# ── the counting NuGet test upstream ─────────────────────────────────────────
# QUADER_E2E_NUGETSTUB=1 builds the image of test/nugetstub (make nuget-stub-image), loads it into kind and (re)starts
# the stub of deploy/dev/nugetstub.yaml: Services nugetstub.<ns>.svc (index, registrations) and nugetstub-content.<ns>.svc
# (flat container, search) on 443 in front of one pod, TLS from the dev CA, control token in Secret quader-nugetstub. The
# tests read QUADER_E2E_NUGETSTUB_HOST (the API host; the upstream URL of a remote repository is
# https://$QUADER_E2E_NUGETSTUB_HOST/v3/index.json) and QUADER_E2E_NUGETSTUB_CONTENT_HOST (the second host, which the
# repository names in its extraHosts, R-NUGET-014). quader trusts the dev CA for upstreams through
# proxy.outbound.tls.ca_files (values-dev.yaml). Nothing here runs without the switch.
if [ "${QUADER_E2E_NUGETSTUB:-0}" = "1" ]; then
  stub_up nugetstub "NuGet test upstream"
  export QUADER_E2E_NUGETSTUB_HOST="nugetstub.$NS.svc" QUADER_E2E_NUGETSTUB_CONTENT_HOST="nugetstub-content.$NS.svc"
fi
# <<< M3 nuget-stub

# >>> T16 oci-stub
# ── the counting OCI test upstream ───────────────────────────────────────────
# QUADER_E2E_OCISTUB=1 builds the image of test/ocistub (make oci-stub-image), loads it into kind and (re)starts the stub of
# deploy/dev/ocistub.yaml: the Services ocistub.<ns>.svc (the registry), ocistub-auth.<ns>.svc (the token realm) and
# ocistub-cdn.<ns>.svc (the blob CDN) on 443 in front of one pod, TLS from the dev CA, control token in Secret quader-ocistub. The tests read
# QUADER_E2E_OCISTUB_HOST (the registry; the upstream URL of a remote repository is https://$QUADER_E2E_OCISTUB_HOST/) and
# QUADER_E2E_OCISTUB_REALM_HOST and QUADER_E2E_OCISTUB_CDN_HOST (the two hosts a remote lists in its extraHosts, R-OCI-021). quader trusts the
# dev CA for upstreams through proxy.outbound.tls.ca_files (values-dev.yaml). Nothing here runs without the switch.
if [ "${QUADER_E2E_OCISTUB:-0}" = "1" ]; then
  stub_up ocistub "OCI test upstream"
  export QUADER_E2E_OCISTUB_HOST="ocistub.$NS.svc" QUADER_E2E_OCISTUB_REALM_HOST="ocistub-auth.$NS.svc" QUADER_E2E_OCISTUB_CDN_HOST="ocistub-cdn.$NS.svc"
fi
# <<< T16 oci-stub

# >>> T17 deb-stub
# ── the counting Debian archive test upstream ────────────────────────────────
# QUADER_E2E_DEBSTUB=1 builds the image of test/debstub (make deb-stub-image), loads it into kind and (re)starts the stub of
# deploy/dev/debstub.yaml: Service debstub.<ns>.svc on 443, TLS from the dev CA, control token in Secret quader-debstub. It serves the suites
# stable and testing under /debian/, the flat repository /flat/ and the flat root /flatroot/ (docs/developer/deb.md). The tests read
# QUADER_E2E_DEBSTUB_HOST (the upstream URL of a remote repository is https://$QUADER_E2E_DEBSTUB_HOST/debian/). quader trusts the dev CA for upstreams
# through proxy.outbound.tls.ca_files (values-dev.yaml). Nothing here runs without the switch.
if [ "${QUADER_E2E_DEBSTUB:-0}" = "1" ]; then
  stub_up debstub "Debian archive test upstream"
  export QUADER_E2E_DEBSTUB_HOST="debstub.$NS.svc"
fi
# <<< T17 deb-stub

# >>> M4 oidc-stub
# ── the GitLab-shaped OIDC issuer double ─────────────────────────────────────
# QUADER_E2E_OIDCSTUB=1 builds the image of test/oidcstub (make oidc-stub-image), loads it into kind and (re)starts the
# double of deploy/dev/oidcstub.yaml with STUB=oidcstub: Service oidcstub.<ns>.svc, port 443 for the issuer endpoints and
# 8444 for the control API (mint, rotate, faults, counters), TLS from the dev CA, control token in Secret quader-oidcstub.
# The tests read QUADER_E2E_OIDCSTUB_HOST (the issuer is https://$QUADER_E2E_OIDCSTUB_HOST) and QUADER_E2E_OIDCSTUB_CONTROL_URL.
# QUADER_E2E_OIDCSTUB_SINGLE=1 starts a second double, STUB=oidcstub-single, the issuer of the single-use tests (its own
# issuer URL, keys, counters and control token; QUADER_E2E_OIDCSTUB_SINGLE_HOST). quader trusts the dev CA for outbound
# requests through proxy.outbound.tls.ca_files (values-dev.yaml). Nothing here runs without the switch.
if [ "${QUADER_E2E_OIDCSTUB:-0}" = "1" ]; then
  stub_image oidcstub "OIDC issuer double"
  stubs="oidcstub"
  [ "${QUADER_E2E_OIDCSTUB_SINGLE:-0}" != "1" ] || stubs="oidcstub oidcstub-single"
  for stub in $stubs; do stub_start "$stub" "OIDC issuer double $stub" oidcstub.yaml; done
  export QUADER_E2E_OIDCSTUB_HOST="oidcstub.$NS.svc" QUADER_E2E_OIDCSTUB_CONTROL_URL="https://oidcstub.$NS.svc:8444"
  [ "${QUADER_E2E_OIDCSTUB_SINGLE:-0}" != "1" ] || export QUADER_E2E_OIDCSTUB_SINGLE_HOST="oidcstub-single.$NS.svc"
fi
# <<< M4 oidc-stub

# >>> M4b osv-stub
# ── the test advisory source (R-VULN-029) ────────────────────────────────────
# QUADER_E2E_OSVSTUB=1 builds the image of test/osvstub (make osv-stub-image), loads it into kind and (re)starts the stub
# of deploy/dev/osvstub.yaml: Service osvstub.<ns>.svc on 443, TLS from the dev CA, control token in Secret
# quader-osvstub. It serves osv.dev's bucket layout (<ecosystem>/all.zip, modified_id.csv, <id>.json, ecosystems.txt) and
# the known-exploited catalog from a synthetic fixture for the test packages of the npm and NuGet test upstreams. The tests
# read QUADER_E2E_OSVSTUB_HOST (vulnerabilities.sources.osv.base_url is https://$QUADER_E2E_OSVSTUB_HOST/, the catalog is
# https://$QUADER_E2E_OSVSTUB_HOST/sites/default/files/feeds/known_exploited_vulnerabilities.json). quader trusts the dev CA
# for upstreams through proxy.outbound.tls.ca_files (values-dev.yaml). Nothing here runs without the switch.
if [ "${QUADER_E2E_OSVSTUB:-0}" = "1" ]; then
  stub_up osvstub "test advisory source"
  export QUADER_E2E_OSVSTUB_HOST="osvstub.$NS.svc"
fi
# <<< M4b osv-stub

# ── the tests ────────────────────────────────────────────────────────────────
# The whole path is TLS (R-ARCH-035): the edge serves the dev CA's certificate for localhost, and the
# pods' :8081 is HTTPS too. The scheme and the CA stay parameters: QUADER_DEV_SCHEME (https|http),
# QUADER_DEV_OPS_SCHEME (the scheme of the pods' :8081, default https), QUADER_DEV_CA_FILE (a PEM bundle that
# signs the edge's certificate, default .dev/pki/ca.crt written by up.sh), QUADER_E2E_K6_TARGET (default
# https://localhost:30443, the edge's HTTPS NodePort; the name must be one the certificate carries) and
# QUADER_E2E_K6_HOSTS_ADDR (host:port that name resolves to inside the k6 container, default the control-plane
# node's address on the Docker network `kind`).
SCHEME="${QUADER_DEV_SCHEME:-https}"
OPS_SCHEME="${QUADER_DEV_OPS_SCHEME:-https}"
CA_FILE="${QUADER_DEV_CA_FILE:-}"
if [ "$SCHEME" = "https" ] || [ "$OPS_SCHEME" = "https" ]; then
  CA_FILE="${CA_FILE:-$STATE_DIR/pki/ca.crt}"
  [ -s "$CA_FILE" ] || die "the dev CA $CA_FILE is missing; run make dev-up"
fi
if [ "$SCHEME" = "https" ]; then
  node_ip="$(docker inspect -f '{{.NetworkSettings.Networks.kind.IPAddress}}' "${CLUSTER}-control-plane")"
  K6_TARGET="${QUADER_E2E_K6_TARGET:-https://localhost:30443}"
  K6_HOSTS_ADDR="${QUADER_E2E_K6_HOSTS_ADDR:-$node_ip:30443}"
else
  K6_TARGET="${QUADER_E2E_K6_TARGET:-http://${CLUSTER}-control-plane:30080}"
  K6_HOSTS_ADDR="${QUADER_E2E_K6_HOSTS_ADDR:-}"
fi
export QUADER_E2E_REPO="$REPO_ROOT" QUADER_E2E_CONTEXT="$CTX" QUADER_E2E_NAMESPACE="$NS" \
  QUADER_E2E_EDGE_URL="$SCHEME://localhost:$EDGE_PORT" QUADER_E2E_K6_TARGET="$K6_TARGET" \
  QUADER_E2E_K6_IMAGE="$K6_IMAGE" QUADER_E2E_OUT="$OUT" \
  QUADER_E2E_OPS_SCHEME="$OPS_SCHEME" QUADER_E2E_CA_FILE="$CA_FILE" QUADER_E2E_K6_HOSTS_ADDR="$K6_HOSTS_ADDR" \
  QUADER_E2E_OPENSSL_IMAGE="$OPENSSL_IMAGE" QUADER_E2E_TOOLS_IMAGE="$INTEGRATION_TOOLS_IMAGE" \
  QUADER_E2E_DEV_DIR="$DEV_DIR" QUADER_E2E_SCATTER_RETURN="${QUADER_E2E_SCATTER_RETURN:-1}" QUADER_DEV_HTTP_PORT="$EDGE_PORT"

# >>> M2 npm-clients
# The client pods of the npm acceptance matrix (R-NPM-045, docs/developer/e2e.md#the-npm-client-matrix). Each pod
# runs the forwarder fwd as its only process: it listens on 127.0.0.1:<edge port> inside the pod and relays to
# the in-cluster edge, so the base URL of the setup snippets (https://localhost:<port>) works unchanged and the
# certificate is verified for `localhost`. The dev CA is mounted from a ConfigMap, never baked into the image.
# The clients run through `kubectl exec <pod> -- <row> ...` (npm10 ... yarn1, see test/e2e/clients/bin).
NPM_CLIENTS_IMAGE="quader-e2e-clients:$DEV_TAG"
NPM_CLIENTS_LABEL="app.kubernetes.io/component=e2e-npm-client"
NPM_CLIENTS_PREFIX="quader-e2e-npm-"
NPM_CLIENTS_COUNT="${QUADER_E2E_NPM_CLIENTS_PODS:-${NPM_CLIENTS_DEFAULT_PODS:-1}}"

npm_clients_down() {
  kn delete pod -l "$NPM_CLIENTS_LABEL" --ignore-not-found --wait=true >/dev/null
  kn delete configmap quader-e2e-npm-ca --ignore-not-found >/dev/null
}

# npm_clients_exec <index> <command...>: what the tests do through kubectl, for a shell session.
npm_clients_exec() {
  local i="$1"; shift
  kn exec "${NPM_CLIENTS_PREFIX}${i}" -- "$@"
}

npm_clients_up() {
  # QUADER_E2E_REUSE_CLIENTS=1 keeps client pods that are already there (the right number, all ready): loading the images into
  # the cluster takes minutes, and a test written against the same image needs no new pods.
  if [ "${QUADER_E2E_REUSE_CLIENTS:-0}" = 1 ] && [ "$(kn get pods -l "$NPM_CLIENTS_LABEL" --field-selector=status.phase=Running -o name 2>/dev/null | wc -l | tr -d ' ')" = "$NPM_CLIENTS_COUNT" ]; then
    log "reusing the $NPM_CLIENTS_COUNT npm client pod(s) (QUADER_E2E_REUSE_CLIENTS=1)"
    return 0
  fi
  local target="${QUADER_E2E_NPM_CLIENTS_TARGET:-haproxy-ingress.ingress-controller.svc.cluster.local:443}" i
  [ -n "${CA_FILE:-}" ] && [ -s "$CA_FILE" ] || die "the client pods verify the edge against the dev CA, which is missing (QUADER_DEV_CA_FILE, QUADER_DEV_SCHEME=https; run make dev-up)"
  if [ "${QUADER_E2E_CLIENTS_IMAGE_BUILD:-1}" != 0 ]; then
    "$REPO_ROOT/test/e2e/clients/build.sh" "$NPM_CLIENTS_IMAGE" >"$OUT/npm-clients-image.log" 2>&1 || { tail -20 "$OUT/npm-clients-image.log" >&2; die "clients image build failed"; }
  else
    require_images QUADER_E2E_CLIENTS_IMAGE_BUILD "$NPM_CLIENTS_IMAGE"
  fi
  # the pods run on the control-plane node only (nodeSelector below): one copy of the image, not one per node
  kind load docker-image "$NPM_CLIENTS_IMAGE" --name "$CLUSTER" --nodes "${CLUSTER}-control-plane" >"$OUT/npm-clients-load.log" 2>&1 || { tail -20 "$OUT/npm-clients-load.log" >&2; die "kind load failed"; }
  npm_clients_down
  kn create configmap quader-e2e-npm-ca --from-file=ca.crt="$CA_FILE" >/dev/null
  log "starting $NPM_CLIENTS_COUNT client pod(s) forwarding localhost:$EDGE_PORT to $target"
  for i in $(seq 0 $((NPM_CLIENTS_COUNT - 1))); do
    jq -n --arg name "${NPM_CLIENTS_PREFIX}${i}" --arg ns "$NS" --arg image "$NPM_CLIENTS_IMAGE" \
      --arg listen "127.0.0.1:$EDGE_PORT" --arg target "$target" '
      { apiVersion: "v1", kind: "Pod",
        metadata: { name: $name, namespace: $ns, labels: { "app.kubernetes.io/name": "quader-e2e", "app.kubernetes.io/component": "e2e-npm-client" } },
        spec: {
          terminationGracePeriodSeconds: 5,
          nodeSelector: { "node-role.kubernetes.io/control-plane": "" },
          tolerations: [{ key: "node-role.kubernetes.io/control-plane", operator: "Exists", effect: "NoSchedule" }],
          automountServiceAccountToken: false,
          # the host of the customers endpoint (values-dev.yaml) is the forwarder too: E2.12 uses its registry URLs unchanged;
          # so are the hosts of the e2e Bastions (deploy/dev/bastion.sh)
          hostAliases: [{ ip: "127.0.0.1", hostnames: ["packages.quader.localhost", "bastion-volume.quader.localhost", "bastion-bucket.quader.localhost"] }],
          securityContext: { runAsNonRoot: true, runAsUser: 1000, runAsGroup: 1000, seccompProfile: { type: "RuntimeDefault" } },
          containers: [{
            name: "clients", image: $image, imagePullPolicy: "IfNotPresent",
            args: ["-listen", $listen, "-to", $target, "-target-file", "/tmp/target"],
            env: [{ name: "NODE_EXTRA_CA_CERTS", value: "/etc/quader-ca/ca.crt" }],
            securityContext: { allowPrivilegeEscalation: false, readOnlyRootFilesystem: true, capabilities: { drop: ["ALL"] } },
            volumeMounts: [
              { name: "ca", mountPath: "/etc/quader-ca", readOnly: true },
              { name: "work", mountPath: "/work" },
              { name: "tmp", mountPath: "/tmp" } ] }],
          volumes: [
            { name: "ca", configMap: { name: "quader-e2e-npm-ca" } },
            { name: "work", emptyDir: { sizeLimit: "2Gi" } },
            { name: "tmp", emptyDir: { sizeLimit: "512Mi" } } ] } }' \
      | kn apply -f - >/dev/null
  done
  kn wait --for=condition=Ready pod -l "$NPM_CLIENTS_LABEL" --timeout=120s >/dev/null || { kn describe pod -l "$NPM_CLIENTS_LABEL" >&2; die "the client pods did not become ready"; }
}

if [ "${NPM_CLIENTS:-}" = down ]; then npm_clients_down; log "client pods removed"; exit 0; fi
if [ "${NPM_CLIENTS:-}" = 1 ]; then
  npm_clients_up
  export QUADER_E2E_NPM_CLIENTS_POD_PREFIX="$NPM_CLIENTS_PREFIX" QUADER_E2E_NPM_CLIENTS_PODS="$NPM_CLIENTS_COUNT"
fi
# <<< M2 npm-clients

# >>> M3 nuget-clients
# The client pods of the NuGet acceptance tests (R-NUGET-027, docs/developer/e2e.md#the-nuget-clients), built like the npm
# ones: fwd is PID 1 behind entrypoint.sh, which first builds the trust of .NET and Mono from the mounted dev CA (the
# bundle at SSL_CERT_FILE, the Mono store below HOME) and then marks the pod ready. The clients run through
# `kubectl exec <pod> -- dotnet|nuget ...`; every test sets NUGET_PACKAGES and NUGET_HTTP_CACHE_PATH below /work.
NUGET_CLIENTS_IMAGE="quader-e2e-nugetclients:$DEV_TAG"
NUGET_CLIENTS_LABEL="app.kubernetes.io/component=e2e-nuget-client"
NUGET_CLIENTS_PREFIX="quader-e2e-nuget-"
NUGET_CLIENTS_COUNT="${QUADER_E2E_NUGET_CLIENTS_PODS:-${NUGET_CLIENTS_DEFAULT_PODS:-1}}"

nuget_clients_down() {
  kn delete pod -l "$NUGET_CLIENTS_LABEL" --ignore-not-found --wait=true >/dev/null
  kn delete configmap quader-e2e-nuget-ca --ignore-not-found >/dev/null
}

nuget_clients_up() {
  if [ "${QUADER_E2E_REUSE_CLIENTS:-0}" = 1 ] && [ "$(kn get pods -l "$NUGET_CLIENTS_LABEL" --field-selector=status.phase=Running -o name 2>/dev/null | wc -l | tr -d ' ')" = "$NUGET_CLIENTS_COUNT" ]; then
    log "reusing the $NUGET_CLIENTS_COUNT NuGet client pod(s) (QUADER_E2E_REUSE_CLIENTS=1)"
    return 0
  fi
  local target="${QUADER_E2E_NUGET_CLIENTS_TARGET:-haproxy-ingress.ingress-controller.svc.cluster.local:443}" i
  [ -n "${CA_FILE:-}" ] && [ -s "$CA_FILE" ] || die "the client pods verify the edge against the dev CA, which is missing (QUADER_DEV_CA_FILE, QUADER_DEV_SCHEME=https; run make dev-up)"
  if [ "${QUADER_E2E_CLIENTS_IMAGE_BUILD:-1}" != 0 ]; then
    "$REPO_ROOT/test/e2e/nugetclients/build.sh" "$NUGET_CLIENTS_IMAGE" >"$OUT/nuget-clients-image.log" 2>&1 || { tail -20 "$OUT/nuget-clients-image.log" >&2; die "NuGet clients image build failed"; }
  else
    require_images QUADER_E2E_CLIENTS_IMAGE_BUILD "$NUGET_CLIENTS_IMAGE"
  fi
  # the pods run on the control-plane node only (nodeSelector below): one copy of the 2.3 GB image, not one per node
  kind load docker-image "$NUGET_CLIENTS_IMAGE" --name "$CLUSTER" --nodes "${CLUSTER}-control-plane" >"$OUT/nuget-clients-load.log" 2>&1 || { tail -20 "$OUT/nuget-clients-load.log" >&2; die "kind load failed"; }
  nuget_clients_down
  kn create configmap quader-e2e-nuget-ca --from-file=ca.crt="$CA_FILE" >/dev/null
  log "starting $NUGET_CLIENTS_COUNT NuGet client pod(s) forwarding localhost:$EDGE_PORT to $target"
  for i in $(seq 0 $((NUGET_CLIENTS_COUNT - 1))); do
    jq -n --arg name "${NUGET_CLIENTS_PREFIX}${i}" --arg ns "$NS" --arg image "$NUGET_CLIENTS_IMAGE" \
      --arg listen "127.0.0.1:$EDGE_PORT" --arg target "$target" --arg work "${QUADER_E2E_NUGET_CLIENTS_WORK:-4Gi}" '
      { apiVersion: "v1", kind: "Pod",
        metadata: { name: $name, namespace: $ns, labels: { "app.kubernetes.io/name": "quader-e2e", "app.kubernetes.io/component": "e2e-nuget-client" } },
        spec: {
          terminationGracePeriodSeconds: 5,
          nodeSelector: { "node-role.kubernetes.io/control-plane": "" },
          tolerations: [{ key: "node-role.kubernetes.io/control-plane", operator: "Exists", effect: "NoSchedule" }],
          automountServiceAccountToken: false,
          # the host of the customers endpoint (values-dev.yaml) is the forwarder too: R-NUGET-034 uses its registry URLs unchanged;
          # so are the hosts of the e2e Bastions (deploy/dev/bastion.sh)
          hostAliases: [{ ip: "127.0.0.1", hostnames: ["packages.quader.localhost", "bastion-volume.quader.localhost", "bastion-bucket.quader.localhost"] }],
          securityContext: { runAsNonRoot: true, runAsUser: 1000, runAsGroup: 1000, seccompProfile: { type: "RuntimeDefault" } },
          containers: [{
            name: "clients", image: $image, imagePullPolicy: "IfNotPresent",
            args: ["-listen", $listen, "-to", $target, "-target-file", "/tmp/target"],
            env: [{ name: "QUADER_CA_FILE", value: "/etc/quader-ca/ca.crt" }, { name: "SSL_CERT_FILE", value: "/tmp/quader-ca/bundle.crt" }],
            readinessProbe: { exec: { command: ["test", "-f", "/tmp/quader-ca/ready"] }, periodSeconds: 2 },
            securityContext: { allowPrivilegeEscalation: false, readOnlyRootFilesystem: true, capabilities: { drop: ["ALL"] } },
            volumeMounts: [
              { name: "ca", mountPath: "/etc/quader-ca", readOnly: true },
              { name: "work", mountPath: "/work" },
              { name: "tmp", mountPath: "/tmp" } ] }],
          volumes: [
            { name: "ca", configMap: { name: "quader-e2e-nuget-ca" } },
            { name: "work", emptyDir: { sizeLimit: $work } },
            { name: "tmp", emptyDir: { sizeLimit: "512Mi" } } ] } }' \
      | kn apply -f - >/dev/null
  done
  kn wait --for=condition=Ready pod -l "$NUGET_CLIENTS_LABEL" --timeout=180s >/dev/null || { kn describe pod -l "$NUGET_CLIENTS_LABEL" >&2; die "the NuGet client pods did not become ready"; }
}

if [ "${NUGET_CLIENTS:-}" = down ]; then nuget_clients_down; log "NuGet client pods removed"; exit 0; fi
if [ "${NUGET_CLIENTS:-}" = 1 ]; then
  nuget_clients_up
  export QUADER_E2E_NUGET_CLIENTS_POD_PREFIX="$NUGET_CLIENTS_PREFIX" QUADER_E2E_NUGET_CLIENTS_PODS="$NUGET_CLIENTS_COUNT"
fi
# <<< M3 nuget-clients

# >>> NV2-8 chocolatey-client
# The Chocolatey CLI of the NuGet v2 cases (formats/nuget.md R-NUGET-052, Q-NUGET-231, docs/developer/e2e.md#the-v2-cases-powershell-and-chocolatey): the
# official image of E2E_NUGETCLIENTS_CHOCOLATEY_IMAGE, pulled by its digest (bounded and retried through fetch.sh), tagged
# quader-e2e-nugetclients-chocolatey:<DEV_TAG> and loaded into the control-plane node, then the pod of deploy/dev/chocolatey-client.yaml beside
# a forwarder of the NuGet clients image, whose ConfigMap with the dev CA it mounts as well. The image is pulled, not built: no clients
# image of .github/scripts/client-images.sh holds it, so no leg but NuGet's loads its 916 MB. The tests read QUADER_E2E_CHOCOLATEY_POD.
CHOCOLATEY_IMAGE="quader-e2e-nugetclients-chocolatey:$DEV_TAG"
CHOCOLATEY_POD="quader-e2e-chocolatey"

chocolatey_client_up() {
  [ "${NUGET_CLIENTS:-}" = 1 ] || die "the Chocolatey client pod runs its forwarder from the NuGet clients image: start the NuGet client pods with it"
  if [ "${QUADER_E2E_REUSE_CLIENTS:-0}" = 1 ] && kn get pod "$CHOCOLATEY_POD" --field-selector=status.phase=Running -o name >/dev/null 2>&1; then
    log "reusing the Chocolatey client pod (QUADER_E2E_REUSE_CLIENTS=1)"
    return 0
  fi
  local pin="$E2E_NUGETCLIENTS_CHOCOLATEY_IMAGE" mono=""
  docker image inspect "$pin" >/dev/null 2>&1 || { log "pulling $pin"; "$FETCH" "the pull of $pin" 180 3 docker pull --quiet --platform linux/amd64 "$pin" >/dev/null || die "$pin could not be pulled"; }
  docker tag "$pin" "$CHOCOLATEY_IMAGE"
  kind load docker-image "$CHOCOLATEY_IMAGE" --name "$CLUSTER" --nodes "${CLUSTER}-control-plane" >"$OUT/chocolatey-load.log" 2>&1 || { tail -20 "$OUT/chocolatey-load.log" >&2; die "kind load of the Chocolatey image failed"; }
  [ "$ARCH" = amd64 ] || mono="--interpreter"
  kn delete pod "$CHOCOLATEY_POD" --ignore-not-found --wait=true >/dev/null
  log "starting the Chocolatey client pod forwarding localhost:$EDGE_PORT to ${QUADER_E2E_NUGET_CLIENTS_TARGET:-haproxy-ingress.ingress-controller.svc.cluster.local:443}"
  sed -e "s|\${IMAGE}|$CHOCOLATEY_IMAGE|g" -e "s|\${FWD_IMAGE}|$NUGET_CLIENTS_IMAGE|g" -e "s|\${EDGE_PORT}|$EDGE_PORT|g" \
    -e "s|\${TARGET}|${QUADER_E2E_NUGET_CLIENTS_TARGET:-haproxy-ingress.ingress-controller.svc.cluster.local:443}|g" -e "s|\${MONO_OPTIONS}|$mono|g" \
    "$DEV_DIR/chocolatey-client.yaml" | kn apply -f - >/dev/null
  kn wait --for=condition=Ready "pod/$CHOCOLATEY_POD" --timeout=180s >/dev/null || { kn describe pod "$CHOCOLATEY_POD" >&2; die "the Chocolatey client pod did not become ready"; }
}

if [ "${CHOCOLATEY_CLIENT:-}" = 1 ]; then
  chocolatey_client_up
  export QUADER_E2E_CHOCOLATEY_POD="$CHOCOLATEY_POD"
fi
# <<< NV2-8 chocolatey-client

# >>> T16 oci-clients
# The client pods of the OCI acceptance tests (R-OCI-035, Q-OCI-21, docs/developer/e2e.md#the-oci-clients): the Docker Engine (dockerd, CLI, Buildx) and Podman
# in one privileged pod each, in the namespace quader-e2e-clients (Pod Security level privileged, deploy/dev/oci-clients.yaml). Each pod's forwarder listens
# on 127.0.0.1:<edge port> and relays to the in-cluster edge, so `localhost:<edge port>` is the registry host of the setup snippets and the certificate is
# verified for `localhost`; the dev CA is mounted from a ConfigMap, never baked into the images. The tests run the clients through
# `kubectl -n quader-e2e-clients exec -c docker|podman <pod> -- ...`.
#
# The Kubernetes pull row (a pod whose image comes from a quader repository) is pulled by the kubelet of the control-plane node, whose containerd
# reaches neither the pod's forwarder nor the edge's host port. The node gets, once per run: a forwarder from 127.0.0.1:<edge port> to the edge's NodePort on the
# node's own address, and the dev CA for that host in /etc/containerd/certs.d (hosts.toml; kind's containerd reads that directory, config_path). The
# image reference of the row is localhost:<edge port>/..., the token realm of the registry is https://localhost:<edge port>/v2/_token, and both
# resolve on the node to the forwarder.
#
# The host of the set's Bastion (OCI_BASTION_HOST, bastion.sh install oci) is a registry host like localhost:<edge port>: the client pods name it in
# their host aliases (deploy/dev/oci-clients.yaml) and trust the dev CA for it, and the node resolves it to its forwarder (a line of /etc/hosts) and
# trusts the dev CA for it in /etc/containerd/certs.d, so a pod's image pulls through the Bastion (TestOCI_R_BAS_051_ThroughABastion).
OCI_BASTION_HOST="bastion-oci.quader.localhost"
OCI_CLIENTS_NS="quader-e2e-clients"
OCI_CLIENTS_LABEL="app.kubernetes.io/component=e2e-oci-client"
OCI_CLIENTS_PREFIX="quader-e2e-oci-"
OCI_CLIENTS_COUNT="${QUADER_E2E_OCI_CLIENTS_PODS:-${OCI_CLIENTS_DEFAULT_PODS:-1}}"
# QUADER_E2E_OCI_DOCKER_IMAGE, QUADER_E2E_OCI_PODMAN_IMAGE, QUADER_E2E_OCI_COSIGN_IMAGE and QUADER_E2E_OCI_DMR_IMAGE name the four images
# otherwise, for a second checkout that builds its own.
OCI_DOCKER_IMAGE="${QUADER_E2E_OCI_DOCKER_IMAGE:-quader-e2e-ociclients-docker:$DEV_TAG}"
OCI_PODMAN_IMAGE="${QUADER_E2E_OCI_PODMAN_IMAGE:-quader-e2e-ociclients-podman:$DEV_TAG}"
OCI_COSIGN_IMAGE="${QUADER_E2E_OCI_COSIGN_IMAGE:-quader-e2e-ociclients-cosign:$DEV_TAG}"
OCI_DMR_IMAGE="${QUADER_E2E_OCI_DMR_IMAGE:-quader-e2e-ociclients-dmr:$DEV_TAG}"

oci_kc() { kubectl --context "$CTX" -n "$OCI_CLIENTS_NS" "$@"; }

oci_clients_down() {
  if k get namespace "$OCI_CLIENTS_NS" >/dev/null 2>&1; then
    k delete namespace "$OCI_CLIENTS_NS" --ignore-not-found --wait=true >/dev/null
  fi
}

# oci_node_setup puts the forwarder and the containerd host configuration on the control-plane node (see above).
oci_node_setup() {
  local node="${CLUSTER}-control-plane" node_ip host="localhost:$EDGE_PORT"
  node_ip="$(docker inspect -f '{{.NetworkSettings.Networks.kind.IPAddress}}' "$node")"
  docker exec "$node" grep -q config_path /etc/containerd/config.toml \
    || die "the containerd of $node has no registry config_path: the cluster was created before deploy/dev/kind.yaml set it; create it again (deploy/dev/down.sh, make dev-up)"
  mkdir -p "$OUT/oci-node"
  (cd "$REPO_ROOT" && CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" go build -trimpath -o "$OUT/oci-node/fwd" ./test/e2e/clients/fwd)
  # the forwarder of an earlier run is replaced (its pid is in a file; the node image has no pkill)
  docker exec "$node" sh -c 'if [ -s /run/quader-fwd.pid ]; then kill "$(cat /run/quader-fwd.pid)" 2>/dev/null || true; fi; rm -f /usr/local/bin/quader-fwd'
  docker cp "$OUT/oci-node/fwd" "$node:/usr/local/bin/quader-fwd" >/dev/null
  docker exec -d "$node" sh -c "echo \$\$ >/run/quader-fwd.pid; exec /usr/local/bin/quader-fwd -listen 127.0.0.1:$EDGE_PORT -to $node_ip:30443 >/var/log/quader-fwd.log 2>&1"
  # the Bastion's host is the forwarder too: the edge routes it by its name (SNI and Host) to the Bastion's Ingress
  docker exec "$node" sh -c "grep -q ' $OCI_BASTION_HOST\$' /etc/hosts || echo '127.0.0.1 $OCI_BASTION_HOST' >>/etc/hosts"
  for host in "localhost:$EDGE_PORT" "$OCI_BASTION_HOST:$EDGE_PORT"; do
    docker exec "$node" mkdir -p "/etc/containerd/certs.d/$host"
    docker cp "$CA_FILE" "$node:/etc/containerd/certs.d/$host/ca.crt" >/dev/null
    printf 'server = "https://%s"\n\n[host."https://%s"]\n  capabilities = ["pull", "resolve"]\n  ca = "/etc/containerd/certs.d/%s/ca.crt"\n' "$host" "$host" "$host" \
      | docker exec -i "$node" sh -c "cat >'/etc/containerd/certs.d/$host/hosts.toml'"
  done
}

# oci_tools_node copies the pinned binaries of cosign (test/e2e/ociclients/Dockerfile.cosign) and Model Runner (Dockerfile.dmr) to
# /opt/quader-e2e-oci-tools on the control-plane node, where the Docker container of each client pod finds them (a hostPath;
# entrypoint-docker.sh links them as cosign and dmr). Only the set `oci` calls it (OCI_TOOLS=1): its two cosign cases (signatures.md
# R-SIG-052, R-SIG-064) and its Model Runner case (formats/oci.md R-OCI-052) run the real clients; the other OCI sets load nothing of them.
oci_tools_node() {
  local node="${CLUSTER}-control-plane" image bin id
  docker exec "$node" mkdir -p /opt/quader-e2e-oci-tools
  for image in "$OCI_COSIGN_IMAGE:cosign" "$OCI_DMR_IMAGE:dmr"; do
    bin="${image##*:}" image="${image%:*}"
    id="$(docker create "$image" "/$bin")" || die "docker create of $image failed"
    docker cp "$id:/$bin" - | docker cp - "$node:/opt/quader-e2e-oci-tools/" || { docker rm "$id" >/dev/null; die "copying $bin to $node failed"; }
    docker rm "$id" >/dev/null
  done
}

# oci_render_pod <name> prints the manifest of one client pod with the variables of deploy/dev/oci-clients.yaml replaced.
oci_render_pod() {
  sed -e "s|\${POD}|$1|g" -e "s|\${DOCKER_IMAGE}|$OCI_DOCKER_IMAGE|g" -e "s|\${PODMAN_IMAGE}|$OCI_PODMAN_IMAGE|g" -e "s|\${EDGE_PORT}|$EDGE_PORT|g" \
    -e "s|\${TARGET}|$OCI_TARGET|g" -e "s|\${REGISTRY_HOSTS}|localhost:$EDGE_PORT oci-mirror.quader.localhost:$EDGE_PORT $OCI_BASTION_HOST:$EDGE_PORT oci-models.quader.localhost:$EDGE_PORT|g" \
    -e "s|\${BASTION_HOST}|$OCI_BASTION_HOST|g" -e "s|\${ENGINE_MIRROR}|https://oci-mirror.quader.localhost:$EDGE_PORT|g" "$DEV_DIR/oci-clients.yaml"
}

oci_clients_up() {
  if [ "${QUADER_E2E_REUSE_CLIENTS:-0}" = 1 ] && [ "$(oci_kc get pods -l "$OCI_CLIENTS_LABEL" --field-selector=status.phase=Running -o name 2>/dev/null | wc -l | tr -d ' ')" = "$OCI_CLIENTS_COUNT" ]; then
    log "reusing the $OCI_CLIENTS_COUNT OCI client pod(s) (QUADER_E2E_REUSE_CLIENTS=1)"
    if [ "${OCI_TOOLS:-0}" = 1 ]; then oci_tools_node; fi
    oci_node_setup
    return 0
  fi
  local i image
  OCI_TARGET="${QUADER_E2E_OCI_CLIENTS_TARGET:-haproxy-ingress.ingress-controller.svc.cluster.local:443}"
  [ -n "${CA_FILE:-}" ] && [ -s "$CA_FILE" ] || die "the client pods verify the edge against the dev CA, which is missing (QUADER_DEV_CA_FILE, QUADER_DEV_SCHEME=https; run make dev-up)"
  if [ "${QUADER_E2E_CLIENTS_IMAGE_BUILD:-1}" != 0 ]; then
    "$REPO_ROOT/test/e2e/ociclients/build.sh" "$OCI_DOCKER_IMAGE" "$OCI_PODMAN_IMAGE" "$OCI_COSIGN_IMAGE" "$OCI_DMR_IMAGE" >"$OUT/oci-clients-image.log" 2>&1 || { tail -20 "$OUT/oci-clients-image.log" >&2; die "OCI clients image build failed"; }
  else
    require_images QUADER_E2E_CLIENTS_IMAGE_BUILD "$OCI_DOCKER_IMAGE" "$OCI_PODMAN_IMAGE" "$OCI_COSIGN_IMAGE" "$OCI_DMR_IMAGE"
  fi
  if [ "${OCI_TOOLS:-0}" = 1 ]; then oci_tools_node; fi
  # the pods run on the control-plane node only (nodeSelector in the manifest): one copy of the images, not one per node
  for image in "$OCI_DOCKER_IMAGE" "$OCI_PODMAN_IMAGE"; do
    kind load docker-image "$image" --name "$CLUSTER" --nodes "${CLUSTER}-control-plane" >>"$OUT/oci-clients-load.log" 2>&1 || { tail -20 "$OUT/oci-clients-load.log" >&2; die "kind load of $image failed"; }
  done
  oci_clients_down
  # the first apply of the file creates the namespace (with the pod, which waits for the ConfigMap); the ConfigMap follows at once
  oci_render_pod "${OCI_CLIENTS_PREFIX}0" | k apply -f - >/dev/null
  oci_kc create configmap quader-e2e-oci-ca --from-file=ca.crt="$CA_FILE" >/dev/null
  log "starting $OCI_CLIENTS_COUNT OCI client pod(s) forwarding localhost:$EDGE_PORT to $OCI_TARGET"
  i=1
  while [ "$i" -lt "$OCI_CLIENTS_COUNT" ]; do
    oci_render_pod "${OCI_CLIENTS_PREFIX}${i}" | k apply -f - >/dev/null
    i=$((i + 1))
  done
  oci_kc wait --for=condition=Ready pod -l "$OCI_CLIENTS_LABEL" --timeout=300s >/dev/null || { oci_kc describe pod -l "$OCI_CLIENTS_LABEL" >&2; die "the OCI client pods did not become ready"; }
  oci_node_setup
}

if [ "${OCI_CLIENTS:-}" = down ]; then oci_clients_down; log "OCI client pods removed"; exit 0; fi
if [ "${OCI_CLIENTS:-}" = 1 ]; then
  oci_clients_up
  export QUADER_E2E_OCI_CLIENTS_POD_PREFIX="$OCI_CLIENTS_PREFIX" QUADER_E2E_OCI_CLIENTS_PODS="$OCI_CLIENTS_COUNT" QUADER_E2E_OCI_CLIENTS_NAMESPACE="$OCI_CLIENTS_NS" QUADER_E2E_OCI_NODE="${CLUSTER}-control-plane"
fi
# <<< T16 oci-clients

# ── the client pods of a format with one image per release ──────────────────
# named_clients_up <client> <title> <name...> starts one client pod per name for the set of a format whose clients are one image per release
# (deb's apt, ansible's, terraform's, huggingface's, ollama's, pypi's, apk's, conda's, cargo's, composer's, rubygems', pub's, conan's, cran's,
# vsx's, hex's): the namespace quader-e2e-<client> of deploy/dev/<client>-clients.yaml (it creates the namespace with the first pod, which
# waits for the ConfigMap quader-e2e-<client>-ca of the dev CA), the pods quader-e2e-<client>-<name> of the images quader-e2e-<client>clients-<name>
# built by test/e2e/<client>clients/build.sh, forwarding to QUADER_E2E_<CLIENT>_CLIENTS_TARGET; QUADER_E2E_REUSE_CLIENTS=1 keeps pods that run.
# The tests read QUADER_E2E_<CLIENT>_CLIENTS_POD_PREFIX and QUADER_E2E_<CLIENT>_CLIENTS_NAMESPACE. named_clients_down <client> deletes the namespace.
named_clients_down() {
  if k get namespace "quader-e2e-$1" >/dev/null 2>&1; then
    k delete namespace "quader-e2e-$1" --ignore-not-found --wait=true >/dev/null
  fi
}

named_clients_up() {
  local client="$1" title="$2" upper ns label images target name first count
  shift 2
  upper="$(printf '%s' "$client" | tr '[:lower:]' '[:upper:]')"
  ns="quader-e2e-$client" label="app.kubernetes.io/component=e2e-$client-client" images="quader-e2e-${client}clients-"
  first="$1" count="$#"
  if [ "${QUADER_E2E_REUSE_CLIENTS:-0}" = 1 ] && [ "$(kubectl --context "$CTX" -n "$ns" get pods -l "$label" --field-selector=status.phase=Running -o name 2>/dev/null | wc -l | tr -d ' ')" = "$count" ]; then
    log "reusing the $count $title client pods (QUADER_E2E_REUSE_CLIENTS=1)"
    return 0
  fi
  target="QUADER_E2E_${upper}_CLIENTS_TARGET"
  target="${!target:-haproxy-ingress.ingress-controller.svc.cluster.local:443}"
  [ -n "${CA_FILE:-}" ] && [ -s "$CA_FILE" ] || die "the client pods verify the edge against the dev CA, which is missing (QUADER_DEV_CA_FILE, QUADER_DEV_SCHEME=https; run make dev-up)"
  if [ "${QUADER_E2E_CLIENTS_IMAGE_BUILD:-1}" != 0 ]; then
    "$REPO_ROOT/test/e2e/${client}clients/build.sh" "$images" >"$OUT/$client-clients-image.log" 2>&1 || { tail -20 "$OUT/$client-clients-image.log" >&2; die "$title clients image build failed"; }
  else
    # shellcheck disable=SC2046 # one word per image
    require_images QUADER_E2E_CLIENTS_IMAGE_BUILD $(for name in "$@"; do printf '%s ' "${images}${name}:$DEV_TAG"; done)
  fi
  # the pods run on the control-plane node only (nodeSelector in the manifest): one copy of each image, not one per node
  for name in "$@"; do
    kind load docker-image "${images}${name}:$DEV_TAG" --name "$CLUSTER" --nodes "${CLUSTER}-control-plane" >>"$OUT/$client-clients-load.log" 2>&1 || { tail -20 "$OUT/$client-clients-load.log" >&2; die "kind load of the $name client image failed"; }
  done
  named_clients_down "$client"
  # the first apply of the file creates the namespace (with the pod, which waits for the ConfigMap); the ConfigMap follows at once. The
  # namespace's ServiceAccount default comes a moment after the namespace, and a pod applied before it is refused (seen on a loaded
  # machine), so a refused first apply waits for the account and applies again.
  if ! named_clients_pod "$client" "$first" "$target" | k apply -f - >/dev/null 2>"$OUT/$client-clients-apply.log"; then
    kubectl --context "$CTX" -n "$ns" wait --for=create serviceaccount/default --timeout=60s >/dev/null ||
      { cat "$OUT/$client-clients-apply.log" >&2; die "the namespace $ns got no ServiceAccount default"; }
    named_clients_pod "$client" "$first" "$target" | k apply -f - >/dev/null
  fi
  kubectl --context "$CTX" -n "$ns" create configmap "quader-e2e-$client-ca" --from-file=ca.crt="$CA_FILE" >/dev/null
  log "starting $count $title client pod(s), target $target"
  for name in "$@"; do
    [ "$name" = "$first" ] || named_clients_pod "$client" "$name" "$target" | k apply -f - >/dev/null
  done
  kubectl --context "$CTX" -n "$ns" wait --for=condition=Ready pod -l "$label" --timeout=300s >/dev/null || { kubectl --context "$CTX" -n "$ns" describe pod -l "$label" >&2; die "the $title client pods did not become ready"; }
}

# named_clients_pod <client> <name> <target> prints the manifest of one client pod with the variables of deploy/dev/<client>-clients.yaml replaced.
named_clients_pod() {
  sed -e "s|\${POD}|quader-e2e-$1-$2|g" -e "s|\${IMAGE}|quader-e2e-${1}clients-$2:$DEV_TAG|g" -e "s|\${EDGE_PORT}|$EDGE_PORT|g" \
    -e "s|\${TARGET}|$3|g" "$DEV_DIR/$1-clients.yaml"
}

# >>> T17 apt-clients
# The client pods of the Debian acceptance tests (R-DEB-035, Q-DEB-27, docs/developer/e2e.md#the-apt-clients): one pod per image, each a real APT with
# the verifier of its release, in the namespace quader-e2e-apt (Pod Security level baseline, deploy/dev/apt-clients.yaml). Each pod's forwarder listens on
# 127.0.0.1:<edge port> and relays to the in-cluster edge, so `https://localhost:<edge port>/api/deb/...` is the repository URL of the setup snippets
# and the certificate is verified for `localhost`; the dev CA is mounted from a ConfigMap, never baked into the images. The tests run the clients
# through `kubectl -n quader-e2e-apt exec <pod> -- ...`.
if [ "${APT_CLIENTS:-}" = down ]; then named_clients_down apt; log "APT client pods removed"; exit 0; fi
if [ "${APT_CLIENTS:-}" = 1 ]; then
  named_clients_up apt APT debian13 debian12 ubuntu2404 ubuntu2204
  export QUADER_E2E_APT_CLIENTS_POD_PREFIX="quader-e2e-apt-" QUADER_E2E_APT_CLIENTS_NAMESPACE="quader-e2e-apt"
fi
# <<< T17 apt-clients

# >>> F0 ansible
# ── the counting Galaxy test upstream ────────────────────────────────────────
# QUADER_E2E_ANSIBLESTUB=1 builds the image of test/ansiblestub (make ansible-stub-image), loads it into kind and (re)starts the stub of
# deploy/dev/ansiblestub.yaml: Service ansiblestub.<ns>.svc on 443 and the four host names of its role and realm hosts, TLS from the dev CA, control
# token in Secret quader-ansiblestub (docs/developer/ansible-remote.md). The tests read QUADER_E2E_ANSIBLESTUB_HOST (the upstream URL of a remote
# repository is https://$QUADER_E2E_ANSIBLESTUB_HOST/api/). quader trusts the dev CA for upstreams through proxy.outbound.tls.ca_files
# (values-dev.yaml). Nothing here runs without the switch.
if [ "${QUADER_E2E_ANSIBLESTUB:-0}" = "1" ]; then
  stub_up ansiblestub "Galaxy test upstream"
  export QUADER_E2E_ANSIBLESTUB_HOST="ansiblestub.$NS.svc"
fi

# ── the Ansible client pods ──────────────────────────────────────────────────
# The client pods of the Ansible acceptance tests (R-ANS-032, docs/developer/e2e.md#the-ansible-clients): one pod per image, each a real ansible-galaxy,
# in the namespace quader-e2e-ansible (Pod Security level baseline, deploy/dev/ansible-clients.yaml). Each pod's forwarder listens on
# 127.0.0.1:<edge port> and relays to the in-cluster edge, so `https://localhost:<edge port>/api/ansible/...` is the repository URL of the setup
# snippets and the certificate is verified for `localhost`; the dev CA is mounted from a ConfigMap, never baked into the images. The tests run the
# clients through `kubectl -n quader-e2e-ansible exec <pod> -- ...`.
if [ "${ANSIBLE_CLIENTS:-}" = down ]; then named_clients_down ansible; log "Ansible client pods removed"; exit 0; fi
if [ "${ANSIBLE_CLIENTS:-}" = 1 ]; then
  named_clients_up ansible Ansible core217 core221
  export QUADER_E2E_ANSIBLE_CLIENTS_POD_PREFIX="quader-e2e-ansible-" QUADER_E2E_ANSIBLE_CLIENTS_NAMESPACE="quader-e2e-ansible"
fi
# <<< F0 ansible

# >>> TF-6 terraform-stub
# ── the counting Terraform registry test upstream ────────────────────────────
# QUADER_E2E_TERRAFORMSTUB=1 builds the image of test/terraformstub (make terraform-stub-image), loads it into kind and (re)starts the stub of
# deploy/dev/terraformstub.yaml: Service terraformstub.<ns>.svc on 443 and the Service terraformstub-releases.<ns>.svc of its release host,
# TLS from the dev CA, control token in Secret quader-terraformstub. Its modules' locations name github.com, as registry.terraform.io's do, so
# that quader translates them (R-TF-017, Q-TF-12) and fetches the archive from codeload.github.com: the cluster's DNS answers that name with
# the stub's Service address while the cluster lives (a hosts block of CoreDNS, written again by every run), so only this kind cluster's pods
# reach the stub under it. The tests read QUADER_E2E_TERRAFORMSTUB_HOST (the upstream URL of a remote repository is
# https://$QUADER_E2E_TERRAFORMSTUB_HOST/) and QUADER_E2E_TERRAFORMSTUB_RELEASE_HOST (the extra host of the zips). quader trusts the dev CA
# for upstreams through proxy.outbound.tls.ca_files (values-dev.yaml). Nothing here runs without the switch.
if [ "${QUADER_E2E_TERRAFORMSTUB:-0}" = "1" ]; then
  stub_up terraformstub "Terraform registry test upstream"
  tf_ip="$(kn get service terraformstub -o jsonpath='{.spec.clusterIP}')"
  [ -n "$tf_ip" ] || die "the Service terraformstub has no cluster address"
  corefile="$(k -n kube-system get configmap coredns -o jsonpath='{.data.Corefile}' | sed '/# >>> quader-e2e codeload/,/# <<< quader-e2e codeload/d' |
    awk -v ip="$tf_ip" '{print} /^\.:53 \{/ && !done {print "    # >>> quader-e2e codeload"; print "    hosts {"; print "      " ip " codeload.github.com"; print "      fallthrough"; print "    }"; print "    # <<< quader-e2e codeload"; done=1}')"
  case "$corefile" in *"$tf_ip codeload.github.com"*) ;; *) die "the Corefile of CoreDNS has no server block .:53 to add codeload.github.com to" ;; esac
  k -n kube-system patch configmap coredns --type merge -p "$(jq -n --arg c "$corefile" '{data: {Corefile: $c}}')" >/dev/null
  k -n kube-system rollout restart deployment/coredns >/dev/null
  k -n kube-system rollout status deployment/coredns --timeout=2m >/dev/null || die "CoreDNS did not come back after the codeload.github.com entry"
  log "codeload.github.com answers $tf_ip (the Terraform test upstream) in the cluster's DNS"
  export QUADER_E2E_TERRAFORMSTUB_HOST="terraformstub.$NS.svc" QUADER_E2E_TERRAFORMSTUB_RELEASE_HOST="terraformstub-releases.$NS.svc"
fi
# <<< TF-6 terraform-stub

# >>> TF-5 terraform
# ── the Terraform client pods ────────────────────────────────────────────────
# The client pods of the Terraform acceptance tests (formats/terraform.md R-TF-014, docs/developer/e2e.md#the-terraform-clients): one pod per
# image, each a real terraform or tofu, in the namespace quader-e2e-terraform (Pod Security level baseline, deploy/dev/terraform-clients.yaml).
# Each pod's forwarders listen on 127.0.0.1:443, where hostAliases put the bound hosts tf-registry.quader.localhost and tf-limits.quader.localhost,
# and on 127.0.0.1:<edge port>, and relay to the in-cluster edge, so the module addresses and the token variable of the setup snippets work unchanged; the dev CA is mounted
# from a ConfigMap, never baked into the images. The tests run the clients through `kubectl -n quader-e2e-terraform exec <pod> -- ...`.
if [ "${TERRAFORM_CLIENTS:-}" = down ]; then named_clients_down terraform; log "Terraform client pods removed"; exit 0; fi
if [ "${TERRAFORM_CLIENTS:-}" = 1 ]; then
  named_clients_up terraform Terraform terraform15 terraform tofu
  export QUADER_E2E_TERRAFORM_CLIENTS_POD_PREFIX="quader-e2e-terraform-" QUADER_E2E_TERRAFORM_CLIENTS_NAMESPACE="quader-e2e-terraform"
fi
# <<< TF-5 terraform

# >>> HF-5 huggingface
# ── the counting Hugging Face Hub test upstream ──────────────────────────────
# QUADER_E2E_HFSTUB=1 builds the image of test/hfstub (make hf-stub-image), loads it into kind and (re)starts the stub of deploy/dev/hfstub.yaml:
# Service hfstub.<ns>.svc (the Hub) and Service hfstub-cdn.<ns>.svc (the CDN its LFS files redirect to) on 443 in front of one pod, TLS from the
# dev CA, control token in Secret quader-hfstub. The tests read QUADER_E2E_HFSTUB_HOST (the upstream URL of a remote repository is
# https://$QUADER_E2E_HFSTUB_HOST/) and QUADER_E2E_HFSTUB_CDN_HOST. quader trusts the dev CA for upstreams through proxy.outbound.tls.ca_files
# (values-dev.yaml). Nothing here runs without the switch.
if [ "${QUADER_E2E_HFSTUB:-0}" = "1" ]; then
  stub_up hfstub "Hugging Face Hub test upstream"
  export QUADER_E2E_HFSTUB_HOST="hfstub.$NS.svc" QUADER_E2E_HFSTUB_CDN_HOST="hfstub-cdn.$NS.svc"
fi

# ── the Hugging Face client pods ─────────────────────────────────────────────
# The client pods of the Hugging Face acceptance tests (formats/huggingface.md R-HF-017, docs/developer/e2e.md#the-hugging-face-clients): one pod
# per image, hf of huggingface_hub with hf_xet and llama.cpp's llama-cli, in the namespace quader-e2e-huggingface (Pod Security level baseline,
# deploy/dev/huggingface-clients.yaml). Each pod's forwarder listens on 127.0.0.1:<edge port> and relays to the in-cluster edge, so
# `https://localhost:<edge port>/api/huggingface/...` is the endpoint of the setup snippets and the certificate is verified for `localhost`; the
# dev CA is mounted from a ConfigMap, never baked into the images. The tests run the clients through `kubectl -n quader-e2e-huggingface exec
# <pod> -- ...`.
if [ "${HUGGINGFACE_CLIENTS:-}" = down ]; then named_clients_down huggingface; log "Hugging Face client pods removed"; exit 0; fi
if [ "${HUGGINGFACE_CLIENTS:-}" = 1 ]; then
  named_clients_up huggingface "Hugging Face" hf llamacpp
  export QUADER_E2E_HUGGINGFACE_CLIENTS_POD_PREFIX="quader-e2e-huggingface-" QUADER_E2E_HUGGINGFACE_CLIENTS_NAMESPACE="quader-e2e-huggingface"
fi
# <<< HF-5 huggingface

# >>> OL-6 ollama
# ── the counting Ollama test upstream and its CONNECT proxy ─────────────────
# QUADER_E2E_OLLAMASTUB=1 builds the image of test/ollamastub (make ollama-stub-image), loads it into kind and (re)starts the stub of
# deploy/dev/ollamastub.yaml: Service ollamastub.<ns>.svc (the registry) and Service ollamastub-r2.<ns>.svc (the object store its blobs redirect
# to) on 443, and Service ollamastub-proxy.<ns>.svc:3128 (the CONNECT proxy, which dials the in-cluster edge for every tunnel), in front of one pod,
# TLS from the dev CA, control token in Secret quader-ollamastub. The tests read QUADER_E2E_OLLAMASTUB_HOST (the upstream URL of a remote
# repository is https://$QUADER_E2E_OLLAMASTUB_HOST/). quader trusts the dev CA for upstreams through proxy.outbound.tls.ca_files
# (values-dev.yaml). Nothing here runs without the switch.
if [ "${QUADER_E2E_OLLAMASTUB:-0}" = "1" ]; then
  stub_up ollamastub "Ollama test upstream"
  export QUADER_E2E_OLLAMASTUB_HOST="ollamastub.$NS.svc"
fi

# ── the Ollama client pod ────────────────────────────────────────────────────
# The client pod of the Ollama acceptance tests (formats/ollama.md R-OLL-021, docs/developer/e2e.md#the-ollama-client): `ollama serve` of the
# pinned release in the namespace quader-e2e-ollama (deploy/dev/ollama-clients.yaml), whose requests to the bound hosts go through the CONNECT
# proxy that QUADER_E2E_OLLAMA_CLIENTS_TARGET names (default the test upstream's, above); the dev CA is mounted from a ConfigMap, never baked
# into the image. The tests run the CLI through `kubectl -n quader-e2e-ollama exec <pod> -- ollama ...`.
if [ "${OLLAMA_CLIENTS:-}" = down ]; then named_clients_down ollama; log "Ollama client pod removed"; exit 0; fi
if [ "${OLLAMA_CLIENTS:-}" = 1 ]; then
  export QUADER_E2E_OLLAMA_CLIENTS_TARGET="${QUADER_E2E_OLLAMA_CLIENTS_TARGET:-ollamastub-proxy.$NS.svc.cluster.local:3128}"
  named_clients_up ollama Ollama ollama
  export QUADER_E2E_OLLAMA_CLIENTS_POD_PREFIX="quader-e2e-ollama-" QUADER_E2E_OLLAMA_CLIENTS_NAMESPACE="quader-e2e-ollama"
fi
# <<< OL-6 ollama

# >>> PY-9 pypi
# ── the counting Python package index test upstream ─────────────────────────
# QUADER_E2E_PYPISTUB=1 builds the image of test/pypistub (make pypi-stub-image), loads it into kind and (re)starts the stub of
# deploy/dev/pypistub.yaml: Service pypistub.<ns>.svc (the index) and Service pypistub-files.<ns>.svc (the host its pages name the files on)
# on 443 in front of one pod, TLS from the dev CA, control token in Secret quader-pypistub. The tests read QUADER_E2E_PYPISTUB_HOST (the
# upstream URL of a remote repository is https://$QUADER_E2E_PYPISTUB_HOST/simple/) and QUADER_E2E_PYPISTUB_FILES_HOST (the remote's extra
# host). quader trusts the dev CA for upstreams through proxy.outbound.tls.ca_files (values-dev.yaml). Nothing here runs without the switch.
if [ "${QUADER_E2E_PYPISTUB:-0}" = "1" ]; then
  stub_up pypistub "Python package index test upstream"
  export QUADER_E2E_PYPISTUB_HOST="pypistub.$NS.svc" QUADER_E2E_PYPISTUB_FILES_HOST="pypistub-files.$NS.svc"
fi

# ── the PyPI client pod ──────────────────────────────────────────────────────
# The client pod of the PyPI acceptance tests (formats/pypi.md R-PYPI-019, docs/developer/e2e.md#the-pypi-clients): pip, uv, Poetry and Twine
# of their pinned releases in the namespace quader-e2e-pypi (Pod Security level baseline, deploy/dev/pypi-clients.yaml). Its forwarder listens
# on 127.0.0.1:<edge port> and relays to the in-cluster edge, so `https://localhost:<edge port>/api/pypi/...` is the repository URL of the
# setup snippets and the certificate is verified for `localhost`; the dev CA is mounted from a ConfigMap, never baked into the image. The tests
# run the clients through `kubectl -n quader-e2e-pypi exec <pod> -- ...`.
if [ "${PYPI_CLIENTS:-}" = down ]; then named_clients_down pypi; log "PyPI client pod removed"; exit 0; fi
if [ "${PYPI_CLIENTS:-}" = 1 ]; then
  named_clients_up pypi PyPI python
  export QUADER_E2E_PYPI_CLIENTS_POD_PREFIX="quader-e2e-pypi-" QUADER_E2E_PYPI_CLIENTS_NAMESPACE="quader-e2e-pypi"
fi
# <<< PY-9 pypi

# >>> HELM-9 helm
# ── the counting Helm chart repository test upstream and the push plugin ────
# QUADER_E2E_HELMSTUB=1 builds the image of test/helmstub (make helm-stub-image), loads it into kind and (re)starts the stub of
# deploy/dev/helmstub.yaml: Service helmstub.<ns>.svc (the index) and Service helmstub-cdn.<ns>.svc (the host its index names an archive on)
# on 443 in front of one pod, TLS from the dev CA, control token in Secret quader-helmstub. The tests read QUADER_E2E_HELMSTUB_HOST (the
# upstream URL of a remote repository is https://$QUADER_E2E_HELMSTUB_HOST/charts/) and QUADER_E2E_HELMSTUB_CDN_HOST (the remote's extra
# host). helm runs on the host, as the leg installs it (HELM_VERSION); `make helm-push` fetches the push plugin at its pin
# (HELM_PUSH_VERSION) into .bin, and the tests run helm with HELM_PLUGINS=$QUADER_E2E_HELM_PLUGINS. Nothing here runs without the switch.
if [ "${QUADER_E2E_HELMSTUB:-0}" = "1" ]; then
  stub_up helmstub "Helm chart repository test upstream"
  export QUADER_E2E_HELMSTUB_HOST="helmstub.$NS.svc" QUADER_E2E_HELMSTUB_CDN_HOST="helmstub-cdn.$NS.svc"
  log "fetching the Helm push plugin $HELM_PUSH_VERSION"
  (cd "$REPO_ROOT" && make --no-print-directory helm-push) >"$OUT/helm-push.log" 2>&1 || { tail -20 "$OUT/helm-push.log" >&2; die "the Helm push plugin could not be fetched"; }
  export QUADER_E2E_HELM_PLUGINS="$REPO_ROOT/.bin/helm-push-$HELM_PUSH_VERSION"
fi
# <<< HELM-9 helm

# >>> GO-10 go
# ── the counting Go module proxy test upstream ──────────────────────────────
# QUADER_E2E_GOSTUB=1 builds the image of test/gostub (make go-stub-image), loads it into kind and (re)starts the stub of
# deploy/dev/gostub.yaml: Service gostub.<ns>.svc (the module proxy) and Service gostub-sum.<ns>.svc (its checksum database) on 443 in front
# of one pod, TLS from the dev CA, control token in Secret quader-gostub. The tests read QUADER_E2E_GOSTUB_HOST (the upstream URL of a remote
# repository is https://$QUADER_E2E_GOSTUB_HOST/) and QUADER_E2E_GOSTUB_SUM_HOST (the remote's database and extra host). The go command is
# the one of go.mod on the host. Nothing here runs without the switch.
if [ "${QUADER_E2E_GOSTUB:-0}" = "1" ]; then
  stub_up gostub "Go module proxy test upstream"
  export QUADER_E2E_GOSTUB_HOST="gostub.$NS.svc" QUADER_E2E_GOSTUB_SUM_HOST="gostub-sum.$NS.svc"
fi
# <<< GO-10 go

# >>> MVN-11 maven
# ── the counting Maven repository test upstream ─────────────────────────────
# QUADER_E2E_MAVENSTUB=1 builds the image of test/mavenstub (make maven-stub-image), loads it into kind and (re)starts the stub of
# deploy/dev/mavenstub.yaml: Service mavenstub.<ns>.svc on 443 in front of one pod, TLS from the dev CA, control token in Secret
# quader-mavenstub. The tests read QUADER_E2E_MAVENSTUB_HOST (the upstream URL of a remote repository is https://$QUADER_E2E_MAVENSTUB_HOST/).
# Nothing here runs without the switch.
if [ "${QUADER_E2E_MAVENSTUB:-0}" = "1" ]; then
  stub_up mavenstub "Maven repository test upstream"
  export QUADER_E2E_MAVENSTUB_HOST="mavenstub.$NS.svc"
fi

# ── the Maven client pod ─────────────────────────────────────────────────────
# The client pod of the Maven acceptance tests (formats/maven.md R-MVN-019, R-MVN-031, docs/developer/e2e.md#the-maven-client): Maven,
# Gradle and sbt of their pinned releases on a JDK 21 in the namespace quader-e2e-maven (Pod Security level restricted,
# deploy/dev/maven-clients.yaml). Its forwarder listens on 127.0.0.1:<edge port> and relays to the in-cluster edge, so
# `https://localhost:<edge port>/api/maven/...` is the repository URL of the setup snippets and the certificate is verified for
# `localhost`; the dev CA is mounted from a ConfigMap and written into the pod's truststore, never baked into the image. The tests run the clients through `kubectl -n quader-e2e-maven exec <pod> -- ...`.
if [ "${MAVEN_CLIENTS:-}" = down ]; then named_clients_down maven; log "Maven client pod removed"; exit 0; fi
if [ "${MAVEN_CLIENTS:-}" = 1 ]; then
  named_clients_up maven Maven jdk21
  export QUADER_E2E_MAVEN_CLIENTS_POD_PREFIX="quader-e2e-maven-" QUADER_E2E_MAVEN_CLIENTS_NAMESPACE="quader-e2e-maven"
fi
# <<< MVN-11 maven

# >>> RPM-12 rpm
# ── the counting RPM tree test upstream ─────────────────────────────────────
# QUADER_E2E_RPMSTUB=1 builds the image of test/rpmstub (make rpm-stub-image), loads it into kind and (re)starts the stub of
# deploy/dev/rpmstub.yaml: Service rpmstub.<ns>.svc on 443 in front of one pod, TLS from the dev CA, control token in Secret quader-rpmstub.
# The tests read QUADER_E2E_RPMSTUB_HOST (the upstream URL of a remote repository is https://$QUADER_E2E_RPMSTUB_HOST/). Nothing here runs
# without the switch.
if [ "${QUADER_E2E_RPMSTUB:-0}" = "1" ]; then
  stub_up rpmstub "RPM tree test upstream"
  export QUADER_E2E_RPMSTUB_HOST="rpmstub.$NS.svc"
fi

# ── the RPM client pods ──────────────────────────────────────────────────────
# The client pods of the RPM acceptance tests (formats/rpm.md R-RPM-023, docs/developer/e2e.md#the-rpm-clients): one pod per image, each the
# official image with its client, in the namespace quader-e2e-rpm (Pod Security level baseline, deploy/dev/rpm-clients.yaml). Each pod's
# forwarder listens on 127.0.0.1:<edge port> and relays to the in-cluster edge, so `https://localhost:<edge port>/api/rpm/...` is the
# repository URL of the setup snippets and the certificate is verified for `localhost`; the dev CA is mounted from a ConfigMap and added to
# the system's trust by the entrypoint, never baked into the images. The tests run the clients through `kubectl -n quader-e2e-rpm exec`.
if [ "${RPM_CLIENTS:-}" = down ]; then named_clients_down rpm; log "RPM client pods removed"; exit 0; fi
if [ "${RPM_CLIENTS:-}" = 1 ]; then
  named_clients_up rpm RPM almalinux10 fedora leap16
  export QUADER_E2E_RPM_CLIENTS_POD_PREFIX="quader-e2e-rpm-" QUADER_E2E_RPM_CLIENTS_NAMESPACE="quader-e2e-rpm"
fi
# <<< RPM-12 rpm

# >>> APK-10 apk
# ── the counting apk tree test upstream ─────────────────────────────────────
# QUADER_E2E_APKSTUB=1 builds the image of test/apkstub (make apk-stub-image), loads it into kind and (re)starts the stub of
# deploy/dev/apkstub.yaml: Service apkstub.<ns>.svc on 443 in front of one pod, TLS from the dev CA, control token in Secret quader-apkstub.
# The tests read QUADER_E2E_APKSTUB_HOST (the upstream URL of a remote repository is https://$QUADER_E2E_APKSTUB_HOST/). Nothing here runs
# without the switch.
if [ "${QUADER_E2E_APKSTUB:-0}" = "1" ]; then
  stub_up apkstub "apk tree test upstream"
  export QUADER_E2E_APKSTUB_HOST="apkstub.$NS.svc"
fi

# ── the apk client pods ──────────────────────────────────────────────────────
# The client pods of the apk acceptance tests (formats/alpine.md R-APK-020, docs/developer/e2e.md#the-apk-tests): the official images of
# Alpine 3.25, Alpine 3.22 and OpenWrt 25.12 at their pinned digests with the forwarder, in the namespace quader-e2e-apk (Pod Security level
# baseline, deploy/dev/apk-clients.yaml). Each pod's forwarder listens on 127.0.0.1:<edge port> and relays to the in-cluster edge, so
# `https://localhost:<edge port>/api/apk/...` is the repository URL of the setup snippets and the certificate is verified for `localhost`;
# the dev CA is mounted from a ConfigMap and appended to the image's bundle at start, never baked into the images. The tests run the
# clients through `kubectl -n quader-e2e-apk exec <pod> -- ...`.
if [ "${APK_CLIENTS:-}" = down ]; then named_clients_down apk; log "apk client pods removed"; exit 0; fi
if [ "${APK_CLIENTS:-}" = 1 ]; then
  named_clients_up apk apk alpine325 alpine322 openwrt2512
  export QUADER_E2E_APK_CLIENTS_POD_PREFIX="quader-e2e-apk-" QUADER_E2E_APK_CLIENTS_NAMESPACE="quader-e2e-apk"
fi
# <<< APK-10 apk

# >>> CONDA-13 conda
# ── the counting conda channel test upstream ────────────────────────────────
# QUADER_E2E_CONDASTUB=1 builds the image of test/condastub (make conda-stub-image), loads it into kind and (re)starts the stub of
# deploy/dev/condastub.yaml: Service condastub.<ns>.svc on 443 in front of one pod, TLS from the dev CA, the channel `e2e` with the
# package stub-dep in two versions (test/condastub/e2e.go); it has no control API. The tests read QUADER_E2E_CONDASTUB_HOST (the
# upstream URL of a remote repository is https://$QUADER_E2E_CONDASTUB_HOST/e2e/). Nothing here runs without the switch.
if [ "${QUADER_E2E_CONDASTUB:-0}" = "1" ]; then
  stub_up condastub "conda channel test upstream"
  export QUADER_E2E_CONDASTUB_HOST="condastub.$NS.svc"
fi

# ── the conda client pod ─────────────────────────────────────────────────────
# The client pod of the conda acceptance tests (formats/conda.md R-CONDA-025, docs/developer/e2e.md#the-conda-tests): Miniforge at its
# pinned digest with conda and mamba, pixi's pinned binary and the forwarder, in the namespace quader-e2e-conda (Pod Security level
# baseline, deploy/dev/conda-clients.yaml). The forwarder listens on localhost:<edge port> and relays to the in-cluster edge, so
# `https://localhost:<edge port>/api/conda/...` is the channel URL of the setup snippets; the dev CA is mounted from a ConfigMap and
# appended to conda's bundle and the system bundle (pixi's) at start, never baked into the image. The tests run the clients through
# `kubectl -n quader-e2e-conda exec <pod> -- ...`.
if [ "${CONDA_CLIENTS:-}" = down ]; then named_clients_down conda; log "conda client pod removed"; exit 0; fi
if [ "${CONDA_CLIENTS:-}" = 1 ]; then
  named_clients_up conda conda miniforge
  export QUADER_E2E_CONDA_CLIENTS_POD_PREFIX="quader-e2e-conda-" QUADER_E2E_CONDA_CLIENTS_NAMESPACE="quader-e2e-conda"
fi
# <<< CONDA-13 conda

# >>> CARGO-10 cargo
# ── the counting Cargo registry test upstream ────────────────────────────────
# QUADER_E2E_CARGOSTUB=1 builds the image of test/cargostub (make cargo-stub-image), loads it into kind and (re)starts the stub of
# deploy/dev/cargostub.yaml: the Services cargostub, cargostub-static and cargostub-api of <ns>.svc on 443 in front of one pod, TLS from the
# dev CA. The tests read QUADER_E2E_CARGOSTUB_HOST (the upstream URL of a remote repository is https://$QUADER_E2E_CARGOSTUB_HOST/crates/,
# its files' host cargostub-static.<ns>.svc). Nothing here runs without the switch.
if [ "${QUADER_E2E_CARGOSTUB:-0}" = "1" ]; then
  stub_up cargostub "Cargo registry test upstream"
  export QUADER_E2E_CARGOSTUB_HOST="cargostub.$NS.svc"
fi

# ── the Cargo client pod ─────────────────────────────────────────────────────
# The client pod of the Cargo acceptance tests (formats/cargo.md R-CARGO-021, docs/developer/e2e.md#the-cargo-tests): cargo and rustc of the
# official Rust image at its pinned digest with the forwarder, in the namespace quader-e2e-cargo (Pod Security level restricted,
# deploy/dev/cargo-clients.yaml). Its forwarder listens on 127.0.0.1:<edge port> and relays to the in-cluster edge, so
# `https://localhost:<edge port>/api/cargo/...` is the repository URL of the setup snippets and the certificate is verified for `localhost`;
# the dev CA is mounted from a ConfigMap and named in CARGO_HTTP_CAINFO, never baked into the image. The tests run Cargo through
# `kubectl -n quader-e2e-cargo exec <pod> -- ...`.
if [ "${CARGO_CLIENTS:-}" = down ]; then named_clients_down cargo; log "Cargo client pod removed"; exit 0; fi
if [ "${CARGO_CLIENTS:-}" = 1 ]; then
  named_clients_up cargo Cargo rust
  export QUADER_E2E_CARGO_CLIENTS_POD_PREFIX="quader-e2e-cargo-" QUADER_E2E_CARGO_CLIENTS_NAMESPACE="quader-e2e-cargo"
fi
# <<< CARGO-10 cargo

# >>> COMPOSER-10 composer
# ── the counting Composer repository test upstream ───────────────────────────
# QUADER_E2E_COMPOSERSTUB=1 builds the image of test/composerstub (make composer-stub-image), loads it into kind and (re)starts the stub of
# deploy/dev/composerstub.yaml: the Services composerstub, composerstub-api and composerstub-files of <ns>.svc on 443 in front of one pod,
# TLS from the dev CA. The tests read QUADER_E2E_COMPOSERSTUB_HOST (the upstream URL of a remote repository is
# https://$QUADER_E2E_COMPOSERSTUB_HOST/packagist/, its archives' hosts composerstub-api.<ns>.svc and composerstub-files.<ns>.svc). Nothing
# here runs without the switch.
if [ "${QUADER_E2E_COMPOSERSTUB:-0}" = "1" ]; then
  stub_up composerstub "Composer repository test upstream"
  export QUADER_E2E_COMPOSERSTUB_HOST="composerstub.$NS.svc"
fi

# ── the Composer client pod ──────────────────────────────────────────────────
# The client pod of the Composer acceptance tests (formats/composer.md R-COMPOSER-023, docs/developer/e2e.md#the-composer-tests): Composer,
# PHP and curl of the official Composer image at its pinned digest with the forwarder, in the namespace quader-e2e-composer (Pod Security
# level restricted, deploy/dev/composer-clients.yaml). Its forwarder listens on 127.0.0.1:<edge port> and relays to the in-cluster edge, so
# `https://localhost:<edge port>/api/composer/...` is the repository URL of the setup snippets and the certificate is verified for
# `localhost`; the dev CA is mounted from a ConfigMap and named in COMPOSER_CAFILE and CURL_CA_BUNDLE, never baked into the image. The
# tests run Composer through `kubectl -n quader-e2e-composer exec <pod> -- ...`.
if [ "${COMPOSER_CLIENTS:-}" = down ]; then named_clients_down composer; log "Composer client pod removed"; exit 0; fi
if [ "${COMPOSER_CLIENTS:-}" = 1 ]; then
  named_clients_up composer Composer composer
  export QUADER_E2E_COMPOSER_CLIENTS_POD_PREFIX="quader-e2e-composer-" QUADER_E2E_COMPOSER_CLIENTS_NAMESPACE="quader-e2e-composer"
fi
# <<< COMPOSER-10 composer

# >>> GEMS-11 rubygems
# ── the counting RubyGems test upstream ──────────────────────────────────────
# QUADER_E2E_RUBYGEMSSTUB=1 builds the image of test/rubygemsstub (make rubygems-stub-image), loads it into kind and (re)starts the stub of
# deploy/dev/rubygemsstub.yaml: the Service rubygemsstub.<ns>.svc on 443, the compact index and the files on that one host, TLS from the dev
# CA. The tests read QUADER_E2E_RUBYGEMSSTUB_HOST (the upstream URL of a remote repository is https://$QUADER_E2E_RUBYGEMSSTUB_HOST/).
# Nothing here runs without the switch.
if [ "${QUADER_E2E_RUBYGEMSSTUB:-0}" = "1" ]; then
  stub_up rubygemsstub "RubyGems test upstream"
  export QUADER_E2E_RUBYGEMSSTUB_HOST="rubygemsstub.$NS.svc"
fi

# ── the RubyGems client pod ──────────────────────────────────────────────────
# The client pod of the RubyGems acceptance tests (formats/rubygems.md R-GEMS-022, docs/developer/e2e.md#the-rubygems-tests): gem and bundle
# of the official Ruby image at its pinned digest with the forwarder, in the namespace quader-e2e-rubygems (Pod Security level restricted,
# deploy/dev/rubygems-clients.yaml). Its forwarder listens on 127.0.0.1:<edge port> and relays to the in-cluster edge, so
# `https://localhost:<edge port>/api/rubygems/...` is the repository URL of the setup snippets and the certificate is verified for
# `localhost`; the dev CA is mounted from a ConfigMap and named in SSL_CERT_FILE, never baked into the image. The tests run gem and bundle
# through `kubectl -n quader-e2e-rubygems exec <pod> -- ...`.
if [ "${RUBYGEMS_CLIENTS:-}" = down ]; then named_clients_down rubygems; log "RubyGems client pod removed"; exit 0; fi
if [ "${RUBYGEMS_CLIENTS:-}" = 1 ]; then
  named_clients_up rubygems RubyGems ruby
  export QUADER_E2E_RUBYGEMS_CLIENTS_POD_PREFIX="quader-e2e-rubygems-" QUADER_E2E_RUBYGEMS_CLIENTS_NAMESPACE="quader-e2e-rubygems"
fi
# <<< GEMS-11 rubygems

# >>> PUB-11 pub
# ── the counting pub repository test upstream ────────────────────────────────
# QUADER_E2E_PUBSTUB=1 builds the image of test/pubstub (make pub-stub-image), loads it into kind and (re)starts the stub of
# deploy/dev/pubstub.yaml: the Service pubstub.<ns>.svc on 443, the listings and the archives on that one host, TLS from the dev CA. The
# tests read QUADER_E2E_PUBSTUB_HOST (the upstream URL of a remote repository is https://$QUADER_E2E_PUBSTUB_HOST/hosted). Nothing here
# runs without the switch.
if [ "${QUADER_E2E_PUBSTUB:-0}" = "1" ]; then
  stub_up pubstub "pub repository test upstream"
  export QUADER_E2E_PUBSTUB_HOST="pubstub.$NS.svc"
fi

# ── the pub client pod ───────────────────────────────────────────────────────
# The client pod of the pub acceptance tests (formats/pub.md R-PUB-024, docs/developer/e2e.md#the-pub-tests): dart pub of the official Dart
# image at its pinned digest with the forwarder, in the namespace quader-e2e-pub (Pod Security level restricted,
# deploy/dev/pub-clients.yaml). Its forwarder listens on 127.0.0.1:<edge port> and relays to the in-cluster edge, so
# `https://localhost:<edge port>/api/pub/...` is the repository URL of the setup snippets and the certificate is verified for `localhost`;
# the dev CA is mounted from a ConfigMap as the system's certificate bundle, never baked into the image. The tests run dart through
# `kubectl -n quader-e2e-pub exec <pod> -- ...`.
if [ "${PUB_CLIENTS:-}" = down ]; then named_clients_down pub; log "pub client pod removed"; exit 0; fi
if [ "${PUB_CLIENTS:-}" = 1 ]; then
  named_clients_up pub pub dart
  export QUADER_E2E_PUB_CLIENTS_POD_PREFIX="quader-e2e-pub-" QUADER_E2E_PUB_CLIENTS_NAMESPACE="quader-e2e-pub"
fi
# <<< PUB-11 pub

# >>> CONAN-11 conan
# ── the counting Conan remote test upstream ──────────────────────────────────
# QUADER_E2E_CONANSTUB=1 builds the image of test/conanstub (make conan-stub-image), loads it into kind and (re)starts the stub of
# deploy/dev/conanstub.yaml: the Service conanstub.<ns>.svc on 443, TLS from the dev CA. The tests read QUADER_E2E_CONANSTUB_HOST (the
# upstream URL of a remote repository is https://$QUADER_E2E_CONANSTUB_HOST/center/). Nothing here runs without the switch.
if [ "${QUADER_E2E_CONANSTUB:-0}" = "1" ]; then
  stub_up conanstub "Conan remote test upstream"
  export QUADER_E2E_CONANSTUB_HOST="conanstub.$NS.svc"
fi

# ── the Conan client pod ─────────────────────────────────────────────────────
# The client pod of the Conan acceptance tests (formats/conan.md R-CONAN-023, docs/developer/e2e.md#the-conan-tests): conan of its pin on
# the PyPI set's Python image with the forwarder, in the namespace quader-e2e-conan (Pod Security level restricted,
# deploy/dev/conan-clients.yaml). Its forwarder listens on 127.0.0.1:<edge port> and relays to the in-cluster edge, so
# `https://localhost:<edge port>/api/conan/...` is the remote's URL and the certificate is verified for `localhost`; the dev CA is mounted
# from a ConfigMap, never baked into the image. The tests run conan through `kubectl -n quader-e2e-conan exec <pod> -- ...`.
if [ "${CONAN_CLIENTS:-}" = down ]; then named_clients_down conan; log "Conan client pod removed"; exit 0; fi
if [ "${CONAN_CLIENTS:-}" = 1 ]; then
  named_clients_up conan Conan conan
  export QUADER_E2E_CONAN_CLIENTS_POD_PREFIX="quader-e2e-conan-" QUADER_E2E_CONAN_CLIENTS_NAMESPACE="quader-e2e-conan"
fi
# <<< CONAN-11 conan

# >>> CRAN-12 cran
# ── the counting CRAN-like test upstream ─────────────────────────────────────
# QUADER_E2E_CRANSTUB=1 builds the image of test/cranstub (make cran-stub-image), loads it into kind and (re)starts the stub of
# deploy/dev/cranstub.yaml: the Service cranstub.<ns>.svc on 443, TLS from the dev CA. The tests read QUADER_E2E_CRANSTUB_HOST (the
# upstream URL of a remote repository is https://$QUADER_E2E_CRANSTUB_HOST/cran/). Nothing here runs without the switch.
if [ "${QUADER_E2E_CRANSTUB:-0}" = "1" ]; then
  stub_up cranstub "CRAN-like test upstream"
  export QUADER_E2E_CRANSTUB_HOST="cranstub.$NS.svc"
fi

# ── the CRAN client pod ──────────────────────────────────────────────────────
# The client pod of the CRAN acceptance tests (formats/cran.md R-CRAN-022, docs/developer/e2e.md#the-cran-tests): R of the pinned r-base
# image with renv, remotes and pak and the forwarder, in the namespace quader-e2e-cran (Pod Security level restricted, a NetworkPolicy that
# admits DNS and the edge alone, deploy/dev/cran-clients.yaml). Its forwarder listens on 127.0.0.1:<edge port> and relays to the in-cluster
# edge, so `https://localhost:<edge port>/api/cran/...` is the repository URL and the certificate is verified for `localhost`; the dev CA is
# mounted from a ConfigMap, never baked into the image. The tests run the clients through `kubectl -n quader-e2e-cran exec <pod> -- ...`.
if [ "${CRAN_CLIENTS:-}" = down ]; then named_clients_down cran; log "CRAN client pod removed"; exit 0; fi
if [ "${CRAN_CLIENTS:-}" = 1 ]; then
  named_clients_up cran CRAN r
  export QUADER_E2E_CRAN_CLIENTS_POD_PREFIX="quader-e2e-cran-" QUADER_E2E_CRAN_CLIENTS_NAMESPACE="quader-e2e-cran"
fi
# <<< CRAN-12 cran

# >>> VSX-10 vsx
# ── the counting Open VSX test upstream ──────────────────────────────────────
# QUADER_E2E_VSXSTUB=1 builds the image of test/vsxstub (make vsx-stub-image), loads it into kind and (re)starts the stub of
# deploy/dev/vsxstub.yaml: the Service vsxstub.<ns>.svc on 443, TLS from the dev CA. The tests read QUADER_E2E_VSXSTUB_HOST (the upstream
# URL of a remote repository is https://$QUADER_E2E_VSXSTUB_HOST/e2e/). Nothing here runs without the switch.
if [ "${QUADER_E2E_VSXSTUB:-0}" = "1" ]; then
  stub_up vsxstub "Open VSX test upstream"
  export QUADER_E2E_VSXSTUB_HOST="vsxstub.$NS.svc"
fi

# ── the VS Code extension client pod ─────────────────────────────────────────
# The client pod of the VS Code extension acceptance tests (formats/vsx.md R-VSX-026, docs/developer/e2e.md#the-vs-code-extension-tests):
# code-server of its pinned release and the forwarder, in the namespace quader-e2e-vsx (Pod Security level restricted, a NetworkPolicy that
# admits DNS and the edge alone, deploy/dev/vsx-clients.yaml). Its forwarder listens on 127.0.0.1:<edge port> and relays to the in-cluster
# edge, so `https://localhost:<edge port>/api/vsx/...` is the repository URL and the certificate is verified for `localhost`; the dev CA is
# mounted from a ConfigMap, never baked into the image. The tests run the client through `kubectl -n quader-e2e-vsx exec <pod> -- ...`.
if [ "${VSX_CLIENTS:-}" = down ]; then named_clients_down vsx; log "VS Code extension client pod removed"; exit 0; fi
if [ "${VSX_CLIENTS:-}" = 1 ]; then
  named_clients_up vsx "VS Code extension" code-server
  export QUADER_E2E_VSX_CLIENTS_POD_PREFIX="quader-e2e-vsx-" QUADER_E2E_VSX_CLIENTS_NAMESPACE="quader-e2e-vsx"
fi
# <<< VSX-10 vsx

# >>> HEX-13 hex
# ── the counting Hex repository test upstream ────────────────────────────────
# QUADER_E2E_HEXSTUB=1 builds the image of test/hexstub (make hex-stub-image), loads it into kind and (re)starts the stub of
# deploy/dev/hexstub.yaml: the Service hexstub.<ns>.svc on 443, TLS from the dev CA, control token in Secret quader-hexstub. The tests read
# QUADER_E2E_HEXSTUB_HOST (the upstream URL of a remote repository is https://$QUADER_E2E_HEXSTUB_HOST/e2e/). Nothing here runs without the
# switch.
if [ "${QUADER_E2E_HEXSTUB:-0}" = "1" ]; then
  stub_up hexstub "Hex repository test upstream"
  export QUADER_E2E_HEXSTUB_HOST="hexstub.$NS.svc"
fi

# ── the Hex client pod ───────────────────────────────────────────────────────
# The client pod of the Hex acceptance tests (formats/hex.md R-HEX-021, docs/developer/e2e.md#the-hex-tests): Mix of the pinned Elixir image
# with the Hex client and rebar3 of their pins and the forwarder, in the namespace quader-e2e-hex (Pod Security level restricted, a
# NetworkPolicy that admits DNS and the edge alone, deploy/dev/hex-clients.yaml). Its forwarder listens on 127.0.0.1:<edge port> and relays to
# the in-cluster edge, so `https://localhost:<edge port>/api/hex/...` is the repository URL and the certificate is verified for `localhost`;
# the dev CA is mounted from a ConfigMap, never baked into the image. The tests run the clients through
# `kubectl -n quader-e2e-hex exec <pod> -- ...`.
if [ "${HEX_CLIENTS:-}" = down ]; then named_clients_down hex; log "Hex client pod removed"; exit 0; fi
if [ "${HEX_CLIENTS:-}" = 1 ]; then
  named_clients_up hex Hex mix
  export QUADER_E2E_HEX_CLIENTS_POD_PREFIX="quader-e2e-hex-" QUADER_E2E_HEX_CLIENTS_NAMESPACE="quader-e2e-hex"
fi
# <<< HEX-13 hex

REPORT_REL="${QUADER_E2E_REPORT:-.out/test-e2e.json}"
log "go test -tags e2e -run '$run' (report: $REPORT_REL, artifacts: $OUT)"
cd "$REPO_ROOT"
set -o pipefail
if ! go test -count=1 -tags e2e -timeout "${QUADER_E2E_TIMEOUT:-90m}" -json -run "$run" ${skip:+-skip "$skip"} ./test/e2e \
  | tee "$REPO_ROOT/$REPORT_REL" \
  | jq -r --unbuffered 'select(.Action=="output") | .Output' | { grep -v -E '^(=== |PASS$)' || true; }; then
  log "e2e FAILED (report: $REPORT_REL, artifacts: $OUT)"
  exit 1
fi
# A -run expression that matches nothing is a pass for `go test`; for this suite it is a mistake.
ran="$(jq -s '[.[] | select(.Action == "pass" and .Test != null)] | length' "$REPO_ROOT/$REPORT_REL")"
[ "$ran" -gt 0 ] || { log "e2e FAILED: the expression '$run' matched no test"; exit 1; }
log "e2e passed ($ran tests and subtests)"
