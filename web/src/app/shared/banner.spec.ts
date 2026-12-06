import { SystemApi } from '../api/system-api';
import { SessionApi } from '../api/session-api';
import { FakeSessionApi, FakeSystemApi } from '../api/testing/fakes';
import { expectAccessible, renderScreen, settle, text } from '../testing/screen';
import { Banner } from './banner';

async function render(setup?: (api: FakeSystemApi) => void) {
  const r = await renderScreen(Banner, {
    setup: (get) => {
      setup?.(get(SystemApi) as FakeSystemApi);
    },
  });
  await settle(r.fixture);
  return r;
}

describe('Banner', () => {
  it('R-UI-033 renders nothing while there is no notice', async () => {
    const r = await render();
    expect(r.root.querySelector('section')).toBeNull();
  });

  it('R-UI-033 an enabled banner shows its severity word, title and message with an icon, and is accessible', async () => {
    const r = await render((api) => {
      api.bannerResult = { enabled: true, severity: 'warning', title: 'Planned downtime', message: 'Saturday 22:00 UTC.' };
    });
    const region = r.root.querySelector('section[role="region"]')!;
    expect(region.getAttribute('data-severity')).toBe('warning');
    expect(region.getAttribute('aria-label')).toBe('System notice');
    expect(text(region)).toContain('Warning: Planned downtime.');
    expect(text(region)).toContain('Saturday 22:00 UTC.');
    expect(region.querySelector('.material-icons')?.getAttribute('aria-hidden')).toBe('true');
    await expectAccessible(r.root);
  });

  it('R-UI-033 R-OPS-025 an https link is a link that opens safely; any other link is text and nothing is injected', async () => {
    const r = await render((api) => {
      api.bannerResult = {
        enabled: true,
        message: 'Read [status](https://status.example.com/) or [bad](javascript:alert(1)) <img src=x onerror=alert(1)>',
      };
    });
    const links = [...r.root.querySelectorAll('a')];
    expect(links.map((a) => a.getAttribute('href'))).toEqual(['https://status.example.com/']);
    expect(links[0]!.getAttribute('rel')).toBe('noopener noreferrer');
    expect(links[0]!.getAttribute('target')).toBe('_blank');
    expect(text(r.root)).toContain('[bad](javascript:alert(1))');
    expect(r.root.querySelector('img')).toBeNull();
  });

  it('R-UI-214 the message stands as its administrator wrote it, marked not to be translated, its full stop right after a link', async () => {
    const r = await render((api) => {
      api.bannerResult = { enabled: true, message: 'Details: [the change record](https://status.example.com/c/1).' };
    });
    const p = r.root.querySelector('section p')!;
    const written = [...p.querySelectorAll('[translate="no"]')].map((e) => e.textContent).join('');
    expect(written).toBe('Details: the change record.');
    expect(p.querySelector('.lead')?.getAttribute('translate')).toBeNull();
    expect(text(p)).toContain('the change record.');
  });

  it('R-UI-033 the read-only maintenance mode shows its message above the banner, for a signed-in caller', async () => {
    const r = await renderScreen(Banner, {
      setup: (get) => {
        const api = get(SystemApi) as FakeSystemApi;
        api.bannerResult = { enabled: true, message: 'Planned work' };
        api.maintenanceResult = { mode: 'read_only', cacheFill: true, message: 'Storage migration until 14:00 UTC' };
      },
    });
    await settle(r.fixture);
    const regions = [...r.root.querySelectorAll('section')];
    expect(regions.map((s) => s.getAttribute('data-kind'))).toEqual(['maintenance', 'banner']);
    expect(text(regions[0]!)).toContain('Read-only maintenance mode.');
    expect(text(regions[0]!)).toContain('Storage migration until 14:00 UTC');
    expect(regions[0]!.getAttribute('aria-label')).toBe('Maintenance notice');
  });

  /** A session of the local administrator, opened with the key `key` or with the password alone (R-AUTH-048). */
  async function localAdministrator(key: string | null) {
    const r = await renderScreen(Banner, {
      setup: (get) => {
        (get(SessionApi) as FakeSessionApi).whoamiResult = {
          principal: { kind: 'break_glass', name: 'admin', id: '00000000-0000-0000-0000-0000000000aa' },
          credential: { type: 'session', tokenId: null, scope: null, expiresAt: null, ...(key ? { securityKey: key } : {}) },
        };
        (get(SystemApi) as FakeSystemApi).bannerResult = { enabled: true, message: 'Planned work' };
      },
    });
    await settle(r.fixture);
    return r;
  }

  it('R-AUTH-014 R-AUTH-048 a local administrator session stands first and names the security key it was opened with', async () => {
    const r = await localAdministrator('safe-a');
    const regions = [...r.root.querySelectorAll('section')];
    expect(regions.map((s) => s.getAttribute('data-kind'))).toEqual(['local-administrator', 'banner']);
    expect(regions[0]!.getAttribute('aria-label')).toBe('Local administrator session');
    expect(text(regions[0]!.querySelector('p')!)).toBe('Local administrator session. Signed in with the security key safe-a.');
    expect(regions[0]!.querySelector('a')).toBeNull();
    await expectAccessible(r.root);
  });

  it('R-AUTH-014 R-AUTH-048 a session opened with the password alone is a warning that leads to the registration of a key', async () => {
    const r = await localAdministrator(null);
    const region = r.root.querySelector('section[data-kind="local-administrator"]')!;
    expect(region.getAttribute('data-severity')).toBe('warning');
    expect(text(region.querySelector('p')!)).toBe('Warning: local administrator session. Signed in with the password alone. Register a security key');
    expect(region.querySelector('a')?.getAttribute('href')).toBe('/login/security-key');
  });

  it('R-AUTH-014 a session of another principal shows no local administrator notice', async () => {
    const r = await render();
    expect(r.root.querySelector('section[data-kind="local-administrator"]')).toBeNull();
  });
});
