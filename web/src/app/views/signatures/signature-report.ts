import { keyOwnerName } from '../../shared/signatures/key-name';
import { formatTime } from '../../shared/time-format';
import { TimePipe } from '../../shared/time-pipe';
import { ChangeDetectionStrategy, Component, LOCALE_ID, computed, inject, input, resource } from '@angular/core';
import { SignatureReads } from '../../api/signature-reads';
import { SignatureBadgeState, SignatureCovering, SignatureEntry, SignatureOrigin } from '../../api/signatures-api';
import { FormatCatalog } from '../../core/format-names';
import { Schema } from '../../api/types';
import { formatSize } from '../../features/packages/format-size';
import { valueOf } from '../../shared/paged-resource';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { Disclosure } from '../../shared/ui/disclosure';
import { HashDetails, HashFact, fingerprintFact, fingerprintsOf, keyIdFact, revisionFact } from '../../shared/ui/hash-details';
import { TimeAgo } from '../../shared/ui/time-ago';
import { EXTERNAL_REL } from '../../features/packages/package-links';
import { publishedFrom } from './publisher-words';
import { SignatureBadge } from './signature-badge';
import {
  anchorScopeWords,
  apkIndexSentence,
  attestationType,
  certificateWords,
  debianIndexSentence,
  entryBadgeState,
  entryKind,
  entrySentence,
  expiredSentence,
  isReceipt,
  knownKindsSentence,
  noPublisherSignature,
  originWords,
  receiptIntegrityWords,
  receiptMalwareWords,
  receiptVulnerabilityWords,
  registryEntryMark,
  servedReasonWords,
  servedWords,
  signatureStateSentence,
  signatureStateWord,
  signatureTime,
  timeProofWords,
  unsupportedWords,
} from './signature-words';
import { pathWords } from '../../shared/blob-name';

type SignatureReceiptSignature = Schema<'SignatureReceiptSignature'>;

/** What a version's repository and a stored file answer alike (R-SIG-034): the badge, the signatures, the attestations, the origin. */
export interface SignatureReportView {
  readonly state: SignatureBadgeState;
  readonly stale: boolean;
  readonly signatures: readonly SignatureEntry[];
  readonly attestations: readonly SignatureEntry[];
  /** This installation's receipt is queued and follows the checks (R-SIG-053). */
  readonly receiptPending: boolean;
  readonly covering: readonly SignatureCovering[];
  readonly origin: SignatureOrigin | null;
  /** The class of the repository the report is of; absent for a stored file's. */
  readonly class?: 'local' | 'remote' | 'virtual';
}

/**
 * The details of an artifact's signatures (R-SIG-035, R-SIG-010, R-SIG-024, R-SIG-030): one sentence with the badge first, which is all
 * a plain user needs, then who uploaded it or where it was fetched from, then each signature with the kind in plain words, the signer,
 * the issuer, when it was signed and what proves it, the certificate's validity, the trust anchor that knows the signer and its scope,
 * a block's date and reason, a CI job's project, ref and run, and **Download original**; the identifiers, the chain, the log entries and
 * where it is attached are one fold further. A signature held to a publisher statement (R-SIG-083) names it under **Published from** and
 * says its verdict in the statement's words; its identity, issuer, CI claims and statement move into the fold. An OCI image's attestations and SBOMs stand apart in a table of their own, never as tags.
 * What this installation signed itself (R-SIG-056) carries no badge and never reads as a signer no anchor knows: npm's registry
 * signature as "Origin confirmed by registry · this installation" with its key ID, and under **Attestations** the receipt with its issue
 * time, the malware state it names, where it is served and why, and **Download attestation**, the rest of its statement one fold further.
 * A Debian package says that apt checks the index and lists the releases that cover it, a package of a local or virtual apk repository
 * that apk checks the repository's signed index; a Terraform remote's provider lists the
 * upstream's signed SHA256SUMS that names its zips. Every text a signature carries is text,
 * never markup. `level` is the level of the report's headings: 2 in a tab of the version page, 3 inside a section of the file page.
 * The origin's facts and every signature's and receipt's facts put their values at one x (`.fact-groups`, each signature a subgrid of
 * it); a signature's Technical details keep their own column inside their fold; a signature's Download starts its label at the
 * section's edge.
 */
@Component({
  selector: 'quader-signature-report',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [DataTable, TimePipe, Disclosure, HashDetails, SignatureBadge, TimeAgo],
  templateUrl: './signature-report.html',
  styleUrl: './signature-report.scss',
})
export class SignatureReport {
  protected readonly pathWords = pathWords;
  private readonly catalog = inject(FormatCatalog);
  protected readonly revisionFact = revisionFact;
  /** The name of the button that holds the commit a CI built the artifact from. */
  protected readonly commitLabel = $localize`:@@sig.origin.commit-label:Commit of the build`;
  private readonly reads = inject(SignatureReads);
  private readonly locale = inject(LOCALE_ID);

