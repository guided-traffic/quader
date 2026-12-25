import { DestroyRef, Injectable, inject } from '@angular/core';
import { Router } from '@angular/router';
import { BrowserStorage } from '../core/storage';

const PREFIX = 'quader.draft:';

/** The first or the last line of a private key in PEM or armor, whole or half pasted, encrypted or not. */
const PRIVATE_KEY = /-----(BEGIN|END) [A-Z0-9 ]*PRIVATE KEY/;

/** The names of the entries that hold a private key and that a draft leaves empty: the form says at these fields to fill them in again. */
export function privateKeyFields<T extends object>(entries: T): (keyof T & string)[] {
  return (Object.keys(entries) as (keyof T & string)[]).filter((k) => {
    const v = entries[k];
    return typeof v === 'string' && PRIVATE_KEY.test(v);
  });
}

/** A draft as JSON; a text that holds a private key, pasted by mistake into a field of public material, is left empty (R-UI-043). */
function draftJson(draft: unknown, indent?: number): string {
  return JSON.stringify(draft, (_, v: unknown) => (typeof v === 'string' && PRIVATE_KEY.test(v) ? '' : v), indent);
}

/** An address without the user and the password in it, as a draft keeps it (R-UI-043): the form has fields of their own for them. */
export function addressText(value: string): string {
  return value.replace(/^(\s*[a-z]+:\/\/)?[^/]*@/i, '$1');
}

/**
 * Drafts of non-secret forms (R-UI-042). Two jobs:
 *
 * - **Re-authentication.** An editor whose write answered 401 `reauthentication_required` calls
 *   `keep`; the draft waits in session storage under the route. After the sign-in returns to the
 *   route, the editor calls `take` and the form is filled again. Session storage dies with the tab.
 *   A page with several forms that save on their own names each by a section, so that none takes the
 *   draft of another.
 * - **Session end.** An open editor registers a getter with `track`; the "Your session has ended"
 *   dialog offers "Copy draft as JSON" from `snapshot`.
 *
 * Forms that hold a secret (a token value, a password) leave it out of both, and no text with a private key enters either: R-UI-043.
 */
@Injectable({ providedIn: 'root' })
export class DraftStore {
  private readonly storage = inject(BrowserStorage);
  private readonly router = inject(Router);
  private readonly getters = new Set<() => unknown>();

  /** The route without query and fragment, and the form's section on it, as the key of its draft. */
  private key(section: string, url = this.router.url): string {
    return PREFIX + url.split(/[?#]/)[0] + (section ? `#${section}` : '');
  }

  /** Stores the draft of the current route, or of one section of it; false when browser storage is blocked. */
  keep(draft: unknown, section = ''): boolean {
    return this.storage.set('session', this.key(section), draftJson(draft));
  }

  /** Whether the section of the current route has a draft, for a page that opens the section before its form takes it. */
  has(section: string): boolean {
    return this.storage.get('session', this.key(section)) !== null;
  }

  /** Whether the route `url` has a draft, its own or a section's. */
  holds(url: string): boolean {
    const route = this.key('', url);
    return this.storage.entries('session').some(([key]) => key === route || key.startsWith(`${route}#`));
  }

  /** Returns and removes the draft of the current route, or of one section of it, or null. */
  take<T>(section = ''): T | null {
    const raw = this.storage.get('session', this.key(section));
    if (raw === null) return null;
    this.storage.remove('session', this.key(section));
    try {
      return JSON.parse(raw) as T;
    } catch {
      return null;
    }
  }

  /**
   * Registers the draft of an open editor for "Copy draft as JSON"; the getter returns null while
   * the form is unchanged. Unregisters when the calling component is destroyed.
   */
  track(getter: () => unknown, destroyRef: DestroyRef): void {
    this.getters.add(getter);
    destroyRef.onDestroy(() => this.getters.delete(getter));
  }

  /** The drafts of all open editors as pretty JSON, or null when none has unsaved changes. */
  snapshot(): string | null {
    const drafts = [...this.getters].map((g) => g()).filter((d) => d !== null && d !== undefined);
    if (drafts.length === 0) return null;
    return draftJson(drafts.length === 1 ? drafts[0] : drafts, 2);
  }
}
