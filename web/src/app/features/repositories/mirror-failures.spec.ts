import { ApiError } from '../../api/problem';
import { MirrorFailure, RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi, sampleMirrorStatus } from '../../api/testing/fakes-catalog';
import { downloadFailure } from '../../api/testing/fakes-remote-downloads';
import { button, expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { MIRROR_FAILURES_PAGE, MirrorFailures } from './mirror-failures';
import { MirrorStatusPanel } from './mirror-status';

// R-REPO-086, R-UI-299: a mirror's failed packages say why, with their details on demand. Unit tier, milliseconds: the fake API answers
// a few failures of a few hundred bytes each.

const REF = 'web/npm-remote';

function failed(name: string, over: Partial<MirrorFailure> = {}, failure: Parameters<typeof downloadFailure>[0] = {}): MirrorFailure {
  return {
    name,
    attempts: 3,
    permanent: false,
    at: '2026-12-21T09:14:03Z',
    failure: downloadFailure({
      file: `${name}/-/${name}-1.0.0.tgz`,
      address: `https://registry.npmjs.org/${name}/-/${name}-1.0.0.tgz`,
      retry: { decision: 'none', reason: 'attempts_spent', at: null },
      exchanges: [
        {
          role: 'file',
          method: 'GET',
          address: `https://registry.npmjs.org/${name}/-/${name}-1.0.0.tgz`,
          status: 503,
          contentType: 'text/html',
          received: 46,
          expected: null,
          ms: 41,
          answeredHost: null,
        },
      ],
      trace: '4bf92f3577b34da6a3ce929d0e0e4736',
      attempt: 3,
      ...failure,
    }),
    ...over,
  };
}

async function render(items: readonly MirrorFailure[], setup: (fake: FakeRepositoriesApi) => void = () => undefined) {
  const r = await renderScreen(MirrorFailures, {
    inputs: { key: REF },
    setup: (get) => {
      const fake = get(RepositoriesApi) as FakeRepositoriesApi;
      fake.mirrorFailureItems = [...items];
      setup(fake);
    },
  });
  return { r, fake: r.get(RepositoriesApi) as FakeRepositoriesApi };
}

const rows = (root: HTMLElement): HTMLElement[] => [...root.querySelectorAll<HTMLElement>('[data-testid="mirror-failures"] > li')];

describe("A mirror's failed packages", () => {
  it('R-REPO-086 R-UI-299 each package says why in a sentence and what the pass does with it, the latest first as the API pages them', async () => {
    const { r, fake } = await render([
      failed('left-pad'),
      failed('is-odd', { permanent: true, attempts: 1 }, { class: 'bound', step: 'parse', side: 'quader', code: 'payload_too_large', status: 200, retry: { decision: 'none', reason: 'repeats', at: null }, bound: { key: 'json_document_bytes', limit: 10_485_760, value: 31_457_280, raisedBy: 'nobody' } }),
      failed('react', { attempts: 0 }),
      failed('three', { attempts: 1 }, { class: 'bound', step: 'parse', side: 'quader', code: 'upstream_failed', status: 200, retry: { decision: 'retry', reason: 'may_pass', at: null }, bound: { key: 'read_seconds', limit: 30, value: 30, raisedBy: 'nobody' } }),
    ]);
    expect(fake.mirrorFailureCalls).toEqual([{ key: REF, cursor: null, limit: MIRROR_FAILURES_PAGE }]);
    expect(text(r.root.querySelector('h3')!)).toBe('Failed packages');
    const [pad, odd, react, three] = rows(r.root);
    expect(text(three!.querySelector('.why')!)).toBe(
      'Quader did not finish reading the file the upstream sent within 30 seconds, so nothing was stored. No setting raises this limit.',
    );
    expect(text(pad!.querySelector('.name')!)).toBe('left-pad');
    expect(text(pad!.querySelector('.why')!)).toBe('registry.npmjs.org answered 503 Service Unavailable, an error of its own. A later attempt may succeed.');
    expect(text(pad!.querySelector('[data-testid="mirror-failure-follow"]')!)).toBe(
      'Not retried in this pass: its attempts are spent. The next pass tries it again',
    );
    expect(text(odd!.querySelector('.why')!)).toContain("Quader refused what the upstream sent: a JSON document of the upstream is 30.0 MiB, more than Quader's limit of 10.0 MiB. No setting raises this limit.");
    expect(text(odd!.querySelector('[data-testid="mirror-failure-follow"]')!)).toBe(
      'Not retried in this pass: every attempt would end the same. The next pass tries it again',
    );
    expect(text(react!.querySelector('[data-testid="mirror-failure-follow"]')!)).toBe('Failed in an earlier pass; the pass in progress tries it again');
    // Closed: nothing technical stands in the list.
    expect(r.root.querySelector('quader-download-failure')).toBeNull();
    await expectAccessible(r.root);
  });

  it("R-UI-299 R-REPO-086 a package opens to the stages of its request, its attempt and facts with the trace ID; the upstream's words only to whom the API gives them", async () => {
    const { r } = await render([failed('left-pad', {}, { excerpt: null, upstreamWithheld: true })]);
    const opener = r.root.querySelector<HTMLButtonElement>('[data-testid="mirror-failures"] button[aria-expanded]')!;
    expect(opener.getAttribute('aria-label')).toBe('Details of left-pad');
    opener.click();
    await settle(r.fixture);
    expect(opener.getAttribute('aria-expanded')).toBe('true');
    const details = r.root.querySelector('quader-download-failure')!;
    const stages = [...details.querySelectorAll('[data-testid="download-stages"] li.stage')];
    expect(stages.map((s) => [s.querySelector('.title')!.textContent, s.getAttribute('data-stage'), s.className.match(/state-(\w+)/)![1]])).toEqual([
      ['Connection to the upstream', 'connection', 'passed'],
      ['Request and answer', 'answer', 'failed'],
      ['What the upstream sent', 'content', 'not_reached'],
    ]);
    // The withheld line where the upstream's answer stands, folded with the failed stage's exchange.
    expect(text(details.querySelector('[data-testid="download-stages-exchange"]')!)).toContain(
      "The upstream's answer is shown to the repository's Maintainers and Owners.",
    );
    expect(text(details.querySelector('[data-testid="download-follow"]')!)).toBe('Not retried in this pass: its attempts are spent. The next pass tries it again');
    expect(text(details.querySelector('[data-testid="download-trace"]')!)).toContain('4bf92f3577b34da6a3ce929d0e0e4736');
    // The address and the status stand in the folded exchange, not twice in the facts.
    expect([...details.querySelectorAll('.failure-facts dt')].map((d) => text(d))).not.toContain('Address');
    // A read again keeps the package open (R-UI-213).
    await settle(r.fixture);
    expect(r.root.querySelector('quader-download-failure')).not.toBeNull();
    await expectAccessible(r.root);
  });

  it('R-REPO-086 Load more reads the next page with its cursor; a reader the API refuses sees no section', async () => {
    const many = Array.from({ length: MIRROR_FAILURES_PAGE + 2 }, (_, i) => failed(`pkg-${String(i).padStart(2, '0')}`));
    const { r, fake } = await render(many);
    expect(rows(r.root)).toHaveLength(MIRROR_FAILURES_PAGE);
    button(r.root, 'Load more').click();
    await settle(r.fixture);
    expect(fake.mirrorFailureCalls.at(-1)).toEqual({ key: REF, cursor: String(MIRROR_FAILURES_PAGE), limit: MIRROR_FAILURES_PAGE });
    expect(rows(r.root)).toHaveLength(MIRROR_FAILURES_PAGE + 2);
    expect([...r.root.querySelectorAll('button')].some((b) => text(b) === 'Load more')).toBe(false);

    const refused = await render([], (fake) => (fake.mirrorFailuresError = new ApiError(403, { code: 'forbidden' }, null)));
    expect(refused.r.root.querySelector('h3')).toBeNull();
    expect(refused.r.root.querySelector('[data-testid="error-notice"]')).toBeNull();
  });

  it('R-REPO-086 the status shows the list where a pass left packages failed, and its count links to it', async () => {
    const r = await renderScreen(MirrorStatusPanel, {
      inputs: { key: REF, intervalMs: 60_000 },
      setup: (get) => {
        const fake = get(RepositoriesApi) as FakeRepositoriesApi;
        fake.repositories.push({ key: 'npm-remote', project: 'web', class: 'remote', format: 'npm' });
        fake.mirrorStatuses = [sampleMirrorStatus({ lastCompletePass: { ...sampleMirrorStatus().lastCompletePass!, outcome: 'partial', packagesFailed: 1 } })];
        fake.mirrorFailureItems = [failed('left-pad')];
      },
    });
    const list = r.root.querySelector('quader-mirror-failures')!;
    expect(rows(list as HTMLElement)).toHaveLength(1);
    const heading = list.querySelector<HTMLElement>('h3')!;
    heading.scrollIntoView = vi.fn();
    button(r.root, 'Show them').click();
    expect(heading.scrollIntoView).toHaveBeenCalled();
    expect(document.activeElement).toBe(heading);

    const none = await renderScreen(MirrorStatusPanel, {
      inputs: { key: REF, intervalMs: 60_000 },
      setup: (get) => {
        const fake = get(RepositoriesApi) as FakeRepositoriesApi;
        fake.repositories.push({ key: 'npm-remote', project: 'web', class: 'remote', format: 'npm' });
        fake.mirrorStatuses = [sampleMirrorStatus()];
      },
    });
    expect(none.root.querySelector('quader-mirror-failures')).toBeNull();
    expect((none.get(RepositoriesApi) as FakeRepositoriesApi).mirrorFailureCalls).toEqual([]);
  });
});
