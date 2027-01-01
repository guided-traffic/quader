import { Component, computed, effect, inject, input, output, resource, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { ApiError } from '../../api/problem';
import { RepositorySignatureSettings, SignatureAnchor, SignatureGatePreview, SignaturesApi } from '../../api/signatures-api';
import { SessionStore } from '../../core/session-store';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError, failureOf, valueOf } from '../../shared/paged-resource';
import { sectionDraft } from '../../shared/section-draft';
import { gateReasonWord, previewQuestion, previewReasonLines, previewRefused, previewStateLine } from '../../views/signatures/gate-words';
import { anchorKindWords, anchorScopeWords } from '../../views/signatures/signature-words';
import { keyOwnerName } from '../../shared/signatures/key-name';
import { Checkbox } from '../../shared/ui/checkbox';
import { Disclosure } from '../../shared/ui/disclosure';
import { GateOrder, gateOrder } from './signature-gate-order';
import { Busy } from '../../shared/ui/busy';

/** One trust anchor the repository can accept, by its reference `<scope>/<key>` (R-SIG-061). */
export interface GateAnchorOption {
  readonly ref: string;
  readonly title: string;
  /** What identifies it: kind, where it comes from, the owner of its first named key. */
  readonly facts: string;
  /** It matches nothing now: switched off, or a project anchor while project anchors are switched off. */
  readonly off: boolean;
  /** A stored reference that names no anchor any more, or a timestamping authority (R-SIG-061): shown as **Trust anchor not in use (removed, switched off or a timestamping authority)**. */
  readonly removed: boolean;
}

/** The members of `signatures` a save changes; an absent member stays as stored. */
export type SignatureSettingsChange = Partial<RepositorySignatureSettings>;

/**
 * The formats whose signatures a remote fetches on their own (R-SIG-026): the server's adapters with `formats.SignatureFetcher`. npm and
 * PyPI are among them: their documents name a version's attestations and a file's provenance, and the ones a gate counts are fetched
 * apart (npm's registry signature stands in the document and passes no gate, R-SIG-062). Every other format brings its signatures with
 * what a client fetches.
 */
const FETCHED_APART: ReadonlySet<string> = new Set(['oci', 'generic', 'npm', 'pypi']);

/** The fields of the section, as a recent sign-in keeps them. */
interface GateDraft {
  readonly onlyVerified: boolean;
  readonly chosen: boolean;
  readonly refs: readonly string[];
  readonly fetch: boolean;
}

/**
 * The anchors of the repository's scope that know signers, as options; a stored reference that names none of them is a removed one: its
 * anchor is gone, or it is a timestamping authority, which proves a time (R-SIG-061).
 */
export function anchorOptions(
  installation: readonly SignatureAnchor[],
  project: readonly SignatureAnchor[],
  projectAnchorsOn: boolean,
  stored: readonly string[],
): readonly GateAnchorOption[] {
  const option = (a: SignatureAnchor): GateAnchorOption => {
    // The material by its owner's words, never by its fingerprint (R-UI-283).
    const id = a.fingerprints.map((f) => keyOwnerName(f.subject)).find((n) => n !== null) ?? '';
    return {
      ref: `${a.scope}/${a.key}`,
      title: a.title,
      facts: [anchorKindWords(a.kind), anchorScopeWords(a.scope), id].filter((v) => v !== '').join(' · '),
      off: a.scope === 'project' ? !projectAnchorsOn : !a.enabled,
      removed: false,
    };
  };
  const rank = { shipped: 0, configuration: 1, installation: 2, project: 3 } as const;
  const known = [...installation.filter((a) => a.scope !== 'project'), ...project]
    .filter((a) => a.ca?.use !== 'timestamping')
    .sort((a, b) => rank[a.scope] - rank[b.scope] || a.title.localeCompare(b.title))
    .map(option);
  const refs = new Set(known.map((o) => o.ref));
  const removed = stored
    .filter((r) => !refs.has(r))
    .map((ref): GateAnchorOption => ({ ref, title: ref, facts: '', off: true, removed: true }));
  return [...known, ...removed];
}

