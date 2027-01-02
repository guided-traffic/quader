# Error codes

Every problem code of this version with the HTTP status it comes with and what it means.

An error answer of Quader is `application/problem+json`; its member `code` is one of the codes below, and `GET /api/v1/problems/<code>` answers the same text without sign-in. What to do about the common ones: [Errors and troubleshooting](../operate/troubleshooting.md).

## 400 Bad Request

<details>
<summary>116 codes</summary>

| Code | Title and meaning |
|---|---|
| `action_not_allowed` | **Action not allowed for this principal.** The principal kind cannot hold the action, for example manage for a CI identity mapping. |
| `agent_endpoint_insecure` | **Model endpoint insecure.** The address is plain http to a host that is not a loopback address. What the assistant's tools return is the user's data and never crosses a network in plain text: use https, or http to a loopback address. |
| `agent_turn_bounded` | **Assistant turn bounded.** The turn reached its bound of 10 calls of the model or 120 seconds and was ended. Ask again, in smaller steps. |
| `algorithms_not_offered` | **Algorithms not offered.** The issuer's id\_token\_signing\_alg\_values\_supported does not intersect allowed\_algorithms. |
| `ansible_invalid_request` | **Invalid Ansible Galaxy request.** The publish request is malformed: a part is missing or repeated, or the body is not multipart/form-data. |
| `ansible_sha256_mismatch` | **Collection digest mismatch.** The sha256 part of the publish is not the SHA-256 of the archive that was sent. Nothing was stored. |
| `attestation_invalid` | **Attestation invalid.** An attestation of the upload is not a PEP 740 attestation object, names another file or digest, was not made by the CI job that uploads, or does not verify against the Sigstore trust roots of the repository's scope; attestations are taken only from the upload of a GitHub or GitLab CI job. The detail names the attestation and what failed; it says so when the public Sigstore root is out of use in the installation, which ends when Quader's next refresh of it succeeds. Nothing was stored. |
| `bastion_interface_mismatch` | **Bastion interface mismatch.** The request names another version of the Bastion interface than this installation speaks, or none; the member interfaceVersion is this installation's. Upgrade the Bastion or the installation so that they speak the same version. |
| `batch_too_large` | **Batch too large.** A batch operation names more repositories than repositories.batch\_limit. |
| `browse_provider_invalid` | **Pipeline picker of another CI system.** browse\_provider names a connection of ci.providers of the issuer's own CI system: a GitLab issuer a gitlab connection, a GitHub issuer a github one, a Bitbucket issuer a bitbucket one, a Forgejo recipe a forgejo one; a CI system without a picker names none. |
| `cargo_invalid_crate` | **Invalid .crate.** The .crate is not one Quader reads: not a gzip-compressed tar, an entry outside the folder \<name\>-\<version\>/, a link, more than 10,000 entries, an entry or the whole beyond its bound, or no Cargo.toml of at most 1 MiB that TOML reads and Cargo takes. The detail names the entry and the rule. Nothing was stored. |
| `cargo_invalid_name` | **Invalid crate name.** A crate name has ASCII letters, digits, - and \_ only, starts with a letter, has at most 64 characters and is no reserved name of Windows (con, prn, aux, nul, com1 to com9, lpt1 to lpt9). The detail names the rule. Nothing was stored. |
| `cargo_invalid_publish` | **Invalid crate publish.** The body of a publish is not one Quader reads: its two 32-bit little-endian lengths do not add up to the body, the JSON is larger than 2 MiB, the JSON is not Cargo's publish metadata, or the version's line in the index would be longer than 2 MiB. The detail names the first. Nothing was stored. |
| `cargo_invalid_requirement` | **Invalid version requirement.** A dependency's version requirement is not one Cargo reads: comparators joined by commas, each an operator (^, ~, =, \>, \>=, \<, \<=) or none before a partial version, or a wildcard (\*, 1.\*, 1.2.\*). The detail names the dependency. Nothing was stored. |
| `cargo_invalid_version` | **Invalid crate version.** A crate version is a Semantic Versioning 2.0 version of at most 128 bytes: MAJOR.MINOR.PATCH without a leading v or a leading zero, then an optional pre-release and build metadata. Nothing was stored. |
| `cargo_manifest_mismatch` | **Cargo.toml differs from the publish.** The Cargo.toml of the .crate names another package name or version than the publish, another links or rust-version where either is set, or other dependencies or features. The detail names the first difference. Publish the .crate that cargo package wrote for this version. Nothing was stored. |
| `cargo_unsupported_dependency` | **Unsupported dependency.** A dependency of the publish or of its Cargo.toml is one of Cargo's unstable artifact dependencies (artifact, bindep\_target or lib), which a registry's index cannot list. The detail names the dependency. Nothing was stored. |
| `catalogue_not_offered` | **Not offered by the upstream.** The upstream of this remote repository does not answer this call of the catalogue, for example a search where it has none. Look the package up by its exact name. |
| `catch_all_condition` | **Catch-all condition.** A condition needs at least one leaf; a mapping that matches every token is refused. |
| `certificate_host_refused` | **Host outside the client certificate.** The upstream host of the remote repository is outside the hosts its client certificate may be presented to; the field error names them. Choose a certificate stored for the host, or store the certificate again with it. |
| `checksum_invalid` | **Checksum file invalid.** An uploaded checksum file (.sha256, .sha512, .sha1, .md5) must start with the file's digest of that algorithm in hexadecimal; the detail says what was found. Nothing was recorded. |
| `claim_groups_allowed_unanchored` | **Unanchored allowed pattern.** Every allowed pattern of groups from a claim has a literal character beside \* and ?, so a claim value cannot name any group. |
| `conan_invalid_archive` | **Invalid Conan archive.** An archive of the revision (conan\_export, conan\_sources or conan\_package, each .tgz, .txz or .tzst) is not one Quader reads: a damaged stream, a bound crossed (100,000 members, 2 GiB inflated, more than 100 times its packed bytes and 64 MiB unpacked, links that take too much work to resolve), a link out of the archive, a hard link to no earlier file of it, a path Conan does not write or a member beneath a link. The detail names the member. The revision stays unfinished. |
| `conan_invalid_conaninfo` | **Invalid Conan conaninfo.txt.** A binary's conaninfo.txt is sections \[name\] of lines, as Conan writes them, at most 1 MiB. The detail names the line Conan does not read. The revision stays unfinished. |
| `conan_invalid_manifest` | **Invalid Conan manifest.** conanmanifest.txt is the time in seconds on its first line, then one line \<path\>: \<md5\> per file of the revision with 32 lower-case hexadecimal digits, each path relative with / between segments, none empty, . or .., without \\, listed once; at most 100,000 lines and 16 MiB. The detail names the line. The revision stays unfinished. |
| `conan_invalid_reference` | **Invalid Conan reference.** A reference is name/version, with @user or @user/channel after it, each part of lower-case ASCII letters, digits, \_, +, . and -, starting with a letter, a digit or \_, 2 to 101 characters long, and the whole at most 200 characters; \_ alone stands for no user or channel in a path and is no user or channel of its own. Nothing was stored. |
| `conan_invalid_upload` | **Invalid Conan upload.** The file is none Conan uploads to a recipe revision (conanfile.py, conan\_export, conan\_sources, conanmanifest.txt, metadata/\<path\>) or to a package revision (conaninfo.txt, conan\_package, conanmanifest.txt, metadata/\<path\>), its bytes are not those of the X-Checksum-Sha1 the client sent, or the recipe revision of the binary is not in the repository: upload the recipe first. Nothing was stored. |
| `conan_invalid_version_range` | **Invalid Conan version range.** The version range is not one Conan reads (\>=1.0 \<2, ~1.2, ^1.2, 1.2.\*, \*, \>=1.0 \<2 \|\| \>=3, an option include\_prerelease after a comma). The detail names the part Conan does not read. |
| `conan_revision_complete` | **Conan revision complete.** The revision is complete, and its files never change: a lockfile that pins it names these bytes. New content of a recipe or a binary is a new revision, which conan makes itself. Only a file below metadata/ is replaced, with the permission overwrite. Nothing was stored. |
| `conan_revision_mismatch` | **Conan revision mismatch.** The revision's files are not what its identity says: the revision is not the hash of its manifest, the package ID not the SHA-1 of conaninfo.txt, a file or a member of an archive not listed in the manifest with its MD5, a listed path no file holds, or two archives of one kind. The detail names the file. The revision stays unfinished; the client uploads it again from its cache. |
| `conan_search_too_large` | **Conan search too large.** The pattern of conan search matches more than 10,000 references, or the answer about the binaries of a recipe revision would be larger than 16 MiB. Name more of the reference, or ask for one binary. |
| `conda_invalid_package` | **Invalid conda package.** The file is not a conda package Quader reads: a file name that is not \<name\>-\<version\>-\<build\>.conda or .tar.bz2 by CEP-26, a zip or a tar it cannot read or that crosses a bound, one that Quader did not read within 30 s, no info/index.json or two, an index.json without its name, version, build, build\_number or subdir, one that names another file or another subdir than the path, or one with a member clients read differently or cannot read. The detail names the first. The 30 s are a limit of Quader's own, which a busy server reaches sooner: the same file may pass later. Nothing was stored. |
| `condition_invalid` | **Condition invalid.** The condition exceeds depth 4, 64 leaves, 256 values in an in list, 512 characters of a regular expression, 1,024 characters of a literal or a glob, 256 characters of a claim name or path member, 16 path members or 64 KiB in all, or a leaf has no or several operators, an invalid glob or a regular expression that does not compile. |
| `deb_distribution_required` | **Debian distribution required.** An upload to a Debian repository names at least one distribution (suite) with the distribution parameter. |
| `deb_invalid_coordinate` | **Invalid Debian coordinate.** A distribution or component is outside the grammar ^\[a-z0-9\]\[a-z0-9.\_+-\]{0,63}$, or a request names more than 16 of them. |
| `deb_invalid_file_name` | **Invalid Debian file name.** The file name of an upload must end in .deb; Quader names the stored file itself. |
| `derived_grant_not_allowed_in_tier` | **Not allowed in this tier.** Service accounts and groups from a claim belong to the system tier's mappings; the triggering user to every tier's but the every-job mapping's. |
| `description_required` | **Description required.** A token needs a description of 1 to 1024 characters. |
| `digest_mismatch` | **Digest mismatch.** A digest the upload announced (sha256\_digest or md5\_digest) is not the digest of the bytes received. Nothing was stored; upload the file again. |
| `digest_required` | **Digest required.** The upload announces neither sha256\_digest nor md5\_digest, so the bytes cannot be checked against what the client built. Send sha256\_digest, the hexadecimal SHA-256 of the file, with it. |
| `discovery_unreachable` | **Discovery unreachable.** The discovery document or the key set of the issuer could not be fetched; the detail names the failure class, never a response body. |
| `empty_grant` | **Empty grant.** A mapping needs at least one policy, group, inline grant, service account or claim group. |
| `every_job_on_public_issuer` | **Every job on a public issuer.** On a public issuer "every job" would be every job of every account at the CI service: an every-job mapping exists only on an issuer with public\_issuer false. On a public issuer the broadest mapping pins one group, organisation or workspace by its ID. |
| `every_job_read_only` | **Every job reads only.** An every-job mapping grants read and nothing else, inline, through its policies or through its groups. |
| `every_job_tier_only` | **Every job only in its own mapping.** The condition {"everyJob": true} is the whole condition of an issuer's every-job mapping and stands nowhere else; that mapping has no other condition. |
| `exceeds_ceiling` | **Exceeds the configured ceiling.** A runtime value must not exceed the ceiling set in the Helm configuration. |
| `groups_not_allowed_in_project` | **Groups not allowed in a project mapping.** A project Owner's mapping grants through the project's own policies and inline grants over its repositories; groups are global grants. |
| `hex_upstream_key_required` | **Hex upstream key required.** A Hex remote reads only what a key of its upstream signed. Set hex.upstreamPublicKey to the upstream's public key as PEM, the file it serves at public\_key, or hex.upstreamRootKeys for an upstream that signs with key lists. A create from the preset's URL has hex.pm's root keys. |
| `invalid_audit_range` | **Invalid audit range.** The time range of the audit query or export is missing, ends before it starts, or exceeds the 400 days an export may cover. Send from and to as RFC 3339 times, with to after from. |
| `invalid_chart` | **Invalid chart.** The archive is not a chart Quader stores: not a gzip-compressed tar with one top directory and only zero padding after it, no Chart.yaml at the chart's root, an entry beyond its bound or outside the archive, a file held twice with other content each time (a dependency that lies in charts/ both unpacked and as an archive), a Chart.yaml or requirements.yaml that Helm's validation refuses, or a file name other than \<name\>-\<version\>.tgz of its Chart.yaml. The detail names the file and the field. Nothing was stored. |
| `invalid_cursor` | **Invalid cursor.** The cursor was not issued by this server, is of an unsupported version, or was issued for other filters or another sort order. Restart the traversal without a cursor. |
| `invalid_distribution` | **Invalid distribution.** The archive is not one Quader reads: not a valid zip or gzip-compressed tar, an entry beyond its bound or outside the archive, a file held twice (but for two equal copies in a .tar.gz), no metadata file or two at the top, or a metadata file without its Name, Version or Metadata-Version or with a Requires-Python longer than 4,096 characters. The detail names the first. Nothing was stored. |
| `invalid_filename` | **Invalid distribution file name.** The file name is not a wheel's ({name}-{version}(-{build})?-{python}-{abi}-{platform}.whl) nor a source distribution's ({name}-{version}.tar.gz or .zip), is longer than 255 bytes, or names another project or version than the upload's form or the file's own metadata. Nothing was stored. |
| `invalid_header` | **Invalid header.** A Quader request header has an invalid value; the detail names the header. |
| `invalid_module` | **Invalid module.** The module path, the version, the zip or its go.mod is not one the go command takes: a path or a version it refuses or that is not canonical, a file outside \<module\>@\<version\>/, two names equal under case folding, a link, a file beyond its bound, or a go.mod that does not name the module; or the module is golang.org/toolchain, which is not published: the go command takes a toolchain only as the checksum database lists it, so add a remote repository of the public proxy. The detail names the file and the rule. Nothing was stored. |
| `invalid_path` | **Invalid path.** The path has an empty, "." or ".." segment, a NUL, a backslash, a control character or a bidirectional control, is not valid UTF-8, or exceeds the length limits; the member rule names which. A format's own rule of paths has no such member: the message says it. |
| `invalid_pom` | **Invalid POM.** The POM is not one Quader reads: not the XML of a project, an element of its coordinates or its parent given twice, a coordinate missing, or a property reference the POM alone does not resolve. Nothing was stored. |
| `invalid_provenance` | **Invalid provenance file.** The provenance file is not one Helm verifies: not an OpenPGP cleartext-signed message within 64 KiB, no chart name and version in its signed text, or a files entry that does not name the stored archive's SHA-256. Nothing was stored. |
| `issuer_mismatch` | **Issuer mismatch.** The issuer value of the discovery document is not exactly the configured issuer, or the ci\_issuer of an exchange names another issuer than the token's iss. |
| `issuer_not_available` | **Issuer not available to projects.** A project's mapping can be created or changed only on a CI issuer that an administrator made available to projects. |
| `login_provider_issuer_mismatch` | **Login provider of another issuer.** The login provider of the triggering user has another issuer than the CI issuer: the user IDs of two instances are unrelated numbers and would bind the job to a stranger's account. |
| `malformed_request` | **Malformed request.** The request cannot be read: unparsable JSON, a value of the wrong type, an unknown or duplicate field, or an unknown query parameter. |
| `mapping_limit_reached` | **Mapping limit reached.** The issuer holds ci.mappings.max\_per\_issuer mappings, or the project's tier holds ci.mappings.max\_per\_project mappings of the issuer. |
| `no_usable_keys` | **No usable keys.** The key set of the issuer holds no key that meets the key rules (use, key\_ops, key type, RSA of 2048 to 8192 bits). |
| `non_expiring_not_allowed` | **Non-expiring token not allowed.** Only a service-account token can be non-expiring, and only while the configuration allows it. |
| `npm_bad_publish` | **Malformed npm publish.** The publish request or its tarball is malformed or ambiguous: the envelope, the attachments, the archive rules of R-NPM-007, among them only zero padding after the archive. |
| `npm_deploy_path` | **npm deploy at the wrong path.** A file deployed through /files/ into an npm repository is a package tarball at its canonical path, \<name\>/-/\<basename\>-\<version\>.tgz; the problem's canonicalPath names the path of the tarball that was sent, when it was read. |
| `npm_invalid_name` | **Invalid npm package name.** The package name breaks the rules of R-NPM-002: an empty, "." or ".." segment, a control character, a percent sign left after decoding, more than one "/", or, for a name being published, npm's rules for new names or a look-alike of an existing name. |
| `npm_invalid_range` | **Invalid npm version range.** The version range is not accepted by node-semver. |
| `npm_invalid_tag` | **Invalid npm dist-tag.** A dist-tag is 1 to 128 characters, starts with a letter or digit and is not a valid SemVer range; the version of a tag must be a live version. |
| `npm_invalid_version` | **Invalid npm version.** The version is not a canonical SemVer 2.0.0 version without build metadata. |
| `npm_manifest_mismatch` | **npm manifest mismatch.** The manifest of the request and the package.json in the tarball disagree on name, version or an install-relevant field. |
| `npm_virtual_rev` | **npm revision of a virtual repository.** The write sent back the revision of a virtual repository's merged document, which takes no write; the message names the deployment target to run the command against. |
| `nuget_invalid_id` | **Invalid NuGet package ID.** The package ID breaks the rules of R-NUGET-003: its length, its characters or its shape. |
| `nuget_invalid_package` | **Invalid NuGet package.** The .nupkg is not a package Quader accepts: not a ZIP archive, a name or entry the archive rules refuse, a missing or repeated .nuspec at the root, a limit of nuget.archive exceeded, or a .nuspec that is not well-formed or declares a DOCTYPE. The detail names the rule. |
| `nuget_invalid_version` | **Invalid NuGet version.** The version is not a NuGet version Quader accepts: one to four numeric parts, an optional pre-release and build metadata, at most 255 bytes as given and normalized. |
| `nuget_invalid_version_range` | **Invalid NuGet version range.** The version range is not accepted: interval or minimum-version notation of NuGet.Versioning, without a floating version. |
| `nuget_v2_query_unsupported` | **NuGet v2 query not read.** The query of a NuGet v2 (OData) request holds a part Quader does not read: a function, property, operator, parameter or option no NuGet client sends, a $top above 6,000, or a $filter longer than 4 KiB or nested deeper than 32 parentheses. The message names the part. |
| `oci_digest_invalid` | **Invalid OCI digest.** A digest is sha256: followed by 64 lower-case hexadecimal digits; no other algorithm is accepted. The digest of the content does not equal the digest the request names. |
| `oci_manifest_blob_unknown` | **OCI manifest references an unknown blob.** The manifest names a config, a layer or a manifest that the repository does not hold under this image name. |
| `oci_manifest_invalid` | **OCI manifest invalid.** The manifest is not one Quader accepts: it is not valid JSON of a supported media type, it is larger than 4 MiB, it uses a digest algorithm other than sha256, it names a foreign layer (one whose bytes are outside the registry, which a client would fetch from elsewhere), or its references break the rules of the repository. |
| `oci_name_invalid` | **Invalid OCI image name.** The image name is not in the component grammar of the OCI distribution specification, or the whole name (project key, repository key and image name) is longer than 255 bytes. Upper-case letters are refused, never folded. |
| `oci_tag_invalid` | **Invalid OCI tag.** A tag matches \[a-zA-Z0-9\_\]\[a-zA-Z0-9.\_-\]{0,127}. |
| `oci_unsupported` | **OCI operation not offered.** The repository does not offer the operation: a write to a remote repository or to a virtual repository without a deployment target, or a parameter Quader does not support. |
| `ollama_digest_invalid` | **Ollama digest invalid.** The digest is not sha256: followed by 64 lower-case hexadecimal digits, or the received bytes do not hash to the digest the request names. Nothing was stored. |
| `ollama_manifest_blob_unknown` | **Ollama manifest names an unknown blob.** The manifest names a config, a layer or a child that the repository does not hold under this model at the size the manifest declares, or a child that is no model whose blobs are stored. The detail names the first. |
| `ollama_manifest_invalid` | **Ollama manifest invalid.** The manifest is not one Quader accepts: not strict JSON of a model or a model list, a type other than the two, a descriptor without a digest, a size or a media type, one digest with two sizes, more than 10,000 layers or children, a list of more than 4,095 different models or one whose models name more than 100,000 configs and layers together, a file several of them share counted for each (such a list is neither pushed nor copied), or a tag outside Ollama's grammar. |
| `outbound_path_restricted` | **Outbound path restricted.** A project Owner's remote repository takes the installation's outbound path: outboundProxy.mode direct, a sourceNetwork and privateAddresses true are an administrator's, and stay only while the url and the extra hosts do. |
| `pin_claim_not_immutable` | **Pin claim not immutable.** pin\_claims may name only the immutable ID claims of the issuer kind; a path or name claim changes on rename and transfer. |
| `pin_required` | **Pin required.** A mapping of a public CI issuer needs an equals or in leaf without ignoreCase on an immutable ID claim (project\_id, namespace\_id) at the top level of its all. |
| `policy_outside_project` | **Policy outside the project.** A project Owner's mapping may name only policies of its own project. |
| `pub_invalid_constraint` | **Invalid pub version constraint.** The version constraint is not one pub reads (any, ^1.2.3, 1.2.3, \>=1.0.0 \<2.0.0), or is longer than 1,024 bytes. The detail names the part pub does not read. |
| `pub_invalid_name` | **Invalid pub package name.** A package name has ASCII letters, digits and \_ only, starts with a letter or \_, is no reserved word of Dart in any case (async, base, dynamic, extension, factory, get, show, static, sync, typedef and when are allowed, as dart pub allows them) and has at most 64 characters. Nothing was stored. |
| `pub_invalid_upload` | **Invalid pub upload.** The upload is not the multipart/form-data form dart pub publish sends: no boundary, a form that does not read, a part file given twice or none. Nothing was stored. |
| `pub_invalid_version` | **Invalid pub version.** A version is MAJOR.MINOR.PATCH, then an optional -pre-release and +build metadata of dot-separated parts of ASCII letters, digits and -, as pub reads it (1.2.3, 2.0.0-dev.3, 1.0.0+2), and at most 128 bytes. Nothing was stored. |
| `public_issuer_required` | **Public issuer required.** An issuer whose URL is public by construction (gitlab.com) is a public issuer. |
| `repository_outside_project` | **Repository outside the project.** A project policy, a CI mapping of a project or a virtual repository of a project names a repository that is not in the project; a key that does not exist answers the same. |
| `secret_value_required` | **Secret value required.** A stored secret stays only while everything that decides where it goes stays: with another address, or a new host that receives it or that it can reach, give it again or remove it. A project Owner gives an upstream secret as a value: a secret reference is the installation's. |
| `template_invalid` | **Template invalid.** The template has a syntax error, an unknown filter or source, or a bad argument. |
| `template_unanchored` | **Template unanchored.** A template in repositories needs literal text next to every substitution, within the same part of project/key, so a claim value alone cannot select a project or a repository. |
| `unconfirmed_write_unpinned` | **Unconfirmed write unpinned.** The CI system confirms no branch protection: a write mapping pins the repository and the exact branch (and the environment where the system has one), or, where the token names no repository or branch, its identity, each with equals. |
| `unknown_group` | **Unknown group.** A mapping names a group that does not exist. |
| `unknown_login_provider` | **Unknown login provider.** The triggering user of a mapping names a login provider that auth.oidc.providers does not configure. |
| `unknown_policy` | **Unknown policy.** A mapping names a permission policy that does not exist. |
| `unknown_service_account` | **Unknown service account.** A mapping names a service account that does not exist. |
| `unpinned_write` | **Unpinned write.** A write granted through a policy or a group needs a pin on an immutable ID claim; an inline grant with ownership bind\_project is the exception on a private issuer. |
| `unprotected_write` | **Unprotected write.** A mapping that grants deploy, overwrite or delete needs the issuer's protection claim (ref\_protected for GitLab and GitHub) equals true in its top-level all, or options.allowUnprotectedRefs. |
| `unsupported_class` | **Unsupported class.** The class is unknown, or the format does not support it. |
| `upload_digest_invalid` | **Upload digest invalid.** The received bytes do not hash to the digest the closing request names. The session stays open. |
| `username_invalid` | **Invalid username.** The username does not match the name rule or is reserved. |
| `version_policy` | **Version kind not taken.** The repository takes releases only or snapshots only, and the file is of the other kind. Deploy it to a repository that takes it. |
| `vsx_invalid_name` | **Invalid extension ID.** An extension ID is \<namespace\>.\<name\>, each part 1 to 255 characters of ASCII letters, digits, \_, -, +, $ and ~, the namespace not - alone, as Open VSX accepts them; case does not matter. Nothing was asked of the upstream. |
| `vsx_invalid_package` | **Invalid extension package.** The body is not a .vsix Quader reads: no zip with extension/package.json and extension.vsixmanifest, a member that does not read, a package.json and a manifest that name another publisher, name or version, or more dependencies than an extension may name. The detail names what is wrong. Nothing was stored. |
| `vsx_invalid_platform` | **Invalid target platform.** A target platform is one Open VSX knows: universal, web, win32-x64, win32-ia32, win32-arm64, linux-x64, linux-arm64, linux-armhf, alpine-x64, alpine-arm64, darwin-x64 or darwin-arm64. |
| `vsx_invalid_query` | **Invalid extension query.** The body of extensionquery is not the JSON an editor sends: an object with filters of criteria, each criterion a filterType number and a value string, a page number and size of zero or more, and flags. The detail names what is wrong. |
| `vsx_invalid_version` | **Invalid extension version.** An extension version is a Semantic Versioning 2.0 version of at most 128 bytes, MAJOR.MINOR.PATCH without a leading v or zero and each number at most 2147483647, then an optional pre-release and build metadata, as Open VSX accepts it. |

