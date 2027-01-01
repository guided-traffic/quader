import { reasonPhrase } from '../../api/problem';
import { ConnectionTestRun, ConnectionTestStage } from '../../api/connection-test';
import { FAILURE_WORDS, timeText } from '../failure-report';
import { expiredKeysWords } from '../field-words';
import { formatCount } from '../format-count';
import { HashFact, fingerprintFact, keyIdFact } from './hash-details';

/*
 * The words of a connection test in stages (api-and-ui.md R-UI-288) and the report **Copy report** copies. The server names a stage,
 * a reason and a fact by a code and a value that is data; the reader reads them here in the reader's language. A code without words
 * (a stage of a protocol added later) shows as the server names it. A connection test added later adds its stages' titles, its
 * reasons and its facts to these tables.
 */

const STAGES: Readonly<Record<string, string>> = {
  address: $localize`:@@conntest.stage.address:Address`,
  dns: $localize`:@@conntest.stage.dns:DNS`,
  tcp: $localize`:@@conntest.stage.tcp:TCP`,
  tls: $localize`:@@conntest.stage.tls:TLS`,
  http: $localize`:@@conntest.stage.http:HTTP`,
  authentication: $localize`:@@conntest.stage.authentication:Authentication`,
  models: $localize`:@@conntest.stage.models:Models`,
  tool_call: $localize`:@@conntest.stage.tool-call:Tool call`,
  credential: $localize`:@@conntest.stage.credential:Credential`,
  format: $localize`:@@conntest.stage.format:Format`,
  signature: $localize`:@@conntest.stage.signature:Signature`,
  discovery: $localize`:@@conntest.stage.discovery:Discovery`,
  keys: $localize`:@@conntest.stage.keys:Keys`,
  index: $localize`:@@conntest.stage.index:Index`,
  file: $localize`:@@conntest.stage.file:Package file`,
  registry: $localize`:@@conntest.stage.registry:Registry`,
  extension: $localize`:@@conntest.stage.extension:Extension API`,
  signingKey: $localize`:@@conntest.stage.signing-key:Signing key`,
  names: $localize`:@@conntest.stage.names:Package list`,
  directories: $localize`:@@conntest.stage.directories:Directories`,
  packageList: $localize`:@@conntest.stage.names:Package list`,
};

const STATES: Readonly<Record<ConnectionTestStage['state'], string>> = {
  passed: $localize`:@@conntest.state.passed:Passed`,
  failed: $localize`:@@conntest.state.failed:Failed`,
  skipped: $localize`:@@conntest.state.skipped:Skipped`,
  not_reached: $localize`:@@conntest.state.not-reached:Not reached`,
};

