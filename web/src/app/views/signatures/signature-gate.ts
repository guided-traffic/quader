import { personName } from '../../shared/person-name';
import { DecimalPipe, NgComponentOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, input, output, resource, signal } from '@angular/core';
import { ApiError } from '../../api/problem';
import { SignatureReads } from '../../api/signature-reads';
import { SignatureEntry, SignatureGatePlatform, SignatureGateRefusedReason, SignatureGateView } from '../../api/signatures-api';
import { HashDetails, checksumsOf, digestFact } from '../../shared/ui/hash-details';
import { ErrorNotice, passes } from '../../shared/error-notice';
import { asApiError, failureOf, valueOf } from '../../shared/paged-resource';
import { TimeAgo } from '../../shared/ui/time-ago';
import { GATE_ACT, GateActInputs, GateActState, SIGNATURE_ADD_ACT, SignatureAddActInputs } from '../acts';
import { gateReasonSentence } from './gate-words';
import { anchorScopeWords } from './signature-words';

/** The platforms of a refused index listed before **Show all N platforms**. */
const SHOWN_PLATFORMS = 10;

/** An artifact of the entry in the gate's repository: a stored file the gate judges, by its digest, with its own refusal when it has one. */
export interface GateArtifact {
  readonly name: string;
  readonly sha256: string;
  /** The file's own member `refusedReason` (R-SIG-073): absent while it passes. */
  readonly refusedReason?: SignatureGateRefusedReason | null;
}

/** The version a signature added at the gate signs (Q-ANS-145): its format, its package and its version. */
export interface GateSigning {
  readonly format: string;
  readonly package: string;
  readonly version: string;
}

/**
 * What a repository's gate decides of a version, an image or a file (R-SIG-074, R-SIG-073 `gate`), above its signatures: that the
 * repository serves only artifacts with a verified signature, the anchors it accepts (a removed one in red) to a reader who is told
 * them (its managers and the readers of its configuration), and the decision in the words of R-SIG-068. A refused artifact says why, and the page's place `GATE_ACT` (views/acts.ts) offers **Release for this repository**
 * to the holder of R-SIG-070's rights; a released one says so, by whom, when and why, with **Withdraw release** at the same place; one
 * that waits for its check says nothing more than **Not checked yet** (R-SIG-074). An image index that passes on its own signature says
 * of each platform that it is signed through its index (R-SIG-063); a refused one lists each platform with the decision the answer gives
 * a pull of it by its digest (Q-SIG-226): a passing one with its digest, since it is still served. A view (R-UI-223): it reads through
 * `SignatureReads`, and the acts are the page's.
 */
