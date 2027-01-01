import { Component, ElementRef, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute } from '@angular/router';
import { ApiError } from '../../api/problem';
import { Schema } from '../../api/types';
import { ErrorNotice } from '../../shared/error-notice';
import { SettlesOnEdit } from '../../shared/field-edit';
import { fieldErrorAt } from '../../shared/field-errors';
import { sectionDraft } from '../../shared/section-draft';
import { Busy } from '../../shared/ui/busy';
import { Checkbox } from '../../shared/ui/checkbox';
import { Disclosure } from '../../shared/ui/disclosure';

/** The member `vulnerabilities` of a repository (R-VULN-002). */
export type VulnerabilitySettings = Schema<'VulnerabilitySettings'>;
export type MatchPublic = NonNullable<VulnerabilitySettings['matchPublicAdvisories']>;

/** The values a repository without the member holds (R-VULN-002, Q-VULN-26): every member's default. */
export const VULNERABILITY_DEFAULTS: Required<VulnerabilitySettings> = {
  enabled: true,
  matchPublicAdvisories: 'auto',
  blockMalicious: true,
  onMissingData: 'allow',
};

/** The stored member with its defaults filled in. */
export function vulnerabilitySettingsOf(stored: VulnerabilitySettings | undefined | null): Required<VulnerabilitySettings> {
  return { ...VULNERABILITY_DEFAULTS, ...(stored ?? {}) };
}

/** How many public advisories a value matches, for the order of a weakening (R-VULN-002): always above auto above never. */
const MATCH_RANK: Record<MatchPublic, number> = { never: 0, auto: 1, always: 2 };

/** The members a change from `from` to `to` weakens (R-VULN-002, the server's `weakensVulnerabilities`), in the member order. */
export function weakenedMembers(from: Required<VulnerabilitySettings>, to: Required<VulnerabilitySettings>): readonly (keyof VulnerabilitySettings)[] {
  const out: (keyof VulnerabilitySettings)[] = [];
  if (from.enabled && !to.enabled) out.push('enabled');
  if (MATCH_RANK[to.matchPublicAdvisories] < MATCH_RANK[from.matchPublicAdvisories]) out.push('matchPublicAdvisories');
  if (from.blockMalicious && !to.blockMalicious) out.push('blockMalicious');
  if (from.onMissingData === 'block' && to.onMissingData !== 'block') out.push('onMissingData');
  return out;
}

/**
 * The closed section **Vulnerability scanning** of a repository's settings (R-VULN-002, Q-UI-1880): details on demand (R-UI-067), never
 * a step of the creation form, on a local or remote repository of a format with the vulnerability adapter. The switch of the scanning,
 * which public advisories apply (three choices with their sentences, R-VULN-010; on a repository of images **Every image** and **No image**,
 * Q-UI-2178), the block of malicious versions (not on a repository of images, whose database names no malicious package, Q-UI-2179)
 * and the block of what cannot be checked yet, each set to its stored value or its default and saved on their own with the page's `ETag`. The address's
 * fragment `#vulnerabilities` (the report's reasons, Q-UI-1881) opens the section. A writer who may not weaken it (a project's Owner)
 * sees each loosening choice read-only with whom to ask, so the `403 vulnerability_weakening_refused` is not met by surprise; a refusal
 * the server answers anyway stands at the fields it names, a field's `422` at its field. On a remote of images that passes its artifacts
 * through, the block of what cannot be checked yet stays read-only with the reason (`keepsNoCopy`, Q-UI-2114).
 */
