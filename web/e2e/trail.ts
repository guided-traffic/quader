import { copyFileSync, existsSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import type { BrowserContext, Page, Request, TestInfo } from '@playwright/test';
import { redact } from './redact';

/** One request of `requests.txt`. */
interface Line {
  at: number;
  method: string;
  path: string;
  status: string;
  replica: string;
  /** Until its last byte, or until its first while it runs; null without an answer. */
  ms: number | null;
}

/** Where a request went: the path, with the origin when it is another than the edge's, and never the query or the fragment. */
function pathOf(url: string, edge: string): string | null {
  const u = new URL(url);
  if (u.protocol !== 'http:' && u.protocol !== 'https:') return null;
  return u.origin === edge ? u.pathname : u.origin + u.pathname;
}

/**
 * What a failed journey leaves to find its cause by: a trace of each of its browser contexts and `requests.txt`. The trace begins once
 * a session shows (`traceFrom`) and ends before the next sign-in, the sign-out and a token on the screen; it holds the actions, the
 * page's outline and its pictures, and not its requests, whose headers carry the session (Playwright records them with the DOM's
 * snapshots and only with them). `requests.txt` names every request of the journey without what it carried. A journey that passes
 * leaves neither.
 */
export class Trail {
  private readonly lines = new Map<Request, Line>();
  private readonly contexts = new Set<BrowserContext>();
  private readonly tracing = new Map<BrowserContext, string>();
  private readonly folder = mkdtempSync(join(tmpdir(), 'quader-journey-'));
  private readonly edge: string;
  private traces = 0;
  private pictures = true;

  constructor(
    edge: string,
    private readonly screenshots: boolean,
  ) {
    this.edge = new URL(edge).origin;
  }

  /** Writes down the requests of the context's pages from here on. */
  watch(context: BrowserContext): void {
    if (this.contexts.has(context)) return;
    this.contexts.add(context);
    context.on('request', (r) => {
      const path = pathOf(r.url(), this.edge);
      if (path !== null) this.lines.set(r, { at: Date.now(), method: r.method(), path, status: 'no answer', replica: '', ms: null });
    });
    context.on('response', (r) => {
      const line = this.lines.get(r.request());
      if (!line) return;
      line.status = `${r.status()}`;
      line.ms = Date.now() - line.at;
      line.replica = r.headers()['x-quader-replica'] ?? '';
    });
    const ended = (r: Request): void => {
      const line = this.lines.get(r);
      if (line) line.ms = Date.now() - line.at;
    };
    context.on('requestfinished', ended);
    context.on('requestfailed', (r) => {
      ended(r);
      const line = this.lines.get(r);
      if (line && line.status === 'no answer') line.status = r.failure()?.errorText ?? line.status;
    });
    // A journey closes the contexts it opened: the trace is written before.
    const close = context.close.bind(context);
    context.close = async (options) => {
      await this.end(context);
      await close(options);
    };
  }

  /** Begins the trace of the context, unless the journey shows a token. */
  async start(context: BrowserContext): Promise<void> {
    this.watch(context);
    if (!this.pictures || this.tracing.has(context)) return;
    this.tracing.set(context, join(this.folder, `trace-${++this.traces}.zip`));
    await context.tracing.start({ screenshots: true, snapshots: { aria: true, screen: true }, sources: true });
  }

  async end(context: BrowserContext): Promise<void> {
    const path = this.tracing.get(context);
    if (!path) return;
    this.tracing.delete(context);
    await context.tracing.stop({ path });
  }

  /** Ends every trace for the rest of the journey. */
  async noPictures(): Promise<void> {
    if (this.screenshots) throw new Error("noPictures(): the file needs test.use({ screenshot: 'off' }), or a failure's picture shows the token");
    this.pictures = false;
    for (const context of [...this.tracing.keys()]) await this.end(context);
  }

  /** Keeps what a failed journey recorded beside its other results and in the report, and removes the rest. */
  async finish(info: TestInfo): Promise<void> {
    try {
      // A browser that is gone writes no trace; the requests are kept all the same.
      for (const context of [...this.tracing.keys()]) await this.end(context).catch((e: unknown) => console.log(`the trace was not written: ${String(e)}`));
      if (info.status === info.expectedStatus) return;
      const requests = info.outputPath('requests.txt');
      writeFileSync(requests, this.text());
      info.attachments.push({ name: 'requests.txt', path: requests, contentType: 'text/plain' });
      for (let i = 1; i <= this.traces; i++) {
        const recorded = join(this.folder, `trace-${i}.zip`);
        if (!existsSync(recorded)) continue;
        const path = info.outputPath(`trace-${i}.zip`);
        copyFileSync(recorded, path);
        info.attachments.push({ name: 'trace', path, contentType: 'application/zip' });
      }
    } finally {
      rmSync(this.folder, { recursive: true, force: true });
    }
  }

  private text(): string {
    const lines = [...this.lines.values()].map((l) =>
      [new Date(l.at).toISOString(), l.method, l.path, l.status, l.ms === null ? '-' : `${l.ms} ms`, l.replica].join('  ').trimEnd(),
    );
    return redact(['time  method  path  status  duration  replica', ...lines, ''].join('\n'));
  }
}

/** The running journey's trail (the automatic fixture `trail` of support.ts): one worker runs one journey at a time. */
let current: Trail | undefined;

export function setTrail(trail: Trail | undefined): void {
  current = trail;
}

/** Begins the trace of the page's context: the sign-ins of support.ts call it, and a journey whose page never signs in. */
export async function traceFrom(page: Page): Promise<void> {
  await current?.start(page.context());
}

/** Ends the trace of the page's context before a password is typed or the session ends; its requests stay written down. */
export async function endTrace(page: Page): Promise<void> {
  current?.watch(page.context());
  await current?.end(page.context());
}

/**
 * Called before a journey shows or sends a token: no trace for the rest of it. The journey's file switches the picture of a failure off
 * too (`test.use({ screenshot: 'off' })`), which this function checks.
 */
export async function noPictures(): Promise<void> {
  await current?.noPictures();
}