const REASONS: Readonly<Record<string, string>> = {
  egress_denied: $localize`:@@conntest.reason.egress-denied:The address policy of Quader's outbound connections refuses this address.`,
  proxy_unknown: $localize`:@@conntest.reason.proxy-unknown:The outbound proxy this connection names does not exist.`,
  client_unavailable: $localize`:@@conntest.reason.client-unavailable:Quader could not send the request: its trust store or the outbound proxy's credential cannot be used on this replica.`,
  ip_address: $localize`:@@conntest.reason.ip-address:The address is an IP address: there is no name to resolve.`,
  name_not_found: $localize`:@@conntest.reason.name-not-found:The name does not exist in DNS.`,
  resolver_timeout: $localize`:@@conntest.reason.resolver-timeout:The DNS resolver did not answer in time.`,
  resolver_failed: $localize`:@@conntest.reason.resolver-failed:The DNS lookup failed.`,
  connection_refused: $localize`:@@conntest.reason.connection-refused:The server refused the connection: nothing listens on this port.`,
  unreachable: $localize`:@@conntest.reason.unreachable:The network has no route to the server.`,
  connect_failed: $localize`:@@conntest.reason.connect-failed:The connection could not be opened.`,
  proxy_refused: $localize`:@@conntest.reason.proxy-refused:The outbound proxy refused the connection or ended it.`,
  plain_http: $localize`:@@conntest.reason.plain-http:Plain http: the connection has no TLS.`,
  certificate_unknown_authority: $localize`:@@conntest.reason.unknown-authority:The server's certificate is issued by a CA Quader does not trust.`,
  certificate_expired: $localize`:@@conntest.reason.expired:The server's certificate has expired.`,
  certificate_name_mismatch: $localize`:@@conntest.reason.name-mismatch:The server's certificate is not issued for this name.`,
  certificate_rejected: $localize`:@@conntest.reason.certificate-rejected:The server refused the client certificate, or asked for one.`,
  proxy_certificate_untrusted: $localize`:@@conntest.reason.proxy-certificate-untrusted:Quader does not accept the outbound proxy's certificate: its CA is not trusted, it has expired, or it is not issued for the proxy's name. The server was not reached.`,
  tls_failed: $localize`:@@conntest.reason.tls-failed:The secure connection failed.`,
  timeout: $localize`:@@conntest.reason.timeout:No answer in time.`,
  response_head_too_large: $localize`:@@conntest.reason.response-head-too-large:Quader refused the answer: its status line and headers are larger than 256\u00a0KiB, the most Quader reads. The server sends too many headers, or one that is too long.`,
  request_failed: $localize`:@@conntest.reason.request-failed:The request failed.`,
  agent_endpoint_insecure: $localize`:@@conntest.reason.agent-insecure:Plain http is allowed only to a loopback address: use https.`,
  server_error: $localize`:@@conntest.reason.server-error:The server answered with an error: the API does not answer at this address.`,
  not_found: $localize`:@@conntest.reason.not-found:There is no models list at this address: it ends before /models.`,
  http_status: $localize`:@@conntest.reason.http-status:The endpoint answered with an error.`,
  key_required: $localize`:@@conntest.reason.key-required:The endpoint wants a key, and none is given.`,
  key_refused: $localize`:@@conntest.reason.key-refused:The endpoint refused the key.`,
  model_not_listed: $localize`:@@conntest.reason.model-not-listed:The endpoint does not list the chosen model.`,
  no_model: $localize`:@@conntest.reason.no-model:No model is chosen.`,
  no_tool_call: $localize`:@@conntest.reason.no-tool-call:The model answered without calling the tool: tool calling may be off for this model or server.`,
  other_tool: $localize`:@@conntest.reason.other-tool:The model called another tool than the one offered.`,
  endpoint_error: $localize`:@@conntest.reason.endpoint-error:The endpoint reported an error while it answered.`,
  answer_too_long: $localize`:@@conntest.reason.answer-too-long:The endpoint sent more than Quader reads. This is a limit of Quader.`,
  answer_broken: $localize`:@@conntest.reason.answer-broken:The endpoint's answer broke off or could not be read.`,
  // A remote repository's upstream (R-REPO-024, R-REPO-064) and the formats' hints on its address (ADR-329).
  offline: $localize`:@@upstream.test.error.offline:The repository, or the whole installation, is set to offline, so no upstream is contacted.`,
  upstream_secret_unavailable: $localize`:@@upstream.test.error.secret:A secret of the upstream's settings, such as its password, could not be read on this replica. Enter it again.`,
  source_network_unavailable: $localize`:@@upstream.test.error.source-network:The replica that ran the test has no address in the repository's source network.`,
  upstream_server_error: $localize`:@@conntest.reason.upstream-server-error:The upstream answered with a server error.`,
  foreign_redirect: $localize`:@@conntest.reason.foreign-redirect:The upstream redirected to a host this repository may not reach.`,
  foreign_host_denied: $localize`:@@upstream.test.foreign-host:The remote reads this address on a host this repository may not reach; the server's message names it. Add the host to the repository's further hosts.`,
  login_required: $localize`:@@upstream.test.login-required:The upstream answered and asks for a login, and no credential is set.`,
  credential_refused: $localize`:@@conntest.reason.credential-refused:The upstream or its token service refused the credential.`,
  credential_withheld: $localize`:@@upstream.test.credential-withheld:The registry answered and asks for a login at its token service, which does not receive the credential: the registry is used without it.`,
  token_service_invalid: $localize`:@@conntest.reason.token-service-invalid:The registry names a token service whose address cannot be used.`,
  token_service_not_allowed: $localize`:@@upstream.test.token-foreign:The upstream answered, and its login is on a host this repository may not reach.`,
  token_service_insecure: $localize`:@@conntest.reason.token-service-insecure:The registry's token service is reached over plain http, which is not followed from an https upstream.`,
  token_service_failed: $localize`:@@upstream.test.token-failed:The upstream answered, and its token service failed.`,
  probe_not_found: $localize`:@@conntest.reason.probe-not-found:The upstream has nothing at the address the test asks: check the address.`,
  probe_error: $localize`:@@upstream.test.answered-error:The upstream answered with an error.`,
  ansible_api_root_expected: $localize`:@@upstream.test.hint.ansible-api-root:The address answered, but not with the API root of a Galaxy server, which usually ends in /api/.`,
  nuget_service_index_expected: $localize`:@@upstream.test.hint.nuget-service-index:The address answered, but with neither a NuGet v3 service index, which usually ends in /v3/index.json, nor the root of a NuGet v2 feed, which usually ends in /api/v2/.`,
  nuget_service_index_incomplete: $localize`:@@upstream.test.hint.nuget-incomplete:The address answered with a NuGet service index that lacks a resource Quader needs; the server's message names it.`,
  npm_registry_expected: $localize`:@@upstream.test.hint.npm-registry:The address answered with a web page, not as an npm registry. The registry of npmjs.com is https://registry.npmjs.org/, not its website.`,
  oci_registry_expected: $localize`:@@upstream.test.hint.oci-registry:The address answered with a web page, not as an OCI registry. A registry's address is the host of its API, such as https://registry-1.docker.io/ for Docker Hub.`,
  pypi_simple_index_expected: $localize`:@@upstream.test.hint.pypi-simple-index:The address answered, but not with a simple index. An index's address usually ends in /simple/, such as https://pypi.org/simple/.`,
  helm_index_expected: $localize`:@@upstream.test.hint.helm-index-expected:The address holds no index.yaml. A chart repository's URL is the folder of its index.yaml, as helm repo add takes it, such as https://charts.jetstack.io/.`,
  helm_index_unreadable: $localize`:@@upstream.test.hint.helm-index-unreadable:The address answered, but not with a chart repository's index.`,
  go_proxy_expected: $localize`:@@upstream.test.hint.go-proxy-expected:The address answered with a web page, not as a module proxy. A module proxy's URL is what GOPROXY takes, such as https://proxy.golang.org/.`,
  go_proxy_private: $localize`:@@upstream.test.hint.go-proxy-private:The address is a module proxy that does not hold golang.org/x/mod, which is expected of a proxy of private modules.`,
  maven_repository_expected: $localize`:@@upstream.test.hint.maven-repository-expected:The address answered with a web page, not as a Maven repository. A Maven repository's URL is the folder its group folders start in, such as https://repo.maven.apache.org/maven2/.`,
  maven_probe_absent: $localize`:@@upstream.test.hint.maven-probe-absent:The address does not hold Maven's own artifact. Either it is not the folder a Maven repository's group folders start in, or the repository holds only its own artifacts and none of Maven Central's.`,
  apk_upstream_signature_invalid: $localize`:@@upstream.test.apk-signature-invalid:No key of the upstream keys verifies the index the address answered; the server's message names the key the index names.`,
  apk_index_unreadable: $localize`:@@upstream.test.apk-index-unreadable:The address answered, but not with an index apk reads.`,
  apk_index_refused: $localize`:@@upstream.test.apk-index-refused:The index tells apk to fetch its packages from outside the index's own folder, so Quader does not take it. The server's message names the value.`,
  conda_channel_page: $localize`:@@upstream.test.hint.conda-channel-page:The address is a web page of anaconda.org, not a channel. A channel's URL is on conda.anaconda.org, such as https://conda.anaconda.org/conda-forge/; the server's message names this one's.`,
  conda_subdir_url: $localize`:@@upstream.test.hint.conda-subdir-url:The address ends in a subdir such as linux-64 or noarch. A channel's URL ends before its subdirs; the server's message names it.`,
  conda_anaconda_terms: $localize`:@@upstream.test.hint.conda-anaconda-terms:Anaconda's channel refused the request. Anaconda's terms of service require a paid plan for an organization of more than 200\u00a0employees and Anaconda's authorization for a mirror or a proxy.`,
  conda_channel_expected: $localize`:@@upstream.test.hint.conda-channel-expected:The address answered, but not with a channel's noarch/repodata.json. A channel's URL is the one conda's channels take, such as https://conda.anaconda.org/conda-forge/.`,
  conda_shard_index_unreadable: $localize`:@@upstream.test.conda-shard-index-unreadable:The channel's shard index, noarch/repodata_shards.msgpack.zst, did not come, or conda does not read what came; the server's message says why. Quader reads it before every download from this channel.`,
  conda_host_not_allowed: $localize`:@@upstream.test.conda-host-not-allowed:The channel keeps its package lists or its package files on a host this repository may not reach; the server's message names it. Add the host to the repository's further hosts.`,
  conda_shard_absent: $localize`:@@upstream.test.conda-shard-absent:The host the channel names for its package lists answered, but without the list the test asked for; the server's message names the address.`,
  conda_classic_index_unreadable: $localize`:@@upstream.test.conda-classic-index-unreadable:The channel has no shard index, and its package list, noarch/repodata.json, did not come, or Quader does not read it; the server's message says why.`,
  cargo_sparse_index_expected: $localize`:@@upstream.test.hint.cargo-sparse-index-expected:The address answered with a web page, not as a sparse index. A sparse index's URL is what Cargo's index = "sparse+…" takes, such as https://index.crates.io/.`,
  cargo_git_index: $localize`:@@upstream.test.hint.cargo-git-index:The address is a git index. Quader reads sparse indexes only: crates.io's is https://index.crates.io/.`,
  cargo_config_unreadable: $localize`:@@upstream.test.hint.cargo-config-unreadable:The address answered, but not with a sparse index's config.json, which names dl.`,
  composer_web_page: $localize`:@@upstream.test.hint.composer-web-page:The address answered with a web page, not as a Composer repository. A Composer repository's URL is the one before packages.json, such as https://repo.packagist.org/.`,
  composer_v1_only: $localize`:@@upstream.test.hint.composer-v1-only:The address serves only the metadata of Composer 1. Quader reads repositories of Composer 2, whose packages.json names a metadata-url.`,
  composer_root_unreadable: $localize`:@@upstream.test.hint.composer-root-unreadable:The address answered, but not with a Composer repository's packages.json, which names a metadata-url.`,
  rubygems_web_page: $localize`:@@upstream.test.hint.rubygems-web-page:The address answered with a web page, not as a gem source. A gem source's URL is the one a Gemfile's source line names, such as https://rubygems.org/.`,
  rubygems_no_compact_index: $localize`:@@upstream.test.hint.rubygems-no-compact-index:The source serves no compact index: versions is not there. Quader reads a gem source's compact index (versions, info/<name>), as Bundler does.`,
  rubygems_index_host_unreadable: $localize`:@@upstream.test.rubygems-index-host-unreadable:The host the remote reads the compact index from answered, but not with one: a proxy or a firewall may answer in its place. The server's message says what came.`,
  rubygems_index_unreadable: $localize`:@@upstream.test.hint.rubygems-index-unreadable:The address answered, but not with a compact index's versions, whose line --- stands within its first lines.`,
  pub_hosted_url_expected: $localize`:@@upstream.test.hint.pub-hosted-url-expected:The address answered with a web page, not as a pub repository. A pub repository's URL is the one PUB_HOSTED_URL takes, such as https://pub.dev/.`,
  pub_probe_package_absent: $localize`:@@upstream.test.hint.pub-probe-package-absent:The upstream holds no package meta, which the test reads. A repository of its own packages only answers so; the remote still serves what it holds.`,
  pub_listing_unreadable: $localize`:@@upstream.test.hint.pub-listing-unreadable:The address answered, but not with a listing of pub's repository API that names a version of meta with its archive's address.`,
  pub_archive_host_not_allowed: $localize`:@@upstream.test.hint.pub-archive-host-not-allowed:The upstream's archives are on a host this repository may not reach; the server's message names it. Add the host to the repository's further hosts.`,
  conan_web_page: $localize`:@@upstream.test.hint.conan-web-page:The address answered with a web page, not as a Conan remote. ConanCenter's remote is https://center2.conan.io/.`,
  conan_no_capabilities: $localize`:@@upstream.test.hint.conan-no-capabilities:The address answered, but not as a Conan remote: its ping names no capabilities.`,
  conan_no_revisions: $localize`:@@upstream.test.hint.conan-no-revisions:The remote does not support revisions, a requirement of Conan 2. It may be a server for Conan 1.`,
  rpm_root_expected: $localize`:@@upstream.test.hint.rpm-root-expected:The address answered with a web page. An RPM remote's URL is the top of a distribution's tree, such as https://dl.rockylinux.org/pub/rocky/, or a root, the folder that holds repodata/.`,
  rpm_root_absent: $localize`:@@upstream.test.hint.rpm-root-absent:The address holds no repodata/repomd.xml, so it is no folder dnf reads itself. The top of a distribution's tree is tested at one of its folders.`,
  rpm_upstream_signature_invalid: $localize`:@@upstream.test.rpm-signature-invalid:No key of the upstream keys verifies the repository's repomd.xml; the server's message says why.`,
  rpm_package_list_elsewhere: $localize`:@@upstream.test.rpm-package-list-elsewhere:The package list sends clients to another server for the packages, so Quader does not serve this repository. The server's message names the address.`,
  rpm_package_list_unreadable: $localize`:@@upstream.test.rpm-package-list-unreadable:The package list that repomd.xml names does not come, or Quader does not read it; the server's message says why.`,
  rpm_repomd_unreadable: $localize`:@@upstream.test.rpm-repomd-unreadable:The address answered, but not with a repomd.xml dnf reads.`,
  cran_web_page: $localize`:@@upstream.test.hint.cran-web-page:The address answered with a web page, not as an R package repository. Use the address R takes in repos, the one with src/contrib below it, such as https://cloud.r-project.org/.`,
  cran_no_index: $localize`:@@upstream.test.hint.cran-no-index:The address has no src/contrib/PACKAGES.gz or PACKAGES. Use the repository's root, the address R takes in repos, not a directory below it.`,
  cran_index_unreadable: $localize`:@@upstream.test.cran-index-unreadable:The address answered, but not with an index R reads; the server's message says why.`,
  apk_directory_missing: $localize`:@@upstream.test.hint.apk-directory-missing:No package index was found below this address. Name the tree's directories under Advanced settings, for example v3.25/main/aarch64.`,
  cran_file_absent: $localize`:@@upstream.test.cran-file-absent:The index lists a file the repository does not serve, so installing it fails.`,
  cran_file_mismatch: $localize`:@@upstream.test.cran-file-mismatch:The file differs from the checksum its index names, so the remote refuses it.`,
  vsx_marketplace: $localize`:@@upstream.test.hint.vsx-marketplace:The address is the Visual Studio Marketplace, whose terms allow its extensions in Microsoft's products alone. Use an Open VSX registry, such as https://open-vsx.org/.`,
  vsx_gallery_address: $localize`:@@upstream.test.hint.vsx-gallery-address:The address is an editor's gallery address. Enter the registry's address without /vscode/gallery, such as https://open-vsx.org/.`,
  vsx_not_registry: $localize`:@@upstream.test.hint.vsx-not-registry:The address answered, but not as an Open VSX registry: it has no search api/-/search. Use the address ovsx takes as --registryUrl, such as https://open-vsx.org/.`,
  vsx_registry_absent: $localize`:@@upstream.test.hint.vsx-registry-absent:No registry answers a search at this address. On a Quader instance the address names a repository that does not exist, is disabled, or that the remote's account may not read: check its project, its name and the account's rights.`,
  vsx_rate_limited: $localize`:@@upstream.test.hint.vsx-rate-limited:The registry limits the requests from Quader for now; the server's message names when to try again.`,
  vsx_registry_unreadable: $localize`:@@upstream.test.vsx-registry-unreadable:The registry did not answer its search or api/version as an Open VSX registry does; the server's message says which.`,
  vsx_extension_unreadable: $localize`:@@upstream.test.vsx-extension-unreadable:The registry did not answer an extension's document as Open VSX's API does; the server's message says why.`,
  vsx_upstream_key_untrusted: $localize`:@@upstream.test.vsx-key-untrusted:The registry signs its extensions with a key that is not one of the repository's upstream keys, so Quader would refuse them.`,
  hex_web_page: $localize`:@@upstream.test.hint.hex-web-page:The address answered with a web page, not as a Hex repository. Use the repository's address, not its website's: hex.pm's is https://repo.hex.pm/.`,
  hex_no_names: $localize`:@@upstream.test.hint.hex-no-names:The address is no Hex repository: it serves no names, the list of packages every Hex repository has. Use the address mix hex.repo add takes, such as https://repo.hex.pm/.`,
  hex_key_missing: $localize`:@@upstream.test.hex-key-missing:This remote has no key it could verify the upstream's files with. Enter the upstream root keys or the upstream public key; whoever runs the upstream names them.`,
  hex_key_list_absent: $localize`:@@upstream.test.hex-key-list-absent:The upstream does not serve the lists of its keys, which a repository with root keys has. If it signs with one key, enter that one as the upstream public key and leave the upstream root keys empty.`,
  hex_key_list_expired: $localize`:@@upstream.test.hex-key-list-expired:A list of the upstream's keys has expired. The upstream has not renewed it, a cache in between holds an old one, or this server's clock is wrong.`,
  hex_key_list_unverified: $localize`:@@upstream.test.hex-key-list-unverified:The upstream root keys do not verify the lists of the upstream's keys: they are another repository's, or the upstream changed its keys. The server's message says which list and why.`,
  hex_names_unverified: $localize`:@@upstream.test.hex-names-unverified:The upstream's package list is not signed by the expected key, so the remote would refuse its packages too. The key is another repository's, or the upstream changed it.`,
  hex_names_not_current: $localize`:@@upstream.test.hex-names-not-current:The upstream's package list carries no proof that it is current: its header x-hex-freshness is missing or not signed. A proxy between Quader and the upstream may have removed it.`,
  hex_names_expired: $localize`:@@upstream.test.hex-names-expired:The upstream's package list is out of date. A cache between Quader and the upstream served an old one, or this server's clock is wrong; the server's message names until when it was current.`,
  hex_names_unreadable: $localize`:@@upstream.test.hex-names-unreadable:The upstream's package list does not read as a Hex repository's; the server's message says why.`,
  hex_other_repository: $localize`:@@upstream.test.hex-other-repository:The upstream's package list is another repository's than the remote expects. The server's message holds both names; the one the upstream states belongs in the field Upstream repository name.`,
  rpm_upstream_keys_missing: $localize`:@@upstream.test.rpm-keys-missing:The upstream signs its repomd.xml, but no upstream keys are entered: Quader and its clients check the metadata by TLS alone.`,
  deb_upstream_signature_invalid: $localize`:@@upstream.test.deb-signature-invalid:No key of the upstream keys verifies the archive's release; the server's message says why.`,
  deb_release_invalid: $localize`:@@upstream.test.deb-release-invalid:The address answered, but not with a release document APT reads.`,
  valid_until_passed: $localize`:@@upstream.test.valid-until-passed:The release is past its Valid-Until, so the remote would refuse it. The upstream no longer renews it, something in between holds an old one back, or this server's clock is wrong.`,
  nothing_signed_asked: $localize`:@@upstream.test.nothing-signed-asked:The test asks the upstream's address, which is not signed: there is no signature to check here.`,
  validation_failed: $localize`:@@conntest.reason.validation-failed:A setting breaks a rule: the fields below name it, the server's message says why.`,
  public_issuer_required: $localize`:@@conntest.reason.public-issuer-required:Anyone can get a token from this issuer: it has to be marked as a public issuer.`,
  pin_claim_not_immutable: $localize`:@@conntest.reason.pin-claim-not-immutable:A pin claim is not one of the CI system's immutable ID claims.`,
  browse_provider_invalid: $localize`:@@conntest.reason.browse-provider-invalid:The pipeline picker names no connection of this CI system.`,
  response_too_large: $localize`:@@conntest.reason.response-too-large:The answer is larger than Quader reads.`,
  server_busy: $localize`:@@conntest.reason.server-busy:Quader has no memory free for this test right now. This says nothing about the address. Try again in a moment.`,
  too_many_redirects: $localize`:@@conntest.reason.too-many-redirects:The request was redirected too often.`,
  insecure_redirect: $localize`:@@conntest.reason.insecure-redirect:The request was redirected to an address that is not https.`,
  not_a_discovery_document: $localize`:@@conntest.reason.not-a-discovery-document:The answer is not a discovery document.`,
  issuer_mismatch: $localize`:@@conntest.reason.issuer-mismatch:The discovery document names another issuer than the one entered: the issuer URL has to be exactly the iss of the tokens.`,
  algorithms_not_offered: $localize`:@@conntest.reason.algorithms-not-offered:The issuer offers none of the signing algorithms allowed.`,
  no_jwks_uri: $localize`:@@conntest.reason.no-jwks-uri:The discovery document names no https address of the key set.`,
  not_a_key_set: $localize`:@@conntest.reason.not-a-key-set:The answer is not a key set.`,
  no_usable_keys: $localize`:@@conntest.reason.no-usable-keys:The key set holds no key Quader can verify a token with.`,
};