@Component({
  selector: 'quader-repository-vulnerabilities',
  imports: [Busy, Checkbox, Disclosure, ErrorNotice, SettlesOnEdit],
  template: `
    <quader-disclosure
      id="vulnerabilities"
      i18n-heading="@@repo.vuln.heading"
      heading="Vulnerability scanning"
      i18n-hint="@@repo.vuln.hint"
      hint="Whether this repository's versions are checked against advisories, and what is blocked."
      [note]="dirty() ? unsavedNote : ''"
      [(expanded)]="open"
    >
      <form data-agent-form="updateRepository" (submit)="submit($event)" novalidate [quaderSettles]="failure()">
        @if (otherError(); as e) {
          <quader-error-notice [error]="e" />
        }
        <quader-checkbox
          data-pointer="/vulnerabilities/enabled"
          [checked]="enabled()"
          [disabled]="readOnly() || locked().enabled"
          [unavailable]="locked().enabled ? lockedText : ''"
          [help]="enabledHelp"
          [about]="enabledName"
          (checkedChange)="enabled.set($event)"
        >
          <ng-container i18n="@@repo.vuln.enabled">Check this repository's versions for vulnerabilities</ng-container>
        </quader-checkbox>
        @if (errorAt('enabled'); as e) {
          <p class="field-error" role="alert">{{ e }}</p>
        }
        <fieldset class="match" data-pointer="/vulnerabilities/matchPublicAdvisories" [disabled]="readOnly() || !enabled()">
          <legend i18n="@@repo.vuln.match">Public advisories apply to</legend>
          @for (m of matches(); track m) {
            <label class="match-option">
              <input
                type="radio"
                name="vuln-match"
                [value]="m"
                [checked]="match() === m"
                [disabled]="lockedMatch(m)"
                (change)="match.set(m)"
              />
              <span class="match-title">{{ matchTitle(m) }}</span>
              <span class="hint">{{ matchSentence(m) }}</span>
            </label>
          }
          @if (lockedMatchNote(); as note) {
            <p class="hint">{{ note }}</p>
          }
        </fieldset>
        @if (errorAt('matchPublicAdvisories'); as e) {
          <p class="field-error" role="alert">{{ e }}</p>
        }
        <div class="blocks">
          <!-- The image database names no malicious package, so the box would act on nothing in a repository of images (Q-UI-2179). -->
          @if (!images()) {
            <quader-checkbox
              data-pointer="/vulnerabilities/blockMalicious"
              [checked]="blockMalicious()"
              [disabled]="readOnly() || !enabled() || locked().blockMalicious"
              [unavailable]="locked().blockMalicious ? lockedText : ''"
              [help]="maliciousHelp"
              [about]="maliciousName"
              (checkedChange)="blockMalicious.set($event)"
            >
              <ng-container i18n="@@repo.vuln.block-malicious">Block malicious packages</ng-container>
            </quader-checkbox>
            @if (errorAt('blockMalicious'); as e) {
              <p class="field-error" role="alert">{{ e }}</p>
            }
          }
          <quader-checkbox
            data-pointer="/vulnerabilities/onMissingData"
            [checked]="missingBlocks()"
            [disabled]="readOnly() || !enabled() || locked().onMissingData || heldMissing()"
            [unavailable]="locked().onMissingData ? lockedText : heldMissing() ? noCopyText : ''"
            [help]="missingHelp()"
            [about]="missingName"
            (checkedChange)="missingBlocks.set($event)"
          >
            <ng-container i18n="@@repo.vuln.block-missing">Block versions that cannot be checked yet</ng-container>
          </quader-checkbox>
          @if (errorAt('onMissingData'); as e) {
            <p class="field-error" role="alert">{{ e }}</p>
          }
        </div>
        @if (canChange()) {
          <div class="actions">
            <button class="btn btn-confirm" type="submit" [disabled]="!dirty() || saving()" [quaderBusy]="saving()">
              <ng-container i18n="@@repo.settings.save">Save changes</ng-container>
              <span class="visually-hidden" i18n="@@repo.vuln.save-for"> (vulnerability scanning)</span>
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
    .match {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
      max-inline-size: 36rem;
      margin: var(--quader-space-3) 0;
      padding: 0;
      border: 0;

      legend {
        margin-block-end: var(--quader-space-2);
        font-weight: 600;
      }
      > .hint {
        margin: 0;
      }
    }
    // A choice and its sentence, as the delivery mode of a remote (repository-delivery.ts).
    .match-option {
      display: grid;
      grid-template-columns: auto 1fr;
      column-gap: var(--quader-space-2);
      padding: var(--quader-space-3);
      border: 1px solid var(--quader-border);
      border-radius: var(--quader-radius-l);

      input {
        grid-row: 1 / span 2;
      }
      .hint {
        grid-column: 2;
        margin: 0;
      }
    }
    .match-title {
      font-weight: 600;
    }
    .blocks {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
    }
    .field-error {
      margin: var(--quader-space-1) 0 var(--quader-space-2);
      color: var(--quader-status-bad);
      font: var(--quader-type-body-small);
    }
    .actions {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
      margin-block-start: var(--quader-space-4);
    }
  `,
})
export class RepositoryVulnerabilitiesSection {
  private readonly route = inject(ActivatedRoute);
  private readonly host = inject(ElementRef<HTMLElement>);

