import { countLevel, levelRanges } from '../../shared/ui/cell-strip';
import { addressOf, inNetwork } from './audit-address';
import { cellText, cellWord } from './audit-strip';
import { resourceCommands } from './audit-target';

/**
 * The pure words of the audit log's search and strip (api-and-ui.md R-UI-037): what the field takes for an address or a network, the
 * shade of a count, a cell's interval, and the page of a resource the target links to.
 */
describe('The audit log\'s search and strip (R-UI-037)', () => {
  it('R-UI-037 an address or a network is recognised as typed, IPv4 and IPv6; anything else is a name', () => {
    expect(addressOf('10.40.0.12')).toEqual({ value: '10.40.0.12', network: false });
    expect(addressOf(' 10.40.0.0/24 ')).toEqual({ value: '10.40.0.0/24', network: true });
    expect(addressOf('2001:db8::7')).toEqual({ value: '2001:db8::7', network: false });
    expect(addressOf('2001:db8::/48')).toEqual({ value: '2001:db8::/48', network: true });
    expect(addressOf('::ffff:10.40.0.12')).toEqual({ value: '::ffff:10.40.0.12', network: false });
    for (const text of ['10.40.0', '10.40.0.256', '10.40.0.0/33', '2001:db8::/129', 'fe80::1%eth0', 'release-tools', '1:2:3', '::1::2']) {
      expect(addressOf(text)).toBeNull();
    }
    expect(inNetwork('10.40.0.99', '10.40.0.0/24')).toBe(true);
    expect(inNetwork('10.41.0.1', '10.40.0.0/24')).toBe(false);
    expect(inNetwork('2001:db8:1::5', '2001:db8::/32')).toBe(true);
    expect(inNetwork('2001:db8:1::5', '2001:db8::/48')).toBe(false);
    expect(inNetwork('10.40.0.12', '2001:db8::/32')).toBe(false);
  });

  it('R-UI-037 a count\'s shade is a quarter of the largest, one event never the shade of none; the legend names each level\'s counts', () => {
    expect([0, 1, 13, 14, 27, 40, 54].map((n) => countLevel(n, 54))).toEqual([0, 1, 1, 2, 2, 3, 4]);
    expect(countLevel(1, 1_000_000)).toBe(1);
    expect(levelRanges(54)).toEqual([
      [1, 1, 13],
      [2, 14, 27],
      [3, 28, 40],
      [4, 41, 54],
    ]);
    // A largest count below four leaves out the levels no count reaches.
    expect(levelRanges(2)).toEqual([
      [2, 1, 1],
      [4, 2, 2],
    ]);
    expect(levelRanges(0)).toEqual([]);
  });

  it('R-UI-037 a cell names its interval and its count; a cell of hours its day once, one of days both days', () => {
    expect(cellWord(3_600)).toBe('hour');
    expect(cellWord(21_600)).toBe('6\u00a0hours');
    expect(cellWord(259_200)).toBe('3\u00a0days');
    expect(cellText('2026-12-04T08:13:00Z', 3_600, 12, 'UTC')).toBe('04.12.2026 (Fri.) 08:13 – 09:13: 12\u00a0events');
    expect(cellText('2026-12-03T09:13:00Z', 86_400, 1, 'UTC')).toBe('03.12.2026 (Thu.) 09:13 – 04.12.2026 (Fri.) 09:13: 1\u00a0event');
  });

  it('R-UI-037 a resource of the instance links to its page by its name; a kind without one to its list; none without either', () => {
    expect(resourceCommands('user', 'ada')).toEqual(['/admin/users', 'ada']);
    expect(resourceCommands('group', 'web-leads')).toEqual(['/admin/groups', 'web-leads']);
    expect(resourceCommands('service_account', 'web/deploy')).toEqual(['/projects', 'web', 'service-accounts', 'deploy']);
    expect(resourceCommands('service_account', 'ci-bot')).toEqual(['/admin/service-accounts', 'ci-bot']);
    expect(resourceCommands('repository', 'web/npm-local')).toEqual(['/projects', 'web', 'repositories', 'npm-local']);
    expect(resourceCommands('exposure_rule', 'customers/web')).toEqual(['/admin/endpoints', 'customers', 'rules', 'web']);
    expect(resourceCommands('token', 'qdr_pat_7Hq2')).toEqual(['/admin/tokens']);
    expect(resourceCommands('blob', null)).toBeNull();
  });
});
