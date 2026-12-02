import { renderScreen, text } from '../../testing/screen';
import { IdentityApi } from '../../api/identity-api';
import { FakeIdentityApi, sampleUser } from '../../api/testing/access-fakes';
import { UserList } from './user-list';

// The e-mail address of a user is the identity provider's claim, stored with email_verified (R-AUTH-007). The users list
// searches it (the query matches name or address) and shows it; an address the provider did not verify reads exactly like a
// verified one, so an administrator who finds a person by address cannot tell an account that only claims the address. The
// test asserts the screen as it is: a repair that marks such an address turns it around.
describe('Users list and an e-mail address the identity provider did not verify (R-UI-024, R-AUTH-007)', () => {
  it('shows an unverified address like a verified one', async () => {
    const { root } = await renderScreen(UserList, {
      setup: (g) => {
        (g(IdentityApi) as FakeIdentityApi).userList = [
          sampleUser({
            id: '00000000-0000-7000-8000-0000000000c1',
            username: 'carla',
            email: 'carla@corp.example',
            emailVerified: true,
          }),
          sampleUser({
            id: '00000000-0000-7000-8000-0000000000c2',
            username: 'mallory',
            displayName: 'Carla',
            email: 'carla@corp.example',
            emailVerified: false,
            isAdmin: false,
            adminVia: [],
          }),
        ];
      },
    });
    const rows = [...root.querySelectorAll('tbody tr')];
    const emailOf = (username: string): string => {
      const row = rows.find((r) => text(r).includes('@' + username));
      expect(row).toBeDefined();
      return text(row!.querySelector('td.email')!);
    };
    expect(emailOf('carla')).toBe('carla@corp.example');
    expect(emailOf('mallory')).toBe(emailOf('carla'));
    const mallory = rows.find((r) => text(r).includes('@mallory'))!;
    expect(text(mallory).toLowerCase()).not.toContain('verif');
  });
});
