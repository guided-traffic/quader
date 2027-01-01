import { expectAccessible, renderScreen, text } from '../../testing/screen';
import { valueText } from '../value-list';
import { StageRow, Stages } from './stages';

// The one display of stages (R-UI-288, R-UI-299, Q-UI-2460): rows in the place's words, a failed one's exchange folded. Unit tier,
// milliseconds: three or five rows of a few words each.

function stage(over: Partial<StageRow> & Pick<StageRow, 'name' | 'state'>): StageRow {
  return { title: over.name, stateText: over.state, time: null, reason: null, facts: [], detail: null, exchange: null, ...over };
}

const FAILED: readonly StageRow[] = [
  stage({ name: 'plan', title: 'Name and manifest', state: 'passed', stateText: 'Passed', facts: [{ label: 'Files named', text: '3', kind: 'word' }] }),
  stage({
    name: 'transfer',
    title: 'Transfer',
    state: 'failed',
    stateText: 'Failed',
    reason: valueText((h) => `${h} answered 503 Service Unavailable.`, 'registry.npmjs.org'),
    facts: [{ label: "Quader's bound", text: "layers of a model's manifest", kind: 'code' }],
    detail: 'The upstream answered 503.',
    exchange: [
      { label: 'Request', text: 'GET https://registry.npmjs.org/x.tgz', kind: 'code', note: 'Shown without its query.' },
      { label: 'Status', text: '503 Service Unavailable', kind: 'word' },
      { label: 'Answer', text: '<html>busy</html>', kind: 'raw' },
      { label: 'Withheld', text: 'Shown to the Maintainers.', kind: 'muted' },
    ],
  }),
  stage({ name: 'store', title: 'Storing', state: 'not_reached', stateText: 'Not reached' }),
];

describe('A list of stages (R-UI-299)', () => {
  it('R-UI-299 each stage has its icon, its state for a screen reader, its title and what it learned; a value of data is code', async () => {
    const r = await renderScreen(Stages, { inputs: { stages: FAILED, testid: 'download-stages' } });
    const rows = [...r.root.querySelectorAll<HTMLElement>('li.stage')];
    expect(rows.map((s) => s.getAttribute('data-stage'))).toEqual(['plan', 'transfer', 'store']);
    expect(rows.map((s) => s.querySelector('.icon')!.textContent)).toEqual(['check_circle', 'cancel', 'radio_button_unchecked']);
    expect(rows.map((s) => s.querySelector('.visually-hidden')!.textContent)).toEqual([': Passed', ': Failed', ': Not reached']);
    expect(text(rows[0]!.querySelector('dl')!)).toBe('Files named3');
    expect(rows[0]!.querySelector('dd code')).toBeNull();
    expect(rows[1]!.querySelector('.body > dl dd code')?.textContent).toBe("layers of a model's manifest");
    // No time where the place has none; the stages after the failed one are muted and say nothing more.
    expect(r.root.querySelector('.time')).toBeNull();
    expect(rows[2]!.querySelector('.reason')).toBeNull();
    await expectAccessible(r.root);
  });

  it("R-UI-299 the failed stage's reason marks its values, and its exchange and the server's sentence fold under Technical details", async () => {
    const r = await renderScreen(Stages, { inputs: { stages: FAILED, testid: 'download-stages' } });
    const failed = r.root.querySelector<HTMLElement>('[data-stage="transfer"]')!;
    const reason = failed.querySelector<HTMLElement>('[data-testid="download-stages-reason"]')!;
    expect(text(reason)).toBe('registry.npmjs.org answered 503 Service Unavailable.');
    expect(reason.querySelector('code')?.textContent).toBe('registry.npmjs.org');
    const folded = failed.querySelector<HTMLElement>('quader-technical-details')!;
    expect(folded.querySelector('button[aria-expanded="false"]')).not.toBeNull();
    const exchange = folded.querySelector<HTMLElement>('[data-testid="download-stages-exchange"]')!;
    expect(exchange.querySelector('code')?.textContent).toBe('GET https://registry.npmjs.org/x.tgz');
    expect(text(exchange)).toContain('Shown without its query.');
    expect(exchange.querySelector('pre.raw')?.textContent).toBe('<html>busy</html>');
    expect(exchange.querySelector('dd.note')?.textContent).toBe('Shown to the Maintainers.');
    // The server's sentence has a name of its own, apart from the answer's, and is marked as English.
    const said = folded.querySelector<HTMLElement>('[data-testid="technical-details"]')!;
    expect([text(said.previousElementSibling as HTMLElement), text(said), said.lang]).toEqual(["Server's message", 'The upstream answered 503.', 'en']);
    // A passed stage folds nothing.
    expect(r.root.querySelector('[data-stage="plan"] quader-technical-details')).toBeNull();
  });

  it('R-UI-217 while something runs, its spinner with the stage that runs stands under the decided stages', async () => {
    const r = await renderScreen(Stages, { inputs: { stages: FAILED.slice(0, 1), running: 'Testing TLS.' } });
    expect(r.root.querySelectorAll('li.stage[data-stage]')).toHaveLength(1);
    expect(text(r.root.querySelector('li.running quader-loading')!)).toBe('Testing TLS.');
    const idle = await renderScreen(Stages, { inputs: { stages: FAILED.slice(0, 1) } });
    expect(idle.root.querySelector('li.running')).toBeNull();
  });
});
