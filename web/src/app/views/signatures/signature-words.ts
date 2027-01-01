import {
  SignatureAnchorKind,
  SignatureAnchorScope,
  SignatureBadgeState,
  SignatureBlockKind,
  SignatureEntry,
  SignatureOrigin,
  SignatureReceipt,
  SignatureStatus,
  SignatureUntrustedReason,
} from '../../api/signatures-api';
import { malwareStateWord } from '../../shared/malware/malware-words';
import { checkSummary } from '../../shared/vulnerability/grade-words';
import { publisherSentence, unknownPublisherState } from './publisher-words';

/**
 * The words of the signatures (R-SIG-009, R-SIG-035): one place for what each state, role, scheme and anchor is called, so that a
 * version, a file, the admin page, a project's anchors and the security dashboard say the same. A signature says who signed and
 * whether a trust anchor knows the signer; no screen calls it a guarantee that the content is safe (H-1171).
 */

/** The tone of a badge: green for the two verified states only (Q-UI-96), neutral for an untrusted signer, red for an invalid one. */
export type SignatureTone = 'ok' | 'neutral' | 'bad';

/**
 * A badge of R-SIG-035: its word, its icon (a shield of the icon font) and its tone; never told by colour alone. A state whose words
 * are too long for a pill (Q-UI-1076) puts its verdict on the badge and the rest after it as muted text (`note`), which wraps between words
 * where the badge's cell is narrow: a badge itself never breaks (R-UI-171). `words` are the state's whole words, as a fact says them.
 */
export interface SignatureBadgeLook {
  readonly word: string;
  readonly note: string | null;
  readonly words: string;
  readonly icon: string;
  readonly tone: SignatureTone;
}

/** The sentence under a page's title wherever trust is set (R-SIG-036). */
export function signaturePromise(): string {
  return $localize`:@@sig.promise:A signature tells who signed an artifact and whether a trust anchor knows the signer. It does not tell that the content is safe; the malware scan and the vulnerability scanning check that.`;
}

/**
 * The badge of a state, or null for the four states that carry none (R-SIG-009). `parted` puts only the verdict of a verified state on
 * the pill and its scope after it as the note (Q-UI-2106): in a version's cell of the list of versions, where "Verifiziert · öffentlich"
 * as one pill was the column's least width and stacked the German table at 1,024 px. `reason` is the server's word on why a state is
 * untrusted (`untrustedReason`, Q-SIG-8370), the note after **Signed**; every caller hands it, so none can forget it.
 */
export function signatureBadge(
  state: SignatureBadgeState | null | undefined,
  reason: SignatureUntrustedReason | null | undefined,
  parted = false,
): SignatureBadgeLook | null {
  switch (state) {
    case 'verified_public':
      return verified($localize`:@@sig.badge.verified-public:Verified · public`, $localize`:@@sig.badge.public-note:public`, parted);
    case 'verified_internal':
      return verified($localize`:@@sig.badge.verified-internal:Verified · internal`, $localize`:@@sig.badge.internal-note:internal`, parted);
    case 'untrusted':
      return untrusted(reason);
    case 'invalid':
      return whole($localize`:@@sig.badge.invalid:Invalid signature`, 'gpp_bad', 'bad');
    default:
      return null;
  }
}

/**
 * The untrusted state's badge: **Signed**, and why it is not verified after it. "Signiert · Signierer nicht vertrauenswürdig" is 269 px
 * as one pill, wider than a file's cell at 390 px (Q-UI-1076).
 */
function untrusted(reason: SignatureUntrustedReason | null | undefined): SignatureBadgeLook {
  const look = (note: string, words: string): SignatureBadgeLook => ({
    word: $localize`:@@sig.badge.untrusted-word:Signed`,
    note,
    words,
    icon: 'shield',
    tone: 'neutral',
  });
  switch (reason) {
    case 'expired':
      return look($localize`:@@sig.badge.expired-note:expired`, $localize`:@@sig.badge.expired:Signed · expired`);
    case 'signer_blocked':
      return look($localize`:@@sig.badge.blocked-note:signer blocked`, $localize`:@@sig.badge.blocked:Signed · signer blocked`);
    default:
      return look($localize`:@@sig.badge.untrusted-note:signer not trusted`, $localize`:@@sig.badge.untrusted:Signed · signer not trusted`);
  }
}

/** A verified state's badge: its whole words on the pill, or parted, the verdict on the pill and the scope after it (Q-UI-2106). */
function verified(words: string, scope: string, parted: boolean): SignatureBadgeLook {
  if (!parted) return whole(words, 'gpp_good', 'ok');
  return { word: $localize`:@@sig.badge.verified-word:Verified`, note: scope, words, icon: 'gpp_good', tone: 'ok' };
}

/** A badge whose words all stand on the pill. */
function whole(word: string, icon: string, tone: SignatureTone): SignatureBadgeLook {
  return { word, note: null, words: word, icon, tone };
}

/** Whether a member `signatures` carries a badge. */
export function hasSignatureBadge(status: SignatureStatus | null | undefined): status is SignatureStatus {
  return signatureBadge(status?.state, status?.untrustedReason) !== null;
}