/**
 * The closed section **Signatures** of a repository's settings page (R-SIG-074, R-SIG-061, R-SIG-040), never part of the creation
 * form. First **Only artifacts with a verified signature can be downloaded from this repository**, unchecked by default; checked, the
 * **Accepted trust anchors**: any anchor of the repository (with the sentence of Q-SIG-76 that this includes the public Sigstore) or
 * these anchors, ticked from the scope's anchors with their kind, source and fingerprint, a removed one in red. Under them the stored
 * setting's state from the preview of R-SIG-072 when the section opens, with a link to the refused downloads for the readers of the
 * security dashboard, and under it that the preview counts only what the caller may read (Q-SIG-506). A narrowing whose preview refuses anything asks first, with the numbers per reason and up to 20 examples. A writer
 * who may not weaken the gate (an Owner) sees what would weaken it read-only, and a narrowing stays open (the order of R-SIG-061). A
 * Debian repository says why it has no such setting; while the installation's checks are switched off the section says so. A remote
 * repository adds **Fetch the upstream's signatures** (R-SIG-026). On a remote that passes its artifacts through the gate stays off and
 * read-only with the reason (`keepsNoCopy`, Q-UI-2114). One save writes the members that changed, with the page's `ETag`.
 */
@Component({
  selector: 'quader-repository-signatures',
  imports: [Busy, Checkbox, Disclosure, ErrorNotice, RouterLink],
  template: `
    <quader-disclosure
      i18n-heading="@@repo.signatures.heading"
      heading="Signatures"
      [hint]="hint()"
      [note]="dirty() ? unsavedNote : ''"
      [(expanded)]="expanded"
      (expandedChange)="opened.set(opened() || $event)"
    >
      <form data-agent-form="updateRepository" (submit)="submit($event)" novalidate data-testid="repo-signatures">
        @if (failure(); as e) {
          <quader-error-notice [error]="e" />
        }

        @if (deb()) {
          <!-- apt checks the index, not a package (Q-SIG-80): nothing is offered. -->
          <p class="hint" data-testid="gate-deb" i18n="@@repo.gate.deb">
            apt checks the signature of this repository's index, not of a package. This setting is not available for Debian repositories.
          </p>
        } @else {
          @if (checksOff()) {
            <p class="banner-warning" role="note" data-testid="gate-checks-off">
              <span class="material-icons inline warn" aria-hidden="true">warning</span>
              <span i18n="@@repo.gate.checks-off">Signature checks are switched off in this installation. This setting does not apply.</span>
            </p>
          }
          <quader-checkbox
            [checked]="onlyVerified()"
            [disabled]="readOnly() || (storedOn() && !canWeaken()) || heldOff()"
            [unavailable]="heldOff() ? noCopyText : ''"
            [describedBy]="lockedOn() ? 'repo-gate-note' : null"
            [help]="gateHelp()"
            [about]="gateName"
            (checkedChange)="setOn($event)"
          >
            <ng-container i18n="@@repo.gate.only-verified">Only artifacts with a verified signature can be downloaded from this repository</ng-container>
          </quader-checkbox>
          <!-- What the box does is its help (R-UI-267); who may loosen it stays visible, one line (Q-UI-1628). -->
          @if (lockedOn()) {
            <div id="repo-gate-note" class="notes">
              <p class="hint" data-testid="gate-locked" i18n="@@repo.gate.locked">Only an administrator or someone who triages security findings can loosen this.</p>
            </div>
          }

          @if (onlyVerified()) {
            <fieldset class="anchors" data-testid="gate-anchors">
              <legend i18n="@@repo.gate.accepted">Accepted trust anchors</legend>
              <label class="check-row">
                <input type="radio" name="gate-anchors" [checked]="!chosen()" [disabled]="readOnly() || (lockedOn() && storedAnchors().length > 0)" (change)="choose(false)" />
                <span class="choice-text">
                  <span i18n="@@repo.gate.any">Any trust anchor of this repository</span>
                  @if (!chosen()) {
                    <span class="warn-line" data-testid="gate-any-warning">
                      <span class="material-icons inline warn" aria-hidden="true">warning</span
                      ><span i18n="@@repo.gate.any-warning">This includes the public Sigstore, where anyone can sign. Choose anchors to accept only your own signers.</span>
                    </span>
                  }
                </span>
              </label>
              <label class="check-row">
                <input type="radio" name="gate-anchors" [checked]="chosen()" [disabled]="readOnly()" (change)="choose(true)" />
                <span i18n="@@repo.gate.these">These trust anchors</span>
              </label>
              @if (chosen()) {
                @if (anchorsFailure(); as f) {
                  <quader-error-notice [error]="f" (retry)="anchorsFailure.retry()" />
                } @else if (options().length === 0) {
                  <p class="hint anchor-list" i18n="@@repo.gate.no-anchors">No trust anchor applies to this repository yet.</p>
                } @else {
                  <ul class="anchor-list" data-testid="gate-anchor-list">
                    @for (o of options(); track o.ref) {
                      <li>
                        <label class="check-row">
                          <input
                            type="checkbox"
                            [checked]="refs().includes(o.ref)"
                            [disabled]="readOnly() || !mayToggle(o.ref)"
                            (change)="tick(o.ref, $any($event.target).checked)"
                          />
                          <span class="choice-text">
                            @if (o.removed) {
                              <span class="removed" data-testid="gate-option-removed"
                                ><span i18n="@@sig.gate.removed">Trust anchor not in use (removed, switched off or a timestamping authority)</span>&ngsp;<code translate="no">{{ o.ref }}</code></span
                              >
                            } @else {
                              <span translate="no">{{ o.title }}</span>
                              <span class="secondary detail">{{ o.facts }}@if (o.off) {&ngsp;· <ng-container i18n="@@repo.gate.off">switched off, matches nothing</ng-container>}</span>
                            }
                          </span>
                        </label>
                      </li>
                    }
                  </ul>
                }
                @if (chosen() && refs().length === 0) {
                  <p class="field-error" role="alert" data-testid="gate-choose" i18n="@@repo.gate.choose">Choose at least one trust anchor.</p>
                }
              }
            </fieldset>
          }

          @if (storedPreview(); as p) {
            <p class="state-line" data-testid="gate-state">
              @if (storedOn()) {
                {{ stateLine(p) }}
              } @else {
                <span class="muted" i18n="@@repo.gate.if-on">Switched on with the stored anchors:</span>&ngsp;{{ stateLine(p) }}
              }
              @if (refusalsLink()) {
                &ngsp;<a [routerLink]="['/security/signatures']" [queryParams]="{ repository: repository() }" i18n="@@repo.gate.refusals-link">Refused downloads</a>
              }
            </p>
            <p class="secondary scope-line" data-testid="gate-scope" i18n="@@repo.gate.scope">It counts only the artifacts you may read.</p>
          } @else if (previewLoading()) {
            <p class="state-line muted" role="status" i18n="@@repo.gate.counting">Counting what the setting lets pass.</p>
          }
        }

        @if (remote()) {
          <div class="fetch">
            <quader-checkbox
              [checked]="fetch()"
              [disabled]="readOnly()"
              [describedBy]="fetchOffWarns() ? 'repo-signatures-note' : null"
              [help]="fetchHelp"
              [about]="fetchName"
              (checkedChange)="fetch.set($event)"
            >
              <ng-container i18n="@@repo.signatures.fetch">Fetch the upstream's signatures</ng-container>
            </quader-checkbox>
            @if (fetchOffWarns()) {
              <div id="repo-signatures-note" class="notes">
                <p class="hint warn-line" data-testid="gate-fetch-off">
                  <span class="material-icons inline warn" aria-hidden="true">warning</span
                  >@if (format() === 'oci') {
                    <span i18n="@@repo.gate.fetch-off">Signatures of images are not fetched: an image whose signature no client pulled is refused.</span>
                  } @else {
                    <span i18n="@@repo.gate.fetch-off-other">The upstream's signatures are not fetched: an artifact whose signature no client downloaded is refused.</span>
                  }
                </p>
              </div>
            }
          </div>
        }

        @if (canChange() && (!deb() || remote())) {
          <div class="actions">
            <button class="btn btn-confirm" type="submit" [disabled]="!dirty() || saving() || asking() || (chosen() && onlyVerified() && refs().length === 0)" [quaderBusy]="saving()">
              <ng-container i18n="@@repo.settings.save">Save changes</ng-container>
              <span class="visually-hidden" i18n="@@repo.signatures.save-for"> (signatures)</span>
            </button>
            @if (dirty()) {
              <button class="btn btn-tertiary" type="button" (click)="reset()" i18n="@@repo.edit.reset">Discard changes</button>
            }
          </div>
        }
      </form>
    </quader-disclosure>
  `,
  styles: `
    .notes p {
      margin-block: var(--quader-space-1) 0;
    }
    .anchors {
      margin: var(--quader-space-4) 0 0;
      padding: 0;
      border: 0;
      min-inline-size: 0;
    }
    .anchors legend {
      margin-block-end: var(--quader-space-2);
      font-weight: 600;
    }
    .anchors > .check-row + .check-row {
      margin-block-start: var(--quader-space-2);
    }
    .choice-text {
      display: flex;
      flex-direction: column;
      min-inline-size: 0;
    }
    .warn-line {
      display: block;
      margin-block-start: var(--quader-space-1);
      color: var(--quader-text);
    }
    .anchor-list {
      margin: var(--quader-space-2) 0 0;
      padding-inline-start: var(--quader-space-6);
      list-style: none;
    }
    .anchor-list li + li {
      margin-block-start: var(--quader-space-2);
    }
    .detail,
    .removed {
      overflow-wrap: anywhere;
    }
    .removed {
      color: var(--quader-status-bad);
    }
    .secondary {
      color: var(--quader-text-muted);
      font-size: var(--quader-text-muted-size);
    }
    .muted {
      color: var(--quader-text-muted);
    }
    .state-line {
      margin-block: var(--quader-space-4) 0;
    }
    .scope-line {
      margin-block: var(--quader-space-1) 0;
    }
    .field-error {
      margin-block: var(--quader-space-2) 0;
      color: var(--quader-status-bad);
    }
    .fetch {
      margin-block-start: var(--quader-space-5);
    }
    .actions {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
      margin-block-start: var(--quader-space-4);
    }
  `,
})
export class RepositorySignaturesSection {
  private readonly api = inject(SignaturesApi);
  private readonly confirm = inject(Confirm);
  private readonly session = inject(SessionStore);