</details>

## 401 Unauthorized

<details>
<summary>11 codes</summary>

| Code | Title and meaning |
|---|---|
| `bastion_token_invalid` | **Bastion token invalid.** The Bastion token of the request is invalid, revoked or expired. It concerns the Bastion, not the caller; a disabled registration's token stays valid. |
| `credentials_required` | **Credentials required.** The request carries no credential and anonymous access is off or does not cover it. |
| `invalid_credentials` | **Invalid credentials.** The credentials were refused. |
| `invalid_grant` | **Invalid download grant.** The grant in the URL is malformed, altered, expired, names a token that is no longer valid, or stands on a route that takes none. Ask the registry's API for the URL again. |
| `invalid_token` | **Invalid token.** The token is malformed, unknown, expired or revoked. The response does not say which; request a new token. |
| `oci_insufficient_scope` | **OCI registry token lacks the scope.** The registry token does not grant what the request needs on this image name; the challenge names the scope to ask the token service for. |
| `principal_disabled` | **Principal disabled.** The credential is valid but its owner is disabled. |
| `reauthentication_required` | **Re-authentication required.** The action mints a long-lived credential and needs a recent sign-in at the identity provider; start the re-authentication round trip and retry. |
| `security_key_required` | **Security key required.** A security key is declared for the local administrator: the sign-in needs the password and the assertion of a declared key, from POST /auth/local/challenge and the browser's security-key step. |
| `session_expired` | **Session expired.** The session cookie names a session that has ended (logout, timeout, revocation). Sign in again. |
| `unauthenticated` | **Authentication required.** The request carries no valid credential. |

</details>

## 403 Forbidden

<details>
<summary>40 codes</summary>