const FACTS: Readonly<Record<string, string>> = {
  url: $localize`:@@conntest.fact.url:URL`,
  scheme: $localize`:@@conntest.fact.scheme:Scheme`,
  allowed: $localize`:@@conntest.fact.allowed:Allowed by the address policy`,
  refused: $localize`:@@conntest.fact.refused:Refused by the address policy`,
  policy: $localize`:@@conntest.fact.policy:Address policy`,
  proxy: $localize`:@@conntest.fact.proxy:Outbound proxy`,
  proxyName: $localize`:@@conntest.fact.proxy-name:Name of the proxy`,
  name: $localize`:@@conntest.fact.name:Name`,
  addresses: $localize`:@@conntest.fact.addresses:Addresses`,
  resolvedByProxy: $localize`:@@conntest.fact.resolved-by-proxy:Resolved by the proxy`,
  address: $localize`:@@conntest.fact.address:Answered at`,
  failedFirst: $localize`:@@conntest.fact.failed-first:Failed before`,
  proxyConnect: $localize`:@@conntest.fact.proxy-connect:The proxy's answer to CONNECT`,
  version: $localize`:@@conntest.fact.version:Version`,
  alpn: $localize`:@@conntest.fact.alpn:Application protocol`,
  names: $localize`:@@conntest.fact.names:Names of the certificate`,
  issuer: $localize`:@@conntest.fact.issuer:Issued by`,
  notAfter: $localize`:@@conntest.fact.not-after:Valid until`,
  verifiedBy: $localize`:@@conntest.fact.verified-by:Verified by`,
  trustStore: $localize`:@@conntest.fact.trust-store:Trust store`,
  clientCertificate: $localize`:@@conntest.fact.client-certificate:Client certificate`,
  request: $localize`:@@conntest.fact.request:Request`,
  status: $localize`:@@conntest.fact.status:Status`,
  protocol: $localize`:@@conntest.fact.protocol:Protocol`,
  server: $localize`:@@conntest.fact.server:Server`,
  keyRequired: $localize`:@@conntest.fact.key-required:Wants a key`,
  withoutKey: $localize`:@@conntest.fact.without-key:Without the key`,
  withKey: $localize`:@@conntest.fact.with-key:With the key`,
  count: $localize`:@@conntest.fact.count:Models listed`,
  models: $localize`:@@conntest.fact.models:Models`,
  model: $localize`:@@conntest.fact.model:Chosen model`,
  listed: $localize`:@@conntest.fact.listed:Listed by the endpoint`,
  tool: $localize`:@@conntest.fact.tool:Tool offered`,
  called: $localize`:@@conntest.fact.called:Tool called`,
  privateAddresses: $localize`:@@conntest.fact.private-addresses:May reach private networks`,
  sourceNetwork: $localize`:@@conntest.fact.source-network:Source network`,
  sourceAddress: $localize`:@@conntest.fact.source-address:Source address`,
  clientCertificateName: $localize`:@@conntest.fact.client-certificate-name:Client certificate to present`,
  credential: $localize`:@@conntest.fact.credential:Credential sent`,
  tokenService: $localize`:@@conntest.fact.token-service:Token service`,
  realm: $localize`:@@conntest.fact.realm:Login address`,
  service: $localize`:@@conntest.fact.service:Service`,
  tokenServiceAllowed: $localize`:@@conntest.fact.token-service-allowed:The repository may reach it`,
  extraHost: $localize`:@@conntest.fact.extra-host:Further host`,
  receivesCredential: $localize`:@@conntest.fact.receives-credential:Receives the credential`,
  login: $localize`:@@conntest.fact.login:Answer to the login`,
  probePath: $localize`:@@conntest.fact.probe-path:Path the format asks`,
  file: $localize`:@@conntest.fact.file:File asked`,
  contentType: $localize`:@@conntest.fact.content-type:Content type`,
  metadataUrl: $localize`:@@conntest.fact.metadata-url:Package documents at`,
  searchUrl: $localize`:@@conntest.fact.search-url:Search at`,
  indexUrl: $localize`:@@conntest.fact.index-url:Compact index at`,
  latest: $localize`:@@conntest.fact.latest:Newest version`,
  versions: $localize`:@@conntest.fact.versions:Versions listed`,
  archiveHost: $localize`:@@conntest.fact.archive-host:Archives on`,
  capabilities: $localize`:@@conntest.fact.capabilities:Capabilities`,
  signedBy: $localize`:@@conntest.fact.signed-by:Signed by a key of the upstream keys`,
  signerExpired: $localize`:@@conntest.fact.signer-expired:That key expired on`,
  validUntil: $localize`:@@conntest.fact.valid-until:Valid-Until of the release`,
  keyId: $localize`:@@conntest.fact.key-id:Key ID`,
  packages: $localize`:@@conntest.fact.packages:Packages listed`,
  dataFiles: $localize`:@@conntest.fact.data-files:Metadata files listed`,
  upstreamKeys: $localize`:@@conntest.fact.upstream-keys:Upstream keys`,
  signatureVersion: $localize`:@@conntest.fact.signature-version:Version of the signature`,
  offeredKey: $localize`:@@conntest.fact.offered-key:Key`,
  fingerprint: $localize`:@@conntest.fact.fingerprint:Fingerprint`,
  created: $localize`:@@conntest.fact.created:Created`,
  fields: $localize`:@@conntest.fact.fields:Fields`,
  caBundle: $localize`:@@conntest.fact.ca-bundle:CA bundle of the issuer`,
  issuerStated: $localize`:@@conntest.fact.issuer-stated:Issuer it names`,
  issuerEntered: $localize`:@@conntest.fact.issuer-entered:Issuer entered`,
  algorithms: $localize`:@@conntest.fact.algorithms:Signing algorithms offered`,
  allowedAlgorithms: $localize`:@@conntest.fact.allowed-algorithms:Signing algorithms allowed`,
  jwksUri: $localize`:@@conntest.fact.jwks-uri:Key set it names`,
  jwksUriSet: $localize`:@@conntest.fact.jwks-uri-set:Key set URL of the issuer`,
  keys: $localize`:@@conntest.fact.keys:Keys published`,
  usableKeys: $localize`:@@conntest.fact.usable-keys:Usable keys`,
  keyAlgorithms: $localize`:@@conntest.fact.key-algorithms:Their algorithms`,
  ignoredBecause: $localize`:@@conntest.fact.ignored-because:Others ignored because`,
  firstPackage: $localize`:@@conntest.fact.first-package:First package`,
  leftOut: $localize`:@@conntest.fact.left-out:Entries left out`,
  packageFile: $localize`:@@conntest.fact.package-file:Package file asked`,
  shardIndex: $localize`:@@conntest.fact.shard-index:Shard index`,
  shardIndexStatus: $localize`:@@conntest.fact.shard-index-status:Answer for the shard index`,
  records: $localize`:@@conntest.fact.records:Records in noarch's index`,
  recordsAtLeast: $localize`:@@conntest.fact.records-at-least:Records in noarch's index, at least`,
  recordsLeftOut: $localize`:@@conntest.fact.records-left-out:Records left out`,
  firstLeftOut: $localize`:@@conntest.fact.first-left-out:First one left out because`,
  shardsHost: $localize`:@@conntest.fact.shards-host:Package lists on`,
  filesHost: $localize`:@@conntest.fact.files-host:Package files on`,
  fileHost: $localize`:@@conntest.fact.file-host:File served from`,
  size: $localize`:@@conntest.fact.size:Size in bytes`,
  checkedAgainst: $localize`:@@conntest.fact.checked-against:Checked against`,
  extensionsListed: $localize`:@@conntest.fact.extensions-listed:Extensions listed`,
  registryVersion: $localize`:@@conntest.fact.registry-version:Registry version`,
  extensionAsked: $localize`:@@conntest.fact.extension-asked:Extension asked`,
  held: $localize`:@@conntest.fact.held:The registry holds it`,
  signatureListed: $localize`:@@conntest.fact.signature-listed:The registry signs it`,
  keyServed: $localize`:@@conntest.fact.key-served:The registry publishes the key`,
  keyTrusted: $localize`:@@conntest.fact.key-trusted:One of the upstream keys`,
  rateLimit: $localize`:@@conntest.fact.rate-limit:Request limit`,
  rateLimitRemaining: $localize`:@@conntest.fact.rate-limit-remaining:Requests left`,
  expectedKey: $localize`:@@conntest.fact.expected-key:Key expected`,
  repositoryNamed: $localize`:@@conntest.fact.repository-named:Repository it names`,
  currentUntil: $localize`:@@conntest.fact.current-until:Current until`,
  directoryFound: $localize`:@@conntest.fact.directory-found:Found`,
  directoryMissing: $localize`:@@conntest.fact.directory-missing:Missing`,
  directoryRefused: $localize`:@@conntest.fact.directory-refused:Refused by the upstream`,
  directoryUnanswered: $localize`:@@conntest.fact.directory-unanswered:No clear answer`,
  directoriesMore: $localize`:@@conntest.fact.directories-more:Further directories, not tested`,
};