/** The word of a state without a badge, as the details and a file's fact say it (R-SIG-009 rule 5); a badge's whole words for the others. */
export function signatureStateWord(state: SignatureBadgeState, reason: SignatureUntrustedReason | null | undefined): string {
  const badge = signatureBadge(state, reason);
  if (badge) return badge.words;
  switch (state) {
    case 'not_checked':
      return $localize`:@@sig.state.not-checked:Not checked yet`;
    case 'check_failed':
      return $localize`:@@sig.state.check-failed:Could not be checked`;
    case 'unsupported':
      return $localize`:@@sig.state.unsupported:Scheme not supported`;
    default:
      return $localize`:@@sig.state.none:No signature`;
  }
}

/** The sentence of an artifact's state in its details (R-SIG-035), in accord with the badge's note for an untrusted one (Q-SIG-8370). */
export function signatureStateSentence(state: SignatureBadgeState, reason: SignatureUntrustedReason | null | undefined): string {
  switch (state) {
    case 'verified_internal':
      return $localize`:@@sig.sentence.verified-internal:The signature matches the content, and a trust anchor of this installation or of this project knows the signer.`;
    case 'verified_public':
      return $localize`:@@sig.sentence.verified-public:The signature matches the content, and a public trust anchor shipped with Quader knows the signer.`;
    case 'untrusted':
      if (reason === 'expired') return expiredSentence();
      if (reason === 'signer_blocked') return blockedSentence();
      return $localize`:@@sig.sentence.untrusted:The signature matches the content or cannot be matched without a key. No trust anchor knows this signer.`;
    case 'invalid':
      return $localize`:@@sig.sentence.invalid:The signature does not match the content.`;
    case 'not_checked':
      return $localize`:@@sig.sentence.not-checked:A signature was found and is not checked yet.`;
    case 'check_failed':
      return $localize`:@@sig.sentence.check-failed:A signature was found, but its check failed. Quader tries again every day.`;
    case 'unsupported':
      return $localize`:@@sig.sentence.unsupported:A signature was found in a scheme Quader does not read, or it could not be read.`;
    default:
      return $localize`:@@sig.sentence.none:No signature found.`;
  }
}

/**
 * The words of an artifact without a badge whose details still list a signature or a receipt (Q-SIG-235): a registry's signature, this
 * installation's own, its receipt. "No signature found" above them would contradict the list; they confirm where the artifact was
 * published or received, never who built it, which is what the badge stands for (Q-SIG-1). The word is also a file's fact of the state
 * `none` (Q-SIG-530): the fact cannot tell whether the details list anything, and these words hold either way.
 */
export function noPublisherSignature(): { readonly word: string; readonly sentence: string } {
  return {
    word: $localize`:@@sig.state.no-publisher:No signature of the publisher`,
    sentence: $localize`:@@sig.sentence.no-publisher:What is listed below confirms where the artifact was published or received, not who built it.`,
  };
}

/**
 * The words of the state `unsupported` by why its signatures were not accepted (R-SIG-009 rule 5): a publisher Quader does not compare
 * (R-SIG-083), else the words of a reason every signature that gives the state has (Q-SIG-542, Q-SIG-77920, formats/cran.md
 * Q-CRAN-5270), else the state's own. "Scheme not supported" would blame a scheme Quader reads.
 */
export function unsupportedWords(signatures: readonly Pick<SignatureEntry, 'role' | 'state' | 'reason'>[]): { readonly word: string; readonly sentence: string } {
  if (signatures.some((e) => e.reason === 'publisher_unknown')) return unknownPublisherState();
  const deciding = signatures.filter(
    (e) => (e.role === 'publisher' || e.role === 'provenance') && (e.state === 'unsupported' || e.state === 'malformed'),
  );
  const reason = deciding.length > 0 && deciding.every((e) => e.reason === deciding[0]!.reason) ? deciding[0]!.reason : null;
  switch (reason) {
    case 'weak_algorithm':
      return {
        word: $localize`:@@sig.state.weak:Weak signature algorithm`,
        sentence: $localize`:@@sig.sentence.weak:Its signature is made with a weak algorithm, which Quader does not accept, so it carries no badge.`,
      };
    case 'content_uncovered':
      return {
        word: $localize`:@@sig.state.uncovered:Not verified: files without a signature`,
        sentence: $localize`:@@sig.sentence.uncovered:The artifact holds files its signature does not cover, so it carries no badge.`,
      };
    case 'limits_exceeded':
      // A bound of Quader's: the signature's own, or the one of the content a check reads (signatures.max_content_size).
      return {
        word: $localize`:@@sig.state.limits:Not verified: too large`,
        sentence: $localize`:@@sig.sentence.limits:The artifact or its signature is larger than Quader reads for the check, so it carries no badge.`,
      };
    case 'version_unsupported':
      return {
        word: $localize`:@@sig.state.version:Not verified: unknown version`,
        sentence: $localize`:@@sig.sentence.version:Its signature is made with a version of the scheme that Quader does not read, so it carries no badge.`,
      };
    case 'content_unreadable':
      return {
        word: $localize`:@@sig.state.unreadable:Signature could not be read`,
        sentence: $localize`:@@sig.sentence.unreadable:Its signature could not be read, so it carries no badge.`,
      };
  }
  return { word: signatureStateWord('unsupported', null), sentence: signatureStateSentence('unsupported', null) };
}

