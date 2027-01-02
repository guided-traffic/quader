import { Bastion, BastionSign, BastionsApi } from '../../api/bastions-api';
import { ApiError } from '../../api/problem';
import {
  FakeBastionsApi,
  inDays,
  sampleBastion,
  sampleBastionContact,
  sampleBastionSign,
  sampleBastionToken,
} from '../../api/testing/fakes-bastions';
import { Notifier } from '../../core/notifier';
import { formatTime } from '../../shared/time-format';
import { seriousViolations } from '../../testing/axe';
import { answerOf, browserStorage, buttonByText, renderScreen, settle, text, unavailableReason } from '../../testing/screen';
import { headWarnings } from './bastion-fold';
import { BastionList } from './bastion-list';
import { expectedText, seenText, signRemedy, signSentence } from './bastion-signs';

const WRITER = ['endpoints:read', 'endpoints:write', 'tokens:revoke', 'audit:read'];
/** Every rule with what its sentence depends on. */
const SAID: readonly Pick<BastionSign, 'rule' | 'seen'>[] = [
  ...(['forbidden_call', 'token_elsewhere', 'no_handshake', 'switched_off', 'over_limits', 'over_throughput', 'checks_refused'] as const).map((rule) => ({ rule, seen: {} })),
  { rule: 'address', seen: { what: 'second' } },
  { rule: 'address', seen: { what: 'moved' } },
  { rule: 'names_walked', seen: {} },
  { rule: 'credentials_tried', seen: {} },
];
const elsewhere = (over: Partial<BastionSign> = {}): BastionSign =>
  sampleBastionSign({ rule: 'token_elsewhere', seen: { route: 'GET /api/v1/projects/{key}', method: 'GET' }, replica: '', ...over });

const overLimits = (over: Partial<BastionSign> = {}): BastionSign =>
  sampleBastionSign({
    rule: 'over_limits',
    kind: 'likely',
    count: 4,
    seen: { measure: 'flights5m', value: 210, windowSeconds: 300, from: inDays(-1 / 288) },
    expected: { figure: 64, threshold: 160 },
    replica: '',
    address: null,
    ...over,
  });

const overThroughput = (over: Partial<BastionSign> = {}): BastionSign =>
  overLimits({
    rule: 'over_throughput',
    kind: 'through',
    seen: { measure: 'bytes10m', value: 512e9, windowSeconds: 600, from: inDays(-1 / 144) },
    expected: { figure: 120e9, perSecond: 200e6, threshold: 308_719_476_736 },
    ...over,
  });

/** A sign of a rule that counts in windows of ten minutes. */
const inWindows = (rule: BastionSign['rule'], kind: BastionSign['kind'], seen: BastionSign['seen'], threshold?: number, over: Partial<BastionSign> = {}): BastionSign =>
  overLimits({ rule, kind, seen: { windowSeconds: 600, from: inDays(-1 / 144), ...seen }, expected: threshold ? { threshold } : {}, ...over });

const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;
const blocks = (root: HTMLElement): HTMLElement[] => [...root.querySelectorAll<HTMLElement>('[data-testid="bastion-sign"]')];
const acts = (root: HTMLElement): HTMLElement | null => root.querySelector<HTMLElement>('[data-testid="bastion-sign-acts"]');
const acknowledgeButtons = (root: HTMLElement): HTMLButtonElement[] => [...root.querySelectorAll<HTMLButtonElement>('[data-testid="bastion-sign-acknowledge"]')];

/** The page with this one Bastion, its card open. */
async function openCard(bastion: Bastion, capabilities: readonly string[] = WRITER) {
  browserStorage.clear('local');
  const screen = await renderScreen(BastionList, {
    capabilities,
    setup: (g) => void ((g(BastionsApi) as FakeBastionsApi).bastions = [bastion]),
  });
  screen.root.querySelector<HTMLButtonElement>('.head h2 button.fold')!.click();
  await settle(screen.fixture);
  return { ...screen, api: screen.get(BastionsApi) as FakeBastionsApi };
}

