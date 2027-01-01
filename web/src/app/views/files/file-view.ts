import { Component, computed, inject, input, output, resource, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import type { FilePackage, Item } from '../../api/file-reads';
import { splitRef } from '../../api/refs';
import { SignatureReads } from '../../api/signature-reads';
import type { SignatureBadgeState, SignatureGateRefusedReason, SignatureStatus } from '../../api/signatures-api';
import { filesCommands } from '../../core/project-links';
import { systemClosed } from '../../core/system-clients';
import { systemClientSentence, upstreamKeyOf } from '../../core/upstream-project';
import { AddressField } from '../../shared/address-field';
import { CopyButton } from '../../shared/copy-button';
import { ErrorNotice } from '../../shared/error-notice';
import { MalwareStatusView } from '../../shared/malware/malware-status';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { personName } from '../../shared/person-name';
import { Disclosure } from '../../shared/ui/disclosure';
import { Loading } from '../../shared/ui/loading';
import { TimeAgo } from '../../shared/ui/time-ago';
import { formatSize } from '../../features/packages/format-size';
import { nameOf } from '../../features/repositories/content/file-paths';
import { mediaTypeWord } from '../../features/repositories/content/media-type-words';
import { versionCommands } from '../../features/packages/package-links';
import { gateReasonWord } from '../signatures/gate-words';
import { CleanupBadge } from '../packages/cleanup-badge';
import { SignatureBadge } from '../signatures/signature-badge';
import { SignatureGate } from '../signatures/signature-gate';
import { SignatureReport } from '../signatures/signature-report';
import {
  hasSignatureBadge,
  noPublisherSignature,
  registryEntryOf,
  registrySignatureMark,
  registrySignatureWhose,
  signatureStateWord,
  unsupportedWords,
} from '../signatures/signature-words';
import { fileTitle } from '../../shared/blob-name';
import { fileNameFact } from '../../shared/ui/hash-details';

/** The names of a signature beside its file in a generic repository, longest first (R-SIG-032). */
const SIBLING_SUFFIXES = ['.sigstore.json', '.jws.sig', '.cose.sig', '.asc', '.sig'];

/**
 * One file of a repository (R-UI-010, Q-UI-514, R-UI-223), the view both applications compose below the file's path: the download
 * address to copy, which for a generic repository's file is in the panel of **Download** with every client's command (R-GENERIC-017,
 * Q-UI-1331), and for a file of a system repository the sentence why there is none (Q-UI-899); the facts a reader needs (size, the media
 * type in a word with the type beside it, Q-UI-1333, created, last changed, the malware scan's verdict of R-MAL-024, the signature,
 * SHA-256, a cleanup rule's scheduled deletion of the file or of its version, Q-STOR-798 and Q-STOR-803, with **Keep** where the page
 * provides it); the section **Signatures** where the application reads a file's report (`signatures`); and the closed section **Details**
 * with every checksum, into which the page projects what only it reads as `[fileDetails]` (the main installation's download statistics
 * and the file as its API describes it, Q-UI-1457). A gate's release is the act the page provides at `GATE_ACT` (R-SIG-070).
 */
@Component({
  selector: 'quader-file-view',
  imports: [AddressField, CleanupBadge, CopyButton, Disclosure, ErrorNotice, Loading, MalwareStatusView, RouterLink, SignatureBadge, SignatureGate, SignatureReport, TimeAgo],
  template: `
    @let it = item();
    <section class="file-view" aria-labelledby="file-name">
      <!-- The name stands once on the page, as the last segment of its path above with the actions (Q-UI-514); the heading of
           the section is for assistive technology. -->
      <h2 id="file-name" class="visually-hidden" translate="no">{{ name() }}</h2>

      <!-- A file of a system repository has no address to copy: its downloads by path answer 404 to every caller. One sentence
           says why where the address would stand (Q-UI-898, Q-UI-899). -->
      @if (system()) {
        <p class="content-note system-note" data-testid="file-system">{{ systemNote() }}</p>
      } @else if (disabled()) {
        <!-- A disabled repository answers every download 404 (R-REPO-005): no address, no Download, one sentence (Q-UI-965). -->
        <p class="content-note system-note" data-testid="file-disabled" i18n="@@files.disabled-note">The repository is disabled: nobody can download this file until it is enabled again.</p>
      } @else if (it.notServed === 'claimed') {
        <!-- A claim keeps the file from every client of the remote, and who manages it is the one reader it is shown to (Q-REPO-739): no
             address, no Download, the reason and what helps. -->
        <p class="content-note system-note" data-testid="file-claimed" i18n="@@files.claimed-note">This remote serves this file to no client: another repository claims its name. You see it because you manage the remote. Delete it, or have the claim changed.</p>
      } @else if ((format() !== 'generic' || refused()) && it.downloadUrl; as url) {
        <!-- A generic file's address stands in the panel of Download, beside its clients' commands (R-GENERIC-017, Q-UI-1331); a
             package format's raw file has no clients of its own for a path, and a refused file no Download, so its address stays
             here as a fact (Q-UI-882). -->
        <div class="file-address">
          <span class="field-label" i18n="@@files.download-address">Download address</span>
          <quader-address-field [value]="url" [label]="addressLabel" [copyLabel]="copyAddressLabel" />
        </div>
      }

      <dl class="facts file-facts">
        <dt i18n="@@files.fact.size">Size</dt>
        <dd>{{ size() }}</dd>
        <dt i18n="@@files.fact.media">Media type</dt>
        <!-- A word a person knows where the product has one, the media type beside it (R-GENERIC-017, Q-UI-1333). -->
        <dd class="media-type">
          @if (mediaWord(); as w) {
            <span>{{ w }}</span>&ngsp;
          }
          <code translate="no">{{ it.mediaType }}</code>
        </dd>
        <dt i18n="@@files.fact.created">Created</dt>
        <dd>
          <quader-time-ago [at]="it.created.at" />
          @if (it.created.by; as by) {
            &ngsp;<span i18n="@@files.by">by</span>&ngsp;<span translate="no" [attr.title]="by">{{ person(by) }}</span>
          }
        </dd>
        <dt i18n="@@files.fact.modified">Last changed</dt>
        <dd>
          <quader-time-ago [at]="it.modified.at" />
          @if (it.modified.by; as by) {
            &ngsp;<span i18n="@@files.by">by</span>&ngsp;<span translate="no" [attr.title]="by">{{ person(by) }}</span>
          }
        </dd>
        <!-- The package version the file belongs to, a link to its page, where the API names one (R-UI-010, Q-API-573). -->
        @if (it.package; as p) {
          <dt i18n="@@files.fact.version">Version</dt>
          <dd data-testid="file-version">
            <a [routerLink]="versionLink(p)" translate="no">{{ p.name }}&nbsp;{{ p.version }}</a>
          </dd>
        }
        @if (it.contentStatus && it.contentStatus !== 'ok') {
          <dt i18n="@@files.fact.content">Content</dt>
          <dd>
            <span class="material-icons inline bad" aria-hidden="true">error</span>
            @if (it.contentStatus === 'missing') {
              <ng-container i18n="@@files.content.missing">The stored content is missing.</ng-container>
            } @else {
              <ng-container i18n="@@files.content.corrupt">The stored content failed its checksum.</ng-container>
            }
          </dd>
        }
        <!-- The malware scan's verdict of the file's bytes (R-MAL-024, Q-UI-872); absent for a generated file and while the scanning is off. -->
        @if (it.malware; as m) {
          <dt i18n="@@files.fact.malware">Malware scan</dt>
          <dd data-testid="malware-fact"><quader-malware-status [status]="m" [digest]="it.digests?.sha256 ?? null" /></dd>
        }
        <!-- The badge of the file's signatures, or the word of a state without one (R-SIG-035); absent while the signatures are off. -->
        @if (it.signatures; as sig) {
          <dt i18n="@@files.fact.signature">Signature</dt>
          <dd data-testid="signature-fact">
            <!-- The repository's gate refuses the file now (R-SIG-074): "Refused here" with the reason, as the malware scan's fact says
                 that downloads are refused (Q-UI-882); its section Signatures says why in full and offers the release. -->
            @if (sig.refused === true) {
              <span class="gate-fact"
                ><span class="fstatus bad" data-testid="signature-refused"
                  ><span class="fstatus-main"
                    ><span class="material-icons" aria-hidden="true">block</span><span i18n="@@sig.gate.refused-here">Refused here</span></span
                  ></span
                ><span class="muted">{{ reasonWord(sig.refusedReason) }}</span></span
              >
            } @else if (badged(sig)) {
              <quader-signature-badge [state]="sig.state" [reason]="sig.untrustedReason" [stale]="sig.stale" />
            } @else if (registryFact(); as r) {
              <!-- Only a registry's signature: whose it is and what its check found, never "no signature" above it (Q-UI-2582). -->
              <span class="gate-fact" data-testid="signature-registry"
                ><span [class]="r.tone"><span class="material-icons" aria-hidden="true">{{ r.icon }}</span>{{ r.word }}</span
                >&ngsp;<span class="muted">{{ r.whose }}</span></span
              >
            } @else if (factWord(); as word) {
              <span class="muted">{{ word }}</span>
            } @else {
              <quader-loading [inline]="true" i18n="@@files.signatures.loading">Loading the signatures.</quader-loading>
            }
          </dd>
        }
        <!-- A cleanup rule scheduled the file, or the version it belongs to, for deletion (storage.md R-STOR-041, Q-STOR-798, Q-STOR-803):
             the badge a version's page shows, a link to that version for a version's mark, with its acts (Q-UI-2143, Q-UI-2153). -->
        @if (it.cleanup; as c) {
          <dt i18n="@@files.fact.cleanup">Cleanup</dt>
          <dd class="cleanup-fact" data-testid="cleanup-fact"><quader-cleanup-badge [cleanup]="c" [file]="true" [changed]="kept" /></dd>
        }
        @if (signatureOf(); as subject) {
          <dt i18n="@@files.fact.signature-of">Signature of</dt>
          <dd><a [routerLink]="subject.link" translate="no">{{ subject.name }}</a></dd>
        }
      </dl>

      <!-- The details of the signatures and the origin of the upload, one click away (R-SIG-035, R-SIG-010), where the application
           reads a file's report (Q-UI-1457). -->
      @if (signatures() && it.signatures; as sig) {
        <quader-disclosure
          class="details"
          i18n-heading="@@files.signatures"
          heading="Signatures"
          [hint]="signaturesHint(sig.state)"
          (expandedChange)="signaturesOpen.set($event)"
        >
          @if (signatureFailure(); as f) {
            <quader-error-notice [error]="f" (retry)="signatureFailure.retry()" />
          } @else if (valueOf(signatureReport); as report) {
            @if (report.gate; as g) {
              <quader-signature-gate
                [gate]="g"
                [repository]="report.repository"
                [artifacts]="[{ name: name(), sha256: report.sha256, refusedReason: sig.refusedReason ?? null }]"
                [signatures]="report.signatures"
                (changed)="signatureReport.reload(); changed.emit()"
              />
            }
            <quader-signature-report [report]="report" [format]="format()" [level]="3" />
          } @else if (signaturesOpen()) {
            <quader-loading i18n="@@files.signatures.loading">Loading the signatures.</quader-loading>
          }
        </quader-disclosure>
      }

      <quader-disclosure
        class="details"
        remember="file.details"
        i18n-heading="@@files.details"
        heading="Details"
        [hint]="detailsHint()"
        (expandedChange)="detailsChange.emit($event)"
      >
        <!-- A file's checksums are details (R-UI-283): every one whole with its copy action here, none in the facts above. The checksums
             and the lists the page projects (its download statistics) share one term column (the owner's rule of
             2026-11-29, fact-groups). -->
        <div class="fact-groups">
          <!-- The real name of a file its upstream names by a content address: the page names it by what it is built for (Q-UI-2625). -->
          @if (item().label) {
            <dl class="facts">
              <dt>{{ realName().label }}</dt>
              <dd class="digest">
                <code translate="no">{{ realName().value }}</code>
                <quader-copy-button class="on-line" [value]="realName().value" [label]="realName().copyLabel" [quiet]="true" />
              </dd>
            </dl>
          }
          <h3 i18n="@@files.checksums">Checksums</h3>
          <dl class="facts">
            @for (d of digestNames; track d[0]) {
              @if (it.digests?.[d[0]]; as value) {
                <dt translate="no">{{ d[1] }}</dt>
                <dd class="digest">
                  <code translate="no">{{ value }}</code>
                  <quader-copy-button class="on-line" [value]="value" [label]="copyDigestLabel(d[1])" [quiet]="true" />
                </dd>
              }
            }
          </dl>
          <ng-content select="[fileDetails]" />
        </div>
      </quader-disclosure>
    </section>
  `,
  styleUrl: './file-view.scss',
  // "Refused here" and its reason, and a registry's signature and whose it is, on one row, centred on each other (R-SIG-074, Q-UI-2582);
  // a scheduled deletion's badge and Keep apart.
  styles: `
    /* The badge and its Keep a gap apart, wrapping on a phone (Q-UI-2143). */
    .cleanup-fact {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-1) var(--quader-space-2);
    }
    .gate-fact {
      display: inline-flex;
      flex-wrap: wrap;
      align-items: center;
      column-gap: var(--quader-space-2);
    }
  `,
})
export class FileView {
  protected readonly valueOf = valueOf;

  /** The file, as the items API describes it (R-STOR-016) or as the Bastion's catalogue keeps it. */
  readonly item = input.required<Item>();
  /** The repository's format: Debian's sentence and the kinds a file without a signature names (R-SIG-009), a generic sibling. */
  readonly format = input('generic');
  /** The repository is disabled: the file has no address and no download (Q-UI-965). */
  readonly disabled = input(false);
  /** The application reads a file's signature report: the section Signatures (the Bastion's catalogue holds a signed file's alone). */
  readonly signatures = input(true);
  /** What Details holds, in a line under its heading: the checksums and whatever the page projects into it. */
  readonly detailsHint = input($localize`:@@files.details-hint-checksums:Every checksum of the file.`);
  /** Details was opened or closed: the page reads what it projects into it once it is open. */
  readonly detailsChange = output<boolean>();
  /**
   * A release was granted or withdrawn in the section Signatures, or the file was kept against a cleanup rule: the page reads the file
   * again for its facts and its Download.
   */
  readonly changed = output<void>();
  /** The file was kept against its cleanup rule (Q-STOR-798): the page reads it again, without the badge. */
  protected readonly kept = (): void => this.changed.emit();

  // ---- The signatures (R-SIG-035) ----
  private readonly signatureReads = inject(SignatureReads);
  protected readonly signaturesOpen = signal(false);
  /**
   * The fact of a file without a badge says what only its details hold, a registry's signature they list (Q-UI-2582) or why the signature
   * is not supported (Q-SIG-542), so the details are read at once for it; for any other file once the section is open.
   */
  private readonly factReads = computed(() => {
    const sig = this.item().signatures;
    return (sig?.state === 'none' || sig?.state === 'unsupported') && sig.refused !== true;
  });
  private readonly reportAsked = computed(
    () =>
      (this.signaturesOpen() || this.factReads()) && this.signatures() && this.item().signatures
        ? { repo: this.item().repository, path: this.item().path }
        : undefined,
    { equal: (a, b) => a?.repo === b?.repo && a?.path === b?.path },
  );
  protected readonly signatureReport = resource({
    params: this.reportAsked,
    loader: ({ params }) => this.signatureReads.file(params.repo, params.path),
  });
  /**
   * The registry's signature the fact names in place of "No signature of the publisher" (Q-UI-2582): its check's mark and whose it is.
   * None until the details are read, and none where they list no registry's signature; the fact then keeps Q-SIG-530's words.
   */
  protected readonly registryFact = computed(() => {
    if (!this.factReads() || this.item().signatures?.state !== 'none') return null;
    const e = registryEntryOf(valueOf(this.signatureReport)?.signatures ?? []);
    return e ? { ...registrySignatureMark(e.state), whose: registrySignatureWhose(e) } : null;
  });
  protected readonly signatureFailure = failureOf(this.signatureReport);
  protected readonly badged = (s: SignatureStatus): boolean => hasSignatureBadge(s);
  protected reasonWord(reason: SignatureGateRefusedReason | null | undefined): string {
    return gateReasonWord(reason ?? 'missing');
  }
  /**
   * The fact's word of a state without a badge. The member carries no hint of what the details list, and a registry's signature, this
   * installation's own or a receipt may stand there (Q-SIG-235), so `none` says what is missing, the publisher's signature, and never
   * "No signature" above a listed one (Q-SIG-530). `unsupported` says why in the details' words (Q-SIG-542), and is null while they load,
   * so that no word stands there that is then taken back; where they cannot be read it is the state's own.
   */
  protected readonly factWord = computed(() => {
    const state = this.item().signatures?.state ?? 'none';
    if (state === 'none') return noPublisherSignature().word;
    if (state !== 'unsupported') return signatureStateWord(state, null);
    const report = valueOf(this.signatureReport);
    if (report) return unsupportedWords(report.signatures).word;
    return this.signatureReport.isLoading() ? null : signatureStateWord(state, null);
  });
  protected signaturesHint(state: SignatureBadgeState): string {
    return state === 'none'
      ? $localize`:@@files.signatures-hint-no-publisher:No signature of the publisher, and where the file came from.`
      : $localize`:@@files.signatures-hint:Who signed the file, whether a trust anchor knows the signer, and where the file came from.`;
  }
  /**
   * A generic file whose name is a signature's (R-SIG-032, Q-SIG-8): "Signature of" the file beside it, by the longest suffix. The
   * file stays a file to download; the signed one carries the badge.
   */
  protected readonly signatureOf = computed<{ readonly name: string; readonly link: string[] } | null>(() => {
    if (this.format() !== 'generic') return null;
    const path = this.item().path;
    const suffix = SIBLING_SUFFIXES.find((s) => path.endsWith(s) && path.length > s.length && !path.endsWith(`/${s}`));
    if (!suffix) return null;
    const subject = path.slice(0, -suffix.length);
    return { name: nameOf(subject), link: filesCommands(this.item().repository, subject.split('/')) };
  });

  protected readonly name = computed(() => fileTitle(this.item().path, this.item().label));
  protected readonly realName = computed(() => fileNameFact(this.item().path));
  /** The page of the file's version (R-UI-111), in the project of the repository that holds the file. */
  protected versionLink(p: FilePackage): string[] {
    return versionCommands(splitRef(this.item().repository).project, this.format(), p.key, p.version);
  }
  protected readonly size = computed(() => {
    const bytes = this.item().size ?? 0;
    return bytes < 1024 ? formatSize(bytes) : `${formatSize(bytes)} (${bytes.toLocaleString()}\u00a0B)`;
  });
  /**
   * Who created or changed the file, named as the other pages name a person (`priya`), never in a principal's syntax (`user:priya`);
   * the reference is the title (Q-UI-1004). The Bastion's catalogue names nobody (R-BAS-106).
   */
  protected readonly person = personName;
  /** The malware scan's or the signature gate refuses the file here: the page offers no Download, and its address stays a fact. */
  protected readonly refused = computed(() => this.item().malware?.refused === true || this.item().signatures?.refused === true);
  /** The media type in a word a person knows, or '' for a type the product has no word for. */
  protected readonly mediaWord = computed(() => mediaTypeWord(this.item().mediaType ?? ''));
  /**
   * A file of a system repository of the project `upstream` (R-UI-193): Quader's own work reads it, and every download, by its
   * address for downloads by path and through the content route of the UI alike, answers 404 (R-REPO-070, R-REPO-075).
   */
  protected readonly system = systemClosed(() => this.item().repository);
  protected readonly systemNote = computed(() => systemClientSentence(upstreamKeyOf(this.item().repository), 'file'));

  protected readonly addressLabel = $localize`:@@files.download-address:Download address`;
  protected readonly copyAddressLabel = $localize`:@@files.copy-download-address:Copy download address`;
  protected copyDigestLabel(name: string): string {
    return $localize`:@@files.copy-digest:Copy ${name}:checksum:`;
  }
  protected readonly digestNames: readonly (readonly ['sha256' | 'sha512' | 'sha1' | 'md5', string])[] = [
    ['sha256', 'SHA-256'],
    ['sha512', 'SHA-512'],
    ['sha1', 'SHA-1'],
    ['md5', 'MD5'],
  ];
}