  /** `<project>/<key>`. */
  readonly repository = input.required<string>();
  readonly project = input.required<string>();
  readonly format = input.required<string>();
  readonly repoClass = input.required<'local' | 'remote' | 'virtual'>();
  /** The member `signatures` as stored; absent members are their defaults. */
  readonly stored = input<RepositorySignatureSettings | null | undefined>(null);
  /** The caller may write the repository's settings, and the repository is not being deleted. */
  readonly canChange = input(false);
  /** The caller may weaken the gate: `repositories:write-config` or `vulnerabilities:triage` (R-SIG-061). */
  readonly canWeaken = input(false);
  /** The remote passes its artifacts through (`remote.cache.storeArtifacts` false): nothing is kept to verify. */
  readonly keepsNoCopy = input(false);
  readonly saving = input(false);
  readonly failure = input<ApiError | null>(null);
  readonly save = output<SignatureSettingsChange>();

  protected readonly expanded = signal(false);
  protected readonly opened = signal(false);
  protected readonly asking = signal(false);
  protected readonly onlyVerified = signal(false);
  protected readonly chosen = signal(false);
  protected readonly refs = signal<readonly string[]>([]);
  protected readonly fetch = signal(true);

  protected readonly deb = computed(() => this.format() === 'deb');
  protected readonly remote = computed(() => this.repoClass() === 'remote');
  protected readonly virtual = computed(() => this.repoClass() === 'virtual');
  protected readonly storedOn = computed(() => this.stored()?.onlyVerified ?? false);
  protected readonly storedAnchors = computed<readonly string[]>(() => this.stored()?.anchors ?? []);
  private readonly storedFetch = computed(() => this.stored()?.fetch ?? true);
  protected readonly readOnly = computed(() => !this.canChange() || this.saving() || this.deb());
  /** On, and the caller may not loosen it (R-SIG-061): a narrowing stays open. */
  protected readonly lockedOn = computed(() => this.storedOn() && this.canChange() && !this.canWeaken());
  /**
   * Off on a remote that keeps no copy to verify: switching the gate on would be refused (repositories-and-proxy.md Q-REPO-595), so the box
   * stays unchecked and read-only and says why (Q-UI-2114). The fetch stays: its help says it asks for the signatures of what is stored.
   */
  protected readonly heldOff = computed(() => this.keepsNoCopy() && this.remote() && !this.storedOn());
  protected readonly noCopyText = $localize`:@@repo.gate.no-copy:This repository keeps no copy of downloaded artifacts, and only a kept copy is verified.`;
  protected readonly unsavedNote = $localize`:@@repo.settings.unsaved:Unsaved changes`;
  protected readonly stateLine = previewStateLine;
  protected readonly hint = computed(() =>
    this.remote()
      ? $localize`:@@repo.signatures.hint-gate-remote:Whether only artifacts with a verified signature can be downloaded, and whether Quader fetches the upstream's signatures.`
      : $localize`:@@repo.signatures.hint-gate:Whether only artifacts with a verified signature can be downloaded from this repository.`,
  );