const VALUES: Readonly<Record<string, string>> = {
  system: $localize`:@@conntest.value.system:System roots`,
  yes: $localize`:@@conntest.value.yes:Yes`,
  no: $localize`:@@conntest.value.no:No`,
  not_asked: $localize`:@@conntest.value.not-asked:Not asked for by the server`,
  basic: $localize`:@@conntest.value.basic:User name and password`,
  bearer: $localize`:@@conntest.value.bearer:Token`,
  not_checked: $localize`:@@conntest.value.not-checked:Not checked: larger than the test reads`,
  no_list_read: $localize`:@@conntest.value.no-list-read:Not checked: the repository names no package list in a form Quader reads`,
  hexpm_root_keys: $localize`:@@conntest.value.hexpm-root-keys:hex.pm's root keys`,
  upstream_root_keys: $localize`:@@conntest.value.upstream-root-keys:The upstream root keys entered`,
  upstream_public_key: $localize`:@@conntest.value.upstream-public-key:The upstream public key entered`,
  date_passed: $localize`:@@conntest.value.date-passed:passed`,
  accepted_by_setting: $localize`:@@conntest.value.accepted-by-setting:taken by the repository's setting`,
  not_stated: $localize`:@@conntest.value.not-stated:Not stated by the upstream`,
  unnamed_key: $localize`:@@conntest.value.unnamed-key:A key without a user ID`,
};