| Code | Title and meaning |
|---|---|
| `agent_not_allowed` | **Assistant not allowed.** The assistant's setting does not let this caller use it: a user the switch for every signed-in user and the lists of users and groups keep out, or a visitor who is not signed in while the assistant is closed to them. An instance administrator decides under Settings, Assistant. |
| `break_glass_restricted` | **Not allowed for the local administrator.** The local administrator can neither own nor create tokens nor approve command-line logins. |
| `ci_provider_sso_required` | **Single sign-on required.** GitHub shows the organization's data only after the app is authorized for its SAML single sign-on: authorize it at GitHub (authorizeUrl), then search again. |
| `ci_token_restricted` | **CI token restricted.** A CI token cannot create or rotate tokens. |
| `csrf_failed` | **CSRF check failed.** A cookie-authenticated request that changes state needs the X-CSRF-Token header of the session and a same-origin Origin or Sec-Fetch-Site. |
| `deb_members_unreadable` | **Debian members unreadable.** The index of a virtual Debian repository is one for every caller, so reading it needs read without package restriction on every member. |
| `delegate_action_not_held` | **Action not held.** A manager of a project's policy grants and takes away only the actions it holds in that policy itself, never manage: only the project's Owners name managers. |
| `delegate_own_entry` | **Own entry.** A manager of a project's policy does not add, change or remove the entry of itself or of a group it is a member of: a manager never changes its own rights. |
| `delegate_policy_fixed` | **Fixed for a manager.** A manager of a project's policy changes who is in it and nothing else: its name, description and repositories are changed by the project's Owners. |
| `derivation_exceeds_parent` | **Derivation exceeds the presenting token.** A token created with a token must not outlive or outrank it. |
| `endpoint_read_only` | **Endpoint is read-only.** This endpoint serves content under exposure rules and takes no writes; deploy through the default endpoint. |
| `external_cannot_issue` | **External users issue no credentials.** An external user issues no technical token, no new secret of one and no CI mapping: what it issued could read every internal repository, which the user does not read. An Owner or an administrator who is not external issues it. |
| `forbidden` | **Forbidden.** The credential is valid but the operation is not permitted. |
| `go_not_verified` | **Go module version not verified.** The remote repository's checksum policy is require, and its checksum database has not verified the stored version, so Quader hands out neither its .zip nor its .mod. Someone who may fill the repository's cache downloads the version once through the repository's Go address (go mod download \<module\>@\<version\>), which has it checked. Where the remote names no checksum database, set it first. |
| `go_sumdb_not_relayed` | **Checksum database not relayed.** This repository does not relay the checksum database the go command asked for, to this caller or at all. The go command would otherwise ask the database itself, past Quader: set GOSUMDB as the repository's client setup shows, and name your organization's module prefixes in GONOSUMDB. |
| `local_login_disabled` | **Local login disabled.** The local administrator is disabled or has no password configured. |
| `malware_found` | **Malware found.** Quader's malware scan found a signature of ClamAV in the stored bytes, and no instance auditor released them. The problem names the signature and the date of the signature database; the response is never cached. |
| `malware_not_checked` | **Not checked for malware.** Only checked artifacts can be downloaded here, and the malware scan could not check these bytes (too large, past a limit, encrypted, or the scans failed). An instance auditor can release them on the page Malware under Security audit. The response is never cached. |
| `malware_weakening_refused` | **Malware setting cannot be weakened.** The write would switch the repository's setting malware.onlyChecked off. That needs the capability repositories:write-config or vulnerabilities:triage; a project Owner's manageRepositories does not carry it. |
| `name_reserved` | **Name reserved.** The action is granted, but the name is new and lies under a reservation of the repository, and the caller is none of its owners and holds no manage on it; an owner of the reservation or a holder of manage publishes it, or adds the caller to the reservation. |
| `non_expiring_restricted` | **Non-expiring token restricted.** Only an administrator may create a non-expiring service-account token. |
| `not_admitted` | **Path not admitted.** The path does not match the repository's include patterns, or matches an exclude pattern. |
| `not_allowed_in_repository` | **Not allowed in this repository.** The delivery rules of the remote repository do not deliver this package or version: a rule blocks it, or the repository delivers only what is allowed. The answer's text says where to ask for it, except through a Bastion, where it says only what was refused and why; a person who may set the repository's rules can allow it. |
| `outside_delegation` | **Outside the delegation.** A mapping of a delegation's tier pins one of the delegation's repository or tenant IDs at the top level of its condition, grants inline only, on repositories the delegation's selectors cover and with its actions, and within its lifetime bound; errors\[\] names every member outside it. |
| `outside_own_rights` | **Outside your own rights.** A Maintainer of a project writes the project's CI mappings within its own rights: every inline grant on repositories and with actions it holds itself (a pattern, a class or a template only with actions it holds on every repository of the project), policies only where it holds what they give on every repository of the project. It replaces and deletes only a mapping that is within them; errors\[\] names every member outside. |
| `package_owned_by_other_owner` | **Package owned by another owner.** The action is granted, but the package name, or another spelling the format takes for the same name, is owned and the caller is none of its owners and holds no manage on it; an owner or a holder of manage adds the caller as an owner. |
| `pat_not_allowed` | **Personal tokens not allowed.** Personal tokens are restricted to members of the configured groups. |
| `populate_not_permitted` | **Populate not permitted.** The caller may read the remote repository but not bring new content into its cache: the repository's cacheFillAction is not granted, the request came with the session cookie, or the endpoint does not fill caches. What the cache holds is still served, but for a Go version that the policy require holds back until the checksum database has verified it: a request that may fill the cache has it checked. |
| `project_anchors_disabled` | **Project trust anchors switched off.** An administrator has not allowed project owners to add trust anchors for their project (the switch of the admin page Signatures). Stored project anchors stay listed and do not apply. |
| `read_only` | **Read-only.** The address serves downloads and accepts no uploads: a Bastion refuses every write, and the detail names no other address. |
| `rpm_members_unreadable` | **RPM members unreadable.** The metadata of a virtual RPM repository are one merge for every caller, so reading them needs read without package restriction on every member. |
| `session_required` | **Session required.** The operation is taken only by a person signed in in the browser: a connected account's access, which is sealed with the session's cookie, the approval of a command-line login, making or showing again a link to a stored file, and a turn of the assistant. A personal access token, a service-account token or a CI token never reaches it. |
| `shadowing_withheld` | **Shadowing names withheld.** The change would let a virtual repository answer for names from other members than today, and a repository that you are not shown holds at least one of them. Quader names a package only to a caller who reads it in the repository that holds it or who administers that repository, and nobody confirms a name they were not shown, so confirmShadowing does not help. shadowed and unchecked list the names you are told, which may be none. Nothing was stored. An Owner of the project of those repositories or an administrator can make the change. |
| `shadows_remote_package` | **Shadows a remote package.** The first publish or copy of this package name into a local repository would replace, for the clients of the virtual repositories that contain it, a package that a remote repository serves. A holder of manage on the package decides that; otherwise a holder of manage claims the name on the repository first. A name the repository holds only as copies of versions a remote repository fetched has no first publish yet. Nothing was stored. |
| `signature_not_verified` | **Signature not verified.** The repository serves only artifacts with a verified signature, and no signature of the artifact's publisher or build that a trust anchor of the repository accepts covers it. The member reason says why: missing, untrusted, not\_chosen, invalid, blocked or not\_checked. The response is never cached. |
| `signature_weakening_refused` | **Signature setting cannot be weakened.** The write would switch the repository's setting signatures.onlyVerified off or accept more trust anchors. That needs the capability repositories:write-config or vulnerabilities:triage; a project Owner's manageRepositories does not carry it. |
| `visibility_level_restricted` | **Visibility level restricted.** The installation restricts this visibility level to administrators (restrictedLevels of the visibility settings). A level an object already has may be kept and lowered; choosing it anew needs security-settings:write. The problem names the level at its member in errors. |
| `vulnerability_blocked` | **Download blocked by a finding.** Quader refuses the version: a malicious-package finding is open, or a triager blocked a finding of it in this repository. The problem names the advisory and the finding; a dismissal lifts it. Through a Bastion it names the advisory alone and links no page. The response is never cached. |
| `vulnerability_data_missing` | **Advisory data missing.** The repository sets onMissingData block and the advisory data of the version's ecosystem was never imported completely, so the version cannot be evaluated. The response is never cached. |
| `vulnerability_weakening_refused` | **Vulnerability settings cannot be weakened.** The write would switch the scanning of the repository off, stop it matching public advisories, stop blocking malicious versions or stop blocking on missing data. That needs the capability repositories:write-config or vulnerabilities:triage; a project Owner's manageRepositories does not carry it. |

</details>

## 404 Not Found

<details>
<summary>21 codes</summary>

| Code | Title and meaning |
|---|---|
| `apk_no_keys` | **No apk keys.** A remote apk repository serves no keys: its clients trust the upstream's keys, which Alpine's and OpenWrt's images already hold. The keys of a local or a virtual repository are below its own -/keys/. |
| `apk_not_found` | **Not an apk path.** The path is not one of an apk repository: \<path\>/\<arch\>/\<name\>-\<version\>.apk with zero to six directories above the architecture directory, an index of an architecture directory (APKINDEX.tar.gz, Packages.adb), or -/keys/. |
| `catalogue_not_found` | **Not found upstream.** The upstream of this remote repository does not have a package of this name. Check the name's spelling as the format writes it. |
| `catalogue_not_indexed` | **Not in the indexes read.** None of the package indexes Quader has read of this upstream lists a package of this name; the upstream may list it in an index Quader has not read yet. |
| `content_not_found` | **Content not found.** No content the caller may read has the SHA-256 a deploy by checksum named; the client uploads the file with its body. |
| `deb_no_upstream_keys` | **No upstream keys.** The remote Debian repository has no deb.upstreamKeys, so it has no public keys to serve. |
| `deb_not_in_release` | **Not in the stored Release.** The path is not listed by the stored release document of the remote repository's suite. |
| `not_a_token` | **Not a token.** The request is not authenticated by a token. |
| `not_cached_offline` | **Not cached while offline.** The remote repository is offline (its own mode or the global switch) and the path is not in its cache; Quader sends no request. A 404, not a 5xx, because the operator decided the item is not available here. |
| `not_found` | **Not found.** The resource does not exist or is not visible to the caller. |
| `nuget_unknown_path` | **NuGet path not served.** The path is no resource of the repository's NuGet v3 feed or v2 feed. The message names the v3 service index and the v2 feed of the repository, one of which a client uses as its source URL. |
| `oci_blob_unknown` | **OCI blob unknown.** No blob with this digest is stored under this image name of the repository. |
| `oci_manifest_unknown` | **OCI manifest unknown.** No manifest or tag of this name and reference is stored in the repository. |
| `oci_name_unknown` | **OCI repository or image name unknown.** The repository does not exist, is not an OCI repository, or the caller may not see it; the answer is the same for all three. |
| `ollama_blob_unknown` | **Ollama blob unknown.** No blob with this digest is stored under this model, or the digest is not sha256: followed by 64 lower-case hexadecimal digits. |
| `ollama_manifest_unknown` | **Ollama manifest unknown.** No manifest of this model is stored under the tag or the digest, or the tag is outside Ollama's grammar. |
| `ollama_name_unknown` | **Ollama model unknown.** The path names no model of an Ollama repository: the name is outside Ollama's grammar (a namespace of letters, digits, \_ and -, a model of those and ., each at most 80 characters), the path is none of the registry's routes, or the repository does not exist or is not visible to the caller. |
| `repository_disabled` | **Repository disabled.** The repository is disabled and takes no part in resolution, download or deploy; the management API still works. |
| `repository_not_found` | **Repository not found.** No repository has the requested key. |
| `rpm_not_found` | **Not an RPM path.** The path is not one of an RPM repository: a package \<path\>/\<file\>.rpm, a root's repodata/\<file\>, or signing-key.asc at the top. A directory or file name is 1 to 255 letters, digits and .\_+~^- that start with a letter, a digit or \_. A remote also answers it for a file of its upstream it does not serve: one below repodata/ that the folder's repomd.xml does not name, or one that is neither a key file nor .treeinfo or .discinfo. |
| `upload_unknown` | **Upload unknown.** The upload session does not exist, has expired, is finished, or belongs to another principal, repository or name. |

</details>

## 405 Method Not Allowed

<details>
<summary>3 codes</summary>

| Code | Title and meaning |
|---|---|
| `method_not_allowed` | **Method not allowed.** The resource does not support the method; see the Allow header. |
| `no_deploy_target` | **No deployment target.** The virtual repository has no deployment target, so it takes no deploys. |
| `npm_class_not_writable` | **npm repository is not writable.** The repository class takes no writes; publish to a local repository or to the deployment target of a virtual repository. |

</details>

## 409 Conflict

<details>
<summary>163 codes</summary>