  readonly report = input.required<SignatureReportView>();

  /** A signer Quader knows nothing of but its key's identifiers (R-UI-283): never named by them. */
  protected readonly unknownKey = $localize`:@@sig.key.unknown:An unknown key`;

  /** A signature's key, whole, behind the button: its fingerprint and the key ID it names, where they differ. */
  protected keyHashes(e: Pick<SignatureEntry, 'fingerprint' | 'keyId' | 'issuedBy'>): readonly HashFact[] {
    const facts: HashFact[] = [];
    const fingerprint = e.fingerprint ?? e.issuedBy?.fingerprint;
    if (fingerprint) facts.push(fingerprintFact(fingerprint));
    if (e.keyId && e.keyId !== fingerprint) facts.push(e.issuedBy ? keyIdFact(e.keyId, $localize`:@@signing.fact.keyid:npm key ID`) : keyIdFact(e.keyId));
    return facts;
  }

  protected keyLabel(e: Pick<SignatureEntry, 'signer' | 'issuedBy'>): string {
    return fingerprintsOf(e.issuedBy ? this.identityName(e) : (e.signer ?? this.unknownKey));
  }

  /** The signing identity of this installation's own signature by its common name, else its organisation, else the whole subject. */
  protected identityName(e: Pick<SignatureEntry, 'issuedBy'>): string {
    const subject = e.issuedBy?.subject ?? '';
    return keyOwnerName(subject) ?? subject;
  }
  /** The format of the artifact: Debian's sentence, and the kinds a version without a signature names. */
  readonly format = input.required<string>();
  readonly level = input<2 | 3>(2);
  /** Show each signature's repository: a version held by several repositories, or read through a virtual one. */
  readonly showRepository = input(false);

  protected readonly entryLevel = computed(() => this.level() + 1);
  /** The signatures cover more than one file: each names its file. */
  protected readonly severalFiles = computed(() => new Set(this.report().signatures.map((e) => e.path ?? '')).size > 1);
  protected readonly deb = computed(() => this.format() === 'deb');
  /** A package of a local or virtual apk repository: apk checks the repository's own signed index (R-APK-024). */
  protected readonly apkIndex = computed(() => this.format() === 'apk' && (this.report().class === 'local' || this.report().class === 'virtual'));
  /** Quader's receipts stand apart from the attestations of others under Attestations (R-SIG-056); the others keep their table. */
  protected readonly receipts = computed(() => this.report().attestations.filter(isReceipt));
  protected readonly otherAttestations = computed(() => this.report().attestations.filter((e) => !isReceipt(e)));
  /** The receipt is queued and none is listed yet: the details say that it follows (R-SIG-053, R-SIG-056). */
  protected readonly receiptFollows = computed(() => this.report().receiptPending && this.receipts().length === 0);
  /** No badge, yet the list below holds a registry's signature or this installation's own (Q-SIG-235). */
  private readonly listedWithoutPublisher = computed(() => {
    const r = this.report();
    return r.state === 'none' && (r.signatures.length > 0 || this.receipts().length > 0);
  });
  /** The words of a state without a badge that its signatures refine: a publisher not compared (R-SIG-083), a weak algorithm (Q-SIG-542). */
  private readonly refined = computed(() => {
    if (this.listedWithoutPublisher()) return noPublisherSignature();
    const r = this.report();
    return r.state === 'unsupported' ? unsupportedWords(r.signatures) : null;
  });
  protected readonly sentence = computed(() => this.refined()?.sentence ?? (this.expired() ? expiredSentence() : signatureStateSentence(this.report().state)));
  /**
   * The signatures that make an untrusted badge, where each fell for a reason of its own, a block (R-SIG-020) or the end date its signer
   * set (R-SIG-007); empty where one of them has a signer no anchor knows, which is what the badge's own sentence says.
   */
  private readonly fallen = computed(() => {
    const r = this.report();
    if (r.state !== 'untrusted') return [];
    const counting = r.signatures.filter(
      (e) => (e.role === 'publisher' || e.role === 'provenance') && (e.state === 'valid' || e.state === 'no_key'),
    );
    return counting.every((e) => e.trust?.state === 'blocked' || e.trust?.state === 'expired') ? counting : [];
  });
  /** The block that decides an untrusted badge: its sentence names the block instead of saying that no anchor knows the signer. */
  protected readonly blockedBy = computed(() => this.fallen().find((e) => e.trust?.block)?.trust?.block ?? null);
  /** Every signature that makes the untrusted badge is past the end date its signer set. */
  protected readonly expired = computed(() => this.fallen().length > 0 && this.fallen().every((e) => e.trust?.state === 'expired'));
  protected readonly stateWord = computed(() => this.refined()?.word ?? signatureStateWord(this.report().state));

