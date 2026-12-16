import { inject } from '@angular/core';
import { CanDeactivateFn } from '@angular/router';
import { Confirm } from './confirm-dialog';

/** Implemented by an editor so that leaving with unsaved changes asks first (R-UI-021). */
export interface HasUnsavedChanges {
  hasUnsavedChanges(): boolean;
}

/** Route guard: asks before an editor with unsaved changes is left. */
export const unsavedChangesGuard: CanDeactivateFn<HasUnsavedChanges> = async (component) =>
  mayDiscard(inject(Confirm), component, 'page');

/**
 * Whether an editor may go: at once without unsaved changes, else after the question whether to discard them (R-UI-021). `where` says
 * what goes, the page left by a route or a dialog closed (the CI view's mapping editor, R-UI-279).
 */
export async function mayDiscard(confirm: Confirm, editor: HasUnsavedChanges, where: 'page' | 'dialog'): Promise<boolean> {
  if (!editor.hasUnsavedChanges()) return true;
  const answer = await confirm.ask(
    where === 'page'
      ? {
          agentForm: 'none',
          title: $localize`:@@unsaved.title:Discard unsaved changes?`,
          lines: [$localize`:@@unsaved.text:You have changes that are not saved. If you leave this page, they are lost.`],
          confirmLabel: $localize`:@@unsaved.discard:Discard and leave`,
        }
      : {
          agentForm: 'none',
          title: $localize`:@@unsaved.title:Discard unsaved changes?`,
          lines: [$localize`:@@unsaved.dialog-text:You have changes that are not saved. If you close this dialog, they are lost.`],
          confirmLabel: $localize`:@@unsaved.discard-dialog:Discard and close`,
        },
  );
  return answer !== null;
}