| Code | Title and meaning |
|---|---|
| `agent_anonymous_unavailable` | **Assistant for visitors unavailable.** Visitors who are not signed in can use the assistant only while the default endpoint admits requests without a credential (endpoints.default.auth.anonymous). |
| `agent_off` | **Assistant off.** No model endpoint and model are set, so the assistant is off. An instance administrator sets them under Settings, Assistant. |
| `agent_turn_running` | **Assistant turn running.** The user's previous turn still runs, in this window or another; a user's turns run one at a time. Ask again once it has ended: a turn ends within 120 seconds. |
| `already_delivered` | **Already delivered.** The repository's delivery rules deliver this package or version; there is nothing to ask for. |
| `already_exists` | **Already exists.** A resource with this key or name exists already. |
| `already_queued` | **Already queued.** A download of this version is waiting or running in the repository's queue; the answer names its row. |
| `already_released` | **Already released.** A release already passes the blob; withdraw it first to grant another. |
| `already_synced` | **Already kept in sync.** The repository keeps this package or sub-section in sync already; the answer names the sync. Change its bounds instead. |
| `anchor_exists` | **Trust anchor exists.** An anchor with this key exists in the scope. Choose another key, or change the existing anchor. |
| `anchor_limit_reached` | **Trust anchor limit reached.** The project holds 32 trust anchors, the most a project holds; remove one first. |
| `anchor_managed` | **Trust anchor managed.** The anchor is shipped with Quader or declared in the Helm configuration: its material cannot be changed or removed through the API. A shipped anchor can only be switched off and on; an anchor of the Helm configuration changes there. |
| `ansible_version_exists` | **Collection version exists.** The version is stored in the repository with other bytes. A version is immutable: publish the changed collection under a new version. |
| `ansible_version_tombstoned` | **Collection version deleted.** The version was deleted and its number is not accepted again until an administrator clears its tombstone. |
| `apk_directory_full` | **apk directory is full.** With this package the indexes of its directory would hold more than Quader itself reads of one directory. The limit is Quader's own and no setting raises it. The detail names the directory, the index and the limit: delete packages the directory no longer needs, or publish into another directory. Nothing was changed. Of a virtual repository it is the answer for a Packages.adb that all its members together would make larger than that file's format holds; its packages stay served. |
| `apk_package_exists` | **apk package exists.** The directory holds this name and version with other bytes, or has it in the trash. A package's bytes never change, since a client's index names them: publish it under a new -r\<n\>, or delete or restore the stored one. |
| `assignment_builtin` | **Built-in rule.** A built-in rule can be changed, not deleted. |
| `assignment_exists` | **Rule exists.** This place has a rule for this caller already; change that rule instead. |
| `assignment_limit_reached` | **Rule limit reached.** The project and its repositories hold 1,000 rules of the download limits, the most they may hold together; delete a rule first. |
| `auto_join_admin_conflict` | **Auto-join conflicts with an administration role.** A group with an administration role binding cannot be an auto-join group. |
| `auto_join_member_conflict` | **Auto-join conflicts with a project membership.** A group that is a member of a project cannot be an auto-join group. |
| `bastion_base_url_unknown` | **Bastion base URL unknown.** No base URL the Bastion's deployments reported within the last 24 hours is an entry of server.additional\_base\_urls, or the address asked for is not one of them; add the Bastion's base URL there, and the snippets are rendered on it. |
| `block_ended` | **Block ended.** The block of the caller has ended already. |
| `block_exists` | **Signer already blocked.** A block of this signer exists. Lift it first to block it with another reason. |
| `break_glass_immutable` | **The local administrator is immutable.** The local administrator cannot be changed, disabled or deleted through the API, holds no login identity and joins no group; it is set in the Helm configuration. |
| `cache_delete_running` | **Cache deletion running.** A deletion of the repository's cache is queued or running; the extension job names it. Wait for it to end, or read its job. |
| `cargo_name_taken` | **Crate name taken.** The repository holds a crate whose name differs from the publish's only by case or by - and \_: one crate per canonical name. Publish under the spelling the detail names. Nothing was stored. |
| `cargo_version_exists` | **Crate version exists.** The crate version is published with another .crate, is in the trash, or was published with another .crate and deleted; build metadata is ignored. A published version is never replaced, since every Cargo.lock that uses it pins its checksum: publish a new version. |
| `certificate_in_use` | **Client certificate in use.** Remote repositories name the client certificate; the member repositories names them. Choose another certificate in their settings first. |
| `checksum_mismatch` | **Checksum mismatch.** A checksum declared for a file differs from the digest Quader computed of its content; the members path, algorithm, declared and computed name the file and both digests. A checksum file uploaded after its file is not stored; one uploaded before its file refuses that file's upload, and nothing is stored. Correct the checksum or the file and upload again. |
| `ci_host_unknown` | **No host for the CI job.** The CI snippet names a host for the token exchange and one for each repository, each an endpoint that serves it and takes CI tokens (endpoints.\<name\>.auth.tokenTypes with cit, boundTokensOnly off); no such endpoint can be named to the caller. |
| `ci_provider_app_only` | **Connect through the app.** The provider connection has an app registration: connect through it instead of pasting a token. |
| `ci_provider_token_only` | **Connect with a token.** The provider connection has no app registration: paste a token with read access instead. |
| `cleanup_run_active` | **Cleanup run active.** A run of this cleanup rule is queued or running; the answer names it. Wait for it to end, or stop it. |
| `composer_too_many_versions` | **Too many Composer versions.** The package holds 20,000 versions, the most its metadata document lists. Delete versions it no longer needs, or upload under a new package name. Nothing was stored. |
| `composer_version_exists` | **Composer version exists.** The package holds this version with an archive of other bytes; 1.2.0 and v1.2.0 are one version. A stored version is never replaced, since every composer.lock that installs it pins its shasum: upload a new version. |
| `conan_not_cached` | **Conan revision not cached.** The remote repository the revision is copied from lacks a file its manifest names, and could not fetch it, or the upstream no longer has it. The message names the file, and for a failed fetch why it failed, whether it was the upstream, the connection or Quader itself, and whether copying it again can help. Otherwise read it through the remote first (conan download \<reference\> -r \<remote\>), or copy the folder of another recipe revision alone. |
| `conan_recipe_missing` | **Conan recipe revision missing.** A binary is of use only with its recipe revision, which the repository does not hold: restore the recipe revision from the trash can first, or copy the folder of the recipe revision with its binaries. The binary stays where it was. |
| `conda_file_exists` | **Conda file exists.** The channel holds this file with other bytes, or has it in the trash. A published file never changes, since a lock file pins its sha256: publish the change with a new build number, or delete or restore the stored file. |
| `conda_name_full` | **Conda package is full.** With this file the package's list in its subdir, its shard, would hold more than Quader itself reads of one shard: 64 MiB or 2,000,000 values. The limit is Quader's own and no setting raises it. The detail names the package, the subdir and the limit: delete builds that are no longer needed, for example by a cleanup rule. Nothing was stored. |
| `conflict` | **Conflict.** The request conflicts with the current state of the resource. |
| `connect_required` | **Connect the account.** This sign-in holds no access to the account at the provider, or the provider no longer accepts it: connect the account again (startUrl), or paste a token where the connection has no app. |
| `connection_unavailable` | **Connection unavailable.** The connection to the object store is failing on the replica that answered (its circuit is open, or the probe could not be written), so no test link was made. Try again when the connection works; the System page shows its state. |
| `cran_name_taken` | **R package name taken.** The repository holds a package whose name differs from the upload's only by case: one spelling per name, so that two packages never meet in one directory of a case-insensitive file system. Upload under the spelling the detail names. Nothing was stored. |
| `cran_version_exists` | **R package version exists.** The directory holds this version with other bytes, in the trash, or as a version R holds equal (1.0-2 and 1.0.2). An uploaded file never changes: upload a new version. |
| `database_repository_invalid` | **Database repository invalid.** vulnerabilities.images.database.repository names a repository that does not exist, is not of the format oci, or is virtual; every run of vuln-sync-trivy-db fails until it names a local or remote OCI repository, and the database in use stays in force. |
| `database_repository_off` | **Database repository switched off.** The repository the image scanning's database comes from is disabled; every run of vuln-sync-trivy-db fails until it is enabled, and the database in use stays in force. |
| `deb_filename_conflict` | **Debian file name conflict.** Another version of the package has the same file name (versions that differ only by their epoch). |
| `deb_index_full` | **Debian index is full.** With this package an index of the suite would list more than Quader itself reads of one index: 500,000 packages or 1 GiB of control data, those of the architecture and of all together. The limit is Quader's own and no setting raises it. The detail names the suite, the component, the architecture and the limit: remove packages the suite no longer needs for good (a file in the trash still counts), or publish into another suite or component. Nothing was stored. |
| `deb_version_exists` | **Debian package version exists.** The package, version and architecture are stored with other bytes. A package file is immutable: delete the file first, or upload the changed package under a new version. |
| `delivered` | **Delivered.** The repository's delivery rules deliver the version, so it is not held for examination and is not discarded. Remove it as any cached item, or block it first. |
| `endpoint_not_configured` | **Endpoint not configured.** The endpoint is not in endpoints of the Helm configuration; its exposure rules can be read and deleted, not created or replaced. |
| `exposure_rule_limit_reached` | **Exposure rule limit reached.** The endpoint holds 1,000 exposure rules, the most it may hold; delete a rule first. |
| `finding_not_confirmed` | **Finding not confirmed.** blocked is set on a confirmed finding only; confirm the finding first. |
| `finding_resolved` | **Finding resolved.** The finding is resolved by Quader: no stored version is affected any longer, or the damaged copy was written again, found again or deleted. A person cannot change it; a vulnerability finding returns to its earlier status when the match returns. |
| `generated_item` | **Generated item.** The item is generated by Quader from the repository's rows; it is never written, deleted, copied or moved by a client. |
| `go_not_cached` | **Go module version not cached.** The remote repository the module version is copied from has cached its .mod or its .zip, not both: the go command fetches a version's .mod alone to resolve the module graph. Download the version through the remote first (go mod download \<module\>@\<version\>), or copy it from a repository that holds it whole. |
| `go_path_confused` | **Module path differs only by case.** The repository holds a module whose path differs from the publish's only by case. A module path is its identity, case and all, and two paths a person reads as one are refused: publish under the held module's path. |
| `go_version_exists` | **Go module version exists.** The module version is published with other files, is in the trash, or was published with other files and deleted. A published version is never replaced, since every go.sum that uses it pins its h1: hashes: publish a new version. |
| `helm_name_confused` | **Chart name differs only by case.** The repository holds a chart whose name differs from the upload's only by case. A chart's name is its identity, case and all, and two names a person reads as one are refused: publish under the held chart's name. |
| `helm_provenance_exists` | **Helm provenance file exists.** The chart version holds its provenance file already. A provenance file is published once per version: publish a new version to sign it again. |
| `helm_provenance_unavailable` | **Helm provenance file unavailable.** The chart version is copied out of a remote repository that holds no provenance file of it and did not get it, so whether the chart is signed is not known. A chart is not copied without the signature it may have. The message says why the fetch failed, whether it was the upstream, the connection or Quader itself, and whether copying it again can help. |
| `helm_version_exists` | **Helm chart version exists.** The chart version is published, is in the trash, or was published with other bytes and deleted. A published chart version is never replaced, since clients and Chart.lock files hold its digest: publish a new version. |
| `idempotency_in_progress` | **Idempotent request in progress.** The first request with this Idempotency-Key has not finished. Retry after the Retry-After period; the retry replays its outcome. |
| `identity_already_linked` | **Identity already linked.** The subject at the provider's issuer is linked to another user; an identity belongs to one user. |
| `index_read_failed` | **Index read failed.** A read of this level's index failed within the last hour; the answer names that row and why it failed. Fix the cause, or try again explicitly with again set; otherwise a read of the level starts again after retryAt. |
| `issuer_managed_by_configuration` | **Issuer managed by the Helm configuration.** The issuer is declared in config.ci.issuers of the Helm configuration and applied by quader migrate; change or remove it there. Its mappings stay writable. |
| `key_ring_incompatible` | **Key ring incompatible.** A live replica lacks a key that is active elsewhere or referenced by a sealed value. |
| `last_owner` | **Last owner.** Removing the only owner of a package would leave it without one; add the new owner first, or release the name with release=true (needs manage). |
| `malware_not_enabled` | **Malware scanning off.** config.malware.enabled is false in the Helm configuration: no verdict is made, so there is nothing to scan again. |
| `managed_by_config` | **Managed by the Helm configuration.** The value is set in the Helm configuration and cannot be changed through the API; change it there. |
| `managed_by_product` | **Managed by the product.** The object, or the member, belongs to the product: the project upstream and its repositories are maintained by Quader. Nothing is created, moved or deleted there, and the project holds no members, policies, service accounts or CI mappings. An administrator switches a well-known repository on and off, sets its level, its address and its account through the operations of /api/v1/upstream-repositories, and the settings that narrow what it serves through its document. In a 422 the code stands at each member the request may not change. |
| `managed_by_scim` | **Managed by SCIM.** The object is owned by the identity provider and cannot be changed here. |
| `mappings_outside_delegation` | **Mappings outside the delegation.** The change of a delegation would leave mappings of its tier outside its new bounds; the problem lists them in mappings. Change or delete them first. |
| `mappings_unpinned` | **Mappings unpinned.** The issuer change would leave mappings that pin none of the issuer's pin\_claims where the pin rules require one (pin\_required on a public issuer, unpinned\_write on a private one), or would make public an issuer that has an every-job mapping; the problem lists them in mappings. Pin them, or delete them, first. |
| `mappings_widened` | **Mappings widened.** The policy change would give CI mappings that the policy or one of its groups lists deploy, overwrite or delete that their save rules refuse (pin\_required, unprotected\_write, unpinned\_write), or an every-job mapping anything but read (every\_job\_read\_only); the problem names those the caller may read in mappings. Change the mappings first, or leave the policy as it is. |
| `maven_file_exists` | **Maven file exists.** The file is stored with other bytes, or was stored with other bytes and removed. A release file never changes, since every client keeps it for good once it read it, and neither does a snapshot build's file: deploy a new version or a new build. |
| `mirror_off` | **Mirror off.** The remote repository runs in mode pullThrough, so it has no mirror to run. Set remote.mode to mirror first. |
| `mirror_pass_running` | **Mirror pass running.** A pass of the repository's mirror is queued or running; the extension job names it. Wait for it to end, or read its job. |
| `mirror_pass_too_soon` | **Mirror pass too soon.** The last pass of the mirror ended a short while ago; the extension until names when a pass may be requested again. |
| `mirror_paused` | **Mirror paused.** The mirror is paused (remote.mirror.paused); resume it with a PATCH of the repository before requesting a pass. |
| `mirror_rate_limited` | **Mirror rate limited.** The upstream asked the mirror to wait and the wait is not over; the extension until names its end. Request the pass again after it. |
| `mirror_repository_invalid` | **Mirror repository invalid.** mode repository names a repository that is not a generic local repository; every run fails until the configuration names one. |
| `not_described_yet` | **Not described yet.** The version is copied out of a remote repository that has not yet read from the cached file what a copy stores of it (an npm package's manifest and README, a Debian package's control data); it reads it in the background. The refusal asked for that read, so the same copy passes in a moment: copy the version again. |
| `not_retryable` | **Not retryable.** Only a failed or cancelled row of the download queue can be retried; this row is waiting, running or done. |
| `nothing_to_release` | **Nothing to release.** The blob's verdict is pending or clean: a release is for infected, unscannable and failed content only. |
| `npm_stale_rev` | **npm revision is stale.** Another write changed the package after the document was read; read it again with ?write=true. |
| `npm_version_exists` | **npm version exists.** The version was published before. A name and version are never accepted again with other bytes. |
| `npm_version_unpublished` | **npm version unpublished.** The version was unpublished and is never accepted again; publish a new version. |
| `nuget_package_missing` | **NuGet package missing.** A symbol package is of use only with the package of its version, which the repository does not hold: restore the package from the trash can first. The symbol package stays where it was. |
| `nuget_symbol_package_exists` | **NuGet symbol package exists.** The version holds a symbol package with other bytes. Symbols must match the binaries of the immutable package, so a symbol package is never replaced: push the package and its symbols under a new version. |
| `nuget_version_deleted` | **NuGet version deleted.** The version was removed from the repository and its number is never accepted again, whatever the bytes. Push the package under a new version. |
| `nuget_version_exists` | **NuGet version exists.** The version is stored in the repository with other bytes. A version is immutable: push the changed package under a new version. |
| `nuget_version_reserved` | **NuGet version reserved.** A restore of a backup reserved the number of this version for the package that was published after the backup's snapshot. Only that package, byte for byte, is accepted; any other build needs a new version. |
| `oci_not_cached` | **OCI image not cached.** The remote repository the image is copied from has not cached every item the image needs: a platform's manifest, a layer or a signature no client pulled through it. Pull the image through the remote first, or copy it from a repository that holds it whole. |
| `oci_referenced` | **OCI blob referenced.** A manifest that stays still names the blob or the manifest; delete the tag or the manifest that names it first. |
| `offline` | **Repository offline.** The remote repository is offline (its own mode or the global switch): the upstream catalogue sends no request to its upstream. A document the repository has stored is still shown. |
| `offline_by_configuration` | **Offline by the configuration.** proxy.global\_offline is on in the configuration, so no remote repository contacts its upstream whatever the runtime switch says; the API cannot switch it off. Remove the key from the configuration first. |
| `ollama_not_cached` | **Ollama model not cached.** The remote repository the tag is copied from has not cached every item the model needs: a list's child, a config or a layer no client pulled through it. Pull the tag through the remote first, or copy it from a repository that holds it whole. |
| `ollama_referenced` | **Ollama blob or model referenced.** The blob or the model is named by a manifest of the same model that stays; delete the tag or the list that names it first. |
| `package_exists` | **Package exists.** A package of this name was created again since its versions went to the trash; delete it first to restore them. |
| `path_conflict` | **Path conflict.** A path names a file or a folder, never both: the deploy would put a file below an existing file, or a file or folder where the other kind exists. |
| `policy_limit_reached` | **Policy limit reached.** A project holds at most 500 permission policies, with at most 5,000 package and path patterns in all of them together. Delete a policy, or merge patterns, first. |
| `pom_coordinates` | **POM coordinates differ from the path.** The groupId, artifactId and version of the POM, its parent's applied, are not those of the path it is deployed to. The detail names both. Deploy the POM at its own coordinates. |
| `predecessor_running` | **Replaced installation still runs.** An installation that a restore replaced still writes its sign of life on this installation's object store, and once deletions resume the orphan sweep would delete what it uploads. Stop it, then resume deletions once its last sign is 10 minutes old. |
| `priority_taken` | **Priority taken.** Another mapping of the same tier has this priority; priorities are unique per tier. |
| `profile_builtin` | **Built-in profile.** A built-in profile cannot be deleted. |
| `profile_immutable` | **Profile Unlimited.** The figures of the profile Unlimited stay empty. |
| `profile_in_use` | **Profile in use.** A rule or a project's maximum names the profile; change them first. |
| `project_not_empty` | **Project not empty.** The project still has repositories (also ones being deleted), service accounts or CI mappings; unassign the repositories and delete the accounts and the CI mappings first. |
| `property_set_in_use` | **Property set in use.** The property set is assigned to repositories; the member repositories names them. Remove it from them first. |
| `proxy_default_taken` | **Default already taken.** Another outbound proxy is the default for a scope the request names; the member defaults names it per scope. Take the default from it first. |
| `proxy_in_use` | **Outbound proxy in use.** Remote repositories name the outbound proxy; the member repositories names them. Choose another proxy in their settings first. |
| `pub_name_taken` | **Pub package name taken.** The repository holds a package whose name differs from the publish's only by case: one spelling per name. Publish under the spelling the detail names. Nothing was stored. |
| `pub_version_exists` | **Pub version exists.** This version of the package is published with other bytes, is in the trash, or was deleted within 90 days with other bytes; or it equals a published version in pub's order (1.0.0-01 and 1.0.0-1). A published version never changes, since every pubspec.lock that uses it holds its SHA-256: publish a new version. |
| `public_not_allowed` | **Public level not allowed.** The default endpoint admits no request without a credential (endpoints.default.auth.anonymous is false), so no visibility level can be set to public. |
| `pypi_file_exists` | **PyPI file exists.** A file of this name is stored, or was stored and deleted, with other bytes. A file never changes: publish a new version, or a new build number of a wheel, to replace it. |
| `pypi_page_stale` | **PyPI project page stale.** The release is copied out of a remote repository whose stored page of the project is older than the remote's metadata period (cache.metadataTtlSeconds) and could not be renewed, so whether the upstream yanked the release since is not known, and it is not copied. The message says why the page was not renewed and whether copying again can help; its fetch says whose failure it was: the upstream's, the connection's or Quader's own, such as a remote that is offline. |
| `reindex_running` | **Reindex running.** A rebuild of the repository's derived metadata is queued or running; the detail names the job. |
| `repository_enabled` | **Repository enabled.** The cache of a remote repository is deleted only while the repository is disabled, a well-known registry while it is switched off: a repository that serves fetches what a client asks for again. Disable it first. |
| `repository_in_use` | **Repository in use.** An object of the project still references the repository: a virtual repository's members, pin rules or deployment target, a project policy, or a CI mapping. Remove the references, then move it. |
| `repository_limit_reached` | **Repository limit reached.** The project holds 1,000 repositories, the most a project holds; delete one first, or use another project. |
| `repository_not_distributed` | **Repository not distributed.** The Bastion named for the client setup does not distribute the repository, so it would refuse every read of it; the project's Owner chooses the Bastion in the repository's settings first. |
| `repository_referenced` | **Repository referenced.** Virtual repositories list this repository as a member or deployment target; delete with detach=true or remove the references first. |
| `role_binding_managed_by_configuration` | **Role binding managed by the Helm configuration.** The binding is declared in config.authz.role\_bindings of the Helm configuration and is applied by quader migrate; remove it there. |
| `rpm_depth_conflict` | **Folder depth conflict.** The folder depth cannot change to this value: packages lie above it, two packages of one name, epoch, version, release and architecture would share a root, the folders joined to one root would list more than Quader reads of one root, or the roots hold attached documents (comps.xml, modules.yaml, updateinfo.xml), which belong to the roots of the depth they were uploaded at. The detail says which. An upload that a change of the depth overtook is refused too: upload it again. |
| `rpm_nevra_exists` | **RPM package exists in the root.** Another path of the same metadata root holds a package of this name, epoch, version, release and architecture; one root lists each once. The detail names the path: delete that package, or publish a new release. |
| `rpm_package_exists` | **RPM package exists.** The path holds a package with other bytes, or has one in the trash. A package's bytes never change, since the metadata name its digest: publish it under a new release, or delete or restore the stored one. |
| `rpm_root_full` | **RPM folder is full.** With this package the metadata of its root would hold more than Quader itself reads of one root. The limit is Quader's own and no setting raises it. The detail names the folder, the list and the limit: delete packages the folder no longer needs, or publish into another folder. Nothing was stored. |
| `rubygems_name_taken` | **Gem name taken.** The repository holds a gem whose name differs from the push's only by case: one spelling per name. Push under the spelling the detail names. Nothing was stored. |
| `rubygems_version_exists` | **Gem version exists.** The file of this name, version and platform, or the build of this version for this platform and Ruby, is published with other bytes, is in the trash, or was deleted within 90 days with other bytes; or the version equals a published one in RubyGems' order (1.0 and 1.0.0). A published file never changes, since every Gemfile.lock that uses it holds its checksum: publish a new version. |
| `rule_disabled` | **Rule disabled.** The cleanup rule is disabled: it can be previewed, edited and deleted, but a run that changes content needs it enabled. |
| `security_key_not_declared` | **No security key declared.** No security key is declared for the local administrator, so there is no challenge to answer; sign in with the password alone. |
| `service_account_limit_reached` | **Service account limit reached.** The project holds 1,000 service accounts, those of its repositories included, the most a project holds; delete one first. |
| `session_exhausted` | **Upload session exhausted.** The upload session sealed as many segments under its data key as one key may; it is aborted. Start the upload again. |
| `shadowing_unconfirmed` | **Shadowing not confirmed.** The change would let a virtual repository answer for names from other members than today: a configuration change lets local packages answer before what a remote member serves or another repository claims; switching on a registry lets it answer beside the local packages; removing or narrowing a claim, or deleting the repository that holds it, lets the other members answer for the names it kept. shadowed lists them and unchecked the names Quader could not check against the remote members; uncheckedLate counts those of them a remote member did not answer in time, which the same change sent again in a moment may check, uncheckedFailed those of a remote member that refused the request or whose answer could not be used, which stay unchecked until its connection is mended, and uncheckedUnsettled those of a remote member whose index was not read in time. A remote member that the same change creates, whose upstream settings it changes, or for which it writes a credential value, is not asked: store the settings first, a new remote repository by creating it alone, then send the rest of the change again without them. uncheckedUnsaved counts the unchecked names of such a member; another upstream address of a remote member that takes part asks this way for every name in front of it. Nothing was stored. Send the same change again with confirmShadowing set to the answer's confirmation to make it; it covers these names in front of the same members and those confirmed before, a name not listed before is asked for again, and each name is then audited. |
| `sign_reopened` | **Sign opened again.** The open sign on the Bastion has another opening than firstAt names: it was closed and opened again since it was read, or firstAt was not sent as it was read. Nothing was closed; read the registration again and send its firstAt unchanged. |
| `signature_limit_reached` | **Signature limit reached.** The version holds 16 signatures, the most it takes; remove one first. |
| `signatures_not_enabled` | **Signatures off.** config.signatures.enabled is false in the Helm configuration: no signature is detected or checked. |
| `signing_identity_announced` | **Signing identity announced.** Another signing identity is announced and becomes current within the announce period; upload or import the next one after the switch. |
| `signing_identity_exists` | **Signing identity exists.** The certificate is the certificate of a stored signing identity. |
| `signing_identity_managed` | **Signing identity managed by the Helm configuration.** The Helm configuration names Quader's signing identity (signing.identity.existingSecret or signing.identity.certManager): it changes there, and uploads, key requests and removals are refused while it names one. |
| `signing_identity_not_previous` | **Signing identity not previous.** Only a previous signing identity can be retired. |
| `signing_identity_pending` | **Signing key pending.** A signing key is pending: upload the certificate the CA issued for its request, or discard it first. |
| `signing_key_in_use` | **Signing key in use.** The current or the announced signing identity has the same key: retiring this certificate would withdraw nothing. Replace the current identity with one of a new key first. |
| `signing_key_known` | **Signing key known.** The fingerprint is known to a repository in some state; a key is never imported twice. |
| `signing_key_state` | **Signing key state.** The operation does not apply to the repository's keys in their state: a next key exists already, there is no next key to promote, or the key is not next or withheld. |
| `signing_no_pending_key` | **No signing key pending.** No signing key is pending: create a signing key first, then upload the certificate the CA issued for its request. |
| `snapshot_checksum_without_file` | **Snapshot checksum without its file.** A checksum file was sent by a snapshot's -SNAPSHOT name, and the newest build your earlier files of that name opened holds no file it can belong to. Quader stamps a file sent by that name as a build's and checks its checksum files against it: send the file first, then its checksum files. |
| `support_bundle_collecting` | **Support bundle still collecting.** The support bundle still waits for parts of its replicas; read it again and download it once its state is ready, partial or failed. |
| `sync_cancelled` | **Sync run cancelled.** An operator cancelled the job of the sync run. It is not counted as a failure of the source; the records written before the cancel stay, and the next run of the ecosystem finishes their alias groups. |
| `sync_running` | **Sync running.** The sync's previous run still has downloads that wait or run; the answer names it. Run it again once that run has ended. |
| `technical_token_active` | **Technical token active.** The technical token has a live secret; rotate it instead of issuing a new one. |
| `technical_token_limit_reached` | **Technical token limit reached.** The service account holds the maximum number of technical tokens, ended ones included; delete one first. |
| `terraform_key_in_use` | **Terraform signing key known.** The key is known to a Terraform repository in some state; a key is imported once, so a retired key never comes back. |
| `terraform_key_state` | **Terraform signing key state.** The operation does not apply to the repository's keys as they are: a next key exists already, or the key named is not the next key. |
| `terraform_no_next_key` | **No next Terraform signing key.** The repository has no next signing key to re-sign with or to promote. |
| `terraform_resign_incomplete` | **Provider versions not re-signed.** Provider versions the repository serves have no signature by the next key yet, so promoting it would leave them without a signature by the primary key. Re-sign with the next key, wait for the job, and promote then. The detail names the number. |
| `terraform_version_deleted` | **Terraform version deleted.** The version was deleted and its number is never accepted again, whatever the bytes: lock files and pipelines may pin it. Publish under a new version. |
| `terraform_version_exists` | **Terraform version exists.** The version is stored with other bytes. A version is immutable: publish the changed module under a new version. |
| `token_already_issued` | **Token already issued.** The secret of this request was issued by an earlier identical request and is not shown again. |
| `token_limit_reached` | **Token limit reached.** The principal holds the maximum number of active tokens; revoke one first. |
| `upstream_retired` | **Upstream retired.** Quader no longer offers this well-known repository, so it is not switched on. A virtual repository that lists it keeps it as a member that takes no part; remove it from the members. |
| `vsx_version_exists` | **Extension version published.** The repository holds this version for this target platform with other bytes, or holds it in the trash: a published .vsix is never replaced. Publish a new version, or restore the one in the trash. |