describe("What a Bastion's signs say (R-BAS-9350)", () => {
  const now = Date.parse('2026-12-28T14:00:00Z');
  const seen = (over: Partial<BastionSign>): string => {
    const s = seenText(sampleBastionSign(over), now, 'en');
    return s === null ? '' : [s.text, s.route].filter((p) => p !== undefined && p !== '').join(' ').replace(/\u00a0/g, ' ');
  };

  it('R-BAS-9350 every rule has a sentence of its own, and says what helps', () => {
    expect(new Set(SAID.map(signSentence)).size).toBe(SAID.length);
    expect(new Set(SAID.map(signRemedy)).size).toBe(SAID.length);
    expect(signSentence(sampleBastionSign())).toBe('It made a call that no Bastion makes.');
  });

  it('R-BAS-9350 a forbidden call names its method and where it went, or what about it no Bastion does', () => {
    const call = (s: BastionSign['seen']): string => seen({ seen: s });
    expect(call({ what: 'method', family: 'api', method: 'DELETE' })).toBe('a request with the method DELETE to package or API addresses');
    expect(call({ what: 'path', family: 'files', method: 'GET' })).toBe('a request with the method GET to file addresses');
    expect(call({ what: 'path', family: 'registry', method: 'PUT' })).toBe('a request with the method PUT to the registry');
    expect(call({ what: 'method', family: 'link', method: 'POST' })).toBe('a request with the method POST to a download link');
    expect(call({ what: 'path', family: 'interface', method: 'GET' })).toBe('a request with the method GET to the Bastion interface');
    expect(call({ what: 'method', family: 'other', method: 'OTHER' })).toBe('a request with an unknown method to another address');
    expect(call({ what: 'interfaceRoute' })).toBe('a call of the Bastion interface that it does not have');
    expect(call({ what: 'interfaceMethod' })).toBe('a call of the Bastion interface that it does not have');
    expect(call({ what: 'credential' })).toBe('a session or an API key on a passed-on request');
    expect(call({ what: 'checkCredential' })).toBe('a question about a value that is no token of a client');
    // What the sign does not say is left out, never written as an empty sentence.
    expect(call({})).toBe('');
    expect(call({ what: 'method', family: 'api' })).toBe('');
  });

  it("R-BAS-9350 a token used elsewhere names the method once and the route's pattern, whether the pattern begins with the method or not", () => {
    expect(seenText(elsewhere(), now, 'en')).toEqual({ text: 'GET', route: '/api/v1/projects/{key}' });
    expect(seen({ rule: 'token_elsewhere', seen: { route: '/v2/', method: 'GET' } })).toBe('GET /v2/');
    expect(seen({ rule: 'token_elsewhere', seen: { route: '/v2/', method: 'OTHER' } })).toBe('/v2/');
    expect(seen({ rule: 'token_elsewhere', seen: {} })).toBe('');
  });

  it('R-BAS-9350 requests without a handshake are counted, one in the singular, and names past the bound are "more than" it', () => {
    expect(seen({ rule: 'no_handshake', seen: { calls: 57 } })).toBe('57 requests under this name');
    expect(seen({ rule: 'no_handshake', seen: { calls: 1 } })).toBe('1 request under this name');
    expect(seen({ rule: 'no_handshake', seen: { names: 257 } })).toBe('more than 256 names within an hour');
    expect(seen({ rule: 'no_handshake', seen: {} })).toBe('');
  });

  it('R-BAS-9350 the use of what was switched off says what and since when, with its date on another day', () => {
    const since = '2026-12-28T13:58:00.123456Z';
    const off = (what: NonNullable<BastionSign['seen']['switch']>, at = since): string => seen({ rule: 'switched_off', seen: { switch: what, calls: 212 }, expected: { since: at, withinSeconds: 300 } });
    const time = formatTime(since, { part: 'minutes' });
    expect(off('disabled')).toBe(`212 requests after it was disabled at ${time}`);
    expect(off('gui')).toBe(`212 requests after its web interface was switched off at ${time}`);
    expect(off('docs')).toBe(`212 requests after its documentation was switched off at ${time}`);
    expect(off('handover')).toBe(`212 requests after its direct reads were switched off at ${time}`);
    const before = '2026-12-20T13:58:00.123456Z';
    expect(off('disabled', before)).toBe(`212 requests after it was disabled on ${formatTime(before, { part: 'date' })} at ${formatTime(before, { part: 'minutes' })}`);
    expect(seen({ rule: 'switched_off', seen: { switch: 'gui', calls: 3 }, expected: {} })).toBe('');
  });

  it('R-BAS-9350 what a healthy Bastion does stands beside it', () => {
    const expected = (over: Partial<BastionSign>): string | null => expectedText(sampleBastionSign(over), 'en');
    expect(expected({})).toBe("only what the Bastion's own release would pass on");
    expect(expected({ seen: { what: 'credential' } })).toBe("a client's token or none");
    expect(expected({ seen: { what: 'checkCredential' } })).toBe("a client's token or none");
    expect(expected({ rule: 'token_elsewhere' })).toBe('only calls of the Bastion interface and passed-on requests');
    expect(expected({ rule: 'no_handshake', expected: { handshakeWithinSeconds: 60 } })).toBe('a handshake at least every minute');
    expect(expected({ rule: 'no_handshake', expected: { handshakeWithinSeconds: 120 } })).toBe('a handshake at least every 2 minutes');
    expect(expected({ rule: 'switched_off', expected: { since: inDays(-1), withinSeconds: 300 } })).toBe('none after 5 minutes');
    expect([expected({ rule: 'no_handshake' }), expected({ rule: 'switched_off' })]).toEqual([null, null]);
  });
});

