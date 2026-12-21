import { describe, expect, it } from 'vitest';
import { ApiError } from '../../api/problem';
import { SystemApi } from '../../api/system-api';
import { FakeSystemApi, sampleWorkerLoad } from '../../api/testing/fakes';
import { answerOf, button, renderScreen } from '../../testing/screen';
import { WorkerLoadSection } from './worker-load';
import { busyFigure, works } from './worker-load-model';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const fake = (get: Get): FakeSystemApi => get(SystemApi) as FakeSystemApi;
const words = (el: Element): string => el.textContent!.replace(/\s+/g, ' ').trim();
const field = (root: HTMLElement, q: string): HTMLInputElement => root.querySelector<HTMLInputElement>(`input[name="slots-${q}"]`)!;

describe('The workers of the system status (R-UI-038, R-ARCH-016)', () => {
  it('R-UI-038 each worker shows its speed and its busy places, its replica name as a detail', async () => {
    const { root } = await renderScreen(WorkerLoadSection);
    const rows = [...root.querySelectorAll('quader-data-table')][1]!.querySelectorAll('tbody tr');
    expect(rows.length).toBe(2);
    expect(words(rows[0]!.querySelector('th')!)).toBe('Worker 1 quader-worker-0');
    expect([...rows[0]!.querySelectorAll('.figure')].map(words)).toEqual(['46.0 MiB/s', '3 of 3', '1 of 2', '0 of 2', '0 of 4']);
    expect(words(rows[1]!.querySelector('th .what')!)).toBe('quader-worker-1');
  });

  it('R-UI-300 every number says what it counts', async () => {
    const { root } = await renderScreen(WorkerLoadSection);
    const figures = [...root.querySelectorAll('.figure')];
    expect(figures.length).toBe(4 * 2 + 2 * 5);
    for (const f of figures) expect(f.getAttribute('aria-describedby'), words(f)).toBeTruthy();
    const waiting = root.querySelector('[data-queue="downloads"]')!.querySelectorAll('.figure')[1]!;
    expect(document.getElementById(waiting.getAttribute('aria-describedby')!)!.textContent).toContain('Waiting until a worker is free:\u00a012.');
  });

  it('R-ARCH-016 an administrator chooses up to the maximum; the whole choice is saved', async () => {
    const { root, fixture, get } = await renderScreen(WorkerLoadSection);
    const downloads = field(root, 'downloads');
    expect(downloads.value).toBe('3');
    expect(words(root.querySelector('[data-queue="downloads"] .hint')!)).toBe('At most 4');
    expect(button(root, /Save changes/).disabled).toBe(true);

    downloads.value = '5';
    await answerOf(fixture, () => downloads.dispatchEvent(new Event('input')));
    await answerOf(fixture, () => button(root, /Save changes/).click());
    expect(fake(get).slotWrites).toEqual([]);
    expect(words(root.querySelector('[data-queue="downloads"] .field-error')!)).toBe('Enter a whole number from 1 to 4.');

    downloads.value = '1';
    await answerOf(fixture, () => downloads.dispatchEvent(new Event('input')));
    await answerOf(fixture, () => button(root, /Save changes/).click());
    expect(fake(get).slotWrites).toEqual([{ slots: { downloads: 1, mirror: 2, index: 2, contents: 4 } }]);
    // The three downloads that run finish: more run than the number allows, and the row says so.
    const first = [...root.querySelectorAll('quader-data-table')][1]!.querySelector('tbody tr')!;
    expect(words(first.querySelectorAll('.figure')[1]!)).toBe('3 of 1');
    expect(button(root, /Save changes/).disabled).toBe(true);
  });

  it('R-UI-213 the section reads fast while a worker works, and keeps a number that is not saved', async () => {
    const { root, fixture, get } = await renderScreen(WorkerLoadSection);
    const load = sampleWorkerLoad();
    expect(works(load)).toBe(true);
    expect(works({ queues: load.queues.map((q) => ({ ...q, busy: 0, waiting: 0 })), workers: [load.workers[1]!] })).toBe(false);

    field(root, 'mirror').value = '1';
    await answerOf(fixture, () => field(root, 'mirror').dispatchEvent(new Event('input')));
    fake(get).workersResult = { ...load, queues: load.queues.map((q) => ({ ...q, slots: q.maximum, waiting: 0 })) };
    await answerOf(fixture, () => void (fixture.componentInstance as unknown as { live: { now(): Promise<void> } }).live.now());
    expect(field(root, 'mirror').value).toBe('1');
    expect(field(root, 'downloads').value).toBe('4');
    expect(words(root.querySelector('[data-queue="downloads"]')!.querySelectorAll('.figure')[1]!)).toBe('0');
  });

  it('R-ARCH-016 a reader without the right to change settings sees the numbers and no field', async () => {
    const { root } = await renderScreen(WorkerLoadSection, { capabilities: ['settings:read'] });
    expect(root.querySelector('input')).toBeNull();
    expect(words(root.querySelector('[data-queue="downloads"] .choice')!)).toBe('3 of at most 4');
  });

  it('R-ARCH-016 work no worker does says so, a refused number stands at its field, and a lowered number is explained', async () => {
    const { root, fixture, get } = await renderScreen(WorkerLoadSection, {
      setup: (g) => {
        const load = sampleWorkerLoad();
        fake(g).workersResult = { ...load, queues: load.queues.map((q) => (q.queue === 'index' ? { ...q, maximum: 0, slots: 0 } : q)) };
      },
    });
    expect(words(root.querySelector('[data-queue="index"] .choice')!)).toBe('No worker does this work.');
    fake(get).writeError = new ApiError(422, { code: 'validation_failed', title: 'Invalid', status: 422, errors: [{ pointer: '/slots/downloads', code: 'out_of_range', detail: 'The number lies between 1 and 2.' }] }, null);
    field(root, 'downloads').value = '4';
    await answerOf(fixture, () => field(root, 'downloads').dispatchEvent(new Event('input')));
    await answerOf(fixture, () => button(root, /Save changes/).click());
    expect(root.querySelector('[data-queue="downloads"] .field-error')).not.toBeNull();
    expect(root.querySelector('quader-error-notice')).toBeNull();
    expect(busyFigure({ queue: 'downloads', maximum: 4, slots: 1, busy: 3 }).tip).toContain('Only 1 may run at once');
  });
});
