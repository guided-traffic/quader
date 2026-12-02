import { renderScreen, settle, text } from '../../testing/screen';
import { IdentityApi } from '../../api/identity-api';
import { FakeIdentityApi, sampleUser } from '../../api/testing/access-fakes';
import { UserDetail } from './user-detail';
import { UserList } from './user-list';

// The e-mail address of a user is the identity provider's claim, stored with email_verified (R-AUTH-007). Any account of a configured
// provider can claim any address, so wherever an administrator reads an address that the provider did not verify, it carries the mark
// Not verified: an administrator who finds a person by address can tell an account that only claims it. The search still matches it.
describe('An e-mail address the identity provider did not verify (R-UI-024, R-AUTH-007)', () => {
  const carla = sampleUser({ id: '00000000-0000-7000-8000-0000000000c1', username: 'carla', email: 'carla@corp.example', emailVerified: true });
  const mallory = sampleUser({
    id: '00000000-0000-7000-8000-0000000000c2',
    username: 'mallory',
    displayName: 'Carla',
    email: 'carla@corp.example',
    emailVerified: false,
    isAdmin: false,
    adminVia: [],
  });

  it('R-AUTH-007 the users list marks an unverified address and leaves a verified one unmarked', async () => {
    const { root } = await renderScreen(UserList, {
      setup: (g) => {
        (g(IdentityApi) as FakeIdentityApi).userList = [carla, mallory];
      },
    });
    const rows = [...root.querySelectorAll('tbody tr')];
    const cellOf = (username: string): Element => rows.find((r) => text(r).includes('@' + username))!.querySelector('td.email')!;
    expect(text(cellOf('carla'))).toBe('carla@corp.example');
    expect(cellOf('carla').querySelector('[data-testid="email-unverified"]')).toBeNull();
    expect(text(cellOf('mallory').querySelector('.address')!)).toBe('carla@corp.example');
    expect(text(cellOf('mallory').querySelector('[data-testid="email-unverified"]')!)).toContain('Not verified');
  });

  it('R-AUTH-007 the user page marks an unverified address', async () => {
    const page = async (u: ReturnType<typeof sampleUser>): Promise<Element> => {
      const { fixture, root } = await renderScreen(UserDetail, {
        inputs: { username: u.username },
        capabilities: ['identities:read', 'identities:write'],
        setup: (g) => {
          (g(IdentityApi) as FakeIdentityApi).userList = [u];
        },
      });
      await settle(fixture);
      return root;
    };
    expect((await page(carla)).querySelector('[data-testid="email-unverified"]')).toBeNull();
    expect(text((await page(mallory)).querySelector('[data-testid="email-unverified"]')!)).toContain('Not verified');
  });
});