describe('What a Bastion over its limits or its throughput shows (R-BAS-9350)', () => {
  const words = (seen: BastionSign['seen'], expected: BastionSign['expected'], sign = overLimits({ seen, expected })): (string | null)[] =>
    [seenText(sign, Date.now(), 'en')?.text ?? null, expectedText(sign, 'en')].map((t) => t && t.replace(/\u00a0/g, ' '));

  it('R-BAS-9350 each measure says what was taken and, with the configured figure, what the limits allow', () => {
    expect(words({ measure: 'anon5m', value: 118_000 }, { figure: 32_000, perSecond: 100, threshold: 65_000 })).toEqual([
      '118,000 requests without a sign-in within 5 minutes',
      'at most 32,000 at the configured 100 a second',
    ]);
    expect(words({ measure: 'anon1h', value: 95_000 }, { figure: 36_000, threshold: 73_000 })).toEqual([
      '95,000 requests without a sign-in within an hour',
      'at most 36,000 an hour, as configured',
    ]);
    expect(words({}, {}, overThroughput())).toEqual([
      '512 GB sent to it within 10 minutes',
      'about 120 GB at the configured 200 MB/s',
    ]);
    expect(words({ measure: 'flights5m', value: 210 }, { figure: 64, threshold: 160 })).toEqual([
      '210 requests at the same time, on average over 5 minutes',
      'at most 64, as configured',
    ]);
    // What the sign does not say is left out.
    expect(words({}, {})).toEqual([null, null]);
    expect(words({}, {}, overThroughput({ expected: { figure: 1 } }))[1]).toBeNull();
  });

  it('R-UI-240 the card counts time windows, says that the bound lies above the figure, and offers Acknowledge alone; passes axe', async () => {
    const { fixture, root } = await openCard(sampleBastion({ signs: [overLimits(), overThroughput()] }));
    const [limits, throughput] = blocks(root);
    expect(text(limits!.querySelector('.what')!)).toBe('warningIt takes more than its limits allow.');
    expect(text(throughput!.querySelector('.what')!)).toBe('warningMore is sent to it than its throughput allows.');
    expect([acts(root), acknowledgeButtons(root).length]).toEqual([null, 2]);
    for (const block of [limits!, throughput!]) {
      expect(text(block.querySelector('.often')!)).toMatch(/^In 4 time windows since .+, most recently 2 minutes ago$/);
      expect(block.classList).not.toContain('tone-bad');
      block.querySelector<HTMLButtonElement>('quader-disclosure button[aria-expanded]')!.click();
    }
    await settle(fixture);
    const facts = (block: HTMLElement): string[] => [...block.querySelectorAll('dl.facts > *')].map((e) => text(e));
    expect(facts(limits!)).toEqual(['Seen', '210 requests at the same time, on average over 5 minutes', 'Expected', 'at most 64, as configured A sign opens above twice the figure and a reserve.']);
    expect(facts(throughput!)).toEqual([
      'Seen',
      '512 GB sent to it within 10 minutes',
      'Expected',
      'about 120 GB at the configured 200 MB/s A sign opens above twice the figure and a reserve.',
    ]);
    expect(await seriousViolations(root)).toEqual([]);
    const once = await openCard(sampleBastion({ signs: [overLimits({ count: 1 })] }));
    expect(text(blocks(once.root)[0]!.querySelector('.often')!)).toBe('Once, 2 minutes ago');
  });
});