@Component({
  selector: 'quader-signature-gate',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [DecimalPipe, HashDetails, ErrorNotice, NgComponentOutlet, TimeAgo],
  template: `
    @let g = gate();
    <section class="sig-gate" [class.refused]="g.decision === 'refused'" data-testid="signature-gate" [attr.aria-label]="label">
      <p class="gate-head">
        <span class="material-icons inline gate-icon" aria-hidden="true">policy</span>
        <span i18n="@@sig.gate.head">This repository serves only artifacts with a verified signature.</span>
      </p>
      <!-- Null for a reader who is not told which anchors the repository accepts (R-SIG-073): no line, never "any". -->
      @if (g.anchors; as anchors) {
        <p class="gate-anchors">
          <span class="muted" i18n="@@sig.gate.accepted">Accepted trust anchors:</span>&ngsp;
          @if (anchors.length === 0) {
            <span i18n="@@sig.gate.any">Any trust anchor of this repository</span>
          } @else {
            @for (a of anchors; track a.ref; let last = $last) {
              @if (a.removed) {
                <span class="removed" data-testid="gate-anchor-removed"
                  ><span class="material-icons inline" aria-hidden="true">error</span
                  ><span><span i18n="@@sig.gate.removed">Trust anchor not in use (removed, switched off or a timestamping authority)</span>&ngsp;<code translate="no">{{ a.ref }}</code></span></span
                >
              } @else {
                <span translate="no">{{ a.title }}</span>&ngsp;<span class="muted">({{ scopeWords(a.scope) }})</span>
              }
              @if (!last) {
                <span class="muted">, </span>
              }
            }
          }
        </p>
      }
      @if (actionError(); as e) {
        <quader-error-notice [error]="e" />
      }
      @if (releasesFailure(); as f) {
        <quader-error-notice [error]="f" (retry)="releasesFailure.retry()" />
      }
      @switch (g.decision) {
        @case ('refused') {
          <div class="gate-decision" data-testid="gate-refused">
            @for (a of refusedArtifacts(); track a.artifact.sha256) {
              <p class="gate-line">
                <span class="fstatus bad"
                  ><span class="fstatus-main"
                    ><span class="material-icons" aria-hidden="true">block</span><span i18n="@@sig.gate.refused-here">Refused here</span></span
                  ></span
                >
                <span
                  >@if (refusedArtifacts().length > 1) {<span class="with-stop"><code translate="no">{{ a.artifact.name }}</code>:</span>&ngsp;}{{ sentence(a.artifact.refusedReason ?? g.reason ?? 'missing') }}</span
                >
              </p>
              <div class="gate-acts">
                @if (a.sign; as sign) {
                  @if (signAct; as slot) {
                    <ng-container *ngComponentOutlet="slot.component; inputs: sign" />
                  }
                }
                @if (gateAct; as slot) {
                  @if (slot.offered()) {
                    <ng-container *ngComponentOutlet="slot.component; inputs: a.release" />
                  }
                }
              </div>
            }
            <!-- An image index's platforms, each as the gate decides a pull of it by its digest (R-SIG-063, R-SIG-074): a passing one is
                 still served. Bounded, the rest one click away in place: the page grows, nothing in it scrolls (R-UI-215). -->
            @if (decidedPlatforms(); as ps) {
              <div class="gate-platform-decisions" data-testid="gate-platform-decisions">
                <p class="gate-platforms-head">
                  @if (passingPlatforms() === 1) {
                    <span i18n="@@sig.gate.platforms-pass-one">{ps.length, plural, =1 {1 of 1&nbsp;platform passes.} other {1 of {{ ps.length }}&nbsp;platforms passes.}}</span>
                  } @else {
                    <span i18n="@@sig.gate.platforms-pass">{ps.length, plural, =1 {{{ passingPlatforms() }} of 1&nbsp;platform pass.} other {{{ passingPlatforms() }} of {{ ps.length }}&nbsp;platforms pass.}}</span>
                  }
                  @if (passingPlatforms() > 0) {
                    &ngsp;<span i18n="@@sig.gate.platforms-by-digest">A platform that passes is still served when a client pulls it by its digest.</span>
                  }
                </p>
                <ul class="gate-platform-list">
                  @for (p of shownPlatforms(); track p.digest) {
                    <li class="gate-platform" data-testid="gate-platform" [attr.data-decision]="p.decision">
                      <span class="platform-name" translate="no">{{ p.platform }}</span>&ngsp;
                      @switch (p.decision) {
                        @case ('pass') {
                          <span class="fstatus ok"
                            ><span class="fstatus-main"
                              ><span class="material-icons" aria-hidden="true">check_circle</span><span i18n="@@sig.gate.passes">Passes</span></span
                            ></span
                          >
                          &ngsp;<span class="muted">{{ passedWords(p) }}</span>
                          <!-- The digest a client pulls the platform by is a detail behind the checksums button (R-UI-283). -->
                          &ngsp;<quader-hash-details [hashes]="[digest(p.digest)]" [label]="checksumsOf(p.platform)" />
                        }
                        @case ('refused') {
                          <span class="fstatus bad"
                            ><span class="fstatus-main"
                              ><span class="material-icons" aria-hidden="true">block</span><span i18n="@@sig.gate.refused-here">Refused here</span></span
                            ></span
                          >
                          &ngsp;<span>{{ sentence(p.reason ?? 'missing') }}</span>
                        }
                        @case ('pending') {
                          <span class="muted" i18n="@@sig.state.not-checked">Not checked yet</span>
                        }
                        @default {
                          <span class="muted" i18n="@@sig.gate.platform-not-stored">Not fetched yet: decided when a client pulls it.</span>
                        }
                      }
                    </li>
                  }
                </ul>
                @if (platformTotal() > ps.length) {
                  <p class="muted" data-testid="gate-platforms-listed" i18n="@@sig.gate.platforms-listed">{platformTotal(), plural, =1 {This covers {{ ps.length | number }} of the image's 1&nbsp;platform.} other {This covers the first {{ ps.length | number }} of the image's {{ platformTotal() | number }}&nbsp;platforms.}}</p>
                }
                @if (shownPlatforms().length < ps.length) {
                  <button type="button" class="btn btn-tertiary" data-testid="gate-platforms-all" (click)="allPlatforms.set(true)">
                    <ng-container i18n="@@sig.gate.platforms-all">Show all {{ ps.length }}&nbsp;platforms</ng-container>
                  </button>
                }
              </div>
            }
          </div>
        }
        @case ('pending') {
          <p class="gate-decision muted" data-testid="gate-pending" i18n="@@sig.state.not-checked">Not checked yet</p>
        }
        @default {
          @if (g.passedBy?.kind === 'release') {
            <div class="gate-decision" data-testid="gate-released">
              <p class="gate-line">
                <span class="fstatus"
                  ><span class="fstatus-main"
                    ><span class="material-icons" aria-hidden="true">lock_open</span><span i18n="@@sig.gate.released">Released for this repository</span></span
                  ></span
                >
                @if (releaseOf(); as rel) {
                  &ngsp;<span class="muted"
                    ><ng-container i18n="@@sig.gate.released-by">by {{ principal(rel.releasedBy) }}</ng-container>&ngsp;<quader-time-ago
                      [at]="rel.releasedAt"
                      absolute="title"
                  /></span>
                }
              </p>
              @if (releaseOf(); as rel) {
                @if (rel.reason) {
                  <p class="release-reason"><span class="muted" i18n="@@sig.gate.release-reason">Reason:</span>&ngsp;<span translate="no">{{ rel.reason }}</span></p>
                }
                @if (gateAct; as slot) {
                  @if (slot.offered() && withdrawal(); as act) {
                    <ng-container *ngComponentOutlet="slot.component; inputs: act" />
                  }
                }
              }
            </div>
          } @else {
            <p class="gate-decision gate-line" data-testid="gate-pass">
              <span class="fstatus ok"
                ><span class="fstatus-main"
                  ><span class="material-icons" aria-hidden="true">check_circle</span><span i18n="@@sig.gate.passes">Passes</span></span
                ></span
              >&ngsp;<span i18n="@@sig.gate.passes-why">A signature this repository accepts verifies it.</span>
            </p>
            @if (throughIndex() && platforms().length > 0) {
              <ul class="gate-platforms" data-testid="gate-platforms">
                @for (p of platforms(); track p) {
                  <li><span class="dot-separated"><span translate="no">{{ p }}</span><span i18n="@@sig.gate.through-index">Signed through its image index</span></span></li>
                }
              </ul>
              @if (platformTotal() > platforms().length) {
                <p class="muted" i18n="@@sig.gate.platforms-listed">{platformTotal(), plural, =1 {This covers {{ platforms().length | number }} of the image's 1&nbsp;platform.} other {This covers the first {{ platforms().length | number }} of the image's {{ platformTotal() | number }}&nbsp;platforms.}}</p>
              }
            }
          }
        }
      }
    </section>
  `,
  styles: `
    :host {
      display: block;
    }
    .sig-gate {
      max-inline-size: var(--quader-settings-measure);
      margin-block: 0 var(--quader-space-4);
      padding: var(--quader-space-3) var(--quader-space-4);
      border: 1px solid var(--quader-border);
      border-radius: var(--quader-radius-m);
    }
    .sig-gate p {
      margin: 0 0 var(--quader-space-2);
    }
    .sig-gate > :last-child,
    .gate-decision > :last-child {
      margin-block-end: 0;
    }
    .gate-head {
      font-weight: 600;
    }
    .gate-icon {
      color: var(--quader-text-muted);
    }
    .gate-anchors,
    .release-reason {
      overflow-wrap: anywhere;
    }
    .release-reason {
      white-space: pre-line;
    }
    /* A removed anchor holds its icon and its words together as a status does (.fstatus-main): one inline flex box, so that no line
       breaks between the icon and the first word; its words may wrap beside the icon, which stays on their first line. */
    .removed {
      display: inline-flex;
      align-items: flex-start;
      color: var(--quader-status-bad);
    }
    .muted {
      color: var(--quader-text-muted);
    }
    .gate-platforms {
      margin: var(--quader-space-1) 0 0;
      padding-inline-start: var(--quader-space-5);
    }
    .gate-platform-decisions {
      margin-block-start: var(--quader-space-3);
    }
    .gate-platform-list {
      margin: 0;
      padding: 0;
      list-style: none;
    }
    /* One platform per line: its name, its decision and why, and a passing one's digest; what does not fit wraps under it. */
    .gate-platform {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      column-gap: var(--quader-space-2);
      row-gap: var(--quader-space-1);
      padding-block: var(--quader-space-1);
      border-block-start: 1px solid var(--quader-border);
    }
    .platform-name {
      min-inline-size: 7rem;
      font-weight: 600;
    }
    /* The acts under a refused artifact side by side: Add signature and the release (gate-act.ts, signature-add-act.ts). */
    .gate-acts {
      display: flex;
      flex-wrap: wrap;
      column-gap: var(--quader-space-2);
    }
    /* A decision's status and its sentence or who released it: one row centred on each other, the sentence under it where it does not fit. */
    .gate-line {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      column-gap: var(--quader-space-2);
      row-gap: var(--quader-space-1);
    }
  `,
})
export class SignatureGate {
  private readonly api = inject(SignatureReads);
  /** The release and the withdrawal the page provides (R-SIG-070, views/acts.ts); none in an application without its acts. */
  protected readonly gateAct = inject(GATE_ACT, { optional: true });
  /** Add signature the page provides (Q-ANS-145, views/acts.ts); none in an application without its acts. */
  protected readonly signAct = inject(SIGNATURE_ADD_ACT, { optional: true });