  /** The kinds the format declares that count for the badge (R-SIG-009), read only for an artifact without a signature. */
  private readonly formats = resource({
    params: () => (this.report().state === 'none' && !this.deb() ? { format: this.format() } : undefined),
    loader: async ({ params }) => {
      try {
        const f = (await this.catalog.formats()).find((d) => d.name === params.format);
        return f ? f.signatureKinds.filter((k) => k.role === 'publisher' || k.role === 'provenance').map((k) => k.name) : null;
      } catch {
        return null;
      }
    },
  });
  protected readonly kindsSentence = computed(() => knownKindsSentence(valueOf(this.formats) ?? null));

  protected readonly kind = entryKind;
  protected readonly attestationType = attestationType;
  protected readonly publishedFrom = publishedFrom;
  protected readonly externalRel = EXTERNAL_REL;
  protected readonly entrySentence = entrySentence;
  protected readonly badgeOf = entryBadgeState;
  protected readonly registryMark = registryEntryMark;
  protected readonly time = signatureTime;
  protected readonly proof = timeProofWords;
  protected readonly scopeWords = anchorScopeWords;
  protected readonly originText = originWords;
  protected readonly debSentence = debianIndexSentence();
  protected readonly apkSentence = apkIndexSentence();
  protected readonly size = formatSize;

  protected certificate(e: SignatureEntry): string {
    return certificateWords(e, Date.now(), (iso) => formatTime(iso, { part: 'date' }));
  }

  /** The claims of a CI job a certificate carries, as lines (R-SIG-005): its source and ref, its run, its build configuration. */
  protected ciLines(e: SignatureEntry): string[] {
    const ci = e.ci;
    if (!ci) return [];
    const source = [ci.sourceRepositoryUri, ci.sourceRepositoryRef].filter((v): v is string => !!v).join(' · ');
    return [source, ci.runInvocationUri, ci.buildConfigUri].filter((v): v is string => !!v);
  }

  protected algorithms(e: SignatureEntry): string {
    return [e.algorithm, e.hashAlgorithm].filter((v): v is string => !!v).join(' · ');
  }

  /** The state of a covering release without a badge, by why its signatures were not accepted, as the artifact's own (Q-SIG-542). */
  protected coveringWord(c: SignatureCovering): string {
    return c.state === 'unsupported' ? unsupportedWords(c.signatures).word : signatureStateWord(c.state);
  }
  protected readonly malwareWords = receiptMalwareWords;
  protected readonly vulnerabilityWords = receiptVulnerabilityWords;
  protected readonly served = servedWords;
  protected readonly servedReason = servedReasonWords;
  protected readonly integrityWords = receiptIntegrityWords;

  protected entryId(e: SignatureEntry, i: number): string {
    return `sig-entry-${e.id}-${i}`;
  }

  /** When the receipt was issued: the statement's own time, else when its signature was stored. */
  protected issuedAt(e: SignatureEntry): string {
    return e.attestation?.issuedAt ?? e.claimedAt ?? e.receivedAt;
  }

  /** The receipt's download through the API (R-SIG-054); none for a retired identity's, which the route does not serve (Q-SIG-191). */
  protected receiptDownload(e: SignatureEntry): string | null {
    if (e.issuedBy?.state === 'retired' || !e.repository || !e.location) return null;
    return this.reads.attestationUrl(e.repository, e.location);
  }

  /** One signature a receipt names, in a line: its kind and what its check said when the receipt was issued. */
  protected receiptSignatureLine(s: SignatureReceiptSignature): string {
    const kind = entryKind({ role: s.role as SignatureEntry['role'], scheme: s.scheme as SignatureEntry['scheme'], identity: s.identity });
    return `${kind} · ${receiptIntegrityWords(s.integrity)}`;
  }

  protected readonly attestationColumns: readonly TableColumn[] = [
    { id: 'type', label: $localize`:@@sig.att.type:Type`, width: '14rem', prefer: true },
    { id: 'platform', label: $localize`:@@sig.att.platform:Platform` },
    { id: 'size', label: $localize`:@@sig.att.size:Size`, numeric: true },
    { id: 'received', label: $localize`:@@sig.att.received:Received` },
    { id: 'download', label: $localize`:@@sig.att.download:Download`, hideLabel: true },
  ];
  protected readonly attestationCaption = $localize`:@@sig.att.caption:Attestations and SBOMs of this image`;
  protected readonly technicalHeading = $localize`:@@sig.technical:Technical details`;
  protected readonly imageWord = $localize`:@@sig.att.image:Image`;
}
