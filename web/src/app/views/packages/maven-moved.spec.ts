import { PackagesApi } from '../../api/packages-api';
import { ApiError } from '../../api/problem';
import { FakePackagesApi } from '../../api/testing/fakes-packages';
import { renderScreen, text } from '../../testing/screen';
import { MavenMoved } from './maven-moved';

// R-MVN-021, Q-MVN-13650: a relocated artifact leads to its new coordinates. Unit tier, milliseconds: the fake API answers one row.

const moved = { name: 'org.acme.finance:money', coordinates: 'org.acme.finance:money:2.0.0', message: 'The finance team publishes it.' };

async function open(held: readonly string[], relocation: typeof moved | (Omit<typeof moved, 'name'> & { name: null }) = moved, failure?: ApiError) {
  const r = await renderScreen(MavenMoved, {
    inputs: { moved: relocation, project: 'web' },
    setup: (get) => {
      const fake = get(PackagesApi) as FakePackagesApi;
      const sample = fake.packages[0]!;
      fake.packages = held.map((name) => ({ ...sample, format: 'maven', name, key: name }));
      if (failure) fake.listError = failure;
    },
  });
  return { root: r.root, fake: r.get(PackagesApi) as FakePackagesApi };
}

describe('Where a relocated Maven artifact went', () => {
  it('R-MVN-021 the new coordinates link to the artifact’s page where the project holds it, with the publisher’s message', async () => {
    const { root } = await open([moved.name]);
    expect(root.querySelector('a')?.getAttribute('href')).toBe('/projects/web/packages/maven/org.acme.finance:money');
    expect(text(root.querySelector('a')!)).toBe(moved.coordinates);
    expect(text(root)).toContain(moved.message);
  });

  it('R-MVN-021 coordinates nobody holds, or whose lookup is refused, are text', async () => {
    for (const { root } of [await open([]), await open([moved.name], moved, new ApiError(403, null, null))]) {
      expect(root.querySelector('a')).toBeNull();
      expect(text(root)).toContain(moved.coordinates);
    }
  });

  it('R-MVN-021 a relocation without a name of its own asks nothing', async () => {
    const { root, fake } = await open([moved.name], { ...moved, name: null });
    expect(root.querySelector('a')).toBeNull();
    expect(fake.listFilters).toEqual([]);
  });
});