  /** The draft as the members it would store. */
  private readonly draftAnchors = computed<readonly string[]>(() => (this.chosen() ? this.refs() : []));
  protected readonly order = computed<GateOrder>(() =>
    gateOrder({ on: this.storedOn(), anchors: this.storedAnchors() }, { on: this.onlyVerified(), anchors: this.draftAnchors() }),
  );
  protected readonly dirty = computed(() => this.order() !== 'none' || (this.remote() && this.fetch() !== this.storedFetch()));

  // ---- what the section reads when it is first opened ----

  /** Read again after a save: the state line follows what is stored. */
  private readonly previewStamp = signal(0);

  /**
   * The stored setting judged by the preview (R-SIG-072); `409 signatures_not_enabled` says that the checks are off. Not read for a gate
   * that cannot be switched on (`heldOff`): what it would let pass is no choice there.
   */
  private readonly preview = resource({
    params: () => (this.opened() && !this.deb() && !this.heldOff() ? { repository: this.repository(), stamp: this.previewStamp() } : undefined),
    loader: async ({ params }): Promise<{ readonly preview: SignatureGatePreview | null; readonly off: boolean }> => {
      try {
        return { preview: await this.api.preview(params.repository), off: false };
      } catch (e) {
        return { preview: null, off: asApiError(e).code === 'signatures_not_enabled' };
      }
    },
  });
  protected readonly storedPreview = computed(() => valueOf(this.preview)?.preview ?? null);
  protected readonly previewLoading = computed(() => this.preview.isLoading());
  protected readonly checksOff = computed(() => valueOf(this.preview)?.off === true);
  /** The refused downloads are the security dashboard's (R-SIG-073): a link for whoever opens it. */
  protected readonly refusalsLink = computed(() => this.storedOn() && this.session.has('content:metadata-read'));

