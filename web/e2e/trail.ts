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

/** How long the picture of one page may take. */
const pictureMs = 5_000;

/**
 * What a failed journey leaves to find its cause by: a trace of each of its browser contexts, a picture of each of its pages and
 * `requests.txt`. The pictures are taken here and not by the runner, whose option `screenshot` belongs to a worker: a file that sets it
 * runs after the files that do not, and the journeys run in the files' order. The trace begins once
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
  private readonly pictured = new Set<Page>();
  private traces = 0;
  private shots = 0;
  private pictures = true;
  private over = false;

  constructor(edge: string) {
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
    // A journey closes the contexts it opened: the trace is written before, and the pictures its failure may still ask for are taken.
    const close = context.close.bind(context);
    context.close = async (options) => {
      await this.end(context);
      if (!this.over) await this.shoot(context);
      this.contexts.delete(context);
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

  /** Takes the picture of each page of the context. */
  private async shoot(context: BrowserContext): Promise<void> {
    if (!this.pictures) return;
    for (const page of context.pages()) {
      if (this.pictured.has(page)) continue;
      this.pictured.add(page);
      const path = join(this.folder, `test-failed-${this.shots + 1}.png`);
      // A page that is gone or that hangs has no picture; the journey's own error stands.
      const taken = await page.screenshot({ path, timeout: pictureMs, caret: 'initial' }).then(() => true, () => false);
      if (taken) this.shots++;
    }
  }

  /** The journey's steps have ended: takes the picture of every open page of one that failed, before the fixtures close them. */
  async stepsEnded(info: TestInfo): Promise<void> {
    if (this.over) return;
    this.over = true;
    if (info.status === info.expectedStatus) return;
    const open = new Set([...this.contexts].flatMap((c) => c.browser()?.contexts() ?? [c]));
    for (const context of open) await this.shoot(context);
  }

  /** Ends every trace and takes no picture for the rest of the journey. */
  async noPictures(): Promise<void> {
    this.pictures = false;
    for (const context of [...this.tracing.keys()]) await this.end(context);
  }

  /** Keeps what a failed journey recorded beside its other results and in the report, and removes the rest. */
  async finish(info: TestInfo): Promise<void> {
    try {
      // A journey without the fixture `page` ends here.
      await this.stepsEnded(info);
      // A browser that is gone writes no trace; the requests are kept all the same.
      for (const context of [...this.tracing.keys()]) await this.end(context).catch((e: unknown) => console.log(`the trace was not written: ${String(e)}`));
      if (info.status === info.expectedStatus) return;
      const requests = info.outputPath('requests.txt');
      writeFileSync(requests, this.text());
      info.attachments.push({ name: 'requests.txt', path: requests, contentType: 'text/plain' });
      for (let i = 1; i <= this.shots; i++) {
        const path = info.outputPath(`test-failed-${i}.png`);
        copyFileSync(join(this.folder, `test-failed-${i}.png`), path);
        info.attachments.push({ name: 'screenshot', path, contentType: 'image/png' });
      }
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

/** Called before a journey shows or sends a token: no trace and no picture for the rest of it. */
export async function noPictures(): Promise<void> {
  await current?.noPictures();
}
