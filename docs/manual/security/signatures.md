# Signatures

See who signed an artifact, serve only verified ones, set Quader's signing identity.

A signature says who signed, not that the artifact is safe: [malware scan](malware-scanning.md) and
[vulnerabilities](vulnerabilities.md).

## The badge

A signed version carries a badge, files in their facts.

![A version's tab Signatures](../shots/signatures-version.light.webp)

| Badge | Means |
|---|---|
| **Verified · public** | The signature matches; an anchor Quader ships knows the signer: public Sigstore, npm, nuget.org, Debian, Ubuntu, Alpine, Rocky Linux, AlmaLinux, CentOS Stream, openSUSE, SUSE |
| **Verified · internal** | The same with your installation's or project's anchor |
| **Signed** | No anchor knows the signer or its key (**signer not trusted**), an administrator blocked it (**signer blocked**), or the signature **expired** |
| **Invalid signature** | The only signatures do not match the content or the named publisher |

Otherwise: **Not checked yet**, **Could not be checked** (retried daily), **Scheme not supported**, **Weak signature algorithm**,
**Not verified: files without a signature** or **No signature**. What Quader cannot read is **Not verified: unknown version** (or key:
**Verifier's note**), **Not verified: too large** (signature or artifact) or **Signature could not be read**. A registry's signature
(**Registry signature verified**) or a receipt alone reads **No signature of the publisher**.

After a remote's **Upstream keys** change, unmatched signatures are checked again; matched ones stay.

The tab **Signatures** names the origin, to your company the uploader and a block's reason, and each signature's signer, time, certificate, anchor and CI job
(**Published from**). A virtual repository lists each readable member.

| Format | What is checked |
|---|---|
| OCI | Notation, Sigstore and cosign's `.sig`; attestations and SBOMs listed apart |
| npm | The provenance attestation; npm's registry signature, and this installation's for a local version |
| PyPI | PEP 740 attestations |
| NuGet | The author signature; nuget.org's countersignature |
| Debian | No badge: APT checks the signed index; the details list releases naming it |
| Ansible Galaxy | A signature a CI job posted, or the upstream's |
| Helm | The chart's provenance file `.prov` |
| Maven | A file's OpenPGP signature `.asc` |
| RubyGems | The `.gem`'s X.509 signature (RubyGems 2.7+); `gem push --attestation`'s Sigstore attestation |
| Terraform | A provider's `SHA256SUMS` signature, the publisher's and the registry's |
| [VS Code extensions](../formats/vsx.md#signature-advisories-and-malware) | Open VSX's signature |
| Alpine, CRAN, RPM | The package's signature |
| Generic | Beside the file: `.asc`, `.sig`, `.sigstore.json`, `.jws.sig`, `.cose.sig` |
| Conan | Its plugin checks on the client (**Scheme not supported**) |
| Every other format ([by format](../reference/formats.md#security-and-access)) | None |

## Repositories that serve only verified artifacts

**Who:** a project Owner switches it on and narrows it; switching it off, accepting any anchor or adding one needs an administrator or `vulnerabilities:triage`
**Formats:** all but Debian

**Settings › Signatures** of a repository holds **Only artifacts with a verified signature can be downloaded from this repository** and the
**Accepted trust anchors**: any of the repository's, public Sigstore included, or those you tick. A change that refuses
something asks first, with numbers. Managers and settings readers see the accepted anchors, every reader the decision.

A refused download gets `signature_not_verified`; the version's page shows why, tab **Files** says **Refused here**.
An unsigned Ansible collection offers publishers **Add signature**. Images are decided
per platform, a passing one served by digest. During a check the client retries.
An image's pushers may read it unsigned to sign it, audited. Holders of `vulnerabilities:triage` can
**Release for this repository** with a reason, valid until withdrawn, even with its signer blocked.

## Under Security audit

**Who:** holders of `content:metadata-read` (auditor, admin)

**Security audit › Signatures** lists **Refused downloads**, with **Release for this repository**,
closed **Releases**, invalid and blocked signers' signatures. A file fetched to examine an open
request shows only to its deciders.

## Quader's receipt attestation

With a signing identity, Quader signs a receipt of every artifact: the bytes, when, the kind of account or well-known
registry, the signature, malware and vulnerability verdicts, never who made it. It follows the first verdicts,
or an hour, renewed with the malware verdict.

**Set up client › Verify** shows the offline command:

```shell
# example: an image of web/docker-local
Q=https://quader.example.com
T=https://github.com/guided-traffic/quader/blob/main/docs/spec
curl -fsSo root.json $Q/api/v1/signing/trusted-root.json
cosign verify-attestation --trusted-root root.json \
  --certificate-identity $Q --certificate-oidc-issuer-regexp '.*' \
  --insecure-ignore-tlog --insecure-ignore-sct \
  --type $T/signatures.md#receipt-attestation-v1 \
  quader.example.com/web/docker-local/app@sha256:<digest>
```

No log entry or timestamp, hence `--insecure-ignore-…`. Under
[exposure rules](../operate/endpoints.md#exposure-rules), a virtual repository shows it only if a rule names the local one too.

A copied or promoted image gets its own receipt; a move deletes the source's. Verify its origin at the source. Pin
`predicate.repository` in your `--policy`: clients can push another repository's receipt.

## Trust anchors

**Who:** `settings:read` reads them (notes and names: your company); changes need `security-settings:write` (admin, security-admin), adding trust a recent sign-in
**Where:** **Admin area › Settings › Signatures**

| Anchor | You can |
|---|---|
| Shipped with Quader | Switch off and on |
| From `signatures.anchors` of the Helm values | Read-only |
| Added by an administrator | Switch off and on, **Remove** |

**Expires** is the next expiry of valid keys or certificates; expired ones stay for older signatures. With none it is
**expired**: nothing newer verifies.

**Add trust anchor** takes a kind, title and public material; badges follow within minutes.

| Kind | For |
|---|---|
| **CA certificate** | Your code-signing CA (Notation, NuGet, cosign with your PKI), or a pinned signer; optionally by subject |
| **OpenPGP key** | A release key for files, Debian indexes or Ansible collections |
| **Public key** | ECDSA, RSA or Ed25519: `cosign sign-blob --key`'s, a registry's npm key |
| **Sigstore identity** | A CI job's keyless signature, by OIDC issuer and identity or pattern, with the public or your trust root, whose logs, if any, must prove it |

cosign 3 with your CA's certificate writes a format neither `cosign verify` nor Quader reads: use
`--new-bundle-format=false` or Notation.

**Project owners may add trust anchors for their project** (off by default): under
**Settings › Trust anchors**, at most 32. They judge the project's repositories and its virtual
repositories' members, from when listed or moved in. With chosen anchors, its timestamping authority counts for its
own anchors only (for others: an administrator's).
**Block signer** (fingerprint, key ID or issuer and serial as under **Key identifiers**, or identity; with reason) makes its signatures
**Signed · signer blocked**. **Withdraw these releases** covers its artifacts. Removing an anchor, blocking a signer or switching project anchors off counts refusals first.
Ending a timestamping authority [holds downloads](../operate/limitations.md#a-timestamping-authority-that-ends) for minutes.

## Signing identity

One key with your CA's code-signing certificate signs local npm versions and receipts.
In Helm (`signing.identity.existingSecret`, or `certManager`) or here:

1. **Create signing key** with a common name and the installation's address; it never leaves Quader.
   **More options** offers P-384; only the default P-256 signs npm packages. Your CA's key may be RSA.
2. **Copy** or **Download** the **Certificate request**; your CA issues a certificate for `codeSigning`.
3. **Upload certificate** with its chain, root last.

**Import key and certificate** (**More options**) takes your CA's pair. **Replace** starts a new key,
announced 10 minutes before it signs. **Retire** a previous identity whose key you believe taken ([runbook](../operate/runbook.md#a-signing-key-believed-taken)).

**Pausing:** with [`signing.enabled: false`](../reference/configuration.md#signing) keys stay served; npm versions published
meanwhile stay unsigned until it is on.

The public Sigstore root and npm's keys refresh daily (**Checked**: last success); offline the release's snapshot holds.
[`signatures.trust_root.url`](../reference/configuration.md#signatures) names a mirror.
**Last failure** about older metadata: the mirror lags, the root stays.
**Out of use since a restore**: retried hourly; [what ends it](../operate/limitations.md#trust-anchors-after-a-restore).

## Signatures of a remote's content

A remote asks its upstream for signatures, at most 600 requests hourly: for an image its referrers and cosign's
`.sig` and `.att` tags, by `HEAD` (no pull at Docker Hub), at most daily per tag. A generic remote asks only where a
[gate](#repositories-that-serve-only-verified-artifacts) would refuse the file; the first download waits.
With **Fetch the upstream's signatures** (**Settings › Signatures**) off, a gate refuses artifacts whose signature no client downloaded.