  /** `vulnerabilities` as stored; an absent member holds the defaults. */
  readonly stored = input<VulnerabilitySettings | undefined | null>(undefined);
  /** The repository's class: which advisories `auto` applies differs for a remote and a local one (R-VULN-010). */
  readonly remote = input(false);
  /** A repository of images: they are checked by what they hold, so only `never` stops the matching (R-VULN-010). */
  readonly images = input(false);
  /** A remote that passes its artifacts through (`remote.cache.storeArtifacts` false): it keeps no image to scan. */
  readonly keepsNoCopy = input(false);
  /** The caller may write the repository's settings, and the repository is not being deleted. */
  readonly canChange = input(false);
  /** The caller may weaken it: `repositories:write-config` or `vulnerabilities:triage` (R-VULN-002, Q-VULN-69). */
  readonly canWeaken = input(false);
  readonly saving = input(false);
  readonly failure = input<ApiError | null>(null);
  readonly save = output<Required<VulnerabilitySettings>>();

  /**
   * The choices of `matchPublicAdvisories`: three, and on a repository of images two (Q-UI-2178). An image is read for what it holds, so
   * `auto` and `always` both match every image (R-VULN-010): **Every image** carries `auto`, or `always` where that is stored, and
   * **No image** `never`.
   */
  protected readonly matches = computed<readonly MatchPublic[]>(() =>
    this.images() ? [this.current().matchPublicAdvisories === 'always' ? 'always' : 'auto', 'never'] : ['auto', 'always', 'never'],
  );
  protected readonly enabled = signal(true);
  protected readonly match = signal<MatchPublic>('auto');
  protected readonly blockMalicious = signal(true);
  protected readonly missingBlocks = signal(false);
  protected readonly open = signal(false);
  protected readonly unsavedNote = $localize`:@@repo.settings.unsaved:Unsaved changes`;

  private readonly fragment = toSignal(this.route.fragment, { initialValue: null });
  private readonly current = computed(() => vulnerabilitySettingsOf(this.stored()));
  private readonly edited = computed<Required<VulnerabilitySettings>>(() => ({
    enabled: this.enabled(),
    matchPublicAdvisories: this.match(),
    blockMalicious: this.blockMalicious(),
    onMissingData: this.missingBlocks() ? 'block' : 'allow',
  }));

  protected readonly readOnly = computed(() => !this.canChange() || this.saving());
  /** What the caller may not loosen (R-VULN-002): each member that stands at its blocking value, while the caller may not weaken. */
  protected readonly locked = computed(() => {
    const c = this.current();
    const held = this.canChange() && !this.canWeaken();
    return { enabled: held && c.enabled, blockMalicious: held && c.blockMalicious, onMissingData: held && c.onMissingData === 'block' };
  });
  /**
   * A remote of images that keeps no copy, and the block is off: an image without a scan is never scanned there, so blocking it would refuse
   * every image, and the save answers `422` (repositories-and-proxy.md Q-REPO-617). The box stays read-only and says why (Q-UI-2114).
   */
  protected readonly heldMissing = computed(() => this.keepsNoCopy() && this.images() && this.current().onMissingData !== 'block');
  protected readonly noCopyText = $localize`:@@repo.vuln.no-copy:This repository keeps no copy of downloaded images, and only a kept copy is scanned.`;
  protected readonly dirty = computed(() => {
    const c = this.current();
    const e = this.edited();
    return c.enabled !== e.enabled || c.matchPublicAdvisories !== e.matchPublicAdvisories || c.blockMalicious !== e.blockMalicious || c.onMissingData !== e.onMissingData;
  });
  /** The server's weakening refusal stands at the fields the edit weakens; every other failure but a field's `422` above the fields. */
  private readonly weakeningRefused = computed(() => this.failure()?.code === 'vulnerability_weakening_refused');
  protected readonly otherError = computed(() => {
    const f = this.failure();
    if (!f || this.weakeningRefused()) return null;
    return [...f.refusedFields.keys()].some((p) => p.startsWith('/vulnerabilities')) ? null : f;
  });

  constructor() {
    // Loosening it asks for a recent sign-in (R-AUTHZ-033): the unsaved values are back in the open section after it.
    let kept = sectionDraft<Required<VulnerabilitySettings>>('vulnerabilities', () => (this.dirty() ? this.edited() : null));
    if (kept) this.open.set(true);
    // The fields follow what is stored, after the load and after a save.
    effect(() => {
      const current = this.current();
      untracked(() => this.show(kept ?? current));
      kept = null;
    });
    // The vulnerability report's reasons lead here with `#vulnerabilities`: the section opens and comes into view.
    effect(() => {
      if (this.fragment() !== 'vulnerabilities') return;
      untracked(() => {
        this.open.set(true);
        queueMicrotask(() => (this.host.nativeElement as HTMLElement).scrollIntoView?.({ block: 'start' }));
      });
    });
  }