/** The mark of a registry's signature (role `registry`, R-SIG-001): what its check found, in a word, its icon and its tone. */
export interface RegistrySignatureMark {
  readonly word: string;
  readonly icon: string;
  readonly tone: 'ok' | 'warn' | 'bad' | 'badge';
}

/**
 * A registry's signature as a file's fact and an extension's platform say it (Q-VSX-78, Q-UI-2582): **Registry signature verified** where
 * it matches the file by the key the remote stored, **Registry signature, key unavailable** where the upstream serves none, else what kept
 * the check from a verdict. Green only for the match, a positive status (Q-UI-96).
 */
export function registrySignatureMark(state: SignatureEntry['state']): RegistrySignatureMark {
  switch (state) {
    case 'valid':
      return { word: $localize`:@@sig.registry.verified:Registry signature verified`, icon: 'verified', tone: 'ok' };
    case 'no_key':
      return { word: $localize`:@@sig.registry.key-unavailable:Registry signature, key unavailable`, icon: 'key_off', tone: 'warn' };
    case 'invalid':
      return { word: $localize`:@@sig.registry.invalid:Registry signature does not match`, icon: 'gpp_bad', tone: 'bad' };
    case 'pending':
      return { word: $localize`:@@sig.registry.pending:Registry signature not checked yet`, icon: 'pending', tone: 'badge' };
    case 'failed':
      return { word: $localize`:@@sig.registry.failed:Registry signature could not be checked`, icon: 'help_outline', tone: 'badge' };
    default:
      return { word: $localize`:@@sig.registry.unreadable:Registry signature not readable`, icon: 'help_outline', tone: 'badge' };
  }
}

/**
 * The mark of a registry's signature at its own entry of the details (Q-UI-2590), or null where its verdict is the badge's: this
 * installation's own signature, one whose signer an anchor knows or an administrator blocked, and one the check gave no verdict of, which
 * its sentence says. The trust in a signer is the publisher's question (Q-SIG-1): "signer not trusted" beside a registry's signature that
 * matches read as a failed check.
 */
export function registryEntryMark(e: Pick<SignatureEntry, 'state' | 'trust' | 'issuedBy' | 'role'>): RegistrySignatureMark | null {
  if (e.role !== 'registry' || e.issuedBy || (e.trust && e.trust.state !== 'untrusted')) return null;
  return e.state === 'valid' || e.state === 'no_key' || e.state === 'invalid' ? registrySignatureMark(e.state) : null;
}

/**
 * Whose a registry's signature is, after its mark (Q-UI-2582): the registry by name where the scheme is one registry's own (Open VSX,
 * npm), and always that it is not the publisher's, which the badge of a file stands for (Q-SIG-1).
 */
export function registrySignatureWhose(e: Pick<SignatureEntry, 'scheme'>): string {
  const registry = e.scheme === 'openvsx-ed25519' ? 'Open VSX' : e.scheme === 'npm-registry' ? 'npm' : null;
  return registry
    ? $localize`:@@sig.registry.whose:from ${registry}:registry:, not from the publisher`
    : $localize`:@@sig.registry.whose-unnamed:not from the publisher`;
}

/** The registry's signature a file's fact names (Q-UI-2582): the first of role `registry` that this installation did not make, a matching one first. */
export function registryEntryOf(signatures: readonly SignatureEntry[]): SignatureEntry | null {
  const registry = signatures.filter((e) => e.role === 'registry' && !e.issuedBy);
  return registry.find((e) => e.state === 'valid') ?? registry[0] ?? null;
}

/**
 * What the format knows, after the state's sentence (R-SIG-009): the kinds that count for the badge, or that it has none of them. Never
 * "no signatures" alone (Q-SIG-530): a format without a kind of the publisher may still list a registry's signature, this installation's
 * own or a receipt below the sentence (Open VSX's, a Go module's receipt), and the words hold with the list empty and with it filled.
 */
export function knownKindsSentence(kinds: readonly string[] | null): string {
  if (kinds === null) return '';
  if (kinds.length === 0) return $localize`:@@sig.kinds.none-publisher:This format has no signatures of the publisher.`;
  const list = kinds.map(kindName).join(', ');
  return $localize`:@@sig.kinds.known:Signatures this format knows: ${list}:kinds:.`;
}

/**
 * The words of each kind a format declares that counts for the badge (R-SIG-009), keyed by the descriptor's English name (the format's
 * `signatures.go`): the sentence above lists them, so each has a unit in both languages. A kind of role publisher or provenance that a
 * registered format adds fails `TestR_SIG_009_EveryKindTheSentenceNamesHasItsWords` (internal/formats/all), which reads this table: one
 * entry per line, `'<name>': $localize\`:@@sig.kind-name.<id>:<name>\``. A function, so that a test that loads the German reads it.
 */