</details>

## 412 Precondition Failed

<details>
<summary>2 codes</summary>

| Code | Title and meaning |
|---|---|
| `authz_epoch_unknown` | **Authorization epoch unknown.** Quader-Authz-Min-Epoch names an epoch the database has not reached. Stop sending that epoch and read the changed object again. |
| `precondition_failed` | **Precondition failed.** A conditional request header did not match. |

</details>

## 413 Request Entity Too Large

<details>
<summary>8 codes</summary>

| Code | Title and meaning |
|---|---|
| `attestations_too_large` | **Attestations too large.** The upload's field attestations is longer than 256 KiB. An upload carries at most 8 attestations of together 256 KiB. Nothing was stored. |
| `deb_control_too_large` | **Debian control data too large.** The package's control data has more fields, or is larger, than a repository's index can list. The detail names the bound. |
| `npm_too_large` | **npm request too large.** A limit of the publish is exceeded (the body, the tarball, the unpacked size, the entry count, the package.json, or 100 times the packed bytes and 64 MiB unpacked), one of an unpublish (the document, the number of its versions), or one of an audit body (npm.audit.maxBodySize as sent, ten times that decompressed, the number of names and versions). |
| `oci_size_invalid` | **OCI content too large.** The manifest exceeds a size limit of the registry. |
| `ollama_size_invalid` | **Ollama content too large.** The manifest is larger than 4 MiB, the manifests of the models a list names are together larger than 64 MiB, or the blob or the repository's quota exceeds a size limit. |
| `payload_too_large` | **Payload too large.** The request body exceeds the permitted size, or it is JSON with more values than the operation reads: 100,000 for most. |
| `upload_too_large` | **Upload too large.** The upload session would receive more than its bound or than the length its start declared; the message names the bound and the setting that raises it. The session is aborted. |
| `vsx_query_too_large` | **Extension query too large.** The body of extensionquery is past one of its bounds: 64 KiB, 10 filters, 1,024 criteria in a filter, a page size of 1,024, a value of 511 characters. The detail names the bound. |

</details>

## 415 Unsupported Media Type

<details>
<summary>1 code</summary>

| Code | Title and meaning |
|---|---|
| `unsupported_media_type` | **Unsupported media type.** The request body has a content type the endpoint does not accept. |

</details>

## 416 Requested Range Not Satisfiable

<details>
<summary>2 codes</summary>

| Code | Title and meaning |
|---|---|
| `range_not_satisfiable` | **Range not satisfiable.** The Range header asks for bytes beyond the end of the file; Content-Range: bytes \*/\<size\> says how long it is. |
| `upload_invalid` | **Upload out of order.** The chunk does not start at the number of bytes the session has received, or another request holds the session; the Range header names the bytes received. A chunk whose range the format cannot read is refused with 400. |

</details>

## 421 Misdirected Request

<details>
<summary>1 code</summary>

| Code | Title and meaning |
|---|---|
| `misdirected_request` | **Misdirected request.** The host of the request is not one this endpoint answers for. Send the request to the endpoint that serves the host, on a new connection. |

</details>

## 422 Unprocessable Entity