  /** The refusal at a member's field: a `422` at its pointer, or the weakening refusal where the edit weakens the member. */
  protected errorAt(member: keyof VulnerabilitySettings): string | null {
    const own = fieldErrorAt(this.failure(), `/vulnerabilities/${member}`);
    if (own) return own;
    if (this.weakeningRefused() && weakenedMembers(this.current(), this.edited()).includes(member)) return this.lockedText;
    return null;
  }

  /** A choice that matches fewer public advisories than the stored one, for a caller who may not weaken (R-VULN-002). */
  protected lockedMatch(m: MatchPublic): boolean {
    return this.canChange() && !this.canWeaken() && MATCH_RANK[m] < MATCH_RANK[this.current().matchPublicAdvisories];
  }
  protected readonly lockedMatchNote = computed(() =>
    this.matches().some((m) => this.lockedMatch(m))
      ? $localize`:@@repo.vuln.match-locked:Only an administrator or someone who triages vulnerabilities can choose a value that applies fewer advisories.`
      : '',
  );

  protected matchTitle(m: MatchPublic): string {
    if (this.images()) {
      return m === 'never' ? $localize`:@@repo.vuln.match.never-images:No image` : $localize`:@@repo.vuln.match.every-image:Every image`;
    }
    switch (m) {
      case 'auto':
        return $localize`:@@repo.vuln.match.auto:Public packages`;
      case 'always':
        return $localize`:@@repo.vuln.match.always:Every package`;
      case 'never':
        return $localize`:@@repo.vuln.match.never:No package`;
    }
  }

  protected matchSentence(m: MatchPublic): string {
    if (m === 'auto') {
      if (this.images()) return $localize`:@@repo.vuln.match.auto-images:Every image is checked by what it holds. This is the default.`;
      return this.remote()
        ? $localize`:@@repo.vuln.match.auto-remote:Checked when the upstream is a known public registry of the format. This is the default.`
        : $localize`:@@repo.vuln.match.auto-local:Checked, except packages that a name claim marks as your own. This is the default.`;
    }
    if (m === 'always') {
      if (this.images()) return $localize`:@@repo.vuln.match.always-images:Every image is checked by what it holds.`;
      return $localize`:@@repo.vuln.match.always-hint:Checked whatever the upstream or a name claim says, for copies of public packages.`;
    }
    if (this.images()) return $localize`:@@repo.vuln.match.never-images-hint:No image is checked against public advisories: the images are counted as not covered.`;
    return $localize`:@@repo.vuln.match.never-hint:Nothing is checked against public advisories: the versions are counted as not covered.`;
  }

  protected readonly lockedText = $localize`:@@repo.vuln.locked:Only an administrator or someone who triages vulnerabilities can loosen this.`;
  protected readonly enabledName = $localize`:@@repo.vuln.enabled:Check this repository's versions for vulnerabilities`;
  protected readonly enabledHelp = $localize`:@@repo.vuln.enabled-hint:Off, the versions are neither checked nor blocked, and the open findings are resolved; on again, they are found again with their earlier statuses.`;
  protected readonly maliciousName = $localize`:@@repo.vuln.block-malicious:Block malicious packages`;
  protected readonly maliciousHelp = $localize`:@@repo.vuln.block-malicious-hint:A version an advisory names as malicious cannot be downloaded until its finding is dismissed.`;
  protected readonly missingName = $localize`:@@repo.vuln.block-missing:Block versions that cannot be checked yet`;
  protected readonly missingHelp = computed(() =>
    this.images()
      ? $localize`:@@repo.vuln.block-missing-images:An image is refused until its scan has finished. Off, it is served while it waits.`
      : $localize`:@@repo.vuln.block-missing-hint:A version is refused while the advisory data of its ecosystem has never been imported completely. Off, it is served while it waits.`,
  );

  protected reset(): void {
    this.show(this.current());
  }

  private show(c: Required<VulnerabilitySettings>): void {
    this.enabled.set(c.enabled);
    this.match.set(c.matchPublicAdvisories);
    this.blockMalicious.set(c.blockMalicious);
    this.missingBlocks.set(c.onMissingData === 'block');
  }

  protected submit(event: Event): void {
    event.preventDefault();
    if (this.dirty() && !this.saving()) this.save.emit(this.edited());
  }
}