function kindNames(): Readonly<Record<string, string>> {
  return {
    'author signature': $localize`:@@sig.kind-name.author-signature:author signature`,
    'cosign signature': $localize`:@@sig.kind-name.cosign-signature:cosign signature`,
    'gem signature': $localize`:@@sig.kind-name.gem-signature:gem signature`,
    'Notation': $localize`:@@sig.kind-name.notation:Notation`,
    'package signature': $localize`:@@sig.kind-name.package-signature:package signature`,
    'package signing plugin': $localize`:@@sig.kind-name.package-signing-plugin:package signing plugin`,
    'provenance attestation': $localize`:@@sig.kind-name.provenance-attestation:provenance attestation`,
    'provenance file': $localize`:@@sig.kind-name.provenance-file:provenance file`,
    'publish attestation': $localize`:@@sig.kind-name.publish-attestation:publish attestation`,
    'publisher SHA256SUMS signature': $localize`:@@sig.kind-name.publisher-sha256sums-signature:publisher SHA256SUMS signature`,
    'signature file': $localize`:@@sig.kind-name.signature-file:signature file`,
    'Sigstore bundle': $localize`:@@sig.kind-name.sigstore-bundle:Sigstore bundle`,
    'uploaded signature': $localize`:@@sig.kind-name.uploaded-signature:uploaded signature`,
  };
}

/** A kind's name in the reader's language; a name the table does not know (a test format's) stays the server's. */
export function kindName(name: string): string {
  return kindNames()[name] ?? name;
}

/** Debian signs the index, not the package (R-SIG-030): the sentence of a package's details. */
export function debianIndexSentence(): string {
  return $localize`:@@sig.deb.index:apt checks the signature of this repository's index, not of the package.`;
}

/** apk checks the signature of a local or virtual repository's index, which holds each package's checksum (R-APK-024). */
export function apkIndexSentence(): string {
  return $localize`:@@sig.apk.index:apk checks the signature of this repository's index, which holds each package's checksum.`;
}

/** The scheme in plain words; Sigstore says whether it was keyless (R-SIG-035: "Publisher signature · Sigstore, keyless"). */
export function schemeWords(e: Pick<SignatureEntry, 'scheme' | 'identity' | 'oidcIssuer' | 'schemeName'>): string {
  switch (e.scheme) {
    case 'sigstore-bundle':
      return e.identity || e.oidcIssuer ? $localize`:@@sig.scheme.sigstore-keyless:Sigstore, keyless` : $localize`:@@sig.scheme.sigstore-key:Sigstore, with a key`;
    case 'cosign-legacy':
      return $localize`:@@sig.scheme.cosign:cosign, older layout`;
    case 'notation-jws':
    case 'notation-cose':
      return 'Notation';
    case 'nuget-cms':
      return $localize`:@@sig.scheme.nuget:NuGet package signature`;
    case 'openpgp':
      return 'OpenPGP';
    case 'npm-registry':
      return $localize`:@@sig.scheme.npm:npm registry signature`;
    case 'public-key':
      return $localize`:@@sig.scheme.public-key:a public key`;
    case 'pep740':
      return 'PEP 740';
    case 'apk-rsa':
      return $localize`:@@sig.scheme.apk:apk package signature`;
    case 'gem-x509':
      return $localize`:@@sig.scheme.gem:gem signature`;
    case 'openvsx-ed25519':
      return $localize`:@@sig.scheme.openvsx:Open VSX registry signature`;
    default:
      return e.schemeName ?? $localize`:@@sig.scheme.unknown:an unknown scheme`;
  }
}

/** The kind of a signature in plain words (R-SIG-035): the role, then the scheme for a publisher's signature. */
export function entryKind(
  e: Pick<SignatureEntry, 'role' | 'scheme' | 'identity' | 'oidcIssuer' | 'schemeName'> & {
    readonly type?: string;
    readonly issuedBy?: SignatureEntry['issuedBy'];
    readonly predicateType?: string;
  },
): string {
  switch (e.role) {
    case 'publisher': {
      const scheme = schemeWords(e);
      if (e.scheme === 'nuget-cms') return $localize`:@@sig.kind.author:Author signature · ${scheme}:scheme:`;
      // PyPI's publish attestation (R-SIG-083), by PEP 740's word, as the kind the format declares: an attestation of the publish, not
      // a signature of the file alone.
      if (e.scheme === 'pep740') return $localize`:@@sig.kind.publish-attestation:Publish attestation · ${scheme}:scheme:`;
      return $localize`:@@sig.kind.publisher:Publisher signature · ${scheme}:scheme:`;
    }
    case 'provenance':
      // SLSA's provenance by its name (R-SIG-083): npm's and PyPI's provenance and an image's SLSA attestation.
      return e.predicateType?.startsWith('https://slsa.dev/provenance/')
        ? $localize`:@@sig.kind.provenance-slsa:Provenance attestation · SLSA`
        : $localize`:@@sig.kind.provenance:Provenance attestation`;
    case 'registry':
      // Quader's own npm signature of a local version (R-SIG-056): the same role as npmjs's, named as this installation's.
      return e.issuedBy
        ? $localize`:@@sig.kind.registry-own:Origin confirmed by registry · this installation`
        : $localize`:@@sig.kind.registry:Origin confirmed by registry`;
    default:
      if (e.issuedBy) return $localize`:@@sig.kind.receipt:Receipt attestation by this installation`;
      return attestationType(e);
  }
}