export const CONNECTION_TEST_WORDS = {
  copy: $localize`:@@error.copy-report:Copy report`,
  request: $localize`:@@conntest.exchange.request:Request`,
  status: FAILURE_WORDS.status,
  noAnswer: FAILURE_WORDS.noAnswer,
  headers: FAILURE_WORDS.headers,
  body: FAILURE_WORDS.body,
  serverMessage: FAILURE_WORDS.serverMessage,
  time: FAILURE_WORDS.time,
  reason: $localize`:@@conntest.reason:Reason`,
  keyDetails: $localize`:@@conntest.key-details:Details of the signing key`,
  bodyCut: $localize`:@@conntest.exchange.body-cut:The answer goes on beyond its first KiB.`,
  bodyBinary: $localize`:@@conntest.exchange.body-binary:The answer is binary (compressed or no text), so it is not shown.`,
} as const;

/** The title of a stage. */
export function stageTitle(name: string): string {
  return STAGES[name] ?? name;
}

/** A stage's state in words, for a screen reader and the report. */
export function stateText(state: ConnectionTestStage['state']): string {
  return STATES[state];
}

/** Why a stage failed or was skipped, in words; a reason without words is said as the general failure. */
export function reasonText(reason: string | null): string | null {
  if (reason === null) return null;
  return REASONS[reason] ?? $localize`:@@conntest.reason.other:The stage failed.`;
}