  /** The anchors of the scope: the project's list for every member, the installation's own list (switched-off ones too) for `settings:read`. */
  private readonly anchors = resource({
    params: () => (this.opened() && !this.deb() ? { project: this.project(), full: this.session.has('settings:read') } : undefined),
    // A failure of the project's list is shown where the anchors stand and read again (R-UI-216): read as an empty list, it said "No
    // trust anchor applies" and marked every stored anchor as removed (Q-UI-1196).
    loader: async ({ params }) => {
      const list = await this.api.projectAnchors(params.project);
      const installation = params.full ? await this.api.anchors().catch(() => list.installation) : list.installation;
      return { installation, project: list.items, projectAnchorsOn: list.projectAnchors };
    },
  });
  /** The anchors' failure, kept while they read again (R-UI-216). */
  protected readonly anchorsFailure = failureOf(this.anchors);
  protected readonly options = computed(() => {
    const a = valueOf(this.anchors);
    return anchorOptions(a?.installation ?? [], a?.project ?? [], a?.projectAnchorsOn ?? false, this.storedAnchors());
  });

  constructor() {
    // Loosening the gate asks for a recent sign-in (R-AUTHZ-033): the unsaved choice is back in the open section after it.
    let kept = sectionDraft<GateDraft>('signatures', () =>
      this.dirty() ? { onlyVerified: this.onlyVerified(), chosen: this.chosen(), refs: this.refs(), fetch: this.fetch() } : null,
    );
    if (kept) {
      this.expanded.set(true);
      this.opened.set(true);
    }
    // The draft follows what is stored, after the load and after a save.
    effect(() => {
      const stored = this.stored();
      const draft = kept;
      kept = null;
      untracked(() => (draft ? this.show(draft) : this.adopt(stored)));
    });
    effect(() => {
      if (!this.saving()) untracked(() => this.previewStamp.update((n) => n + 1));
    });
  }

  private adopt(stored: RepositorySignatureSettings | null | undefined): void {
    const refs = stored?.anchors ?? [];
    this.show({ onlyVerified: stored?.onlyVerified ?? false, chosen: refs.length > 0, refs, fetch: stored?.fetch ?? true });
  }

  private show(d: GateDraft): void {
    this.onlyVerified.set(d.onlyVerified);
    this.chosen.set(d.chosen);
    this.refs.set(d.refs);
    this.fetch.set(d.fetch);
  }