/**
 * What an attestation is named by (R-SIG-024): its predicate type or its media type, as the server's `type` carries it. Where it has
 * neither, the server's `type` is the scheme's identifier ("sigstore-bundle", "unknown"), which the screen says in words.
 */
export function attestationType(e: Pick<SignatureEntry, 'scheme' | 'identity' | 'oidcIssuer' | 'schemeName'> & { readonly type?: string }): string {
  return e.type && e.type !== e.scheme ? e.type : schemeWords(e);
}

/** Quader's receipt attestation (R-SIG-051): an attestation this installation issued with its signing identity. */
export function isReceipt(e: Pick<SignatureEntry, 'role' | 'issuedBy'>): boolean {
  return !!e.issuedBy && e.role === 'attestation';
}

/**
 * The sentence of a signature this installation made (R-SIG-056): what it confirms, never that a trust anchor knows its signer, since
 * Quader checks no signature it made (R-SIG-054); a retired identity's, which is no longer served, says so and what follows.
 */
export function issuedSentence(e: Pick<SignatureEntry, 'role' | 'issuedBy'>): string {
  const retired = e.issuedBy?.state === 'retired';
  if (e.role === 'attestation') {
    return retired
      ? $localize`:@@sig.issued.receipt-retired:Made with a signing identity an administrator retired, so it is no longer served. Quader makes it again with the current identity.`
      : $localize`:@@sig.issued.receipt:This installation's signed record of when it received the artifact, from where, and what its checks said then. It is not a signature of the publisher.`;
  }
  return retired
    ? $localize`:@@sig.issued.registry-retired:Signed with a signing identity an administrator retired, so npm no longer gets it. Quader signs the version again with the current identity.`
    : $localize`:@@sig.issued.registry:This installation signed the version with its signing identity, and npm audit signatures checks it against this repository's keys. It confirms where the version was published, not who built it.`;
}

/** The malware state a receipt names (R-SIG-051): the scan's words for a verdict, and what "not scanned" and "pending" meant then. */
export function receiptMalwareWords(state: SignatureReceipt['malware']['state']): string {
  switch (state) {
    case 'not_scanned':
      return $localize`:@@sig.receipt.malware-off:Not scanned: the malware scan is off`;
    case 'pending':
      return $localize`:@@sig.receipt.malware-pending:No verdict yet when it was issued`;
    default:
      return malwareStateWord(state);
  }
}

/** The vulnerability state a receipt names (R-SIG-051), as of the date of its advisory data. */
export function receiptVulnerabilityWords(v: SignatureReceipt['vulnerabilities']): string {
  switch (v.state) {
    case 'evaluated': {
      // Evaluated without a grade is an image in which the scan found no package (vulnerability-scanning.md Q-VULN-78630).
      if (v.grade === 'N/A') return checkSummary('no_packages');
      const grade = v.grade ?? 'N/A';
      const c = v.counts;
      const open = c ? c.critical + c.high + c.medium + c.low + c.unknown : 0;
      return open === 0
        ? $localize`:@@sig.receipt.vuln-none:Grade ${grade}:grade:, no open finding`
        : open === 1
        ? $localize`:@@sig.receipt.vuln-open-one:Grade ${grade}:grade:, 1\u00a0open finding`
        : $localize`:@@sig.receipt.vuln-open:Grade ${grade}:grade:, ${open}:count:\u00a0open findings`;
    }
    case 'pending_scan':
    case 'pending_data':
      return $localize`:@@sig.receipt.vuln-pending:Not evaluated yet when it was issued`;
    case 'internal':
      return $localize`:@@sig.receipt.vuln-internal:An internal package: public advisories do not apply`;
    case 'scan_failed':
      return $localize`:@@sig.receipt.vuln-failed:The image's scan had failed`;
    default:
      return $localize`:@@sig.receipt.vuln-not-covered:Not covered by the vulnerability scanning`;
  }
}

/** Where Quader serves its receipt (R-SIG-054): as a referrer of the image, or through the API. */
export function servedWords(e: Pick<SignatureEntry, 'servedAs'>): string {
  return e.servedAs === 'referrer'
    ? $localize`:@@sig.receipt.served-referrer:As a referrer of the image`
    : $localize`:@@sig.receipt.served-api:Through the API`;
}

