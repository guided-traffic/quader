import { Component, ResourceRef, resource } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { vi } from 'vitest';
import { ApiError } from '../api/problem';
import { settle as settleView } from '../testing/screen';
import { PagedResource, failureOf, readAgainWhileFailed } from './paged-resource';

/** A read whose answers the test gives one by one: each call waits for `answer` or `fail`. */
class Read<T> {
  calls = 0;
  private pending: { resolve: (v: T) => void; reject: (e: unknown) => void } | null = null;
  readonly load = (): Promise<T> => {
    this.calls++;
    return new Promise<T>((resolve, reject) => (this.pending = { resolve, reject }));
  };
  answer(value: T): void {
    this.pending?.resolve(value);
    this.pending = null;
  }
  fail(e: unknown): void {
    this.pending?.reject(e);
    this.pending = null;
  }
}

const gateway = (): ApiError => new ApiError(502, null, null, null, { call: { method: 'GET', path: '/api/v1/formats' } });

/** Lets the resources and the promises settle. */
async function settle(): Promise<void> {
  for (let i = 0; i < 4; i++) {
    TestBed.tick();
    await Promise.resolve();
    await new Promise((r) => setTimeout(r));
  }
}

describe('the failure of a read for its notice', () => {
  it('R-UI-216 a failed resource keeps its failure while it reads again, and its Retry reads the page\'s other failed reads with it', async () => {
    const page = new Read<string>();
    const formats = new Read<string[]>();
    const address = new Read<string>();
    const { loaded, others, again, failure } = TestBed.runInInjectionContext(() => {
      const loaded = resource({ loader: page.load });
      const others = resource({ loader: formats.load });
      const again = resource({ loader: address.load });
      return { loaded, others, again, failure: failureOf(loaded, { also: [others as ResourceRef<unknown>, again as ResourceRef<unknown>] }) };
    });
    await settle();
    const first = gateway();
    page.fail(first);
    formats.fail(gateway());
    address.answer('https://quader.example.com');
    await settle();
    expect(failure()).toBe(first);

    failure.retry();
    await settle();
    // The page and the formats read again, the address that answered does not; the notice's failure stays the same one meanwhile.
    expect([page.calls, formats.calls, address.calls]).toEqual([2, 2, 1]);
    expect(loaded.isLoading()).toBe(true);
    expect(failure()).toBe(first);

    const second = gateway();
    page.fail(second);
    await settle();
    expect(failure()).toBe(second);

    failure.retry();
    await settle();
    page.answer('npm-local');
    formats.answer(['npm']);
    await settle();
    expect(failure()).toBeNull();
    expect(others.value()).toEqual(['npm']);
    expect(again.value()).toBe('https://quader.example.com');
  });

  it('R-UI-216 a list keeps its failure while it starts again and clears it with the first page', async () => {
    const pages = new Read<{ items: string[]; nextCursor: string | null }>();
    const list = new PagedResource<string>((s) => s);
    void list.start(pages.load);
    const failed = gateway();
    pages.fail(failed);
    await settle();
    expect(list.error()).toBe(failed);

    void list.reload();
    expect(list.loading()).toBe(true);
    expect(list.error()).toBe(failed);
    pages.answer({ items: ['a'], nextCursor: null });
    await settle();
    expect(list.error()).toBeNull();
    expect(list.items()).toEqual(['a']);
  });
});

/** A page with one read beside its own: `answers` are the read's answers in order, an ApiError a failure. */
@Component({ selector: 'quader-side-read-host', template: '{{ side.hasValue() ? side.value() : "" }}' })
class SideReadHost {
  answers: (string | ApiError)[] = [];
  reads = 0;
  readonly side = resource({
    loader: async () => {
      const a = this.answers[this.reads++] ?? 'formats';
      if (a instanceof ApiError) throw a;
      return a;
    },
  });
  constructor() {
    readAgainWhileFailed(this.side);
  }
}

function setVisibility(state: 'visible' | 'hidden'): void {
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state });
  document.dispatchEvent(new Event('visibilitychange'));
}

describe('a read beside the page that failed', () => {
  beforeEach(() => vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] }));
  afterEach(() => {
    setVisibility('visible');
    vi.useRealTimers();
  });

  async function page(answers: (string | ApiError)[]) {
    TestBed.resetTestingModule();
    const fixture = TestBed.createComponent(SideReadHost);
    fixture.componentInstance.answers = answers;
    await settleView(fixture);
    const advance = async (ms: number): Promise<void> => {
      vi.advanceTimersByTime(ms);
      await settleView(fixture);
    };
    return { fixture, view: fixture.componentInstance, advance };
  }

  it('R-UI-216 reads again by itself after 3 s, then twice as long, and no more once it answered', async () => {
    const { fixture, view, advance } = await page([gateway(), gateway(), 'npm, NuGet']);
    expect(view.reads).toBe(1);
    await advance(2_999);
    expect(view.reads).toBe(1);
    await advance(1);
    expect(view.reads).toBe(2);
    await advance(3_000);
    expect(view.reads).toBe(2);
    await advance(3_000);
    expect(view.reads).toBe(3);
    expect((fixture.nativeElement as HTMLElement).textContent).toBe('npm, NuGet');
    await advance(600_000);
    expect(view.reads).toBe(3);
  });

  it('R-UI-216 is not read again after a refusal, nor while the window is hidden; it reads at once when the window is seen again', async () => {
    const refused = await page([new ApiError(403, null, null, null, { call: { method: 'GET', path: '/api/v1/formats' } })]);
    await refused.advance(60_000);
    expect(refused.view.reads).toBe(1);

    const hidden = await page([gateway()]);
    setVisibility('hidden');
    await hidden.advance(60_000);
    expect(hidden.view.reads).toBe(1);
    setVisibility('visible');
    await hidden.advance(0);
    expect(hidden.view.reads).toBe(2);
  });
});