<details>
<summary>87 codes</summary>

| Code | Title and meaning |
|---|---|
| `ansible_invalid_archive` | **Invalid collection archive.** The upload is not a collection archive Quader accepts: not a gzip-compressed tar archive, a link, a path that leaves the archive, a MANIFEST.json or FILES.json that is missing or inconsistent with the archive, or a bound crossed. The detail names the rule. |
| `ansible_invalid_name` | **Invalid collection name.** A namespace or a collection name is 1 to 64 characters of a-z, 0-9 and \_, does not start with \_ and contains a letter. Upper case is refused, never folded. |
| `ansible_invalid_version` | **Invalid collection version.** A collection version is a semantic version 2.0.0 of at most 128 characters. |
| `ansible_path_mismatch` | **Path does not match the archive.** The file name of the upload names another collection or version than the archive's MANIFEST.json. |
| `apk_arch_mismatch` | **apk architecture mismatch.** An apk package goes into the architecture directory it names, or into any directory when it is noarch. Nothing was stored. |
| `apk_name_mismatch` | **apk file name mismatch.** An apk package is uploaded to \<path\>/\<arch\>/\<name\>-\<version\>.apk, its file name the name and version its .PKGINFO or package info names. Nothing was stored. |
| `apk_package_invalid` | **Invalid apk package.** The file is not an apk package Quader reads: a v2 package of gzip members (at most eight signatures, then the control part with a .PKGINFO naming pkgname, pkgver, arch and datahash, then the data part whose SHA-256 is datahash) or a v3 package (an ADB file of the schema pckg, whose data are the files it lists, each with the size and the hash the list names). The detail names what failed. |
| `ci_provider_token_rejected` | **Token rejected by the provider.** The provider did not accept the token: it is unknown, expired or lacks read access to the user's account. |
| `claim_groups_on_public_issuer` | **Groups from a claim on a public issuer.** On a public CI issuer anyone can create a group under any free path and join it, so a claim proves no membership: groups from a claim need an issuer with public\_issuer false, and an issuer whose mappings take groups from a claim does not become public; the problem lists them in mappings. |
| `composer_archive_mismatch` | **Composer archive does not match its path.** The composer.json of the archive names another package than the path it is uploaded to, or a version that does not normalize to the path's. The detail names both. Upload the archive at \<name\>/\<version\>.zip of its own package and version. Nothing was stored. |
| `composer_invalid_archive` | **Invalid Composer archive.** The archive is no zip Quader reads, holds no composer.json at its root or in its only top-level directory, or its composer.json is no JSON object of at most 1 MiB, has a member Composer refuses or would be too long as an entry of the package's document. The detail names the member and Composer's reason. Nothing was stored. |
| `composer_invalid_constraint` | **Invalid Composer version constraint.** The version constraint is not one Composer reads (^1.2, ~1.2.0, \>=1.0 \<2.0, 1.0 - 2.0, 1.\* \|\| 2.\*), or is longer than 1,024 bytes or has more than 64 alternatives. The detail names the part Composer does not read. |
| `composer_invalid_name` | **Invalid Composer package name.** A package name is \<vendor\>/\<package\> in lower case: letters, digits and the separators Composer allows (one of \_ . - between words, -- too in the package part), at most 214 bytes, not ending in .json, and neither part a reserved device name (nul, con, prn, aux, com1 to com9, lpt1 to lpt9). A name with an upper-case letter is refused with the name Composer suggests. Nothing was stored. |
| `composer_invalid_version` | **Invalid Composer version.** The version is not one Composer normalizes (1.2.0, v1.2, 1.0.0-beta.1, 1.2.3-p1, 2026.12.18, dev-main, 2.x-dev), or it or its normalized form is longer than 256 bytes. Nothing was stored. |
| `content_refused` | **Content refused.** The package content has a structure Quader does not read: duplicate names, link entries, a document type declaration, names two readers would resolve differently, an archive entry that is encrypted or that the archive describes in two ways, or a document that is not well-formed. A pub remote answers it with 502 for an upstream's archive Quader refuses by a rule: the detail names the entry and the rule, and nothing is stored. A failed download has this code whenever a reader or a rule of Quader's refuses what the upstream sent, also where the client was answered with a code of the format. |
| `copy_not_supported` | **Copy not supported.** The target repository's format keeps rows of its own beside its files and has no copier yet, so nothing is copied or moved into it; the detail says what the copy would have to write. Publish the package there with the format's client, or copy it into a generic repository. |
| `cran_invalid_package` | **Invalid R package.** The file is not an R package Quader reads: an archive that does not read, a tar with extension headers (pack the package with R's own tools and shorten its long paths), more than one top directory, no DESCRIPTION in it that R's rules read with a Package that is the top directory and a Version, an encoding other than UTF-8, latin1 and latin2, a binary without Built, or a member whose size or sum is not the one SHA256 or MD5 names. The detail names the member. Nothing was stored. |
| `cran_wrong_path` | **R package at the wrong path.** The path is not the file's: R reads a package at \<dir\>/\<Package\>\_\<Version\> with the extension of its kind, a source package below src/contrib/ and a binary below the directory of the R version, OS type and platform its Built names. The detail names the path it belongs at. Nothing was stored. |
| `deb_invalid_archive` | **Invalid Debian package archive.** The upload is not an ar archive in the layout of deb(5), its control archive does not read, or a bound of the archive is crossed. The detail names what failed. |
| `deb_invalid_control` | **Invalid Debian control file.** The control file breaks the strict syntax Quader copies into its indexes, or a required field is missing or outside its grammar. The detail names the field. |
| `deb_unsupported_compression` | **Unsupported control archive compression.** The control archive is compressed with a method other than none, gzip, xz or zstd. |
| `deb_upstream_keys_required` | **Upstream keys required.** A mirror needs deb.upstreamKeys to verify the releases it keeps. |
| `default_above_maximum` | **Default above maximum.** A default lifetime must not exceed its maximum. |
| `encrypted_key_unsupported` | **Encrypted key not supported.** The private key of the client certificate is protected by a password; upload it unencrypted (PKCS #8, PKCS #1 or SEC 1). Quader seals it at once. |
| `export_too_large` | **Export too large.** The export would exceed vulnerabilities.export.max\_rows; narrow the filter. |
| `hex_invalid_package` | **Invalid Hex package.** The tarball is not a Hex package Quader reads: no tar of VERSION 3, CHECKSUM, metadata.config and contents.tar.gz, a CHECKSUM that is not the members' checksum, a metadata.config whose terms do not read, a contents.tar.gz the client would not unpack, a new name outside hex.pm's rule or reserved, a version with build metadata, an app that is no application's name, or a requirement Hex does not read; or a documentation that is no gzipped tar the client unpacks. The detail names what is wrong. Nothing was stored. |
| `hex_version_exists` | **Hex version published.** The repository holds this version with other bytes, or holds it in the trash: a published version is never replaced, with replace=true too. Publish a new version, or restore the one in the trash. |
| `hex_wrong_path` | **Hex tarball at the wrong path.** A tarball is deployed at tarballs/\<name\>-\<version\>.tar of its own name and version, and published at api/packages/\<name\>/releases of its own name. The detail names the path it belongs at. Nothing was stored. |
| `huggingface_too_many_refs` | **Too many branches and tags.** A Hugging Face model or dataset holds at most 10,000 branches and tags, and the new name or the restore from the trash would bring it above that. Delete branches or tags it no longer needs, then try again. Nothing was changed. |
| `idempotency_key_reused` | **Idempotency key reused.** The Idempotency-Key was used before with another method, route, query, precondition or body. Use a new key for a different request. |
| `invalid_figure` | **Invalid figure.** A figure of a rule or a profile is not a whole number of at least 1, or empty for unlimited; a burst needs its rate and is at least the rate. |
| `invalid_name` | **Invalid name.** The name is not a package name of the repository's format. Write it as the format's clients name it; a pattern belongs in a section rule. |
| `invalid_pattern` | **Invalid pattern or selector.** A package-name pattern, path pattern or repository selector has invalid syntax or exceeds the limits of R-AUTHZ-005. |
| `invalid_query` | **Invalid search text.** The search text is shorter than two characters or longer than 512 characters. |
| `invalid_scope` | **Invalid scope.** The token scope has an unknown field or action, an unknown endpoint, or exceeds the size limits. |
| `invalid_ttl` | **Invalid lifetime.** Give ttlSeconds (at least 60, or 0 for a non-expiring service-account token) or expiresAt, not both, and at least 60 seconds ahead. |
| `invalid_version` | **Invalid version.** The version is not one the repository's format can read. Write it as the format's clients name it; a range is not a version. |
| `invalid_who` | **Invalid caller of a rule.** The rule names a caller that a rule of this place cannot name. |
| `key_mismatch` | **Key does not match.** The private key of the upload is not the key of its leaf certificate, the first certificate of the bundle. |
| `limit_above_maximum` | **Limit above maximum.** A figure of a project's or a repository's rule is above what the instance gives the caller and above the project's maximum; errors names each figure with its cap. |
| `login_registry_not_found` | **Login registry not found.** npm's web login was started at an address that names no enabled npm repository the approver can see, so no token is made for it. Cancel the login, correct the registry address in the client's configuration and log in again. |
| `mirror_unbounded` | **Mirror unbounded.** A mirror of the format's well-known upstream needs a bound: a scope (remote.mirror.include) whose patterns each have a literal prefix, or remote.mirror.maxBytes. Until it has one it is neither saved nor run. |
| `not_a_package` | **Not a package.** The format refuses content that is not one of its packages: a deploy of another file than a package, or a copy from a repository of another format than the generic one or the target's own. |
| `not_applicable` | **Not applicable.** The operation does not apply to a repository of this class or format, or to what the request names in it; the message says which take it. |
| `pick_not_supported` | **Cannot be picked.** The tokens of the issuer's CI system carry no claim for what was picked, so it cannot become a pin. |
| `principal_not_allowed` | **Principal not allowed.** A Bastion registration holds no grant, role, ownership or group membership: it owns Bastion tokens only. Nor can anonymous or authenticated be named in a policy, a role binding, a membership or an owner record: a visibility level opens content to everyone or to every internal user. |
| `project_account_not_groupable` | **Project service account cannot join a group.** A service account of a project is no group member: a group's grants would reach the project's account. |
| `property_subtree_too_large` | **Too many items below the path.** A recursive change of properties covers more items than storage.properties.max\_recursive\_items allows; nothing changed. The members items and limit give the count and the bound: change a smaller folder, or ask the administrator to raise the bound. |
| `property_values_exceeded` | **Too many property values.** After the change an item would hold more property values than storage.properties.max\_values\_per\_item allows; nothing changed. The members path and limit name the item and the bound. |
| `pub_invalid_archive` | **Invalid pub archive.** The package archive is not one Quader reads: not a gzip-compressed tar, anything but zero padding after it, a path used twice, outside the package or with \\ or :, a link that leaves the package, an entry below a link, a hard link, more than 10,000 entries, or no pubspec.yaml at its root of at most 256 KiB that Dart's YAML reader reads as one mapping with a name and a version as strings, within 100,000 nodes, a nesting of 32, an anchor used 64 times, scalars of 64 KiB and 1 MiB of JSON, without a key given twice or that is no string and without a number JSON cannot hold. The detail names the entry and the rule. Nothing was stored. |
| `read_timed_out` | **Not read in time.** Quader's reader did not get through the file within its time. A file a remote repository stores carries this code as its mark: it is served as the upstream sent it, its details are missing, and Quader reads it once more within a day and then with each release. A copy of its version into a local repository is refused with upload\_would\_be\_refused. No answer has the code of its own: an upload that is not read in time is refused with the code of its format, and so is a remote's file that is not stored; another attempt reads it again. |
| `rename_not_supported` | **Rename not supported.** The format cannot copy a version under another name or version: its files name them. Leave package and version out to copy the version as it is. |
| `reserved_name` | **Reserved name.** The name is reserved: a route of the collection uses it as a literal path segment, or the format's clients read a repository key of that name as a part of the protocol. |
| `reserved_property` | **Reserved property.** The key is below a namespace Quader or a format writes (quader., npm., and the like): such a property is shown and never written by a client. The members key and namespace name it; choose a key outside the reserved namespaces. |
| `role_not_allowed` | **Role not allowed.** System roles are bound to users, groups and service accounts only; never to anonymous, authenticated or CI identity mappings. |
| `rpm_document_invalid` | **Invalid attached document.** The file is not of the kind its name says: comps.xml is XML whose root element is comps, updateinfo.xml XML whose root element is updates, modules.yaml YAML documents of the kinds modulemd, modulemd-defaults, modulemd-obsoletes and modulemd-translations; each at most 16 MiB and placed directly in a root. The detail names what failed. Nothing was stored. |
| `rpm_file_name` | **RPM file name mismatch.** An RPM package is uploaded under the file name rpm gives it, \<name\>-\<version\>-\<release\>.\<arch\>.rpm of its header, so that the path names the package. The detail names the file name to use. Nothing was stored. |
| `rpm_malformed` | **Malformed RPM package.** The file is not an RPM package Quader reads: a lead with the magic of an RPM package, a signature header and a header within their bounds, as rpm writes them, and metadata entries of a size every reader of the repository takes. The detail names what failed. Nothing was stored. |
| `rpm_name_invalid` | **Invalid RPM package name.** The package's header names no valid package name: letters, digits and .\_+- that start with a letter or a digit, at most 255 bytes. Nothing was stored. |
| `rpm_path_depth` | **Package above the folder depth.** The repository indexes a package in the root at its folder depth (rpm.depth): a package goes into a directory at that depth or below it. The detail names the depth. Nothing was stored. |
| `rubygems_deploy_path` | **Wrong path for the gem.** A .gem deployed through /files/ belongs at the path a push gives it: gems/\<name\>-\<version\>\[-\<platform\>\].gem, for a build for one Ruby with the beginning of its SHA-256 in place of the platform. The detail names the path. Nothing was stored. |
| `rubygems_invalid_gem` | **Invalid .gem.** The .gem is not one Quader reads: not a tar of metadata.gz, data.tar.gz and an optional checksums.yaml.gz with their .sig files, a link, a directory, an extension header, a name used twice, more than 16 entries, a metadata.gz beyond 1 MiB or 4 MiB unpacked, YAML with a tag other than RubyGems' own classes, an alias, a nesting, a scalar or a node count beyond its bound, a merge key or a key given twice, a field of the wrong type, the platform current, a date before 1900, or a checksum in checksums.yaml.gz that differs from the entry. The detail names the entry and the rule. Nothing was stored. |
| `rubygems_invalid_name` | **Invalid gem name.** A gem name has ASCII letters, digits, ., - and \_ only, holds a letter, does not start with ., - or \_, and has at most 128 characters. A gem's file name must also read as that gem: foo-1.0-universal-darwin in version 20 is refused, since foo-1.0-universal-darwin-20.gem reads as version 1.0 of foo. The detail names the rule. Nothing was stored. |
| `rubygems_invalid_platform` | **Invalid gem platform.** A gem's platform is ruby, or a platform such as x86\_64-linux or arm64-darwin that starts with a letter and is written as RubyGems writes it in a file name. Nothing was stored. |
| `rubygems_invalid_push` | **Invalid gem push.** The push is not one Quader reads: a multipart form without one part gem, or an attestations part that is not a JSON array of at most 16 Sigstore bundles of at most 64 KiB each. Nothing was stored. |
| `rubygems_invalid_requirement` | **Invalid gem requirement.** A requirement is one of =, !=, \>, \<, \>=, \<= or ~\> (= when none is given) and a gem version. The detail names the dependency. Nothing was stored. |
| `rubygems_invalid_version` | **Invalid gem version.** A gem version starts with a digit and has parts of ASCII letters and digits separated by dots, a - read as .pre., as Gem::Version reads it, and at most 128 characters, without blanks. Nothing was stored. |
| `signature_invalid` | **Signature invalid.** The posted signature is no OpenPGP signature within the bounds, names no issuer fingerprint, or does not match the content it signs. |
| `signing_key_mismatch` | **Certificate for another key.** The certificate's public key is not the key of the pending certificate request. |
| `signing_key_unsupported` | **Unsupported signing key.** The key kind's import rules refuse the key: for an OpenPGP key, it is not an unprotected or passphrase-protected EdDSALegacy (Ed25519) or RSA key of at least 3072 bits that can sign, has no expiry, was not created in the future and has no signing subkeys. |
| `status_not_settable` | **Status not settable.** The status resolved is set by Quader only. |
| `subject_or_email_required` | **Address or subject required.** The provider has a public issuer, where anyone chooses a username: its first sign-in claims a pending link only by a verified address equal to the user's. Give the user's e-mail address, or the subject of the identity, which links it at once. |
| `target_path_fixed` | **Target path fixed.** A copy into a repository of the source's own format takes each version at its own path, which the format's layout names; leave target.path out or name the source's path. A version is renamed only where its format can rename it. |
| `terraform_checksums_mismatch` | **SHA256SUMS does not match the upload.** The uploaded SHA256SUMS of a provider version names a file that was not uploaded, names one twice, gives a file another SHA-256 than its bytes have, or leaves out an uploaded zip. The detail names the line. Nothing was stored. |
| `terraform_invalid_archive` | **Invalid Terraform archive.** The upload is not a module archive or a provider version Quader accepts: for a module neither a zip archive nor a gzip-compressed tar archive, a link (pack the files the links name: tar -h, zip without -y), a device, an absolute name or one that leaves the archive, or no \*.tf, \*.tf.json, \*.tofu or \*.tofu.json at the archive's root; for a provider a part that is no file of the version, a zip without the provider's executable at its root, or a manifest without protocol versions. The detail names the rule. Nothing was stored. |
| `terraform_invalid_docs` | **Invalid Terraform provider documentation.** The archive of a provider's documentation is not one Quader reads: not a gzip-compressed tar archive, an entry that is a link, a device, an absolute name or one that leaves the archive or is nested too deep, or no page of docs/ (or of the legacy website/docs/) in it. The detail names the rule. Nothing of the publish was stored. |
| `terraform_invalid_name` | **Invalid Terraform module address.** A module namespace or name is 1 to 64 ASCII letters, digits, - and \_, starting and ending with a letter or a digit; a target system is 1 to 64 lower-case letters and digits. |
| `terraform_invalid_version` | **Invalid Terraform version.** A version is a semantic version 2.0.0 of at most 128 characters without build metadata; a leading v of an upload is dropped. |
| `terraform_key_unsupported` | **Unsupported Terraform signing key.** The key is not an unprotected or passphrase-protected RSA key of at least 3072 bits that can sign, has no expiry, was not created in the future and has no signing subkeys: the keys Terraform from 1.5 and OpenTofu verify. |
| `too_many_rules` | **Too many rules.** The repository holds the most delivery rules it may (proxy.delivery.max\_rules), or 100 section rules. Remove rules, or allow a section instead of many packages. |
| `too_many_syncs` | **Too many syncs.** The repository keeps as many downloads in sync as it may (proxy.downloads.max\_syncs\_per\_repository). Remove a sync first, or keep a sub-section in sync instead of many packages. |
| `ttl_exceeds_maximum` | **Lifetime exceeds the maximum.** The requested lifetime is above the maximum for the token type; Quader does not clamp it. |
| `upload_would_be_refused` | **Upload would be refused.** A file of the version is one an upload into the target would refuse, so the copy refuses the version as well and stores nothing of it. The detail names the file and the reason the upload gives. A remote repository keeps serving the file as its upstream sent it. |
| `upstream_terms_required` | **Upstream terms not confirmed.** The upstream's provider attaches terms to its use, and the write would let the remote use it: a switch-on, a create, or a change of the URL onto the provider's host. The member terms names their url, note and version, preset the preset they come from. Nothing was stored. Read the terms, and send the same write again with termsAccepted set to their version to confirm them; the confirmation is audited. |
| `validation_failed` | **Validation failed.** The request was read and one or more of its values are refused: errors names each field, query parameter or header with the rule it breaks. |
| `virtual_cycle` | **Virtual repository cycle.** The virtual repository at the pointer contains, directly or through its own virtual members, the virtual repository being saved; a virtual repository never contains itself. |
| `virtual_too_deep` | **Virtual repositories nested too deep.** Through the virtual member at the pointer, more virtual repositories would stand inside each other than repositories.max\_virtual\_depth allows. |

</details>

## 428 Precondition Required

<details>
<summary>1 code</summary>

| Code | Title and meaning |
|---|---|
| `precondition_required` | **Precondition required.** The operation needs an If-Match header carrying the ETag the client loaded, or \* to overwrite deliberately. |

</details>

## 429 Too Many Requests

<details>
<summary>16 codes</summary>

| Code | Title and meaning |
|---|---|
| `address_blocked` | **Address blocked.** The address was blocked for sending too many refused requests; retry after the Retry-After. |
| `agent_limit_reached` | **Assistant limit reached.** The user's turns or tokens of the UTC day are spent. The budget returns at the next UTC midnight, which Retry-After names; an instance administrator sets the budgets. |
| `auth_timeout` | **Authentication timeout.** Too many failed authentications came from this address; unverified credentials are refused until the Retry-After has passed. |
| `break_glass_locked` | **Local administrator locked.** Too many failed local logins; the account is locked until the Retry-After period has passed or an administrator unlocks it. |
| `caller_blocked` | **Caller blocked.** The caller was refused so often that it is blocked for a while; the Retry-After period is what remains of the block. |
| `catalogue_budget_exhausted` | **Catalogue budget used up.** The upstream catalogue's requests of this repository or of this person within the last minute reached their bound, or the upstream rate limits Quader. Try again after the Retry-After period; an answer from the catalogue's cache costs nothing. |
| `ci_provider_rate_limited` | **Provider rate limit.** The provider limits the requests of this account; try again after the time it names (retryAt, Retry-After). |
| `cleanup_queue_full` | **Cleanup queue full.** As many cleanup runs of the project, or of the instance-wide rules, wait as cleanup.queue\_size allows. Try again once runs have ended. |
| `download_limit_reached` | **Download limit reached.** A download limit of the caller (bytes an hour or a day) is used up; nothing was downloaded. The members figure, limit, windowSeconds and retryAfterSeconds name it; retry after the Retry-After period. |
| `download_queue_full` | **Download queue full.** The repository's download queue holds as many waiting downloads as it may (proxy.downloads.max\_waiting\_per\_repository). Wait until rows finish, or cancel some. |
| `pending_checksums_limit` | **Too many pending checksum files.** The caller has uploaded 10,000 checksum files in this repository whose files have not arrived. Upload the files, or retry after the Retry-After period, when the oldest of them have expired. |
| `rate_limited` | **Too many requests.** Retry after the period in the Retry-After header. |
| `too_many_parallel_transfers` | **Too many parallel transfers.** The caller has as many transfers running as its limit allows; a pull or an install holds several. Retry after the Retry-After period. |
| `too_many_requests` | **Too many open requests.** You hold the most open requests you may in this repository (proxy.delivery.open\_requests\_per\_person). Withdraw one, or wait for a decision. |
| `upload_staging_limit` | **Upload staging limit.** The caller's open upload sessions stage the most bytes one caller may stage across every repository (storage.uploads.max\_staged\_bytes); finish or cancel an upload, or retry after the Retry-After period. |
| `upstream_limit_reached` | **Upstream limit reached.** The caller's or the repository's budget of fetches from the upstream is used up; what is cached can still be downloaded. The members name the figure; retry after the Retry-After period. |

</details>

## 500 Internal Server Error

<details>
<summary>3 codes</summary>

| Code | Title and meaning |
|---|---|
| `blob_unreadable` | **Stored copies damaged.** Every stored copy of the file is damaged in Quader's storage, through no fault of the client or of an upstream: an administrator restores it, or it is uploaded again. A remote repository fetches it again from its upstream instead. A copy or a move of such a file is refused with the same code. |
| `internal` | **Internal error.** The server failed in a way the client cannot fix. Quote the request ID when reporting it. |
| `sync_panicked` | **Sync run panicked.** The sync run stopped on an internal fault of the worker; the log of the worker holds it. The records written before the stop stay; the next run of the ecosystem finishes their alias groups. |

</details>

## 501 Not Implemented

<details>
<summary>8 codes</summary>

| Code | Title and meaning |
|---|---|
| `ansible_not_implemented` | **Ansible Galaxy operation not implemented.** The operation is part of the Galaxy API and is not served by this build of Quader yet. |
| `bastion_not_implemented` | **Bastion operation not implemented.** The operation is part of the Bastion work and is not built in this release yet. |
| `ci_not_implemented` | **CI operation not implemented.** The process that answers runs without a part of the CI federation that the operation needs. Nothing was changed. |
| `deb_not_implemented` | **Debian operation not implemented.** The operation is part of the Debian repository protocol and is not served by this build of Quader yet. |
| `not_implemented` | **Not implemented.** The operation is defined but not implemented by this build of Quader yet. |
| `npm_audit_unavailable` | **npm audit not available.** The audit endpoint is not available for this repository: no remote of it forwards, it may not contact its upstream, or the endpoint does not allow it; npm 6's audit endpoints always answer it. |
| `npm_not_implemented` | **npm operation not implemented.** The operation is part of the npm protocol and is not implemented by Quader. |
| `nuget_not_implemented` | **NuGet operation not implemented.** The operation is part of the NuGet v3 protocol and is not served by this build of Quader yet. |

</details>

## 502 Bad Gateway

<details>
<summary>47 codes</summary>

| Code | Title and meaning |
|---|---|
| `agent_model_failed` | **Model endpoint failed.** The model endpoint refused the call, failed, did not answer in time or sent more than Quader reads in one turn or in one event of it. The detail names its status or the cause; an instance administrator tests the endpoint under Settings, Assistant. |
| `apk_identity_mismatch` | **Upstream package mismatch.** The upstream answered a package file that is not the one its signed index names for that file name, or one that is no whole apk package: one Quader cannot read, or a v3 package whose files are not those its own list names. The detail says which. Nothing was stored. |
| `apk_upstream_signature_invalid` | **Upstream index not signed.** The upstream's apk index is not signed by a key of apk.upstreamKeys of the remote repository. Nothing was stored; a copy stored before is served until it expires while the keys verify it. Add the upstream's key to apk.upstreamKeys if it changed its key: the next request then fetches the index again. |
| `archive_digest_mismatch` | **Advisory archive digest mismatch.** The MD5 of the downloaded archive differs from the digest the source announced; the previous data stays in force. |
| `archive_limit` | **Advisory archive refused.** The archive is not a valid zip archive, or it crossed a bound of the archive as a whole (entries, declared or inflated size, names); the previous data stays in force. |
| `archive_too_large` | **Advisory archive too large.** The advisory archive is larger than its source's max\_archive\_size (vulnerabilities.sources.osv, or vulnerabilities.images.database for the image scanning's database, whose layer's declared size is checked before it is fetched); the previous data stays in force. |
| `bad_gateway` | **Bad gateway.** A Bastion could not get an answer for the request (a connect or TLS error, or an unmarked 5xx of a proxy before the installation it serves); its answer names no party. |
| `catalogue_answer_too_large` | **Upstream answer too large.** An answer of the upstream exceeds a bound of the catalogue or a smaller one of its format (the document's size, the time of a call, the entries of a page); the detail names the bound. Quader does not read it for browsing. |
| `ci_provider_unavailable` | **Provider unavailable.** The provider did not answer or answered with an error. Try again; the detail names the call and the status. |
| `database_missing` | **Database not in its repository.** The repository the image scanning's database comes from does not hold the image at the tag of this release: a local repository before the push, a remote whose upstream answers 404 or whose patterns refuse the name, or a manifest without a layer of the database's media type. The database in use stays in force. |
| `deb_index_mismatch` | **Index does not match the release.** The index file the upstream served does not have the hash and size the stored release names. |
| `deb_release_invalid` | **Invalid upstream release.** The upstream's release document is malformed, too old, dated too far ahead or beyond a bound. One past its Valid-Until carries the reason valid\_until\_passed and the date in validUntil; if the upstream is an archive that no longer changes, deb.acceptExpiredReleases takes it, and its signature is still checked. |
| `deb_upstream_signature_invalid` | **Upstream signature invalid.** The upstream's release document is not signed by a key of deb.upstreamKeys that was valid then and now. With deb.acceptExpiredKeys, for an archive that no longer changes, a key that has expired since counts for what it signed while it was valid. A stored release that no current key verifies, or that was past its Valid-Until when deb.acceptExpiredReleases was switched off, is not served either, nor is a file of its directory, until the upstream has one that verifies. |
| `egress_denied` | **Egress denied.** The address policy of the outbound client refuses the upstream address. |
| `foreign_host_denied` | **Foreign host denied.** The upstream document points, or the upstream redirects, to a host that is neither the upstream origin nor an entry of the remote repository's extraHosts; Quader did not send a request. |
| `hex_upstream_unverified` | **Hex upstream not verified.** A file of the upstream did not pass the check a Hex remote makes before it stores one: no key of hex.upstreamRootKeys or hex.upstreamPublicKey signed it, a key list is older than one read before or has expired, the answer carries no proof that it is current, or the file names another package or repository. The detail names the file and what is wrong. Nothing was stored; what the remote stored before is still served. |
| `insecure_redirect` | **Insecure redirect.** The upstream sent a request from https to http, by a redirect or by a URL in its metadata, which Quader refuses. |
| `npm_invalid_upstream_document` | **Invalid npm upstream document.** The upstream package document failed validation and was not stored. |
| `nuget_invalid_upstream_document` | **Invalid NuGet upstream document.** The upstream answered a NuGet metadata request (version list, registration index or page) with a document that is not what the request promises. The previous copy, if any, is kept and served. |
| `outbound_proxy_tls_failed` | **Outbound proxy TLS failed.** The outbound proxy the remote repository's connections take ended its own TLS connection with an alert, or its certificate is not trusted. The failure does not count toward the upstream's circuit. An administrator checks the outbound proxy's settings. |
| `rpm_upstream_signature_invalid` | **Upstream metadata not signed.** No key of rpm.upstreamKeys of the remote repository verifies the root's repomd.xml with its repomd.xml.asc, and no pair a key verified is stored for the root. Nothing was stored. Add the upstream's key to rpm.upstreamKeys if it signs with a new one; the detail names the key its signature names. |
| `shrink_refused` | **Advisory data would shrink too much.** A full sync would delete more than max\_shrink of the stored records; the previous data stays in force. A manual run with acceptShrink overrides it once. |
| `source_network_unavailable` | **Source network unavailable.** This replica has no interface address inside the remote repository's sourceNetwork, so it does not connect to the upstream. The failure does not count toward the circuit; another replica may have such an address. |
| `terraform_module_source_refused` | **Terraform module source not served.** A remote repository's upstream names a location for the module version that Quader does not fetch (a local path, a getter neither client has, an address that names no archive, a single compressed file, a credential over HTTP without TLS to another host than the remote's own upstream), or the source refused the fetch (a private repository or bucket the remote has no access to, a Mercurial server that offers no archive). Quader never hands a client a location outside it, so the version cannot be installed through Quader. The detail names the location's form and why. Give the remote access to the source in its advanced settings, publish the module into a local repository, or ask its author for an archive or a Git repository the remote can reach. |
| `terraform_upstream_unverified` | **Terraform upstream release not verified.** A remote repository could not verify a provider version of its upstream: the signature over SHA256SUMS does not verify with the keys the upstream returned, SHA256SUMS does not name the zip with the SHA-256 the download answer gives, or the download answer names another file. The detail names the check. Nothing was stored. |
| `tls_untrusted` | **Upstream certificate not trusted.** The upstream's certificate is not signed by a CA in proxy.outbound.tls or does not match the host name. A security event is written; the circuit is not counted. |
| `too_many_invalid_records` | **Too many invalid advisory records.** More than 1 % of the records of a full sync failed validation; records that a bound of their own rejects do not count. This indicates a truncated or tampered source; the previous data stays in force. |
| `too_many_redirects` | **Too many redirects.** The upstream redirected more often than proxy.max\_redirects allows. |
| `upstream_auth_failed` | **Upstream authentication failed.** The upstream answered 401 or 403 to the remote repository's credentials. The status is never forwarded; the repository's administrator checks the credential. |
| `upstream_body_short` | **Upstream answer cut short.** The connection ended before the upstream sent the whole body its Content-Length announced. Nothing was stored; a later attempt may succeed. |
| `upstream_content_type_blocked` | **Upstream content type blocked.** The upstream answered with a media type that integrity.blockUnexpectedContentTypes refuses, usually an HTML error page or a captive portal in place of a package. |
| `upstream_digest_missing` | **Upstream digest missing.** The repository requires an announced SHA-256 or stronger digest (integrity.checksumPolicy: require) and the upstream's metadata announces none. |
| `upstream_error` | **Upstream error.** The upstream answered 500, 502, 503 or 504. A stored copy, if any, is served instead of this error. |
| `upstream_failed` | **Upstream failed.** The upstream registry answered with an error or could not be reached. |
| `upstream_integrity_mismatch` | **Upstream integrity mismatch.** The fetched artifact does not match the digest the upstream announced. Nothing is stored; a security event is written. |
| `upstream_item_too_large` | **Upstream item too large.** The upstream's file or document is larger than a limit; a download's failure names the limit and who raises it. Nothing is stored. |
| `upstream_loop` | **Upstream loop.** The request came back to a remote repository of the installation that sent it: the url of a remote repository leads back to a remote of this installation, directly or through other installations, or the request passed more than 8 installations. Nothing is fetched; the repository's administrator corrects the url. A remote whose url is a local repository of the same installation is served. |
| `upstream_moved` | **Upstream moved the path.** The upstream answers the path with a redirect to another of its own paths. A client's request follows it; a download in the background does not, so nothing is stored under this path. The file is stored under the other path when a client asks for it. |
| `upstream_package_mismatch` | **Upstream served another package.** The upstream answered a package request with a package file or a package's metadata that declares another package or version: a NuGet .nupkg whose ID or version is not the one asked for (or whose archive Quader's reader refuses, so that they cannot be checked), a Debian package file whose control data names another package or version than the signed index that lists it, a Conda shard that lists a record of another package than the name its shard index gives it, or a VS Code extension's .vsix whose package.json or extension.vsixmanifest names another extension, version or target platform (or that Quader's reader refuses). Nothing is stored. |
| `upstream_package_renamed` | **Upstream renamed the package.** The upstream has the model or dataset under another name now, which the answer's detail names. A client's request by the former name is redirected to the current one; a download in the background is not continued under it, because the repository's rules decide on the name that is asked for. Ask for the package by its current name. |
| `upstream_secret_unavailable` | **Upstream secret unavailable.** A secret of the remote repository's upstream configuration cannot be unsealed or resolved on this replica, for example a reference to a file that is missing or a sealed value that was copied from another row. Other repositories are unaffected; the repository's administrator re-enters the secret or fixes the reference. A file that cannot be used is also found after start without a request: the repository's settings name the replica, and quader\_remote\_secret\_unresolved{repo} is 1. |
| `upstream_ssh_host_key_refused` | **SSH host key refused.** An SSH host the remote repository fetches from showed a host key that is none of the keys the repository pins for that host in its known hosts. Nothing was sent. The repository's administrator checks the host's key and pins the right one. |
| `upstream_tls_failed` | **Upstream TLS handshake failed.** The upstream ended the TLS handshake with an alert, for example because it requires a client certificate the repository does not present or does not accept the one it presents. |
| `upstream_unexpected_status` | **Unexpected upstream status.** The upstream answered with a status Quader does not act on (another 4xx, or a 3xx without a followable target). Nothing is cached and the circuit is not counted. |
| `upstream_unreachable` | **Upstream unreachable.** The connection to the upstream failed (connection, DNS or TLS handshake failure). A stored copy, if any, is served instead of this error. |
| `vsx_upstream_key_untrusted` | **Upstream key not trusted.** The extension's .vsix is signed with a key that is not one of the remote's vsx.upstreamKeys. Nothing was stored. When the registry has a new key, add it to the repository's upstream keys after comparing it with the one the registry publishes. |
| `vsx_upstream_signature_invalid` | **Upstream signature invalid.** The upstream lists a signature of the extension's .vsix that does not verify it, or a .sigzip that holds no signature of 64 bytes. Nothing was stored; the version is not served until the upstream serves a .vsix its signature verifies. |