/** The fact that names a key of the stage Signature that has expired, once for each (Q-RPM-1873). */
const EXPIRED_KEY = 'expiredKey';

/** Why a stage failed or was skipped, with what the reason names: upstream keys that have expired by their user IDs (Q-RPM-1873). */
export function stageReason(s: ConnectionTestStage): string | null {
  const expired = s.facts.filter((f) => f.name === EXPIRED_KEY).map((f) => f.value);
  return s.reason === 'upstream_keys_expired' && expired.length > 0 ? expiredKeysWords(expired) : reasonText(s.reason);
}

/** How many models the endpoint lists, and the fact beside it that says why the list was not read to its end (Q-AGENT-77). */
const COUNT = 'count';
const COUNT_CUT = 'countCut';

/** What the last stage of a Conda channel's test counted of its index (Q-CONDA-109750). */
const RECORDS: ReadonlySet<string> = new Set(['records', 'recordsAtLeast', 'recordsLeftOut']);

const COUNT_CUTS: Readonly<Record<string, string>> = {
  too_long: $localize`:@@conntest.count-cut.too-long:The list is longer than Quader reads.`,
  broken_off: $localize`:@@conntest.count-cut.broken-off:The list broke off.`,
};

/** A fact as its row and the report say it; `note` is the line under the value, `hashes` what opens from the row as a detail (R-UI-283). */
export interface FactWords {
  readonly label: string;
  readonly text: string;
  readonly word: boolean;
  readonly note: string | null;
  readonly hashes: readonly HashFact[];
}

