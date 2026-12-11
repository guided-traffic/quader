import { ApiError } from '../../api/problem';
import { TerraformApi } from '../../api/terraform-api';
import { FakeTerraformApi, TERRAFORM_PRIMARY, terraformKey } from '../../api/testing/fakes-terraform';
import { buttonByText, renderScreen, settle, text } from '../../testing/screen';
import { TerraformSigningKeys } from './terraform-signing-keys';

async function render(keys = [TERRAFORM_PRIMARY], fail?: ApiError) {
  const r = await renderScreen(TerraformSigningKeys, {
    inputs: { repository: 'web/tf-local' },
    setup: (get) => {
      const fake = get(TerraformApi) as FakeTerraformApi;
      fake.keys = [...keys];
      fake.failure = fail ?? null;
    },
  });
  return { r, fake: r.get(TerraformApi) as FakeTerraformApi };
}

const states = (root: Element) => [...root.querySelectorAll('tbody tr')].map((tr) => tr.getAttribute('data-state'));

describe('Terraform signing keys panel', () => {
  it('R-TF-013 lists the keys primary first, each with its key ID; a retired key offers no public key', async () => {
    const retired = terraformKey('D0E3000000000000000000000000000000005566', 'retired');
    const { r } = await render([retired, TERRAFORM_PRIMARY]);
    expect(states(r.root)).toEqual(['primary', 'retired']);
    const [primary, old] = [...r.root.querySelectorAll('tbody tr')];
    expect(text(primary!)).toContain('Primary');
    expect(text(primary!)).toContain(TERRAFORM_PRIMARY.keyId);
    expect(primary!.querySelector('quader-disclosure')).not.toBeNull();
    expect(old!.querySelector('quader-disclosure')).toBeNull();
  });

  it('R-TF-013 R-UI-216 a failed read shows the error with a retry, which reads the keys again', async () => {
    const { r, fake } = await render([TERRAFORM_PRIMARY], new ApiError(503, { code: 'unavailable', detail: 'down' }, null));
    expect(r.root.querySelector('[data-testid="error-notice"]')).not.toBeNull();
    expect(states(r.root)).toEqual([]);
    buttonByText(r.root, 'Retry').click();
    await settle(r.fixture);
    expect(fake.reads).toBe(2);
    expect(states(r.root)).toEqual(['primary']);
  });
});