</details>

## 503 Service Unavailable

<details>
<summary>28 codes</summary>

| Code | Title and meaning |
|---|---|
| `authz_stale` | **Authorization state not confirmed.** The replica could not confirm that its grant index is current within the wait of R-AUTHZ-028; retry after the Retry-After period, the request can succeed on another replica. |
| `bastion_disabled` | **Bastion disabled.** An administrator has disabled the Bastion's registration: the main installation answers none of its forwards, checks and catalogue reads until it is enabled again. It concerns the Bastion, not the caller, and the Bastion never passes it on. |
| `break_glass_rotating` | **The local administrator's password is being rotated.** The local administrator's password was rotated and the server that answered does not hold the new one yet; local login resumes once it does, so retry after the Retry-After period. |
| `busy` | **Busy.** A Bastion's budget of concurrent requests behind it is used up; retry after the Retry-After. |
| `change_in_progress` | **Change in progress.** The request had to wait for another change that was still being saved, and its time ran out; the detail says which, and the member waitedFor names it: a project, an account or group, a Bastion, an endpoint's rules, the virtual repositories, the namespace claims, or the kind of a setting, a rule, a key or a registration. Nothing was stored and nothing is wrong with the request; send it again after the Retry-After period. |
| `content_unavailable` | **Content unavailable.** No stored copy of the file can be read now: it is missing (retry: it can come back through a restore or a repair), or a remote repository could not fetch its damaged or missing copy again from its upstream. A copy or a move of such a file is refused with the same code. |
| `database_timeout` | **Database timeout.** A statement exceeded its time limit (statement\_timeout or lock\_timeout); retry after the Retry-After period. A wait for another change that Quader can name answers repository\_busy or change\_in\_progress instead. |
| `database_unavailable` | **Database unavailable.** PostgreSQL cannot be reached; retry after the Retry-After period. |
| `fetch_queue_timeout` | **Fetch queue timeout.** All upstream fetch slots (proxy.max\_concurrent\_fetches, limits.maxConcurrentFetches) stayed busy for proxy.queue\_timeout\_seconds; or the caller's own requests hold the part of them one caller may hold (proxy.max\_caller\_fetch\_percent), which the message says: the caller retries when one of its downloads has ended, and an administrator can raise the setting. Retry-After is 5 s, or 1 s when another caller was waiting for the same file, which is then fetched for them. |
| `handler_timeout` | **Handler timeout.** The request did not finish within api.handler\_timeout (25 seconds by default) and was cut off; what it had changed by then may have been kept or rolled back. Work that can take longer runs as a job. |
| `malware_check_pending` | **Malware check pending.** Only checked artifacts can be downloaded here, and the bytes are being scanned; retry after the Retry-After period. The response is never cached. |
| `not_ready` | **Not ready.** A Bastion's web interface has nothing to show yet: the replica started without a kept state and has not read one. Retry after the Retry-After. |
| `object_store_unavailable` | **Object store unavailable.** The S3-compatible object store cannot be reached. From a remote repository also: the document that names what was asked for could not be stored, so it is not known whether it exists. |
| `provider_unavailable` | **Login provider unavailable.** The identity provider's discovery document could not be loaded yet; retry after the Retry-After period. |
| `repository_busy` | **Repository busy.** The request had to wait for the repository, or for one served together with it, and its time ran out: a change waited for writes that were just being stored in it, or a write or a change waited for another change of it. Nothing was stored and nothing is wrong with the request; send it again after the Retry-After period. |
| `server_busy` | **Server busy.** The replica is at server.max\_in\_flight or another concurrency bound; retry after the Retry-After period, the request can succeed on another replica. |
| `shadow_check_unavailable` | **Shadowing check unavailable.** Whether a remote repository serves this package name could not be determined, for example because its upstream is unreachable or its circuit is open, and the caller does not hold manage. The detail says whether a remote repository was late, so that a retry after the Retry-After period may be answered, or refused the request or gave an answer that could not be used: then test the connection of the remote repositories first. Nothing was stored. Where the upstream keeps refusing the question, a holder of manage publishes the name first or claims it. |
| `shutting_down` | **Shutting down.** The replica is draining; retry on another replica. |
| `signature_check_pending` | **Signature check pending.** The repository serves only artifacts with a verified signature, and the artifact's signatures are being checked or fetched; retry after the Retry-After period. The response is never cached. |
| `sync_interrupted` | **Sync run interrupted.** The sync run stopped before it ended, for a reason other than a drain, a cancel or a lost lease, such as the timeout of its job. The records written before the stop stay; the next run of the ecosystem finishes their alias groups. |
| `sync_lease_lost` | **Sync lease lost.** The worker that ran the sync lost the lease of its job (it could not renew it in time, or the job was ended without it) and stopped the run. The records written before the stop stay; the next run of the ecosystem finishes their alias groups. |
| `unavailable` | **Service unavailable.** A dependency is temporarily unavailable, other changes of the same data were being stored at the same time and this change was not stored, or a remote repository the request needs was changed or deleted while the request ran; retry after the Retry-After period. A Hex repository without a signing key in use answers this code too, until whoever manages it reinstates its key or adds and promotes a new one. |
| `upstream_assumed_offline` | **Upstream assumed offline.** Failures of distinct paths in a row opened the circuit of the remote repository's upstream (for a search: the circuit of its searches), and the answer is not cached. A request that Quader itself ended is no such failure. Retry-After says when the next probe may close it. |
| `upstream_paced` | **Upstream pace.** The remote repository sends its upstream at most limits.maxUpstreamRequestsPerMinute requests a minute, together with the remotes of the same upstream host, and the request would have waited longer than proxy.queue\_timeout\_seconds for its turn. Nothing was fetched and the upstream was not asked; what is stored is served. Retry-After says when its turn comes. The repository's administrator sets the number. |
| `upstream_pause` | **Upstream asked for a pause.** The upstream answered 429 before, so Quader sends it nothing until Retry-After has passed; a stored copy is still served. |
| `upstream_rate_limited` | **Upstream rate limiting Quader.** The upstream answered 429. Retry-After says how long it asked Quader to wait; a stored copy, if any, is served instead of this error. |
| `vulnerability_data_unavailable` | **Advisory data not imported.** Quader's advisory data for the ecosystem is not imported yet, so the audit has nothing to answer from; retry after the Retry-After period. |
| `worker_lost` | **Sync worker lost.** The worker that ran the sync died during the run (killed for its memory, lost with its node), and its job was ended once its lease ran out. The records written before that stay; the next run of the ecosystem finishes their alias groups. Look at the restarts of the worker pods and at their memory. |

</details>

## 504 Gateway Timeout

<details>
<summary>3 codes</summary>

| Code | Title and meaning |
|---|---|
| `gateway_timeout` | **Gateway timeout.** A Bastion got no answer for the request within its time limit. |
| `not_cached_only_if_cached` | **Not cached.** The request carried Cache-Control: only-if-cached and the path is not in the cache (RFC 9111 section 5.2.1.7). |
| `upstream_timeout` | **Upstream timeout.** The upstream registry did not answer in time. |

</details>

## 507 Insufficient Storage

<details>
<summary>1 code</summary>

| Code | Title and meaning |
|---|---|
| `quota_exceeded` | **Quota exceeded.** A storage limit prevents the write and nothing was stored: a quota, the installation's capacity limit, or an object store that is full. A download from a remote repository gets it too, when the document that would name the file could not be stored. The problem's members name the limit (scope; for a full store the connection and the store's code). Retrying does not help until an administrator frees space or raises the limit. |

</details>

This page is generated from the problem catalog of `internal/errs/codes.go` by `go generate ./internal/manual`; change the source, not the page.