/** The facts that are a hash: each belongs to the fact before it, the one that names the key or says that there is one. */
const HASHES: Readonly<Record<string, (value: string) => HashFact>> = { keyId: (v) => keyIdFact(v), fingerprint: (v) => fingerprintFact(v) };

/** What a stage learned beside what its reason names. */
export function stageFacts(s: ConnectionTestStage, locale: string): readonly FactWords[] {
  const cut = s.facts.find((f) => f.name === COUNT_CUT)?.value;
  const rows: FactWords[] = [];
  for (const f of s.facts) {
    if (f.name === EXPIRED_KEY || f.name === COUNT_CUT) continue;
    const hash = HASHES[f.name]?.(f.value);
    const named = rows.at(-1);
    if (hash && named) {
      rows[rows.length - 1] = { ...named, hashes: [...named.hashes, hash] };
      continue;
    }
    rows.push({
      label: factLabel(f.name),
      ...(f.name === COUNT || RECORDS.has(f.name) ? countWords(f.value, cut, locale) : { ...factValue(f.name, f.value), note: null }),
      hashes: [],
    });
  }
  return rows;
}

/** A count in the reader's number form, and "at least" of a list that was cut. */
function countWords(value: string, cut: string | undefined, locale: string): Omit<FactWords, 'label' | 'hashes'> {
  const count = formatCount(Number(value), locale);
  return {
    text: cut === undefined ? count : $localize`:@@conntest.count.at-least:at least ${count}:count:`,
    word: true,
    note: cut === undefined ? null : (COUNT_CUTS[cut] ?? null),
  };
}