describe('What a Bastion shows of credentials, addresses and names (R-BAS-9350)', () => {
  const words = (sign: BastionSign): (string | null)[] =>
    [seenText(sign, Date.now(), 'en')?.text ?? null, expectedText(sign, 'en')].map((t) => t && t.replace(/\u00a0/g, ' '));

  it('R-BAS-9350 each of the four says what was counted within ten minutes and what stands against it', () => {
    expect(words(inWindows('checks_refused', 'likely', { value: 140, checks: 150 }, 60))).toEqual([
      '140 of 150 questions about credentials named one that this installation does not know, within 10 minutes',
      'almost none: it asks only about credentials that were just accepted',
    ]);
    const only = 'only calls from the listed addresses';
    expect(words(inWindows('address', 'likely', { what: 'second', unlisted: 12, listed: 1480 }))).toEqual([
      '12 calls from an address that is not listed, 1,480 from listed ones, within 10 minutes',
      only,
    ]);
    expect(words(inWindows('address', 'likely', { what: 'moved', unlisted: 1 }))).toEqual(['1 call from an address that is not listed, none from listed ones, within 10 minutes', only]);
    expect(words(inWindows('names_walked', 'through', { value: 420 }, 300))).toEqual(['420 names of repositories that it does not distribute, within 10 minutes', 'at most 300']);
    expect(words(inWindows('credentials_tried', 'through', { value: 900 }, 500))).toEqual(['900 requests with a refused sign-in within 10 minutes', 'at most 500']);
    // What the sign does not say is left out.
    for (const rule of ['checks_refused', 'address', 'names_walked', 'credentials_tried'] as const) expect(words(inWindows(rule, 'likely', {}))[0]).toBeNull();
  });

  it('R-UI-240 the blocks count time windows, name no figure the limits have, and offer neither Disable… nor Rotate token; the address stands in the details', async () => {
    const { fixture, root } = await openCard(
      sampleBastion({
        signs: [
          inWindows('address', 'likely', { what: 'second', unlisted: 12, listed: 480 }, undefined, { address: '2001:db8:7::5' }),
          inWindows('names_walked', 'through', { value: 420 }, 300),
        ],
      }),
    );
    const [address, names] = blocks(root);
    expect(text(address!.querySelector('.what')!)).toBe('warningIt connects from an address that is not listed, while others of its calls still come from listed ones.');
    expect(text(names!)).toMatch(/^This can come from a client outside\. The Bastion itself need not be the cause\.warningSomebody searches for repositories through it\./);
    expect(acts(root)).toBeNull();
    for (const block of [address!, names!]) {
      expect(text(block.querySelector('.often')!)).toMatch(/^In 4 time windows since .+, most recently 2 minutes ago$/);
      block.querySelector<HTMLButtonElement>('quader-disclosure button[aria-expanded]')!.click();
    }
    await settle(fixture);
    expect(text(address!.querySelector('dl.facts')!)).toContain('Address2001:db8:7::5');
    expect(text(root.querySelector('[data-testid="bastion-signs"]')!)).not.toContain('A sign opens above twice the figure');
  });
});