/** Why an image's receipt is served through the API and not as a referrer (R-SIG-054, Q-SIG-66, Q-SIG-183); empty for other formats. */
export function servedReasonWords(e: Pick<SignatureEntry, 'servedAs' | 'servedReason'>): string {
  if (e.servedAs === 'referrer') return $localize`:@@sig.receipt.reason-referrer:cosign and a cluster's policy engine find it beside the image.`;
  switch (e.servedReason) {
    case 'hides_signature':
      return $localize`:@@sig.receipt.reason-hides:The image carries an older cosign signature, which cosign stops reading once a referrer stands beside it.`;
    case 'no_referrers_api':
      return $localize`:@@sig.receipt.reason-remote:A remote or virtual repository holds the image, and Quader adds no referrer of its own there.`;
    default:
      return '';
  }
}

/** The integrity state a receipt names of one signature, in a few words (R-SIG-006): what the check said when it was issued. */
export function receiptIntegrityWords(integrity: string): string {
  switch (integrity) {
    case 'valid':
      return $localize`:@@sig.receipt.integrity-valid:matched the content`;
    case 'invalid':
      return $localize`:@@sig.receipt.integrity-invalid:did not match the content`;
    case 'no_key':
      return $localize`:@@sig.receipt.integrity-no-key:no key known`;
    case 'pending':
      return $localize`:@@sig.receipt.integrity-pending:not checked yet`;
    case 'unsupported':
      return $localize`:@@sig.receipt.integrity-unsupported:not accepted`;
    case 'malformed':
      return $localize`:@@sig.receipt.integrity-malformed:could not be read`;
    default:
      return integrity;
  }
}

/** Why a check reached its state (the closed reasons of R-SIG-006), in plain words; an unknown code is shown as it is. */
export function signatureReason(reason: string | null): string {
  switch (reason) {
    case null:
      return '';
    case 'digest_mismatch':
      return $localize`:@@sig.reason.digest:the content's digest differs from the signed one`;
    case 'subject_mismatch':
      return $localize`:@@sig.reason.subject:the signature names other content`;
    case 'signature_mismatch':
      return $localize`:@@sig.reason.signature:the signature value does not verify`;
    case 'chain_broken':
      return $localize`:@@sig.reason.chain:the certificate chain does not sign it`;
    case 'log_entry_invalid':
      return $localize`:@@sig.reason.log:its transparency-log entry does not verify`;
    case 'timestamp_invalid':
      return $localize`:@@sig.reason.timestamp:its timestamp does not verify`;
    case 'attribute_missing':
      return $localize`:@@sig.reason.attribute:a signed attribute the scheme requires is missing`;
    case 'weak_algorithm':
      return $localize`:@@sig.reason.weak:a key or a hash algorithm that is too weak to trust`;
    case 'scheme_unknown':
      return $localize`:@@sig.reason.scheme:a scheme Quader does not read`;
    case 'version_unsupported':
      return $localize`:@@sig.reason.version:a version of the scheme Quader does not read`;
    case 'limits_exceeded':
      return $localize`:@@sig.reason.limits:larger than the bounds Quader reads`;
    case 'subject_missing':
      return $localize`:@@sig.reason.subject-missing:the signed content is not stored yet`;
    case 'content_unreadable':
      return $localize`:@@sig.reason.content:the signed content could not be read`;
    case 'content_uncovered':
      return $localize`:@@sig.reason.uncovered:the artifact holds files the signature does not cover`;
    case 'publisher_mismatch':
      return $localize`:@@sig.reason.publisher-mismatch:not signed by the publisher the package names`;
    case 'publisher_unknown':
      return $localize`:@@sig.reason.publisher-unknown:a publisher Quader does not compare`;
    default:
      return reason;
  }
}

/** What a signature past the end date its signer set reads as, whatever anchor knows the signer (R-SIG-007); the date is the fact Valid until. */
export function expiredSentence(): string {
  return $localize`:@@sig.entry.expired:The signature matches the content but has expired: it is past the end date its signer set.`;
}

/** What a blocked signer's signature reads as while the block's own line is not at hand: it was lifted and the trust not computed again. */
function blockedSentence(): string {
  return $localize`:@@sig.sentence.signer-blocked:An administrator blocked this signer.`;
}

/** Why one signature was not accepted, as its sentence in the details; the measured figure is the verifier's note, in the technical details. */
function refusedSentence(reason: string | null): string {
  switch (reason) {
    case 'content_uncovered':
      return $localize`:@@sig.entry.uncovered:Not verified: the artifact holds files this signature does not cover.`;
    case 'weak_algorithm':
      return $localize`:@@sig.entry.weak:Quader does not accept this signature: it relies on a key or a hash algorithm that is too weak to trust.`;
    case 'limits_exceeded':
      return $localize`:@@sig.entry.limits:Not checked: the signature, or the artifact it signs, is larger than Quader reads.`;
    case 'version_unsupported':
      return $localize`:@@sig.entry.version:Not checked: a version of the scheme that Quader does not read.`;
    default:
      return $localize`:@@sig.entry.unsupported:Scheme not supported.`;
  }
}

/**
 * The sentence of one signature's state in the details (R-SIG-035); a blocked signer's is the block's own line. A signature held to its
 * publisher's statement says what the statement decided (R-SIG-083).
 */