/** The label of a fact. */
export function factLabel(name: string): string {
  return FACTS[name] ?? name;
}

/** The facts the server answers `none` for, by the gender of their German label. */
const FEMININE: ReadonlySet<string> = new Set(['policy', 'credential', 'searchUrl', 'upstreamKeys', 'packageFile', 'checkedAgainst', 'extensionAsked', 'algorithms']);
const MASCULINE: ReadonlySet<string> = new Set(['proxy', 'probePath', 'shardIndex', 'withKey', 'issuerStated', 'jwksUri']);
const NEUTER: ReadonlySet<string> = new Set(['clientCertificate', 'model']);

/** "None" of the fact `name`: another language bends the word to its label; of a fact in no table it is a word that fits every label. */
function noneText(name: string): string {
  if (FEMININE.has(name)) return $localize`:@@conntest.value.none-feminine:None`;
  if (MASCULINE.has(name)) return $localize`:@@conntest.value.none-masculine:None`;
  if (NEUTER.has(name)) return $localize`:@@conntest.value.none-neuter:None`;
  return $localize`:@@conntest.value.none:None`;
}

/**
 * The value of the fact `name`: a word of the server's in the reader's language, each part of a list on its own; data stays as it is.
 */
export function factValue(name: string, value: string): { readonly text: string; readonly word: boolean } {
  if (value === 'none') return { text: noneText(name), word: true };
  const parts = value.split(', ');
  const word = parts.some((p) => p in VALUES);
  return { text: parts.map((p) => VALUES[p] ?? p).join(', '), word };
}

/** A stage's time: "12 ms", "1.4 s". */
export function durationText(ms: number, locale: string): string {
  if (ms < 1000) return `${ms}\u00a0ms`;
  return `${new Intl.NumberFormat(locale, { maximumFractionDigits: 1 }).format(ms / 1000)}\u00a0s`;
}

/** "502 Bad Gateway", or no answer. */
export function exchangeStatus(status: number | null): string {
  if (status === null) return CONNECTION_TEST_WORDS.noAnswer;
  const phrase = reasonPhrase(status);
  return phrase ? `${status} ${phrase}` : String(status);
}

/** The test's heading: the number of its stages and how it stands; a skipped stage is not counted as passed. */
export function headingText(run: ConnectionTestRun): string {
  const total = Math.max(run.planned.length, run.stages.length);
  const result = run.result;
  if (result === null) {
    const at = Math.min(run.stages.length + 1, total);
    return $localize`:@@conntest.heading.running:Testing the connection: stage ${at}:at: of ${total}:total:`;
  }
  const failed = result.stages.findIndex((s) => s.state === 'failed');
  const stage = result.stages[failed];
  if (stage !== undefined)
    return $localize`:@@conntest.heading.failed:Failed at stage ${failed + 1}:at: of ${total}:total:: ${stageTitle(stage.name)}:stage:`;
  const skipped = result.stages.filter((s) => s.state === 'skipped').length;
  if (skipped > 0)
    return $localize`:@@conntest.heading.passed-skipped:The connection works:\u00a0${total - skipped}:passed:\u00a0stages passed, ${skipped}:skipped:\u00a0skipped`;
  return $localize`:@@conntest.heading.passed:The connection works:\u00a0${total}:total:\u00a0stages passed`;
}

/** The report **Copy report** copies: the heading, the time, then every stage with its facts, its reason and its exchange. */
export function connectionTestReport(run: ConnectionTestRun, at: Date, locale: string): string {
  const w = CONNECTION_TEST_WORDS;
  const lines = [headingText(run), `${w.time}: ${timeText(at, locale)} (${at.toISOString()})`, ''];
  run.stages.forEach((s, i) => {
    const time = s.state === 'not_reached' ? '' : ` (${durationText(s.durationMs, locale)})`;
    lines.push(`${i + 1}. ${stageTitle(s.name)}: ${stateText(s.state)}${time}`);
    const reason = stageReason(s);
    if (reason !== null) lines.push(`   ${w.reason}: ${reason}`);
    for (const f of stageFacts(s, locale)) {
      lines.push(`   ${f.label}: ${f.text}`);
      if (f.note !== null) lines.push(`     ${f.note}`);
      for (const h of f.hashes) lines.push(`   ${h.label}: ${h.value}`);
    }
    if (s.state === 'failed' && s.detail) lines.push(`   ${w.serverMessage}: ${s.detail}`);
    const ex = s.exchange;
    if (ex) {
      lines.push(
        `   ${w.request}: ${ex.method} ${ex.url}`,
        `   ${w.status}: ${exchangeStatus(ex.status)}`,
      );
      if (ex.header.length > 0) {
        lines.push(`   ${w.headers}:`);
        for (const h of ex.header) lines.push(`     ${h.name}: ${h.value}`);
      }
      if (ex.bodyBinary) lines.push(`   ${w.body}: ${w.bodyBinary}`);
      if (ex.body) {
        lines.push(`   ${w.body}:`, ...ex.body.split('\n').map((l) => `     ${l}`));
        if (ex.bodyCut) lines.push(`     ${w.bodyCut}`);
      }
    }
  });
  return lines.join('\n');
}
