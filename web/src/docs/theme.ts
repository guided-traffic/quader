/** The key of the reader's own choice of scheme in the browser's storage. */
export const THEME_KEY = 'quader-docs-theme';

export type Theme = 'light' | 'dark';

/** Storage as the site uses it: a read and a write that may fail (a private window, storage turned off). */
export interface ThemeStore {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

function stored(store: ThemeStore | undefined): Theme | undefined {
  try {
    const v = store?.getItem(THEME_KEY);
    return v === 'light' || v === 'dark' ? v : undefined;
  } catch {
    return undefined;
  }
}

/**
 * Sets the scheme before the page is drawn (Q-UI-1676): the reader's own choice in this browser wins over the theme stored in
 * the account, which the server wrote into data-account-theme; without either, the browser's setting decides.
 */
export function applyStoredTheme(root: HTMLElement, store: ThemeStore | undefined): void {
  const own = stored(store);
  if (own) root.dataset['theme'] = own;
}

/** The scheme the page shows now. */
export function currentTheme(root: HTMLElement, prefersDark: boolean): Theme {
  const v = root.dataset['theme'] ?? root.dataset['accountTheme'];
  if (v === 'light' || v === 'dark') return v;
  return prefersDark ? 'dark' : 'light';
}

/** Switches to the other scheme and keeps the choice in this browser. */
export function toggleTheme(root: HTMLElement, store: ThemeStore | undefined, prefersDark: boolean): Theme {
  const next: Theme = currentTheme(root, prefersDark) === 'dark' ? 'light' : 'dark';
  root.dataset['theme'] = next;
  try {
    store?.setItem(THEME_KEY, next);
  } catch {
    // The choice holds for this page only.
  }
  return next;
}

/** Labels the toggle with the scheme it switches to. */
export function labelToggle(button: HTMLElement, theme: Theme): void {
  const icon = button.querySelector('.icon');
  if (icon) icon.textContent = theme === 'dark' ? 'light_mode' : 'dark_mode';
  button.setAttribute('aria-label', theme === 'dark' ? 'Light colour scheme' : 'Dark colour scheme');
  button.setAttribute('aria-pressed', String(theme === 'dark'));
}