export function entrySentence(e: SignatureEntry): string {
  if (e.issuedBy) return issuedSentence(e);
  if (e.trust?.state === 'blocked') return blockedSentence();
  const held = publisherSentence(e);
  if (held !== null) return held;
  switch (e.state) {
    case 'valid':
      if (e.trust?.state === 'expired') return expiredSentence();
      if (e.trust?.state === 'public' || e.trust?.state === 'internal') {
        return $localize`:@@sig.entry.trusted:The signature matches the content. A trust anchor knows the signer.`;
      }
      // The match is what the check of a registry signature found; that no anchor knows the key is the fact Trust anchor below it.
      if (e.role === 'registry') return $localize`:@@sig.entry.registry:The signature matches the content.`;
      return $localize`:@@sig.entry.untrusted:The signature matches the content. No trust anchor knows this signer.`;
    case 'no_key':
      return $localize`:@@sig.entry.no-key:No key of this signer is known, so the signature cannot be matched with the content yet.`;
    case 'invalid': {
      const why = signatureReason(e.reason);
      return why
        ? $localize`:@@sig.entry.invalid-why:The signature does not match the content: ${why}:reason:.`
        : $localize`:@@sig.entry.invalid:The signature does not match the content.`;
    }
    case 'unsupported':
      return refusedSentence(e.reason);
    case 'malformed':
      return e.reason === 'limits_exceeded' ? refusedSentence(e.reason) : $localize`:@@sig.entry.malformed:The signature could not be read.`;
    case 'failed':
      return $localize`:@@sig.entry.failed:The check of this signature failed. Quader tries again every day.`;
    default:
      return $localize`:@@sig.entry.pending:Not checked yet.`;
  }
}

/**
 * The badge of one signature's own verdict in the details (R-SIG-008, R-SIG-009), or null for a state that carries none. A signature
 * this installation made itself (`issuedBy`, npm's registry signature of a local version) carries none: Quader's signature is never the
 * badge (Q-SIG-1), and its trust is not computed (R-SIG-054).
 */
export function entryBadgeState(e: Pick<SignatureEntry, 'state' | 'trust' | 'issuedBy'>): SignatureBadgeState | null {
  if (e.issuedBy) return null;
  if (e.state === 'invalid') return 'invalid';
  if (e.state !== 'valid' && e.state !== 'no_key') return null;
  switch (e.trust?.state) {
    case 'public':
      return 'verified_public';
    case 'internal':
      return 'verified_internal';
    default:
      return 'untrusted';
  }
}

/** Why one signature's own verdict is untrusted, by its trust state (R-SIG-008): the note of its badge in the details. */
export function entryUntrustedReason(e: Pick<SignatureEntry, 'trust'>): SignatureUntrustedReason {
  switch (e.trust?.state) {
    case 'expired':
      return 'expired';
    case 'blocked':
      return 'signer_blocked';
    default:
      return 'signer_unknown';
  }
}

/**
 * The certificate's validity in the words of R-SIG-035: a short-lived certificate "valid for 10 minutes at signing" and what covers it,
 * one that expired since "expired on …" (information, not a verdict, R-SIG-007), otherwise "valid until …". `date` formats a time.
 */
export function certificateWords(
  e: Pick<SignatureEntry, 'certificateNotBefore' | 'certificateNotAfter' | 'timeProof'>,
  now: number,
  date: (iso: string) => string,
): string {
  const after = e.certificateNotAfter;
  if (!after) return '';
  const end = Date.parse(after);
  if (e.certificateNotBefore) {
    const minutes = Math.round((end - Date.parse(e.certificateNotBefore)) / 60000);
    if (minutes === 1) {
      if (e.timeProof === 'log') return $localize`:@@sig.cert.short-log-one:valid for 1\u00a0minute at signing; covered by the log entry`;
      if (e.timeProof === 'timestamp') return $localize`:@@sig.cert.short-timestamp-one:valid for 1\u00a0minute at signing; covered by the timestamp`;
      return $localize`:@@sig.cert.short-one:valid for 1\u00a0minute at signing`;
    }
    if (minutes > 0 && minutes <= 60) {
      if (e.timeProof === 'log') return $localize`:@@sig.cert.short-log:valid for ${minutes}:minutes:\u00a0minutes at signing; covered by the log entry`;
      if (e.timeProof === 'timestamp') return $localize`:@@sig.cert.short-timestamp:valid for ${minutes}:minutes:\u00a0minutes at signing; covered by the timestamp`;
      return $localize`:@@sig.cert.short:valid for ${minutes}:minutes:\u00a0minutes at signing`;
    }
  }
  const when = date(after);
  return end < now ? $localize`:@@sig.cert.expired:expired on ${when}:date:` : $localize`:@@sig.cert.valid-until:valid until ${when}:date:`;
}