describe('What a sign of an address or of an attack offers (R-UI-240, R-BAS-9350)', () => {
  const ADDRESS = '2001:db8:7::5';
  const address = () => inWindows('address', 'likely', { what: 'second', unlisted: 12, listed: 480 }, undefined, { address: ADDRESS });
  /** Its replicas were last heard from the sign's address, written in its long form, and from another one that is not listed. */
  const elsewhereToo = (over: Partial<Bastion> = {}): Bastion =>
    sampleBastion({
      contacts: [sampleBastionContact({ clientAddress: '2001:0db8:0007::5' }), sampleBastionContact({ replica: 'quader-bastion-7d9c-m8v2j', clientAddress: '192.0.2.9' })],
      signs: [address()],
      ...over,
    });
  const lines = (root: HTMLElement): string[] => [...root.querySelectorAll('[data-testid="bastion-egress-unlisted"]')].map((e) => text(e));
  const adds = (root: HTMLElement): HTMLButtonElement[] => [...root.querySelectorAll('button')].filter((b) => text(b).startsWith(`Add ${ADDRESS}`));

  it('R-UI-240 the address of the sign is added once on the card, in its block; Limits offers the others, and the sign stays; passes axe', async () => {
    const { fixture, root, api } = await openCard(elsewhereToo());
    expect(adds(root)).toHaveLength(1);
    expect(blocks(root)[0]!.contains(adds(root)[0]!)).toBe(true);
    expect(lines(root)).toHaveLength(1);
    expect(lines(root)[0]).toContain('192.0.2.9');
    expect(await seriousViolations(root)).toEqual([]);
    await answerOf(fixture, () => adds(root)[0]!.click());
    expect(api.calls).toEqual([`setEgress partners 198.51.100.16/28 ${ADDRESS}`]);
    expect(adds(root)).toHaveLength(0);
    expect(blocks(root)).toHaveLength(1);
    expect(acknowledgeButtons(root)).toHaveLength(1);
  });

  it('R-UI-270 a declared registration says where its addresses are set; a reader is offered nothing and reads the address in Limits', async () => {
    const declared = await openCard(elsewhereToo({ declared: { since: inDays(-2), secretName: 'quader-bastion-token' } }));
    expect(unavailableReason(adds(declared.root)[0]!)).toBe('Set in bastions.declared of the Helm configuration.');
    const reader = await openCard(elsewhereToo(), ['endpoints:read']);
    expect(adds(reader.root)).toHaveLength(0);
    expect(lines(reader.root)).toHaveLength(2);
  });

  it('R-UI-240 the head says one cause once: a contact from the address of the sign is no warning of its own', () => {
    const kinds = (b: Bastion): string[] => headWarnings(b, Date.now(), null, 'en').map((w) => w.kind);
    expect(kinds(elsewhereToo())).toEqual(['sign-likely', 'egress-unlisted']);
    const one = [sampleBastionContact({ clientAddress: ADDRESS })];
    expect(kinds(elsewhereToo({ contacts: one }))).toEqual(['sign-likely']);
    expect(kinds(elsewhereToo({ contacts: one, egress: [] }))).toEqual(['sign-likely']);
  });

  it('R-UI-240 what passes through the Bastion leads to its blocked addresses, for who reads the limits, and never to disabling it', async () => {
    const through = sampleBastion({ signs: [inWindows('names_walked', 'through', { value: 420 }, 300), overThroughput(), overLimits()] });
    const links = (root: HTMLElement): (string | null)[] => blocks(root).map((b) => b.querySelector('[data-testid="bastion-sign-blocks"]')?.getAttribute('href') ?? null);
    const { root } = await openCard(through, [...WRITER, 'limits:read']);
    const to = '/admin/bastions/partners/limits/blocks';
    expect(links(root)).toEqual([to, to, null]);
    expect(acts(root)).toBeNull();
    expect(links((await openCard(through)).root)).toEqual([null, null, null]);
  });
});