  protected reset(): void {
    this.adopt(this.stored());
  }

  protected setOn(on: boolean): void {
    this.onlyVerified.set(on);
  }

  protected choose(chosen: boolean): void {
    this.chosen.set(chosen);
  }

  /**
   * Whether the caller may tick or untick a reference (R-SIG-061): every change is open to whoever may weaken, and to anyone while the
   * stored gate is off or accepts any anchor (a list narrows that); with a stored list an Owner may only take references away, keeping one.
   */
  protected mayToggle(ref: string): boolean {
    if (this.canWeaken() || !this.storedOn() || this.storedAnchors().length === 0) return true;
    const ticked = this.refs().includes(ref);
    if (!ticked) return false;
    return this.refs().length > 1;
  }

  protected tick(ref: string, on: boolean): void {
    this.refs.update((list) => (on ? [...list.filter((r) => r !== ref), ref] : list.filter((r) => r !== ref)));
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (!this.dirty() || this.saving() || this.asking()) return;
    const change: SignatureSettingsChange = {};
    const order = this.order();
    if (order !== 'none') {
      if (!this.onlyVerified()) change.onlyVerified = false;
      else {
        change.onlyVerified = true;
        change.anchors = [...this.draftAnchors()];
      }
    }
    if (this.remote() && this.fetch() !== this.storedFetch()) change.fetch = this.fetch();
    if (order === 'narrowing' && !(await this.askNarrowing())) return;
    this.save.emit(change);
  }

  /**
   * A narrowing whose preview refuses anything asks first (R-SIG-074): the numbers, per reason, and up to 20 examples. A preview that
   * cannot be read lets the save go on; the gate decides at the download either way.
   */
  private async askNarrowing(): Promise<boolean> {
    this.asking.set(true);
    try {
      let p: SignatureGatePreview;
      try {
        p = await this.api.preview(this.repository(), this.draftAnchors());
      } catch {
        return true;
      }
      if (previewRefused(p) === 0) return true;
      const answer = await this.confirm.ask({
        agentForm: 'updateRepository',
        title: $localize`:@@repo.gate.ask-title:Refuse downloads of artifacts without an accepted signature?`,
        lines: [previewQuestion(p), ...previewReasonLines(p), ...(p.examples.length > 0 ? [examplesLine(p.examples.length)] : [])],
        items: p.examples.map((x) => exampleLine(x.package, x.version, x.path, gateReasonWord(x.reason))),
        confirmLabel: $localize`:@@repo.gate.ask-confirm:Save and refuse them`,
      });
      return answer !== null;
    } finally {
      this.asking.set(false);
    }
  }

  protected readonly gateName = $localize`:@@repo.gate.only-verified:Only artifacts with a verified signature can be downloaded from this repository`;
  /** What the gate does, and for a virtual repository what it applies to, behind its help sign (R-UI-267). */
  protected readonly gateHelp = computed(() => {
    const what = $localize`:@@repo.gate.what:Artifacts without a signature that a trust anchor of this repository knows are refused. A signature says who signed an artifact, not that it is safe.`;
    return this.virtual() ? `${what} ${$localize`:@@repo.gate.virtual:Applies to everything this repository serves from its members.`}` : what;
  });
  protected readonly fetchName = $localize`:@@repo.signatures.fetch:Fetch the upstream's signatures`;
  /** What the fetch does and when to switch it off, behind its help sign (R-UI-267). */
  protected readonly fetchHelp = $localize`:@@repo.signatures.help:Quader asks the upstream in the background for the signatures of what this repository stores, at most 600\u00a0requests an hour. Switch it off for an upstream with tight rate limits, such as Docker Hub without an account.`;
  /** The gate refuses what no fetched signature covers: the one line that stays under the fetch's box. */
  protected readonly fetchOffWarns = computed(() => this.onlyVerified() && !this.fetch() && FETCHED_APART.has(this.format()));
}

/** The line before the preview's examples. */
function examplesLine(count: number): string {
  return $localize`:@@repo.gate.examples:The newest ${count}:count: of them:`;
}

/** An example of the preview: "portal/api 1.4.0 · No publisher's signature", or the path where no package names it. */
export function exampleLine(pkg: string | null, version: string | null, path: string, reason: string): string {
  const name = pkg ? (version ? `${pkg} ${version}` : pkg) : path;
  return `${name} · ${reason}`;
}