  readonly gate = input.required<SignatureGateView>();
  /** `<project>/<key>` of the gate's repository. */
  readonly repository = input.required<string>();
  /** The artifacts of the entry in this repository: the file, or the version's files. */
  readonly artifacts = input.required<readonly GateArtifact[]>();
  /** The entry's signatures: whether the one that passed is the index's own. */
  readonly signatures = input<readonly SignatureEntry[]>([]);
  /** An image index's platforms, each signed through the index when the index passes on its own signature. */
  readonly platforms = input<readonly string[]>([]);
  /** How many platforms the index names: more than are listed past the server's bound (Q-OCI-86080). */
  readonly platformTotal = input(0);
  /** The version a signature added here signs; null where none can be added (a remote repository, a file's page). */
  readonly signing = input<GateSigning | null>(null);
  /** A release was granted or withdrawn: the page reads the answers again. */
  readonly changed = output<void>();

  /** Whether an act of the page runs here, and its refusal, shown above the decision (R-UI-216). */
  private readonly busy = signal(false);
  protected readonly actionError = signal<ApiError | null>(null);
  private readonly actState: GateActState = { busy: this.busy, error: this.actionError };
  private readonly emitChanged = (): void => this.changed.emit();
  protected readonly principal = personName;
  protected readonly scopeWords = anchorScopeWords;
  protected readonly sentence = gateReasonSentence;
  protected readonly label = $localize`:@@sig.gate.label:Signature check of this repository`;

