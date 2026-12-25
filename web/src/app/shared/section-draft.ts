import { ElementRef, afterNextRender, effect, inject, untracked } from '@angular/core';
import { Notifier } from '../core/notifier';
import { SessionStore } from '../core/session-store';
import { DraftStore } from './drafts';

/**
 * The draft of a section that saves on its own, across a recent sign-in (R-UI-042, R-API-007): when any save of the page asks for one,
 * the section keeps what `edited` returns under its own key, null for nothing unsaved; a secret is never part of it (R-UI-043). Called
 * while the section is created: returns the draft kept before the sign-in, once, brings the section into view and says so.
 */
export function sectionDraft<T>(section: string, edited: () => T | null): T | null {
  const drafts = inject(DraftStore);
  const session = inject(SessionStore);
  const notifier = inject(Notifier);
  const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  effect(() => {
    if (!session.reauthRequired()) return;
    const draft = untracked(edited);
    if (draft !== null) drafts.keep(draft, section);
  });
  const kept = drafts.take<T>(section);
  if (kept === null) return null;
  afterNextRender(() => {
    host.scrollIntoView?.({ block: 'start' });
    notifier.status($localize`:@@signing.draft-restored:Your entries were restored. Send them again.`);
  });
  return kept;
}
