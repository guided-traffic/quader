# Signatures

Read who signed an artifact and whether a trust anchor knows the signer, serve only verified artifacts, and set Quader's own signing identity.

A signature says who signed an artifact, not that it is safe: the [malware scan](malware-scanning.md) and
[vulnerability findings](vulnerabilities.md) check that.

## The badge

A signed version carries a badge beside its number and in its page's head; a signed file in its facts.

![A version's tab Signatures: where the artifact came from, each signature with its kind, signer, time and trust anchor](../shots/signatures-version.light.webp)

| Badge | Means |
|---|---|
| **Verified · public** | The signature matches, and an anchor shipped with Quader knows the signer: public Sigstore, npm, nuget.org, Debian, Ubuntu, Alpine, Rocky Linux, AlmaLinux, CentOS Stream, openSUSE, SUSE |
| **Verified · internal** | The signature matches, and your installation's or project's anchor knows the signer |
| **Signed** | No anchor knows the signer or its key yet, or an administrator blocked it (**Signed · signer not trusted**) |
| **Invalid signature** | The only signatures do not match the content or the named publisher |

Without a badge the details say **Not checked yet**, **Scheme not supported**, **No signature** or, beside a registry's signature
or a receipt, **No signature of the publisher**. A registry's signature is no badge; a file's **Signature** and
the signature's entry name it: **Registry signature verified**.

The tab **Signatures** names the origin, then each signature with signer, time, certificate, anchor and CI job
(**Published from**). A virtual repository lists each readable member.

| Format | What is checked |
|---|---|
| OCI | Notation, Sigstore and cosign's `.sig`; attestations and SBOMs listed apart |
| npm | The provenance attestation; npm's registry signature, and this installation's for a local version |
| PyPI | PEP 740 attestations |
| NuGet | The author signature; nuget.org's countersignature |
| Debian | No badge: APT checks the signed index; the details list the releases naming it |
| Ansible Galaxy | A signature a CI job posted, or the upstream's |
| Helm | The chart's provenance file `.prov` |
| Maven | A file's OpenPGP signature `.asc` |
| RubyGems | The `.gem`'s X.509 signature; `gem push --attestation`'s Sigstore attestation |
| Terraform | A provider's `SHA256SUMS` signature, the publisher's and the registry's |
| [VS Code extensions](../formats/vsx.md#signature-advisories-and-malware) | Open VSX's signature |
| Alpine, CRAN, RPM | The package's own signature |
| Generic | A file beside the file (`.asc`, `.sig`, `.sigstore.json`, `.jws.sig`, `.cose.sig`); the signed file carries the badge |
| Conan | Nothing: its signing plugin checks on the client (**Scheme not supported**) |
| Every other format ([What works with which format](../reference/formats.md#security-and-access)) | None |

## Repositories that serve only verified artifacts

**Who:** a project Owner switches it on and narrows it; switching it off, accepting any anchor or adding one needs an administrator or a holder of `vulnerabilities:triage`
**Formats:** every format but Debian

**Settings › Signatures** of a repository holds **Only artifacts with a verified signature can be downloaded from this repository** and the
**Accepted trust anchors**: any anchor of the repository, the public Sigstore included, or those you tick. Before a change refuses anything,
Quader asks, with numbers per reason and examples. **Set up client** names the accepted
anchors.

A refused download gets `signature_not_verified`; the version's page shows a banner with the reason, its tab **Files** says **Refused here**.
An unsigned Ansible collection offers **Add signature** to whoever may publish it. A multi-platform image is decided
per platform: one that passes is still served by its digest. A version still being checked makes the client retry.
Whoever may push an image there may read it unsigned to sign it, audited. A holder of `vulnerabilities:triage` can
**Release for this repository** with a reason; it holds until withdrawn, even if its signer is blocked later.

## Under Security audit

**Who:** holders of `content:metadata-read` (auditor, admin)

**Security audit › Signatures** lists **Refused downloads** per repository and artifact, each with **Release for this repository**;
the closed **Releases** by repository and signer; and invalid and blocked signers' signatures. A file fetched to examine an open
request shows only to its deciders.

## Quader's receipt attestation

With a signing identity, Quader signs a receipt of every artifact a repository receives: the bytes, when and from whom, and
the verdicts of signatures, malware scan and vulnerabilities. It says nothing of who made the content, follows the
first verdicts, or an hour, and is renewed when the malware verdict changes.

**Set up client**'s step **Verify** shows the command; no internet is needed:

```shell
# example: an image of the repository web/docker-local
Q=https://quader.example.com
T=https://github.com/guided-traffic/quader/blob/main/docs/spec
curl -fsSo root.json $Q/api/v1/signing/trusted-root.json
cosign verify-attestation --trusted-root root.json \
  --certificate-identity $Q --certificate-oidc-issuer-regexp '.*' \
  --insecure-ignore-tlog --insecure-ignore-sct \
  --type $T/signatures.md#receipt-attestation-v1 \
  quader.example.com/web/docker-local/app@sha256:<digest>
```

The receipt has no log entry or timestamp, hence the `--insecure-ignore-…` flags. What it must say is your policy (cosign's
`--policy`, your cluster's policy engine).

## Trust anchors

**Who:** holders of `settings:read` read them; changes need `security-settings:write` (admin, security-admin)
**Where:** **Admin area › Settings › Signatures**

| Anchor | What you can do |
|---|---|
| Shipped with Quader | Switch it off and on |
| From `signatures.anchors` of the Helm values | Read-only |
| Added by an administrator | Switch it off and on, **Remove** |

**Add trust anchor** takes a kind, a title and public material; badges follow within minutes.

| Kind | For |
|---|---|
| **CA certificate** | Your CA of code-signing certificates (Notation, NuGet, cosign with your PKI), or a pinned signer; optionally restricted by subject |
| **OpenPGP key** | A release key that signs files, Debian indexes or Ansible collections |
| **Public key** | A raw key, such as `cosign sign-blob --key`'s or a registry's npm key |
| **Sigstore identity** | A CI job's keyless signature: the OIDC issuer, the identity or a pattern, the public or your own trust root |

cosign 3 with your CA's certificate writes a format neither `cosign verify` nor Quader reads (**Scheme not supported**): sign with
`--new-bundle-format=false`, or use Notation.

**Project owners may add trust anchors for their project** (off by default) lets each Owner add anchors for the project's repositories under
its **Settings › Trust anchors**. **Block signer** (fingerprint, issuer and serial, key ID or Sigstore
identity, with a reason) makes that signer's signatures **Signed · signer not trusted** at once. **Withdraw these
releases** withdraws its artifacts' releases too. Removing an anchor, blocking a signer or switching project anchors off first counts what it would refuse.

## Signing identity

Quader signs npm's registry signatures of local versions and the receipts with one key and a code-signing certificate of your CA.
Without one it signs nothing. Set it in the Helm values (`signing.identity.existingSecret`, or `certManager`), or here:

1. **Create signing key** with a common name and the installation's address; the key never leaves Quader. **Key type** under
   **More options** offers P-384 and RSA 3072; only the default P-256 signs npm packages.
2. **Copy** or **Download** the **Certificate request** and have your CA issue a certificate with the use `codeSigning`.
3. **Upload certificate** with its chain, root last. One without `codeSigning`, or otherwise unusable, is refused, naming the
   check.

**Import key and certificate** under **More options** takes a pair your CA issued together. **Replace** starts a new key; the new identity
is announced for 10 minutes, then signs. **Retire** a previous identity whose key you believe taken ([runbook](../operate/runbook.md#a-signing-key-believed-taken)).
The configuration keys are under [`signatures`](../reference/configuration.md#signatures) and [`signing`](../reference/configuration.md#signing).

The public Sigstore root and npm's keys refresh daily (**Checked** shows the last success), or come from the release's snapshot without
internet; `signatures.trust_root.url` names a mirror.

## Signatures of a remote's content

A remote asks its upstream in the background for the signatures of what it fetched, at most 600 requests an hour. For an
image these are its referrers and cosign's `.sig` and `.att` tags, at most four manifests, asked by `HEAD`, which Docker Hub does not count
as pulls. A tag pulled again is asked at most daily; a mirror asks for every tag it keeps. Switch **Fetch the upstream's
signatures** in the repository's **Settings › Signatures** off for an upstream with tight limits.