  /** The artifacts the gate refuses: those whose own member says so, else all of them (a file's answer has only its gate). */
  protected readonly refusedArtifacts = computed(() => {
    const all = this.artifacts();
    const own = all.filter((a) => a.refusedReason && a.refusedReason !== 'pending');
    const gate = this.gate();
    return (own.length > 0 ? own : all).map((artifact) => {
      const release: GateActInputs = {
        act: 'release',
        place: 'gate',
        repository: this.repository(),
        artifact: { name: artifact.name, sha256: artifact.sha256, reason: artifact.refusedReason ?? gate.reason ?? 'missing' },
        state: this.actState,
        changed: this.emitChanged,
      };
      return { artifact, release, sign: this.signInputs(artifact.refusedReason ?? gate.reason ?? 'missing') };
    });
  });

  /** Whether every platform of a refused index is listed, not only the first ones. */
  protected readonly allPlatforms = signal(false);
  /** A refused image index's platforms with their own decisions (R-SIG-073 `platforms`); null for anything else. */
  protected readonly decidedPlatforms = computed(() => {
    const g = this.gate();
    return g.decision === 'refused' && g.platforms && g.platforms.length > 0 ? g.platforms : null;
  });
  protected readonly passingPlatforms = computed(() => (this.decidedPlatforms() ?? []).filter((p) => p.decision === 'pass').length);
  protected readonly shownPlatforms = computed(() => {
    const all = this.decidedPlatforms() ?? [];
    return this.allPlatforms() ? all : all.slice(0, SHOWN_PLATFORMS);
  });

