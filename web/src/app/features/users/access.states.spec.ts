import { describe, it } from 'vitest';
import { IdentityApi } from '../../api/identity-api';
import { TechnicalTokensApi } from '../../api/technical-tokens-api';
import { sampleTechnicalToken } from '../../api/testing/access-fakes';
import { ApiError } from '../../api/problem';
import {
  LONG_TEXT,
  REQUEST_ID,
  click,
  expectState,
  failAlways,
  failNext,
  fieldRefusal,
  fill,
  openDialog,
  serverFailure,
  stable,
  submit,
} from '../../testing/states';
import { GroupCreateDialog } from '../groups/group-create-dialog';
import { ServiceAccountCreateDialog } from '../service-accounts/service-account-list';
import { TechnicalTokenDescriptionDialog } from '../service-accounts/technical-token-description-dialog';
import { UserCreateDialog } from './user-create-dialog';

// The dialogs of the administration of people and accounts, opened as user-list.ts, group-list.ts, service-account-list.ts,
// repository-service-accounts.ts and technical-tokens.ts open them.
const newUser = () => openDialog(UserCreateDialog);
const newGroup = () => openDialog(GroupCreateDialog);
const newRepositoryAccount = () =>
  openDialog(ServiceAccountCreateDialog, { data: { project: 'platform-engineering', repository: 'release-candidates-npm' } });

/** New user, its name and its address refused by the server under their fields. */
async function refusedUser() {
  const state = await newUser();
  failNext(
    state.get(IdentityApi),
    'createUser',
    fieldRefusal({
      '/username': { code: 'duplicate', detail: 'The user name priya.ramanathan-subramaniam is taken by another user.' },
      '/email': { code: 'invalid_value', reason: 'email', detail: 'The address is not a valid email address: priya.ramanathan-subramaniam@platform-engineering' },
    }),
  );
  await fill(state.panel, 'User name', 'priya.ramanathan-subramaniam');
  await fill(state.panel, 'Email', 'priya.ramanathan-subramaniam@platform-engineering');
  await submit(state.panel);
  return state;
}

/** New service account of a repository, its name and its rights refused by the server under them. */
async function refusedRepositoryAccount() {
  const state = await newRepositoryAccount();
  failNext(
    state.get(IdentityApi),
    'createServiceAccount',
    fieldRefusal({
      '/name': { code: 'out_of_range', min: 1, max: 63, unit: 'characters', detail: 'The name ci-deploy-platform-engineering-release-candidates is longer than 63 characters.' },
      '/actions': { code: 'required', detail: 'A service account of a repository needs at least one right.' },
    }),
  );
  await fill(state.panel, 'Name', 'ci-deploy-platform-engineering-release-candidates');
  await submit(state.panel);
  return state;
}

describe('dialogs of users, groups and service accounts in a browser (R-UI-025, R-UI-041, R-UI-042, R-UI-173, R-UI-175)', () => {
  it('New user, as it opens', async () => {
    await expectState('user-new', newUser);
  });

  it('New user, its fields refused by the server: each sentence under its field', async () => {
    await expectState('user-new-invalid', refusedUser);
  });

  it('New user, its refused user name corrected: the sentence under the name leaves, the one under the email stands', async () => {
    await expectState('user-new-invalid-corrected', async () => {
      const { panel } = await refusedUser();
      await fill(panel, 'User name', 'priya.ramanathan');
    });
  });

  it('New user, failed: the error notice with its request ID', async () => {
    await expectState('user-new-failed', async () => {
      const { panel, get } = await newUser();
      failNext(get(IdentityApi), 'createUser', serverFailure());
      await fill(panel, 'User name', 'priya.ramanathan-subramaniam');
      await submit(panel);
    });
  });

  it('New user, a provider chosen and its subject refused: More options opened with the sentence under the subject', async () => {
    await expectState('user-new-subject', async () => {
      const { panel, get } = await newUser();
      await fill(panel, 'User name', 'priya.ramanathan-subramaniam');
      await fill(panel, 'Link to the identity provider', 'corp');
      await click(panel, /More options$/);
      await fill(panel, 'Subject at the identity provider', '8f14e45f-ceea-467a-9575-e1b6f2a9c3d4');
      await click(panel, /More options$/);
      failNext(
        get(IdentityApi),
        'createUser',
        new ApiError(
          409,
          {
            code: 'identity_already_linked',
            status: 409,
            detail: "The subject is linked to another user at the provider's issuer.",
            requestId: REQUEST_ID,
            errors: [{ pointer: '/identities/0/subject', code: 'invalid_value', reason: 'taken', detail: 'linked to another user' }],
          },
          REQUEST_ID,
        ),
      );
      await submit(panel);
    });
  });

  it('New group, as it opens', async () => {
    await expectState('group-new', newGroup);
  });

  it('New group, its name refused by the server: the sentence under the field', async () => {
    await expectState('group-new-invalid', async () => {
      const { panel, get } = await newGroup();
      failNext(get(IdentityApi), 'createGroup', fieldRefusal({
          '/name': { code: 'invalid_value', reason: 'name', detail: 'The name holds characters a group name may not hold: upper-case letters and spaces.' },
        }));
      await fill(panel, 'Name', 'Platform Engineering Release Managers');
      await submit(panel);
    });
  });

  it('New group, failed: the error notice with its request ID', async () => {
    await expectState('group-new-failed', async () => {
      const { panel, get } = await newGroup();
      failNext(get(IdentityApi), 'createGroup', serverFailure());
      await fill(panel, 'Name', 'platform-engineering-release-managers');
      await fill(panel, 'Description', LONG_TEXT);
      await submit(panel);
    });
  });

  it("New service account of a repository, its fields refused: the sentences under the name and the rights", async () => {
    await expectState('service-account-new-invalid', refusedRepositoryAccount);
  });

  it('New service account of a repository, its name and its rights corrected: both sentences under them leave', async () => {
    await expectState('service-account-new-invalid-corrected', async () => {
      const { panel } = await refusedRepositoryAccount();
      await fill(panel, 'Name', 'ci-deploy');
      // Read is ticked from the start; Deploy, the third right, is ticked besides it.
      panel.querySelectorAll<HTMLInputElement>('quader-account-rights input[type="checkbox"]')[2]!.click();
      await stable();
    });
  });

  it('New service account, failed: the error notice with its request ID', async () => {
    await expectState('service-account-new-failed', async () => {
      const { panel, get } = await openDialog(ServiceAccountCreateDialog);
      failNext(get(IdentityApi), 'createServiceAccount', serverFailure());
      await fill(panel, 'Name', 'ci-deploy-platform-engineering');
      await submit(panel);
    });
  });

  it("Edit description of a technical token, whose read failed: the error notice with its request ID", async () => {
    await expectState('technical-token-description-failed', () =>
      openDialog(TechnicalTokenDescriptionDialog, {
        data: {
          account: { name: 'ci-deploy-platform-engineering', project: 'platform-engineering', repository: null },
          token: sampleTechnicalToken({ name: 'release-candidates-publisher-2026', description: LONG_TEXT }),
        },
        setup: (get) => failAlways(get(TechnicalTokensApi), 'get', serverFailure()),
      }),
    );
  });
});
