import { DestroyRef, ElementRef, afterNextRender, effect, inject, untracked } from '@angular/core';
import { Notifier } from '../core/notifier';
import { SessionStore } from '../core/session-store';
import { DraftStore } from './drafts';

/**
 * The draft of a section that saves on its own, across a recent sign-in (R-UI-042, R-API-007): when any save of the page asks for one,
 * the section keeps what `edited` returns under its own key, null for nothing unsaved; a secret is never part of it (R-UI-043). Called
 * while the section is created: returns the draft kept before the sign-in, once, brings the section into view and says so. A page that
 * holds several sections in one component names the section's element with `shown`, read whenever it is brought into view; without it
 * the component's own element is.
 */
export function sectionDraft<T>(section: string, edited: () => T | null, shown?: () => ElementRef<HTMLElement> | undefined): T | null {
  const drafts = inject(DraftStore);
  const session = inject(SessionStore);
  const notifier = inject(Notifier);
  const destroyed = inject(DestroyRef);
  const host = inject<ElementRef<HTMLElement>>(ElementRef);
  effect(() => {
    if (!session.reauthRequired()) return;
    const draft = untracked(edited);
    if (draft !== null) drafts.keep(draft, section);
  });
  const kept = drafts.take<T>(section);
  if (kept === null) return null;
  afterNextRender(() => {
    destroyed.onDestroy(holdInView(() => (shown ? shown() : host)?.nativeElement));
    notifier.status($localize`:@@signing.draft-restored:Your entries were restored. Send them again.`);
  });
  return kept;
}

/** How long a page may still grow above the section after it was restored. */
const SETTLE_MS = 3000;

/**
 * Brings an element to the top, once it is there, and keeps it there while what stands above it still loads and pushes it down, until the reader scrolls,
 * types or clicks, or the page has had its time. Returns what ends it.
 */
function holdInView(el: () => HTMLElement | undefined): () => void {
  const show = (): void => el()?.scrollIntoView?.({ block: 'start' });
  show();
  if (typeof ResizeObserver === 'undefined') return () => undefined; // a test without layout
  const grown = new ResizeObserver(show);
  const acts = ['wheel', 'touchstart', 'pointerdown', 'keydown'] as const;
  const end = (): void => {
    grown.disconnect();
    clearTimeout(timer);
    for (const act of acts) removeEventListener(act, end, true);
  };
  const timer = setTimeout(end, SETTLE_MS);
  for (const act of acts) addEventListener(act, end, { capture: true, passive: true });
  grown.observe(document.body);
  return end;
}

/** The members of `now` that differ from `base`, null for none: a draft of these leaves what someone else saved meanwhile as it is. */
export function changedMembers<T extends object>(base: T, now: T): Partial<T> | null {
  const keys = (Object.keys(now) as (keyof T)[]).filter((k) => JSON.stringify(now[k]) !== JSON.stringify(base[k]));
  return keys.length === 0 ? null : (Object.fromEntries(keys.map((k) => [k, now[k]])) as Partial<T>);
}