  /** What passed a platform: a release, else a signature the repository accepts (its own, or another index's that lists it). */
  protected passedWords(p: SignatureGatePlatform): string {
    return p.passedBy?.kind === 'release'
      ? $localize`:@@sig.gate.released:Released for this repository`
      : $localize`:@@sig.gate.passes-why:A signature this repository accepts verifies it.`;
  }

  protected readonly checksumsOf = checksumsOf;
  protected readonly digest = digestFact;

  /** The inputs of Add signature for an artifact refused for `reason`: only for want of a signature, where the page offers it. */
  private signInputs(reason: SignatureGateRefusedReason): SignatureAddActInputs | null {
    const s = this.signing();
    if (!s || reason !== 'missing' || !this.signAct?.offered()) return null;
    return { repository: this.repository(), place: 'gate', format: s.format, package: s.package, version: s.version, changed: this.emitChanged };
  }

  /** The passing signature is the index's own (it names no platform): every platform passes through it. */
  protected readonly throughIndex = computed(() => {
    const by = this.gate().passedBy;
    if (by?.kind !== 'signature' || by.signature === null) return false;
    const entry = this.signatures().find((e) => e.id === by.signature);
    return entry !== undefined && !entry.platform;
  });

  /** The repository's releases, read while the entry passes by one: who granted it, when and why. */
  private readonly releases = resource({
    params: () => (this.gate().passedBy?.kind === 'release' ? { repository: this.repository() } : undefined),
    loader: async ({ params }) => {
      try {
        return await this.api.releases(params.repository);
      } catch (e) {
        // A refusal leaves the release without its grantor; a failure that may pass is shown and read again by its notice
        // (R-UI-216): taken for none, the reason and **Withdraw release** stayed away until the page was opened again.
        if (passes(asApiError(e))) throw e;
        return [];
      }
    },
  });
  protected readonly releasesFailure = failureOf(this.releases);
  protected readonly releaseOf = computed(() => {
    const digests = new Set(this.artifacts().map((a) => a.sha256));
    return (valueOf(this.releases) ?? []).find((r) => digests.has(r.sha256)) ?? null;
  });

  /** The withdrawal of the release the entry passes by, at the page's place. */
  protected readonly withdrawal = computed<GateActInputs | null>(() => {
    const rel = this.releaseOf();
    if (!rel) return null;
    const name = this.artifacts().find((a) => a.sha256 === rel.sha256)?.name ?? rel.sha256;
    return {
      act: 'withdraw',
      place: 'gate',
      repository: this.repository(),
      artifact: { name, sha256: rel.sha256, reason: this.gate().reason ?? 'missing' },
      state: this.actState,
      changed: this.emitChanged,
    };
  });
}
