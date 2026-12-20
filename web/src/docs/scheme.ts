/** The key of the reader's own choice of scheme in the browser's storage. */
export const SCHEME_KEY = 'quader-docs-scheme';

export type Scheme = 'light' | 'dark';

/** Storage as the site uses it: a read and a write that may fail (a private window, storage turned off). */
export interface SchemeStore {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

function stored(store: SchemeStore | undefined): Scheme | undefined {
  try {
    const v = store?.getItem(SCHEME_KEY);
    return v === 'light' || v === 'dark' ? v : undefined;
  } catch {
    return undefined;
  }
}

/**
 * Sets the scheme before the page is drawn (Q-UI-1676): the reader's own choice in this browser wins over the scheme stored in
 * the account, which the server wrote into data-account-scheme; without either, the browser's setting decides.
 */
export function applyStoredScheme(root: HTMLElement, store: SchemeStore | undefined): void {
  const own = stored(store);
  if (own) root.dataset['scheme'] = own;
}

/** The scheme the page shows now. */
export function currentScheme(root: HTMLElement, prefersDark: boolean): Scheme {
  const v = root.dataset['scheme'] ?? root.dataset['accountScheme'];
  if (v === 'light' || v === 'dark') return v;
  return prefersDark ? 'dark' : 'light';
}

/** Switches to the other scheme and keeps the choice in this browser. */
export function toggleScheme(root: HTMLElement, store: SchemeStore | undefined, prefersDark: boolean): Scheme {
  const next: Scheme = currentScheme(root, prefersDark) === 'dark' ? 'light' : 'dark';
  root.dataset['scheme'] = next;
  try {
    store?.setItem(SCHEME_KEY, next);
  } catch {
    // The choice holds for this page only.
  }
  return next;
}

/** Labels the toggle with the scheme it switches to. */
export function labelToggle(button: HTMLElement, scheme: Scheme): void {
  const icon = button.querySelector('.icon');
  if (icon) icon.textContent = scheme === 'dark' ? 'light_mode' : 'dark_mode';
  button.setAttribute('aria-label', scheme === 'dark' ? 'Light colour scheme' : 'Dark colour scheme');
  button.setAttribute('aria-pressed', String(scheme === 'dark'));
}
