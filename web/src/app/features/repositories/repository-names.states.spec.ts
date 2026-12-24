import { describe, it } from 'vitest';
import { ClaimsApi } from '../../api/claims-api';
import { ProjectsApi } from '../../api/projects-api';
import { RepositoriesApi, Repository } from '../../api/repositories-api';
import { FakeRepositoriesApi, GENERIC_FORMAT, PACKAGE_FORMAT } from '../../api/testing/fakes-catalog';
import { FakeClaimsApi, claim, reservationOwner } from '../../api/testing/fakes-claims';
import { FakeProjectsApi } from '../../api/testing/fakes-projects';
import { Get, expectState, openInPage, stable } from '../../testing/states';
import { RepositoryDetail } from './repository-detail';

const PROJECT = 'customer-portal';
const KEY = 'npm-vendored-third-party-packages';

/**
 * A local npm repository whose package ownership is off, as a Maintainer reads it: the reduced view of R-REPO-010, which carries
 * `packageOwnership` (Q-API-572), with a reservation kept from before the switch and two names claimed by hand.
 */
function seed(get: Get): void {
  const repos = get(RepositoriesApi) as FakeRepositoriesApi;
  repos.formatsResult = [GENERIC_FORMAT, { ...PACKAGE_FORMAT, pinsAndClaims: true }];
  repos.repositories.push({
    key: KEY,
    project: PROJECT,
    class: 'local',
    format: 'npm',
    description: 'Third-party packages vendored with our patches, kept until upstream releases them.',
    visibility: { artifacts: 'internal', wiki: 'internal' },
    local: { packageOwnership: 'off' },
  } as unknown as Repository);
  repos.consumerOnly = true;
  (get(ClaimsApi) as FakeClaimsApi).claims.set(`${PROJECT}/${KEY}`, [
    claim({ pattern: '@vendored-with-patches/*', reservation: { owners: [reservationOwner('group:platform-engineering')] } }),
    claim({ pattern: 'left-pad-compat' }),
    claim({ pattern: 'xml-stream-parser-legacy-*' }),
  ]);
  (get(ProjectsApi) as FakeProjectsApi).memberLists[PROJECT] = [
    { project: PROJECT, principal: 'group:platform-engineering', kind: 'group', name: 'platform-engineering', role: 'maintainer' },
  ];
}

/** The same repository where first publishes claimed as many names as it takes: three here, 10,000 at a server (Q-REPO-747). */
function seedFull(get: Get): void {
  seed(get);
  const claims = get(ClaimsApi) as FakeClaimsApi;
  const ref = `${PROJECT}/${KEY}`;
  claims.claims.set(ref, [
    ...claims.claims.get(ref)!,
    ...['accordion-panel', 'billing-adapter', 'checkout-widgets'].map((pattern) => claim({ pattern, source: 'auto' })),
  ]);
  claims.autoLimit = 3;
}

async function names(setup: (get: Get) => void): Promise<void> {
  const fixture = await openInPage(RepositoryDetail, { project: PROJECT, key: KEY }, { capabilities: [], setup });
  const root = fixture.nativeElement as HTMLElement;
  const toggle = root.querySelector<HTMLButtonElement>('quader-repository-names quader-disclosure button.toggle');
  if (!toggle) throw new Error('the section Names did not show');
  toggle.click();
  await stable(fixture);
  // The picture shows the section's rows: the page scrolls to them as a reader would.
  toggle.scrollIntoView({ block: 'start' });
  await stable(fixture);
}

describe("a repository's names in the reduced view in a browser (R-UI-087, R-REPO-010)", () => {
  it('a Maintainer of a repository with package ownership off: the sentence, Reserved for only on the kept reservation', async () => {
    await expectState('names-maintainer-ownership-off', () => names(seed));
  });

  it('at the most names first publishes claim: the warning with the prefix that protects a new name', async () => {
    await expectState('names-automatic-claims-full', () => names(seedFull));
  });
});