describe("A Bastion's signs at its folded head (R-UI-240)", () => {
  it('R-UI-240 the signs stand before every other warning, one entry per kind, the most serious first, and only a certain one in the tone of an error', () => {
    const [certain, second, through, likely] = [
      sampleBastionSign(),
      elsewhere(),
      sampleBastionSign({ rule: 'no_handshake', kind: 'through' }),
      sampleBastionSign({ rule: 'switched_off', kind: 'likely' }),
    ];
    const heads = (signs: BastionSign[]) => headWarnings(sampleBastion({ egress: [], signs }), Date.now(), null, 'en').map((w) => [w.kind, w.tone]);
    expect(heads([likely!, through!, certain!, second!])).toEqual([
      ['sign-certain', 'bad'],
      ['sign-through', 'warn'],
      ['sign-likely', 'warn'],
      ['egress-unlisted', 'warn'],
    ]);
    expect(heads([])).toEqual([['egress-unlisted', 'warn']]);
  });

  it('R-UI-240 a folded card with a sign and a warning names the sign in its head with +1, and opens nothing by itself', async () => {
    browserStorage.clear('local');
    const { root } = await renderScreen(BastionList, {
      setup: (g) =>
        void ((g(BastionsApi) as FakeBastionsApi).bastions = [
          sampleBastion({ signs: [sampleBastionSign()], contacts: [sampleBastionContact()], tokens: [sampleBastionToken({ expiresAt: inDays(20) })] }),
        ]),
    });
    const mark = root.querySelector<HTMLElement>('[data-testid="bastion-head-warning"]')!;
    expect(text(mark)).toBe('errorDoes what no Bastion does+1');
    expect(mark.classList).toContain('tone-bad');
    expect(text(root.querySelector('[data-testid="bastion-state"]')!)).toBe('check_circleConnected');
    expect(root.querySelector('.head h2 button.fold')!.getAttribute('aria-expanded')).toBe('false');
  });
});

