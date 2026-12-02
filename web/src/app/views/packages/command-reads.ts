import { Injectable, inject } from '@angular/core';
import { Router } from '@angular/router';
import { ClientSetupReads } from '../../api/package-reads';
import type { ClientSetup, ClientSetupQuery } from '../../api/packages-api';
import { LIVE_SLOW_MS } from '../../core/live-refresh';

/** The path of a URL of the application, without its query and fragment: what stays the same while one page is shown. */
function pathOf(url: string): string {
  return url.split(/[?#]/, 1)[0] ?? url;
}

interface Entry {
  readonly answer: Promise<ClientSetup>;
  readonly at: number;
  value: ClientSetup | null;
}

/**
 * The commands of the panels of a page (R-UI-217's exception, the owner, 2026-12-02): every read of `client-setup` a command of a
 * panel makes, kept for the page, so that the panel's button reads them before it opens (on the pointer or the keyboard's focus,
 * `prefetch`) and a panel that opens finds them at once (`peek`), at its final size. A read is kept while the page's path stays and read
 * again when it is older than a list's live read (`LIVE_SLOW_MS`, R-UI-213); the value it had is shown until the new one answers. A read
 * that failed is not kept: the panel's notice asks again.
 */
@Injectable({ providedIn: 'root' })
export class CommandReads {
  private readonly reads = inject(ClientSetupReads);
  private readonly router = inject(Router, { optional: true });
  private readonly entries = new Map<string, Entry>();
  private page: string | null = null;

  /** The answer of `client-setup` for a repository and a query: the page's read while it is fresh, else a new one. */
  get(repository: string, query: ClientSetupQuery): Promise<ClientSetup> {
    this.onPage();
    const key = keyOf(repository, query);
    const kept = this.entries.get(key);
    if (kept && Date.now() - kept.at < LIVE_SLOW_MS) return kept.answer;
    const entry: Entry = { answer: this.reads.get(repository, query), at: Date.now(), value: kept?.value ?? null };
    this.entries.set(key, entry);
    entry.answer.then(
      (v) => {
        entry.value = v;
      },
      () => {
        if (this.entries.get(key) === entry) {
          if (kept?.value) this.entries.set(key, { ...kept, at: 0 });
          else this.entries.delete(key);
        }
      },
    );
    return entry.answer;
  }

  /** Reads a command ahead of its panel; its failure is the panel's to show when it opens. */
  prefetch(repository: string, query: ClientSetupQuery): void {
    this.get(repository, query).catch(() => undefined);
  }

  /** The last answer of this page for a repository and a query, without reading; null where none has answered. */
  peek(repository: string, query: ClientSetupQuery): ClientSetup | null {
    this.onPage();
    return this.entries.get(keyOf(repository, query))?.value ?? null;
  }

  /** Forgets the reads of another page at the first use on a new path. */
  private onPage(): void {
    const page = this.router ? pathOf(this.router.url) : null;
    if (page !== this.page) {
      this.page = page;
      this.entries.clear();
    }
  }
}

function keyOf(repository: string, query: ClientSetupQuery): string {
  const q = query as unknown as Readonly<Record<string, unknown>>;
  return `${repository} ${JSON.stringify(Object.keys(q).sort().map((k) => [k, q[k]]))}`;
}