/** What proves the time of a signature (R-SIG-007, R-SIG-035); a signature this installation made carries its own time. */
export function timeProofWords(e: Pick<SignatureEntry, 'timeProof'> & { readonly issuedBy?: SignatureEntry['issuedBy'] }): string {
  if (e.issuedBy) return $localize`:@@sig.time.issued:by this installation's signing identity`;
  switch (e.timeProof) {
    case 'log':
      return $localize`:@@sig.time.log:proven by the transparency log`;
    case 'timestamp':
      return $localize`:@@sig.time.timestamp:proven by a timestamp`;
    default:
      return $localize`:@@sig.time.received:received by Quader`;
  }
}

/** The time of a signature: the proven one, else Quader's receipt (R-SIG-007). */
export function signatureTime(e: Pick<SignatureEntry, 'provenAt' | 'receivedAt'>): string {
  return e.provenAt ?? e.receivedAt;
}

/** The words of an anchor's scope (R-SIG-036). */
export function anchorScopeWords(scope: SignatureAnchorScope): string {
  switch (scope) {
    case 'shipped':
      return $localize`:@@sig.scope.shipped:Shipped with Quader`;
    case 'configuration':
      return $localize`:@@sig.scope.configuration:From the Helm configuration`;
    case 'installation':
      return $localize`:@@sig.scope.installation:Added by an administrator`;
    default:
      return $localize`:@@sig.scope.project:Added by the project's Owner`;
  }
}

/** The words of an anchor's kind (R-SIG-015). */
export function anchorKindWords(kind: SignatureAnchorKind): string {
  switch (kind) {
    case 'ca':
      return $localize`:@@sig.anchor-kind.ca:CA certificate`;
    case 'openpgp':
      return $localize`:@@sig.anchor-kind.openpgp:OpenPGP key`;
    case 'public-key':
      return $localize`:@@sig.anchor-kind.public-key:Public key`;
    default:
      return $localize`:@@sig.anchor-kind.sigstore:Sigstore identity`;
  }
}

/** The words of a block's kind (R-SIG-020). */
export function blockKindWords(kind: SignatureBlockKind): string {
  switch (kind) {
    case 'fingerprint':
      return $localize`:@@sig.block-kind.fingerprint:Fingerprint`;
    case 'serial':
      return $localize`:@@sig.block-kind.serial:Issuer and serial`;
    case 'keyid':
      return $localize`:@@sig.block-kind.keyid:Key ID`;
    default:
      return $localize`:@@sig.block-kind.identity:Sigstore identity`;
  }
}

/** What a pipeline told beside its repository, ref and run, for the origin's second line; null where it told none of it. */
export function originRest(o: SignatureOrigin): SignatureOrigin['ci'] {
  const ci = o.ci;
  return ci && (typeof ci.refProtected === 'boolean' || ci.jobId || ci.sha || ci.issuer) ? ci : null;
}

/**
 * The facts of who uploaded or where it came from (R-SIG-010, R-SIG-035), one line of `.dot-separated`: a pipeline's repository, ref and
 * run are parts of their own, anything else is one. Without the time, which the screen adds. An upload that says
 * nothing of who (a caller who is not internal, Q-SIG-2240, and every page of a Bastion, bastion.md R-BAS-106) is "Uploaded" alone
 * (Q-UI-1452); a receipt says the kind of account and no name (R-SIG-051).
 */
export function originParts(o: SignatureOrigin): readonly string[] {
  if (o.kind === 'fetched' || !o.ci) return [originOf(o)];
  const [job, ...rest] = [o.ci.repositoryPath, o.ci.ref, o.ci.runId ? $localize`:@@sig.origin.run:run ${o.ci.runId}:id:` : undefined].filter(
    (p): p is string => !!p,
  );
  return job ? [$localize`:@@sig.origin.ci:Uploaded by CI job ${job}:job:`, ...rest] : [uploadedByKind('ci')];
}

/** The origin of an artifact no pipeline uploaded, in one phrase. */
function originOf(o: SignatureOrigin): string {
  if (o.kind === 'fetched') {
    const from = o.upstreamUrl ?? '';
    return from ? $localize`:@@sig.origin.fetched:Fetched from ${from}:upstream:` : $localize`:@@sig.origin.fetched-remote:Fetched from the remote's upstream`;
  }
  const name = o.principalName ?? '';
  if (!name) return uploadedByKind(o.principalKind);
  switch (o.principalKind) {
    case 'service_account':
      return $localize`:@@sig.origin.service-account:Uploaded by the service account ${name}:name:`;
    default:
      return $localize`:@@sig.origin.user:Uploaded by ${name}:name:`;
  }
}

/** An upload of which only the kind of account is known, or nothing. */
function uploadedByKind(kind: string | null): string {
  switch (kind) {
    case 'user':
      return $localize`:@@sig.origin.kind-user:Uploaded by a user`;
    case 'service_account':
      return $localize`:@@sig.origin.kind-service-account:Uploaded by a service account`;
    case 'ci':
      return $localize`:@@sig.origin.kind-ci:Uploaded by a CI job`;
    case 'anonymous':
      return $localize`:@@sig.origin.anonymous:Uploaded without signing in`;
    default:
      return $localize`:@@sig.origin.uploaded:Uploaded`;
  }
}
