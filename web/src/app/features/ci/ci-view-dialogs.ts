import { DialogRef } from '@angular/cdk/dialog';
import { Component, computed, effect, inject, signal, untracked, viewChild } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { merge } from 'rxjs';
import { filter, scan } from 'rxjs/operators';
import { CiApi, CiMapping, CiMappingInput, CiViewGrant } from '../../api/ci-api';
import { ApiError } from '../../api/problem';
import { AgentMark } from '../../shared/agent-fill';
import { agentFill } from '../../shared/agent-fill-map';
import { Confirm } from '../../shared/confirm-dialog';
import { managedConfirmLine } from '../../shared/managed-by';
import { ValueTextView } from '../../shared/value-list';
import { ErrorNotice } from '../../shared/error-notice';
import { mayDiscard } from '../../shared/unsaved-guard';
import { asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { Checkbox } from '../../shared/ui/checkbox';
import { DIALOG_DATA, DialogClose, DialogTitle } from '../../shared/ui/dialog';
import { INLINE_ACTIONS } from './ci-model';
import { withInlineActions } from './ci-view-model';
import { MappingEditor } from './mapping-editor';

/**
 * Saves a mapping of the CI view through its own route with the ETag the view read: the issuer's every-job mapping (R-CI-039) through
 * its `every-job` route, every other one through its tier's.
 */
export function saveMapping(api: CiApi, m: CiMapping, input: CiMappingInput, etag: string): Promise<unknown> {
  if (m.tier === 'every-job') return api.putEveryJob(m.issuer, input, etag);
  // A provisioning choice has its own route (R-CI-040, Q-UI-1914); the issuer's mapping route would address a system mapping.
  if (m.tier === 'provisioning') return api.putProvisioning(m.issuer, m.name, input, etag);
  return api.replaceMapping(m.issuer, m.name, input, etag, m.project ?? null);
}

/** What the editor dialog of the CI view opens: one stored mapping by its issuer, name and project. */
export interface MappingEditorData {
  readonly issuer: string;
  readonly name: string;
  readonly project: string | null;
}

/**
 * The full mapping editor in a dialog of the CI view (R-UI-279): the same editor as the mapping's page, on the page the administrator
 * reads. A save closes it with `true`, and the view reads again. With unsaved changes, Escape, Close and a click beside the dialog ask
 * first whether to discard them, as leaving the editor's page does (R-UI-021); without, they close at once.
 */
@Component({
  selector: 'quader-ci-mapping-editor-dialog',
  imports: [DialogTitle, MappingEditor],
  template: `
    <h2 quaderDialogTitle data-agent-form="createCiMapping replaceCiMapping createProjectCiMapping replaceProjectCiMapping">
      <span translate="no">{{ title }}</span>
    </h2>
    <div class="dialog-body" tabindex="0">
      <quader-ci-mapping-editor [issuer]="data.issuer" [mapping]="data.name" [project]="data.project" [embedded]="true" (saved)="ref.close(true)" />
    </div>
    <div class="dialog-actions">
      <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@ci.close">Close</button>
    </div>
  `,
})
export class MappingEditorDialog {
  protected readonly data = inject<MappingEditorData>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<boolean>>(DialogRef);
  private readonly confirm = inject(Confirm);
  private readonly editor = viewChild(MappingEditor);
  /** A question is open: a second Escape or click does not ask again. */
  private asking = false;
  /** How often Escape or a click beside the dialog asked it to close. */
  private readonly closeAsked = toSignal(
    merge(this.ref.backdropClick, this.ref.keydownEvents.pipe(filter((e) => e.key === 'Escape' && !e.defaultPrevented))).pipe(
      scan((n) => n + 1, 0),
    ),
    { initialValue: 0 },
  );

  constructor() {
    // The dialog closes by its own close() only, which asks before unsaved changes go.
    this.ref.disableClose = true;
    effect(() => {
      if (this.closeAsked() > 0) untracked(() => void this.close());
    });
  }

  /** Closes the dialog, after the question whether to discard unsaved changes. */
  protected async close(): Promise<void> {
    const editor = this.editor();
    if (this.asking) return;
    this.asking = true;
    try {
      if (!editor || (await mayDiscard(this.confirm, editor, 'dialog'))) this.ref.close();
    } finally {
      this.asking = false;
    }
  }
  protected readonly title = this.data.project
    ? `${this.data.issuer}/${this.data.project}/${this.data.name}`
    : `${this.data.issuer}/${this.data.name}`;
}

/** What the dialog of an inline grant's actions changes: the mapping as the view read it, with its ETag, and the grant. */
export interface InlineActionsData {
  readonly mapping: CiMapping;
  readonly etag: string;
  readonly grant: CiViewGrant;
}

/**
 * The actions of one inline grant, changed in place (R-UI-279): the mapping's own PUT with the ETag the view read, so a mapping another
 * administrator changed meanwhile answers 412 and nothing is overwritten. The save rules answer as at the editor (R-CI-010, R-CI-011).
 */
@Component({
  selector: 'quader-ci-inline-actions-dialog',
  imports: [AgentMark, Busy, Checkbox, DialogTitle, DialogClose, ErrorNotice, ValueTextView],
  template: `
    <h2 quaderDialogTitle data-agent-form="replaceCiMapping replaceProjectCiMapping" i18n="@@ci.view.actions-title">Actions of inline grant {{ number }}</h2>
    <div class="dialog-body" tabindex="0">
      <p class="muted" translate="no">{{ data.mapping.issuer }}/{{ data.mapping.name }} · {{ data.grant.selectors.join(', ') }}</p>
      @if (error(); as e) {
        <quader-error-notice [error]="e" />
      }
      <fieldset class="actions-set">
        <legend class="visually-hidden" i18n="@@ci.editor.actions">Actions</legend>
        @for (a of actions; track a) {
          <quader-checkbox [checked]="chosen().includes(a)" (checkedChange)="toggle(a, $event)"><span translate="no">{{ a }}</span></quader-checkbox>
        }
        <quader-agent-mark [on]="marks.has('grants')" />
      </fieldset>
      <!-- An action taken away from a mapping a pipeline manages comes back with its next run (Q-TFP-12). -->
      @if (data.mapping.managedBy; as by) {
        @if (dropsAction()) {
          <p role="note"><quader-value-text [text]="managedLine(by)" /></p>
        }
      }
    </div>
    <div class="dialog-actions">
      <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@ci.cancel">Cancel</button>
      <button class="btn btn-confirm" type="button" [disabled]="busy() || chosen().length === 0" [quaderBusy]="busy()" (click)="save()" i18n="@@ci.view.actions-save">
        Save actions
      </button>
    </div>
  `,
  styles: `
    .actions-set {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      margin: 0;
      padding: 0;
      border: 0;
    }
    p {
      overflow-wrap: anywhere;
    }
  `,
})
export class InlineActionsDialog {
  protected readonly data = inject<InlineActionsData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<boolean>>(DialogRef);
  private readonly api = inject(CiApi);

  protected readonly actions = INLINE_ACTIONS;
  protected readonly number = (this.data.grant.ordinal ?? 0) + 1;
  protected readonly chosen = signal<readonly string[]>(this.data.grant.actions);
  protected readonly busy = signal(false);
  protected readonly error = signal<ApiError | null>(null);

  /**
   * The assistant's fill (R-AGENT-011, R-AGENT-014): the dialog changes the actions of one inline grant, so of the grants it takes
   * those actions alone; the rest of the mapping is saved as the view read it.
   */
  protected readonly marks = agentFill(this.data.mapping.project ? 'replaceProjectCiMapping' : 'replaceCiMapping', {
    grants: {
      read: () => this.body().grants,
      write: (v) => {
        const ordinal = this.data.grant.ordinal ?? 0;
        const actions = (v as { inline?: readonly { actions?: unknown }[] } | null)?.inline?.[ordinal]?.actions;
        if (!Array.isArray(actions) || actions.length === 0 || !actions.every((a) => (INLINE_ACTIONS as readonly unknown[]).includes(a))) {
          return `grants whose inline grant ${ordinal + 1} (inline[${ordinal}]) has actions, a list of ${INLINE_ACTIONS.join(', ')}; this dialog changes those actions only`;
        }
        this.chosen.set(INLINE_ACTIONS.filter((a) => (actions as unknown[]).includes(a)));
        return null;
      },
    },
  }, {
    values: () => this.body(),
    missing: (member) => `This dialog changes the actions of one inline grant only; ${member} stays as stored. The mapping's editor changes the rest.`,
  });

  protected readonly managedLine = managedConfirmLine;
  protected readonly dropsAction = computed(() => this.data.grant.actions.some((a) => !this.chosen().includes(a)));

  private body(): CiMappingInput {
    return withInlineActions(this.data.mapping, this.data.grant.ordinal ?? 0, this.chosen());
  }

  protected toggle(action: string, on: boolean): void {
    this.chosen.update((list) => (on ? INLINE_ACTIONS.filter((a) => a === action || list.includes(a)) : list.filter((a) => a !== action)));
  }

  protected async save(): Promise<void> {
    const m = this.data.mapping;
    this.busy.set(true);
    try {
      await saveMapping(this.api, m, withInlineActions(m, this.data.grant.ordinal ?? 0, this.chosen()), this.data.etag);
      this.ref.close(true);
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}
