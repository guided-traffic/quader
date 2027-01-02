import { Component, Injectable, computed, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { ApiError } from '../../api/problem';
import { asApiError } from '../../shared/paged-resource';
import { DIALOG_DATA, DialogClose, DialogRef, DialogTitle, QuaderDialog } from '../../shared/ui/dialog';
import { groupedCount } from './upstream/upstream-package';

/**
 * What a refusal `shadowing_unconfirmed` names (R-REPO-048, Q-REPO-502): every name for which other members of a virtual repository
 * answer first after the change, though another repository has or claims it, every name whose remote members could not be asked, how
 * many of those have a remote member that did not answer in time, that failed, that gave no usable answer in time or that was not
 * asked, and the confirmation that covers these names and those confirmed before.
 */
export interface ShadowingData {
  readonly shadowed: readonly string[];
  readonly unchecked: readonly string[];
  /** How many of the unchecked names a remote member did not answer in time: above 0 the dialog says that a later try may check them. */
  readonly uncheckedLate?: number;
  /**
   * How many of them a remote member refused, or answered with nothing Quader could use, and for how many it gave no usable answer in time
   * (Q-REPO-153600): above 0 the dialog says so.
   */
  readonly uncheckedFailed?: number;
  readonly uncheckedUnsettled?: number;
  /**
   * How many of the unchecked names belong to a remote member that was not asked, because the change changes its upstream settings
   * (Q-REPO-8370, Q-REPO-8380): above 0 the dialog says how to have them asked about first.
   */
  readonly uncheckedUnsaved?: number;
  readonly confirmation: string;
  /** The names, or the members they stand in front of, changed since the caller confirmed the ones shown before: the dialog says so. */
  readonly changed?: boolean;
  /**
   * What the confirming button does: save the change (the repository screens, and the address of a registry with its `registry`), save
   * the claims of a repository, switch a registry on (Upstream registries), or delete the repository whose claims kept the names
   * (Q-REPO-530).
   */
  readonly action?: ShadowingAction;
  /**
   * The display name of the one registry a switch on turns on, absent for Switch all on, which says "the registries"; with `save` the
   * registry whose address the save changes.
   */
  readonly registry?: string;
  /** With `delete`, the repository is a virtual one: it has no claims, those of its members kept the names (Q-REPO-530). */
  readonly virtual?: boolean;
  /**
   * The refusal is `shadowing_withheld`: a repository the person is not shown holds names of the change, so the lists hold only the names
   * they are shown, possibly none, and the dialog says who can make the change in place of a way to confirm it (Q-REPO-15350).
   */
  readonly withheld?: boolean;
}

/** What the change is about, where the dialog's sentences name it. */
export type ShadowingSubject = Pick<ShadowingData, 'registry' | 'virtual'>;

/**
 * The act a confirmation completes: `save` a configuration change, which lets local packages answer first, `claims` saved, which lets the
 * other members answer for the names no longer claimed, `switch-on` a well-known registry, `delete` a repository.
 */
export type ShadowingAction = 'save' | 'claims' | 'switch-on' | 'delete';

const names = (v: unknown): readonly string[] => (Array.isArray(v) ? v.filter((n): n is string => typeof n === 'string') : []);

/** The names the person is shown of a refusal `shadowing_withheld` (Q-REPO-15350); null for every other error. */
function withheldOf(error: ApiError): ShadowingData | null {
  const p = error.problem;
  if (error.status !== 403 || p?.code !== 'shadowing_withheld') return null;
  return { shadowed: names(p['shadowed']), unchecked: names(p['unchecked']), confirmation: '', withheld: true };
}

/** The names of a refusal `shadowing_unconfirmed`; null for every other error. */
export function shadowingOf(error: ApiError): ShadowingData | null {
  const p = error.problem;
  if (error.status !== 409 || p?.code !== 'shadowing_unconfirmed' || typeof p['confirmation'] !== 'string') return null;
  const count = (v: unknown): number => (typeof v === 'number' ? v : 0);
  return {
    shadowed: names(p['shadowed']),
    unchecked: names(p['unchecked']),
    uncheckedLate: count(p['uncheckedLate']),
    uncheckedFailed: count(p['uncheckedFailed']),
    uncheckedUnsettled: count(p['uncheckedUnsettled']),
    uncheckedUnsaved: count(p['uncheckedUnsaved']),
    confirmation: p['confirmation'],
  };
}

/**
 * Asks before a configuration change lets local packages answer first, in a virtual repository, for names another repository has or claims
 * (R-REPO-048, Q-REPO-502): the dialog opens only on the server's refusal, so a change that shadows nothing is saved as it always was (simple by
 * default, R-UI-067). It lists every name the confirmation covers, each kind in a bounded box that scrolls on its own (the boxed list
 * of R-UI-215) under a heading with its count, so the reader sees each package they approve. Closes with `true` for the change to be
 * saved with the confirmation, without a result when cancelled.
 */
@Component({
  selector: 'quader-shadowing-dialog',
  imports: [DialogClose, DialogTitle],
  template: `
    @if (data.withheld) {
      <h2 quaderDialogTitle data-agent-form="updateRepository" i18n="@@shadowing.withheld.title">You cannot make this change</h2>
    } @else if (switchOn) {
      <h2 quaderDialogTitle data-agent-form="updateRepository">{{ switchOnTitle() }}</h2>
    } @else if (others) {
      <h2 quaderDialogTitle data-agent-form="updateRepository" i18n="@@shadowing.delete.title">Let other members answer for these names?</h2>
    } @else {
      <h2 quaderDialogTitle data-agent-form="updateRepository" i18n="@@shadowing.title">Let local packages answer first for these names?</h2>
    }
    <div class="dialog-body" data-testid="shadowing-dialog">
      @if (data.changed && !data.withheld) {
        <p class="changed" data-testid="shadowing-changed" i18n="@@shadowing.changed">The names, or the repositories that answer for them, changed since you were asked. Check them again.</p>
      }
      @if (data.withheld) {
        <p data-testid="shadowing-withheld" i18n="@@shadowing.withheld.what">The change would let other members answer for names that repositories you are not shown hold, so you cannot confirm it. An Owner of their project or an administrator can make it. Nothing was stored.</p>
        @if (data.shadowed.length + data.unchecked.length > 0) {
          <p class="hint" i18n="@@shadowing.withheld.listed">Of the names the change moves, only those you are shown are listed.</p>
        }
      } @else if (switchOn) {
        <p>{{ switchOnWhat() }}</p>
      } @else if (data.action === 'delete' && data.virtual) {
        <p i18n="@@shadowing.delete.what-virtual">After the delete, the other members of the virtual repositories that list this one answer for these names, which the claims of its members kept until now.</p>
      } @else if (data.action === 'delete') {
        <p i18n="@@shadowing.delete.what">After the delete, the other members of the virtual repositories answer for these names, which this repository's claims kept to it until now.</p>
      } @else if (others) {
        <p i18n="@@shadowing.claims.what">After saving, the other members of the virtual repositories answer for these names, which this repository's claims kept to it until now.</p>
      } @else {
        <p i18n="@@shadowing.what">After saving, a local package answers first for these names in the virtual repository, before a package of the same name from another repository.</p>
      }
      @if (data.shadowed.length > 0) {
        <h3 id="shadowing-shadowed-head">{{ shadowedHead() }}</h3>
        <div class="names" [class.both]="both()" role="region" tabindex="0" aria-labelledby="shadowing-shadowed-head" data-testid="shadowing-shadowed">
          <ul>
            @for (name of data.shadowed; track name) {
              <li translate="no">{{ name }}</li>
            }
          </ul>
        </div>
      }
      @if (data.unchecked.length > 0) {
        <h3 id="shadowing-unchecked-head">{{ uncheckedHead() }}</h3>
        @if (switchOn) {
          <p class="hint" i18n="@@shadowing.switch-on.unchecked">Quader could not find out whether a registry serves these; it may serve them as well.</p>
        } @else {
          <p class="hint" i18n="@@shadowing.unchecked">Quader could not find out whether another repository serves these.</p>
        }
        @if ((data.uncheckedLate ?? 0) > 0) {
          <p class="hint" data-testid="shadowing-late" i18n="@@shadowing.unchecked-late">A remote repository did not answer in time. Cancel and try again in a moment: these names may be checked then.</p>
        }
        @if ((data.uncheckedFailed ?? 0) > 0) {
          <p class="hint" data-testid="shadowing-failed" i18n="@@shadowing.unchecked-failed">A remote repository refused the request, or its answer could not be used. Trying again does not help: test the connection of the remote repositories first.</p>
        }
        @if ((data.uncheckedUnsettled ?? 0) > 0) {
          <p class="hint" data-testid="shadowing-unsettled" i18n="@@shadowing.unchecked-unsettled">A remote repository gave no usable answer in time.</p>
        }
        @if (unsaved && data.registry) {
          <p class="hint" data-testid="shadowing-unsaved" i18n="@@shadowing.unchecked-address">This save changes the registry's address, and an upstream is asked only at an address that is stored. To have these names asked about first: cancel, switch the registry off, save the address, then switch it on.</p>
        } @else if (unsaved) {
          <p class="hint" data-testid="shadowing-unsaved" i18n="@@shadowing.unchecked-unsaved">This save changes the repository's upstream settings, and an upstream is asked only with settings that are stored. To have these names asked about first: cancel, disable the repository, save, then enable it.</p>
        }
        <div class="names" [class.both]="both()" role="region" tabindex="0" aria-labelledby="shadowing-unchecked-head" data-testid="shadowing-unchecked">
          <ul>
            @for (name of data.unchecked; track name) {
              <li translate="no">{{ name }}</li>
            }
          </ul>
        </div>
      }
      @if (!data.withheld) {
        <p class="hint" i18n="@@shadowing.hint">The audit log records each name.</p>
      }
    </div>
    <div class="dialog-actions">
      @if (data.withheld) {
        <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@shadowing.withheld.close">Close</button>
      } @else {
        <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@confirm.cancel">Cancel</button>
        <button class="btn btn-confirm" type="button" data-testid="shadowing-confirm" (click)="confirm()">
          @if (data.action === 'switch-on') {
            <ng-container i18n="@@shadowing.confirm-switch-on">Switch on</ng-container>
          } @else if (data.action === 'delete') {
            <ng-container i18n="@@repo.delete.confirm">Delete repository</ng-container>
          } @else {
            <ng-container i18n="@@shadowing.confirm">Save</ng-container>
          }
        </button>
      }
    </div>
  `,
  styles: `
    /* A column, so that beside several sentences the lists share the height that is left and the dialog itself does not scroll (R-UI-215). */
    .dialog-body {
      display: flex;
      flex-direction: column;
    }
    .dialog-body p {
      margin-block: 0 var(--quader-space-2);
    }
    h3 {
      margin-block: var(--quader-space-1);
      font-size: var(--quader-text-size);
      font-weight: var(--quader-heading-weight);
    }
    .names {
      flex-shrink: 0;
      max-block-size: min(16rem, 40vh);
      overflow-y: auto;
      border: 1px solid var(--quader-border);
      border-radius: var(--quader-control-radius);
      overflow-wrap: anywhere;
    }
    .names:has(li + li + li) {
      flex-shrink: 1;
      min-block-size: 4.5rem;
    }
    .names.both {
      max-block-size: min(10rem, 16vh);
    }
    .names ul {
      margin: 0;
      padding: var(--quader-space-1) var(--quader-space-3);
      list-style: none;
    }
    .names li {
      padding-block: 2px;
    }
    .dialog-body h3 + .hint {
      margin-block-start: var(--quader-space-1);
    }
    .names + h3,
    .dialog-body .names + .hint {
      margin-block-start: var(--quader-space-3);
    }
    .changed {
      font-weight: var(--quader-heading-weight);
    }
  `,
})
export class ShadowingDialog {
  protected readonly data = inject<ShadowingData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<true, ShadowingDialog>>(DialogRef);

  protected readonly both = computed(() => this.data.shadowed.length > 0 && this.data.unchecked.length > 0);

  /** A switch on of a registry: the sentences name the registry, which answers beside the local packages (R-REPO-048). */
  protected readonly switchOn = this.data.action === 'switch-on';

  /** Claims saved and a delete: the other members answer for the names the repository's claims kept (Q-REPO-530). */
  protected readonly others = this.data.action === 'claims' || this.data.action === 'delete';

  /** A save that changes a remote's upstream settings or a registry's address; the other acts change none. */
  protected readonly unsaved = (this.data.uncheckedUnsaved ?? 0) > 0 && !this.switchOn && !this.others;

  protected readonly switchOnTitle = computed(() => {
    const name = this.data.registry;
    return name
      ? $localize`:@@shadowing.switch-on.title-one:Switch on ${name}:name: beside local packages?`
      : $localize`:@@shadowing.switch-on.title-many:Switch on the registries beside local packages?`;
  });

  protected readonly switchOnWhat = computed(() => {
    const name = this.data.registry;
    return name
      ? $localize`:@@shadowing.switch-on.what-one:After switching on, ${name}:name: answers for these names in every virtual repository that lists it, beside the local packages clients receive today.`
      : $localize`:@@shadowing.switch-on.what-many:After switching on, the registries answer for these names in every virtual repository that lists them, beside the local packages clients receive today.`;
  });

  protected readonly shadowedHead = computed(() => {
    const n = this.data.shadowed.length;
    if (this.switchOn) {
      return n === 1
        ? $localize`:@@shadowing.switch-on.served-one:1\u00a0name served from upstream as well`
        : $localize`:@@shadowing.switch-on.served-many:${groupedCount(n)}:count:\u00a0names served from upstream as well`;
    }
    return n === 1
      ? $localize`:@@shadowing.shadowed-one:1\u00a0name another repository has or claims`
      : $localize`:@@shadowing.shadowed-many:${groupedCount(n)}:count:\u00a0names another repository has or claims`;
  });

  protected readonly uncheckedHead = computed(() => {
    const n = this.data.unchecked.length;
    return n === 1
      ? $localize`:@@shadowing.unchecked-one:1\u00a0name not checked`
      : $localize`:@@shadowing.unchecked-many:${groupedCount(n)}:count:\u00a0names not checked`;
  });

  protected confirm(): void {
    this.ref.close(true);
  }
}

/**
 * Runs a configuration write; a refusal `shadowing_unconfirmed` opens the dialog and, confirmed, runs the write again with the
 * confirmation of the names shown (R-REPO-048, Q-REPO-502). Where a name not shown before is listed by then, the server refuses again
 * and the dialog opens again with the names. A refusal `shadowing_withheld` opens it with the names the person is shown and no way to
 * confirm, and the write is not run again (Q-REPO-15350). Every other failure is thrown as it came. The switch of a well-known registry asks the
 * same way, with `action` `switch-on`, the claims of a repository with `claims`, and the delete of a repository whose claims kept names
 * with `delete`. The write makes a
 * request of its own each time it is called: one with an Idempotency-Key takes a new key, since the confirmation changes the query,
 * which the server refuses under a key it knows (R-API-014).
 */
@Injectable({ providedIn: 'root' })
export class ShadowingConfirm {
  private readonly dialog = inject(QuaderDialog);

  /** The write's result, or null when the dialog was cancelled or had nothing to confirm. */
  async run<T>(write: (confirmation: string | null) => Promise<T>, action: ShadowingAction = 'save', about: ShadowingSubject = {}): Promise<T | null> {
    let confirmation: string | null = null;
    for (;;) {
      try {
        return await write(confirmation);
      } catch (e) {
        const error = asApiError(e);
        const data = shadowingOf(error) ?? withheldOf(error);
        if (!data) throw e;
        const shown: ShadowingData = { ...data, changed: confirmation !== null, action, ...about };
        const ref = this.dialog.open<ShadowingDialog, ShadowingData, true>(ShadowingDialog, { data: shown, width: '36rem' });
        if (!(await firstValueFrom(ref.closed)) || data.withheld) return null;
        confirmation = data.confirmation;
      }
    }
  }
}