describe("A Bastion's signs on its open card (R-UI-240, R-BAS-9350)", () => {
  it('R-UI-240 the signs are the first section of the card, one block each with what happened, how often and what helps, the details closed; passes axe', async () => {
    const yesterday = inDays(-1.5).replace('Z', '001Z');
    const { fixture, root } = await openCard(sampleBastion({ signs: [sampleBastionSign({ firstAt: yesterday, count: 1041 }), elsewhere({ count: 1 })] }));
    const section = root.querySelector<HTMLElement>('[data-testid="bastion-signs"]')!;
    expect(root.querySelector('quader-bastion-card h3')).toBe(section.querySelector('h3'));
    expect(text(section.querySelector('h3')!)).toBe('Signsinfo');
    const [many, once] = blocks(root);
    expect(text(many!.querySelector('.what')!)).toBe('errorIt made a call that no Bastion makes.');
    // The first time lies on another day, so it carries its date; both times have their full form as the title.
    expect(text(many!.querySelector('.often')!)).toMatch(new RegExp(`^1,041 times since ${formatTime(yesterday, { part: 'stamp' }).replace(/[.()]/g, '\\$&')}, most recently 2 minutes ago$`));
    expect([...many!.querySelectorAll('.often time')].map((t) => t.getAttribute('title'))).toEqual([formatTime(yesterday), expect.stringMatching(/\d{4}/)]);
    expect(text(many!)).toContain('If nobody was testing:');
    expect(text(once!.querySelector('.often')!)).toBe('Once, 2 minutes ago');
    const details = [...section.querySelectorAll<HTMLButtonElement>('quader-disclosure button[aria-expanded]')];
    expect(details.map((d) => d.getAttribute('aria-expanded'))).toEqual(['false', 'false']);
    for (const d of details) d.click();
    await settle(fixture);
    const facts = (block: HTMLElement): string[] => [...block.querySelectorAll('dl.facts > *')].map((e) => text(e));
    expect(facts(many!)).toEqual([
      'Seen',
      'a request with the method DELETE to package or API addresses',
      'Expected',
      "only what the Bastion's own release would pass on",
      'Replica',
      'quader-bastion-7d9c-x2k4q',
      'Address',
      '198.51.100.20',
    ]);
    // The rule names no replica: the line is left out.
    expect(facts(once!)).toEqual(['Seen', 'GET /api/v1/projects/{key}', 'Expected', 'only calls of the Bastion interface and passed-on requests', 'Address', '198.51.100.20']);
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-240 a card without a sign has no section for them', async () => {
    const { root } = await openCard(sampleBastion({ signs: [] }));
    expect(root.querySelector('[data-testid="bastion-signs"]')).toBeNull();
    expect(acts(root)).toBeNull();
  });

  it('R-UI-240 Disable… and Rotate token stand once under the blocks and open the dialogs of the card', async () => {
    const { fixture, root } = await openCard(sampleBastion({ signs: [sampleBastionSign(), elsewhere()] }));
    expect([...acts(root)!.querySelectorAll('button')].map((b) => text(b))).toEqual(['Disable… partners', 'Rotate token partners']);
    await answerOf(fixture, () => buttonByText(acts(root)!, 'Rotate token partners').click());
    expect(overlay().querySelector('quader-bastion-token-dialog')).toBeTruthy();
  });

  it('R-UI-240 the acts follow the Bastion: no Disable… while it is disabled, Rotate token unavailable with its reason on a declared one, Issue token without a token', async () => {
    const signs = [sampleBastionSign()];
    const off = await openCard(sampleBastion({ signs, state: 'disabled', disabled: { mode: 'hard', at: inDays(-1) }, declared: { since: inDays(-2), secretName: 'quader-bastion-token' } }));
    const [rotate, ...others] = [...acts(off.root)!.querySelectorAll('button')];
    expect(others).toEqual([]);
    expect(unavailableReason(rotate!)).toBe('Its token is set in bastions.declared of the Helm configuration: put a new value into its Secret.');
    const none = await openCard(sampleBastion({ signs, tokens: [] }));
    expect([...acts(none.root)!.querySelectorAll('button')].map((b) => text(b))).toEqual(['Disable… partners', 'Issue token partners']);
  });

  it('R-UI-240 an attack that passes through a Bastion says that it need not be the cause, and offers neither act', async () => {
    const { root } = await openCard(sampleBastion({ signs: [sampleBastionSign({ kind: 'through' })] }));
    expect(text(blocks(root)[0]!)).toMatch(/^This can come from a client outside\. The Bastion itself need not be the cause\./);
    expect(blocks(root)[0]!.classList).not.toContain('tone-bad');
    expect(acts(root)).toBeNull();
    expect(acknowledgeButtons(root)).toHaveLength(1);
  });

  it('R-BAS-9350 more than its throughput allows is sent to it: the block names broken-off downloads first and the release last, and offers neither act', async () => {
    const { root } = await openCard(sampleBastion({ signs: [overThroughput()] }));
    const block = text(blocks(root)[0]!);
    expect(block).toMatch(/^This can come from a client outside\. The Bastion itself need not be the cause\./);
    expect(block).toContain('More is sent to it than its throughput allows.');
    expect(block).toMatch(/Downloads that were broken off count with everything that was sent for them\. Look at the addresses it blocks .* check that its pods run the release you installed\./);
    expect(acts(root)).toBeNull();
  });

  it('R-UI-240 endpoints:read alone sees the signs with their details and no act, and no way to an audit log it may not read', async () => {
    const { root } = await openCard(sampleBastion({ signs: [sampleBastionSign()] }), ['endpoints:read']);
    expect(blocks(root)).toHaveLength(1);
    expect([...root.querySelectorAll('[data-testid="bastion-signs"] button')].map((b) => text(b))).toEqual(['info', expect.stringMatching(/Details$/)]);
    expect(root.querySelector('[data-testid="bastion-signs"] a')).toBeNull();
  });

  it("R-UI-240 the link to the audit log names the registration and a range of its own from the sign's first minute", async () => {
    const firstAt = new Date(2026, 11, 20, 13, 58, 41).toISOString().replace('Z', '913Z');
    const { root } = await openCard(sampleBastion({ signs: [sampleBastionSign({ firstAt })] }));
    const link = root.querySelector<HTMLAnchorElement>('[data-testid="bastion-signs"] a')!;
    const url = new URL(link.href);
    expect(text(link)).toBe('Audit log of this Bastion');
    expect(url.pathname).toMatch(/\/admin\/audit$/);
    expect(Object.fromEntries(url.searchParams)).toEqual({ resourceType: 'bastion', resourceId: sampleBastion().id, range: 'custom', from: '2026-12-20T13:58' });
  });

  it("R-BAS-9350 Acknowledge sends the sign's first time back as the API gave it, to the microsecond, says so, and the block goes with the next read", async () => {
    const firstAt = inDays(-1 / 24).replace(/\.\d+Z$/, '.123456Z');
    const { fixture, root, api, get } = await openCard(sampleBastion({ signs: [sampleBastionSign({ firstAt }), elsewhere()] }));
    const said = vi.spyOn(get(Notifier), 'status');
    const [button] = acknowledgeButtons(root);
    expect(text(button!)).toBe('Acknowledge It made a call that no Bastion makes.');
    await answerOf(fixture, () => button!.click());
    expect(api.calls).toContain(`acknowledgeSign partners forbidden_call ${firstAt}`);
    expect(said).toHaveBeenCalledWith('Acknowledged. If it happens again, it is shown again.');
    expect(blocks(root).map((b) => text(b.querySelector('.what')!))).toEqual(['errorIts token was used as an ordinary credential.']);
  });

  it('R-BAS-9350 a refused Acknowledge stands under the head and leaves the block', async () => {
    const { fixture, root, api } = await openCard(sampleBastion({ signs: [sampleBastionSign()] }));
    api.failure = new ApiError(403, { code: 'forbidden' }, 'req-1');
    await answerOf(fixture, () => acknowledgeButtons(root)[0]!.click());
    expect(root.querySelector('quader-bastion-card quader-error-notice')).toBeTruthy();
    expect(blocks(root)).toHaveLength(1);
    expect(acknowledgeButtons(root)[0]!.disabled).toBe(false);
  });

  it('R-BAS-9350 a sign opened again since it was read stays open: the refusal stands under the head and the card shows the new opening', async () => {
    const { fixture, root, api } = await openCard(sampleBastion({ signs: [sampleBastionSign()] }));
    api.bastions = [sampleBastion({ signs: [sampleBastionSign({ firstAt: inDays(-1 / 1440).replace('Z', '777Z'), count: 1 })] })];
    await answerOf(fixture, () => acknowledgeButtons(root)[0]!.click());
    expect(root.querySelector('quader-bastion-card quader-error-notice')).toBeTruthy();
    expect(text(blocks(root)[0]!.querySelector('.often')!)).toBe('Once, 2 minutes ago');
  });
});
