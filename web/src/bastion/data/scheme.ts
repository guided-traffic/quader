import { DOCUMENT } from '@angular/common';
import { Injectable, computed, inject, signal } from '@angular/core';
import { BrowserStorage } from '../../app/core/storage';

export type Scheme = 'light' | 'dark';

/** The key of the visitor's mode in the browser (no cookie, W-35's B.7). The script of the page's head reads it too (public/scheme.js). */
export const SCHEME_KEY = 'quader.scheme';

/**
 * The mode of the Bastion's pages (R-UI-227): the visitor's system's, followed while it changes, until the top bar's toggle switches to
 * the other one. That choice is kept in this browser only while it differs from the system (Q-UI-2596): a Bastion has no settings in
 * which a visitor could give the mode back to the system, so toggling back to what the system shows does.
 */
@Injectable({ providedIn: 'root' })
export class BastionScheme {
  private readonly storage = inject(BrowserStorage);
  private readonly document = inject(DOCUMENT);
  private readonly query = this.document.defaultView?.matchMedia?.('(prefers-color-scheme: dark)') ?? null;
  private readonly system = signal<Scheme>(this.query?.matches ? 'dark' : 'light');
  private readonly choice = signal<Scheme | null>(null);

  /** The mode the page shows. */
  readonly shown = computed<Scheme>(() => this.choice() ?? this.system());

  constructor() {
    const stored = this.storage.get('local', SCHEME_KEY);
    this.keep(stored === 'light' || stored === 'dark' ? stored : null);
    this.query?.addEventListener?.('change', (e) => {
      this.system.set(e.matches ? 'dark' : 'light');
      this.keep(this.choice());
    });
  }

  toggle(): void {
    this.keep(this.shown() === 'dark' ? 'light' : 'dark');
  }

  /** Applies a choice and keeps it, or drops it when it is what the system shows. */
  private keep(scheme: Scheme | null): void {
    const own = scheme === this.system() ? null : scheme;
    this.choice.set(own);
    const root = this.document.documentElement;
    if (own === null) {
      this.storage.remove('local', SCHEME_KEY);
      root.removeAttribute('data-scheme');
    } else {
      this.storage.set('local', SCHEME_KEY, own);
      root.setAttribute('data-scheme', own);
    }
  }
}
